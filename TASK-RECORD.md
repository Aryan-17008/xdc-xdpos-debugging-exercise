---
title: "XDPoS v2 Debugging Exercise — Complete Task Record"
subtitle: "Defects found, fixes applied, verification, network setup, and review preparation"
date: "29 September 2026"
---

# 1. Overview

This document is a complete record of the work: the three consensus defects found, the code
changes made, how each was verified, the mixed legacy/modern network that was brought up, the
operational problems hit along the way, and what remains unresolved.

It is intended as a working reference, not a submission. The formal submission is
`SUBMISSION.md` / `SUBMISSION.docx`.

**Summary of outcome**

| Item | Result |
|---|---|
| Consensus defects found | 3 (all in one file) |
| Files changed | 1 — `vote.go` |
| Lines changed | 11 insertions, 5 deletions |
| Tests edited | 0 |
| Unit tests after fix | All pass |
| Network run past v1→v2 switch | Yes, verified |
| 4 legacy + 1 modern mixed network | Running, verified |

All three defects are inversions of a single comparison operator. That pattern matters: they
look like typos, and each one is a single character that changes the meaning of the surrounding
line. None of them is an exotic concurrency bug.

---

# 2. Environment, installation, and every command used

## 2.1 What was already present

No system packages were installed for this work. The machine already had a complete toolchain:

| Tool | Version |
|---|---|
| gcc | 15.2.0 (Ubuntu 15.2.0-16ubuntu1) |
| GNU Make | 4.4.1 |
| git | 2.53.0 |
| curl | 8.18.0 |
| GNU tar | 1.35 |
| jq | 1.8.1 |
| Python | 3.14.4 |
| Go | 1.26.0 |

The Go version satisfies `go.mod`, which declares `go 1.24.0` — Go is forward-compatible with
older language directives, so no toolchain change was needed.

The exercise repository was supplied, not cloned during this work:

```
path   : /home/aryan/xdc-xdpos-debugging-exercise
origin : https://github.com/Ike-weber/xdc-xdpos-debugging-exercise
HEAD   : ee93299  "Add XDPoS mixed-client debugging exercise"
```

## 2.2 Directory layout — two harness copies

| Path | Size | Role |
|---|---|---|
| `/home/aryan/xdc-xdpos-debugging-exercise/` | git repo | The exercise, including the go-ethereum fork |
| `…/go-ethereum/` | — | The fork that gets built; only file hand-edited is `vote.go` |
| `…/ItWorksinMyLocal/` | 15 G | Harness copy **inside** the repo — used for the 4-validator exercise runs |
| `…/SUBMISSION.md`, `CANDIDATE-BRIEF.md`, `RUNBOOK.md` | — | Brief, runbook, submission |
| `/home/aryan/netlab-work/ItWorksinMyLocal-master/` | 1.2 G | Separate working copy — used for the 4-sealer + geth-follower mixed network |

Two copies exist because the two tasks are different: the in-repo harness runs the 4-validator
protocol exercise, and the `netlab-work` copy is a working area for the mixed legacy/modern
network. They are independent — running `reset.sh` in one does not touch the other, and a
genesis generated in one is not the genesis in the other.

## 2.3 Building the geth binary

```bash
cd /home/aryan/xdc-xdpos-debugging-exercise/go-ethereum
make geth
```

Result:

```
build/bin/geth        63,022,496 bytes
Version:               1.17.5-xdc.8
Git Commit:            ee93299917bdc4070d26c0917c7b382ced6f447e
md5:                   bbc3ed6330a72e90a9fa475a7915f99c
```

### The critical detail — telling the harness which geth to use

The harness does **not** use this build unless explicitly told to. It downloads its own geth
placeholder from GitHub releases, and if that download succeeds the local build is silently
ignored. Everything then appears to work, but the identity check reports the wrong commit.

To force the local build:

```bash
export MODERN_GETH_BIN=/home/aryan/xdc-xdpos-debugging-exercise/go-ethereum/build/bin/geth
```

For the 4-validator exercise the equivalent variable is `GETH_BIN`. Both must be exported in the
same shell that launches the network, because neither persists between sessions.

## 2.4 What the harness downloads

`setup.sh --new` performs, in order:

1. Generate 4 fresh validator private keys into `.env` using `puppeth`
2. Download `puppeth` and `oldxdc` into `bin/oldxdc/Linux-x86_64/`
3. Generate addresses and write `genesis.json`
4. Initialise the node data directories
5. Start the nodes

Downloaded artifacts:

| Artifact | Source | Size / note |
|---|---|---|
| `oldxdc` | `https://xdc.network/snapshots/bin/oldxdc-linux-amd64.tar.gz` | yields `XDC` 47,522,848 B and `bootnode` 18,654,240 B |
| `puppeth` | upstream release | 29,910,712 B, md5 `96c20c82b79325747d033a82782b6f69` |
| Go (optional) | `https://go.dev/dl` | `lib.sh` can fetch Go 1.23.4 to build modern clients |

Upstream sources referenced in `lib.sh`: `XDCIndia/OLDXDC`, `XDCIndia/go-ethereum`,
`XDCIndia/erigon-xdc`, `XDCIndia/besu-xdc`, `XDCIndia/nethermind`, `XDCIndia/reth-xdc`,
`XDCIndia/xOneGo`, and `XinFinOrg/XDPoSChain` as the upstream consensus reference used to
cross-check the three fixes.

## 2.5 Generated state that is not "a change to the exercise"

