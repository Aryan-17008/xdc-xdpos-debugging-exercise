# XDC/XDPoS Implementation Status — 2026-11-03 (updated 2026-11-06)

Status snapshot of the XDC/XDPoS exercise fork (`xdc-xdpos-debugging-exercise`).
Code baseline: commits `ee93299` (exercise seed), `16f3833`, `20aba5c`
(all fork feature work). Everything after 20aba5c — consensus fixes, Phase 2
conformance surface, Phase 4 dry-run prep — is uncommitted in the working
tree per the standing commit rule.

---

## 1. Executive summary

| Item | Status |
|---|---|
| Debugging exercise (3 seeded vote.go defects) | Done, submitted |
| EIP-8141 Frame Transactions (type 0x06) | Implemented + devnet-verified (Phases 1 & 3) |
| EIP-8250 Keyed Nonces | Implemented + devnet-verified |
| EIP-8272 Recent Roots | NOT implemented — statically disabled, scope decision pending |
| Golden vectors | 3 replayable (canonical JSON pinned) + 2 negative |
| 4-sealer devnet (hegota-20118) | Running, sealing at target 2s, 4/4 lockstep |
| Reorg storm | Root-caused + fixed (echo loop) |
| Competing-mint stalls (residual) | Root-caused + fixed (vote-latch round skew), 2026-11-05 |
| "N consecutive epochs no stalls" | Soak instrumented (`scripts/devnet-soak.sh`), exit-criterion run pending |
| Phase 2 cross-client conformance | Reference-side COMPLETE 2026-11-06 (tx-JSON, observability, vectors, independent checker 16/16) |
| Phase 4 activation dry run | Staged locally (genesis + scripts + legacy binary); findings F1/F2 recorded |

**Total EIPs implemented: 2 (EIP-8141, EIP-8250).**

> Real-life example: this table is the dashboard of a car — speed, fuel,
> engine warnings. It tells you the car runs; the sections below are the
> mechanic's notes on how each part was repaired and test-driven.

---

## 2. The debugging exercise

Seeded-bug assignment. The repo ships a modified XDC geth fork with 3 planted
defects in `go-ethereum/consensus/XDPoS/engines/engine_v2/vote.go` (the
XDPoS 2.0 BFT voting code), plus a harness (`ItWorksinMyLocal/`) that builds
a 5-node devnet: 4 XDC sealers + our local geth build as a keyless 5th
follower.

XDPoS 2.0 in one paragraph: QBFT-style BFT. Per round, one masternode leader
mints a block; the others verify and send signed votes; when 2/3+ votes
collect, a Quorum Certificate (QC) forms and commits the block; everyone
advances a round. If no QC arrives within the timeout period, nodes exchange
timeout messages; 2/3+ timeouts form a Timeout Certificate (TC) and everyone
advances anyway. The seeded bugs broke pieces of that flow
(votes miscounted/misvalidated).

> Real-life example: a four-judge panel scoring a dive. One judge
> (the leader) calls the score first; the other three must each submit their
> scorecard; when at least 3 of 4 cards are in, the score is official
> (the QC). If the cards don't arrive within the time limit, the panel
> agrees by timeout to skip to the next dive. The planted bugs were judges
> miscounting or accepting forged cards.

Method: found by diffing behavior against upstream `XinFinOrg/XDPoSChain`;
fixed in-scope (only `vote.go` touched); verified with engine unit tests plus
a clean 5-node run where the follower syncs the whole chain but holds no key
(`eth_accounts` = []). Reported in `SUBMISSION.md` / `SUBMISSION.docx`.

---

## 3. EIP-8141 — Frame Transactions (type 0x06)

A new transaction type carrying a list of "frames" — sub-execution units —
instead of one monolithic call. Each frame specifies: target contract,
calldata, gas, value, a mode flag (who authorizes it), and an atomic-batch
flag.

> Real-life example: one checkout for a whole shopping cart instead of a
> separate payment per item. Today (legacy tx) buying 4 items means 4 card
> swipes; a frame tx is a single swipe that carries a list of 4 order lines.

