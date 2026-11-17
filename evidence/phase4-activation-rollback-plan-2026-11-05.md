# Phase 4 prep — activation config + rollback plan (draft for mentor/ops review)

Date: 2026-11-05. Feeds plan §5 (activation mechanics) and Phase 4 exit
criteria. Assumes the fork-gating memo (evidence/fork-gating-decision-memo-
2026-11-05.md) is confirmed: Hegotá = Bogota EL fork, block-gated on XDC.

## 1. Activation config

Chain config (per network genesis):

- `bogotaBlock`: <activation block number>. Block-number gate (params/config.go
  IsBogotaBlock; XDC dispatch at config.go:3653-3659 already routes XDC
  chains to the block gate).
- Prerequisite EL forks at or before Bogota: shanghaiTime, cancunTime,
  osakaTime, amsterdamTime (EVM/precompile semantics the port inherits;
  on the devnet all stamped 0). On a live network these need an explicit
  schedule at or before the Bogota block's wall-clock time.
- `pragueTime`: MUST remain unset/absent (measured: Prague's requests-hash
  validation rejects XDPoS blocks — chain stalls at block 1).
- `blobSchedule`: an entry per blob-carrying timestamp fork, or genesis
  init fails fork-order validation.
- XDPoS v2 `switchBlock`: unchanged from the network's existing schedule.

Scheduling rule for a live network:

- activationBlock >= clientReleaseBlock + validatorUpgradeWindow, where the
  window is at least one full epoch (900 blocks at 2s ≈ 30 min; use more on
  mainnet — ops decides) so every validator can upgrade before the gate.
- Pin the client release BEFORE activation; enforce a minimum client version
  in the validator upgrade tooling (plan §4 Phase 4).
- Activation instant: the first block >= bogotaBlock is the first block that
  MAY contain type-0x06 transactions; pre-fork blocks are unaffected
  (backward-compat test in plan §6).

## 2. Rollback plan

Pre-activation (gate not yet reached):

- Defect found in the release: ship a patch binary moving bogotaBlock later
  (or unsetting it) and have validators upgrade before the old activation
  block. No state impact — the fork semantics never activated.
- Emergency stop: validators running the patched binary with bogotaBlock
  removed never accept type 6 into a block; legacy operation continues.

Post-activation:

- Case A — no type-0x06 tx has been included in a canonical block: downgrade
  path is safe. Pre-Bogota binaries reject type 6 at pool and block
  validation; all nodes continue validating the same legacy blocks. Action:
  publish downgrade notice, validators redeploy the previous release.
- Case B — type-0x06 txs are already in canonical blocks: downgraded nodes
  CANNOT validate those blocks (unknown tx type). There is no config-only
  rollback. Actions, in order:
  1. Freeze new frame-tx submission at the tooling/RPC layer (wallets,
     preflight scripts) to stop the bleeding.
  2. If the defect is in frame EXECUTION semantics: coordinated emergency
     fork is required (a successor fork field fixing the semantics, scheduled
     at a block agreed with validators). Prepare the patch on the current
     release and schedule its block gate immediately.
  3. If the defect is client-local (crash, resource exhaustion): fix
     forward — patched release, validators upgrade; chain continues.
  4. State recovery for any node that must downgrade after Case B: resync
     from a checkpoint predating the first type-6 block, or full resync
     (recovery recipe already proven in the lab: keep keystore, wipe
     nodes/<n>/XDC, re-init from genesis, full-syncs to tip in ~2 min).

## 3. Pre-activation dry run (testnet clone)

- Clone the target network's genesis with bogotaBlock set a few epochs out.
- Validator matrix: all upgraded clients + at least one legacy (pre-Bogota)
  client, per plan §7 risk row "legacy sealers reject type 6".
- Exercise: frame-tx submission before the gate (must be rejected), at the
  gate (must be included), sponsored/atomic scenarios from Phase 3 replayed
  post-gate, then the Case A rollback drill (one validator downgrades).
- Monitoring at the gate: fork status per validator (does each log/accept
  type 6), block-anchored receipt checks, mempool silent-skip alarms
  (preflight sponsor balance + Amsterdam account-creation gas, per plan §8
  finding).

## 4. Open items that block execution of this plan

- Mentor sign-off on the fork-gating memo (block vs timestamp, Hegotá=Bogota).
- Client-matrix decision (which validator clients ship support — determines
  whether Phase 2 cross-client work gates activation).
- The sealer-rejoin rewind-past-finalized quirk (#801 fork-escape, plan §8)
  should be fixed or mitigated before mainnet activation: a rejoining
  validator that rewinds past a FINALIZED block during the upgrade window is
  exactly the failure shape rollback plans fear.