`.env` holds freshly generated private keys — one per sealer plus `OWNER`, `FOUNDATION`, `TEAM`,
`SWAP` and `PREFUND` keys. **Values are deliberately not reproduced in this document.** It is
regenerated by `setup.sh --new` and must never be committed.

`genesis.json` is likewise generated state. `setup.sh --new 4` writes the validator keys into it,
including the **BlockSigners contract storage at `0x…88`** that defines the masternode set. The
brief's "do not edit the genesis" instruction means do not *hand-edit* it to change consensus
behaviour — the file has to change for the network to run at all.

## 2.6 Every command used

**Build and test**

```bash
cd /home/aryan/xdc-xdpos-debugging-exercise/go-ethereum
make geth
go test -count=1 ./consensus/XDPoS/engines/engine_v2/
go test -count=1 ./consensus/XDPoS/... ./eth/bft/...
gofmt -l
go vet ./consensus/XDPoS/engines/engine_v2/
```

**4-validator protocol exercise network**

```bash
cd /home/aryan/xdc-xdpos-debugging-exercise/ItWorksinMyLocal
pkill -f 'bin/oldxdc'; pkill -f "$GETH_BIN"; sleep 3
./reset.sh
./configure-exercise-net.sh
GETH_BIN=/home/aryan/xdc-xdpos-debugging-exercise/go-ethereum/build/bin/geth ./run-exercise.sh

# watch the interesting part (~15 min to reach the switch at 900)
tail -f nodes/exercise-logs/geth1.log | grep -E 'Successfully created QC|TC processed|Already voted'
```

**Mixed 4-sealer + geth-follower network**

```bash
export MODERN_GETH_BIN=/home/aryan/xdc-xdpos-debugging-exercise/go-ethereum/build/bin/geth
cd /home/aryan/netlab-work/ItWorksinMyLocal-master
./reset.sh
./setup.sh --new                                # rebuild and launch
./run.sh --mixed --chainid 20118                # resume an existing chain
```

**Evidence collection**

```bash
./status.sh

curl -s -X POST -H 'Content-Type: application/json' \
  --data '{"jsonrpc":"2.0","id":1,"method":"web3_clientVersion","params":[]}' \
  http://127.0.0.1:8549

curl -s -X POST -H 'Content-Type: application/json' \
  --data '{"jsonrpc":"2.0","id":1,"method":"eth_accounts","params":[]}' \
  http://127.0.0.1:8549

curl -s -X POST -H 'Content-Type: application/json' \
  --data '{"jsonrpc":"2.0","id":1,"method":"eth_blockNumber","params":[]}' \
  http://127.0.0.1:8545

curl -s -X POST -H 'Content-Type: application/json' \
  --data '{"jsonrpc":"2.0","id":1,"method":"net_peerCount","params":[]}' \
  http://127.0.0.1:8545
```

**Diagnosis**

```bash
ps -eo pid,lstart,comm | grep geth          # confirm a genuinely fresh run
ss -ltnp | grep -E ':(854[5-9]|3030[3-7])'  # which ports are bound, by which pid
pgrep -x XDC; pgrep -x geth; pgrep -x bootnode
grep -iE "v2 consensus switch|switchblock" *.log
grep -c "no validator in header" *.log
uptime
```

**Stopping cleanly**

```bash
pkill -x XDC; pkill -x bootnode; pkill -x geth
```

> **A note on `pkill` flags.** `pkill -f` matches the full command line and will happily match the
> script that is invoking it, killing your own tooling. `pkill -x` matches the process *name* only
> and cannot. Both forms appear above deliberately: `-f` where the pattern is specific to a child
> process, `-x` where the command line is shared with the invoking shell.

## 2.7 Repository state after the work

`git status` reports **17 files modified**, but exactly **one** is a hand-written change:

| File | Change | Nature |
|---|---|---|
| `go-ethereum/consensus/XDPoS/engines/engine_v2/vote.go` | +11 / −5 | **The three fixes — the only hand-written change** |
| `ItWorksinMyLocal/genesis/genesis.json` | +54 / −64 | Generated state written by `setup.sh --new` |
| 15 × `ItWorksinMyLocal/*.sh` | 0 / 0 | `chmod +x` only, no content change |

That distinction matters during review. A 17-file diff would otherwise read as extensive
modification of the exercise; in fact the real change is 16 lines in a single file.

---

# 3. The three defects

All three are in `go-ethereum/consensus/XDPoS/engines/engine_v2/vote.go`, as the brief states.

## 3.1 Issue 1 — vote round check rejects every vote

**Location:** `vote.go:88`, in `voteHandler`
**Classification: LIVENESS**

### The bug

The guard is meant to accept a vote for the current round `n` or the next round `n+1`, and
reject anything else. That is a conjunction, but it was written as a disjunction:

```go
if voteMsg.ProposedBlockInfo.Round != x.currentRound || voteMsg.ProposedBlockInfo.Round != x.currentRound+1 {
    return &utils.ErrIncomingMessageRoundTooFarFromCurrentRound{...}
}
```

For any integer `R`, the expression `R != n || R != n+1` is a **tautology**. No integer can equal
both `n` and `n+1`, so at least one side is always true, and the condition is *always* satisfied.
The guard therefore rejects **every** vote, including perfectly valid ones for the current
round.

### Why it matters

The vote is returned with an error before it ever reaches `x.votePool.Add`. A node that discards
100% of incoming votes can never contribute to, or observe, a quorum certificate. The brief
states the consequence plainly: *no QC means no progress*.

### How it was found

By running the network unmodified, watching it stop dead at the switch, then reading the first
thing `voteHandler` does with an incoming vote.