### 3.1 Types & encoding
- `core/types/tx_frame.go`: `FrameTx` with frames[], signatures[],
  nonceKeys/nonceSeq, sender, recentRootReferences. RLP/JSON encoders plus an
  EIP-712-style signing scheme (`tx_frame_sig.go`).
- The signature hash commits to the signature-list STRUCTURE: entries must be
  pre-registered as placeholders by all parties before anyone signs; each
  signer then fills only its own entry in place. Appending entries after
  signing changes the hash → "invalid signature 0".

> Real-life example: a joint bank form with pre-numbered signature boxes.
> Both parties sign only in their own pre-printed box; if anyone adds a new
> box afterwards, the form's serial number changes and the bank rejects it.

### 3.2 Execution engine (`core/state_transition.go`)
Frames run in order within one tx. Two headline behaviors:

- **Atomic batches**: consecutive frames flagged atomic run as a unit. If one
  fails, all state writes roll back to the batch-start snapshot, the failing
  frame is marked status 0, the rest are marked status 2 (skipped, zero gas),
  and gas payment effects inside the rolled-back range are re-applied so the
  payer is charged correctly.
- **Payment approvals**: a frame can approve payment for other frames;
  `collectGasFromPayer` charges a designated sponsor instead of the sender,
  checking up front that the sponsor can cover gasLimit × feeCap (the trap
  that caused silent skips).

> The atomic batch is a "house purchase" contract —
> money transfer, title transfer, and key handover all sign at once or the
> whole deal unwinds; nobody keeps half a house. The skipped frames are the
> remaining movers who get told "deal's off, don't unload the truck"
> (status 2, zero cost). Sponsored payment is a company card — the employee
> (sender) initiates the purchase but the employer's account (payer) is
> charged, and the bank pre-checks the employer's credit limit before
> approving the card swipe.

### 3.3 New opcodes
APPROVE, TXPARAM, FRAMEDATALOAD/COPY, FRAMEPARAM, SIGPARAM. Frames use these
instead of plain CALL semantics; EOAs get "default code" so a plain wallet can
approve VERIFY frames. An expiry-verifier contract is preloaded via genesis
alloc.

> Real-life example: these are the new counter fittings in a renovated
> kitchen — the plumber (the frame) needs the new taps (opcodes) to work;
> a plain household member (an EOA wallet) still uses the standard tap
> (default code) without knowing plumbing.

### 3.4 Txpool & wallet RPC
- Frames validated/gossiped through the legacy pool with caps: MaxFrames ≤ 64,
  per-frame + per-signature intrinsic gas, blob txs rejected, Bogotá fork gate.
- `TransactionArgs` understands frame fields; keystore signs frame txs, so
  wallets construct them via normal JSON-RPC.
- 38 unit tests.

> Real-life example: the txpool is the departure lounge — tickets are checked
> (validation), oversized luggage is refused (caps), and passengers only
  board once the gate (the Bogotá fork) officially opens.

### 3.5 Phase 3 multi-sealer verification (hegota-20118, 4 sealers)
Reusable devnet via `ItWorksinMyLocal/run-hegota.sh` (RPC 8711–8714), drivers
`cmd/phase3e2e`, `cmd/mempoolload`, `cmd/keyede2e`. All results verified
on-chain, block-anchored, with 2-confirmation re-fetch (the network reorgs):

- **Atomic-batch revert**: frame statuses [1/100, 1/110932, 0/6, 2/0] exactly.
- **Payment accounting**: payer's balance delta == gasUsed × effectiveGasPrice
  to the wei (baseFee pinned at 12.5 gwei + 1 gwei tip).
- **Sponsored payment**: approver contract paid exactly gasUsed × price;
  sender paid 0.
- **Mempool load**: 20 transfers pool-accepted and all included in ONE block
  4s after the last submission.
- **Sealer restart/rejoin**: kill one sealer → chain continues at ~25s/block on
  3/4 → relaunch catches up in <30s and rejoins round-robin. Wrinkle found:
  the #801 fork-escape rewound the rejoiner 256 blocks PAST A FINALIZED block
  before self-healing — flagged for the mentor.

