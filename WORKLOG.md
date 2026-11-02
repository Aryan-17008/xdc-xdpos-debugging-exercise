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
