---
title: "XDPoS v2 Debugging — Meeting Brief"
subtitle: "One page of facts, commands, and likely questions"
date: "29 September 2026"
---

# 1. The short version

Three consensus bugs in **one file** (`vote.go`). All three are single-character operator
inversions — `||` for `&&`, `<=` for `>=`, `<` for `<=`. The only hand-written change in the whole
exercise is **16 lines in that one file**.

| # | Bug | Where | Type | Visible? |
|---|---|---|---|---|
| 1 | Round guard used `\|\|` so it rejected **every** vote | `vote.go:88` | **Liveness** | Chain stops dead at block 901 |
| 2 | Quorum test used `<=` so it fired on the **first** vote | `vote.go:140` | Latent | Nothing — masked by a second correct check |
| 3 | Equivocation guard used `<` so it **allowed** a second vote per round | `vote.go:325` | **Safety** | Nothing — network looks perfectly healthy |

Fix: 11 insertions, 5 deletions, one file. No test edited, no network parameter changed, no
validator set touched, no verification path bypassed.

---

# 2. The three bugs, briefly

## Bug 1 — every vote rejected *(liveness)*

```go
// was: ||      should be: &&
if R != x.currentRound || R != x.currentRound+1 { return error }
```

Should accept round `n` or `n+1`. But `R != n || R != n+1` is a **tautology** — no integer equals
both `n` and `n+1`, so one side is always true and the condition always fires. Every vote is
dropped before reaching the pool, so no quorum certificate can ever form.

The giveaway is in the log: `vote message round 6302 too far from current round 6302` — the two
numbers are the *same*, which is the tautology showing itself.

Chain froze at 901. Counters stayed `collected_vote=0, qc_created=0` for the whole run.

## Bug 2 — quorum threshold inverted *(latent)*

```go
// was: <=      should be: >=
thresholdReached := float64(numberOfVotes) <= float64(MasternodesLen)*certThreshold
```

With 4 validators × 0.667 = 2.668, quorum is 3. But `1 <= 2.668` is true, so it claims the
threshold is met on the **first** vote — and reports it *not* reached at 3 votes, which is the
real quorum. Exactly backwards.

No visible symptom, because a second correct check further down (`vote.go:295`) stops an invalid
QC being emitted. But it's one refactor from being a real safety bug, and it made per-block cost
O(votes²) instead of O(votes).

**This bug was invisible until Bug 1 was fixed** — with no votes reaching that line, the code was
never executed.

## Bug 3 — equivocation allowed *(safety)*

```go
// was: <       should be: <=
if x.currentRound < x.highestVotedRound { refuse }
```

`highestVotedRound` is the engine's memory of the last round it voted in. `<` refuses only when
*behind*, and explicitly permits `currentRound == highestVotedRound` — meaning the node signs a
**second, different block in a round it already voted in**. That is equivocation, the single thing
BFT exists to prevent.

It also destroys *why* the threshold is 2/3: two 2/3 groups must overlap in a validator, and an
honest validator that votes twice *is* that overlap.

Zero runtime symptom — the chain looks perfect. Caught by reading the code and by one failing test.

---

# 3. Proof it works

```bash
cd /home/aryan/xdc-xdpos-debugging-exercise/go-ethereum
make geth
go test -count=1 ./consensus/XDPoS/... ./eth/bft/...
```

All pass. Before the fix, **two tests failed**, both tracing to real defects in `vote.go`:
`TestNoDoubleVoteInSameRound` (Bug 3) and `Test1330_SendVote_NoLatchOnLocalDrop` (Bug 1 symptom).

**Network run past the switch at 900:**

| Check | Result |
|---|---|
| Advances past switch, all 4 nodes agree | Yes |
| Blocks 1–899 from legacy pair | 899 blocks, 0 geth — correct |
| Block interval across switch | 1 s, unchanged |
| QCs formed | ~1 per block, no gaps |
| Equivocation guard | 314 hits |
| Same hash at same height, all nodes | Identical |

### The one result worth being honest about

8 of 355 post-switch intervals were 20 s instead of 1 s. A control run — same tree, only Bug 3's
guard reverted — settled it:

```
fixed  (<=): 347/355 intervals at 1s,  8 round timeouts, 314 guard hits
control (< ): 258/258 intervals at 1s,  0 round timeouts,   0 guard hits
```

So the timeouts are caused by **fixing** Bug 3. Two blocks get proposed for the same round,
neither reaches 3 votes, round expires. The buggy build only "avoided" them by double-voting.
The fix is correct; the timeouts are honest behaviour.

---

# 4. Commands