> Real-life example: "balance delta == gas × price to the wei" is like a
> taxi receipt that must equal exactly (meter reading × per-km rate) with no
> tip unaccounted; we verified the receipt to the cent. Block-anchored
> re-fetch is reading the receipt AFTER leaving the taxi zone, because on
> this network the meter can be re-run by a reorg.

---

## 4. EIP-8250 — Keyed Nonces

Independent nonce domains per key, so a nonce consumed in one context does
not bump the account's main nonce.

- `nonceKeys` selects domains; each key has a slot in a NonceManager contract
  (preloaded at genesis, `0x8250968C…51cB7`).
- A keyed tx consumes its key's slot, not the account nonce. Sequence value
  2^64−1 = single-use ("burn after reading").
- Txpool keeps a dedicated keyed set per sender with replacement rules
  (same nonce+key set, price bump).
- Devnet-verified: single-use keyed tx mined, slot holds the sentinel, account
  nonce untouched, replay rejected with "nonce key already used". Driver:
  `cmd/keyede2e`.

> Real-life example: hotel key cards. Your room card (key 0) and the gym
> pass (key 1) are swiped on independent counters at the front desk — using
> the gym doesn't change your room's card number, and losing your card
> doesn't lock the gym. Sequence value 2^64−1 is a one-time padlock: once
> the single-use key turns, the lock melts and any copy of the key is scrap
> metal ("nonce key already used").

Raw-construction rule: `NonceKeys: nil` = legacy domain (ordered vs account
nonce); `NonceKeys: [0]` = keyed domain (slot starts at 0, independent).
Building a raw tx with `[0]` + account nonce gets pool-rejected
"nonce too high".

> Real-life example: `nil` uses the main queue number machine at the bank;
> `[0]` opens a separate queue with its own numbering starting at zero.
> Presenting a main-queue number at the special-queue counter is rejected.

---

## 5. Golden vectors

`evidence/golden-vectors.json`: 3 replayable + 2 negative vectors (keyed
single-use, atomic batch, sponsored, plus the two silent-skip negative
cases). Raw txs are rebuilt hash-exact from field values by
`cmd/vectorrebuild` — necessary because `eth_getTransactionByHash` returns a
broken legacy-shaped view for type 0x06 (v/r/s zeroed, frames missing), so
raw reconstruction is the only trustworthy read-back.

Since 2026-11-06 each replayable vector also pins its **canonical RPC JSON
+ sha256** (`cmd/vectorjson` regenerates them from the raw tx, failing hard
on any hash mismatch). The serialization rule is recorded in the file's meta
so any future client knows the exact bytes it must match.

> Real-life example: vectors are the answer key for an exam every validator
> client must pass. The raw tx is the question, the expected receipt is the
> answer, and the sha256-pinned canonical JSON is the exact spelling and
> punctuation rubric — two students may know the right answer, but the
> rubric is what makes their papers byte-identical.

---

## 6. The five XDC-adaptation fixes

The EIP code was fine; the fork's glue to XDC consensus was broken. Five
fixes, all committed:

1. **Regenerated `gen_header_rlp.go`** — the stale encoder silently dropped
   `BlockAccessListHash` on every wire/DB write (mint validates locally,
   network loses the field).
2. **`nil,optional` RLP header tags** — the encoder writes 0x80 for
   nil-in-the-middle but the decoder only accepted it with `nil,optional`;
   this killed ALL header propagation between nodes.
3. **Pool Rules `isMerge`** — used `difficulty.Sign()==0` (PoW heuristic);
   XDPoS difficulty is 1, so the pool never enabled the new forks and
   rejected frame txs. Now London-gated for XDC.
4. **Signer fork gating** — `MakeSigner`/`LatestSigner` honored only
   timestamp-based `BogotaTime`; our genesis is block-gated (`bogotaBlock: 0`),
   so sender recovery failed. Both accept `BogotaBlock || BogotaTime` now
   (same for LatestFork).
