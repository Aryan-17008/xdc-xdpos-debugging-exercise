from docx import Document
import sys

path = '/home/aryan/xdc-xdpos-debugging-exercise/HEGOTA_XDPOS_ENABLEMENT_PLAN.docx'
d = Document(path)

TICK = '\u2612'  # ☒
BOX = '\u2610'   # ☐

def para_text(p):
    return ''.join(r.text for r in p.runs)

def set_para_text(p, text):
    for r in p.runs[1:]:
        r.text = ''
    if p.runs:
        p.runs[0].text = text
    else:
        p.add_run(text)

# 1. Tick Phase 3 checklist items.
tick_map = {
    'Sponsored tx scenarios': 'Sponsored tx scenarios',
    'Atomic batch failure/revert scenarios': 'Atomic batch failure/revert scenarios',
    'Gas refund and payment accounting checks': 'Gas refund and payment accounting checks',
    'Mempool load and sealer restart/reorg tests': 'Mempool load and sealer restart/reorg tests',
}
for p in d.paragraphs:
    t = para_text(p).strip()
    for key in tick_map:
        if t.startswith(BOX) and key in t:
            set_para_text(p, TICK + t[len(BOX):])
            print('ticked:', key)

# 2. Insert Phase 3 results + findings after the "Known gaps" paragraph in §8.
insert_after = None
for i, p in enumerate(d.paragraphs):
    if 'Known gaps (updated 2026-10-29)' in para_text(p):
        insert_after = p
        break
if insert_after is None:
    print('ERROR: anchor paragraph not found', file=sys.stderr)
    sys.exit(1)

def add_para_after(anchor, text, bold=False, style=None):
    from docx.oxml.ns import qn
    from copy import deepcopy
    new_p = deepcopy(anchor._p)
    # clear runs
    for r in new_p.findall(qn('w:r')):
        new_p.remove(r)
    anchor._p.addnext(new_p)
    from docx.text.paragraph import Paragraph
    np = Paragraph(new_p, anchor._parent)
    run = np.add_run(text)
    run.bold = bold
    return np

a = insert_after
a = add_para_after(a, 'Phase 3 results (2026-11-02, 4-sealer hegota-20118 devnet on the geth fork): all three '
    'frame-tx scenarios verified passing on-chain with canonical receipts re-verified at depth across all 4 '
    'sealers — (1) atomic-batch revert (frame receipts exactly [1/100, 1/110932, 0/6, 2/0], storage rolled back '
    'on the atomic frame and skipped for the trailing frame), (2) gas/payment accounting (sender delta equals '
    'gasUsed x effectiveGasPrice to the wei when reads are block-anchored and sibling-aware), (3) sponsored '
    'payment (receipt payer = approver contract; approver paid exactly gasUsed x price; sender paid 0). '
    'Mempool load: 20/20 txs included in one block. Sealer restart/rejoin: full pass (catch-up <30s, sealer '
    'resumed sealing, round-robin restored). Golden vectors: 3 replayable + 2 negative in '
    'evidence/golden-vectors.json, raw txs hash-verified.', bold=False)
a = add_para_after(a, 'Phase 3 findings that change the plan:', bold=True)
for b in [
    'Frame-tx RPC marshalling gap: eth_getTransactionByHash returns a legacy-shaped view for type 0x06 with '
    'v/r/s zeroed and no frames/nonceSeq/signatures; the JSON does not round-trip (UnmarshalJSON rejects the '
    'node\'s own output). Receipts marshal correctly. Phase 2 must define the canonical tx-JSON shape for type 6.',
    'Silent-skip class of failures: pool-accepted txs that fail a miner-side assembly check (sponsor upfront '
    'balance < gasLimit x maxFeePerGas; under-gassed Amsterdam account-creation) are never included and never '
    'error — they just age out of every pool. Tooling must preflight these or activation monitoring will miss them.',
    'Devnet reorg storm: the 4-sealer net produces deep reorgs with receipt-status flips across views '
    '(~11s/block average vs 2-3s target; 60-70s tip parks then multi-block catch-up bursts). Suspected '
    'competing-slot blocks / QC latency, not yet root-caused. All Phase 3 evidence used block-anchored, '
    'confirmation-depth-verified reads. The "N consecutive epochs, no stalls" exit criterion is NOT yet met.',
    'Sealer rejoin robustness: the #801 fork-escape rewound a rejoining sealer 256 blocks past a finalized '
    'block ("SetHead invalidated finalized block") before self-healing. Rollback-past-finality on rejoin must '
    'be fixed or activation will risk consensus faults.',
    'Observability gap: block JSON exposes no epoch/round fields and no XDPoS epoch RPC exists in the fork — '
    'cross-client tests cannot assert epoch transitions over RPC today.',
]:
    a = add_para_after(a, b, style='List Bullet')

d.save(path)
print('saved', path)
