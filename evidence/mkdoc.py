from docx import Document
from docx.shared import Pt, RGBColor
from docx.enum.text import WD_ALIGN_PARAGRAPH

d = Document()
st = d.styles['Normal']; st.font.name='Calibri'; st.font.size=Pt(10.5)

def H(t,l=1): d.add_heading(t,level=l)
def P(t,bold=False,italic=False):
    p=d.add_paragraph(); r=p.add_run(t); r.bold=bold; r.italic=italic; return p
def CODE(t):
    p=d.add_paragraph(); r=p.add_run(t); r.font.name='Consolas'; r.font.size=Pt(8.5)
    p.paragraph_format.left_indent=Pt(14); return p
def B(t): d.add_paragraph(t,style='List Bullet')
def KV(k,v):
    p=d.add_paragraph(style='List Bullet'); p.add_run(k+': ').bold=True; p.add_run(v)

# ---------- Title ----------
ti=d.add_heading('XDPoS Mixed-Client Lab',0)
ti.alignment=WD_ALIGN_PARAGRAPH.CENTER
p=d.add_paragraph(); p.alignment=WD_ALIGN_PARAGRAPH.CENTER
r=p.add_run('Client Setup Issues, Root Causes and Resolutions'); r.bold=True; r.font.size=Pt(13)
p=d.add_paragraph(); p.alignment=WD_ALIGN_PARAGRAPH.CENTER
p.add_run('Chain ID 20118  |  4 masternodes (sealers) + 5 keyless followers  |  Report date 2026-10-03').italic=True

# ---------- 1 ----------
H('1. Scope and Final Status')
P('Bringing up five non-reference XDPoS clients (geth, besu, nethermind, reth, xone) against four legacy '
  'XDC sealers, and driving the chain across the v1 to v2 consensus switch. Of the five followers, '
  'four are fully synchronised and tracking the chain head; one (nethermind) cannot validate the chain '
  'and is documented below as an unresolved client-side defect.')
P('Only the four sealers are masternodes/validators and therefore the only nodes that mine. The five '
  'followers hold no keys and correctly follow without sealing.', italic=True)

t=d.add_table(rows=1,cols=5); t.style='Light Grid Accent 1'
hdr=['Client','RPC port','Role','Head at report','Status']
for i,h in enumerate(hdr):
    c=t.rows[0].cells[i]; c.text=''; c.paragraphs[0].add_run(h).bold=True
rows=[
 ('sealer-1..4 XDC','8545-8548','Masternode / miner','7036-7038','Producing blocks, in lockstep'),
 ('geth (mentor build ee932999)','8549','Follower','7038','OK - fixed'),
 ('besu','9945','Follower','7040','OK - no issues'),
 ('reth','10145','Follower','7028','OK - no issues'),
 ('xone','10245','Follower','7041','OK - fixed'),
 ('nethermind','10045','Follower','stops at 1795','BROKEN - unresolved'),
]
for row in rows:
    cells=t.add_row().cells
    for i,v in enumerate(row): cells[i].text=v
P('')
P('Tip hash agreement verified across sealer, geth, besu and xone at block 7036 (0x079d53fbcb7b...).',italic=True)

# ---------- 2 ----------
H('2. Lab Configuration')
KV('Harness','/home/aryan/netlab-work/ItWorksinMyLocal-master')
KV('Chain ID','20118')
KV('Genesis','genesis/genesis.json - period 1, epoch 900, gap 450, switchBlock 900, SwitchEpoch 1, minePeriod 1')
KV('Sealers','nodes 1-4, legacy XDC v2.7.1, P2P 30303-30306, RPC 8545-8548')
KV('Followers','geth 8549, besu 9945, nethermind 10045, reth 10145, xone 10245')
KV('Switch rule','docs/lab/DESIGN.md:150 - SwitchEpoch must equal switchBlock / 900')

# ---------- 3 ----------
H('3. Issue Register')

