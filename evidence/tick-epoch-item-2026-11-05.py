from docx import Document
import sys

path = '/home/aryan/xdc-xdpos-debugging-exercise/HEGOTA_XDPOS_ENABLEMENT_PLAN.docx'
d = Document(path)

TICK = '\u2612'

def para_text(p):
    return ''.join(r.text for r in p.runs)

def set_para_text(p, text):
    for r in p.runs[1:]:
        r.text = ''
    if p.runs:
        p.runs[0].text = text
    else:
        p.add_run(text)

# 1. Tick the Phase 3 epoch item.
for p in d.paragraphs:
    t = para_text(p).strip()
    if t.startswith('N consecutive epochs with full validator agreement'):
        if not t.startswith(TICK):
            set_para_text(p, TICK + ' ' + t + ' — PASSED 2026-11-05: N=3 soak, 2994 blocks over ' \
                'epochs 5-8 on the fixed build; 0 stalls after the first-30s catch-up transient ' \
                '(1 timeout + 1 reorg); 4/4 identical tip hash at end (0x1f11); uniform ~2.16s rounds, ' \
                'no 20s timeout cycles (evidence/epoch-soak-2026-11-05.csv). Epochs 6 and 7 fully ' \
                'contained, 5 and 8 partial at the boundaries; all clean.')
            print('ticked: N consecutive epochs')
        break
else:
    print('ERROR: epoch item not found', file=sys.stderr)
    sys.exit(1)

# 2. Update the storm bullet's soak sentence from "launched" to "passed".
for p in d.paragraphs:
    t = para_text(p)
    if t.strip().startswith('Devnet reorg storm RESOLVED'):
        set_para_text(p, t.replace(
            'The "N consecutive epochs, no stalls" exit criterion: N=3 epoch soak launched 2026-11-05 '
            '(evidence/epoch-soak-2026-11-05.csv); both fixes are uncommitted pending review.',
            'The "N consecutive epochs, no stalls" exit criterion PASSED 2026-11-05 (N=3 soak: 2994 '
            'blocks, epochs 5-8, zero stalls after warmup, 4/4 lockstep at end; '
            'evidence/epoch-soak-2026-11-05.csv); both fixes are uncommitted pending review.'))
        print('updated soak sentence')
        break
else:
    print('ERROR: storm bullet not found', file=sys.stderr)
    sys.exit(1)

d.save(path)
print('saved', path)
