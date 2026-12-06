# Chain ID 51 EIP Test Report — 2026-11-28

Status: complete for the assigned scope. No PR, commit or external comment has
been raised for this report; it is local evidence only.

## Objective

Determine which of the fork's EIPs actually work on a chain-id-51 (Apothem-id)
network:

- EIP-8141 — frame transactions, type 0x06.
- EIP-8250 — keyed nonces for frame transactions.
- EIP-8272 — recent-root references.

Public Apothem cannot run these unactivated research EIPs from this workspace
(no network-wide activation, no funds, no chain snapshot). The test target was
therefore an isolated private lab network carrying `chainId 51`, with the fork
gates active from genesis, prefunded test accounts, its own bootnode and no
public peers.

## Networks and method

### Main lab net

- Genesis: `ItWorksinMyLocal/genesis/apothem-51-lab.json`
- Launcher: `ItWorksinMyLocal/run-chain51-eip.sh`
- Chain config: `chainId: 51`, `bogotaBlock: 0`, `tipSigningBlock: 0`
- Four fork-binary sealers, RPC `127.0.0.1:8811-8814`, bootnode port `31601`
- Prefunded test accounts:
  - faucet `0xC1c4Fc5aA7F3dc40354bAE6c3Fa274d5732447ea`
  - sponsor `0x2405Af3A9f83076Ed85854CDD635cb991237D378`
- The four sealers reached lockstep. From a cold genesis start the miner needed
  the existing #199b stall watchdog (~2-3 min) to clear `XdcBulkSyncMode`;
  after that, blocks were produced normally.

### Phase-4 gate net

- Genesis: `ItWorksinMyLocal/genesis/apothem-51-pregate.json`
- Launcher: `ItWorksinMyLocal/run-chain51-pregate.sh`
- Same chain id and accounts, but `bogotaBlock: 50`
- Four sealers, RPC `127.0.0.1:8911-8914`, bootnode port `31701`

## Results

| EIP | Test | Result | Evidence |
|---|---|---|---|
| EIP-8250 | `cmd/keyede2e` keyed nonce | PASS | Tx `0x8efc90e6b940359fed2e73417cd1d7929b1b6af7595077bf3601af7a7aee9e2b`, block 39, status 1, gasUsed 130850. Nonce slot set to `0xffff…ffff`; replay rejected with "nonce key 7 already used". Log: `evidence/keyede2e-chain51-2026-11-28.log`. |
| EIP-8141 | Canonical RPC/wire conformance | PASS | `cmd/conformcheck`, 3 vector groups, 0 failures: independent decode, byte-identical re-encode, independent keccak, receipt-semantics rules. Log: `evidence/conformcheck-chain51-static-2026-11-28.log`. Live receipt diff is not applicable because the stored vectors are signed for chain 1337/20118, not 51. |
| EIP-8141 | Phase 3 A — atomic batch `[1, 1, 0, 2]` | PASS | Tx `0xcbafdc2142c1f53804a8d81f1f3857ff415c3f291b620198a880ef9d33af629d`, block 76, status 1, gasUsed 135558. Frame receipts `[1/100, 1/110932, 0/6, 2/0]`; storerA and storerB slots stayed 0, so the reverted write rolled back and the skipped frame did not run. |
| EIP-8141 | Phase 3 B — gas/payment accounting | PASS | Sender paid exactly `1830033000000000` wei, equal to the sum of sender transactions in the block. |
| EIP-8141 | Phase 3 C — sponsored payment | PASS | Tx `0x87270ed9b1b5aa2cf552e6d7a01cfc5814c520a1915077e9fc03f9b3fe3be99d`, block 81, status 1, gasUsed 133916. Payer was approver `0x30E8BF7015a819db9b0f3D75193E33A6940afb05`, balance delta `1807866000000000` wei; sender paid 0 and storer slot became 1. Driver exited `PHASE3 E2E OK`. Log: `evidence/phase3e2e-chain51-2026-11-28.log`. |
| EIP-8141 | Phase 4 pre-gate rejection | PASS | On the gate net at block 15, all four nodes rejected the type-0x06 raw transaction with `transaction type not supported: type 6 rejected, pool not yet in Bogota`. Log: `evidence/phase4-chain51-pregate-rejection-2026-11-28.log`. |
| EIP-8141/EIP-8250 | Phase 4 post-gate acceptance | PASS | After block 50, keyed tx `0x4df080c6a4251b6633ec31249b16c7d368fbc8bd20a0fa45b6c83ee83cd5897b` was mined in block 67, status 1, gasUsed 130880; replay rejected. Log: `evidence/phase4-chain51-postgate-keyede2e-2026-11-28.log`. |
| EIP-8250 | Legacy/keyed nonce-domain interleaving | PASS | Fresh sender `0xEb98cf690Aa032EFF28C6c3bD70D738D61Be4BE3`: legacy L1 seq 0 (`0xc79f8e8f…ac67`, block 412), keyed K1 key 42 seq 0 (`0x6794d7a5…266c`, block 414) left account nonce at 1 and consumed slot `0xc89f…fd9b` = 1, then legacy L2 seq 1 (`0x7da9a712…9bd`, block 416) advanced the account nonce to 2. Log: `evidence/nonce-domain-interleave-chain51-2026-11-28.log`. |
| EIP-8272 | Recent-root references | BLOCKED / NOT IMPLEMENTED | `go-ethereum/core/types/tx_frame.go:612-617` rejects `RecentRootRefs` with "frame tx: recent root references not supported (EIP-8272 disabled)". Details: `evidence/eip8272-chain51-status-2026-11-28.md`. |

## Conclusion

- **EIP-8141 works on chain 51**: canonical wire/RPC shape, atomic-batch
  semantics, gas/payment accounting, sponsored payment, and gate behaviour all
  passed.
- **EIP-8250 works on chain 51**: single-use keyed nonce, replay rejection, and
  independence from the legacy account nonce domain all passed.
- **EIP-8272 is not implemented** in this binary; it is out of scope for a
  working/not-working test rather than a failure.

## Still open, outside today's test scope

- True second-client state-root identity (no independent second execution
  client was available for this sweep).
- Activation publication / mentor sign-off.
- External publication of these results: deliberately not done. No PR, commit
  or comment has been raised pending explicit instruction.
- Stopping the two lab nets: not done yet; use `run-chain51-eip.sh stop` and
  `run-chain51-pregate.sh stop` when requested.

## Evidence index

- `evidence/keyede2e-chain51-2026-11-28.log`
- `evidence/conformcheck-chain51-static-2026-11-28.log`
- `evidence/phase3e2e-chain51-2026-11-28.log`
- `evidence/phase4-chain51-pregate-rejection-2026-11-28.log`
- `evidence/phase4-chain51-postgate-keyede2e-2026-11-28.log`
- `evidence/nonce-domain-interleave-chain51-2026-11-28.log`
- `evidence/eip8272-chain51-status-2026-11-28.md`
- `DAILY-UPDATE-2026-11-28.md`
