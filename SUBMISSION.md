# XDPoS v2 debugging exercise — submission

All three defects are in `go-ethereum/consensus/XDPoS/engines/engine_v2/vote.go`, as the brief
states. Line numbers below are from the file as given (pre-fix) unless marked otherwise.

The only file I changed is `vote.go`. I did not alter network parameters, remove or shrink the
validator set, or bypass any verification path.

One clarification on repository state, since it is easy to misread: `ItWorksinMyLocal/genesis/genesis.json`
and `ItWorksinMyLocal/.env` **are** modified in the working tree, but they are *generated* harness
state, not exercise content. `setup.sh --new 4` writes freshly generated validator keys into both
(including the BlockSigners contract storage at `0x…88` that defines the masternode set), and
`configure-exercise-net.sh` stamps the exercise parameters and signer set on top. That file has to
change for the network to run at all; it is not a change to the exercise, and the brief's
"do not edit the genesis" instruction is about not *hand-editing* it to change consensus behaviour.
The 15 `ItWorksinMyLocal/*.sh` files show as modified purely because I ran `chmod +x` on them. The
only hand-written change in the repository is `vote.go`.

---

## 1. Bug report

### Issue 1 — the vote round check rejects every vote (LIVENESS)

* **File / line:** `vote.go:88`, in `voteHandler`
* **Found by:** running the network unmodified, seeing the chain stop dead at the switch, then
  reading the first thing `voteHandler` does with an incoming vote.

**Root cause.** The guard is meant to accept a vote for the current round `n` or the next round
`n+1` and reject anything else. That is a conjunction, but it is written as a disjunction. For
any integer `R`, `R != n || R != n+1` is a tautology: no integer can equal both `n` and `n+1`, so
at least one side is always true and the condition is *always* satisfied. The guard therefore
rejects **every** vote, including perfectly valid ones for the current round, and returns
`ErrIncomingMessageRoundTooFarFromCurrentRound` before the vote ever reaches
`x.votePool.Add`.

**Protocol rule it breaks.** §3 "Quorum and the quorum certificate": votes are collected, and
once enough exist for the same block they form a QC. "**No QC means no progress.**" A node that
discards 100% of incoming votes can never contribute to, or observe, a quorum certificate.

**How I reproduced it.** Built the tree unmodified (`make geth` → `1.17.5-xdc.8`) and ran the
clean 4-validator cycle in §3 past the switch at block 900.

**Evidence (before any change).** Height timeline sampled every 15 s across the four nodes
(`h` = height per node, then the geth vote/QC counters):

```
18:33:12 h=[896, 896, 896, 896] thr=0 qc=0 coll=0 sigmsg=0 votingrule=0 qc2=0
18:33:27 h=[901, 901, 901, 901] thr=0 qc=0 coll=0 sigmsg=0 votingrule=0 qc2=0
18:33:43 h=[901, 901, 901, 901] thr=0 qc=0 coll=0 sigmsg=0 votingrule=0 qc2=0
...unchanged at 901, all counters 0, for the remainder of the run...
```

* The chain stopped dead at block 901 and never advanced again (the v1→v2 switch is at 900, so
  901 is the first block whose votes the v2 engine must accept).
* Both geth nodes logged the rejection once per round for the rest of the run:
  `vote message round N too far from current round N` — with `N` and `current round N` being the
  *same* number, which is the tautology showing itself in the logs. It appears verbatim in a unit
  test with Issue 1 reverted, which is the clearest proof the guard is a tautology rather than a
  real range check:

  ```
  --- FAIL: Test1330_SendVote_NoLatchOnLocalDrop (0.01s)
      sendVote retry should succeed once the snapshot includes the signer:
      vote message round 6302 too far from current round 6302
  ```
* Vote/QC counters on both geth nodes stayed at zero for the whole run: `collected vote=0`,
  `threshold reached=0`, `QC created=0`.
* Round timeouts still worked (`TC processed successfully` kept firing), so round numbers kept
  advancing — the network was alive but structurally incapable of making progress, which is why
  the failure looks like a hang rather than an error.
* The four nodes did not stay in agreement: the two legacy nodes and the two geth nodes ended up
  on different block-901 hashes (five competing block-901 hashes were visible across the logs).

