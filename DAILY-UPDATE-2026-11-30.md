# [EIP / Phase 3] Daily update — 2026-11-30 (revised: compatible EIP scope)

Engagement: XDC XDPoS debugging exercise — Phase 3 close-out and selection of
EIPs that are compatible with our XDPoS consensus model for follow-on work.

## Yesterday (carried into today)

- Chain-id-51 EIP sweep finished 2026-11-28: EIP-8141 and EIP-8250 PASS on two
  private 4-sealer nets, EIP-8272 BLOCKED because it is not implemented.
  Evidence: `DAILY-UPDATE-2026-11-28.md`,
  `evidence/CHAIN51-EIP-TEST-REPORT-2026-11-28.md`.
- Both lab nets are down (no geth/bootnode process, no listeners on RPC
  8811-8814 / 8911-8914 or bootnode ports 31601 / 31701); the 2026-11-28
  shutdown item is complete but not yet recorded in WORKLOG.
- Working tree remains dirty under the standing commit gate: 5 modified files
  (demo-only reward-recipient override in `reward.go` / `engine_v2_hooks.go`
  with its test, de-dusted `cmd/phase3e2e/main.go`, `WORKLOG.md`) plus the
  chain-51 genesis/launcher/evidence files. PR #224 is merged.
- Host constraint: `/` is at 100% use (~963M free), so no build or net restart
  before cleanup.
- Upstream EIP scan completed earlier today; the compatibility decision below
  supersedes the open-ended table from the first version of this update.

## Today

### Scope decision — only consensus-compatible EIPs

Rule applied: an EIP that changes transaction validity, gas or state is a
consensus change. It is compatible only if it is fork-gated and every sealer
runs the same binary; fork-choice/consensus-layer proposals are not portable
onto XDPoS BFT without redesigning consensus.

In scope (execution-layer, fork-gated):

| EIP | Decision | Basis |
|---|---|---|
| 8141, 8250 | Keep as baseline | Already implemented and PASS on the 4-sealer chain-51 lab net. |
| 8272 | Next implementation target | Compatibility is fine (a VERIFY frame, not a CL rule), but the fork's copy is disabled and predates the 2026-09-04 spec rewrite. Re-pin to the canonical `recent_root_verify` VERIFY frame design — no envelope field, no `RECENTROOTREFLOAD` opcode. |
| 7906 | Second target | `POST_TX` mode 3 + `TXDIFF`/`TXTRACE`/`EVENTDATACOPY` are execution-only. Fork rejects mode > 2 at `core/types/tx_frame.go:634`. |
| 8253 | Third target, after frames core | Zero-nonce storage-account bump interacts with frame settlement; execution-only. |
| 8298, 8151 | Defer until frames core is stable | Code reuse / restricted ecRecover; CFI upstream but not frame-specific. |
| 8266, 8288, 8209, 8397 | Compatible but deferred | Expiring nonces, signature aggregation, COMMIT/REVEAL modes, authenticator signatures; merged siblings not in the Hegotá meta. |

Out of scope: EIP-7805 FOCIL and EIP-8369 VOPS (fork-choice / inclusion lists —
no XDPoS equivalent); EIP-8081 is a meta document, not implementation work;
the other Hegotá EVM EIPs (3298, 4758, 5920, 7668, 7709, 7979, 8116, 8131,
8163, 8198, 8279, 8360) are watch-only and would be separate consensus forks.

No consensus code was changed today. The uncommitted chain-20118 reward
recipient override stays demo-only and must not ship in a shared binary.

### Phase 3 close-out (documentation only — no new chain runs)

- Phase 3 exit criterion from `HEGOTA_XDPOS_ENABLEMENT_PLAN.docx` §4 — "N
  consecutive epochs with all validators agreeing; no consensus stalls" — met
  2026-11-05: N=3 soak, 2994 blocks across epochs 5-8, 0 stalls after the
  initial 30 s catch-up transient, 4/4 identical tip hash `0x1f11`, uniform
  ~2.16 s rounds (`evidence/epoch-soak-2026-11-05.csv`).
