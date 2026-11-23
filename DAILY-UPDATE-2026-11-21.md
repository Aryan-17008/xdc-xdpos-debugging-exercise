# [EIP] Daily update — 2026-11-21

Engagement: XDC XDPoS debugging exercise — hegota fork-net EIP demos
(EIP-8141 frame txs, EIP-8250 keyed nonces) + Apothem 5-client matrix / SkyNet wiring.

## Yesterday (carried into today)

- Apothem 5-client matrix mid-run: Geth/Nethermind syncing, xOne stopped (wedged),
  Besu stopped (two proven client defects), Erigon OOM-killed. SkyNet rows
  aryan-geth / aryan-nethermind registered and heartbeating.
- Hegota fork net running 4/4 sealers at ~56k blocks. EIP-8250 keyed-nonce e2e
  dust-patched but not yet re-run; EIP-8141 phase3 (scenarios A/B/C) blocked on
  funding. a51e genesis faucet key confirmed unrecoverable (exhaustive hunt).
- PR #224 open: "docs: add XDPoS EIP-8141 devnet progress report"
  (commits d0fc8526, 7da2bae5).

## Today

**EIP-8250 keyed nonces — DONE (PASS, live re-run on the 52k-block net)**
- keyede2e dust-patched: fund 1→0.004 XDC, keyed-tx feeCap 100→13 gwei (the pool's
  upfront reservation = gasLimit×feeCap was bankrupting the sender).
- Result: keyed frame tx 0x1a58bf08…bb27 mined in block 53074, status 1,
  gasUsed 130850 (identical to historical value), nonce key 7 sentinel slot written,
  account nonce untouched, replay rejected with "nonce key 7 already used".
- Evidence: evidence/keyede2e-hegota-2026-11-21.log.

**EIP-8141 phase3 (A/B/C) — blocked → root-caused → fix landed**
- Dust-patched run deployed contracts then stalled; diagnosis found every sealer
  sealing empty blocks for 2,500+ blocks while pools filled with 311+ pending txs.
- Root cause (refined after reading the actual code): NOT the miner MinTip filter —
  legacypool.Pending already exempts special txs (0x89 BlockSigners targets) from
  its tip check. The real drop is the assembly dispatch: IsTIPSigning(num) gates the
  zero-gas signing-tx path, and TIPSigning defaults to mainnet block 3,000,000 because
  CopyXDCConstants (go-ethereum/common/types.go) had no case for the hegota chain ids.
  The 0-price signing tx therefore hits the EVM path (feeCap 0 < baseFee 12.5 gwei)
  and is silently skipped — identically at import. Consequences, all measured:
  GetSigningTxCount = 0 → HookReward pays nothing → coinbases hold dust after 60+
  epochs (this is why the net has no money); signing junk accumulates as immortal
  pool locals and evicts remote txs (workaround shipped: 65536-slot txpool in
  run-hegota.sh); sealer coinbases nonce-poisoned behind the junk.
- FIX (one line): extended `case 5151:` to `case 5151, 20118, 20119, 2040:` in
  CopyXDCConstants — all TIPs from genesis, mirrors the known #894 devnet-5151 fix,
  hegota evidence documented in the comment. Fork rebuild + all-sealer restart armed
  via background watcher; consensus-safe for the 52k-block history (no 0x89-target tx
  ever reached a canonical block).
- Also proven: Amsterdam CREATE gas floor ~207k (dust-patch's 100k deploy limit
  OOG-reverted, receipt 0x33127610). Deploy gasLimit must return to ≥260k once funded.

**Apothem / SkyNet track**
- Geth relaunched (p2p 32213) after dying in the OOM crunch; Nethermind still up;
  SkyNet rows for geth/nethermind heartbeating.

**Docs & saved state**
- WORKLOG.md: 2026-11-21 sections (Apothem matrix, keyed-nonce PASS, refined
  TIPSigning root cause + landed fix + verify checklist).
- Skill xdc-xdpos-lab updated (corrected root cause, Amsterdam gas floor, dust recipe).
- PR #224 updated and pushed: head 7da2bae — section 6 covers per-client results,
  SkyNet gotchas, lost-faucet finding, dust-funding recipe, keyed-nonce PASS.
- All code/logs committed locally on branch work/hegota-eip-demos-2026-11-21
  (a89d7d6, 8 files, +305) — NOT pushed; destination to be decided with mentor.

## Backlog

1. Verify the TIPSigning fix on the restarted net: signing txs (to 0x…89, gasUsed 0)
   appearing in sealed blocks; sealer coinbase nonces advancing (poison self-heals);
   GetSigningTxCount > 0 and HookReward payouts at the next epoch boundary
   (~900 blocks ≈ 30 min).
2. Fund the phase3 sender from a rewarded coinbase; re-run the full A/B/C suite with
   deploy gasLimit ≥260k. (~0.017 XDC needed at 13 gwei.)
3. Update PR #224 with the TIPSigning finding — genuine fork bug (#894 family) with a
   measured evidence chain; a strong mentor-grade result.
4. Mentor items: Besu Apothem bug report owed (two proven client defects); junk
   SkyNet record 4f5a6681 needs admin deletion; decide push destination for the
   work/hegota-eip-demos-2026-11-21 branch.
5. Post-fix soak: epoch-boundary reward correctness, then resume the broader demo plan.

## Blockers

None new. Funding unblocked pending fix verification; a51e faucet key confirmed
unrecoverable (net preserved per user veto — no regen).
