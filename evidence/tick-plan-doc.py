from docx import Document

path = '/home/aryan/xdc-xdpos-debugging-exercise/HEGOTA_XDPOS_ENABLEMENT_PLAN.docx'
d = Document(path)

TICK = '\u2612 '

targets = [
    'Atomic batch failure/revert scenarios',
    'Gas refund and payment accounting checks',
    'Mempool load and sealer restart/reorg tests',
]
for p in d.paragraphs:
    t = ''.join(r.text for r in p.runs)
    for key in targets:
        if t.strip() == key:
            p.runs[0].text = TICK + p.runs[0].text
            print('ticked:', key)

d.save(path)
print('saved')
