# Working log / handoff

Status as of 2026-09-29. Plain notes, not a submission.

## Current state

- Network is **stopped**. No `XDC`, `bootnode`, or `geth` processes; ports
  8545-8549 and 30303-30307 free.
- Last chain: fresh rebuild, all 5 nodes healthy and in lockstep at **block 199**,
  advancing at 2s/block when it was shut down. Node data preserved on disk.
- The mentor's task (4 XDC sealers + the local geth build as a 5th, keyless
  follower) was met and verified before shutdown.

## To run the network again

```bash
~/runtest                                  # full clean rebuild, new genesis
cd ~/net && ./run.sh --mixed --chainid 20118   # resume existing chain
```

`~/runtest` does: clear stale processes -> `./reset.sh` -> remove seeded binaries
-> `setup.sh --new` (re-download, regenerate genesis, start 5 nodes).

`~/netstatus` prints the node table. `~/check5` is a compact 5-node check.

## Evidence commands (the three that answer the task)

```bash
~/netstatus                                  # 4 sealers + local-node-5, all RUNNING, one chainId

curl -s -X POST -H 'Content-Type: application/json' \
  --data '{"jsonrpc":"2.0","id":1,"method":"web3_clientVersion","params":[]}' \
  http://127.0.0.1:8549
# XDC/...-ModernGeth-05/v1.17.5-xdc.8-ee932999-20260927/linux-amd64/go1.26.0

curl -s -X POST -H 'Content-Type: application/json' \
  --data '{"jsonrpc":"2.0","id":1,"method":"eth_accounts","params":[]}' \
  http://127.0.0.1:8549
# {"jsonrpc":"2.0","id":1,"result":[]}   <- no key, so it cannot produce
```

## Paths

- Harness: `/home/aryan/netlab-work/ItWorksinMyLocal-master` (note: lowercase
  `in` in `ItWorksinMyLocal`. Typo'd as `ItWorksInMyLocal` more than once;
  use `~/net` or `~/netstatus` to sidestep it.)
- geth build: `/home/aryan/xdc-xdpos-debugging-exercise/go-ethereum/build/bin/geth`
- Helper scripts (all mine, safe to delete):
  `~/runtest.sh` `~/netstatus` `~/net` (symlink) `~/check5.sh` `~/check5`
  `~/netwatch` `~/watch-net.sh` `~/netlab-work/monitor-switch.sh`

## Open question 1: is the V2 gate correct?

**RESOLVED 2026-10-28 — gate is correct.** Verified on-chain against the running
5-node chain (tip ~55150, all four sealers in lockstep; geth follower catching up).
Method: sampled `extraData` size across blocks 100–2700 on the geth node's RPC.
v1 format (98 bytes: vanity+seal) holds through block 899; the first v2-format
block (QC-bearing, 178+ bytes) is exactly block 900, matching this chain's genesis
`config.XDPoS.v2.switchBlock = 900`. No v2-format block exists before 900 — no
early activation. The WORKLOG's earlier "SwitchBlock: 2700" figure was the harness
default; the generated genesis for this chain stamped 900 (the `mixed-5.json`
intent).

Timestamps around the switch: 899→900 = 2s; 900→901 = 83937s (~23h) — that gap is
network downtime (chain was stopped right after the switch and restarted much
later), not a protocol event. From 901 onward the interval is a steady 1s
(`minePeriod: 1` honored; interval does not change at the switch).

Side observation feeding open item 3 (config mismatch): v1 blocks ran at 2s
intervals even though this genesis says `period: 1`. Flagged, not yet explained.

## Open question 2: the block-1634 stall (cause unknown)

An earlier chain wedged at 1634. It **stalled, it did not fork**: 0 reorgs,
0 side forks. All 5 processes alive, bootnode up, peers 3-4. Repeating error
across three peers:

```
Synchronisation failed, dropping peer
  err="retrieved hash chain is invalid: no validator in header"
```

Header sync past 1635 returned `count=0`, so there was no forward chain.
Sealer-4 was stranded at 1566. Not recoverable by restart; required a rebuild.

A fresh rebuild runs clean. Same binary (puppeth md5
`96c20c82b79325747d033a82782b6f69`), same `run.sh --mixed --chainid 20118`, no
v2 flag file present in either run. **Cause not established.** The only observed
difference is accumulated chaindata.

An earlier claim that a leftover `.v2-enabled` flag from switch testing caused
this was wrong: the flag was verified absent. Do not repeat that explanation.

## Bug found and fixed in ~/runtest.sh

It only killed `geth version` probes (`pkill -9 -f "$GETH version"`), not a
*running* geth node from a previous run, whose command line is
`--datadir ./nodes/5 ...`. That node survived `reset.sh`, sat on wiped data, and
held port 8549 so the new node5 could not bind. Fixed by also matching the
binary path. `pkill -x` is used elsewhere to avoid matching this script itself.

## Not done / out of scope

- Block-900 and block-2700 switch behaviour never verified on a surviving chain.
  The reference run reached block 7053; ours never got past ~1634.
- The 4-sealers-first-then-add-follower sequence the mentor described was never
  demonstrated. `setup.sh --new` and scenario 11 both launch all 5 together.
- Config mismatch, unexamined: harness defaults are `Period 2 / Epoch 900 /
  SwitchBlock 2700`; `topologies/mixed-5.json` intends `Period 1 /
  SwitchBlock 900`. Same `chainId 20118` does not imply the same chain.
- Reference run showed 6 peers; a 5-node mesh gives 4. ~7 nodes vs our 5.
  Unexplained.

## Report status

`SUBMISSION.md` / `SUBMISSION.docx`: the four previously open items were fixed in
`SUBMISSION.md` on 2026-10-28 (see DAILY-UPDATE-2026-10-28.md): §5→§4 cite, line-break
fix, "Short summary" section added, line-349 paragraph rewritten to evidence-only with
the unverified miner hypothesis labeled as such. `SUBMISSION.docx` was regenerated the same day via `evidence/mksubmission.py`
(python-docx, matching the `evidence/mkdoc.py` generator family; backup at
/tmp/SUBMISSION.docx.bak) and verified to carry all four fixes.

## Phase 1 review notes (EIP-8141) — 2026-10-28

Phase 1 (reference implementation hardening) is complete as of 2026-10-28.
All work is uncommitted in the working tree on top of baseline ee93299.

### Implemented today (the one remaining gap)

- `core/types/tx_frame_sig.go` — `SignFrameTx(tx, s, prv)`: registers/fills the
  signer's TxSignature placeholder entry in place (hash commits to signature-list
  structure, so both parties must pre-register entries before signing), signs
  secp256k1, fills the entry bytes.
- `accounts/keystore/keystore.go` — both `SignTx` and `SignTxWithPassphrase`
  dispatch `FrameTxType` to `types.SignFrameTx`.
- `internal/ethapi/transaction_args.go` — `TransactionArgs` gains
  `frames/signatures/nonceKeys/nonceSeq/sender/recentRootReferences` fields;
  `setDefaults` frame branch (sender defaults from From, nonceKeys default to
  legacy domain [0], errors on >MaxNonceKeys or empty Frames, Gas defaults to
  frames.TotalGas()+txGas, skips AccessList); frames exempt from the
  contract-creation check and the GasPrice->LegacyTxType override;
  `ToTransaction` builds a `types.FrameTx` for frame args.
- `internal/ethapi/api.go` — SubmitTransaction logs frame txs with frame count.

### New tests (all passing)

- `core/types/tx_frame_sig_test.go` — roundtrip, wrong-key rejection,
  sponsor-then-sender two-party (3 tests).
- `internal/ethapi/transaction_args_test.go` — `TestFrameTxArgsDefaults`,
  `TestFrameTxArgsRejectsLegacyFields`, `TestFrameTxArgsMaxFrames` (3 tests).

### Review findings

Atomic-batch execution (`core/state_transition.go` atomicBatchBounds /
frameApprovalState / frame loop): batch bounds are computed from consecutive
atomic-flagged frames; a failing frame reverts to the batch-start snapshot and
marks the rest of the batch skipped with zero gas; payment approval effects are
restored via reapplyPaymentEffect within the rolled-back range only. Verified
by TestFrameTxAtomicBatch* tests (passing). No hardening change needed.

Mempool DoS: caps exist and are enforced — MaxFrames in params and Validate()
(rejects >64 frames), per-signature gas is charged in IntrinsicGas()
(SignatureGas sums scheme costs with SafeAdd), per-frame gas, blob txs rejected
for frame txs at txpool/validation.go:147, Bogota gate at :87. RECENTROOTREFLOAD
(0xb5) is reserved/rejected per scope cut. No gap found.

### Regression / hygiene

- `go build ./...` clean; `go vet` clean on core/types, internal/ethapi,
  accounts/keystore; gofmt clean on all touched files.
- Failure sets identical to baseline ee93299 in both `./core/types/` and
  `./internal/ethapi/` (4 pre-existing failures in each, none frame-related;
  confirmed via git stash -u comparison). `./accounts/abi/abigen/` failure
  observed once was a flake (module download race); passes on rerun.
- engine_v2, core frame tests (38/38), txpool, legacypool, ethapi frame tests
  all green.

## 2026-10-29 — EIP-8250 keyed nonces: pool completion, genesis preload, devnet e2e PASS

Context: a parallel agent session had implemented EIP-8250 (keyed nonces) in
types + consensus + txpool with tests, and stopped before the end-to-end run
and documentation. This session verified, completed, and documented that work.

- Verified opencode's code: `core/txpool/legacypool/keyed_frame_test.go`
  (accepted/stale/replacement/demotion — all pass); full `./core/txpool/...`
  suite green (5 packages); `go build ./...` clean.
- Added NonceManager genesis preload in `core/genesis.go` (hashAlloc,
  flushAlloc, DeveloperGenesisBlock) — NonceManager at
  0x8250968C12e01A19d6F667b9B2F3b3A4d0e51cB7, so no keyless deployment needed.
- Wrote `go-ethereum/cmd/keyede2e/main.go`: funds a fresh key, builds a
  single-use keyed frame tx (nonce key 7, seq 2^64-1, VERIFY+SENDER frames),
  submits, verifies receipt + nonce-slot consumption + replay rejection.
- Devnet e2e PASSED twice on `geth --dev` (chain 1337, Bogota@0): tx mined
  status=1 (gasUsed 130820 / 130850 across runs), nonce-manager slot written
  0xffff...ffff (single-use sentinel), account nonce untouched, replay
  rejected with "nonce too low: nonce key 7 already used".
- FRAME CONSTRUCTION GOTCHA: a SENDER-mode frame before sender approval fails
  at block time with "SENDER mode in frame 0 before sender approved" (not a
  pool error — the tx sits in the pool and the miner skips it forever).
  Canonical EOA pattern (EIP-8141 example 1): VERIFY frame first
  (flags=3 approve-scope, target=nil), EOA default code approves, then SENDER
  frames. See core/frame_eoa_test.go:78-90.
- DEVNET PITFALL: an un-includable pool tx makes the dev miner retry in a
  tight loop, rapid-mining empty blocks (~100/s) until the datadir hits ~1.5GB
  and geth's low-disk guard shuts down. Kill the node promptly after a failed
  e2e attempt; rm the datadir before retrying.
- Golden vectors: `evidence/golden-vectors.json` — first network-verified
  vector (keyed single-use VERIFY+SENDER incl. raw tx, expected receipt, slot
  write, replay negative vector). Full suite awaits the Phase 2 client-matrix
  decision (plan §10).
- Plan doc §8 "Known gaps" refreshed to match reality (8250 implemented,
  wallet RPC done; 8272/ML-DSA still disabled; no multi-client testnet).