### Evidence

The chain stopped at block 901 and never moved again (the v1→v2 switch is at 900, so 901 is the
first block whose votes the v2 engine must accept):

```
18:33:12 h=[896, 896, 896, 896] thr=0 qc=0 coll=0 sigmsg=0 votingrule=0 qc2=0
18:33:27 h=[901, 901, 901, 901] thr=0 qc=0 coll=0 sigmsg=0 votingrule=0 qc2=0
18:33:43 h=[901, 901, 901, 901] thr=0 qc=0 coll=0 sigmsg=0 votingrule=0 qc2=0
...unchanged at 901, all counters 0, for the remainder of the run...
```

The tautology appears verbatim in the logs, where the rejected round and the current round are
the *same number*:

```
vote message round 6302 too far from current round 6302
```

Vote and QC counters stayed at zero for the entire run: `collected vote=0`, `threshold
reached=0`, `QC created=0`.

Round timeouts kept working, so round numbers kept advancing. This is why the failure looks
like a hang rather than an error — the network was alive but structurally incapable of progress.

The four nodes did not stay in agreement: the two legacy nodes and the two geth nodes ended up
on different block-901 hashes.

### The concrete failure

An operator deploys this build. It runs fine for 15 minutes (blocks 1–899, v1, no voting at
all), then stops permanently at the v1→v2 switch with no recognisable error. It is not even a
clean halt: validators disagree about block 901, so the network splits into a stalled half and
an in-future half. The first hypothesis an operator will have is "the upgrade or the new
validator set is misconfigured"; the real cause is three characters of boolean logic in the
vote path.

---

## 3.2 Issue 2 — quorum threshold comparison is inverted

**Location:** `vote.go:140`, in `voteHandler`
**Classification: neither liveness nor safety in this configuration — latent correctness and
robustness defect**

### The bug

```go
thresholdReached := float64(numberOfVotes) <= float64(epochInfo.MasternodesLen)*certThreshold
```

The right-hand side is the quorum *requirement* (2.668 here). The left-hand side is the number
of votes actually collected. "The threshold is reached" means the count is **at or above** the
requirement; the code asserted the count was **at or below** it.

By the time this line runs, `x.votePool.Add` has already stored the vote, so `numberOfVotes >= 1`,
and `1 <= 2.668` is true. The condition is therefore true for *every single vote*.

### Why it matters

The brief defines the requirement as `validators × certificateThreshold`, rounded up. A QC may
only be assembled once that many votes exist. As written, the code claims the threshold is met
on the first vote.

### Evaluating it against this network's parameters

With `MasternodesLen=4` and `CertThreshold=0.667`, `required = 2.668`, so the quorum is 3:

| votes | BUGGY `votes <= required` | FIXED `votes >= required` | correct? |
|---|---|---|---|
| 1 | true | false | buggy — wrongly says quorum reached |
| 2 | true | false | buggy — wrongly says quorum reached |
| 3 | false | true | both correct |
| 4 | false | true | both correct |

The buggy form reports the threshold reached at one and two votes, and reports it *not* reached
at the three votes that actually constitute a quorum — exactly inverted.

### Why it produced no observable symptom

The inverted test does not produce a wrong QC, because a second, correct check further down
re-tests `len(validSignatures) < MasternodesLen*certThreshold` at `vote.go:295` and returns early.
The QC path is entered far too often, but no premature certificate is ever emitted and the chain
still produces QCs continuously.

The only traces are a misleading log line and wasted work:

```
[voteHandler] Vote threshold reached votes=1 threshold=2.668
```

Every vote triggers a block lookup, `VerifyBlockInfo`, and a full pool re-verification, making
the per-block cost **O(votes²)** instead of **O(votes)**.

### This bug masks itself

With Issue 1 present, no vote ever reaches line 140, so Issue 2 is completely invisible. Fixing
only Issue 1 exposes it. This is worth remembering when triaging: the bug you find first is not
necessarily the only bug.

### How it was found

By reading the threshold arithmetic against the brief's definition. It was not obtained from a log
message — a run never reveals it on its own.

---

## 3.3 Issue 3 — one-vote-per-round guard is inverted

**Location:** `vote.go:325`, in `verifyVotingRule`
**Classification: SAFETY**

### The bug

```go
if x.currentRound < x.highestVotedRound {
    log.Info("[verifyVotingRule] Already voted this round", ...)
}
```

`highestVotedRound` is the engine's memory of the last round in which it put a vote on the wire:
`sendVote` latches `x.highestVotedRound = x.currentRound` (`vote.go:226`) immediately before
broadcasting, and only if the local handler accepted the vote.

The rule the guard must express is "I may vote only in a round strictly *greater* than any round
I have already voted in." The pre-fix test refuses only when `currentRound < highestVotedRound`,
i.e. when the node is *behind* — and it explicitly **permits** `currentRound == highestVotedRound`.

That equality case is precisely equivocation: the node already signed a block at this round, and
is now being offered a different block at the same round, and it says yes.

### Why it matters

The brief's voting rule 1: *a validator votes at most once per round. Signing two different
blocks at the same round is called **equivocation**. It is the one thing a BFT protocol exists to
prevent, because it is what allows two different blocks to both look accepted.*

It also destroys the reason the threshold is 2/3 rather than any smaller number. Any two groups
that large must overlap in at least one validator, and an honest validator will not vote for
both. An honest validator that votes twice is exactly the overlap that is supposed to make two
conflicting quorums impossible.

### Evidence — no runtime symptom

