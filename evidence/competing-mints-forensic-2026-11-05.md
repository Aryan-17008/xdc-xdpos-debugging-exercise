# Competing-mints residual — live forensic trace (2026-11-05)

Investigation of the residual stall pattern left after the reorg-storm dedup fix
(evidence/reorg-storm-rootcause-2026-11-03.md). Devnet: hegota-20118, 4 sealers,
RPC 8711-8714, dedup build running on all nodes.

## Measured stall pattern

- Last-60-blocks timestamp deltas (node 8711): 53 x 2 s, 7 x 20 s (~12% of rounds
  burn a full 20 s timeout cycle).
- 13 reorgs in ~35 min, identical sets on all 4 nodes. 12 of 13 dropped blocks
  were minted by a local sealer (self-forks); all four sealers produce them
  (hg-1 six times, hg-4 three, hg-2 one, hg-3 one, 1 unknown minted before the
  log-preservation cutoff).
- Each dropped self-mint = a competing candidate at the same height; the network
  heals via TC and a re-mint at the next round.

## Case study: height 4216, round 5122 (node1 = round leader)

Timeline (node1 at DEBUG/verbosity 5 unless noted):

- 15:39:59.031 QC for 4215 (cad853, round 5121) -> setNewRound(5122).
- 15:39:59.040 node1 "[yourturn] Yes, it is my turn" for 4216 (immediate mint
  trigger on round advance), BAL set :59.041.
- 15:39:59.042 "waiting for block time delay=1.957s" — engine.Prepare stamps
  header.Time = parent.Time + MinePeriod (2 s), so the minted candidate cannot
  be inserted until ~15:40:01. The sealed candidate sits unpublished for ~2 s.
- 15:40:01.005 candidate inserted as 007ecd and broadcast.
- 15:40:01.008 node1 self-vote path: [allowedToSend] Yes ->
  "[verifyVotingRule] Already voted this round currentRound=5122
  highestVotedRound=5122" — the PROPOSER refused to vote for its own block.
- 15:40:01.012-14 peers (node2/3/4) all imported 007ecd. node4 logged the same
  "Already voted this round" latch refusal.
- Only 2 votes for 007ecd ever collected (node2 + node3). Node1's DEBUG trace
  shows every inbound vote at round 5122 — all for 007ecd, only two distinct
  signers; the latched votes of node1 and node4 never reached it (they voted
  for something else, or the latch was set without a broadcast).
- 15:40:19 all remaining sealers time out; TC(5122) advances to round 5123;
  node4 re-mints 4216 (3735ae) which is adopted; node1 reorgs away its own
  007ecd (drop=1 in the reorg log).

## The paradox (root-cause target)