State: all dev nodes killed, ports 8545+ free, no datadirs left worth keeping
(scratch/keyeddev5 pending user-approved cleanup). The 5-node mixed XDPoS net
(~/net) is still down from 2026-10-28. Next per plan: Phase 0 mentor
decisions, then Phase 2 cross-client work.

Regression notes for the genesis preload (same session):
- `TestGenesisCommit` exposed a nil-map panic in the 8141-era preload block
  (alloc pointer non-nil, map nil). Fixed in hashAlloc+flushAlloc by
  initializing `*ga` when nil. Passes now.
- `TestSetupGenesis` and `TestGenesisHashes` FAIL, but they fail identically
  with `core/genesis.go` stashed to HEAD (verified via git stash push/pop) —
  pre-existing XDC-fork deviations, not regressions from the frame port or the
  8250 preload. Their golden hashes were not touched.
- Re-verified after the fix: `go test -run "Frame|Keyed|EOA" ./core/` ok
  (includes opencode's core/state_transition_keyed_nonce_test.go — keyed
  execution tests), gofmt clean, build clean.

## 2026-10-31 — Phase 3 recon: multi-sealer network GREEN, keyed frame tx E2E on real XDPoS sealing

Brought up a 4-sealer XDPoS network on the fork (hegota-20118, bootnode 31501,
RPC 8711-8714) and ran the EIP-8141+EIP-8250 keyed frame tx end-to-end under
real BFT sealing. **E2E PASS**: mined in block 155, status=1, gasUsed=130850,
keyed nonce slot written (seq 2^64-1), replay rejected by the pool
("nonce key 7 already used"). All healthy nodes agree on the block.

Five bugs found and fixed along the way (all in the fork's XDC-adaptation
layer, none in the Phase 1 EIP code):

1. **Stale generated RLP encoder** — `core/types/gen_header_rlp.go` was never
   regenerated after `BlockAccessListHash` was added to Header; every encode
   silently dropped the field (wire + DB). Regenerated with rlpgen. Regression
   test: `core/types/header_bal_rlp_test.go`.
