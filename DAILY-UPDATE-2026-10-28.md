# Daily update — 2026-10-28 (Phase 2 scope)

Engagement: xdc-xdpos-debugging-exercise — Phase 2 = mentor follow-on task + open questions.
(Phase 1 exercise is complete: vote.go fixes in place, engine_v2 tests passing, all four
SUBMISSION.md report items closed today and marked closed in WORKLOG.md.)

## Planned from here

1. ~~**V2-gate verification**~~ **DONE 2026-10-28 — gate correct.** v2 format
   starts exactly at block 900, matching this chain's genesis `switchBlock: 900`;
   no early activation; post-switch interval steady 1s. Evidence and method in
   WORKLOG "Open question 1".
2. **Block-1634 stall** (open question 2) — cause still unknown; reproduces only on the old
   accumulated chaindata, fresh rebuilds run clean. Next step: preserve the next wedged
   chain's data before wiping, and diff header/validator state around the stall height.
3. **Config mismatch** (WORKLOG "Not done" item 3) — PARTIALLY RESOLVED 2026-10-28:
   the generated genesis for the running chain uses Period 1 / SwitchBlock 900
   (the mixed-5 intent), not harness defaults. Still open: v1 blocks ran at 2s
   intervals despite genesis `period: 1` — investigate where the 2s comes from.
4. **4-sealers-then-follower sequence** ("Not done" item 2) — the mentor-described startup
   order was never demonstrated; `setup.sh --new` launches all 5 together. Demonstrate the
   sequence once the V2-gate run is done.
5. **SUBMISSION.docx regeneration** — regenerate from the updated SUBMISSION.md via pandoc
   (confirmed at /usr/bin/pandoc), matching prior formatting.
6. **EIP-8141 frame transactions** — **PHASE 1 COMPLETE 2026-10-28.** Implemented the
   TransactionArgs/wallet-RPC gap (`SignFrameTx` helper in core/types, keystore dispatch
   in both SignTx paths, frame fields + defaults + ToTransaction in ethapi, frame log line),
   3 new tx_frame_sig tests + 3 new ethapi frame-args tests all passing, frame execution
   38/38 passing, txpool + legacypool suites green, regression check vs baseline shows
   identical failure sets (4 pre-existing ethapi/core-types failures unchanged), build/vet/
   gofmt clean on all touched packages. Remaining Phase 1 review notes: atomic-batch and
   mempool-DoS reviews recorded in WORKLOG "Phase 1 review notes".
   Sync with mentor on review status.

## Network state

5-node mixed network left RUNNING (4 sealers at tip ~55150 in lockstep; geth
follower syncing from ~45600). Launcher output captured at
`~/net/logs/v2gate-run-20261028-183654.log`. Stop with
`pkill -f 'net/bin' ; pkill -f geth` before any reset.

## Blockers

None.