`highestVotedRound` has exactly ONE writer in the tree
(consensus/XDPoS/engines/engine_v2/vote.go sendVote, the #1330 fixed version).
Between setNewRound(5122) at :59.039 and the latch refusal at :01.008 the
verbosity-5 log contains NO sendVote trace (no [allowedToSend], no collected
vote, no QC). Yet the latch read 5122 on both node1 and node4.

Facts that constrain the mechanism:
- voteHandler never writes the latch; only a fully-locallly-accepted sendVote
  does (fix #1330 deliberately moved the latch after local acceptance).
- verifyVotingRule refuses with "Round mismatch" when blockInfo.Round !=
  currentRound; the refusals observed are specifically the latch branch, so the
  latch value equals currentRound exactly.
- The xdcSyncer path (eth/sync_xdc.go:2409-2414, 2462-2467) calls the outer
  HandleProposedBlock asynchronously on sync-fetched segment tips and lookahead
  headers — a header-only fetch leaves no InsertChain trace. This is the only
  plausible traceless voter. No syncer lines appear in node1's log in the
  window, but header fetches via the bridge are logged only on empty/served
  sides at higher verbosity.
- All four nodes run with xdcSyncer stuck at syncing=true / phase=FULL_SYNC
  (at-tip detection never clears; every 30 s heartbeat shows FULL_SYNC even at
  lockstep tip). This is a separate hygiene defect; minting is NOT gated on it.

## Related observations

- hg-3 restarted with a 1d17h-old self-minted fork block (6a285c at height 4007,
  age 1d17h at load) as its head — a stale self-mint that never got a QC and
  was never healed until a TC-driven reorg replaced it. While it sat on that
  fork it did not mint for its leader slots -> the observed "leader silent for
  3 rounds -> TC" pattern at restart.
- Two-Prepare pattern: node1 starts minting the instant a QC advances the round
  (:59.040) but the 2 s block-time stamp delays insertion to the next wall-clock
  second boundary (:01.005); the worker timer fires a second Prepare at :01.001
  (visible in the log). The yourturnAligned double-mine guard
  (highestSelfMinedRound) is set in Seal, so this is expected, but it means the
  network idles ~2 s per leader slot and the candidate is unpublished until the
  timestamp boundary.

## Root cause FOUND and FIXED same day (2026-11-05)

Instrumented build (`[sendVote] latching voted round` + refusal block hashes)
caught the latch-setting vote red-handed:

```
15:39:59.024 [allowedToSend] Yes, allowed sendType=vote      <- node1's sendVote for cad853@5121
15:39:59.028 [voteHandler] Vote threshold reached votes=3    <- node1's vote is the 3rd
15:39:59.039 [setNewRound] new round 5122                    <- processQC advances currentRound
15:40:01.008 [verifyVotingRule] Already voted this round
             currentRound=5122 highestVotedRound=5122        <- latch read the ADVANCED round
```

**Root cause** (consensus/XDPoS/engines/engine_v2/vote.go sendVote): the
one-vote-per-round latch wrote `x.highestVotedRound = x.currentRound` AFTER the
local voteHandler had already processed the vote. When the local vote is the
3rd (QC-completing) one, voteHandler -> onVotePoolThresholdReached -> processQC
-> setNewRound(R+1) runs first, so the latch recorded R+1 even though the vote
cast was for round R. The guard then refused the round-R+1 candidate ("Already
voted this round currentRound=R+1"), the candidate stalled at 2 votes, and the
network burned a 20 s timeout cycle. Every node that completed a QC locally
suffered the skew, so ~1 round in 7-10 stalled (53/60 at 2 s, 7/60 at 20 s).
This also fully explains the Nov-3 "competing mints" residual: after the TC the
next leader re-mints the same height, and the accumulated un-voted candidates
are the dropped self-mints in the reorg logs.

**Fix**: latch the round actually voted (`votedRound := blockInfo.Round`,
guaranteed == currentRound by verifyVotingRule at entry) instead of the
possibly-advanced x.currentRound. The equivocation guard's strength is
unchanged (it still refuses any second vote at round <= votedRound).

**Validation on the live 4-sealer net** (all nodes on the fixed build,
16:08Z restart): 100/100 consecutive blocks at exactly 2 s (was 53/60 with
7x20 s); zero "Already voted this round" refusals; zero timeout firings; one
reorg during the first 30 s of catch-up only. engine_v2 unit tests pass.
Raw instrumented capture: evidence/node1-debug2-latch-skew-2026-11-05.log.

Residual items: (a) duplicate ProposedBlockHandler invocation per imported
block (BFT path + syncer goroutine at eth/sync_xdc.go:2409) — FIXED same day
with a proposedHeaders LRU dedup in ProposedBlockHandler (engine_v2), unit
tests proposed_block_dedup_test.go; (b) xdcSyncer at-tip — INVESTIGATED,
NOT A DEFECT: phase=FULL_SYNC is the steady-state phase by design (the
watchdog at sync_xdc.go:484-494 only transitions TIP_CATCH → AT_TIP and
clears the miner gate XdcBulkSyncMode separately, which fires ~90s after
reaching tip); the heartbeat `syncing=true` is a per-fetch-round sampling
artifact (maybeSync single-flight flag) and eth_syncing RPC correctly
returns false — verified live 2026-11-05; (c) the ~2 s block-time stamp
delays candidate publication to the next wall-clock second — by design
(MinePeriod).

Next: epoch soak for the Phase 3 "N consecutive epochs no stalls" exit
criterion, then mentor report.

## Next step

Instrumented build: [sendVote] logs the latched round + voted block hash/round
and [verifyVotingRule] refusals log the refused block hash. Run node1 at
verbosity 4+, capture the next ~12% stall, and read back which block hash the
latch-setting vote was cast for. That hash identifies the competing candidate's
origin path (BFT sibling vs syncer lookahead vs self re-mint). DONE — see
"Root cause FOUND and FIXED" above.
