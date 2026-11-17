# Phase 4 dry run — pre-gate type-0x06 rejection (evidence)

Date: 2026-11-12. Net: dry-run mesh (hegota-20118 clone, `genesis/hegota-dryrun.json`,
bogotaBlock 1800, chainId 20118). Launched 13:59 IST with fresh re-init datadirs
(dry-1..4 wiped and re-inited 2026-11-12 13:59:18, genesis hash b6826e..bbf1a0).

## Mesh composition (deviation from plan §3, recorded)

All four sealers run the UPGRADED fork binary (`../go-ethereum/build/bin/geth`);
dry-4 legacy was dropped for this run: the legacy composite binary cannot boot a
fork-initialized datadir at all (WithdrawalsHash/RequestsHash RLP FATAL, measured
2026-11-10, `nodes/dry-logs/node5.log`), and a legacy-init datadir could not be
made to join this fork-ordered genesis. Legacy behaviour is therefore covered by
the pre-gate rejection assertion itself (a pre-Bogota node rejects type 6 at pool
and block validation — plan §2 Case A) plus the code-level gate; the live
mixed-matrix legacy sealer remains a setup problem, not a chain problem. No
follower (RUN_FOLLOWER=0).

## Measurement

At block 752 (0x2f0, ~35 min before the 1800 gate), each of the 3 replayable
golden vectors' rawTx was submitted via `eth_sendRawTransaction`:

| vector | txHash | ports 8721-8724 result |
|---|---|---|
| keyed-single-use-verify-sender-001 | 0x74145b4c…6b2ef0 | all reject |
| (vector[1] payment/sponsored) | 0x77aa400b…a6f12 | all reject |
| (vector[2]) | 0x3c907123…5efa8c | all reject |

Exact error on every sealer, every vector:

```
{"code":-32000,"message":"transaction type not supported: type 6 rejected, pool not yet in Bogota"}
```

The rejected txs never entered any pool: `txpool_status` shows pending txs only
from the sealer coinbases to 0x000…000089 (0 wei, 200k gas, 0 price) — XDPoS v2
protocol vote/sign traffic, present on any sealing net. No type-0x06 tx appears
in `txpool_inspect` on any node.

## Verdict

PASS. Pre-gate rejection is enforced identically on all 4 upgraded sealers at the
txpool validation gate (txpool/validation.go Bogota check), matching plan §3
"frame-tx submission before the gate (must be rejected)".

## Next in sequence

1. Fund vector sender 0x7a41…7D9d (key in vector actors) from a genesis-funded
   account; require >=2 confirmations, re-fetch (reorg rule).
2. At block >= 1800: resubmit vector rawTx → must be included (gate inclusion).
3. Post-gate: Phase 3 scenario replay on the dry net.
4. Rollback drill (plan §2 Case A: one validator downgrades).

## Update 1 — chainId caveat + funding done

Vector 0 (keyed-single-use-verify-sender-001) is signed for chainId **1337**
(the geth --dev vector; its sender was funded 1 ETH, tx 0x15183c88.. canonical
at block 955 — that funding is now moot for inclusion but harmless). The
pre-gate rejection result stands: the Bogota pool gate fires BEFORE the
chain-id check, and all 4 sealers rejected with the gate message. Vectors 1/2
are hegota (20118) vectors but bind helper contracts that don't exist on the
dry net, so they can't be replayed verbatim either.

## Update 2 — gate inclusion PASS (2026-11-12 ~15:20 IST)

Driver: `go run ./cmd/keyede2e` with KEYED_RPC=8721 + KEYED_FAUND_KEY (prefund).
This is the canonical single-party keyed frame tx (EIP-8250 nonce key 7,
single-use), built natively for chainId 20118:

- funding 0xdeee4237..2c3fb canonical; sender 0x7c60Fb50..E7162 (fresh key)
- frame tx 0x799153f2..4a5ba8 mined in block **1831** (> gate 1800), status=1,
  gasUsed=130850 (exactly the hegota-measured value)
- canonical re-fetch at block 1830...1831: status=1 held, 7+ conf
- nonce slot 0xd20b11..484bba3 = 0x..ffffffffffffffff (single-use sentinel)
- replay rejected: "nonce key 7 already used"
- driver exit: E2E KEYED FRAME TX OK

Type-0x06 transactions are rejected pre-gate and included+executed post-gate
on the dry run — plan §3 gate requirement satisfied. A type-0x06 tx now exists
in a canonical block ≥1800, which also sets up the rollback drill's Case B
boundary observation (plan §2: downgraded nodes cannot validate blocks
containing type 6).

## Update 3 — Phase 3 scenario replay PASS (2026-11-12 ~17:20 IST)

Driver: `go run ./cmd/phase3e2e` (hardened: multi-sealer broadcast submit,
env gas prices, deploy-time approver funding, *common.Address receipts,
2400s reorg-aware receipt waits), PHASE3_RPC=all 4 dry sealers,
PHASE3_PRICE_GWEI=300. Log: nodes/dry-logs/phase3-replay-auto2-2026-11-12.log.
Sender 0x9329C0cd..Cc2Bfb; contracts storerA 0xA594c8b7..43d32, storerB
0x2010914A..08894dE, reverter 0xf847A68b..9E1575, approver
0x1a10A45C..18Be201 (funded with 0.5 ETH at deploy).

- **A: atomic batch failure/revert PASS** — tx 0x09086d99..d92bad0, block
  6355, status=1, frame receipts exactly [1/100, 1/110932, 0/6, 2/0] —
  IDENTICAL to the 2026-11-02 hegota run. Atomic write rolled back on
  storerA; skipped frame did not touch storerB (both slots 0).
- **B: gas/payment accounting PASS** — payer = sender; sender balance delta
  equals sum(sender txs in block) = 9,833,755,000,000,000 wei, block-anchored.
- **C: sponsored payment PASS** — tx 0x41f2d9a9..0e5106c, block 6359,
  status=1, gasUsed=133996, receipt payer = approver contract; approver
  balance delta = exactly gas x effectiveGasPrice; sender paid 0; storer
  executed (slot0=1).

Driver exit: PHASE3 E2E OK. All three scenarios behave identically to the
pre-dry-run hegota evidence (gasUsed 110932 for the Amsterdam storer frame
matches the hegota-measured value). Findings recorded in WORKLOG: receipt
`contractAddress:null` shape (driver-fixed, spec-clarification item), APPROVE
invalid in legacy-tx context on Nov-6 binaries (mentor question), sponsor
upfront funding trap (worked around by deploy-time funding).
