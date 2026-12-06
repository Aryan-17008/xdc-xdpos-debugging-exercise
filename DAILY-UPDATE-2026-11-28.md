# [EIP] Daily update — 2026-11-28

Engagement: XDC XDPoS debugging exercise — hegota fork-net EIP demos
(EIP-8141 frame txs, EIP-8250 keyed nonces) + chain-id-51 EIP test sweep.

## Yesterday (carried into today)

- Handoff from the 2026-11-23 scorecard: the three-layer signing-tx starvation
  fix is committed (54b0400) and live-verified — 0x89-target zero-gas signing
  txs in ~1/10 blocks, all 4 sealers healthy, coinbase nonces climbing.
- HookReward now fires at epoch boundaries (67372 / 68272 / 69172 / 70072 /
  70972), but pays 0x0bb8…fb53 (candidate-owner) and 0x514b…0EE5 (foundation),
  neither of which has a reachable key. Coinbases still hold dust.
- EIP status snapshot: EIP-8141 and EIP-8250 are implemented and verified on
  private nets (20118, dry-run, 2040/hg3, geth --dev); EIP-8272 is statically
  disabled.
- Apothem geth / Nethermind work and SkyNet heartbeats were carried from the
  2026-11-23 scorecard; branch `work/hegota-eip-demos-2026-11-21` carries the
  committed fix. Those items are paused for today.

## Today

- Scope followed: **only EIP testing on chain id 51**. Reward-recipient work,
  PR updates and SkyNet cleanup were not touched.
- Built `genesis/apothem-51-lab.json` (chainId 51, `bogotaBlock: 0`,
  `tipSigningBlock: 0`, prefunded faucet `0xC1c4…47ea` and sponsor
  `0x2405…D378`) and launched 4 fork-binary sealers via
  `run-chain51-eip.sh` (RPC 8811-8814, bootnode 31601). All 4 sealed in
  lockstep; the from-genesis miner needed ~2-3 min for the #199b stall watchdog
  to clear `XdcBulkSyncMode`, then produced normally.
- Result: **EIP-8141 and EIP-8250 WORK on chain 51.** EIP-8272 is not
  implemented. Details:

| EIP | Test | Result | Evidence |
|---|---|---|---|
| EIP-8250 | `cmd/keyede2e` keyed nonce | PASS | tx `0x8efc90e6…ee9e2b`, block 39, status=1, gasUsed=130850; nonce slot = `0xffff…ffff`; replay rejected "nonce key 7 already used". `evidence/keyede2e-chain51-2026-11-28.log` |
| EIP-8141 | Canonical RPC / conformance | PASS | `go run ./cmd/conformcheck -vectors ../evidence/golden-vectors.json`: 3 groups, 0 failures, byte-identical re-encode + independent keccak + receipt rules. `evidence/conformcheck-chain51-static-2026-11-28.log`. Live receipt diff not applicable: vectors are signed for 1337/20118, not 51. |
| EIP-8141 | Phase 3 A — atomic batch `[1, 1, 0, 2]` | PASS | tx `0xcbafdc21…629d`, block 76, status=1, gasUsed=135558; frame receipts [1/100, 1/110932, 0/6, 2/0]; storerA/storerB slots stayed 0. |
| EIP-8141 | Phase 3 B — gas/payment accounting | PASS | sender paid exactly `1830033000000000` wei = sum of sender txs in block. |
| EIP-8141 | Phase 3 C — sponsored payment | PASS | tx `0x87270ed9…3be99d`, block 81, status=1, gasUsed=133916; payer = approver `0x30E8…b05`, balance delta `1807866000000000` wei, sender paid 0, storer slot = 1. All Phase 3 output in `evidence/phase3e2e-chain51-2026-11-28.log`. Driver exit `PHASE3 E2E OK`. |
| EIP-8141 | Phase 4 pre-gate rejection + post-gate acceptance | PASS | Second chain-51 net `apothem-51-pregate.json` with `bogotaBlock: 50`, RPC 8911-8914. At block 15 all 4 nodes rejected type 0x06 with "pool not yet in Bogota" (`evidence/phase4-chain51-pregate-rejection-2026-11-28.log`). After gate, keyed tx `0x4df080c6…5897b` mined in block 67, status=1, gasUsed=130880, replay rejected (`evidence/phase4-chain51-postgate-keyede2e-2026-11-28.log`). |
| EIP-8250 | Legacy-domain vs keyed-domain frame tx ordering | PASS | Fresh sender `0xEb98…BE3`: legacy L1 seq 0 (tx `0xc79f8e8f…ac67`, block 412), keyed K1 key 42 seq 0 (tx `0x6794d7a5…266c`, block 414) left account nonce at 1 and consumed slot `0xc89f…fd9b` = 1, then legacy L2 seq 1 (tx `0x7da9a712…9bd`, block 416) advanced account nonce to 2. `evidence/nonce-domain-interleave-chain51-2026-11-28.log`. |
| EIP-8272 | Recent-root references | BLOCKED | Not implemented: `go-ethereum/core/types/tx_frame.go:612-617` rejects `RecentRootRefs` as "EIP-8272 disabled". See `evidence/eip8272-chain51-status-2026-11-28.md`. |

- Prepared but unused: chain-20118/block-71872 coinbase-pay fallback patch.
- PR #224 is MERGED; publication/follow-up PR is backlog, not done today.

## Backlog

1. Publish the chain-51 EIP results as a follow-up PR/comment with the evidence
   paths above.
2. Stop the two lab nets (`run-chain51-eip.sh stop`,
   `run-chain51-pregate.sh stop`) when no further tests are needed.

## Blockers

- Public Apothem remains unusable for these unactivated EIPs; results are from
  isolated private nets carrying chainId 51.
- Chain-51 constants default to real Apothem TIP heights; the lab geneses
  override `tipSigningBlock: 0`.
- EIP-8272 is UNIMPLEMENTED, not a test failure.
- Disk headroom is tight, but both small lab nets are currently running.