5. **EIP-2780 account-creation state gas** — fresh-account transfers cost
   ~183,600 state gas on Amsterdam; 100k-gas funding txs OOG'd. All drivers
   use ≥250k for fresh recipients.

> Real-life example: imagine shipping a perfectly good appliance (the EIP
> code) to a country with different outlets, voltage, and language (the XDC
> fork). The five fixes are: (1) the power plug that silently dropped a pin
> so the device only worked on the test bench; (2) the outlet adapter that
> physically didn't fit the wall socket — nothing in the house got power;
> (3) a voltage detector calibrated for 110V that never recognized 220V
> (difficulty is never zero on XDC); (4) a user manual that only described
> the new-model outlet, not the old one your house has; (5) discovering the
> country's import duty is higher than the shipping budget, so packages
> (funding txs) below the new minimum simply never clear customs.

---

## 7. The reorg storm — root cause and fix (2026-11-03)

**Symptom**: the 4-sealer net sealed in bursts — 40–80s stalls, then several
blocks at once, ~11–14s average, receipts flipping status. Blocked the plan's
last open Phase-3 item, "N consecutive epochs with full validator agreement /
no stalls."

**Root cause** (proven from DEBUG logs): a transport echo loop, not a
consensus rule. `eth/bft/handler.go` re-enqueues every verified inbound
vote/timeout/syncInfo for re-broadcast with NO dedup — same as upstream, but
upstream's mainnet tolerates it because healthy 2s rounds kill the echo
quickly. On our small fully-meshed net, once a round drifted, the same votes
echoed at ~700 msgs/sec/node (each costing a secp256k1 verify; 1.19M
"round too old" drops on one node in 28 min), queueing fresh votes for tens
of seconds — by which time receivers had left the round and dropped them.
Since each node votes once per round ever, the loss was permanent → no QC →
timeout → more drift → more echo. Self-sustaining.

> Real-life example: a group chat where nobody checks whether a meme was
> already posted. One person posts it, four people immediately re-forward it
> to the same group; each forward triggers another round of forwards.
> Within minutes the chat is 100% meme reposts and the one important message
> ("meeting moved to 3pm") is buried so deep nobody acts on it. The meeting
> is missed, everyone blames the schedule, and the cycle repeats.

**Fix**: a seen-hash dedup cache in the BFT dispatcher (10-min TTL, 200k
entries, lazy sweep) dropping duplicates before verification or re-broadcast.
Pure transport hygiene — consensus rules untouched. Unit tests in
`eth/bft/handler_test.go`; `go test ./eth/bft/` green.

> Real-life example: adding a "already seen" check to the group chat — the
> app now labels reposts "seen" and doesn't re-notify. The rule about what a
> meeting decision IS (consensus) was never touched; only the noise was cut.

**Validation on the live net**: 45/50 blocks at exactly 2s (was ~11–14s avg
with 40–80s parks); echo traffic down 20–40x; 183/202 QCs in milliseconds;
4/4 sealers in lockstep at block 1960+.

**Residual**: ~1 round in 10 still burned a 20s timeout cycle — see §8.

Full write-up: `evidence/reorg-storm-rootcause-2026-11-03.md`.

---

## 8. Competing-mint stalls — root cause and fix (2026-11-05)

**Symptom** (residual after the echo fix): every ~10th round burned the full
20s timeout; tip occasionally parked ~60–70s; logs showed two sealers minting
the same height ~18s apart at different rounds after TC drift. This was the
residual that blocked the zero-stall epoch soak.

**Root cause** (proven from instrumented DEBUG capture,
`evidence/node1-debug2-latch-skew-2026-11-05.log`): a **vote-latch round skew**
in `sendVote` (vote.go). The one-vote-per-round latch read `x.currentRound`
AFTER the local QC-completing vote had already advanced the round — so it
latched R+1 and refused to vote for the round-R+1 candidate (2 votes instead
of 3 → no QC → 20s TC). Combined with the echo-window timing, this produced
competing mints: two honest sealers both validly leading the same height at
different rounds.

