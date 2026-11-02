from docx import Document

path = '/home/aryan/xdc-xdpos-debugging-exercise/HEGOTA_XDPOS_ENABLEMENT_PLAN.docx'
d = Document(path)

# find the List Bullet style id present in this document
bullet = None
for s in d.styles:
    if s.name.lower().startswith('list') and 'bullet' in s.name.lower():
        bullet = s
        break
if bullet is None:
    # fall back: use the style object from any existing bullet paragraph
    for p in d.paragraphs:
        if p.style.name != 'Normal':
            bullet = p.style
            break
print('using style:', bullet.name if bullet else None)

found = False
for p in d.paragraphs:
    t = ''.join(r.text for r in p.runs)
    if 'Phase 3 findings that change the plan' in t:
        found = True
        continue
    if found:
        if t.startswith('9. EIP relevance'):
            break
        if t.strip() and bullet is not None:
            p.style = bullet

d.save(path)
print('saved')