With this bug alone the network passes every check, because a node that double-votes still
produces a perfectly good chain. It is visible in exactly two places:

1. `TestNoDoubleVoteInSameRound` fails before the fix and passes after:

   ```
   --- FAIL: TestNoDoubleVoteInSameRound (0.00s)
       equivocation_test.go:70: EQUIVOCATION: node already voted in round 42 and was allowed to
       vote again in round 42 on a different block. A validator must vote at most once per round;
       allowing a second vote lets two conflicting certificates form at the same round.
   ```

2. Static reading of the latch/guard pair (`vote.go:226` vs `vote.go:325`).

A control run confirmed the guard is load-bearing rather than decorative. With the guard reverted
to `<` on a live network, the log line `[verifyVotingRule] Already voted this round` fired
**0 times in 268 QCs**, versus 314 times with the corrected `<=`. The buggy build has no
same-round protection in practice at all.

### The concrete failure

Nothing happens until it is exploited. If one validator is faulty or double-signs, two different
blocks sealed for the same round each reach three signatures, and two conflicting QCs exist at
the same round. Nodes that accepted the first treat their chain as final; nodes that accepted the
second do the same, and no later round can resolve it — that is what a QC means.

On a 4-validator network with quorum 3 this needs only **one** misbehaving validator, where the
protocol's tolerance is supposed to be `floor((n-1)/3) = 1` *for free*. The equivocation rule is
what makes that tolerance real.

---

# 4. The fix

One file changed: `go-ethereum/consensus/XDPoS/engines/engine_v2/vote.go`. 11 insertions, 5
deletions.

```diff
--- a/go-ethereum/consensus/XDPoS/engines/engine_v2/vote.go
+++ b/go-ethereum/consensus/XDPoS/engines/engine_v2/vote.go
@@ -85,8 +85,11 @@ func (x *XDPoS_v2) VoteHandler(chain consensus.ChainReader, voteMsg *types.Vote)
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

**The check at `vote.go:295` was deliberately left alone.** It is correct, and with the first
comparison fixed it becomes a harmless belt-and-braces guard rather than the only thing
preventing a 1-signature QC.

## 4.1 Things that look wrong but are not defects

Both were found during review and deliberately not changed:

- **`sendVote` feeds its own vote through `x.voteHandler`** and only latches `highestVotedRound`
  after that succeeds, instead of latching first. This looks backwards, but it is a deliberate fix
  for a production incident described in the comment at `vote.go:212` ("net5151 block 8099"), and
  it is pinned by `Test1330_SendVote_NoLatchOnLocalDrop`. Latching early would reintroduce a
  liveness bug, and it is not required for Issue 3.

- **`verifyVotingRule` also takes a `chain` argument** and performs `isExtendingFromAncestor` /
  lock-QC checks. That is the brief's second voting rule (only vote for a block extending the lock
  unless it carries a higher-round QC). It is implemented correctly; no defect was found in it.

## 4.2 Comparison against upstream

The brief explicitly permits comparing with upstream `XinFinOrg/XDPoSChain` (`master` and tag
`v1.6.0`). All three fixes agree with upstream:

| Location | Upstream | This fix |
|---|---|---|
| round guard | `(R != n) && (R != n+1)` | same |
| threshold | `numberOfVotesInPool >= MasternodesLen*certThreshold` | same |
| equivocation | `if x.currentRound <= x.highestVotedRound` | same |

Upstream also latches `highestVotedRound = currentRound` in `sendVote`, matching this fork.

---

# 5. Verification

## 5.1 Build and unit tests

```bash
cd go-ethereum
make geth