> Real-life example: a meeting chairperson whose "I have already spoken on
> this topic" rule checks the agenda AFTER the previous vote already moved
> the meeting to the next agenda item — so the chair is recorded as having
> spoken on item N+1 when they actually spoke on item N, and when item N+1
> genuinely comes up they are barred from speaking. With two chairs doing
> this, two parallel meetings form on the same topic and both minutes are
> submitted.

**Fix**: latch the round BEFORE delegating to the handler that can complete
a QC and advance rounds (snapshot engine state first). Validated on all 4
sealers: 100/100 blocks at exactly 2s, 0 refusals, 0 timeouts.

**Status**: fixes uncommitted in the tree (handler.go, handler_test.go,
vote.go, engine.go, utils.go + evidence). The N-epoch zero-stall soak is
instrumented via `scripts/devnet-soak.sh` (CSV sampler + stall counters);
check WORKLOG/evidence for the run result before claiming the exit
criterion. Full write-up: `evidence/competing-mints-forensic-2026-11-05.md`.

---

## 9. Phase 2 — cross-client conformance surface (COMPLETE 2026-11-06)

Goal: turn "other validator clients must conform" from a design discussion
into a mechanical exercise. Reference-side deliverables, all done and
verified:

1. **Canonical type-0x06 tx-JSON** — `newRPCTransaction` now emits the full
   frame view (nonceKeys/nonceSeq/sender/frames/signatures/
   recentRootReferences; v/r/s omitted). Fixes the broken legacy-shaped
   read-back noted in §5. Live-verified on hegota hg-1.
   > Real-life example: previously asking for a frame transaction over RPC
   was like asking for a translated book and getting the cover and blank
   pages — the content existed but the reply format had no room for it.
   Now the reply carries every chapter.
2. **Observability** — every block JSON now carries `round`; new
   `eth_getEpochNumbers` RPC returns epochNumber / epochSwitchBlock /
   nextEpochSwitchBlock. Live-verified (block 0x317d, round 0x3544; epoch
   0xd, switch 0x2db4, next 0x3138 on the 900-block epoch schedule).
   (The proposal doc named `RPCMarshalHeaderXDC`, but the LIVE path is
   `RPCMarshalHeader` — the XDC variant is dead code; correction recorded
   in WORKLOG.)
   > Real-life example: before, watching the chain was like following a
   flight on a map that only showed city-to-city hops; now you can also see
   which runway pass (round) and which terminal cycle (epoch) the plane is
   in — the air-traffic data the tower (a validator operator) needs to
   diagnose a delay.
3. **Shared vectors with pinned canonical bytes** — every replayable vector
   pins canonicalJson + sha256 (§5).
4. **Independent conformance checker** — `cmd/conformcheck`: a second,
   independent implementation of the EIP-8141 wire spec (hand-rolled RLP,
   no go-ethereum rlp/types on the check path). It decodes every vector,
   requires byte-identical canonical re-encode against the reference payload,
   independently computes keccak256(0x06||payload) vs the recorded txHash,
   enforces receipt-semantics rules (status range, skipped-frame zero gas,
   trailing-skip rule, keyed-nonce sentinel, sponsored payer shape), and
   diffs live hegota receipts (accepted only ≥24 confirmations deep).
   **Cross-run result: 16/16 PASS, exit 0.**
   > Real-life example: this is hiring a second accountant who uses their
   OWN calculator, their own ledger format, and their own arithmetic to
   audit the company's books — and both accountants agree to the penny.
   Same books, independent methods; that's what makes the audit trustworthy,
   not the first accountant's promise.
5. **Cross-run report + spec-clarification candidates** —
   `evidence/phase2-conformance-2026-11-06.md` records four questions to pin
   in the EIP-8141 draft: pending-view null block fields (an upstream-style
   `omitempty` change was measured to break two pinned tests and reverted);
   vector annotation formats; and three wire corner cases now verified
   consistent (nil frame target = empty bytes; zero signer = omitted-present;
   frame value always encoded).

**Honest status**: the plan's true exit criterion — identical state roots
across *real* second clients — still awaits the mentor's client-matrix
decision. The checker is the matrix's stand-in first independent client
until then; every future matrix client must pass the same vector suite.

