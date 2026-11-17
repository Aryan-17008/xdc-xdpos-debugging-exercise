# Erigon client-matrix probe — 2026-11-11

Question: can the erigon client join our custom-genesis XDPoS devnet (hegota-20118,
post-shanghai/amsterdam fork with EIP-8141) as the matrix's second validator client?

Binary: `/home/aryan/netlab-work/ItWorksinMyLocal-master/bin/erigon/Linux-x86_64/erigon`,
version `3.5.2-1ccfe435`, module path `github.com/erigontech/erigon` (devel build with an
XDC patch set that is NOT in upstream release/3.5 — embedded strings and chainspecs prove it).

## Verdict

**State-level parity: achieved (after a genesis fix). Header-hash parity: NOT achievable
with this binary. Erigon cannot sync hegota-20118.**

## What works

1. **Custom genesis IS supported.** `erigon init --datadir <dir> <genesis.json>` accepts a
   geth-format genesis and writes a chain. The matrix reference note
   (references/client-matrix.md: "erigon NO — only built-in chainspecs") is **stale for this
   binary** — that exclusion described an older erigon.
2. **XDPoS consensus is recognized.** On init and on run, erigon logs
   `xdpos: wired peer-block import to ExecModule`, `[p2p] XDC chain detected: advertising
   capabilities (#260/#300) protocols="[100 69 68 63]"`, and `[XDC] BFT broadcast handler
   initialized`. It runs four devp2p servers; the XDC protocol (eth/100) server has discv5
   discovery; the eth/63-69 servers had discovery disabled for a custom networkid.
3. **Genesis state parity was a real bug on our side, now understood.** Our geth fork
   silently injects TWO accounts at genesis init (`core/genesis.go` hashAlloc/flushAlloc,
   lines ~139-145 / ~191-197 / ~1262):
   - `0x8250968C12e01A19d6F667b9B2F3b3A4d0e51cB7` — EIP-8250 NonceManager, nonce 1,
     code `0x60006000fd`, balance 0
   - `0x81413f0cF12e9b6a49B1D0439E081c577D57FfFf` — EIP-8141 FrameExpiryVerifier, nonce 1,
     code `0x60083614600a575f5ffd5b5f3560c01c4211601657005b5f5ffd`, balance 0

   Neither is present in the JSON alloc (9 accounts). Erigon applied only the JSON alloc.
   Adding both accounts to a copy of the genesis (`genesis/hegota-20118-erigon.json`) made
   the genesis **stateRoot match geth exactly**: `0xc55019550c6bb0f240663367eacd25df1044c270cf22811c59ea455e5a2b955c`.

   > Cross-client spec implication: a chain whose genesis state depends on client-side
   > injections is not reproducible from the genesis file alone. Any matrix client needs
   > these two accounts materialized in the published genesis JSON, or the injection made
   > part of the EIP-8141/8250 spec text.

## What blocks sync — header layout

Even with identical state roots, the genesis **header hash** differs:

| | geth fork | erigon 3.5.2 |
|---|---|---|
| genesis hash | `0xb6826e24…bbf1a0` | `0x0b60adf6…b7228` |
| baseFeePerGas (block 0) | `0x3b9aca00` (1 gwei) | `0x0` |
| withdrawalsRoot | empty-trie root (present) | **field absent** |
| parentBeaconBlockRoot | `0x0…0` (present) | **field absent** |
| blockAccessListHash / slotNumber | present (XDC fork fields) | **fields absent** |

Erigon serves the genesis with XDC JSON fields (`validators`, `validator`, `penalties`) but
with a pre-London header layout. Root cause is in the binary itself: the embedded native
chainspecs (`chainspecs/xdc.json`, `xdc-devnet5151.json`, and the net5050/5151/5152
variants extracted from rodata) all declare forks **homestead → berlin only** — no london,
no shanghai/cancun/osaka/amsterdam. Erigon's XDPoS support targets today's XDC mainnet
(pre-London headers). Our fork activates shanghai→amsterdam from genesis and the fork
header carries post-merge fields; erigon has no code path to encode or validate them.

Empirical confirmation: with the datadir initialized and the hegota bootnode configured,
erigon parks forever at `[2/8 Headers] Waiting for headers from=0 hash=0x0b60adf6…` —
it requests by ITS genesis hash, which no geth peer knows. (Peering itself was also
unexercised: erigon's eth/100 server discovers via discv5 while the geth bootnode serves
discv4, and `admin_addPeer` from the geth side did not produce a session within 20s —
secondary issue, moot while the hash wall stands.)

Native-control probe: `erigon --chain xdc-devnet5151` boots cleanly and logs
`Engine: xdpos(period=2, epoch=900, gap=450)`, genesis `0x11b449ad…` — the XDC support is
genuine and self-consistent for XDC-native layouts, just not for our fork schedule.

## What this means for the matrix (mentor input)

- Erigon joining hegota-20118 requires an erigon-side port of exactly the class of changes
  our geth fork carries: the post-berlin fork schedule (london→amsterdam incl. blob
  schedule) + the XDC extended header (withdrawalsRoot/parentBeaconBlockRoot presence,
  blockAccessListHash, slotNumber) + EIP-8141 frame txs. This is the "weeks per client"
  estimate from references/client-matrix.md, now evidence-backed rather than assumed.
- The two-account genesis injection is a cheap, immediate spec fix that removes a whole
  class of cross-client state divergence regardless of which clients the mentor picks.
- Suggested next cheapest matrix candidate: besu or reth on a **pre-London clone** of the
  devnet (drop bogota/shanghai+ times, keep XDPoS v2) — tests consensus/execution parity
  without the post-merge header port; or proceed with erigon porting as a scoped work item.

## Artifacts

- `genesis/hegota-20118-erigon.json` — hegota genesis + the two injected accounts (stateRoot-exact).
- Erigon datadir: `ItWorksinMyLocal/nodes/erigon-1` (initialized, never synced — safe to delete).
- Embedded chainspecs extracted from binary rodata: `~/.hermes/cache/scratch/erigon-rodata.txt` (scratch, auto-pruned).
- Logs: `ItWorksinMyLocal/nodes/hg-logs/erigon1.log`, spec probe `~/.hermes/cache/scratch/erigon-xdc-spec/spec-probe.log`.