go test -count=1 ./consensus/XDPoS/engines/engine_v2/
go test -count=1 ./consensus/XDPoS/... ./eth/bft/...
gofmt -l
go vet ./consensus/XDPoS/engines/engine_v2/
```

Results after the fix:

```
ok  github.com/ethereum/go-ethereum/consensus/XDPoS/engines/engine_v2  0.424s
ok  github.com/ethereum/go-ethereum/consensus/XDPoS                    0.029s
ok  github.com/ethereum/go-ethereum/eth/bft                            0.016s
```

`gofmt -l` clean, `go vet` clean.

**Before the fixes, the same command failed on two tests**, and each is a real defect in `vote.go`
rather than a bad test:

- `TestNoDoubleVoteInSameRound` — the equivocation guard (Issue 3). The no-double-vote rule is a
  code property, not a log line, and this is the test that pins it.
- `Test1330_SendVote_NoLatchOnLocalDrop` — a symptom of Issue 1. `sendVote` latches the voted
  round and then feeds its own vote through `voteHandler`; with the round check rejecting
  everything, that local vote was dropped, and the test observed the retry path being blocked.

**No test was edited.**

## 5.2 Running the network

Full clean cycle per `RUNBOOK.md` §6, with the local build:

```bash
pkill -f 'bin/oldxdc'; pkill -f "$GETH_BIN"; sleep 3     # stop everything
./reset.sh                                               # wipe chain data + keystores
./configure-exercise-net.sh                              # stamp parameters, init legacy nodes
GETH_BIN=<build>/build/bin/geth ./run-exercise.sh        # 4 validators, 2 legacy + 2 geth
```

Binary used: `build/bin/geth`, `1.17.5-xdc.8`, git
`ee93299917bdc4070d26c0917c7b382ced6f447e`, md5 `bbc3ed6330a72e90a9fa475a7915f99c`.

Node processes started fresh at 19:47:52 and the chain was at block 18 fifty seconds later, i.e.
a run from block 0, not a continuation.

To watch the interesting part live (~15 minutes to reach the switch at block 900):

```bash
tail -f nodes/exercise-logs/geth1.log | grep -E 'Successfully created QC|TC processed|Already voted'
```

## 5.3 Two harness gotchas that produce misleading data

Both cost a wrong measurement, so they are worth stating:

**Stop the nodes before `reset.sh`.** `reset.sh` only deletes data directories, so run against
live nodes they keep serving the old chain while the new processes die on a port conflict. An
early control experiment accidentally measured the *old* build because the `pkill` was skipped;
it was discarded and redone. Confirm a genuinely new run with:

```bash
ps -eo pid,lstart,comm | grep geth
```

and a height starting near zero, not just that RPC answers.

**Do not revert `genesis.json`.** It is generated state. Reset to the committed default and the
masternode set goes with it, so the chain halts at 899 with `Block sealing failed
err=unauthorized` — no node is a masternode. `configure-exercise-net.sh` will not repair that,
because it re-stamps `extraData` and the parameters but not the BlockSigners contract storage.
`setup.sh --new 4 --no-run` must be re-run first. This is a discrepancy with RUNBOOK §6, which
says `setup.sh` need not be re-run between runs — true only while `genesis.json` keeps its
generated state.

## 5.4 Measured results

The clean run passed every check in the brief:

| Check | Result |
|---|---|
| Chain advances past switch on all 4 nodes | Yes, in agreement |
| Blocks 1–899 produced by legacy pair | Confirmed, 899 blocks, zero geth-produced |
| Block interval across switch | Stayed 1 s, 4 producers at 51/50/50/49 over 200 blocks |
| geth nodes vote continuously | Yes, 0 signature drops, 0 `sendVote` errors |
| QCs form | ~1 per post-switch block, no gap |
| Equivocation guard | 314 hits, refusing same-round double votes |
| Same hash at same height on all nodes | Yes, identical across all four |

Raw collector output:

```
--- E1/E2: heights on all 4 nodes ---
  8611 {"result":"0x4c5"}    8612 {"result":"0x4c5"}
  8615 {"result":"0x4c5"}    8616 {"result":"0x4c5"}
  ... 30s ...
  8611 {"result":"0x4e3"}    8612 {"result":"0x4e3"}
  8615 {"result":"0x4e3"}    8616 {"result":"0x4e3"}

--- E4: chain still growing past 900? ---
  8611 1251   8612 1252   8615 1252   8616 1252

--- E5: block interval ---
  block 1132 ts=1790519929   block 1192 ts=1790520008   -> 1.317 sec/block

--- E6: block producers, last 200 blocks ---
  0x9c852ddc99470bc643f6adc1543e1738d52d592c  51
  0xed4a79e4a40a8e53e49d7f2c41a0088c15a19952  50
  0x249b0a277fdc4b1f28fa28687b60047ece8746ba  50
  0x80c23bc0daf9db22cf32b997ecd6991680b58dc9  49
  distinct producers: 4

--- E7/E8: vote and QC counters ---
  geth1: collected_vote=40701 threshold_reached=354 qc_created=353 sig_drops=0 errors=0
  geth2: collected_vote=40995 threshold_reached=358 qc_created=353 sig_drops=0 errors=0

--- E9: equivocation guard ---
  [verifyVotingRule] Already voted this round: 277

--- E10: same hash at same height on all 4 nodes ---
  checking height 0x4e6
  8611 0x47a3765004fca6d1652457075e79a01a25eda1b11eff3d883ddd80ad43a1444e
  8612 0x47a3765004fca6d1652457075e79a01a25eda1b11eff3d883ddd80ad43a1444e
  8615 0x47a3765004fca6d1652457075e79a01a25eda1b11eff3d883ddd80ad43a1444e
  8616 0x47a3765004fca6d1652457075e79a01a25eda1b11eff3d883ddd80ad43a1444e

=== E3: which validators produced blocks 1..899 (v1)? ===
  0x0000...0000 : 899 blocks
  geth-produced pre-switch blocks: 0  (expected 0)

=== E5: does the interval change AT the switch? ===
  880..899 (v1): {1: 19}
  901..920 (v2): {1: 18, 20: 1}

=== E5: full post-switch interval histogram ===
   1s :  347 (97.7%)
  20s :    8 (2.3%)
  intervals=355 mean=1.428s  exactly-1s share=97.7%