H('3.1 Chain-wide freeze at the v1 to v2 switch - RESOLVED',2)
P('Symptom',bold=True)
P('All nodes halted immediately after the v2 switch block. The dominant log signature was a QC hash conflict:')
CODE('[verifyQC] parent hash and QC hash does not match  blockNum=2701  QCNumber=2700   (x816)\n'
     'SyncInfo verification failed due to QC  blockNum=2700')
P('Root cause',bold=True)
P('The genesis carried SwitchEpoch = 0 while switchBlock was 2700. v2 epoch resolution therefore produced a '
  'different QC hash on each node, so the nodes partitioned on the switch block itself. This was initially '
  'misdiagnosed as a missing block or absent snapshot; the QC-hash arithmetic was the actual fault.')
P('Resolution',bold=True)
P('Set SwitchEpoch to switchBlock / 900 per the documented rule, then moved the profile to the lab default '
  '(switchBlock 900, SwitchEpoch 1, period 1) so the switch was reachable inside the test window. QC hash '
  'mismatches fell to zero and the chain crossed block 900 into v2.')

H('3.2 join.sh silently ignores MODERN_GETH_BIN - RESOLVED (workaround)',2)
P('join.sh --client geth ignores $MODERN_GETH_BIN and launches the harness copy at '
  'bin/geth/Linux-x86_64/geth (commit f39bb076) instead of the mentor build under test (ee932999). Only '
  'run.sh --mixed honours the variable. Any geth result obtained through join.sh is therefore invalid. '
  'All geth testing was performed via run.sh --mixed with MODERN_GETH_BIN exported explicitly.')

H('3.3 Modern geth wedged at block 63 - RESOLVED',2)
P('Symptom',bold=True)
P('Geth stopped at block 63 with five peers. eth_syncing returned false, the log showed 340 occurrences of '
  '"unknown ancestor" and repeated "snapshot walk-back failed (parents mismatch AND chain miss)" at '
  'walkNumber 63, 64, 65, 66, 67, 68.')
P('Misleading lead',bold=True)
P('The node emitted "[initial] V2 gap header 450 not in chain DB (cold snapshot?)" 95 times, which strongly '
  'implicated the v2 snapshot initialiser at consensus/XDPoS/engines/engine_v2/engine.go:403-442. That code '
  'path was inspected in detail and found to be correct: it defers initialisation only when '
  'currentHead >= switchBlock, and the error is a downstream symptom, not the cause. No consensus code was changed.')
P('Actual root cause',bold=True)
P('Geth held an orphaned fork. The genesis hash was identical on every node, but block 63 differed:')
CODE('sealer / besu / nethermind / reth   block 63 = 0x5044e77919f6\n'
     'geth                               block 63 = 0xfb06570de0c0   <-- orphan\n'
     'genesis (all nodes)                            = 0x678c2b44efd8   (identical)')
P('All five base nodes had been started together on the same genesis, so geth had built block 63 on a branch '
  'that lost the reorg and could not reorganise back. It believed itself synced, so it stopped requesting blocks.')
P('Resolution',bold=True)
P('Stopped geth by exact PID, preserved the orphaned chaindata, moved the stale triedb and transactions.rlp '
  'aside, re-initialised from genesis and relaunched with the byte-identical original 39-token command line.')
P('Verification',bold=True)
B('Block 63 now matches the canonical hash 0x5044e77919f6 - divergence eliminated.')
B('Hash match against the sealer at blocks 100, 450, 900, 1350, 2000 and 2500.')
B('Tip hash identical to sealer, besu and reth; head tracking the chain continuously.')
B('Zero ERROR / FATAL / BAD BLOCK lines for the session.')

H('3.4 xone wedged at block 2250 - RESOLVED',2)
P('Symptom',bold=True)
P('xone halted at block 2249 and never imported further, repeating 94 times:')
CODE('[verifyQC] Gap number mismatch   expected=1350  got=450\n'
     '[verifyHeader] fail to verify QC  QCNumber=2250  QCsigLength=3\n'
     '[verifyHeader] Invalid blocker proposer, not its turn  curIndex=1\n'
     '[xdcSyncer] InsertChain failed   from=2250  attempted=128  inserted=0')