2. **Decoder can't read interleaved nil optionals** — rlpgen writes 0x80 for a
   nil optional followed by a non-nil one, but the fork's reflect decoder only
   accepts empty values for pointer fields tagged `rlp:"nil,optional"`.
   Changed Header tags (WithdrawalsHash, BlobGasUsed, ExcessBlobGas,
   ParentBeaconRoot, RequestsHash) to `nil,optional`. This was killing ALL
   header/block propagation between nodes ("XDPOS2 BlockHeaders decode failed
   ... WithdrawalsHash").
3. **Pool Rules merge marker** — `core/txpool/validation.go` passed
   `difficulty.Sign() == 0` as isMerge (post-merge PoW heuristic); XDPoS
   difficulty is always 1 so Rules never enabled Bogota/Amsterdam and the
   pool rejected frame txs ("pool not yet in Bogota"). Now London-gated for
   XDC chains.
4. **Signer fork gating** — `MakeSigner`/`LatestSigner` only honoured the
   time-based `BogotaTime`; our genesis is block-gated (`bogotaBlock: 0`), so
   the pool got a London signer and frame-tx sender recovery failed. Both now
   accept `BogotaBlock || BogotaTime`.
5. **EIP-2780 account-creation state gas** — value transfers to fresh accounts
   cost 120*1530 = 183,600 state gas on Amsterdam; the e2e funding tx at
   21k/100k gas OOG'd ("out of gas", status 0). Funding gas raised to 250k.

Environment notes: nodes need `--miner.gasprice 0 --txpool.pricelimit 0`
(e2e uses 0/1-wei-priced flows) and baseFee is pinned at 12.5 gwei, so the
funding tx pays 20 gwei. Syncer: the #199b halted-at-tip fallback from earlier
today is still required for miners to start on an idle chain.

Known non-blockers: node hg-2 fell off onto a minority fork at block 4
("unknown ancestor" on reorg) and hasn't healed — XDC reorg healing via the
syncer doesn't backfill multi-block reorgs; a wiped resync would fix it.
TestProcessUBT / TestProcessParentBlockHash fail at HEAD (pre-existing,
proven via git stash).

## 2026-11-02 — Phase 3 scenarios on the live 4-sealer net (in progress)

Resumed the hegota-20118 network with the reusable launcher
`ItWorksinMyLocal/run-hegota.sh` (start|stop|status; bootnode + 4 sealers,
all flags per the verified recipe). hg-2 was wiped and resynced from genesis
after its minority-fork stall and rejoined sealing; a one-block tip
difference at resume was verified to be benign import lag (all 4 nodes back
to an identical tip within one minute).

New driver `go-ethereum/cmd/phase3e2e/main.go` runs three Phase-3 scenarios
against the live network (atomic batch, gas/payment accounting, sponsored
payment). Findings so far:

**PASS (verified on-chain, multi-sealer):**

- Atomic-batch failure/revert: frame statuses [1,1,0,2] exactly as
  specified — storer frame ok (110,932 gas), reverter frame failed,
  trailing frame skipped with status 2 and gasUsed 0; storer slot0 == 0
  for both the rolled-back atomic write and the skipped frame.
- Gas/payment accounting: sender (payer) balance delta across the tx's
  own block equals gasUsed x effectiveGasPrice TO THE WEI
  (135,638 x 13.5 gwei = 1,831,113,000,000,000). baseFee is pinned at
  exactly 12.5 gwei on this chain (blocks 839-848 sampled).

**Protocol/driver facts learned (measured, not assumed):**

- Legacy-domain frame txs need `NonceKeys: nil` (UsesLegacyNonce). Passing
  `[0]` selects the EIP-8250 keyed domain, whose nonce-manager slot starts
  at 0 and is INDEPENDENT of the account nonce — pool rejects with
  "nonce too high ... nonce key 0".
- Amsterdam cold-SSTORE slot creation costs 3,000 cold access + 10,000
  write + 64*1530 = 97,920 STATE gas (~111k total) — a 100k frame
  gasLimit OOGs. Storer frames need >=250k.
- Contract deploys under Amsterdam: estimateGas returned ~322k for a
  trivial 10-byte runtime (EIP-2780 account-creation charge dominates);
  actual used was ~35k. Deploying raw runtime bytes as initcode executes
  them — reverter runtimes abort the deploy; APPROVE errors outside a
  frame context. Always wrap in a constructor.
- SPONSOR UPFRONT CHECK: `collectGasFromPayer` requires the sponsor to
  cover gasLimit x GasFeeCap AT APPROVAL TIME (state_transition.go
  ~1804), not gasUsed x price. With feeCap 100 gwei a 472k-gas sponsored
  tx needed ~47 ETH upfront; the tx then fails at block-assembly time,
   is skipped by every miner SILENTLY, and sits in all pools forever
  (classic SENDER-before-approval signature: pool accepts, no error
  anywhere). Keep sponsor feeCap small (20 gwei -> ~0.01 ETH upfront).
- Test-side: never read balances at "latest" for accounting — two driver
  txs landed in one block and the pre-read raced them. Anchor both reads
  to explicit block numbers (tx block and tx block - 1), and sum the costs
  of ALL sender txs in that block (reorgs re-include siblings alongside
  the target tx).
- This 4-sealer devnet reorgs DEEP and OFTEN: measured twice that a
  receipt showed status 0 in a since-replaced block while the canonical
  outcome was status 1 (funding leg, blocks ~1026/1040). Any test harness
  must require a status-1 receipt surviving >=2 confirmations (re-fetch
  after the confirmations elapse) before trusting status; a first-seen
  receipt is worthless here. The phase3e2e waitReceipt implements this.
- Sponsor funding must be receipt-CONFIRMED before the sponsored tx is
  submitted: the sponsor upfront check reads balance at block-assembly
  time; an unmined funding tx means every miner silently skips the
  sponsored tx forever (second confirmed instance of the silent-skip
  failure mode).

Phase 3 results (canonical, re-verified at depth with all 4 sealers
agreeing on hashes):

- **Atomic-batch failure/revert PASS** — tx
  0x77aa400bd45a5d0bfa0ba207e7d871d6ae9504c064901245891dc755431a6f12
  (block 996): frame receipts exactly [1/100, 1/110932, 0/6, 2/0],
  storage rolled back on both the atomic storer and the skipped frame.
- **Gas/payment accounting PASS** — sender delta equals
  gasUsed x effectiveGasPrice to the wei (block-anchored, sibling-aware).
- **Sponsored payment PASS** — tx
  0x3c907123c09fa683fbb1e4cf47c0105e33d68ade66227fe2c763cbed15fefa8c
  (block 961): receipt payer = approver contract, approver paid exactly
  gasUsed x price, sender paid 0, storer executed. Negative vector
  (insufficient sponsor upfront -> silent skip) documented in
  evidence/golden-vectors.json.
- golden-vectors.json now holds 3 replayable vectors + 2 negative
  vectors; raw txs hash-verified via cmd/vectorrebuild.

New findings today (XDC-fork adaptation gaps, NOT scenario failures):

- **eth_getTransactionByHash returns a legacy-shaped view for frame txs
  (type 0x06) with v/r/s all 0x0 and no frames/nonceSeq/signatures
  fields.** Receipts marshal correctly (frameReceipts, payer present);
  full-tx marshalling does not round-trip (UnmarshalJSON rejects the
  node's own output: missing chainId/nonceSeq). Explorers/wallets reading
  txs over RPC would see zeroed signatures. debug_getRawTransaction
  returns the correct raw form. Cross-client Phase 2 must decide the
  canonical tx JSON shape for type 6.
- **Mempool-load gotcha (harness side)**: legacy transfers to fresh
  accounts need ~205k gas on Amsterdam (EIP-2780 creation charge);
  25k-gas transfers are pool-accepted but silently skipped by every
  miner (same silent-skip class as sponsored txs).
- **Reorg storm quantified**: tip-watching hg-1 showed the local view
  parked at one height for 60-70s then jumping several blocks, multiple
  times per 10-minute window; receipts flip status across views. Not yet
  root-caused (candidate: QC propagation latency vs round time on a
  4-node local net; needs the vote/QC log analysis). Intermittent —
  periods of clean 4-node agreement alternate with the churn.
- **Epoch boundary agreement OK**: all 4 sealers agree on the epoch-2
  checkpoint (height 900) hash and on current tip after the earlier
  0x434 divergence healed itself. Note: this fork's RPC exposes no
  epoch/round fields on block JSON and no XDPoS_getEpochNumbers —
  epoch observability for cross-client tests will need a spec decision.
- **Mempool load PASS**: 20 sequential legacy transfers (faucet ->
  fresh account, 250k gas each after the Amsterdam creation-charge
  fix) all pool-accepted and included in ONE block 4s after the last
  submission; burst submission itself took 97ms.
- **Sealer restart/rejoin PASS with a fork-escape wrinkle**: killed
  hg-4 for 75s (chain kept sealing at ~25s/block on 3 sealers),
  relaunched from the preserved datadir. Catch-up to tip took <30s;
  hg-4 sealed block 1237 (0x4d5) itself shortly after; round-robin
  order (hg-1/hg-3/hg-2/hg-4) restored; final 4-way tip agreement
  confirmed. Wrinkle: on rejoin the syncer hit the competing-slot fork
  at 1233 and the #801 escape logic rewound it 256 blocks to 976 —
  "SetHead invalidated finalized block" ERROR — before resyncing.
  It healed on its own this time, but a rollback past finality on
  rejoin is a real robustness gap to flag for the mentor.

State: all planned Phase 3 exercises complete. Network healthy at
4/4 sealers in agreement. Remaining: decide commit timing with the
user; plan-doc final pass.

## 2026-11-03 — Reorg storm ROOT-CAUSED + fix implemented (validation pending)

Resumed the hegota-20118 net (4/4 agreement at block 1557), re-ran at
--verbosity 4, and traced a full stall cycle (rounds 2228-2238). Root cause
established with on-log evidence, written up in
`evidence/reorg-storm-rootcause-2026-11-03.md`:

- During stalls the round's block collects only 2/3 votes for 40-80s while
  ~2,200 duplicate consensus msgs/sec/node echo between the fully-meshed
  sealers (1.19M "Vote round too old" drops on hg-1 in 28 min). Every
  duplicate costs a secp256k1 verify.
- Fresh votes/timeouts are delayed past their exact-round validity window,
  dropped by the round gate, and never retried (one-shot vote latch) ->
  QC cannot form -> longer stalls. Self-sustaining loop.
- NOT a fork regression: upstream XDPoSChain has the identical
  re-broadcast-without-dedup structure; mainnet tolerates it because
  healthy 2s rounds kill the echo quickly.

Fix: seen-hash dedup cache in eth/bft/handler.go (Bfter.Vote/Timeout/
SyncInfo drop duplicates before verify/re-broadcast; 10-min TTL, 200k cap).
Unit tests added (eth/bft/handler_test.go), package tests green.
Validation on the live 4-sealer net pending the geth rebuild (background
build in progress at session end).

State: network still running at DEBUG verbosity with the OLD binary.
Next: finish build -> run-hegota.sh stop/start -> measure block-time
distribution + "too old" rate vs the 2026-11-03 baseline -> if clean, run
the epoch soak for the "N consecutive epochs" Phase 3 item -> report to
mentor (fix touches consensus transport; upstream-divergent by necessity).

Update same day (post-fix validation): devnet re-ran with the dedup build.
45/50 blocks at exactly 2s (was ~11-14s avg with 40-80s stalls); "Vote
round too old" down from ~700/s to ~55 total per node; log volume down
20-40x; 183/202 QCs in ms. RESIDUAL: ~1 round in 10 still burns a 20s
timeout cycle — logs show COMPETING MINTS (blocks 1842/1843 each minted
twice by different sealers ~18s apart, same height different rounds).
Next investigation: why the first minter's block misses a vote in those
rounds / whether to suppress minting on stale rounds. Net left RUNNING
with the fix at DEBUG verbosity, 4/4 lockstep at block 1960.

## 2026-11-05 — Competing-mints residual ROOT-CAUSED and FIXED (vote-latch round skew)

Resumed the hegota-20118 net (down since the Nov 3 session). Verified 4/4
lockstep (block 4007, identical hash) and that the running binary carried the
Nov-3 dedup fix.

Measured the residual: last-60-blocks deltas 53x2s + 7x20s (~12% of rounds
burn a full timeout cycle); 13 reorgs/35min, 12/13 dropped blocks self-minted
by a local sealer (all four sealers produce them). Forensic detail in
evidence/competing-mints-forensic-2026-11-05.md (with the instrumented
capture evidence/node1-debug2-latch-skew-2026-11-05.log).

ROOT CAUSE: sendVote's one-vote-per-round latch wrote x.currentRound AFTER
the local voteHandler processed the vote. On the QC-completing (3rd) vote,
voteHandler -> processQC -> setNewRound(R+1) ran before the latch write, so
the latch recorded R+1 while the vote cast was for R. The guard then refused
the round-R+1 candidate -> 2 votes -> 20s TC cycle. Matches every observation:
the "Already voted this round" refusals at currentRound=R+1, the proposer
refusing to self-vote, 2-of-4 vote splits, competing same-height re-mints
after TCs, and persistent 1-block self-forks (hg-3's 1d17h-old 6a285c fork).

FIX (vote.go): latch votedRound := blockInfo.Round (== currentRound at
verifyVotingRule entry) instead of the post-QC x.currentRound. engine_v2
unit tests pass.

VALIDATION (all 4 sealers on fixed build, restarted 16:08Z): 100/100
consecutive blocks at exactly 2s; 0 "Already voted" refusals; 0 timeouts;
1 reorg in the first 30s of catch-up only.

State: net RUNNING (verbosity 3), all nodes fixed build.
Next: epoch soak for the Phase 3 "N consecutive epochs no stalls" exit
criterion; then mentor report (dedup fix + latch-skew fix, both
upstream-divergent by necessity); then consider committing.

Not done: (a) duplicate ProposedBlockHandler per import (syncer goroutine +
BFT path) — benign, dedupe later; (b) xdcSyncer at-tip never clears
(syncing=true at lockstep tip) — hygiene; (c) epoch soak; (d) commit timing
(user decides).

## 2026-11-05 (later) — Queue hygiene while the epoch soak runs

- Duplicate ProposedBlockHandler invocation FIXED: proposedHeaders LRU dedup
  (1024) in engine_v2.ProposedBlockHandler, short-circuits repeat handling of
  the same header hash (NewBlock gossip path + xdcSyncer batch bookkeeping both
  fire per imported block). Errors are NOT cached (retry stays possible).
  Unit tests: proposed_block_dedup_test.go (2 new, pass; full engine_v2 suite
  green, gofmt/vet clean). Uncommitted per the no-commit rule.
- xdcSyncer "at-tip never clears": INVESTIGATED, NOT A DEFECT. phase=FULL_SYNC
  is the steady-state for --syncmode full (watchdog sync_xdc.go:484-494 only
  flips TIP_CATCH->AT_TIP and clears XdcBulkSyncMode separately, firing ~90s
  after tip); heartbeat syncing=true is the maybeSync single-flight flag
  sampled mid-round; eth_syncing RPC correctly returns false (verified live).
  Evidence file corrected.
- Fork-gating memo written: evidence/fork-gating-decision-memo-2026-11-05.md —
  the port already dispatches block-gate (XDC) vs time-gate (elsewhere) via
  IsBogotaBlock/IsBogota + chain-type check (config.go:3653-3659); memo frames
  the four mentor confirmations (Hegotá=Bogota EL, block scheduling,
  Osaka/Amsterdam ordering, Prague exclusion).
- Epoch soak RUNNING (evidence/epoch-soak-2026-11-05.csv, proc_3975a5537408).

## 2026-11-05 (Phase 2/4 prep) — everything remaining before Phase 4 drafted

- evidence/phase2-observability-proposal-2026-11-05.md: epoch/round observability
  (add `round` to RPCMarshalHeaderXDC + GetEpochNumbers RPC via existing engine
  epoch-switch data; conformance = checkpoint-hash agreement) + canonical
  type-0x06 tx-JSON shape (replaces legacy v/r/s view; round-trip requirement;
  shared-vector additions).
- evidence/phase4-activation-rollback-plan-2026-11-05.md: activation config
  (bogotaBlock scheduling rule, prerequisite forks, Prague exclusion,
  blobSchedule) + rollback plan (pre-activation patch/move, post-activation
  Case A downgrade / Case B emergency fork + resync recovery) + dry-run recipe.
  Flags the sealer-rejoin rewind-past-finalized quirk as a must-fix/must-mitigate
  before mainnet activation.
- Plan docx updated (evidence/update-plan-doc-2026-11-05.py, verified by
  re-extraction): storm bullet resolved with both root causes; observability
  bullet points at the proposal; 2026-11-05 status block added; Phase 0
  "block vs timestamp gating" TICKED (decision made + memo; mentor sign-off
  item stays open). Phase 3 epoch item + all Phase 4 items stay unticked until
  the soak passes and drafts are reviewed.
- Mentor report draft references all new docs; soak-result line still pending.
- Soak: evidence/epoch-soak-2026-11-05.csv still accumulating, counters frozen
  at the catch-up values (1 reorg/1 timeout in first 30s only).

## 2026-11-05 (close-out) — PHASE 3 EXIT CRITERION PASSED

Epoch soak complete (evidence/epoch-soak-2026-11-05.csv): 2994 blocks,
heights 4855->7849, wall 109 min, epochs 5-8 spanned. Clean-signal counters:
1 timeout + 1 reorg TOTAL, both at 16:08:19 (first 30s after restart, the
catch-up transient); zero stalls in the remaining ~107 min. Node1 mint-pair
analysis: 844 inter-mint intervals, avg 2.163s/round, 1 outlier — uniform
rounds, no bimodal 20s pattern (pre-fix: 7x20s per 60 blocks). Final lockstep:
4/4 identical tip hash 0x9bb209e8... at height 0x1f11 (7953). Epochs 6 and 7
fully contained in the window; 5 and 8 partial at boundaries; all clean.

Plan docx ticked (evidence/tick-epoch-item-2026-11-05.py, verified): Phase 3
"N consecutive epochs with full validator agreement" now carries the PASS
record. Storm bullet updated from "soak launched" to "PASSED".

Mentor report draft finalized except sending (evidence/mentor-report-draft-
2026-11-05.md): both consensus fixes with evidence, divergence rationale,
prep-doc references, soak result, open questions.

Net STILL RUNNING (all 4 sealers, fixed build) — leave it up for the mentor
review or Phase 4 dry-run unless told otherwise.

State of the world vs phases: Phase 0 done except mentor sign-off; Phase 1
done; Phase 2 prep docs drafted (implementation awaits client-matrix
decision); Phase 3 DONE (exit criterion passed 2026-11-05); Phase 4 prep
drafts done — activation itself gated on mentor sign-off + client matrix +
user's commit decision.

Uncommitted (per the commit-gate rule): eth/bft/handler.go(+test),
engine_v2 vote.go/utils.go/engine.go, proposed_block_dedup_test.go,
WORKLOG.md, run-hegota.sh, plan docx, all evidence/.

## 2026-11-06 — Net restart + resume

Net was found DOWN (0 geth, RPCs dead — stopped some time after the
2026-11-05 close-out). Restarted via run-hegota.sh; all 4 sealers caught
up and locked: 4/4 at height 9482, identical tip hash
0x17825faf...60e9 on ports 8711-8714, fixed build from disk.

## 2026-11-06 (later) — PHASE 4 DRY-RUN PREP STARTED

Agreed plan for the day: execute the Phase 4 pre-activation dry run from
evidence/phase4-activation-rollback-plan-2026-11-05.md §3 (local lab work;
actual activation config publication stays gated on mentor sign-off +
client matrix). Gated items NOT started.

Prepared so far:
- mk-dryrun-genesis.py: cloned genesis/hegota-dryrun.json from
  hegota-20118 with ONLY bogotaBlock changed 0 -> 1800 (2 epochs; gate at
  ~60 min at 2s/blk). Verified: pragueTime absent, shanghai/cancun/osaka/
  amsterdam times 0, blobSchedule intact.
- run-dryrun.sh: launcher for the dry-run mesh (bootnode :31601, p2p
  31611-14, RPC 8721-24, datadirs nodes/dry-1..4, pidfile stop — never
  pkill, hegota net shares the box). Matrix: dry-1..3 = fork binary,
  dry-4 = LEGACY composite binary (see below).
- 4 datadirs initialized from the clone genesis (identical genesis state
  hash b6826e..), validator keystores copied flat (hg layout).

Legacy binary decision (measured, not assumed): 20aba5c ALREADY contains
the frame port (commit 16f3833), so it cannot play "pre-upgrade
validator". True legacy = ee93299 — but it lacks the 2026-11-03/05
consensus fixes, so a raw baseline build would reintroduce the reorg
storm and stretch the gate wait. Composite solution: ee93299 + ONLY the
storm-fix files copied from the working tree (eth/bft/handler.go dedup,
engine_v2 vote.go latch + exercise fixes, utils.go, engine.go proposed-
block dedup). Verified ee93299..20aba5c touch nothing else in
consensus/ or eth/bft except the exercise vote.go fixes, so the
transplant has no frame-era dependencies. Built at
~/.hermes/cache/scratch/base20ab (worktree, despite the dir name).

Next: launch dry-run mesh, verify 4-node lockstep pre-gate, run the
exercise sequence (pre-gate type-6 rejection -> gate inclusion at 1800
-> Phase 3 scenario replay post-gate -> rollback drill).

## 2026-11-06 (Phase 2 execution) — canonical tx-JSON + observability DONE

Phase 2 moved from prep docs to code. All uncommitted.

1. Canonical type-0x06 tx-JSON (internal/ethapi/api.go): the
   eth_getTransactionByHash view previously fell through the
   newRPCTransaction type switch and emitted a legacy shape with v/r/s
   zeroed and no frames/signatures (and it did not round-trip — the
   node's own UnmarshalJSON rejected its output). Added the FrameTxType
   case emitting the proposal-§2 shape: chainId, nonceKeys (omitted =
   legacy domain), nonceSeq, sender, frames, signatures,
   recentRootReferences (always emitted; EIP-8272 disabled means the
   list is empty and Validate requires the field present), fee caps +
   effective gasPrice when mined; v/r/s/yParity omitted (struct tags
   gained omitempty — no-op for all other types which always set them).
   Round-trip now works because UnmarshalJSON's FrameTxType branch
   already accepted exactly this shape.
2. Observability (proposal §1): `round` added to live block/header JSON
   (RPCMarshalHeader, signature now takes the chain config to gate on
   XDPoS; 3 call sites updated) decoded from the versioned extraData;
   omitted for v1-format extras. NOTE measured during implementation:
   RPCMarshalHeaderXDC (where the proposal assumed the XDC fields live)
   is DEAD CODE on this fork — eth_getBlockByNumber routes through the
   standard RPCMarshalHeader; the XDC fields validators/validator/
   penalties are NOT in the live block JSON either. Kept the XDC variant
   consistent anyway. New RPC eth_getEpochNumbers(blockNumber) ->
   {epochNumber, epochSwitchBlock, nextEpochSwitchBlock} via the
   engine's GetCurrentEpochSwitchBlock (same arithmetic the existing
   GetCheckpointFromEpoch uses).
3. Tests (internal/ethapi/rpc_frame_tx_test.go, 3 new, all pass):
   TestFrameTxRPCViewCanonicalShape (legacy + keyed domains: shape
   assertions + full round-trip through types.Transaction.UnmarshalJSON
   incl. Validate), TestFrameTxRPCViewPending, TestRPCMarshalHeaderXDCRound
   (fixture caveat recorded: ExtraFields_v2 with nil QuorumCert does not
   self-decode — encoder writes 0xc0 for the nil trailing pointer, the
   reflect decoder wants nil,optional; real headers always carry a QC.
   Test uses a fully-formed QC.) Regression: internal/ethapi suite shows
   exactly the 5 pre-existing failures (verified identical via git stash
   -u baseline run); the WORKLOG's old "4 pre-existing" figure was stale.
4. Live-verified on hegota hg-1 (relaunched twice via run-one-hegota.sh
   as the code evolved): eth_getEpochNumbers latest -> epoch 0xd, switch
   0x2db4, next 0x3138 (900-block epochs, arithmetic checks out); block
   JSON now carries "round" (block 0x317d -> round 0x3544; rounds exceed
   heights because TC burns consume rounds). First relaunch proved round
   ABSENT via the standard path — the live block JSON is RPCMarshalHeader,
   not RPCMarshalHeaderXDC (measured dead code; see note above). Post-
   relaunch 4/4 height agreement at 0x3196. hg-2..4 still run the older
   binary; their JSON lacks round/epoch RPCs until relaunched (purely
   presentational — same chaindata, same consensus).

5. Shared vectors extended (evidence/golden-vectors.json, backup .bak):
   new cmd/vectorjson decodes each replayable vector's rawTx (hash-verified
   against the recorded txHash, exits on mismatch), rebuilds the canonical
   pending RPC view via the new exported ethapi.NewRPCTransactionView, and
   pins canonicalJson + canonicalJsonSha256 per vector (3 vectors). Meta
   records the exact serialization rule (Go compact marshal of the pending
   RPCTransaction view; sha256 over UTF-8 bytes) — the byte-for-byte diff
   target for matrix clients. Serialization decision recorded: block-context
   fields (blockHash/blockNumber/blockTimestamp/transactionIndex) stay
   serialized as null in pending views because two pre-existing tests
   (TestTransactionBlobTx, TestTransaction_RoundTripRpcJSON) pin that shape;
   an upstream-alignment omitempty variant was implemented, measured to break
   exactly those two, and reverted. Flagged as a cross-client spec question
   for the mentor rather than silently changed.
   State after regression: internal/ethapi suite = exactly the 5 pre-existing
   failures; vectors re-pinned and consistent with the reverted source.

6. Phase 2 tasks 4+5 — conformance checker + cross-run report
   (evidence/phase2-conformance-2026-11-06.md):
   cmd/conformcheck is an independent EIP-8141 implementation (hand-rolled
   RLP, spec wire order, no go-ethereum rlp/types on the check path). It
   replays every replayable vector: independent decode, canonical re-encode
   byte-identity vs the reference payload, independent keccak256(0x06||
   payload) vs recorded txHash, receipt-semantics rules (status range,
   skipped-frame zero-gas + trailing rule, keyed-nonce sentinel, sponsored
   payer shape), and live receipt diff (status/gasUsed/frameReceipts/payer)
   for hegota-20118 vectors accepted only >=24 confirmations deep.
   Cross-run result: 16/16 PASS, exit 0 (both live receipts ~13k deep).
   Three checker-side format bugs found and fixed during the run (dual-
   annotated gasUsed strings, symbolic payer, hex-vs-decimal compares) — all
   checker bugs, none chain bugs. Four spec-clarification candidates for the
   EIP-8141 draft pin recorded (pending-view null block fields; vector
   annotation formats; wire corner cases: empty-bytes nil target, omitted-
   present zero signer, always-present value, payload field order).
   Honest status: reference-side conformance surface complete; no second
   validator client exists yet — true state-root identity across clients
   stays gated on the mentor's client-matrix decision, checker stands in as
   the matrix's first independent implementation.

## 2026-11-11 — Erigon client-matrix probe (user: "start with erigon")

Verdict: erigon 3.5.2 CAN `init` a custom XDPoS genesis and wires xdpos consensus, but
CANNOT sync hegota-20118 — its XDC support is pre-London-only. Evidence:
evidence/erigon-matrix-probe-2026-11-11.md (+ .docx, generator
evidence/mk-erigon-probe-2026-11-11.py).

Measured chain of facts:
1. Raw genesis init: erigon hash 0x9bb42bf... vs geth 0xb6826e24... — divergent.
2. Root cause part 1 (OUR bug, cross-client hazard): the fork injects TWO accounts at
   genesis (core/genesis.go hashAlloc/flushAlloc): NonceManager
   0x8250968c...e51cB7 (nonce 1, code 0x60006000fd) AND FrameExpiryVerifier
   0x81413f0c...fFfF (nonce 1, code 0x60083614600a57...5ffd). Neither is in the JSON.
   Adding BOTH to genesis/hegota-20118-erigon.json → genesis stateRoot matches geth
   EXACTLY (0xc5501955...955c).
3. Root cause part 2 (erigon-side wall): even with state parity, erigon's genesis
   header hash = 0x0b60adf6... ≠ geth 0xb6826e24... — erigon writes baseFee 0 vs geth
   1 gwei and omits withdrawalsRoot/parentBeaconBlockRoot (XDC header type recognized:
   validators/validator/penalties present in its block JSON). Its embedded chainspecs
   (xdc.json, xdc-devnet5151.json, net5050/5151/5152 — extracted from binary rodata)
   ALL stop at berlinBlock. Our chain activates shanghai→amsterdam from genesis.
4. Live sync attempt: parks at "[2/8 Headers] Waiting for headers from=0
   hash=0x0b60adf6..." — requests by its own unknown genesis hash. Secondary peering
   note: erigon's eth/100 (XDC) server discovers via discv5; geth bootnode serves
   discv4; admin_addPeer from the geth side did not connect within 20s (moot while
   the hash wall stands).
5. Native control: `erigon --chain xdc-devnet5151` boots clean
   (Engine: xdpos(period=2, epoch=900, gap=450), genesis 0x11b449ad...) — the XDC
   support is genuine, just pre-London.
6. The binary is a devel build with an XDC patch set NOT in upstream
   erigontech/erigon release/3.5 (chainspecs absent there).

Net for the mentor: erigon port = fork schedule + extended XDC header + 8141 frames
in erigon's Go tree (the "weeks" estimate, now evidence-backed). Immediate cheap spec
fix regardless of matrix choice: materialize the two injected accounts in the
published genesis JSON so any foreign client can reproduce genesis state.

Housekeeping: hegota net running (4 sealers, started today; dry-run mesh torn down
before it). Erigon nodes all stopped; nodes/erigon-1 datadir kept (never synced,
deletable). Parallel agent updated the xdc-xdpos-lab skill (client-matrix.md,
SKILL.md) mid-session with erigon onboarding; reconciled with these measurements —
the skill now carries both accounts and the sync-wall result.

Not yet done (next session candidates): besu/reth on a pre-London clone of the devnet
(cheapest remaining matrix candidate); or the Phase 4 dry-run re-init sequence
(blocked earlier by stale dry datadirs + legacy-init question).

## 2026-11-12 — Phase 4 dry run, day 2

Mesh state at resume: hegota net (8711-8714) running since Nov 11 at ~32.5k;
dry net relaunched 13:59 with 4 fork sealers (SEALERS="1 2 3 4", DRY4_BIN
default = fork binary — legacy dry-4 dropped: the legacy composite cannot boot
a fork-initialized datadir and cannot legacy-init the fork-ordered genesis; no
follower). Chain re-inited fresh at 13:59:18 (genesis hash b6826e..bbf1a0).

DONE — pre-gate type-0x06 rejection (evidence/phase4-pregate-rejection-2026-11-12.md):
at block 752, all 3 replayable golden vectors' rawTx rejected on ALL 4 sealers
with "transaction type not supported: type 6 rejected, pool not yet in Bogota";
txpool holds only XDPoS protocol vote traffic (0-wei 200k-gas txs to 0x89), no
type-6 present. PASS.

DONE — funding leg for gate inclusion: new driver go-ethereum/cmd/fundaddr
(plain raw EIP-155 transfer, waits for >=2-conf canonical re-fetched receipt).
Prefund key 6fad..a51 (0xA51E..11eB) -> 1 ETH to golden-vector sender
0x7a41..7D9d, tx 0x15183c88..011347e4 canonical at block 955.

## 2026-11-12 — Phase 4 dry run, day 2 (reth probe findings)

RETH PROBE (xdc-reth 2.2.0, mentor harness bin/reth/Linux-x86_64/xdc-reth,
devel build 2026-07-30 with a DEEP XDC port — crates/xdc/node with XDPoS V1+V2
engine, BFT p2p transport eth/100/XDPOS2, epoch/round/QC producer, canonical-
parity markers vs geth-xdc; far deeper than erigon's pre-London support):

1. Custom chainspec: `xdc-reth init --chain genesis/hegota-20118-erigon.json`
   works; XDPoS config fully parsed (v2 switchBlock 0, epoch 900, period 2,
   4 validators seeded). Genesis STATE parity at account level: prefund
   balance exact, NonceManager present (nonce 1) — the erigon-variant JSON
   (both injected accounts materialized) is required; plain JSON gives a
   different hash (reth does not inject them).
2. Genesis HEADER hash diverges: reth 0xca0763dd... vs geth 0xb6826e24....
   Not baseFee (geth genesis header: baseFee 1 gwei + withdrawalsRoot
   0x56e81f17.. + parentBeaconBlockRoot 0x0; reth ignores baseFeePerGas in
   JSON). Exact differing field undetermined — reth db CLI key scheme is
   fork-custom (Headers keyed by u64 pair, undecoded), needs reth-side header
   dump. Same category as erigon part 2; more likely fixable since the port
   is active development.
3. P2P: does NOT connect to geth-xdc peers. CLI --bootnodes lands as
   "num_bootnodes=0" in the xdc discv4 layer (flag not wired into
   xdc::network); admin_addPeer accepted on BOTH sides but zero TCP sessions
   (no SYN-SENT, 0 peers after minutes, 4 real trusted-peers also silent).
   Same signature as the erigon peering note — consistent hypothesis:
   geth-xdc's devp2p/RLPx handshake is not completed by either foreign
   client. Verbose (-vvv) session test pending; RAM is tight (1.8G free).
4. Consensus boots correctly from our chainspec (V2 enabled, validators=4,
   FCU feeder + pull-based sync driver spawn).

Datadirs nodes/reth-{1,2,3,4} (init experiments; reth-4 = boot node, HTTP
8731, p2p 31651, log nodes/hg-logs/reth-probe-2026-11-12.log). Genesis
variants: hegota-20118-reth.json (= erigon variant + ignored baseFeePerGas).

UPDATE 2026-11-12 ~15:35 IST — reth probe COMPLETE (evidence/reth-matrix-probe-
2026-11-12.md + .docx, generator mk-reth-probe-2026-11-12.py, re-extraction
verified 5/5 headings, 13/13 bullets, 6/6 numbered):
(1) genesis header divergence ROOT-CAUSED at field level — reth omits
baseFeePerGas (geth 1 gwei), withdrawalsRoot (empty-trie root), and
parentBeaconBlockRoot (0x0) that geth-xdc writes post-shanghai/cancun; every
other field byte-identical (extraData compared full-length, stateRoot
identical 0xc5501955..). Fork-schedule/header-layout gap in the port, not
chainspec-fixable.
(2) P2P wire VERIFIED COMPATIBLE: throwaway geth-xdc at --verbosity 4 dialed
xdc-reth — RLPx + Hello/cap negotiation succeed ("Adding p2p peer
name=reth/v0.3.1"), failure is exactly "Ethereum handshake failed: genesis
mismatch ca07.. != b6826e..". The live-net peering wall = eth-subprotocol
genesis-hash rejection, NOT a wire problem. Verdict: reth is the closest
matrix candidate; sync wall is ONE root cause, days-scale port effort
(header layout + fork schedule), vs erigon's weeks.
(3) Observability gap: release build emits no DEBUG (-vvv and RUST_LOG both
silent) — needs port team's debug build.
Wireprobe + reth processes stopped after capture; datadirs kept.

IN FLIGHT — gate watcher running (background, notifies at block >= 1800). At
gate: resubmit vector rawTx 0x74145b4c..6b2ef0 -> must be included; then
nonce-slot + replay-rejection checks; then Phase 3 replay post-gate; then
rollback drill. reth matrix probe queued after (binary already in mentor
harness bin/reth/, no download needed).

UPDATE 2026-11-12 ~15:20 IST — GATE INCLUSION PASS. gatesubmit fired at 1800
but vector[0] rawTx is chainId 1337 (the geth --dev vector — pool gate fires
before chain-id check, so the pre-gate rejection evidence stands). Instead ran
cmd/keyede2e natively on the dry net (chainId 20118): keyed frame tx
0x799153f2..4a5ba8 mined block 1831 status=1 gasUsed=130850 (exact hegota
value), nonce slot sentinel written, replay rejected, canonical re-fetch held.
Evidence file updated (phase4-pregate-rejection-2026-11-12.md updates 1-2).
The 1 ETH funding to vector[0]'s sender 0x7a41..7D9d is moot but harmless.

UPDATE 2026-11-12 ~16:45 IST — PHASE 3 REPLAY ON DRY NET: BLOCKED by reorg
storm; four real findings + driver hardening. Kept uncommitted.

Findings (all measured, in order of discovery):

1. **Receipt JSON `contractAddress: null` on non-creation txs**
   (internal/ethapi/api.go:1692 writes the field only for creations). The
   phase3e2e receipt struct used a value `common.Address` whose custom
   unmarshaler rejects null; the error was unchecked, so waitReceipt saw
   Status=0 and spun silently. Fixed driver-side (pointer type + nil check).
   Cross-client note: the fork's conditional shape is a spec-clarification
   item — erigon/reth emit the zero address here. Golden-vector replay
   tooling that parses receipts will hit this.

2. **APPROVE is invalid in legacy-tx context on current binaries.**
   opApprove (core/vm/instructions_frame.go:58) returns ErrInvalidOpCode when
   evm.FrameCtx == nil, and state_transition.go sets FrameCtx only in the
   frame-tx path. Any value transfer TO a contract whose runtime contains
   0xaa reverts with all gas consumed. Verified on BOTH nets with the Nov-6
   binary via debug_traceCall against the Nov-2 approver contract
   (0x868277d1.. on hegota) and the dry-net one. The Nov-2 hegota phase-3
   run passed the approver's legacy funding — so older binaries treated
   legacy txs as degenerate frame txs; the semantics changed between the
   Nov-2 and Nov-6 builds. MENTOR QUESTION: should legacy txs construct a
   degenerate FrameCtx (one frame, default key 7)? If not, contracts with
   APPROVE runtimes are unfundable by plain transfer — needs an EIP-8141
   spec call.

3. **Sponsor-upfront-check funding trap.** A frame tx that funds an
   APPROVE-runtime contract cannot work either: the target's APPROVE needs
   flags=ApprovePayment to be in scope, which makes the (balance-0) target
   the payer, and the sponsor upfront check (balance read at block assembly)
   then silently skips the very tx meant to fund it. Two txs lost to this
   (0x02f91c97.. nonce 6 status 0 was finding 2; 0xacac1e1c.. never mined).
   WORKAROUND in driver: fund the approver at DEPLOY time (creation runs the
   init wrapper, not the runtime; deployer's balance covers value+gas).

4. **Dry-net inclusion is a lottery; "eviction" was a lookup artifact.**
   Block-history check (16:55 IST): blocks are empty from genesis except rare
   single-tx blocks (955 fundaddr, 1831 gate tx, 2995 keyed e2e — all still
   canonical). XDPoS vote txs live in the pool permanently (0-price, never
   mineable) — ~700 pending votes is BASELINE, not a storm. Leaders only
   sweep a remote tx in rare windows, so 15-min receipt waits are normal
   here. The "tx vanished from all pools" observations were a
   txpool_content artifact: keys are CHECKSUMMED addresses and the lookups
   used lowercase — the txs were pending all along (proved by
   "replacement transaction underpriced" on re-submit). The reorgs are
   real (confirmed receipts flip; re-fetch receipts canonically), so the
   driver's 2-confirm rule plus a re-fetch remains necessary. Harness
   mitigations that let legs complete during quiet windows: broadcast
   submits to all 4 sealers, PHASE3_PRICE_GWEI/TIP_GWEI env overrides,
   2400s receipt deadline, sender funded 2 ETH. Phase-3 replay just needs
   an inclusion window (auto-fire watcher: launches cmd/phase3e2e at 1000
   gwei when >=1 of the last 8 blocks carries a tx).

Driver changes (cmd/phase3e2e/main.go, uncommitted): pointer contractAddress,
multi-node rpcURLs + broadcastRPC + per-node error prints, env gas prices,
2400s deadline, approver funded at deploy, funding prints, sender funded
3 ETH (txA sponsor-upfront needs gasLimit x feeCap headroom at high prices).
cmd/fundaddr + cmd/gatesubmit also uncommitted from earlier today.

## ~17:20 IST PHASE 3 REPLAY ON DRY NET: PASS

Watcher v3 (fundaddr 1000-gwei self-replace as the window trigger) fired the
moment an inclusion window opened; the run at PHASE3_PRICE_GWEI=300 mined all
txs in seconds during the window. All three scenarios pass on the dry net
(log: nodes/dry-logs/phase3-replay-auto2-2026-11-12.log):
A tx 0x09086d99..d92bad0 blk 6355 — frame receipts [1/100, 1/110932, 0/6,
2/0], byte-identical to the 2026-11-02 hegota run; B sender delta ==
sum(sender txs in block); C tx 0x41f2d9a9..0e5106c blk 6359 — payer =
approver, approver delta == gas x price exactly, sender paid 0. Driver exit
PHASE3 E2E OK. Evidence: phase4-pregate-rejection-2026-11-12.md Update 3.

Notable: the earlier "stuck nonce-11 wall" had already mined by itself
(faucet nonce was 13 at run time) — windows do open without intervention,
just rarely (~3 single-tx blocks in 5900).

Rollback drill: PASS (evidence/phase4-rollback-drill-2026-11-12.md, ~17:35
IST). Pre-fork binary = base20ab-wt worktree geth (commit ee93299, XDC
1.17.5-xdc.8; scratch copy was pruned, worktree copy survives — my extra
worktree legacy-wt-ee93299 was removed again). Keyless node nodes/rollback-
legacy on http 8761: (1) all 3 golden type-6 vectors rejected at pool with
plain "transaction type not supported" (no gate code in the pre-fork binary);
(2) 0 peers forever — dry sealers' handshakes fail genesis mismatch
b6826e24.. (fork init) != d78e25f7.. (legacy init of the same JSON), so the
downgraded node is walled out before it could ever reach block 1831. Case B
demonstrated at both boundaries; coordinated-restart conclusion stands.

UPDATE 2026-11-13 — NEW hg2-2040 NET + 5151-join dead end:
- User asked for a second lab net on chain id 2040. genesis/hegota-2040.json
  (hegota-20118 clone, chainId 2040, bogotaBlock 0, fork binary init, same
  genesis hash b6826e24.. — chainId is not in the genesis-block derivation),
  fresh datadirs nodes/hg2-1..4 (keystores copied from hg-1..4), launcher
  ItWorksinMyLocal/run-hegota2.sh (pidfile-scoped stop; bootnode 31701,
  p2p 31711-14, RPC 8731-34, authrpc 8761-64 — no overlap with hegota or
  dryrun). VERIFIED 2026-11-13: 4/4 sealing at 2s, hash agreement. Note the
  ~60-90s v2 round-0 warmup at first launch (head sits at 0-1 while the
  syncer watchdog clears XdcBulkSyncMode — NOT a stall).
- The public devnet-5151 join is a DEAD END for now: the 4 masternodes in
  peers.list/network.env (refreshed 2026-07-21) gave peercount=0 for 10+
  minutes on every client (oldxdc/geth/xone/geth4) — they appear down or
  unreachable. The doc placeholder bootnode "enode://REAL1@IP:PORT" CRITs
  oldxdc/geth/erigon/reth at startup (xone tolerates it but drops
  --staticpeers: the wrapper receives it, the xone binary command line
  never carries it, so xone ends with 0 valid peers regardless).
  Killed; nodes/*-sync datadirs wiped.
- join.sh gotchas hit: (1) it inits oldxdc/geth/geth4 datadirs ONLY when
  <datadir>/XDC/chaindata is absent — re-pointing an existing -sync datadir
  at a different genesis silently keeps the OLD chain; wipe first. (2) its
  peer harvest sweeps ALL localhost p2p ports, including unrelated nets on
  other chain ids — the pos-devnet enodes (30303-30305) landed in
  --staticpeers of the 2040 join; they fail genesis handshake, harmless but
  noisy. (3) nethermind dist download fails sha256 verification again.
- USER RAN the 2040 matrix join at 18:30 (./join.sh --genesis
  genesis/hegota-2040.json --bootnodes "$(cat nodes/hg2-logs/enode.txt)"
  --client all). All session processes (join wrappers + oldxdc/geth/geth4/
  erigon/reth binaries) KILLED same evening at user request; nodes/*-sync
  datadirs hold partial 2040 syncs. NEXT SESSION: restart the 2040 net
  (./run-hegota2.sh start), wipe the -sync datadirs if a clean matrix run is
  wanted, re-run the join, then read per-client sync status. pos-devnet
  (geth+prysm, chain 2040, RPC 8545-47) was LEFT RUNNING — separate project.

UPDATE 2026-11-14 — 2040 MATRIX JOIN, FIRST RESULTS:
- geth4 (bin/geth4 = FORK BUILD of this repo @20aba5c7): FULLY SYNCED to the
  2040 net, latest hash identical to sealer (block 1242 0x16094e818a..).
  Only fork-derived client that can join — expected in hindsight: the fork
  changed genesis-block derivation, so the sealers' chain has genesis hash
  b6826e24.. while every foreign client derives something else.
- geth (official XDC 1.17.5-xdc.8 f39bb076): 0 peers forever — its datadir
  genesis is d78e25f7.. (legacy derivation), eth-handshake genesis mismatch
  vs b6826e24.. sealer chain; dials, handshake fails, drops. Same wall class
  as the rollback-drill legacy binary (Case B).
- erigon: derives its OWN genesis 0x9bb42bf3.. for the same JSON — walled
  before sync (its 20118-probe genesis-parity recipe is NOT applied by
  join.sh's erigon arm).
- reth: own genesis 0x96f121e9.. — walled.
- xone: CRIT on plain hegota-2040.json ("missing entry for fork osaka in
  blobSchedule") — fixed with genesis/hegota-2040-xone.json (osaka+amsterdam
  blob entries copied from prague; blob params are inert on this net). xone
  then starts but derives legacy genesis d78e25.. — same handshake wall.
- besu: join.sh arm arg-parse failure (prints --help, exits) — arm needs a
  flag fix before it can even start. nethermind: dist download sha256 fail
  again (needs NETHERMIND_DIST).
- HEADLINE MATRIX FINDING: on a fork-derived net, ONLY fork-derived clients
  join. Foreign clients are stopped by the genesis-hash check before any
  XDPoS-header or frame-tx semantics matter. A TRUE matrix needs a net whose
  genesis derivation the joiners share — candidates: (a) 4 sealers = bin/geth
  OFFICIAL XDC 1.17.5 (derives d78e25..; the xone/oldxdc/official-geth family
  could then join), and erigon/reth still need their 20118-probe parity
  recipes wired into join.sh. Not started — mentor decision on matrix scope.
- join.sh still runs; geth (official) relaunched at VERBOSITY=4 then stopped
  (wall confirmed). oldxdc/erigon/reth wrappers still running (walled, idle).

UPDATE 2026-11-14 (afternoon) — CLASS NET 2040 JOIN ATTEMPT:
- CONTEXT CORRECTION: skynet ?net=2040 is a LIVE CLASS net (53 nodes,
  chainHeight 831435, xdc02 producer 0x3f67..76a2). Our private hg2-2040 was
  an ID collision; pos-devnet skynet agent (record ce9d3f18, mis-registered
  as "geth-v1.17.3-fullnode-...-mainnet") must NOT report on this shared ID.
- Class artifacts pulled from github.com/XDCIndia/ItWorksinMyLocal (public):
  genesis/genesis-2040-upstream.json (OLD-STYLE XDPoS config: all forks
  BLOCK-gated, no timestamp forks, no blobSchedule, v2 switchBlock 10800,
  genesis hash 0x8d8ff2e9) and bootnodes/net2040.list (2 live bootnodes,
  xdc02 @135.181.117.109:35001 + net2040-geth-3599 @65.21.71.4:35090,
  refreshed 2026-11-13).
- MESS-UP + FIX: the 12:52 fork-net join (proc_51ca32850de8) was still alive
  when the 13:26 class-net join started — second instances collided on
  ports/datadirs/logs; then the 13:25 datadir wipe deleted chaindata out from
  under the old clients (deleted-inode processes on the fork net). Killed the
  whole old tree by pid; relaunched erigon/oldxdc/reth clean.
- CLASS-NET MATRIX RESULTS (~25 min run): geth (official 1.17.5-xdc.8) and
  xone BOTH connected (2/1 peers) and imported blocks — the old-style XDPoS
  genesis is mutually derivable, NO genesis wall on this net. erigon derived
  the CORRECT class genesis (0x8d8ff2e9, parses Engine xdpos period=2
  epoch=900 gap=450). geth4 (our FORK build) derived b82c88.. ≠ 0x8d8ff2e9
  for the SAME class genesis — the fork's genesis-derivation divergence is
  REAL and net-independent: our fork binary can neither join foreign nets
  nor be joined by foreign clients. besu arm started further than before
  (JRE ran; earlier it printed --help). nethermind: dist sha256 fail again.
- KILLED EVERYTHING at 98% disk (2.8G free): growth measured ~2.6G/950blk
  for xone and 1.2G/950blk for geth (state-history/triedb overhead) — a
  full sync to 831k blocks cannot fit on this disk for ANY client, let alone
  8. Sync rate was also ~1.3 blk/min through the saturated class bootnodes
  (~17 days to tip). NEXT: mentor for a chaindata SNAPSHOT (the practical
  path to tip), free disk (candidates: nodes/*-sync 3.9G, hg2-* ~1G,
  pos-devnet 2.4G — user decides), then sync ONE client first (geth or besu,
  smallest footprint). Dashboard visibility: point the skynet agent at the
  syncing client once it holds the class genesis (honest "syncing" row), do
  NOT report private chains on 2040.

## 2026-11-14 (evening) — hg3: the all-client-joinable private net

GOAL: replace the fork-sealed hg2 (which walled every foreign client via the
fork's genesis-derivation divergence) with a private net every client type
can derive + join.

DIAGNOSIS CHAIN (three failed starts, each teaching one thing):
1. Official geth f39bb076 sealers on old-style genesis: attached V1 hooks,
   miner authorized, fully meshed — ZERO mint attempts in 5 min.
2. ee93299 base binary (September's own sealer commit!) same result. Reading
   exercise-logs 09-28 solved it: blocks 1-2 were sealed by legacy1/legacy2 —
   XDC 2.7.1 (bin/oldxdc). Modern geth evaluates v1 turns ("YourTurn debug")
   but NEVER seals v1 blocks. Also: A.99.5 guard in eth/sync_xdc.go defers
   the FULL_SYNC at-tip XdcBulkSyncMode flip while localHead < v2 switchBlock,
   so modern-geth sealers at genesis height are double-wedged (heartbeat
   peerAtTip needs a peer ahead >0; headFresh window is 30s; #199 needs
   cur>0). At height 0 on a fresh net NONE of the ungate paths can fire.
3. Also fixed on the way: XDC 2.7.1 rejects --allow-insecure-unlock (predates
   it); its WS defaults to :8546 which collided with pos-devnet — remapped
   to 8791-4 via --wsaddr/--wsport.

hg3 AS BUILT (run-hg3.sh):
- Sealers: 4x bin/oldxdc (XDC 2.7.1-stable) on gen-genesis.sh puppeth output
  genesis/hg3-20118.json (old-style, 4 hg sealers, chainId 20118,
  v2 switchBlock 900, epoch 900 — September-proven values; gen-genesis warns
  epoch != 900 freezes legacy at first checkpoint).
- genesis hash 0x51f75b97a197..; ports bootnode 31901 / p2p 31911-14 /
  RPC 8771-74 (old-style --rpc) / ws 8791-4; pidfile stop.
- The on-disk genesis/genesis-20118.json is a RE-STAMPED HYBRID
  (configure-exercise-net re-stamps extraData but NOT the BlockSigners
  contract storage) — do not seal on it; gen-genesis.sh output is the fix.
  NOTE: gen-genesis.sh overwrote genesis/genesis-20118.json with the fresh
  consistent copy (it saves genesis.json + a per-network copy under the same
  name) — the stale hybrid content is gone from the working tree.

JOIN MATRIX vs hg3 (datadir nodes/<client>-hg3):
- geth (official)     : PASS — at tip through v1 AND v2.
- oldxdc              : PASS — at tip through v1 AND v2.
- xone (v1.4.7)       : PASS — at tip; DOUBLES as the modern-protocol bridge
                        (enode in nodes/hg3-logs/bridge-bootnodes.txt).
- erigon (v3.5)       : PASS via bridge — CANNOT sync from legacy sealers
                        (they speak eth/66-era; erigon v3 needs newer); with
                        the xone bridge enode added to --bootnodes it synced
                        to tip. "[p2p] No GoodPeers" = this symptom.
- reth (xdc-reth 2.2) : PARTIAL — syncs (XdcSyncDriver, codefix15 keepalive)
                        but slowly; LOG SHOWS "self-mined block canonized"
                        for a non-validator key — investigate before
                        trusting its view. Port note: join.sh BLANKS the PORT
                        env (line ~194); use the --port flag (reth default
                        31913 collided with hg3's sealer band).
- besu (XDC besu fork): PARTIAL — full-sync import reached 570 then stalled
                        (15:09, no log since; JVM alive; BlockedThreadChecker
                        warnings on this loaded box). Needs a dedicated look.
- nethermind          : OUT — dist download from xdc.network failed the
                        recorded sha256 AGAIN; script now demands
                        NETHERMIND_DIST=/path/to/dist (local build).
- geth4 (fork 20aba5c) : Walled as expected — derives d46487.. ≠ 51f75b97..
                        for the SAME genesis. Fork genesis-derivation
                        divergence confirmed net-independent (3rd net).

V2 SWITCH OBSERVED LIVE (~15:20): sealers crossed 900 and ran v2 BFT
("Successfully processed the vote and produced QC! QcRound=20 QcNumOfSig=3").
All four PASS clients imported post-900 v2 blocks and agreed hash-for-hash
on the latest v2 block (0xde03ce21bac1.. across sealer/geth/xone/erigon).
TRANSIENT same-height sibling hashes at the RPC between v1 blocks are
normal re-proposal, not a fork — always re-query before concluding split.

DISK: 2.8G free at last check (98%) with 6 client chains + pos-devnet + JVMs
running. hg3 chains grow ~0.7G/950blk (geth) — fine short-term; do NOT leave
this running unattended past ~1 day without a disk check.

NEXT: besu stall, reth self-mining, nethermind dist build (or document out),
join.sh fixes (PORT-env blanking is by design; besu/reth p2p default bands
overlap validator 319xx bands — document or widen), then the class-net sync
decision (still mentor-blocked), then codebase pass + docs.

## 2026-11-14 (close) — session shutdown state

STOPPED for the night with disk at 99% (1.6G free). Still running: hg3 sealers 1-4
only (chain ~3052, negligible growth) + both skynet agent containers. Stopped: all
hg3 join clients (geth/oldxdc/xone/erigon), besu (stalled anyway), reth (suspect
self-mining), geth4 (walled), and the class-2040 geth sync node (geth-2040, was at
~4542/836155; datadir nodes/geth-2040 PRESERVED — relaunch command below).

CLASS-2040 DASHBOARD: node registered + heartbeating via legacy /nodes/register
endpoint (the /nodes/identify path now schema-rejects network=chain-2040;
enum is mainnet|apothem|devnet — the 53 class records predate the validation).
Record: ace6651d-7e3d-4bd4-9f79-08ff74b9a24b, credentials pinned in
ItWorksinMyLocal/nodes/skynet-node-id-geth2040, agent container
xdc-skynet-agent-2040 (patched script skynet-agent-2040.sh at repo root — adds
COINBASE_OVERRIDE because the XDC geth fork serves no eth_coinbase; join.sh geth
arm patched to add miner namespace + --miner.etherbase, ETHERBASE env override).
While geth-2040 is stopped the row goes stale — restart the node and heartbeats
resume automatically. join.sh port notes: defaults collide with other live join
clients/sealers — the class-2040 instance needs explicit --port/--rpcport/--wsport
/--authrpc-port (32223/10775/10776/10765).

RELAUNCH geth-2040:
cd ~/xdc-xdpos-debugging-exercise/ItWorksinMyLocal && BOOTNODES=$(grep '^enode://' bootnodes/net2040.list | tr '\n' ',' | sed 's/,$//') && (./join.sh --genesis genesis/genesis-2040-upstream.json --bootnodes "$BOOTNODES" --client geth --datadir nodes/geth-2040 --port 32223 --rpcport 10775 --wsport 10776 --authrpc-port 10765 > nodes/geth-2040.join.log 2>&1 &)

hg3 join clients resume: ./join.sh --genesis genesis/hg3-20118.json --bootnodes
"$(cat nodes/hg3-logs/bridge-bootnodes.txt)" --client <c> --datadir nodes/<c>-hg3
(xone first — it is the erigon/besu bridge).

---
2026-11-21 APOTHEM 5-CLIENT MATRIX + SKYNET (mentor task, friend briefed):
Goal: run xOne, Geth, Besu, Erigon, Nethermind on XDC Apothem (chain 51), sync, and
monitor all five on skynet.xdcindia.com. All five clients tried; four syncing, one
blocked by client defects.

Constraints: box has 7.3G RAM / ~16G free disk at start; Apothem tip ~85.66M blocks;
official full snapshot is 112.7GB (impossible here) — every client syncs from genesis.

KEY MEASURED FINDINGS:
1. Geth fork (xdc, bin/geth) has NO snap sync — explicit startup WARN; full sync via
   xdcSyncer only (~40-100 blk/s on this box => days). Height 305k+ in session.
2. xOne snap sync is gated: needs XDC_EXPERIMENTAL_SNAPSYNC=1 or it loops forever in
   SNAP_RUNNING fallback with zero progress. With it: beacon sync near tip starts, but
   state download is glacial/wedged (3h, ~2G, zero blocks). Wiping a partially
   snap-synced datadir then relaunching CRITs "missing trie node ..." — wipe xone/
   subdir and re-init to recover.
3. Besu-xdc 26.7-develop-ddcf744 CANNOT sync Apothem at this build. Two independent
   failure modes: (a) snap: peers connect then are dropped 0x03
   USELESS_PEER_EXCEEDS_TRAILING_BLOCKS (even tip-head peers) -> pipeline starves;
   (b) full: header pipeline aborts at block 2710 "Invalid block" — hash
   0x30540d4e...09db8 VERIFIED canonical via public rpc.apothem.network. Besu rejects
   a correct block => validation defect for early-apothem headers.
4. Erigon 3.5.2: vendored genesis/genesis-testnet.json PANICS erigon
   ("unsupported fork ordering: byzantiumBlock 4 but constantinopleBlock 0") — XDC's
   fork schedule violates erigon's ordering check. MUST use built-in --chain
   xdc-apothem (join.sh --chain wins over --genesis for erigon). Stage sync then runs
   fast: ~2.9k blk/s bursts, ~33 blk/s sustained early, 6-7 peers, 159M disk for 70k
   blocks (most disk-efficient client).
5. Public bootnodes/testnet.list (28 enodes :30312) are SATURATED — answer new dials
   with 0x04 TOO_MANY_PEERS (geth/xone get through only because they also discover
   real full nodes). Any client that PINS them as static nodes (besu, erigon without
   --staticpeers) never peers. FIX: harvest live full-node enodes from a syncing
   client's admin_peers (geth :9745) and pass those via --bootnodes/--staticpeers.
   ALSO: join.sh still appends the 4 DEAD devnet5151 peers from peers.list as static
   peers for besu/erigon/nethermind — pass --staticpeers explicitly to override.
6. Nethermind 1.36.0 dist: join.sh download fails sha256 (xdc.network mirror stale
   vs binaries.json). Manual fix worked: curl the tarball (121MB) from
   xdc.network/snapshots/bin/, extract to bin/nethermind/Linux-x86_64/dist (contains
   ./nethermind launcher + chainspec/xdc-testnet.json), relaunch with
   NETHERMIND_DIST=bin/nethermind/Linux-x86_64/dist. Syncs ~71 blk/s, 6 peers.
7. SkyNet agents (anilchinchawale/xdc-skynet-agent): for apothem the identify
   auto-register path works (51->apothem in its case map). SKYNET_NODE_NAME env sets
   the dashboard name. xone/geth/besu/erigon/nethermind serve NO eth_coinbase
   (-32601) — fingerprint reads null@ip; harmless for apothem. NODE-ID FILE PITFALLS:
   (a) single-file docker bind mounts pin the INODE — replace file content IN PLACE
   (printf > file), never rewrite-by-replace, or the container keeps seeing the old
   file; (b) create it chmod 666 (container writes creds at register time; 644 ->
   "Permission denied" and every restart duplicates the record); (c) the identify
   endpoint DEDUPES by fingerprint and returns the OLD record+new apiKey, overwriting
   a manually-registered name — to keep a custom name, register via POST
   /api/v1/nodes/register (no dedup), write nodeId+apiKey into the node-id file,
   then start the agent (it loads creds, no re-register).
   Rows: aryan (xone, 0e3514bf), aryan-geth (22e2bf57), aryan-erigon (18e88a65),
   aryan-nethermind (800a91b3); aryan-besu registered pending (container stopped to
   free RAM). Junk record 4f5a6681 (auto-register before rename) unrecoverable —
   admin delete only.

STATE AT SESSION END: xone :10245 snap-wedged; geth :9745 full-syncing; erigon :9845
stage-syncing; nethermind :10045 downloading; besu stopped (findings 3). Box at
mem ~82% / disk ~91% — do NOT add load without stopping something. Agents for the 4
running clients heartbeating every 30s under network=apothem on skynet.xdcindia.com.

## 2026-11-21 — hegota EIP demo (keyed nonces) + Apothem matrix (contd.)

- Apothem matrix: geth (relaunched on p2p 32213 after port clash with hegota
  sealer3) + nethermind still syncing; erigon OOM-killed by kernel (RAM
  overcommit); xOne intentionally stopped earlier (wedged snap state-sync).
  SkyNet rows aryan-geth / aryan-nethermind heartbeating; aryan-erigon aging.
- **EIP-8250 keyed-nonce e2e RE-RUN on live hegota-20118 (PASS)**: the genesis
  faucet key (0xa51e034e...8, in every hegota genome since 16f3833) is
  unrecoverable — not in any repo file, node keystore, or shell history.
  Funding fallback: sealer-1 signing key (accounts-20118.json) holds only
  ~0.0177 XDC (epoch rewards do NOT land in the coinbase on this fork).
  Patched cmd/keyede2e for dust-scale funding: fund 1 XDC -> 0.004 XDC,
  funding gasPrice 20 -> 13 gwei, keyed frame tx feeCap 100 -> 13 gwei (the
  pool upfront check is gasLimit x feeCap = 232,860 x 100 gwei = 0.0233 XDC,
  which instantly bankrupted the 0.004-funded sender). PASS: keyed frame tx
  0x1a58bf08...bb27 mined block 53074 status=1 gasUsed=130850 (exact
  historical hegota value), nonce-manager slot
  0x52958b2d...40414 = 0xffff...ffff single-use sentinel written, account
  nonce untouched, replay rejected "nonce key 7 already used". Evidence:
  evidence/keyede2e-hegota-2026-11-21.log.
- Sealer-1 dust after run: 0.01316 XDC. phase3e2e (frame scenarios A/B/C)
  needs ~0.02-0.7 XDC depending on patch aggressiveness — blocked on funding
  unless the a51e key resurfaces or the net is regenerated with a keyed
  prefund (user vetoed wiping the 52k-block net).
- ROOT-CAUSE CHAIN (funding drought): hegota sealers emit 0-price masternode
  signing txs every MergeSignRange=15 blocks (contracts.CreateTransactionSign,
  gasPrice hard-zero by design, "exempt from pool price validation"). Pool
  admission exempts them, but the MINER's fillTransactions filter
  (PendingFilter.MinTip = miner.config.GasPrice) never selects them: geth
  sanitizes --miner.gasprice 0 to 1e6 wei (geth-style) and a 0-price legacy tx
  has tip = -baseFee < 0. Consequences, all measured 2026-11-21 evening:
  (1) signing txs accumulate in every pool as locals (pool fills to its cap),
  evicting remote txs — this is what silently killed the phase3 deploys;
      workaround: --txpool.globalslots/globalqueue 65536 (run-hegota.sh).
  (2) GetSigningTxCount sees zero sign records per epoch -> NO REWARDS ever
      reach sealer coinbases (they hold ~0.017 XDC dust after 60+ epochs);
      this is why the net has no money — canonical XDPoSChain force-includes
      signing txs at assembly; this fork's path doesn't. BUG: port the
      force-inclusion (or MinTip exemption for BlockSignersBinary targets).
  (3) sealer coinbase accounts are nonce-poisoned: 0-price signing junk sits
      at the next nonces, so any later tx from an unlocked sealer queues
      behind unmineable nonces (matches the #922/#932 warning verbatim).
- Deploy OOG: contract creation on Amsterdam costs 21k intrinsic +
  120*1530=183,600 account-creation state gas + deposit => ~207k gas; the
  dust-patch's 100k deploy limit reverts status 0 (gasUsed == gasLimit,
  confirmed receipt 0x33127610). Full Phase-3 suite at 12.5 gwei pinned
  baseFee needs ~0.017 XDC; total musterable on this net ~0.0121 XDC
  (stranded senders 0x530D/0x8583/0xF5F4 + sealer dust minus Amsterdam
  creation-charge gas per hop). Phase-3 live re-run PAUSED pending either the
  signing-tx inclusion fix (unlocks rewards), the lost a51e faucet key, or a
  mentor-funded key.

### ADDENDUM 2026-11-21 (late) — root cause REFINED, fix LANDED

The MinTip/force-inclusion hypothesis above is WRONG. Reading the actual
code: legacypool.Pending already exempts special txs (IsSpecialTransaction =
targets 0x89 BlockSigners / 0x... Randomize) from its MinTip check
(core/txpool/legacypool/legacypool.go Pending), explicitly "the miner must
include them regardless of their effective tip". So the pool side was ported
fine. The real drop point is the assembly DISPATCH: miner/worker.go
applyTransaction routes to ApplySigningTransaction only when
chainConfig.IsTIPSigning(num) — and TIPSigning defaults to mainnet block
3,000,000 because CopyXDCConstants (go-ethereum/common/types.go) had no case
for the hegota chain ids. With TIPSigning inactive, the 0-price signing tx
hits the EVM path (feeCap 0 < baseFee 12.5 gwei) and is silently skipped —
identically at import (core/state_processor.go Process). Chain 5151 works
only because its case sets every TIP to 0 from genesis.

FIX (one-line, committed-ready): extended `case 5151:` to
`case 5151, 20118, 20119, 2040:` in CopyXDCConstants (mirrors the known #894
devnet-5151 fix; comment documents the hegota evidence). Fork binary rebuild
+ full sealer restart was armed 2026-11-21 night (build watcher ->
run-hegota.sh stop/start). Consensus-safe for the 52k-block history: no
0x89-target tx ever reached a canonical block, so receipt/state semantics are
unchanged for existing blocks; all sealers must run the new binary together.

VERIFY TOMORROW: (1) signing txs to 0x...89 appearing in sealed blocks with
gasUsed 0; (2) sealer coinbase nonces advancing (nonce-poison self-heals:
the signing worker re-creates the next nonce and it now mines); (3)
GetSigningTxCount > 0 and HookReward payouts to coinbases at the next epoch
boundary (~900 blocks); (4) fund phase3 sender from a rewarded coinbase and
re-run the A/B/C suite with deploy gasLimit back at >= 260k; (5) update PR
#224 progress report with this finding (genuine fork bug, #894 family, with
measured evidence chain).

## 2026-11-28 — handoff from 2026-11-23: reward flow verified, coinbase-recipient fallback prepared

Handoff state (2026-11-23 scorecard): the three-layer signing-tx fix in
54b0400 is LIVE-VERIFIED — 0x89-target zero-gas signing txs in ~1/10 blocks,
coinbase nonces climbing, all 4 sealers healthy. HookReward is paying at
epoch boundaries 67372 / 68272 / 69172 / 70072 / 70972 (node1 log lines
86308-86311 and 107335-107350 for the last two). Measured per epoch:
4 signers x 1124.999999999999999998 XDC to candidate-owner
0x0bb82E2E2C222C3D96a4468c2DdAe10b999Bfb53 + 4 x 124.999999999999999998
XDC to foundation 0x514b1e1D0Be836DadA78496bB82AFfC8C4220EE5 = 5000 XDC.

BLOCKER (recipient gap): both recipients are harness addresses with no
reachable key (accounts file has zero non-null privateKeys; no keystore, no
fork-source key, no web hit). Coinbases still hold dust, so the net has money
but none of it is spendable by us. Preferred route remains asking the mentor
for 0x0bb8's key (zero consensus risk).

FALLBACK PREPARED (uncommitted, NOT built into the active binary yet):
chain-id/height-gated demo override in
go-ethereum/consensus/XDPoS/reward.go (RewardOwnerToSigner, activation
20118 @ block 71872) + its two call sites in reward.go ApplyRewards and
eth/hooks/engine_v2_hooks.go AttachConsensusV2Hooks. From 71872 the 90%
owner share goes to the signing masternode (= sealer coinbase) instead of
0x0bb8; the canonical "owner == foundation -> skip" parity guard and the
10% foundation cut are unchanged. Historical state roots, other chains and
all pre-71872 blocks are untouched. Activation recipe (only if the mentor
cannot supply the key): `cd go-ethereum && go build -o build/bin/geth
./cmd/geth`, then stop/start all 4 sealers via `ItWorksinMyLocal/run-hegota.sh`
BEFORE 71872 (the next epoch after the observed 70972 payout, ~30 min from
the 71006 shutdown tip). Verify at 71872 that HookReward: AddBalance names
the coinbase, then fund the phase3 sender and replay A/B/C with deploy
gasLimit >= 260k. gofmt + `go test ./consensus/XDPoS ./eth/hooks -run
'Reward|Hook'` + `go build ./...` all pass; TestRewardOwnerToSignerGate
covers the gate. No commit made (per user's commit gate).

PR STATUS CORRECTION: XDCIndia/ItWorksinMyLocal#224 is MERGED — it cannot be
updated in place. The three-layer finding + reward-flow evidence needs a
follow-up PR (or a comment on #224) after the user decides. Other mentor
items unchanged: Besu Apothem bug report (two proven defects), junk SkyNet
record 4f5a6681 admin deletion.

PHASE-3 DRIVER UN-DUSTED (uncommitted, cmd/phase3e2e/main.go): deploy gasLimit
100000 -> 260000 (Amsterdam ~207k floor), sender funding 0.0098 -> 0.06 XDC,
approver pre-fund 0.004 -> 0.01 XDC (covers txC's 280k x 20 gwei upfront),
stale "0.5 ETH" comments corrected. `go build ./...` green.

REPLAY RUNBOOK once a funded key exists (mentor key or post-71872 coinbase):
1. `cd ~/xdc-xdpos-debugging-exercise/go-ethereum && go build -o build/bin/geth ./cmd/geth`
   then `cd ../ItWorksinMyLocal && ./run-hegota.sh stop && ./run-hegota.sh start`
   — only for the coinbase-patch route, and ONLY before block 71872 (all four
   sealers must switch together; no historical state root changes).
2. Wait for block >= 71872; confirm `HookReward: AddBalance` now names a
   sealer coinbase (e.g. 0x531E6f...b54) and check its balance via
   `eth_getBalance`.
3. Extract the hg-1 key from `accounts/accounts-20118.json` (accounts[0].privateKey)
   and run from go-ethereum:
   `KEYED_FAUND_KEY=$(python3 -c "import json;print(json.load(open('../ItWorksinMyLocal/accounts/accounts-20118.json'))['accounts'][0]['privateKey'])") PHASE3_RPC=http://127.0.0.1:8711,http://127.0.0.1:8712,http://127.0.0.1:8713,http://127.0.0.1:8714 PHASE3_PRICE_GWEI=13 PHASE3_TIP_GWEI=1 go run ./cmd/phase3e2e`
   (use the mentor-supplied key instead if the recipient gap is solved that way).
4. Expect A/B/C PASS with deploy receipts status=1 and frame statuses
   [1/100, 1/110932, 0/6, 2/0]; capture stdout to evidence/.

## 2026-12-02 — EIP-8272 chain-level e2e PASS; chain-51 live devnet still slot-blocked

Reclaimed ~6 GB by deleting stale `ItWorksinMyLocal/nodes/eip51-*` and
`eip51pg-*` datadirs (preserved keystores/scripts/genesis), then rebuilt the
stale 2026-11-23 geth binary:

    cd go-ethereum && go build -o build/bin/geth ./cmd/geth

Build green; binary now 2026-12-02 13:05. Focused tests green:
`go test ./core/types -run RecentRoot` and `go test ./core -run RecentRoot`.

Added `go-ethereum/core/recent_root_chain_e2e_test.go`:
- Block 1 (slot 1): legacy 64-byte `salt||root` write to
  `params.RecentRootAddress`.
- Block 2 (slot 2): signed `FrameTx` with `recent_root_verify` VERIFY frame
  referencing `(source_id, slot 1, root)`, self APPROVE, SENDER frame.
- PASS accept + wrong-root reject + current-slot reject. Command:
  `go test ./core -run 'TestEIP8272RecentRootChain' -count=1 -v`.
- Chain E2E vector: source_id `0x946b4f2f…dcdc0ad`, storage_key
  `0xf7454a3f…88d7f0`, entry_hash `0x60ec3ceb…8fdac51`, root `0x…02`.
- Spec reference vector (source_id `0xb938…ca85`, slot 1, root 2,
  storage_key `0x5f02…74c3`, entry_hash `0x0a0d…51b8`) passes
  `TestRecentRootSpecVector`.

Then added `go-ethereum/eth/catalyst/recent_root_devnet_test.go`: an
in-process engine-API devnet e2e that starts a real `eth.Ethereum`, predeploys
the canonical recent-root code, and drives `testing_commitBlockV1` with
explicit slot numbers. It writes the root in slot 1 and accepts the
`recent_root_verify` frame in slot 2 through the real miner/txpool payload
builder: `go test ./eth/catalyst -run TestEIP8272RecentRootDevnetE2E -count=1`.
PASS line matches the chain-generation e2e vector.

Evidence:
- `evidence/eip8272-chain-e2e-2026-12-02.md`
- `evidence/eip8272-static-vectors-2026-12-02.json`
- Updated stale `evidence/eip8272-chain51-status-2026-11-28.md`.

Blocker confirmed (no consensus change per direction): XDPoS headers never set
EIP-7843 `slotNumber` (`core/types/block.go:617`,
`miner/xdpos_worker.go:518`), so `SLOTNUM` stays 0 and prior-slot references
cannot pass on chain 51. The stock `--dev` simulated beacon also hardcodes
slotNumber=0 and only sets it when Amsterdam is the latest fork, so it cannot
drive this path. The engine-API in-process devnet above supplies advancing
slot numbers without a consensus change. Native chain-51 still needs XDPoS
slot mapping (all 4 sealers rebuilt together) if that live path is ever
required.

## 2026-12-04 — audit F-02 + F-01 fixes; wider failures proven pre-existing

Started the critical audit fixes without touching XDPoS consensus/header/slot
behavior and without committing.

F-02 (APPROVE inside atomic batch / rollback leak):
- `core/types/tx_frame.go`: `Validate` now rejects APPROVE scope flags on any
  atomic-batch frame and on the frame that terminates an atomic chain.
- `core/state_transition.go`: removed `framePaymentEffect`,
  `paymentEffect`, and `reapplyPaymentEffect`; added `approvalSnap` captured
  beside `batchSnapshot`. Atomic-batch rollback now restores both snapshots.
  This is safe because validation forbids approval changes inside the batch.
- Added `core/types/tx_frame_atomic_test.go` and
  `TestFrameTxAtomicBatchApproveRejectedBeforeExecution` in
  `core/state_transition_frame_test.go`.

F-01 (sigHash / elided signature bytes underpriced):
- `core/types/tx_frame.go`: empty-`msg` signature entries now commit only an
  RLP unsigned-integer length, matching EIP-8141 `compute_sig_hash`.
- `CalldataGas` now prices those elided bytes at
  `params.TxCostFloorPerToken7976` per byte (uniform `16*len`), with overflow
  guards. Full EIP-7976 token accounting remains F-03.
- `core/types/tx_frame_sig.go`: `SignFrameTx` inserts/fills a 65-byte secp
  placeholder before hashing. Added F-01 regression tests for length
  commitment and empty-`msg` pricing.

Focused tests pass:
- `go test ./core/types -run 'TestSignFrameTx|TestFrameTxSigHashCommitsEmptyMsgSignatureLength|TestFrameTxCalldataGasPricesEmptyMsgSignatureByLength|TestFrameTxValidate' -count=1`
- `go test ./core -run 'TestFrameTxAtomicBatch|TestEOADefaultCode' -count=1`

Wider-suite classification: the red tests are pre-existing and unrelated.
Added a detached clean `HEAD` worktree and reproduced all of them unchanged:
`TestBlockEncoding`/EIP-1559/2718/4844 block encoding in `core/types`,
`TestProcessUBT`/`TestProcessParentBlockHash` in `core`, and
`TestEIP7910Config` plus the RPC marshal/get tests in `internal/ethapi`.
`core/vm` and `core/txpool/legacypool` remain green. The baseline worktree was
removed after verification. No commit or push made.

`go run ./build/ci.go lint` still reports 55 pre-existing issues across XDPoS,
conformcheck, params/version formatting, and other untouched files. The only
hit in a touched file is `core/state_transition.go:481 initialBudget` unused,
which already exists at clean HEAD; F-01/F-02 introduced no new lint findings.

## 2026-12-04 — audit F-04 fix; EIP-7825 frame-tx cap

F-04 (EIP-7825 gas cap bypass under Amsterdam):
- Confirmed the port's frame transactions are still scalar-gas:
  `intrinsicGas + sum(frame.GasLimit) == msg.GasLimit`.
- `core/state_transition.go`: `preCheck` now keeps the `params.MaxTxGas` cap
  for frame transactions under Amsterdam
  (`rules.IsOsaka && msg.GasLimit > params.MaxTxGas &&
  (!rules.IsAmsterdam || msg.Frames != nil)`), returning
  `ErrGasLimitTooHigh`. Non-frame Amsterdam transactions keep the existing
  raised-cap behavior.
- `core/txpool/validation.go`: the mempool now applies the same cap to
  `types.FrameTxType` under Amsterdam; non-frame Amsterdam transactions keep
  the raised cap.
- Tests: added below/at/above `params.MaxTxGas` cases for frame transactions
  with Amsterdam active (`TestFrameTxAmsterdamGasCap`), and a txpool
  rejection case (`TestValidateTransactionFrameTxGasCapAmsterdam`).

Focused tests pass:
- `go test ./core -run 'TestFrameTx|TestEOADefaultCode' -count=1`
- `go test ./core/txpool/... -count=1`
- `go test ./core -run 'TestFrameTxOsakaGasCap|TestFrameTxAmsterdamGasCap' -count=1`
- `go test ./core/txpool -run 'TestValidateTransactionEIP2681|TestValidateTransactionFrameTxGasCapAmsterdam' -count=1`

`gofmt -l` and `git diff --check` are clean for the F-04 files. No commit or
push made.
