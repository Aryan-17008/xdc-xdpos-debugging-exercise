# Phase 2 conformance cross-run — 2026-11-06

## What this is

Cross-run report for Phase 2 task 4/5. The checker (`go-ethereum/cmd/conformcheck`)
is an **independent EIP-8141 implementation**: hand-rolled RLP, spec wire order,
no go-ethereum `rlp`/`types` decoding on the check path. It replays every
replayable vector in `evidence/golden-vectors.json` and, for hegota-20118
vectors, diffs live receipts from the running network.

Command (reproducible):

    cd go-ethereum && go run ./cmd/conformcheck \
      -vectors ../evidence/golden-vectors.json -rpc http://127.0.0.1:8711

Exit code 0. Full output archived: `~/.hermes/cache/scratch/conform-run-3.txt`.

## Result: 16/16 checks PASS across 3 vectors

| Vector | decode | re-encode | keccak==txHash | semantics | live status | live gasUsed | live frames | live payer |
|---|---|---|---|---|---|---|---|---|
| keyed-single-use-verify-sender-001 (1337, offline) | PASS | PASS | PASS | PASS | n/a | n/a | n/a | n/a |
| atomic-batch-revert-001 (20118, live @depth 12983) | PASS | PASS | PASS | PASS | PASS | PASS | PASS (4) | PASS (sender) |
| sponsored-payment-001 (20118, live @depth 12981) | PASS | PASS | PASS | PASS | PASS | PASS | PASS (3) | PASS (approver) |

Semantics rules enforced independently: frame statuses ∈ {0,1,2}; skipped
frames (status 2) burn zero gas and require a prior in-batch failure (trailing
skip); frameReceipts count == frame count; keyed single-use nonceSeq
(0xffffffffffffffff) implies nonce-manager slot == uint64-max; sponsored shape
(payer present, ≠ sender).

Depth rule: live receipts accepted only ≥24 confirmations deep (the waitReceipt
anchoring rule from the Phase 3 harness). Both live receipts were ~13k blocks
deep.

## Checker bugs found and fixed during the run (not chain bugs)

1. Numeric fields in the vector file are dual-annotated strings
   ("0x211f4 (135668)") — checker now parses the leading token only.
2. `payer` in the vector file is symbolic ("sender", or
   "approver (0x…)") — checker resolves sender from the decoded tx and
   extracts embedded addresses.
3. Live receipt fields are hex strings; expected fields are mixed hex/decimal —
   all comparisons are numeric, never string, after this run's fixes.

## Spec-clarification candidates for the EIP-8141 draft pin

These are deltas/ambiguities the cross-run surfaced. Recommend the mentor pin
each in the spec before matrix clients implement:

1. **Canonical JSON of a pending view**: blockHash/blockNumber/
   blockTimestamp/transactionIndex serialize as explicit `null` today (two
   pre-existing tests pin it). Upstream-style `omitempty` was implemented and
   reverted because those tests broke. Cross-client spec should state nulls
   explicitly either way — matrix clients must match byte-for-byte.
2. **Vector/expected field formats**: gasUsed dual-notation and symbolic payer
   are annotation conveniences, not protocol. Recommend the shared-vector
   format spec use bare hex or bare decimal and bare addresses, so checkers
   don't need annotation parsing.
3. **Wire encoding corner cases** (now verified consistent between independent
   decoder and reference encoder, but worth pinning in prose):
   - nil frame target encodes as **empty bytes** (0x80), not 20 zero bytes;
   - zero signature signer encodes as **empty bytes** (omitted-present
     encoding, `signerPresent` on decode);
   - frame `value` is always present as a uint256 (nil encodes as empty
     string → decodes to 0);
   - full payload field order: chainId, nonceKeys, nonceSeq, sender, frames,
     signatures, gasTipCap, gasFeeCap, blobFeeCap, blobHashes, recentRootRefs.

## Honest status vs the plan's Phase 2 exit criterion

Plan exit criterion: "all clients produce identical state roots and receipts
for the same frame-tx blocks." Today:

- Reference client (XDC geth fork): canonical tx-JSON, observability, shared
  vectors — done and live-verified.
- Independent implementation (cmd/conformcheck): byte-identical encode/
  decode agreement, independent tx-hash agreement, receipt-semantics and live
  receipt agreement — done, 16/16.
- **Residual gap**: there is still no *second validator client*. True
  state-root identity across implementations requires at least one real
  client built from the EIP-8141 spec, which requires the mentor's client-
  matrix decision (still open). The checker is the matrix's stand-in first
  client until then; every future matrix client must pass the same vector
  suite plus produce matching state roots on a shared testnet.

## Suggested mentor-facing summary

Phase 2 reference-side conformance surface is complete and reproducible:
canonical tx-JSON (hegota-live), observability (round, eth_getEpochNumbers,
hegota-live), shared vectors with pinned canonical bytes, and an independent
checker at 16/16. Remaining decisions that unblock full cross-client closure:
client matrix, fork-gating sign-off, v1 EIP set, signature schemes, and the
four spec-clarification pins listed above.
