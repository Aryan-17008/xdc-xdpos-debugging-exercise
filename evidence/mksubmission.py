# Generates SUBMISSION.docx from SUBMISSION.md using python-docx,
# matching the style of evidence/mkdoc.py (same generator family that
# produced the previous SUBMISSION.docx — see docProps signature).
# Run: python3 evidence/mksubmission.py

import re
from docx import Document
from docx.shared import Pt

SRC = '/home/aryan/xdc-xdpos-debugging-exercise/SUBMISSION.md'
DST = '/home/aryan/xdc-xdpos-debugging-exercise/SUBMISSION.docx'

d = Document()
st = d.styles['Normal']
st.font.name = 'Calibri'
st.font.size = Pt(10.5)

BOLD_RE = re.compile(r'\*\*([^*]+)\*\*')
CODE_RE = re.compile(r'`([^`]+)`')


def add_runs(p, text):
    """Add text to paragraph p, honoring **bold** and `code` inline spans."""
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
    # strip markdown separator row (---)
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

for line in lines:
    if line.strip().startswith('```'):
        if in_code:
            p = d.add_paragraph()
            r = p.add_run('\n'.join(code_buf))
            r.font.name = 'Consolas'
            r.font.size = Pt(8.5)
            p.paragraph_format.left_indent = Pt(14)
            code_buf = []
            in_code = False
        else:
            flush_table(table_buf)
            table_buf = []
            in_code = True
        continue
    if in_code:
        code_buf.append(line)
        continue

    if line.strip().startswith('|'):
        cells = [c for c in line.strip().strip('|').split('|')]
        table_buf.append(cells)
        continue
    else:
        flush_table(table_buf)
        table_buf = []

    s = line.rstrip()
    if not s.strip():
        continue

    m = re.match(r'^(#{1,4})\s+(.*)$', s)
    if m:
        d.add_heading(m.group(2), level=len(m.group(1)))
        continue

    m = re.match(r'^(\s*)[-*]\s+(.*)$', s)
    if m:
        p = d.add_paragraph(style='List Bullet')
        add_runs(p, m.group(2))
        continue

    m = re.match(r'^(\s*)\d+\.\s+(.*)$', s)
    if m:
        p = d.add_paragraph(style='List Number')
        add_runs(p, m.group(2))
        continue

    p = d.add_paragraph()
    add_runs(p, s)

flush_table(table_buf)
d.save(DST)
print('wrote', DST)
