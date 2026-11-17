# Sealer-rejoin rewind-past-finalized quirk — mentor note

Date: 2026-11-11. Status: observed, self-heals, **needs a protocol-level decision**.
Previously flagged in passing (IMPLEMENTATION_STATUS_2026-11-03.md, mentor-report-draft);
this is the written note the tracker asked for.

## Phenomenon

When a sealer rejoins the network and its syncer lands on a minority/competing-slot fork,
the fork-escape logic (upstream #801 behaviour) rewinds the local chain by up to 256
blocks to escape. Measured instance (2026-11-02, Phase 3 sealer-rejoin exercise):

- hg-4 killed for 75s; chain kept sealing on 3 sealers.
- On relaunch, catch-up took <30s and hg-4 re-entered round-robin sealing (block 1237).
- BUT on rejoin the syncer hit the competing-slot fork at block 1233 and the escape
  rewound it 256 blocks to **976** — logging
  `SetHead invalidated finalized block` (ERROR) — before resyncing and self-healing.

The rewind crossed the finality boundary. On XDPoS v2, a block with a QC is final; nodes
and downstream users treat finalized blocks as immutable.

## Why it matters

1. **Safety-promise erosion.** The main selling point of BFT consensus is deterministic
   finality. A code path that silently rolls back past a finalized block — even
   transiently, even on one node — means "finalized" is only probabilistic in the
   rejoin window. Exchanges/indexers relying on finality could act on a chain segment
   that a rejoining validator later discards.
2. **Upgrade-window exposure.** The same path fires when a validator restarts during an
   upgrade — exactly the Phase 4 activation window, where restarts are planned rather
   than accidental.
3. It healed on its own this time; there is no guarantee the rewind target is always
   on the canonical side, or that two rejoiners don't pick divergent escape targets.

## Trigger conditions (measured)

- Rejoining sealer with preserved datadir.
- Local head sits on (or syncs onto) a competing-slot fork — which the reorg-storm fixes
  reduced but did not eliminate as a possibility (still a normal BFT minority-fork case).
- Fork-escape depth: fixed 256-block window (#801), not bounded by finality.

## Suggested mitigations (for mentor decision)

1. **Bound the escape by finality, not by a fixed window.** Rewind to at most the last
   epoch-finalized checkpoint; never call SetHead with a target that invalidates a
   block carrying a QC. If the escape can't find a canonical ancestor without crossing
   finality, wipe+resync instead (the known-good recovery path, ~2 min full sync).
2. Treat "SetHead invalidated finalized block" as a **fatal guard**, not a log line.
3. Add a regression test: rejoin a node onto a prepared competing-slot fork with a
   finalized segment and assert no rewind past the finalized boundary.

## Context

- Chain: hegota-20118 4-sealer devnet, fork binary (uncommitted tree).
- The 256-block window predates our fork (upstream XDPoSChain #801-era logic); our
  2026-11-03/05 fixes addressed the echo loop and vote-latch skew that made competing
  forks frequent — this quirk is the remaining robustness gap in the same area.
