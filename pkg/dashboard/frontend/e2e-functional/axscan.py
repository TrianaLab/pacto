# ax-names: every pacto_* tool and `pacto <cmd>` literal the dashboard shows is a registered tool or command (AX parity audit 2026-11-27, s.3e).
import re,sys,os,json
def _src():  # the page source: SRC (a file, or a directory read as one text), F kept as an alias
  p=os.environ.get('SRC') or os.environ.get('F')
  if not p: sys.exit('SRC is not set (see env.mjs)')
  if not os.path.isdir(p): return open(p).read()
  return '\n'.join(open(os.path.join(r,n)).read() for r,_,fs in sorted(os.walk(p)) for n in sorted(fs))
s=_src()
# Allowlist DERIVED from the audits: every pacto_* named in AX parity audit s.5-6 or the kind-baseline audit, plus the planned
# tools the audit's s.3e confirms (each must still appear in a plan or on main), minus every name the s.3e table and A1 retire.
# The audits live outside the repository: PLANS=<dir> derives the allowlist again (WRITE=1 refreshes ax-allow.json);
# without PLANS the job reads the committed snapshot ax-allow.json.
import glob
ALLOW=os.path.join(os.path.dirname(os.path.abspath(__file__)),'ax-allow.json')
PLANS=os.environ.get('PLANS')
if PLANS:
 PLANS=PLANS.rstrip('/')+'/'
 AUD=open(PLANS+'2026-11-27-ax-parity-audit.md').read(); KIND=open(PLANS+'2026-11-27-kind-baseline-audit.md').read()
 E3=AUD[AUD.index('### (e) Tool count'):AUD.index('### (f)')]
 BAN={'pacto_platform_blocks','pacto_create','pacto_declare'}|{t for line in E3.split('\n') if line.startswith('| `pacto_') for t in re.findall(r'pacto_[a-z_]+',line.split('|')[1])}
 PLANNED=set('''pacto_fleet_search pacto_fleet_get pacto_fleet_graph pacto_fleet_status pacto_fleet_explain pacto_fleet_map pacto_fleet_attention pacto_fleet_clusters pacto_fleet_audit
 pacto_delivery_inbox pacto_delivery_environments pacto_delivery_status pacto_delivery_get pacto_delivery_operation_plan pacto_delivery_operation_propose pacto_delivery_history pacto_delivery_published pacto_delivery_explain pacto_delivery_autonomy
 pacto_block_list pacto_block_get pacto_block_plan pacto_block_publish pacto_block_test pacto_block_check pacto_impact pacto_stats pacto_check pacto_edit pacto_schema'''.split())
 ALLPLANS=''.join(open(f).read() for f in glob.glob(PLANS+'*.md'))
 stale=[t for t in PLANNED if t not in ALLPLANS]
 assert not stale, f'planned tools no plan names any more: {stale}'
 TOOLS=(set(re.findall(r'pacto_[a-z_]+',AUD[AUD.index('## 5. Proposed amendment'):]+KIND))|PLANNED)-BAN
 if os.environ.get('WRITE'):
  a=json.load(open(ALLOW)) if os.path.exists(ALLOW) else {}; a.update(tools=sorted(TOOLS)); open(ALLOW,'w').write(json.dumps(a,indent=1,sort_keys=True)+'\n')
else:
 TOOLS=set(json.load(open(ALLOW))['tools'])
CLI={'block':{'list','get','plan','publish','test','check'},'fleet':{'search','get','graph','status','explain','map','attention','clusters','audit','affected'},'delivery':{'inbox','environments','status','get','history','published','explain','autonomy','operation'},'impact':None,'stats':None,'check':None,'edit':None,'schema':None,'init':None,'export':{'helm'},'ci':None}  # ci: pacto ci and pacto ci scan, the CI-side SBOM and scan (AX parity A12, #639)  # export: helm only (maintainer 2026-11-28, AX parity ST9)
PROSE={'bundle','oci','itself','installation'}
bad=[]
for m in re.finditer(r'pacto_[a-z_]+',s):
  t=m.group(0).rstrip('_')
  if t+'_' == m.group(0) and s[m.end():m.end()+1]=='*': continue  # a family reference: pacto_block_*
  if re.search(r'resource "[\w-]+" "$', s[max(0,m.start()-80):m.start()]): continue  # a Terraform resource label in an IAM snippet, not a tool
  if t not in TOOLS: bad.append((s.count('\n',0,m.start())+1,t,s[max(0,m.start()-80):m.end()+40].replace('\n',' ')))
for m in re.finditer(r'\bpacto ([a-z][a-z-]*)(?: ([a-z][a-z-]*))?',s):
  a,b=m.group(1),m.group(2)
  if a in PROSE: continue
  if b is None and s[m.end():m.end()+2] in (' …',): continue  # a family reference: pacto block …
  if a not in CLI: bad.append((s.count('\n',0,m.start())+1,m.group(0),s[max(0,m.start()-80):m.end()+40].replace('\n',' '))); continue
  if CLI[a] is not None and b not in CLI[a]: bad.append((s.count('\n',0,m.start())+1,m.group(0),s[max(0,m.start()-80):m.end()+40].replace('\n',' ')))
for b in bad: print('FAIL', b[0],'|',b[1],'|',b[2][:220])
# agents operate through Pacto: kubectl only where it is labelled break-glass (or a person's one-time install step)
for m in re.finditer(r'kubectl', s):
  ctx=s[max(0,m.start()-260):m.end()+200]
  if not re.search(r'break-glass|install:\s*\[\[|generic:\s*\[\[|static key|NOPLAN|changes made around Pacto|no kubectl|never use kubectl', ctx): bad.append((s.count('\n',0,m.start())+1,'kubectl outside break-glass',ctx.replace('\n',' ')[200:380]))
for b2 in bad[len(bad)-sum(1 for x in bad if x[1]=='kubectl outside break-glass'):]: print('FAIL', b2[0], '|', b2[1], '|', b2[2][:160])
print('ax-names: ALL PASS' if not bad else f'AX-NAMES FAILS {len(bad)}')
sys.exit(1 if bad else 0)
