# Fork gating decision memo — Hegotá/Bogotá activation (Phase 0 leftover)

Date: 2026-11-05. For mentor review. Companion to
HEGOTA_XDPOS_ENABLEMENT_PLAN.docx §3 (fork mapping), §5 (activation
mechanics), §7 (block-vs-timestamp risk).

## What the plan asks

Decide whether the Hegotá EL fork (Bogota gate in this codebase) activates by
block number (XDC convention, like PragueBlock) or by timestamp (upstream geth
style), document it in chain config, and confirm Hegotá = the existing Bogota
fork (per §3: Hegotá = Heze (CL) + Bogotá (EL)).

## Current state in the port (measured, not assumed)

The codebase already carries BOTH gates and a chain-type dispatch:

- `params/config.go:2860-2866` — `IsBogotaBlock(num)`: block-number gate.
- `params/config.go:2951-2954` — `IsBogota(num, time)`: timestamp gate
  (upstream style, requires IsLondon).
- `params/config.go:3653-3659` — the dispatch: XDC chains use IsBogotaBlock,
  everything else uses IsBogota(time). This is exactly the hybrid a
  block-gated XDC mainnet needs.
- `core/types/transaction_signing.go:43-47` — MakeSigner honours both
  (`IsBogotaBlock || IsBogota`) so signer selection works under either
  schedule.

Three XDPoS-specific paths were found during the 4-sealer bring-up that only
work under block gating (all fixed in-tree, measured on hegota-20118):

1. Pool rules: `isMerge` heuristics (difficulty.Sign()==0) are always false on
   XDPoS — the txpool "is the fork active" check needed a BogotaBlock arm or
   frame txs were rejected with "pool not yet in Bogota".
2. Signer selection: upstream MakeSigner/LatestSigner honoured only
   BogotaTime; a block-gated genesis never activated them, producing
   "invalid sender: transaction type not supported" for type 0x06.
3. Fork-order/config checks: `checkConfigForkOrder` + `LatestFork` needed
   matching block-number arms (genesis fields `bogotaBlock: 0`).

The devnet genesis stamps `bogotaBlock: 0` (block-gated from genesis), plus
the full fork-schedule prerequisites (shanghaiTime..amsterdamTime for the EVM
semantics the port inherits, blobSchedule entries, NO pragueTime — Prague's
requests-hash validation rejects XDPoS blocks and stalls the chain at block 1).

## Why block gating is the right default for XDC

- XDC's own history is block-scheduled for consensus-relevant upgrades
  (XDPoS v2 SwitchBlock, epoch checkpoints are block-numbered; epoch = 900
  blocks is the operational unit validators plan around).
- XDPoS block timestamps are miner-stamped (2s MinePeriod, not wall-clock
  slots), so a timestamp gate is fuzzier than on PoS mainnet and couples
  activation to clock skew between sealers.
- The measured bite points above show the upstream time-only paths are
  structurally PoS-flavoured; supporting block gating took targeted arms, and
  the port now covers both.

## What we need from the mentor (confirm or correct)

1. Confirm Hegotá = existing Bogota fork (EL half), i.e. no new named fork
   field — activation = scheduling BogotaBlock on the target network.
2. Confirm block-number gating for XDC mainnet/testnet scheduling (the port
   already dispatches this way; genesis propagation tool needs to emit
   `bogotaBlock`, not `bogotaTime`).
3. Confirm the prerequisite chain for real networks: Osaka/Amsterdam EL
   semantics must be scheduled at or before Bogota on XDC (per plan §3/§7) —
   on the devnet they are time-stamped at 0 alongside bogotaBlock; on a live
   network their ordering needs an explicit schedule.
4. Prague stays EXCLUDED (requests-hash validation rejects XDPoS blocks —
   measured stall at block 1 with pragueTime set).

## If the answer is "timestamp gating after all"

That is implementable but touches consensus-critical paths (the three bite
points above would need symmetric time arms everywhere XDC code reads
BogotaBlock, plus a sealer clock-drift policy). Estimate: small but
consensus-sensitive; would want cross-client agreement first (Phase 2
concern).