P('Analysis',bold=True)
P('1350 - 450 = 900, exactly one epoch too high. This is the false-mismatch pathology already documented in '
  'the reference client at consensus/XDPoS/engines/engine_v2/utils.go:280-298, where a QC is verified while '
  'the parent chain is not yet resolvable, causing the computed gap to land one epoch high. The reference '
  'client mitigates this with an authoritative cross-check that accepts the QC when its gap indexes a '
  'snapshot matching the already-verified signer set (utils.go:299-313). xone has no such mitigation.')
P('Actual root cause',bold=True)
P('Not a code fault but a stale on-disk validator snapshot. Block 2250 satisfies 2250 mod 900 = 450, i.e. an '
  'epoch-boundary gap block, which is precisely where a cached snapshot keyed by epoch produces a false result. '
  'docs/lab/SCENARIOS.md:40 warns that XDPoS ports are "prone to caching validator snapshots keyed by epoch and '
  'not invalidating on rebuilt state". A fresh datadir cleared it.')
P('Resolution and verification',bold=True)
B('Datadir moved aside, node relaunched with the identical 32-token command line.')
B('"Gap number mismatch" occurrences after restart: 0. "InsertChain failed": 0.')
B('Head 7041 against sealer range 7036-7038 - tracking live.')

H('3.5 nethermind cannot validate block 1796 - UNRESOLVED',2)
P('Symptom',bold=True)
P('Nethermind imports to block 1795 and stops permanently, rejecting block 1796:')
CODE('Nethermind.Blockchain.InvalidBlockException: InvalidStateRoot:\n'
     '  State root in header does not match.\n'
     '  Expected 0x388948882602e1814eba177aa0df9a4a748aaf90a105b4cf097676618f6daf35\n'
     '  Got      0x897abe2eb35722d6a39ad922a2556118765f2f3961e48787ff\n'
     '  Number 1796   Parent 0x5716c7229b1b...   Hash 0xcf0beabe0e20...')
P('Root cause',bold=True)
P('The computed root 0x897abe2eb357... is exactly the state root of block 1795. Nethermind never applies the '
  'state transition of block 1796 at all.')
P('That transition is itself unusual. Across blocks 1200-1900 the canonical state root changes on a strict '
  'every-15-blocks schedule (1771, 1786, 1801, 1816, 1831...). Block 1796 is a one-off extra state change '
  'inserted between two regular ones:')
CODE('state-root change points: ..., 1771, 1786, 1796, 1801, 1816, 1831\n'
     'intervals:              15 x39, then 10, then 5, then 15, 15, 15 ...')
P('The write is a contract storage change, not a reward: no balance moved for any of the four sealers or the '
  'foundation wallet across 1795 to 1796. The block carries no transactions (gasUsed 0) and an empty penalties '
  'list, and the masternode set is unchanged at four members. Eight clients accept the block and agree on its '
  'root; nethermind alone does not reproduce the write.')
P('Ruled out',bold=True)
B('Configuration: the generated chainspec xdc-custom-20118.json matches genesis exactly (reward 5000, '
  'rewardCheckpoint 900, epoch 900, gap 450, switchBlock 900, switchEpoch 1).')
B('Sync mode: Sync.FastSync and Sync.SnapSync are both False, so nethermind already executes every block. '
  'Enabling SnapSync explicitly was also tried; it degraded to Full at pivot 0, then pivot 301 and DbLoad at '
  'pivot 1261, never obtaining a pivot beyond 1796, and failed identically.')
B('Local corruption: reproduced byte-for-byte on a fresh datadir - same block number, same block hash, same roots.')
B('Validation bypass: the binary exposes no option to skip or soften state-root validation.')
P('Why it cannot be fixed here',bold=True)
P('publish-bins.sh records that nethermind is sourced from XDCIndia/xdc-nethermind-private and that the '
  'shipped build is 253 days behind upstream, which is consistent with a missing fix. However that repository '
  'returns "Repository not found" over the network (it is private and no credentials are available), and the '
  '.NET SDK is not installed, so the XdcBlockProcessor state transition cannot be patched or rebuilt. Docker '
  'is present but there is no source to build. Rebuilding the chain instead was rejected: the cause of the '
  'off-schedule write is not established, the event is a runtime consensus occurrence rather than a '
  'configuration error, and a rebuild would reset eight healthy nodes while almost certainly recurring.')

