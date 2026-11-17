# Reorg-storm root cause — 2026-11-03

## Symptom
The hegota-20118 4-sealer devnet seals in bursts: healthy stretches of 2s
blocks alternate with 40-80s stalls where the tip parks, then jumps several
blocks. Measured over multiple sessions at ~11s average block time vs the 2s
target. Receipts can flip status across views during a stall. This blocked
the plan-doc Phase 3 item "N consecutive epochs with full validator
agreement".

## Method
Restarted the 4-sealer net from preserved datadirs (4/4 tip agreement at
block 1557), re-ran it at `--verbosity 4`, and traced one full stall cycle
( rounds 2228-2238, blocks 1609-1615 ) vote-by-vote across all four node
logs. Baseline INFO-level logs preserved in
`ItWorksinMyLocal/nodes/hg-logs/storm-2026-11-03/`.

## Findings (all measured, not inferred)

1. **QC starvation during stalls.** During a stall the current round's block
   can only collect 2 of the 3 required votes for 40-80s. Example: hg-1
   minted block 1610 (79ec91, round 2230) at 15:09:31.005; its vote pool for
   that key stayed at count=2 from 15:09:31 to 15:10:19 (49s), when hg-1
   finally timed out and left the round. The QC that should have taken ~2s
   formed 79s after the first vote (15:10:50.170, elapsed=1m19s).

2. **Consensus message echo storm.** `eth/bft/handler.go` re-enqueues every
   verified inbound vote/timeout/syncInfo for re-broadcast (mirroring
   upstream XDPoSChain), with no duplicate suppression. On a fully-meshed
   4-node net each message echoes between nodes until its round goes stale.
   Measured on hg-1 during one 49s stall window: 46,647 pool-accepted vote
   arrivals and 62,228 "Vote round too old" drops (~2,200 msgs/sec); over
   the ~28-min DEBUG run, 1,192,909 "Vote round too old" drops and 522,153
   VerifyVoteMessage invocations on hg-1 alone. Every duplicate costs a full
   secp256k1 signature verification plus a snapshot lookup.

3. **Delivery delay past round validity.** All four nodes imported block
   1610 within 12ms of mint, and all four voted for it — but the followers'
   votes reached hg-1 tens of seconds later, by which time hg-1 had timed
   out and advanced to round 2231. The delayed copies were dropped by the
   round gate (`vote.ProposedBlockInfo.Round < x.currentRound`), visible as
   the "Vote round too old voteRound=2230 currentRound=2231" flood at
   15:10:20-26. Votes are one-shot per node per round (verifyVotingRule
   latches `highestVotedRound`), so a late delivery is a permanent loss,
   not a retry.

4. **Self-sustaining loop.** Timeout messages suffer the same echo
   treatment, so TCs that should land at t+10-20s arrived at t+49s
   (hg-1's TC for round 2230 processed at 15:10:19.857 vs. votes for the
   round starting at 15:09:31). Longer stalls -> longer echo -> later TCs
   -> longer stalls. The network only recovers when a burst of rounds
   happens to re-align all four nodes' `currentRound`, after which QCs form
   in 2-30ms again (observed repeatedly, e.g. 15:10:50-15:10:54).

5. **Not a fork regression.** Upstream XDPoSChain (XinFinOrg/XDPoSChain
   master, eth/bft/bft_handler.go + engines/engine_v2) has the identical
   re-broadcast structure and no dedup. Upstream mainnet tolerates it
   because healthy rounds advance every 2s (killing the echo quickly) and
   traffic disperses across ~100 peers. On a 4-node stalled net the echo
   persists for the whole stall duration and saturates message processing.

## Root cause statement
The reorg storm is a transport-layer amplification loop, not a consensus-rule
defect: **verified-but-duplicate BFT messages are re-broadcast without
dedup; during any round drift the duplicates multiply for the full stall
duration, delaying fresh votes/timeouts past their exact-round validity
window, which prevents QC formation and prolongs the stall.**

## Fix
`eth/bft/handler.go`: added a `seenCache` (hash set, 10-min TTL, 200k cap,
lazy sweep) consulted at the top of `Bfter.Vote/Timeout/SyncInfo` — before
the distance guard, verification, and re-broadcast enqueue. Duplicates are
dropped silently at Debug level. Pure transport hygiene: no consensus rule,
pool, or wire-format change. Unit tests in `eth/bft/handler_test.go`
(dupe dropped per message type, distinct messages pass, cache eviction).

## Validation results (2026-11-03, post-fix devnet run)

Rebuilt geth with the dedup, restarted the 4-sealer net from preserved
datadirs at --verbosity 4, measured blocks 1800-1850 (sealed entirely by
the fixed binary):

- Block time: 45 of 50 blocks at exactly 2s (target minePeriod). Overall
  avg 3s including holes. Pre-fix baseline was ~11-14s average with 40-80s
  stalls.
- Consensus traffic: "Vote round too old" drops fell from 1.19M/28min
  (~700/s) to ~55 per node total. "Dropping duplicate" fired ~730x per
  node (the cache absorbing genuine echoes). Log volume fell ~20-40x.
- QC formation: 202 QCs in ~15 min, 183 in milliseconds; 19 took one
  18-20s timeout cycle (~1 in 10 rounds).

## Residual issue (next investigation)

The echo fix removed the traffic storm but NOT every stall: ~1 round in 10
still burns a full 20s timeout cycle, and the new-binary logs show
**competing mints** — blocks 1842 (11a13e by hg-2, 9a4577 by hg-3) and
1843 (be533c by hg-1, f6a600 by hg-4) were each minted twice ~18s apart.
Same height, different rounds: each minter built "height N on parent N-1"
at its own currentRound after the network had TC'd past the earlier
minter's round without certifying its block. Split votes -> no QC ->
timeout. Leader index is a pure function of round (epoch 900 is a multiple
of the 4-sealer set size, so epochSwitchRound cannot diverge it), so the
competition comes from round drift, not leader-selection disagreement.
Candidate directions: suppress minting when local round is stale relative
to peers (SyncInfo comparison), or investigate why the first minter's
block misses one vote in those rounds. Epoch-boundary correlation: TBD.