**Classification: LIVENESS.** The chain stops. Nothing unsafe is *produced* — no false QC is
formed — the chain simply cannot add blocks.

**The concrete failure.** An operator deploys this build; it runs fine for 15 minutes (blocks
1–899, v1, no voting at all), then stops permanently at the v1→v2 switch with no recognisable
error. It is not even a clean halt: the validators disagree about block 901, so the network
splits into a stalled half and an in-future half. The first hypothesis an operator will have is
"the upgrade or the new validator set is misconfigured"; the real cause is three characters of
boolean logic in the vote path.

### Issue 2 — the quorum threshold comparison is inverted (silent; masked)

* **File / line:** `vote.go:140`, in `voteHandler`
* **Found by:** reading the threshold arithmetic against the §3 definition
  (`4 validators × 0.667 = 2.668 → 3 votes needed`). I did not get this from a log message —
  a run never reveals it on its own.

**Root cause.** The right-hand side is the quorum *requirement* (2.668 here). The left-hand side
is the number of votes actually collected. "The threshold is reached" means the count is **at or
above** the requirement; the code asserts the count is **at or below** it. By the time this line
runs, `x.votePool.Add` has already stored the vote, so `numberOfVotes >= 1`, and `1 <= 2.668` is
true. The condition is therefore true for *every single vote*.

**Protocol rule it breaks.** §3: "Enough is `validators × certificateThreshold`, rounded up."
A QC may only be assembled once that many votes exist. As written, the code claims the threshold
is met on the first vote.

**Why it produced no observable symptom.** The inverted test does not produce a wrong QC, because
a second, correct check further down re-tests `len(validSignatures) < MasternodesLen*certThreshold`
at `vote.go:295` and returns early. The QC path is entered far too often, but no premature
certificate is ever emitted and the chain still produces QCs continuously. The only traces are a
misleading log line — `[voteHandler] Vote threshold reached votes=1 threshold=2.668` — and wasted
work: every vote triggers a block lookup, `VerifyBlockInfo` and a full pool re-verification, making
the per-block cost O(votes²) instead of O(votes).

Evaluating the exact expression against this network's parameters makes the inversion
unambiguous (`MasternodesLen=4`, `CertThreshold=0.667`, so `required = 2.668`, quorum 3):

```
votes  | BUGGY  votes <= required | FIXED  votes >= required | correct?
-------+------------------------+------------------------+---------
1      | true                   | false                  | buggy WRONGLY says quorum reached
2      | true                   | false                  | buggy WRONGLY says quorum reached
3      | false                  | true                   | both correct
4      | false                  | true                   | both correct
```

The buggy form reports the threshold reached at one and two votes and reports it *not* reached at
the three votes that actually constitute a quorum — exactly inverted.

Note the two bugs mask each other: with Issue 1 present, no vote ever reaches line 140, so
Issue 2 is completely invisible. Fixing only Issue 1 exposes it.

**Classification: neither liveness nor safety — in this configuration.** The redundant correct
check at `vote.go:295` prevents any protocol-level violation. It is a latent correctness and
robustness defect rather than a live one: it is one refactor away from being a real safety bug
(if the second check were consolidated into the first, as it naturally would be, the engine would
start emitting QCs from a single signature), and it silently inflates per-vote cost.

### Issue 3 — the one-vote-per-round guard is inverted (SAFETY)

* **File / line:** `vote.go:325`, in `verifyVotingRule`
* **Found by:** reading the function against §3 voting rule 1, and confirmed by the failing
  `TestNoDoubleVoteInSameRound`. The brief notes this one is not meant to be caught from a running
  network — and indeed a network in this state looks completely healthy.

**Root cause.** `highestVotedRound` is the engine's memory of the last round in which it put a
vote on the wire: `sendVote` latches `x.highestVotedRound = x.currentRound` (`vote.go:226`)
immediately before broadcasting, and only if the local handler accepted the vote. The rule the
guard must express is "I may vote only in a round strictly *greater* than any round I have
already voted in." The pre-fix test refuses only when `currentRound < highestVotedRound`, i.e.
when the node is *behind* — and it explicitly **permits** `currentRound == highestVotedRound`.
That equality case is precisely equivocation: the node already signed a block at this round, and
is now being offered a different block at the same round, and it says yes.