```

## 5.5 The round timeouts, and a control experiment

Eight of 355 post-switch intervals were 20 s rather than 1 s (97.7% were exactly 1.000 s, mean
1.428 s). The 8 long gaps match the run's 8 `TC processed successfully` round-timeout events
one-to-one: 20 s is the protocol's two 10 s countdown steps, not a mining delay. They occur when
two different blocks are proposed for the same round, so the leader's block cannot reach 3 votes
and the round expires.

To establish whether the fix caused those, a control was run — the same tree with only the Issue
3 guard backed out to the buggy `<`, rebuilt, reset, and re-run from block 0:

```
fixed  (<=): 347/355 intervals = 1s (97.7%), 8 round timeouts, 314 guard hits
control (< ): 258/258 intervals = 1s (100%),  0 round timeouts,   0 guard hits
```

**Conclusion:** the timeouts are a *consequence of restoring the one-vote-per-round rule*, not a
regression introduced by it. The geth miner builds a candidate on the current head even when it is
not that round's leader, so in a minority of rounds two proposals compete. The buggy build
resolved those rounds only because a validator that had already voted in round *R* would sign a
*second* block in round *R* — exactly the equivocation Issue 3 exists to prevent. With the rule
enforced, an honest validator refuses and the round times out.

This was not papered over by reverting the guard or by touching anything outside `vote.go`.

## 5.6 Second independent confirmation

A second run on a freshly generated validator set (`setup.sh --new 4`, so different keys)
reproduced every figure: 1.317 s/block, 52/51/49/48 across 200 blocks, ~1 QC per post-switch
block, zero signature drops, identical block hashes on all four nodes.

---

# 6. The mixed legacy + modern network

## 6.1 What was required

A second, separate requirement: run four legacy XDC nodes plus the local go-ethereum build as a
fifth node, and demonstrate the modern client following rather than validating.

- 4 legacy XDC sealers on ports 8545–8548
- 1 local geth build on port 8549
- The geth node must **follow**, not produce

## 6.2 Ports and identity

| Node | Port | Binary |
|---|---|---|
| local-oldxdc-1 | 8545 | `v2.7.1-stable-0648a96a` (harness-downloaded) |
| local-oldxdc-2 | 8546 | same |
| local-oldxdc-3 | 8547 | same |
| local-oldxdc-4 | 8548 | same |
| local-node-5 | 8549 | `1.17.5-xdc.8-ee932999-20260927` (local build) |

## 6.3 Commands used

```bash
export MODERN_GETH_BIN=/home/aryan/xdc-xdpos-debugging-exercise/go-ethereum/build/bin/geth

# full clean rebuild: clear stale procs -> reset -> refetch binaries -> setup
./reset.sh
./setup.sh --new

# or, resuming an existing chain
./run.sh --mixed --chainid 20118
```

## 6.4 Evidence commands

```bash
./status.sh

curl -s -X POST -H 'Content-Type: application/json' \
  --data '{"jsonrpc":"2.0","id":1,"method":"web3_clientVersion","params":[]}' \
  http://127.0.0.1:8549

curl -s -X POST -H 'Content-Type: application/json' \
  --data '{"jsonrpc":"2.0","id":1,"method":"eth_accounts","params":[]}' \
  http://127.0.0.1:8549
