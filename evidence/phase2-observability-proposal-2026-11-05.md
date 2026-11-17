# Phase 2 prep — observability & canonical tx-JSON proposals

Date: 2026-11-05. Feeds HEGOTA_XDPOS_ENABLEMENT_PLAN.docx §6/§8 (observability
gap + RPC marshalling gap). Both are spec proposals for the client matrix, not
implemented changes.

## 1. Epoch/round observability (plan §8 "Observability gap")

Measured current state in the fork:

- Block JSON (RPCMarshalHeaderXDC, internal/ethapi/api_xdc.go:345-385)
  exposes XDPoS fields validators/validator/penalties but NO epoch and NO
  consensus round.
- XDC-specific RPCs already exist on BlockChainAPI (eth namespace):
  GetBlockSignersByNumber/ByHash, GetMasternodes, GetCheckpointFromEpoch
  (returns the epoch's checkpoint block range), GetBlockFinalityByNumber,
  GetCandidateStatus, GetCandidates.
- Engine-side data needed to close the gap already exists:
  XDPoS.GetRoundNumber(header), IsEpochSwitch(header),
  GetCurrentEpochSwitchBlock(chain, num) (consensus/XDPoS/xdpos_api.go).

Proposal (minimal, read-only, no consensus impact):

- Add `round` (hex uint64) to the block/header JSON in RPCMarshalHeaderXDC,
  decoded from ExtraFields_v2 for post-switch blocks, omitted (or 0x0) for
  pre-switch V1 blocks. This matches how validators/penalties are already
  conditionally added, and round is unambiguous on XDPoS because BFT rounds
  are first-class (unlike PoW chains where this field has no meaning).
- Add one RPC: `GetEpochNumbers(ctx, blockNumber)` -> {epochNumber,
  epochSwitchBlock, nextEpochSwitchBlock} implemented via the engine's
  existing GetCurrentEpochSwitchBlock + epoch math (900-block epochs in the
  current config; derive from config, don't hardcode).
- Cross-client contract: every validator client returns the same round and
  epoch for the same block. Conformance assertion: for each epoch boundary in
  the test window, all clients must agree on (a) the checkpoint block hash
  (already assertable today) and (b) the round/epoch numbers above.

Explicitly rejected alternatives:
- A new top-level namespace (XDPoS_*): the fork's convention is XDC extras on
  the eth namespace; a new namespace fragments tooling for zero benefit here.
- Guessing epoch from block number alone in tests: penalty kicks/knight
  epochs and gap blocks make pure arithmetic fragile; assert via RPC.

## 2. Canonical type-0x06 transaction JSON (plan §8 "Frame-tx RPC marshalling gap")

Measured defect: eth_getTransactionByHash returns a legacy-shaped view for
type 0x06 — v/r/s zeroed, no frames/nonceSeq/signatures — and the output does
not round-trip (UnmarshalJSON rejects it). Receipts marshal correctly.

Proposal for the canonical shape (to be pinned in the EIP-8141 draft we
implement, per plan §6 backward-compat tests):

- `type`: "0x6" (hex), matching the existing convention.
- `chainId`, `nonce`, `gas`, `gasPrice` OR `maxFeePerGas`/`maxTipPerGas`,
  `value`, `input`, `accessList`: standard semantics.
- `nonceKeys`: array of hex keys (EIP-8250 keyed domain; absent = legacy
  domain). `nonceSeq`: the ordered nonce sequence; length must equal
  1 + len(nonceKeys).
- `frames`: array of {gasLimit, to, value, input, mode, target}.
- `signatures`: array of {scheme, signer, msgHash, sig}; entries with empty
  msgHash carry only scheme+signer (placeholder filled in place after
  signing — appending post-sign changes the sig hash, see the frame-signature
  pitfall in the lab skill).
- NO v/r/s top-level fields (they are meaningless for the multi-signature
  list).
- UnmarshalJSON must accept this shape (round-trip test becomes part of the
  shared vectors).
- Shared-vector addition: for each replayable vector in
  evidence/golden-vectors.json, add the canonical JSON form + the expected
  eth_getTransactionByHash output hash, so every client in the matrix can
  diff its RPC output byte-for-byte.
