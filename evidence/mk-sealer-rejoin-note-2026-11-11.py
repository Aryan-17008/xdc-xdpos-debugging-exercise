# Generates sealer-rejoin-finalized-rewind-2026-11-11.docx from the updated
# sealer-rejoin-finalized-rewind-2026-11-11.md, following the same generator family as
# evidence/mksubmission.py / evidence/mkdoc.py (docProps signature parity).
# Run: python3 evidence/update-impl-status-2026-11-06.py

import re
from docx import Document
from docx.shared import Pt, RGBColor, Inches

SRC = '/home/aryan/xdc-xdpos-debugging-exercise/evidence/sealer-rejoin-finalized-rewind-2026-11-11.md'
DST = '/home/aryan/xdc-xdpos-debugging-exercise/evidence/sealer-rejoin-finalized-rewind-2026-11-11.docx'

d = Document()
st = d.styles['Normal']
st.font.name = 'Calibri'
st.font.size = Pt(10.5)


def add_runs(p, text):
    """Add text honoring **bold** and `code` inline spans."""
    token_re = re.compile(r'(\*\*[^*]+\*\*|`[^`]+`)')
    for tok in token_re.split(text):
        if not tok:
            continue
        if tok.startswith('**') and tok.endswith('**'):
            r = p.add_run(tok[2:-2])
            r.bold = True
        elif tok.startswith('`') and tok.endswith('`'):
            r = p.add_run(tok[1:-1])
            r.font.name = 'Consolas'
            r.font.size = Pt(8.5)
        else:
            p.add_run(tok)


def flush_table(rows):
    if not rows:
        return
    body = [r for r in rows if not all(set(c.strip()) <= set('-: ') for c in r)]
    if not body:
        return
    ncol = max(len(r) for r in body)
    t = d.add_table(rows=len(body), cols=ncol)
    t.style = 'Table Grid'
    for i, row in enumerate(body):
        for j, cell in enumerate(row):
            if j < ncol:
                t.cell(i, j).text = cell.strip()


with open(SRC) as f:
    lines = f.read().splitlines()

in_code = False
code_buf = []
table_buf = []
quote_buf = []


def flush_quote():
    global quote_buf
    if not quote_buf:
        return
    body = ' '.join(q.strip() for q in quote_buf).strip()
    quote_buf = []
    p = d.add_paragraph()
    p.paragraph_format.left_indent = Inches(0.3)
    r0 = p.add_run('Real-life example: ')
    r0.italic = True
    r0.bold = True
    r0.font.color.rgb = RGBColor(0x1F, 0x4E, 0x79)
    if body.startswith('Real-life example:'):
        body = body[len('Real-life example:'):].strip()
    rest = p.add_run(body)
    rest.italic = True


for line in lines:
    if line.strip().startswith('```'):
        flush_quote()
        if in_code:
            p = d.add_paragraph()
            for cb in code_buf:
                r = p.add_run(cb)
                r.font.name = 'Consolas'
                r.font.size = Pt(8.5)
            code_buf = []
            in_code = False
        else:
            in_code = True
        continue
    if in_code:
        code_buf.append(line)
        continue
    if line.strip().startswith('|'):
        flush_quote()
        cells = [c for c in line.strip().strip('|').split('|')]
        table_buf.append(cells)
        continue
    else:
        flush_table(table_buf)
        table_buf = []
    s = line.rstrip()
    if not s.strip():
        continue
    m = re.match(r'^(#{1,4})\s+(.*)', s)
    if m:
        flush_quote()
        level = len(m.group(1))
        d.add_heading(m.group(2), level=level)
        continue
    if s.strip() == '---':
        flush_quote()
        continue
    m = re.match(r'^>\s?(.*)', s)
    if m:
        quote_buf.append(m.group(1))
        continue
    flush_quote()
    m = re.match(r'^(\s*)[-*]\s+(.*)', s)
    if m:
        p = d.add_paragraph(style='List Bullet')
        add_runs(p, m.group(2))
        continue
    m = re.match(r'^(\s*)(\d+)\.\s+(.*)', s)
    if m:
        p = d.add_paragraph(style='List Number')
        add_runs(p, m.group(3))
        continue
    p = d.add_paragraph()
    add_runs(p, s)

flush_quote()
flush_table(table_buf)
d.save(DST)
print('wrote', DST)