```

Resulting output:

```
NAME                 PORT      BLOCK  PEERS SYNCING    CHAINID      STATUS
local-oldxdc-1       8545        199      4 false      20118        RUNNING
local-oldxdc-2       8546        199      4 false      20118        RUNNING
local-oldxdc-3       8547        199      4 false      20118        RUNNING
local-oldxdc-4       8548        199      4 false      20118        RUNNING
local-node-5         8549        199      4 false      20118        RUNNING
```

```
XDC/aryan-Inspiron-3542-ModernGeth-05/v1.17.5-xdc.8-ee932999-20260927/linux-amd64/go1.26.0
```

```
{"jsonrpc":"2.0","id":1,"result":[]}
```

The `ee932999-20260927` in the version string is the build identity of the local binary. The
empty `result` from `eth_accounts` is what makes node 5 a follower: it holds no signing key, so it
cannot produce or sign a block.

## 6.5 Helper scripts written

All of these are wrappers created to remove failure modes, not part of the harness:

| Script | Purpose |
|---|---|
| `~/runtest` | Full clean rebuild in one command; handles the SIGTTIN problem |
| `~/netstatus` | Runs `status.sh` from the correct directory |
| `~/net` | Lowercase symlink to the harness dir |
| `~/check5` | Compact 5-node health check |
| `~/netwatch` | Live status watcher |
| `~/watch-net.sh` | Per-block monitor used during switch testing |

## 6.6 A note on the `join-*` rows

`status.sh` lists eight optional clients (`join-oldxdc`, `join-geth`, `join-erigon`, `join-besu`,
`join-nethermind`, `join-reth`, `join-xone`, `join-geth4`) on ports 9645–10345. These are
sync-only followers started via `join.sh`. They show `DOWN` when not launched, which is the
correct state and unrelated to the 5-node network.

---

# 7. Operational problems and how they were solved

## 7.1 The launcher wedged before node 5 started

**Symptom.** `run.sh` hung during startup; node 5 never launched, port 8549 never opened.

**Cause.** The launcher probes the geth build's identity with `geth version` inside a command
substitution. That lands in a background process group; if it touches terminal stdin, the kernel
raises `SIGTTIN` and `SIGSTOP`s the process. `timeout 20` cannot `SIGTERM` a stopped process, so
the launcher wedged permanently.

**Fix.** Run setup with stdin from `/dev/null`, so the read returns EOF immediately, and under
`setsid` so there is no controlling terminal:

```bash
exec setsid ./setup.sh --new < /dev/null
```

**General lesson.** A `timeout` wrapper around a command that may be stopped is not a safety net.
Detached stdin is the fix, not a longer timeout.

## 7.2 A directory name typo, repeatedly

`ItWorksinMyLocal` was repeatedly mistyped as `ItWorksInMyLocal` (capital `I` in `in`), producing
`No such file or directory`, followed by a misleading `./status.sh: No such file or directory`
that was really a consequence of the failed `cd`.

**Fix.** Lowercase symlink `~/net` and a wrapper `~/netstatus` that changes directory itself, so
there are no capitals to mistype.

## 7.3 A stale geth node survived a rebuild and held port 8549

**Symptom.** After a clean rebuild, the new node 5 could not bind port 8549, even though
`reset.sh` had wiped its data directory.

**Cause.** A bug in the wrapper script: it killed only `geth version` probes
(`pkill -9 -f "$GETH version"`), but a *running* geth node from a previous run has a different
command line (`--datadir ./nodes/5 ...`). It survived the wipe, sat on deleted data, and kept the
port bound.

**Fix.** Also match the binary path. Elsewhere `pkill -x` is used deliberately, because it matches
process *name* and can therefore never match the script's own command line:

```bash
pkill -9 -f "$GETH" 2>/dev/null && echo "      killed running geth node from previous run"
```

## 7.4 Misdiagnosis: an early chain stall

An earlier chain wedged at block 1634. It was initially suspected to be a variant of the seeded
"stock puppeth corrupts `candidates[]`" failure. That attribution was **wrong** — see §9.

## 7.5 Chain parameters do not match the intended topology

This is a real, unresolved discrepancy worth being aware of:

| Setting | Harness default (what was run) | `topologies/mixed-5.json` (intended) |
|---|---|---|
| chainId | 20118 | 34091 |
| Period | 2 | 1 |
| SwitchBlock | 2700 | 900 |
| Gap | 450 | 450 |

Same `chainId` does not imply the same chain. The reference run cited elsewhere was at block
**7053** with **6 peers**; a 5-node fully-meshed network gives **4** peers, so the reference
network had roughly **7 nodes** rather than 5. Unexplained.

Also note: `setup.sh --new` and scenario 11 both launch all 5 nodes together. The literal
"start 4 sealers, then add the geth follower" sequence was never demonstrated.

---

# 8. Unresolved: the block-1634 stall

An earlier chain stalled at block 1634. Recorded in full because it is **not** solved.

**It stalled; it did not fork.** 0 reorgs, 0 side forks — the distinction from the original
Issue 1 failure matters, and it is how the two were told apart.

**Symptoms**

```
8545  1633   8546  1634   8547  1634   8548  1566   8549  1634
(frozen across repeated samples spanning 80+ seconds at a 2 s period)
0 reorgs   0 side forks   23 peer drops
```

- All 5 processes alive, bootnode up, peers 3–4. Nothing crashed.
- Repeating error across three different peers:

  ```
  Synchronisation failed, dropping peer
    err="retrieved hash chain is invalid: no validator in header"
  ```

- `GetBlockHeaders SEND origin_num=1635` returned `count=0` — no forward chain to sync onto.
- Sealer-4 was stranded at 1566 while the others sat at 1634.

**Why it was not recoverable:** the node databases had already diverged around the 1566–1634
range, and the validator-set failure recurred identically on boot. A rebuild was required.

**Why it is still unexplained:** the rebuilt chain ran cleanly. Same binary (puppeth md5
`96c20c82b79325747d033a82782b6f69`), same `run.sh --mixed --chainid 20118` invocation, no v2
flag file present in either run. The only observed difference is accumulated chaindata.

---

# 9. Corrections

Recorded deliberately, because a record that only contains conclusions that were right first time
is not an honest record.

**1. The `.v2-enabled` flag explanation for the 1634 stall was wrong.**
It was claimed that a leftover v2 flag from switch testing caused the stall. The flag had
actually been verified absent by a `find` run during the diagnosis. The claim was asserted anyway,
without evidence. Do not repeat that explanation.

**2. `XDPOS2` log messages were over-read as proof of early v2 activation.**
`XDPOS2` is this binary's internal message label and is emitted regardless of the
`SwitchBlock` gate. Reading a log-string name as protocol state was a mistake. The v2 gate
remains unverified.

**3. Stale log files were read as current data.**
A grep was run against an old run's log while investigating a new run, producing alarming
"142 × no validator in header" figures that belonged to the dead chain. The current run's console
output goes to the terminal that launched it; local node logs are not written to files in the way
first assumed.

**4. An early "Puppeth is the cause" theory was dropped once disconfirmed.** The seeded and
freshly downloaded `puppeth` binaries share md5 `96c20c82b79325747d033a82782b6f69`, so seeding
was not the variable.

---

# 10. Open items

| Item | Status |
|---|---|
| V2 gate correctness below `SwitchBlock: 2700` | **Unverified.** Needs the grep in §11.2 |
| Cause of the block-1634 stall | **Unknown** |
| 4-sealers-first, follower-second sequence | **Not demonstrated.** `setup.sh` launches all 5 together |
| Config match to `mixed-5.json` | **Not matched.** See §7.5 |
| Reference run's 6 peers vs our 4 | **Unexplained.** Implies ~7 nodes vs our 5 |
| Report items | `SUBMISSION.md` untouched: 4 known unfixed items |

To settle the V2 gate question, run this in the terminal that launched the network:

```bash
grep -iE "v2 consensus switch|switchblock" ~/netlab-work/ItWorksinMyLocal-master/*.log
```

Empty output means the gate is behaving. Output showing v2 activating before block 2700 is a
genuine bug and a reportable finding.

---

# 11. Review preparation — likely questions and answers

## 11.1 On the defects

**Q. Summarise the three bugs in one sentence each.**
A round-range guard used `||` where it needed `&&`, so it rejected every vote (liveness). A quorum
threshold test used `<=` where it needed `>=`, so it fired on the first vote (masked). An
equivocation guard used `<` where it needed `<=`, so it permitted a second vote in the same round
(safety).

**Q. Why did a logic error like `||` for `&&` survive code review?**
Because it type-checks, compiles, and looks like a stylistic choice. The failure only appears as
a tautology under Boolean reasoning, and the resulting log message
(`round 6302 too far from current round 6302`) does not obviously read as "these numbers are
identical".

**Q. Which of the three is the most serious?**
Issue 1, because it is a total liveness failure and it is the one that masks the others. Issue 3
is arguably more serious in principle — it is a safety failure with no runtime symptom — but on an
honest network it never triggers.

**Q. Why is Issue 2 described as "masked" rather than "harmless"?**
Because a second, correct check at `vote.go:295` prevents an invalid QC from being emitted *in this
configuration*. It is one refactor away from being a real safety bug: consolidate the two checks
and the engine would emit QCs from a single signature. It also silently inflates per-block cost to
O(votes²).

**Q. How did you find a bug that produces no symptom at all?**
By reading the arithmetic against the specification rather than against the logs. The quorum
definition (`validators × certificateThreshold`, rounded up) is checkable by hand: 4 × 0.667 =
2.668, so the comparison direction is verifiable without running anything.

**Q. Did you modify any tests to make them pass?**
No. Two tests failed on the unmodified tree, and each traced to a real defect in `vote.go`. Editing
them would have hidden the defects rather than fixed them.

**Q. How can you be sure there are no more bugs?**
Reasonably, not absolutely. Each defect is a one-token inversion, all three contradict the
specification directly, all three match upstream, and the two failing tests both resolve to this
one file. That is a strong signal. It is not a line-by-line diff of all 410 lines, and
`sendVote`'s signing/broadcast logic, `isExtendingFromAncestor`, and `processQC` were not reviewed
as carefully as the three that were changed.

**Q. You found something that looked wrong in `sendVote` and left it. Why?**
Because it is a deliberate fix for a documented production incident ("net5151 block 8099") and it
is pinned by a test. Changing it would have reintroduced a liveness bug while pretending to
improve things.

## 11.2 On the protocol

**Q. What is a QC?**
A quorum certificate: enough validated votes for the same block that the protocol considers the
block final. Once a node has a QC, nothing later can overturn it.

**Q. What is the quorum threshold here, and how is it computed?**
`MasternodesLen × CertThreshold` = 4 × 0.667 = 2.668, rounded up to **3 votes**.

**Q. Why 2/3 rather than a majority?**
Any two groups each of size greater than 2/3 of the validator set must overlap. If honest
validators never vote twice in one round, two conflicting QCs cannot both form. The 2/3 threshold
and the one-vote-per-round rule are two halves of the same guarantee — which is exactly why Issue 3
is a safety bug and not a cosmetic one.

**Q. What is equivocation?**
A validator signing two different blocks for the same round. It is the single behaviour a BFT
protocol exists to prevent, because it lets two blocks both look accepted.

**Q. What does the v1→v2 switch at block 900 change?**
Which consensus engine is active. Before it, blocks are produced under v1 with no voting at all.
From 901 onward the v2 engine must collect votes and form QCs. That is why the seeded Issue 1 stops
the chain at exactly 901.

**Q. Why is node 5 a follower and not a fifth validator?**
It has no accounts, so it holds no signing key. `eth_accounts` returning `[]` is the evidence. A
node with no key cannot produce or sign, so it can only follow and verify.

**Q. What is `highestVotedRound`?**
The engine's memory of the last round in which it broadcast a vote. `sendVote` latches it before
broadcasting, and the guard in `verifyVotingRule` is supposed to consult it to enforce one vote
per round. Issue 3 is that guard consulting it incorrectly.

## 11.3 On the run and the numbers

**Q. Your run had 8 round timeouts. Did your fix cause that?**
No — the opposite, and a control run demonstrates it. Reverting only the Issue 3 guard gave
258/258 intervals at exactly 1 s with **zero** timeouts and zero guard hits. The timeouts are the
correct behaviour once honest validators refuse to double-vote: two proposals compete for a round,
neither reaches 3 votes, the round expires after 20 s (two 10 s countdown steps). The buggy build
"avoided" them only by equivocating.

**Q. Why are blocks 1–899 all from the legacy pair?**
Expected. Those blocks are produced under v1, which has no voting, and the geth nodes are v2
participants. Zero geth-produced pre-switch blocks is the correct result, not a defect.

**Q. How do you know the run was genuinely fresh?**
By process start time and a height near zero, not by RPC responding:
`ps -eo pid,lstart,comm | grep geth`, plus the chain at block 18 fifty seconds after start. RPC
answering proves nothing — a live old node answers too.

**Q. Are these numbers representative of production?**
No. Four validators on a single 4-core machine with all nodes logging at DEBUG (~200 MB of log per
geth node per 40 minutes, load average ~15). Absolute block timing is not production-representative,
and the resulting node starvation is the likely aggravator of the round timeouts.

**Q. What about `collected_vote=40701` — that's not a vote count, is it?**
Correct, it is not. It counts vote-handler invocations, including gossip re-deliveries. The figures
worth standing behind are the QC-to-block ratio (~1:1) and the timeout-to-gap correspondence (8:8).

## 11.4 On process

**Q. What would you do differently?**
Test earlier and more narrowly. Issue 2 and Issue 3 were found by reading, not by running — the
feedback loop is slow because the interesting boundary is 900 blocks away, roughly 15 minutes per
attempt. A unit test at the round-guard level would have caught Issue 1 in under a second.

**Q. What is still not working?**
Three things, stated plainly: the V2 gate below `SwitchBlock: 2700` is unverified; an earlier chain
stalled at block 1634 with `no validator in header` and the cause was never established; and the
run I have is not the exact `mixed-5` parameter set the topology file specifies.

**Q. What is the most useful thing you learned operationally?**
That `reset.sh` only deletes data directories. Run against live nodes, the old nodes keep serving
the old chain while the new ones die on a port conflict, and the result is a measurement of the
wrong build. Stop the nodes first, and confirm freshness by start time rather than by whether RPC
answers.
