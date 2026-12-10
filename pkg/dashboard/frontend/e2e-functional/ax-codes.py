# ax-codes: every refusal code shown in the mockup is in the audit's canonical list (A3 fold table applied).
import re,sys,os,json
# The canonical list and the fold table come from two audits kept outside the repository. PLANS=<dir> derives them again
# (and WRITE=1 refreshes ax-allow.json); without PLANS the job reads the committed snapshot ax-allow.json.
ALLOW=os.path.join(os.path.dirname(os.path.abspath(__file__)),'ax-allow.json')
def _src():  # the page source: SRC (a file, or a directory read as one text), F kept as an alias
  p=os.environ.get('SRC') or os.environ.get('F')
  if not p: sys.exit('SRC is not set (see env.mjs)')
  if not os.path.isdir(p): return open(p).read()
  return '\n'.join(open(os.path.join(r,n)).read() for r,_,fs in sorted(os.walk(p)) for n in sorted(fs))
PLANS=os.environ.get('PLANS')
if PLANS:
 d=open(os.path.join(PLANS,'2026-11-27-ax-parity-audit.md')).read()
 allc=set(re.findall(r"`([A-Z][A-Za-z0-9]+)`", d)); i=d.index('| Mockup code | Canonical code |'); j=d.index('> `TestEveryMockupCodeIsCatalogued`'); left=set(); right=set()
 for line in d[i:j].split('\n')[2:]:
   c=line.split('|')
   if len(c)>=3: left|=set(re.findall(r"`([A-Z]\w+)`",c[1])); right|=set(re.findall(r"`([A-Z]\w+)`",c[2]))
 k=open(os.path.join(PLANS,'2026-11-27-kind-baseline-audit.md')).read()
 CANON=(allc-left)|right|(set(re.findall(r"`([A-Z][A-Za-z0-9]+)`", k))-left)  # kind-baseline codes (EnvironmentInUse, SettingNeedsPerson...) are canonical too
 FOLD={c:r.strip() for line in d[i:j].split('\n')[2:] if len(line.split('|'))>=3 for (l,r) in [line.split('|')[1:3]] for c in re.findall(r"`([A-Z]\w+)`",l)}
 if os.environ.get('WRITE'):
  a=json.load(open(ALLOW)) if os.path.exists(ALLOW) else {}; a.update(codes=sorted(CANON),fold=FOLD); open(ALLOW,'w').write(json.dumps(a,indent=1,sort_keys=True)+'\n')
else:
 a=json.load(open(ALLOW)); CANON=set(a['codes']); FOLD=a['fold']
SUF=r"(?:Invalid|InUse|NotFound|Unknown|Duplicate|Overlap|Cycle|Exceeded|NotAccepted|NotPublished|SchemaOpen|Missing|Mismatch|NotAllowed|Required|Conflict|NotLabeled|NotInstalled|Unreachable|Failed|Syntax|WithoutProducer|WithoutReadiness|WithoutLogin|NotInProducer|NoDiff|NoTeams|TooShort|Incomplete|NotLinear|SelfUpstream|OutOfRange|WouldChangeWorkload|Taken|NotDeclared|NotOffered|NeedsPerson|Unverified|NotTrusted|NotReviewable|MayNotApprove|Sensitive|Denied|NotOwned|Privileged|Stale|NotTunable)"  # suffixes of every code the two audits name (kind-baseline added Denied, NotOwned, Privileged, Stale, NotTunable)
s=_src()
found={}
for m in re.finditer(r"\b([A-Z][A-Za-z0-9]*"+SUF+r")\b", s):
  c=m.group(1)
  if re.match(r"^Test[A-Z]",c): continue
  found.setdefault(c,0); found[c]+=1
bad={c:n for c,n in found.items() if c not in CANON}
for c,n in sorted(bad.items()): print('NOT CANONICAL', c, n, '-> fold to', FOLD.get(c,''))
print(f"ax-codes: ALL PASS ({len(found)} codes, all canonical)" if not bad else f"AX-CODES FAILS {len(bad)}")
sys.exit(1 if bad else 0)