> Real-life example: we've built the driving test, the examiner's checklist,
> and run the first independent examiner through it. What we cannot do from
> this lab is build another car manufacturer — deciding WHICH manufacturers
> must take the test is the regulator's (mentor's) call.

---

## 10. Phase 4 — activation dry-run staging (local work)

Activation-config publication stays mentor-gated, but the local pre-activation
exercise is staged: `ItWorksinMyLocal/mk-dryrun-genesis.py` produces
`genesis/hegota-dryrun.json` (identical to hegota-20118 except `bogotaBlock`
0→1800, a ~60-minute gate at 2s/block), and `run-dryrun.sh` boots a parallel
4-sealer net (RPC 8721–8724, bootnode :31601) plus dry-5, a keyless legacy
follower.

Findings recorded in WORKLOG:

- **F1**: a pre-upgrade client cannot decode ANY new-binary block header
  (WithdrawalsHash RLP failure) — 100% binary upgrade is required before the
  first upgraded mint; rollback Case A needs a resync, not a redeploy.
- **F2**: on a fresh genesis the v2 chain seals only via the timeout path
  (~2 blocks/min vs 1.5s on hegota with the same binary) — a fresh-chain
  startup pathology, root cause open.

The legacy "pre-upgrade" binary is a composite: `ee93299` + only the
storm-fix files, built in a separate worktree (pure 20aba5c already contains
the frame port, so it cannot play the legacy validator; verified 0 frame
symbols in the composite).

> Real-life example: staging is a full dress rehearsal in the theater next
> door, with the real costumes but a fake audience. F1 is discovering the old
> stage door key physically doesn't fit the new lock — the whole cast must
> enter through the new door from night one, and anyone locked out during the
> show must re-enter from the beginning of the queue, not from their seat.
> F2 is the orchestra playing the overture at half tempo on opening night of
> a brand-new production while the long-running show next door keeps perfect
> time — something about a fresh hall, not the musicians.

---

## 11. Open items

- **Phase 0 (mentor decision gate)**: client matrix + owners, fork-gating
  memo sign-off, v1 EIP set (8141 vs 8141+8250), signature schemes.
- **Phase 2 residual**: true state-root identity across a real second client
  (gated on the client matrix); four spec-clarification pins (§9.5).
- **EIP-8272** (recent roots): statically disabled, scope decision pending.
- **Phase 4**: activation-config publication (gated); dry-run findings F1
  (documented) and F2 (root cause open).
- **Mentor review queue**:
  - BFT dedup fix deliberately diverges from upstream (upstream has no dedup;
    devnet stall regime makes it lethal).
  - Sealer-rejoin rewind-past-finalized quirk (#801 fork-escape).
  - Vote-latch fix (consensus-touching; diverges from upstream behavior).
  - Dry-run findings F1/F2.

## 12. Evidence index

- `evidence/reorg-storm-rootcause-2026-11-03.md` — storm root cause + fix
- `evidence/competing-mints-forensic-2026-11-05.md` — vote-latch fix
- `evidence/phase2-observability-proposal-2026-11-05.md` — Phase 2 spec
- `evidence/phase2-conformance-2026-11-06.md` — 16/16 cross-run report
- `evidence/golden-vectors.json` — replayable vectors (canonical JSON pinned)
- `evidence/epoch-soak-2026-11-05.csv` — soak sampler output
- `evidence/mentor-report-draft-2026-11-05.md` — send-ready mentor summary
- `evidence/phase4-activation-rollback-plan-2026-11-05.md` — Phase 4 plan
- `ItWorksinMyLocal/nodes/hg-logs/storm-2026-11-03/` — baseline INFO +
  pre-fix DEBUG logs
- `WORKLOG.md` — day-by-day log
- `ItWorksinMyLocal/run-hegota.sh` — devnet launcher (RPC 8711–8714)
- `ItWorksinMyLocal/run-dryrun.sh` / `mk-dryrun-genesis.py` — Phase 4 staging