**Protocol rule it breaks.** §3 voting rule 1: "A validator votes at most once per round. Signing
two different blocks at the same round is called **equivocation**. It is the one thing a BFT
protocol exists to prevent, because it is what allows two different blocks to both look
accepted." It also destroys the reason the threshold is 2/3 rather than any smaller number (§3):
"any two groups that large must overlap in at least one validator, and an honest validator will
not vote for both." An honest validator that votes twice is exactly the overlap that is supposed
to make two conflicting quorums impossible.

**Evidence.** No runtime symptom — with this bug alone the network passes every check, because a node
that double-votes still produces a perfectly good chain. It is visible in exactly two places:

1. `TestNoDoubleVoteInSameRound` fails before the fix and passes after. With the guard reverted to
   `<`, the test reports:

   ```
   --- FAIL: TestNoDoubleVoteInSameRound (0.00s)
       equivocation_test.go:70: EQUIVOCATION: node already voted in round 42 and was allowed to
       vote again in round 42 on a different block. A validator must vote at most once per round;
       allowing a second vote lets two conflicting certificates form at the same round.
   ```

2. Static reading of the latch/guard pair (`vote.go:226` vs `vote.go:325`).

A control run also confirms the guard is load-bearing rather than decorative: with the guard
reverted to `<` on a live network, the log line `[verifyVotingRule] Already voted this round`
fired **0** times in 268 QCs, versus 314 times with the corrected `<=`. The buggy build has no
same-round protection in practice at all.

**Classification: SAFETY.** The chain keeps running; the guarantee it exists to provide no longer
holds.

**The concrete failure.** Nothing happens until it is exploited. If one validator is faulty or
double-signs, two different blocks sealed for the same round each reach three signatures, and
two conflicting QCs exist at the same round. Nodes that accepted the first treat their chain as
final; nodes that accepted the second do the same, and no later round can resolve it — that is
what a QC means. On a 4-validator network with quorum 3 this needs only **one** misbehaving
validator, where the protocol's tolerance is supposed to be ⌊(n−1)/3⌋ = 1 *for free* — the
equivocation rule is what makes that tolerance real.

---

## 2. Code changes

`go-ethereum/consensus/XDPoS/engines/engine_v2/vote.go` — 11 insertions, 5 deletions, all three
fixes inside that one file:

```diff
diff --git a/go-ethereum/consensus/XDPoS/engines/engine_v2/vote.go b/go-ethereum/consensus/XDPoS/engines/engine_v2/vote.go
--- a/go-ethereum/consensus/XDPoS/engines/engine_v2/vote.go
+++ b/go-ethereum/consensus/XDPoS/engines/engine_v2/vote.go
@@ -85,8 +85,11 @@ func (x *XDPoS_v2) VoteHandler(chain consensus.ChainReader, voteMsg *types.Vote)
 }
 
 func (x *XDPoS_v2) voteHandler(chain consensus.ChainReader, voteMsg *types.Vote) error {
-	// Check round
-	if voteMsg.ProposedBlockInfo.Round != x.currentRound || voteMsg.ProposedBlockInfo.Round != x.currentRound+1 {
+	// Check round: accept the current round or the one after it, reject anything else.
+	// The two comparisons must be ANDed -- with || the condition holds for every
+	// round (no integer equals both n and n+1) and every vote is rejected, so no
+	// quorum can ever form and the chain stops at the v1->v2 switch.
+	if voteMsg.ProposedBlockInfo.Round != x.currentRound && voteMsg.ProposedBlockInfo.Round != x.currentRound+1 {
 		return &utils.ErrIncomingMessageRoundTooFarFromCurrentRound{
 			Type:          "vote",
 			IncomingRound: voteMsg.ProposedBlockInfo.Round,
@@ -134,7 +137,7 @@ func (x *XDPoS_v2) voteHandler(chain consensus.ChainReader, voteMsg *types.Vote)
 
 	// Check threshold using per-round config (fix #63)
 	certThreshold := x.config.V2.Config(uint64(voteMsg.ProposedBlockInfo.Round)).CertThreshold
-	thresholdReached := float64(numberOfVotes) <= float64(epochInfo.MasternodesLen)*certThreshold
+	thresholdReached := float64(numberOfVotes) >= float64(epochInfo.MasternodesLen)*certThreshold
 
 	if thresholdReached {
 		log.Info("[voteHandler] Vote threshold reached",
@@ -318,8 +321,11 @@ func (x *XDPoS_v2) onVotePoolThresholdReached(chain consensus.ChainReader, poole
 
 // verifyVotingRule checks HotStuff voting rules
 func (x *XDPoS_v2) verifyVotingRule(chain consensus.ChainReader, blockInfo *types.BlockInfo, quorumCert *types.QuorumCert) (bool, error) {
-	// Haven't voted this round yet?
-	if x.currentRound < x.highestVotedRound {
+	// Haven't voted this round yet? The round we already voted in must be
+	// refused too, so the test is <= and not <: a second block offered at
+	// highestVotedRound is equivocation, and two conflicting certificates at
+	// one round is exactly what the 2/3 quorum rule exists to prevent.
+	if x.currentRound <= x.highestVotedRound {
 		log.Info("[verifyVotingRule] Already voted this round",
 			"currentRound", x.currentRound,
 			"highestVotedRound", x.highestVotedRound)
```