**Build and test**
```bash
cd /home/aryan/xdc-xdpos-debugging-exercise/go-ethereum
make geth
go test -count=1 ./consensus/XDPoS/... ./eth/bft/...
gofmt -l && go vet ./consensus/XDPoS/engines/engine_v2/
```

**Run the 4+1 network** (4 XDC sealers + your geth as follower)
```bash
export MODERN_GETH_BIN=/home/aryan/xdc-xdpos-debugging-exercise/go-ethereum/build/bin/geth
cd /home/aryan/netlab-work/ItWorksinMyLocal-master
./reset.sh
./setup.sh --new
```

> **Critical:** without `MODERN_GETH_BIN` the harness downloads *its own* geth and silently
> ignores your build. Everything looks fine — it just runs the wrong commit.

**Evidence**
```bash
./status.sh
curl -s -X POST -H 'Content-Type: application/json' --data '{"jsonrpc":"2.0","id":1,"method":"web3_clientVersion","params":[]}' http://127.0.0.1:8549
curl -s -X POST -H 'Content-Type: application/json' --data '{"jsonrpc":"2.0","id":1,"method":"eth_accounts","params":[]}' http://127.0.0.1:8549
```

Expected: five `RUNNING` rows on chainId 20118; version string ending `ee932999-20260927`;
`{"result":[]}` from `eth_accounts` (no key = follower, cannot produce).

**Stop**
```bash
pkill -x XDC; pkill -x bootnode; pkill -x geth
```

Use `-x`, not `-f` — `-f` matches the full command line and will kill your own script.

---

# 5. What to say if asked

**Why did nobody catch these?** They compile, they type-check, and `||` reads as a style choice.
The bug only appears under Boolean reasoning, and the error message doesn't obviously say "these
two numbers are identical".

**Which is most serious?** Bug 1 — total liveness failure, and it masks the other two. Bug 3 is
arguably worse in principle (safety, no symptom ever) but on an honest network it never fires.

**Are you sure there are no more?** Confident but not certain. Each is a one-token inversion, all
three contradict the spec directly, all three match upstream `XDPoSChain`, and both failing tests
resolve to this one file. But I didn't line-by-line diff all 410 lines.

**Why didn't you touch the odd-looking code in `sendVote`?** It's a deliberate fix for a
documented production incident ("net5151 block 8099"), pinned by a test. Changing it would
reintroduce a liveness bug.

**Why didn't you just delete the check at line 295?** It's correct. With Bug 1 fixed it becomes a
harmless second guard instead of the only thing preventing a 1-signature QC.

**What is a QC?** A quorum certificate — enough votes for the same block that it's treated as
final. Once accepted, nothing later overturns it.

**Why 2/3 quorum?** Any two groups that large must overlap in ≥1 validator. If honest validators
never vote twice per round, two conflicting QCs can't both form. The 2/3 rule and Bug 3 are two
halves of one guarantee.

**What was hardest?** Issue 2. It has no symptom at all and is invisible until Issue 1 is fixed —
you'd never find it by running the network.

---

# 6. Know these — don't get caught out

| Item | Status |
|---|---|
| The v2 switch at block 2700 | **Not verified.** Never reached on a surviving chain |
| A chain that stalled at block 1634 | **Cause unknown.** Not forked — stalled, with `no validator in header`. Needed a rebuild |
| 4-sealers-first, then add follower | **Not demonstrated.** The script launches all 5 at once |
| Is the config the one specified? | **No.** Harness uses `Period 2 / SwitchBlock 2700`; the topology file asks for `Period 1 / SwitchBlock 900` |
| Reference run showed 6 peers, ours 4 | **Unexplained.** 6 peers implies ~7 nodes vs our 5 |

If pushed on any of these, the honest answer is "not verified yet" — all four are unfinished, and
claiming otherwise would be worse than the gap.

**Two corrections I made along the way**, in case they come up: I once blamed a leftover v2 flag
for the stall when it had been verified absent, and I once read `XDPOS2` log labels as proof v2
activated early when it's just this binary's internal message name. Both were wrong and neither
should be repeated.

---

# 7. If asked to demo it live

```bash
export MODERN_GETH_BIN=/home/aryan/xdc-xdpos-debugging-exercise/go-ethereum/build/bin/geth
cd /home/aryan/netlab-work/ItWorksinMyLocal-master
./setup.sh --new
```

Takes ~90 s. Takes about **15 minutes** to reach block 900 where the interesting behaviour is, so
don't promise a live pass of the switch without starting it in advance.

Gotcha: `reset.sh` only deletes data. If you run it while nodes are live, the old nodes keep
serving the old chain and the new ones die on a port conflict — and you end up measuring the
wrong build. Stop first, and confirm freshness with `ps -eo pid,lstart,comm | grep geth` and a
height near zero.
