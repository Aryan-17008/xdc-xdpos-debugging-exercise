# Mentor report draft — XDPoS devnet consensus fixes (Nov 3 + Nov 5, 2026)

Status: DRAFT pending epoch-soak results (evidence/epoch-soak-2026-11-05.csv).
Do not send until the soak section is filled in.

---

## Summary

Two consensus-liveness defects were found and fixed on the 4-sealer hegota-20118
devnet (XDPoS v2 engine, fork of XDC v1.17.5 lineage). Both fixes deliberately
diverge from upstream XDPoSChain, which shows the same code paths. We would like
your review on the divergence rationale for each.

**Net effect:** average block time went from ~11-14s (with 60-70s tip parks)
to a steady 2s; post-fix validation shows 100/100 consecutive blocks at exactly
2s with zero consensus stalls.

## Fix 1 — transport echo loop (Nov 3)

- Symptom: reorg storm, ~11s/block, tip parks 60-70s.
- Root cause: the BFT handler re-broadcast every verified inbound
  vote/timeout/syncInfo message with no dedup, so each message echoed through
  the 4-node mesh indefinitely (~700 duplicate verifications/sec/node during
  stalls), delaying fresh votes past their round-validity window.
- Fix: seen-hash dedup cache in eth/bft/handler.go.
- Evidence: evidence/reorg-storm-rootcause-2026-11-03.md
- Validation: 45/50 blocks at exactly 2s, echo traffic down 20-40x.

## Fix 2 — vote-latch round skew (Nov 5)

- Symptom (residual after Fix 1): ~1 round in 10 lost a full 20s timeout cycle;
  13 reorgs/35min, 12/13 dropped blocks self-minted by a local sealer; the
  round proposer sometimes refused to self-vote ("Already voted this round").
- Root cause: in sendVote (consensus/XDPoS/engines/engine_v2/vote.go) the
  one-vote-per-round equivocation latch wrote x.currentRound AFTER the local
  voteHandler processed the vote. When the local vote was the QC-completing
  (3rd) one, voteHandler -> onVotePoolThresholdReached -> processQC ->
  setNewRound(R+1) ran before the latch write, so the latch recorded R+1 even
  though the vote cast was for round R. The guard then refused the round-R+1
  candidate, it stalled at 2 votes, and the network burned a 20s timeout
  cycle. Every node that completed a QC locally suffered the same skew.
- Fix: latch the round actually voted (blockInfo.Round, guaranteed ==
  currentRound at verifyVotingRule entry) instead of the possibly-advanced
  x.currentRound. Guard strength is unchanged — it still refuses any second
  vote at round <= the latched round.
- Evidence: evidence/competing-mints-forensic-2026-11-05.md,
  evidence/node1-debug2-latch-skew-2026-11-05.log
- Validation: 100/100 consecutive blocks at exactly 2s, 0 "Already voted this
  round" refusals, 0 timeout firings, engine_v2 unit tests pass.

## Divergence rationale (for your review)

Both defects exist in upstream XDPoSChain v1.17.x. Fix 1 adds a cache where
upstream has none; Fix 2 changes what value the latch records. In both cases
the change is strictly a weakening of spurious behavior (duplicate re-broadcast,
over-broad latch) and does not relax any safety property. If upstream intends
to keep the current code, we'd like to understand the reasoning — the latch
skew in particular looks like a plain bug on any 4-sealer network.

## Open items / questions

Prep docs drafted 2026-11-05 (all uncommitted, for your review alongside this
report):
- evidence/fork-gating-decision-memo-2026-11-05.md — gating decision framed as
  four confirmations (Hegotá=Bogota EL, block scheduling, Osaka/Amsterdam
  ordering, Prague exclusion).
- evidence/phase2-observability-proposal-2026-11-05.md — epoch/round RPC +
  canonical type-0x06 tx-JSON shape for the client matrix.
- evidence/phase4-activation-rollback-plan-2026-11-05.md — activation config +
  rollback plan + dry-run recipe.

1. Epoch soak for the Phase 3 "N consecutive epochs, no stalls" criterion
   (N=3 chosen; the plan left N open). Result: PASSED 2026-11-05 — 2994
   blocks over epochs 5-8 on the fixed build, 0 stalls after the first-30s
   catch-up transient (1 timeout + 1 reorg), 4/4 identical tip hash at the
   end (height 0x1f11), uniform ~2.16s rounds with no 20s timeout cycles
   (evidence/epoch-soak-2026-11-05.csv). Epochs 6 and 7 fully contained in
   the window, 5 and 8 partial at the boundaries; all clean. Phase 3 exit
   criterion now ticked in the plan doc. If you want N>=3 FULLY contained
   epochs, extending the soak is ~45 min.
2. Sealer-rejoin rewind-past-finalized quirk — 256-block rewind past a
   FINALIZED block before self-healing. Flagged earlier; needs a written note.
   Now also flagged as an activation blocker in the Phase 4 rollback plan.
3. Duplicate ProposedBlockHandler invocation per imported block — FIXED
   2026-11-05 (proposedHeaders LRU dedup in ProposedBlockHandler; unit tests
   in engine_v2). Previously reported as benign; now actually deduped.
4. xdcSyncer "syncing=true phase=FULL_SYNC at tip" — INVESTIGATED, NOT A
   DEFECT (phase is steady-state by design; miner gate clears via watchdog;
   eth_syncing RPC correctly false). Withdrawn as an open item.
5. Fork gating: decision memo (block gate for XDC) — your confirm/correct is
   the Phase 0 sign-off input.
6. Client matrix decision (plan §10) — determines whether Phase 2 cross-client
   implementation gates activation.