- Chain-51 re-verification on 2026-11-28 (`evidence/phase3e2e-chain51-2026-11-28.log`,
  driver exit `PHASE3 E2E OK`):
  - A — atomic batch `[1, 1, 0, 2]`, tx `0xcbafdc21…629d`, block 76, status 1,
    gasUsed 135558; frame receipts `[1/100, 1/110932, 0/6, 2/0]`, storer slots 0.
  - B — sender paid exactly `1830033000000000` wei = sum of its txs in block.
  - C — sponsored tx `0x87270ed9…be99d`, block 81, status 1, gasUsed 133916;
    payer `0x30E8…b05`, delta `1807866000000000` wei, sender paid 0, slot = 1.
- Still open: second-client state-root identity, live chain-51 receipt diff
  (vectors are signed for 1337/20118), and external publication.

### Agreed implementation order for the in-scope EIPs

1. Freeze the draft version and record deviations in
   `HEGOTA_XDPOS_ENABLEMENT_PLAN.docx` §0/§3 (currently unticked).
2. Implement EIP-8272 as a canonical VERIFY frame behind the existing Bogota
   gate; add unit tests and golden vectors.
3. Rebuild and restart all 4 sealers together, relaunch the chain-51 lab, and
   run an EIP-8272 e2e with captured evidence.
4. Then EIP-7906 (`POST_TX` mode), then EIP-8253; defer 8298/8151.
5. Publish each verified result as a comment or follow-up PR to #224.

### Implementation status (this session)

- Disk reclaimed: Go build cache cleared twice, reth cache and browser caches
  removed; `/` is now 5.1G free (96% used) after being at 679M free.
- Implementation targets the EIP-8272 draft as published 2026-11-30, including
  the 2026-09-04 rewrite to a canonical `recent_root_verify` VERIFY frame.
- Uncommitted code changes: canonical `RecentRootAddress` / `RecentRootCode`,
  tuple/domain constants and derivation helpers (`params/protocol_params.go`,
  `core/types/tx_frame.go`); static position/count checks in `FrameTx.Validate`;
  canonical-code enforcement and APPROVE-exempt VERIFY handling in
  `core/state_transition.go`.
- New tests: spec reference vector, frame recognition/validation, on-chain
  acceptance, wrong root, current-slot rejection and missing canonical code.
  All recent-root tests pass; `go build ./...` and the existing frame tests in
  `core` pass.
- Deviations recorded: the legacy empty recent-root envelope field is kept for
  wire compatibility; scalar `Frame.GasLimit` maps to `limits.execution` and
  `limits.state` is absent; no public-mempool validation-prefix simulation,
  dependency indexing or slot-based eviction yet.
- Pre-existing unrelated failures remain in the full short suite: `core/types`
  block-encoding tests and a nil-pointer panic in
  `core.TestProcessParentBlockHash`. `go run ./build/ci.go lint` was re-run and
  reports 55 pre-existing issues; none are in the new recent-root test files,
  `params/protocol_params.go` or `core/types/tx_frame.go`. The two hits in
  `core/state_transition.go:507` and `core/vm/instructions_frame.go:284` are
  pre-existing unused declarations, not introduced by this change.

## Backlog

1. Decide on the dirty working tree; keep the reward override out of any
   shared binary.
2. Update the enablement plan with the compatibility decision and spec drift.
3. Record the chain-51 net shutdown in the 2026-11-28 update / WORKLOG.
4. Clear disk headroom before any build or devnet restart.
5. Mentor items unchanged: Besu Apothem bug report, junk SkyNet record
   `4f5a6681` deletion, push destination for
   `work/hegota-eip-demos-2026-11-21`.

## Blockers

- Every in-scope EIP is a consensus change in practice: all sealers must
  upgrade at a coordinated fork boundary; no silent activation.
- EIP-8272's spec changed after this fork's draft was pinned; EIP-7906 also
  changed mechanism (`POST_TX` + `TXDIFF`). No implementation is started until
  the draft is frozen.
- No second independent execution client is available, so cross-client
  state-root identity remains unverified.
- Phase-3 live replay on hegota-20118 still needs a funded key; the reward
  override is explicitly out of scope for consensus code.
