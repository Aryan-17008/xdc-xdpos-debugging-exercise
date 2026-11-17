# Phase 4 rollback drill (Case B) — dry run, 2026-11-12 ~17:35 IST

Verifies plan §2 / evidence/phase4-activation-rollback-plan-2026-11-05.md: a
downgraded (pre-Bogota) validator/client cannot follow the activated chain,
and its pool rejects type-0x06 transactions outright. Run AFTER the gate
(block 1800) and after type-0x06 txs exist in canonical dry-net blocks
(gate-inclusion tx 0x799153f2..4a5ba8 @ 1831; Phase-3 replay txs @ 6355/6359).

## Setup

- Downgraded client: pre-fork geth binary from worktree `/home/aryan/base20ab-wt`
  (commit ee93299, the parent of the frame-tx commit 16f3833; the scratch copy
  base20ab was pruned, the worktree copy survives). Version banner:
  `XDC 1.17.5-xdc.8`. It has NO EIP-8141/8250 support: no type-0x06 tx type,
  no Bogota gate, no FrameCtx.
- Datadir: `ItWorksinMyLocal/nodes/rollback-legacy`, legacy-init'd by the
  pre-fork binary itself from the SAME genesis file the fork sealers used
  (`genesis/hegota-dryrun.json`; the pre-fork config parser silently ignores
  the unknown `bogotaBlock` field).
- Booted keyless (follower, no --mine), networkid 20118, HTTP 127.0.0.1:8761,
  bootnodes pointed at the dry-net bootnode 127.0.0.1:31501. Log:
  `nodes/dry-logs/rollback-legacy-2026-11-12.log`.

## Measurement 1 — pool rejection of golden type-0x06 vectors

The three EIP-8141 golden vectors (evidence/golden-vectors.json) were
submitted via `eth_sendRawTransaction` to the downgraded node:

| vector | result on downgraded node |
|---|---|
| vector[0] keyed-single-use-verify-sender-001 | reject |
| vector[1] payment/sponsored | reject |
| vector[2] | reject |

Exact error on every vector:

```
{"code":-32000,"message":"transaction type not supported"}
```

Contrast with the pre-gate rejection on the FORK binaries (evidence
phase4-pregate-rejection-2026-11-12.md): `"transaction type not supported:
type 6 rejected, pool not yet in Bogota"`. The downgraded binary predates the
gate entirely — type 0x06 is an unknown transaction type, so there is no code
path that could ever admit it. PASS — Case B pool assertion.

## Measurement 2 — the node cannot join the activated network

peerCount stayed 0. The dry sealers repeatedly dialed/were dialed and every
eth handshake failed:

```
Ethereum handshake failed err="genesis mismatch: b6826e24ba9f2406aa98a2c0fa19bb626d638181c8c910c5ae7e454e18bbf1a0 (!= d78e25f72fd91aea130015375c521ea6f59574e58d71544ba452058a5ea515ad)"
```

- Expected remote (fork binary) dry-net genesis: `0xb6826e24…bbf1a0`.
- Downgraded node's own genesis (legacy init of the same JSON): `0xd78e25f7…a515ad`.

The fork work changed the genesis-block derivation (fork-ordered header
encoding), so even at genesis block 0 the chains diverge. A downgraded node is
refused at the P2P handshake before any block validation: it can never reach
block 1831's type-0x06 payload through sync. This re-confirms the earlier
measured genesis-mismatch sync wall and sharpens the plan's Case-B rationale:
the rollback boundary is hit at the EARLIEST possible layer (handshake), not
at type-0x06 block validation.

## Verdict

Case B demonstrated at both available boundaries on a live post-gate network:

1. Pool: pre-fork client rejects type-0x06 with "transaction type not
   supported" (no gate code exists in it). A rollback therefore cannot
   re-accept type-0x06 txs into its pool — the "txs disappear" risk in the
   plan does not materialize.
2. P2P/sync: pre-fork client is genesis-walled out of the activated network
   (0xd78e25f7 != 0xb6826e24), so it cannot validate, vote on, or extend the
   post-gate chain. Combined with measurement 1, a rollback requires a
   coordinated genesis/chain restart — exactly the plan's "no safe automatic
   rollback" conclusion.

No dry-net or hegota sealer was restarted or reconfigured during this drill.
The drill node was keyless (never a voter) and has been stopped; its datadir
and log are preserved under ItWorksinMyLocal/nodes/ for re-inspection.