**Why each change fixes the cause rather than the symptom.** All three are inversions of a single
comparison; none of them touches round advancement, timeouts, the validator set, or any
verification path, so none can be a workaround.

| # | Change | Effect |
|---|---|---|
| 1 | `\|\|` → `&&` | The condition is now false exactly for the rounds the engine should accept (`n`, `n+1`). Valid votes reach `x.votePool.Add`, so quorums form. |
| 2 | `<=` → `>=` | The QC path is entered when the requirement is met, not before, which also removes the O(votes²) pool re-verification per block. |
| 3 | `<` → `<=` | The guard now refuses the round the node already voted in — the only case the latch at `vote.go:226` exists to remember — so a second signature is never produced rather than produced and detected later. |

I deliberately did **not** touch the separate check at `vote.go:295`: it is correct, and with the
first comparison fixed it becomes a harmless belt-and-braces guard rather than the only thing
preventing a 1-signature QC.

All three were also compared against upstream `XinFinOrg/XDPoSChain` (`master` and tag `v1.6.0`),
which the brief explicitly allows. Upstream has `(R != n) && (R != n+1)`,
`numberOfVotesInPool >= MasternodesLen*certThreshold`, and
`if x.currentRound <= x.highestVotedRound` respectively — all three agree with these fixes, and
upstream also latches `highestVotedRound = currentRound` in `sendVote`, matching this fork.

Two things in this file look wrong but are **not** seeded defects, and I left both alone:

* `sendVote` feeds its own vote through `x.voteHandler` and only latches `highestVotedRound`
  after that succeeds, instead of latching first. This looks backwards, but it is a deliberate fix
  for a production incident described in the comment at `vote.go:212` ("net5151 block 8099"), and
  it is pinned by `Test1330_SendVote_NoLatchOnLocalDrop`. Latching early would reintroduce a
  liveness bug, and it is not required for Issue 3.
* `verifyVotingRule` also takes a `chain` argument and performs `isExtendingFromAncestor` /
  lock-QC checks — the second §3 voting rule (only vote for a block extending the lock unless it
  carries a higher-round QC). That rule is implemented correctly; I found no defect in it.

---

## 3. Verification

### How the network was run

Full clean cycle per `RUNBOOK.md` §6 — stop, wipe, re-stamp, restart, with **my own build**
(`build/bin/geth`, `1.17.5-xdc.8`, git `ee93299917bdc4070d26c0917c7b382ced6f447e`,
md5 `bbc3ed6330a72e90a9fa475a7915f99c`, which is the binary the launcher accepted):

```
pkill -f 'bin/oldxdc'; pkill -f "$GETH_BIN"; sleep 3     # stop everything
./reset.sh                                               # wipe chain data + keystores
./configure-exercise-net.sh                              # stamp parameters, init legacy nodes
GETH_BIN=<build>/build/bin/geth ./run-exercise.sh        # 4 validators, 2 legacy + 2 geth
```