H('3.6 Misleading progress logging on nethermind - NOTED',2)
P('Nethermind continuously logged "Discovered new block N" and "Downloaded 1,795 / N (48%)" with a rising '
  'denominator, which reads as healthy progress. In reality the downloaded count was frozen at 1,795 and the '
  'node executed nothing: Imported = 0, Committing = 0, with 1121 ExceptionCaught events. Progress bars in this '
  'client are not a reliable liveness signal; head height and import counters must be checked directly.')

H('3.7 besu and reth - NO ISSUES',2)
P('Both joined on the first attempt and tracked the chain head throughout, with no reconfiguration required. '
  'Reth runs a few blocks behind the sealers but converges continuously and never diverged.')

# ---------- 4 ----------
H('4. Diagnostic Notes Worth Carrying Forward')
P('Cross-client hash comparison is the decisive technique',bold=True)
P('Comparing eth_getBlockByNumber(N).hash at fixed heights across every client immediately separated the three '
  'failure classes. Geth shared the genesis hash but differed at block 63, proving an orphaned fork rather '
  'than a consensus bug. Xone and nethermind matched at every checked height yet still failed later, correctly '
  'ruling out a fork and pointing at per-block validation logic.')
P('Distinguish corrupt state from deterministic computation',bold=True)
P('This one distinction decided which fixes were worth attempting. Geth (wrong local state) and xone (wrong '
  'cached snapshot) were both cured by wiping the datadir. Nethermind (wrong computation) reproduced exactly, '
  'which proved that no amount of local state resetting could help and saved an expensive dead end.')
P('Avoid broad pkill patterns',bold=True)
P('Patterns such as "pkill -f run.sh" or "pkill -f besu" matched the diagnostic shell\'s own command line and '
  'killed the session, causing command timeouts. All process management was done with exact PIDs.')
P('Infer a chain invariant before trusting one client',bold=True)
P('The 15-block state-change cadence was derived by scanning the canonical chain with a healthy client and '
  'confirmed identically across geth, besu, reth and the sealers. That is what made block 1796 provably '
  'anomalous rather than merely disputed.')

# ---------- 5 ----------
H('5. Residual Findings and Recommendations')
P('Block 1796 is a chain-level anomaly',bold=True)
P('The off-schedule contract storage write is emitted by the sealing side and accepted by eight clients, so it '
  'is not a nethermind-only artefact. It is worth investigating in the reference client, particularly around '
  'epoch-boundary behaviour with only four masternodes. The most suspicious related observation is that '
  'genesis config.v2.allConfigs contains an entry for epoch "0" only, while SwitchEpoch is 1 - clients needing '
  'an epoch 1 or 2 entry must fall back, and the fallback path is not covered by the lab default profile.')
P('Nethermind needs a newer upstream build',bold=True)
P('The only real fix is a build from XDCIndia/xdc-nethermind-private newer than the pinned commit, or an '
  'upstream patch to XdcBlockProcessor.ValidateProcessedBlock. Until then it cannot follow this chain past 1796.')
P('Re-run the unreachable switch profile',bold=True)
P('The original switchBlock 2700 / SwitchEpoch 3 profile was never revalidated after the SwitchEpoch repair; '
  'only the 900 / 1 profile has been exercised across the switch.')
P('Housekeeping',bold=True)
P('Diagnostic copies retained from this session occupy roughly 3.5 GB (an orphaned geth chaindata of 672 MB '
  'and the pre-fix xone and nethermind datadirs) against 9.9 GB free. They can be deleted once the findings '
  'are accepted. The formal submission files were deliberately left untouched.')

d.save('/home/aryan/xdc-xdpos-debugging-exercise/CLIENT-SETUP-ISSUES.docx')
print("saved")
