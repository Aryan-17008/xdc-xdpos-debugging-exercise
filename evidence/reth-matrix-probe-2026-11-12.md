# reth client-matrix probe — xdc-reth 2.2.0 vs hegota-20118

Date: 2026-11-12. Follows evidence/erigon-matrix-probe-2026-11-11.md. Same
question: can a non-geth client join a custom-genesis XDPoS network and sync
the fork chain? Binary: `/home/aryan/netlab-work/ItWorksinMyLocal-master/bin/
reth/Linux-x86_64/xdc-reth` (92 MB, "Reth Version: 2.2.0", commit
180f037f, build 2026-07-30). Same provenance pattern as the patched erigon —
an XDC-patched devel build, NOT vanilla upstream reth.

## What the binary is (strings + runtime logs)

A serious, mid-development XDC port — `crates/xdc/node` with:

- XDPoS V1+V2 consensus engine (`reth_consensus_xdpos`, "Using XDPoS consensus
  (V1+V2) for XDC chain (fixes #97)")
- BFT p2p transport: eth/100/XDPOS2 message codes 0xe0/0xe1/0xe2
  (Vote/Timeout/SyncInfo), "BFT p2p transport wired ... (PR6)"
- XDPoS V2 producer (epoch switch, round, QC, leader eval, "xdpos: V2
  produce-gate eval")
- Canonical-parity markers against geth-xdc behavior (masternode owner fee
  routing, 0x88/0x89 special-tx handling, signing-transaction semantics)
- Pull-based bulk sync driver, FCU feeder, direct near-tip importer
- Engineering marker trail (M5/M7/M9/M12/PR-1b/PR-6/#97/#99/#131/#201/#210/
  #214) showing active milestone-driven development; some parts stubbed
  (`xdc_replayBlock stub active — M5-followup`, `xdpos_* RPC namespace not yet
  registered — TODO(M7-rpc)`)

Far deeper than erigon's support (erigon: pre-London XDC chainspecs only).

## Measured chain of facts

1. **Chainspec ingestion**: `xdc-reth init --chain <geth genesis>` works.
   XDPoS config fully parsed (v2 switchBlock 0, epoch 900, period 2, gap 450);
   consensus logs "validators=4" seeded from extraData. CLI accepts built-ins
   (xdc-mainnet, xdc-apothem, xdc-net5050, xdc-devnet, 50/51/5050/5551) or a
   chainspec path.
2. **Genesis state parity**: with the MATERIALIZED genesis
   (hegota-20118-erigon.json — both fork-injected accounts written into alloc:
   NonceManager 0x8250968c… and FrameExpiryVerifier; lesson from the erigon
   probe), reth's genesis stateRoot is IDENTICAL to geth's
   0xc55019550c6bb0f240663367eacd25df1044c270cf22811c59ea455e5a2b955c.
   Account-level check: prefund 0xA51E…11eB balance exact to the wei;
   NonceManager present (nonce 1). Plain genesis (without the two accounts)
   gives a DIFFERENT hash — reth does not inject them (geth does).
3. **Genesis header divergence — root cause CLOSED at field level.** Reth
   genesis hash 0xca0763dd… vs geth 0xb6826e24…. RPC dump of reth's block 0 vs
   geth's block 0: every field byte-identical (extraData compared full-length,
   178 bytes, IDENTICAL; stateRoot identical) EXCEPT three fields geth writes
   and reth omits:
   - baseFeePerGas: geth 0x3b9aca00 (1 gwei) — reth null
   - withdrawalsRoot: geth 0x56e81f17bcc55a6ff8345e692c0f86e5b48e01b996cadc001622fb5e363b421
     (empty-trie root) — reth null
   - parentBeaconBlockRoot: geth 0x000…000 — reth null
   These come from geth's post-shanghai/cancun header layout; the xdc-reth
   port inherits mainnet-era XDC headers where these fields never existed.
   Same category as erigon probe part 2, but precisely enumerated — a
   fork-schedule/header-layout gap in the port, not a config problem. Not
   fixable via chainspec JSON (fields are derived, not specifiable).
4. **P2P wire compatibility — VERIFIED COMPATIBLE.** The peering wall seen
   from the live net was NOT an RLPx problem. A throwaway geth-xdc node at
   --verbosity 4 dialed xdc-reth directly: full devp2p handshake succeeded,
   peer added at p2p level (`Adding p2p peer ... name=reth/v0.3.1`), and the
   failure is exactly and only:
   `Ethereum handshake failed err="genesis mismatch: ca0763dd... (!= b6826e24...)"`
   i.e. the eth subprotocol handshake rejects on the differing genesis hash
   from fact 3. RLPx auth, Hello/cap negotiation (eth/63-70 + eth/100) all
   interoperate between geth-xdc and xdc-reth.
   Earlier live-net observations explained: --bootnodes is not wired into the
   xdc discv4 layer ("Injecting XDC bootnodes into discv4 num_bootnodes=0"),
   and admin_addPeer to the sealer net produced no sessions because the sealer
   mesh rejects at the eth handshake (genesis mismatch) — connections form and
   drop, invisible at default verbosity. 0 peers for 10+ minutes with 4 real
   trusted peers, same mechanism.
5. **Release-build observability gap**: -vvv and RUST_LOG=…=debug produce zero
   DEBUG lines — diagnostics beyond INFO require the port team's debug build.
6. Control behaviors: trusted-peers validates enode ids at CLI parse (a
   mistyped id fails fast). `db` CLI table key schemas are fork-custom
   (Headers keyed by a u64 pair) — raw header dumps need port-team tooling.

## Net for the mentor

xdc-reth is the closest matrix candidate by a wide margin: state parity is
exact, the wire is compatible, consensus engine boots from our chainspec. The
sync wall is ONE root cause: the port's genesis/header layout omits
baseFeePerGas + withdrawalsRoot + parentBeaconBlockRoot that geth-xdc writes
post-shanghai. Estimated porting effort: header layout + fork schedule in the
reth XDC tree (days, not weeks — contrast the erigon "weeks" estimate).
Immediate cheap spec fix (same as erigon): materialize the two injected
accounts in the published genesis JSON.

Also worth flagging: whatever client joins must ALSO handle the fork's
type-0x06 frame txs to stay in sync post-Bogota (EIP-8141) — not probed here;
xdc-reth 2.2.0 predates the fork work.

## Artifacts

- Datadirs: ItWorksinMyLocal/nodes/reth-{1,2,3,4} (init experiments; reth-4
  was the boot node, HTTP 8731, p2p 31651). nodes/wireprobe (throwaway
  geth-xdc verbosity-4 capture node; deleted process, datadir deletable).
- Logs: nodes/hg-logs/reth-probe-2026-11-12.log,
  reth-probe-vvv-2026-11-12.log, wireprobe-geth-2026-11-12.log
- Genesis variants: genesis/hegota-20118-erigon.json (used; state parity),
  genesis/hegota-20118-reth.json (= erigon variant + baseFeePerGas field the
  builder ignores).
- Wireprobe capture (fact 4):
  `nodes/hg-logs/wireprobe-geth-2026-11-12.log` lines ~109-110.
