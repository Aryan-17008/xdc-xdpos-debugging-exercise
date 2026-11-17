from docx import Document
import sys

path = '/home/aryan/xdc-xdpos-debugging-exercise/HEGOTA_XDPOS_ENABLEMENT_PLAN.docx'
d = Document(path)

TICK = '\u2612'  # ☒

def para_text(p):
    return ''.join(r.text for r in p.runs)

def set_para_text(p, text):
    for r in p.runs[1:]:
        r.text = ''
    if p.runs:
        p.runs[0].text = text
    else:
        p.add_run(text)

def find_para(prefix):
    for p in d.paragraphs:
        if para_text(p).strip().startswith(prefix):
            return p
    return None

# 1. Tick Phase 0 gating item. Unticked items carry no box character at all
#    (only ticked ones were prepended with ☒ by the earlier script), so match
#    by content and avoid re-ticking.
gp = find_para('Decide block vs timestamp gating')
if gp is None:
    print('ERROR: gating item not found', file=sys.stderr)
    sys.exit(1)
if not para_text(gp).strip().startswith(TICK):
    set_para_text(gp, TICK + ' ' + para_text(gp).strip())
    print('ticked: block vs timestamp gating')
else:
    print('already ticked')

# 2. Resolve the reorg-storm finding bullet in place.
storm = find_para('Devnet reorg storm')
if storm is None:
    print('ERROR: storm bullet not found', file=sys.stderr)
    sys.exit(1)
set_para_text(storm, 'Devnet reorg storm RESOLVED 2026-11-05 (two fixes): (1) 2026-11-03 root cause = transport '
    'echo loop — the BFT handler re-broadcast every verified inbound vote/timeout/syncInfo with no dedup '
    '(upstream-inherited), flooding the mesh (~700 duplicate verifications/sec/node during stalls) and '
    'delaying fresh votes past their round-validity window; fixed with a seen-hash dedup cache in '
    'eth/bft/handler.go. (2) 2026-11-05 residual ~1-in-10 rounds losing a 20s timeout root-caused = '
    'vote-latch round skew in sendVote (vote.go): the one-vote-per-round latch read x.currentRound AFTER '
    'the local QC-completing vote advanced the round, so it latched R+1 for a vote cast at round R and '
    'refused the round-R+1 candidate; fixed by latching the round actually voted. Validated on all 4 '
    'sealers: 100/100 consecutive blocks at exactly 2s, 0 stalls. Evidence: '
    'evidence/reorg-storm-rootcause-2026-11-03.md, evidence/competing-mints-forensic-2026-11-05.md. '
    'The "N consecutive epochs, no stalls" exit criterion: N=3 epoch soak launched 2026-11-05 '
    '(evidence/epoch-soak-2026-11-05.csv); both fixes are uncommitted pending review.')
print('updated storm bullet')

# 3. Point the observability bullet at the proposal doc.
obs = find_para('Observability gap')
if obs is None:
    print('ERROR: observability bullet not found', file=sys.stderr)
    sys.exit(1)
t = para_text(obs).strip()
if 'phase2-observability-proposal-2026-11-05' not in t:
    set_para_text(obs, t + ' Proposal drafted 2026-11-05: add `round` to block JSON (RPCMarshalHeaderXDC) '
        '+ a GetEpochNumbers RPC via the engine\'s existing epoch-switch data; conformance asserted '
        'by checkpoint-hash agreement. See evidence/phase2-observability-proposal-2026-11-05.md.')
print('updated observability bullet')

# 4. Insert the 2026-11-05 status block after the observability bullet.
#    No style-name lookups: each insert is a deepcopy of a template paragraph
#    that already carries the formatting we want (the rebuilt docx dropped
#    the 'List Bullet' style the original script relied on).
hdr_template = find_para('Phase 3 findings that change the plan:')
if hdr_template is None:
    print('ERROR: findings header not found', file=sys.stderr)
    sys.exit(1)

def add_para_after(anchor, text, template, bold=False):
    from docx.oxml.ns import qn
    from copy import deepcopy
    new_p = deepcopy(template._p)
    for r in new_p.findall(qn('w:r')):
        new_p.remove(r)
    anchor._p.addnext(new_p)
    from docx.text.paragraph import Paragraph
    np = Paragraph(new_p, anchor._parent)
    run = np.add_run(text)
    run.bold = bold
    return np

a = add_para_after(obs, '2026-11-05 update:', hdr_template, bold=True)
bullets = [
    'Frame-tx RPC marshalling gap: canonical type-0x06 tx-JSON shape proposed (fields, round-trip '
    'requirement, shared-vector additions) in evidence/phase2-observability-proposal-2026-11-05.md §2.',
    'Fork gating decided for XDC: block-number gate (bogotaBlock), per the existing '
    'IsBogotaBlock/IsBogota chain-type dispatch (params/config.go:3653-3659); mentor confirmations '
    'framed in evidence/fork-gating-decision-memo-2026-11-05.md (Hegotá=Bogota EL, block scheduling, '
    'Osaka/Amsterdam ordering, Prague exclusion).',
    'Phase 4 prep drafted: activation config (scheduling rule, prerequisites, blobSchedule/Prague '
    'constraints) + rollback plan (pre/post-activation cases, downgrade vs emergency fork, resync '
    'recovery) in evidence/phase4-activation-rollback-plan-2026-11-05.md. All Phase 4 §11 items remain '
    'unticked until the soak passes and the mentor reviews these drafts.',
    'Consensus fixes (dedup + latch skew) plus a duplicate-ProposedBlockHandler dedup are validated '
    'in-tree but UNCOMMITTED per the user\'s commit-gate rule; commit timing is the user\'s call.',
]
for b in bullets:
    a = add_para_after(a, b, obs)
print('inserted status block')

d.save(path)
print('saved', path)