Node processes started fresh at 19:47:52 and the chain was at block 18 fifty seconds later, i.e.
this was a run from block 0, not a continuation. Raw collector output is reproduced in
[Appendix A](#appendix-a--raw-collector-output-clean-fixed-run); node logs are in
`ItWorksinMyLocal/nodes/exercise-logs/`.

It takes ~15 min to reach the switch at block 900. To watch the interesting part live:

```
tail -f nodes/exercise-logs/geth1.log | grep -E 'Successfully created QC|TC processed|Already voted'
```

Two harness gotchas that silently produce misleading data if you skip them — both cost me a wrong
measurement, so they are worth stating:

* **Stop the nodes before `reset.sh`.** `reset.sh` only deletes data directories, so run against
  live nodes they keep serving the old chain while the new processes die on a port conflict. My
  first attempt skipped the `pkill`, which made an early control experiment measure the *old*
  build; I discarded it and redid it. Confirm a genuinely new run with
  `ps -eo pid,lstart,comm | grep geth` and a height starting near zero, not just that RPC answers.
* **Do not revert `genesis.json`.** It is generated state. Reset to the committed default and the
  masternode set goes with it, so the chain halts at 899 with
  `Block sealing failed err=unauthorized` — no node is a masternode. `configure-exercise-net.sh`
  will not repair that, because it re-stamps `extraData` and the parameters but not the
  BlockSigners contract storage; `setup.sh --new 4 --no-run` must be re-run first. (This is a
  discrepancy with RUNBOOK §6, which says `setup.sh` need not be re-run between runs — true only
  while `genesis.json` keeps its generated state.)

The run left running at the end of this work is a second independent confirmation on a freshly
generated validator set (`setup.sh --new 4`, so different keys from the run above). It reproduces
every figure: 1.317 s/block, 52/51/49/48 across 200 blocks, ~1 QC per post-switch block, zero
signature drops, and identical block hashes on all four nodes.

### What the run showed

The clean run passed every check in `CANDIDATE-BRIEF.md` §4. Measured on that run: the chain
advanced past the switch on all four nodes in agreement; blocks 1–899 were all produced by the
legacy pair, confirming the geth nodes contribute nothing before the switch; the block interval
stayed at 1 s across the switch with four producers at 51/50/50/49 over a 200-block window; both
geth nodes voted continuously with zero signature drops and zero `sendVote` errors; QCs formed at
roughly one per post-switch block with no gap; the equivocation guard fired 314 times refusing
same-round double votes; and all four nodes returned the same hash at the same height.

The verbatim collector output for all of this is in
[Appendix A](#appendix-a--raw-collector-output-clean-fixed-run).

One result is not clean and I am not going to average it away. Eight of 355 post-switch intervals
were 20 s rather than 1 s (97.7% were exactly 1.000 s, mean 1.428 s). The 8 long gaps match the
run's 8 `TC processed successfully` round-timeout events one-to-one: 20 s is the protocol's two
10 s countdown steps, not a mining delay. They occur when two different blocks are proposed for
the same round, so the leader's block cannot reach 3 votes and the round expires.

To establish whether my fix caused those, I ran a control — the same tree with only the Issue 3
guard backed out to the buggy `<`, rebuilt, reset, and re-run from block 0:

```
fixed  (<=): 347/355 intervals = 1s (97.7%), 8 round timeouts, 314 guard hits
control (< ): 258/258 intervals = 1s (100%),  0 round timeouts,   0 guard hits
```

So the timeouts track the restored one-vote-per-round rule: with the guard at the buggy `<` they
are absent, with `<=` they appear. The mechanism I *can* demonstrate from the logs is that the
affected rounds are ones where two different blocks were proposed, so neither reaches 3 votes
before the round expires; beyond that, why two proposals arise in a minority of rounds is a
hypothesis about code outside `vote.go` (the miner's candidate build), not something I verified,
so I leave it as an observation rather than a finding. What the control run does establish is
that the buggy build resolved exactly those competing rounds by letting a validator sign a
*second* block in a round it had already voted in — precisely the equivocation Issue 3 exists to
prevent. I did not paper over the timeouts by reverting the guard or by touching anything outside
`vote.go`.

### Unit tests

```
$ cd go-ethereum && go test -count=1 ./consensus/XDPoS/engines/engine_v2/
ok  	github.com/ethereum/go-ethereum/consensus/XDPoS/engines/engine_v2	0.424s

$ go test -count=1 ./consensus/XDPoS/... ./eth/bft/...
ok  	github.com/ethereum/go-ethereum/consensus/XDPoS	0.029s
ok  	github.com/ethereum/go-ethereum/consensus/XDPoS/engines/engine_v2	0.450s
ok  	github.com/ethereum/go-ethereum/eth/bft	0.016s
```

Before the fixes, the same command failed on two tests, and each one is a real defect in
`vote.go` rather than a bad test:

* `TestNoDoubleVoteInSameRound` — the equivocation guard (Issue 3). The no-double-vote rule is a
  code property, not a log line, and this is the test that pins it.
* `Test1330_SendVote_NoLatchOnLocalDrop` — a symptom of Issue 1. `sendVote` latches the voted
  round and then feeds its own vote through `voteHandler`; with the round check rejecting
  everything, that local vote was dropped, and the test observed the retry path being blocked.

I did not edit any test. Also run: `gofmt -l` (clean), `go vet ./consensus/XDPoS/engines/engine_v2/`
(clean), and `make geth`.

---

## 4. Short summary

**What I learned.**

* The useful discipline in this exercise was separating *the chain is producing blocks* from *the
  implementation is correct*. A build with a tautological vote-round guard still runs v1 happily
  for 15 minutes, and a build that permits equivocation looks healthier by every runtime metric
  than the fixed one. Only the protocol rules (§3) and the unit tests catch those.
* Two of the three defects were invisible in combination: Issue 1 masked Issue 2 completely,
  and Issue 3 only ever shows as *absence* of refusals. A green network after fixing one bug is
  not evidence the file is clean — the audit step (brief §6.6) is what finds the rest.
* Comparing against upstream `XDPoSChain` was the fastest confirmation available: all three
  inversions are single-token divergences from code that is otherwise byte-identical.

**Limitations and confidence.**

* I am confident I found the defects the brief planted: each is a one-token boolean inversion, all
  three contradict §3 directly, all three match upstream `XDPoSChain` on `master` and `v1.6.0`, and
  the two unit tests that fail on the unmodified tree both resolve to this file. I would be
  surprised if a fourth existed in an 800-line file whose every consensus-relevant comparison I
  checked against upstream or §3 — but I did not line-by-line diff all 410 lines, and I did not
  review `sendVote`'s signing and broadcast logic, `isExtendingFromAncestor`, or `processQC` as
  carefully as the three I changed.
* The vote-equality check in `verifyVotingRule` (`blockInfo.Round != x.currentRound`) and the
  `lockQuorumCert`/ancestor checks (the second §3 voting rule) I read but did not try to break.
* Numbers come from a 4-validator network on a single 4-core machine with all four nodes logging
  at DEBUG (~200 MB of log per geth node per 40 minutes, load average ~15). Absolute block timing
  is not representative of production, and the node starvation it causes is the likely aggravator
  of the round timeouts.
* The QC figures depend on how the log is counted; `collected_vote` counts vote-handler
  invocations, including gossip re-deliveries, so it is not a vote count. The QC-to-block ratio
  (~1:1) and the timeout-to-gap correspondence (8:8) are the numbers I would stand behind.
* The network is left **running** on a freshly generated validator set, past the switch and
  healthy, so the result can be inspected directly. All the figures in §3 come from the clean run
  whose raw output is in [Appendix A](#appendix-a--raw-collector-output-clean-fixed-run); the live
  run reproduces them (1.317 s/block, four producers at 52/51/49/48 over 200 blocks, ~1 QC per
  post-switch block, 0 signature drops, identical hashes on all four nodes).

## Appendix A — raw collector output, clean fixed run

Verbatim collector output from the clean fixed run described in §3. This is the primary evidence
for every figure quoted there.

```
===== AFTER FIX: verification evidence =====
date: 2026-09-27T14:40:37Z

--- E1/E2: heights on all 4 nodes (t0) ---
  8611 {"jsonrpc":"2.0","id":1,"result":"0x4c5"}
  8612 {"jsonrpc":"2.0","id":1,"result":"0x4c5"}
  8615 {"jsonrpc":"2.0","id":1,"result":"0x4c5"}
  8616 {"jsonrpc":"2.0","id":1,"result":"0x4c5"}
  ... sleeping 30s ...
--- E1/E2: heights on all 4 nodes (t+30s) ---
  8611 {"jsonrpc":"2.0","id":1,"result":"0x4e3"}
  8612 {"jsonrpc":"2.0","id":1,"result":"0x4e3"}
  8615 {"jsonrpc":"2.0","id":1,"result":"0x4e3"}
  8616 {"jsonrpc":"2.0","id":1,"result":"0x4e3"}

--- E4: is the chain still growing past 900? ---
  8611 height 1251
  8612 height 1252
  8615 height 1252
  8616 height 1252

--- E5: block interval, 60 blocks apart ---
  block 1132 ts=1790519929   block 1192 ts=1790520008   -> 1.317 sec/block

--- E6: block producers over the last 200 blocks ---
  window 1053..1252
  0x9c852ddc99470bc643f6adc1543e1738d52d592c  51
  0xed4a79e4a40a8e53e49d7f2c41a0088c15a19952  50
  0x249b0a277fdc4b1f28fa28687b60047ece8746ba  50
  0x80c23bc0daf9db22cf32b997ecd6991680b58dc9  49
  distinct producers: 4

--- E7/E8: vote and QC counters on both geth nodes ---
  geth1: collected_vote=40701 threshold_reached=354 qc_created=353 vote_sig_drops=0 sendVote_errors=0
  geth2: collected_vote=40995 threshold_reached=358 qc_created=353 vote_sig_drops=0 sendVote_errors=0

--- E9: equivocation guard (no same-round double vote) ---
  [verifyVotingRule] Already voted this round: 277

--- E10: same block hash at the same height on all 4 nodes ---
  checking height 0x4e6
  8611 0x4e6 0x47a3765004fca6d1652457075e79a01a25eda1b11eff3d883ddd80ad43a1444e 0x80c23bc0daf9db22cf32b997ecd6991680b58dc9
  8612 0x4e6 0x47a3765004fca6d1652457075e79a01a25eda1b11eff3d883ddd80ad43a1444e 0x80c23bc0daf9db22cf32b997ecd6991680b58dc9
  8615 0x4e6 0x47a3765004fca6d1652457075e79a01a25eda1b11eff3d883ddd80ad43a1444e 0x80c23bc0daf9db22cf32b997ecd6991680b58dc9
  8616 0x4e6 0x47a3765004fca6d1652457075e79a01a25eda1b11eff3d883ddd80ad43a1444e 0x80c23bc0daf9db22cf32b997ecd6991680b58dc9

=== E3: which validators produced blocks 1..899 (v1)? (tip=1256) ===
  0x0000000000000000000000000000000000000000 : 899 blocks
  geth-produced pre-switch blocks: 0  (expected 0)

=== E5: does the interval change AT the switch? ===
  880..899 (v1): {1: 19}
  901..920 (v2): {1: 18, 20: 1}

=== E5: full post-switch interval histogram ===
     1s :  347 (97.7%)
    20s :    8 (2.3%)
  intervals=355 mean=1.428s  exactly-1s share=97.7%

=== go test (fixed build, -count=1) ===
ok  	github.com/ethereum/go-ethereum/consensus/XDPoS/engines/engine_v2	0.424s
ok  	github.com/ethereum/go-ethereum/consensus/XDPoS	0.029s
ok  	github.com/ethereum/go-ethereum/eth/bft	0.016s

=== control experiment: equivocation guard reverted to '<' (Issue 3 fix backed out) ===
build md5 5ee925b7faa320889e479645c64dc769, fresh reset + run, tip 1159 (259 post-switch blocks)
  interval histogram: 1s = 258/258 (100.0%), mean 1.000s, 20s gaps = 0
  geth1: QC created = 268, TC processed (round timeouts) = 0, "Already voted this round" = 0
  vs fixed build over a comparable window: 8 round timeouts in 355 intervals (2.3%), 314 guard hits
```
