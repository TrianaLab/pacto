// Asymmetry report (#600 M12b). For each parity route the crawler checked, it diffs the baseline's controls
// (controls-baseline.json) with the page's (the crawler's .out/crawl-real-*.json) and lists:
//   missing  a control the baseline has that the page lacks
//   copy     a missing control paired with a real control of the same kind whose label differs (different copy)
//   effect   a control both have whose effect differs: navigates vs acts in place, downloads, disabled, does nothing,
//            a field the baseline edits or that suggests there and does not on the page
//   extra    a control the page has that the baseline does not
// Widths are folded: an item is "<route> <type> <key>" with the widths it was seen at. Every item must be covered by
// an entry of known-defects.yaml `asymmetry:`, a regex over that line naming either a DEFECTS.md row (defect: D-nn)
// or a use case whose journeys assert the control (spec: UC-...). An item with neither fails the run.
// Usage (from pkg/dashboard/frontend, after crawl.mjs): node e2e-functional/asym.mjs
// Output: e2e-functional/.out/asymmetry.txt (every item and what covers it) and a summary per route.
import fs from 'fs';
import path from 'path';
import { fileURLToPath } from 'url';
import { CHECK_KINDS } from './check-kinds.mjs';
import * as yaml from 'js-yaml';
import { dropNotInChart } from './chart-scope.mjs';
import { UNREACHABLE } from './overlay.mjs';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const OUTD = path.join(HERE, '.out');
const MOCK = JSON.parse(fs.readFileSync(path.join(HERE, 'controls-baseline.json'), 'utf8'));
const KD = yaml.load(fs.readFileSync(path.join(HERE, 'known-defects.yaml'), 'utf8')) || {};
const COVER = KD.asymmetry || [];
const DEF = new Set([...fs.readFileSync(path.join(HERE, 'DEFECTS.md'), 'utf8').matchAll(/^\| (D-[\d.]+[a-z]?) \|/gm)].map((m) => m[1]));
const UCS = new Set(yaml.load(fs.readFileSync(path.join(HERE, 'use-cases.yaml'), 'utf8')).usecases.map((u) => u.id));
const files = fs.existsSync(OUTD) ? fs.readdirSync(OUTD).filter((f) => /^crawl-real-.*\.json$/.test(f)) : [];
if (!files.length) { console.log('asym: no real crawl output in e2e-functional/.out (run crawl.mjs first)'); process.exit(1); }
const REAL = {};
for (const f of files) for (const x of JSON.parse(fs.readFileSync(path.join(OUTD, f), 'utf8')).results || []) {
  if (CHECK_KINDS.has(x.kind)) continue;
  // a Needs-you row's link reads the server's question or evidence (its title): the fleet's data,
  // whose counts and versions fold them into <data rows>
  const key = /a\.nu-t$/.test(x.sel || '') ? x.key.replace(/^link:/, 'link:# ') : x.key;
  // an entity page's Audit log draws the Chain only when the newest object about it was published or imported (the
  // baseline's audSection rule, the build's AuditSection): the demo's newest object about a service is its publish, the baseline's
  // fleet's is not, so its blocks are the fleet's data where the baseline's route draws no Chain at all (D-103)
  // ponytail: presence-only, the Chain's own controls are compared on the routes whose baseline draws one (cluster, source)
  // The Audit log's own Chain view (audit*) is no entity page, and a ghost (a referrer whose subject the read lacks) is
  // drawn by both whatever block is newest, so neither is skipped
  if (!/^audit/.test(x.route) && !/\bch-ghost\b/.test(x.sel || '') && /\bbutton\.ch-(blk|ref)\b/.test(x.sel || '') && !Object.keys(MOCK[`${x.route}@${x.vp}`] || {}).some((k) => /^button:[^>]*@[^>]*(published|imported) · /.test(k))) continue;
  // a control under an overlay the route opens is not one the page draws for a person (overlay.mjs): one the baseline does
  // not list is no extra (one it lists is still compared, as its effect)
  if (x.err && UNREACHABLE.test(x.err) && !/vanished before/.test(x.err) && !MOCK[`${x.route}@${x.vp}`]?.[key]) continue;
  ((REAL[`${x.route}@${x.vp}`] ||= {})[key] = { kind: x.kind, label: x.label, eff: x.err ? (/vanished before it was exercised/.test(x.err) ? 'unexercised' : 'error') : x.eff || 'none', editable: x.editable, suggest: x.suggest > 0, opens: x.opens, envs: x.envs });
}
// Controls whose label is the fleet's data cannot be matched one by one between the baseline's fleet and the demo's, so
// each route folds them into one class per kind, compared by presence:
//   <data rows>       links labelled by entity names, versions or counts (a row of a list, a node of a figure), and
//                     buttons labelled by a digest or a bare name
//   <agent prompts>   every "Ask an agent" button and its editable prompt text (the prompt names the fleet's data)
//   <problem marks>   the ▲ ? ✕ ✓ marks and their explanation text
// ponytail: presence-only for these classes; compare counts if a route ever loses half its rows silently
//   environment and ladder names, in the ladder controls ("Gate into edge: waves", "Move dev later", "Open the web
//                     ladder", a bare "staging" chip), become <env>: the baseline's ladders are not the demo's
const ENV = /\b(dev|development|test|qa|staging|stage|preview|prod|production|edge|audit|perf|data|web|regulated|temporary|everything else|prod-[a-z]+|eu-prod|us-west)\b/g;
const LADDER = /^(Gate into|Move|Take|Why|Remove|Open the|Open [a-z0-9-]+ on the Delivery map|Open \* on the Delivery map|More for|Add an environment to|Delete ladder|Find a target or environment in|Temporary|Ask an agent)/;
// a ladder named by its stations ("test → prod") or a ladder's way into an environment ("web: from dev") is <env> too
const CHAIN = /^[a-z0-9*-]+( → [a-z0-9*/-]+)*(: from [a-z0-9*/-]+)?$/;
const envs = (seg) => { const k = seg.split(':')[0], l = seg.slice(k.length + 1); if (LADDER.test(l) || (k === 'link' && CHAIN.test(l) && / → |: from /.test(l)) || /^[a-z-]+(#.*)?$/.test(l.replace(ENV, '<env>').replace(/<env>/g, 'x'))) return k + ':' + l.replace(ENV, '<env>').replace(/\*/g, '<env>').replace(/(<env>)(, <env>|→ <env>| → <env>)+/g, '$1'); return seg; };
// "N change(s) · N target(s)" (the narrow layout's environment rows), "the N consumer(s)", "N parameter(s)" and a contract's
// "N interface(s) · N operation(s)" count the fleet's data: the
// plural follows the count
// a date names the fleet's clock: the baseline's "Oct 15 – Nov 14", the demo's own month (the crawler already folds its day)
// a readiness gate names the minimum of its Stages, one or a range over them ("readiness
// 80–90"): the fleet's data
// a Build map station counts its offerings and ladders ("1 offering · 2 ladders"); on a narrow screen it names its
// ladders instead, the fleet's ("test → prod, edge-cluster/staging → prod"): <ladders>. Its ✕ refusal mark follows the
// last plan of the draft, the fleet's state, never a control of its own
// a list of names the crawler took for the fleet's data ("apply to eu-prod and us-west", the demo's one "apply to prod-eu")
// is one name: how many clusters a placement spans is the fleet's data
// a folded gate chip on a Delivery step adds ", N changes waiting" only when changes wait at that step (MetroCore's fold,
// as the baseline's): whether any wait is the fleet's state, so the chip is one control with or without it
// Done today adds ", newest N" only when the day holds more than the list shows (TodoRail): how busy the day is, the
// fleet's data, so the summary is one control with or without it
// a digest (sha256:<hex>, cut or whole) reads sha# then its hex once the crawler folds digits: a value on both sides, never letters
const counts = (k) => k.replace(/sha#[0-9a-f#]*…?/g, '*').replace(/^(button:Done today #),? newest #$/, '$1').replace(/^button:Audit log(# events? )?about /, 'button:Audit log about ').replace(/\b(toggle|text):[a-z0-9*-]+ \(control plane\)/, '$1:<hub> (control plane)').replace(/select:(\S+) on \S+ binds to/, 'select:$1 on <cluster> binds to').replace(/(button:Why is \S+) \([^)]*\) here\?/g, '$1 here?').replace(/^(button:# gates into [^,>]+), # changes? waiting$/, '$1').replace(/\*(, \*)* and \*/g, '*').replace(/readiness #–#/g, 'readiness #').replace(/# (change|target|consumer|parameter|interface|operation|offering|ladder)s\b/g, "# $1").replace(/(# offering · )(?!# ladder\b).+$/, '$1<ladders>').replace(/(# offering · # ladder)✕ refusal$/, '$1').replace(/\b(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec) #/g, '<month> #');
// A Build palette tile is named by its block's data. A gate tile's title is its gate's rule in words (gateWords): the
// template is product copy, the gates and their parameters (pci:3, team:payments, Mon–Fri) are the fleet's. An offering
// tile's title is what runs behind the offering, its source (the starter catalog's producers, an XRD, its providers);
// a gate marker on the map names its ladder, the gates on its step and what they would hold. Each folds into one class
// per route, compared by presence like <data rows>.
const GATE_RULE = /^(Moves in # waves of |At least # of the error budget remains|Contracts entering the |No breaking change for |# approvals? from |A person approves|A signed verdict from |Only [A-Z][a-z]{2}|Not on |Waves of |What runs matches the contract|No confirmed |Readiness # or more|Judged over |The Stage's own verify)/;
const CAT_SRC = [...fs.readFileSync(path.join(HERE, '../src/app/data/api/arrives.ts'), 'utf8').match(/export const STARTER_SRC[^}]+\}/)[0].matchAll(/: '((?:[^'\\]|\\.)*)'/g)].map((m) => m[1].replace(/\\'/g, "'").replace(/\d[\d.,:%]*/g, '#').replace(/\b[a-z0-9]+(?:[-.@/][a-z0-9]+)+\b/gi, '*').slice(0, 48)).filter((v) => /[A-Za-z]{3}/.test(v));
// the starter catalog's offerings by name (an environment's Add… lists those it does not offer yet: the fleet's data)
const STARTERS = new Set([...fs.readFileSync(path.join(HERE, '../../../../catalog/starter/catalog.yaml'), 'utf8').matchAll(/\{name: ([a-z0-9-]+), kind: offering/g)].map((m) => m[1]));
const catTile = (l) => CAT_SRC.includes(l) || STARTERS.has(l) || /^(provided by |XRD |no provider declares )/.test(l);
// the CI node reads "CI publisher trust" (#600 M15l P12): the same node as the baseline's "CI"
const SRC_NODE = /^(Kubernetes cluster|Registry \(OCI\)|CI publisher trust|CI|Argo CD|Flux|Backstage|Crossplane|Terraform state|Cloud inventory|Pacto installation|Grafana|OpenCost)(?: · [^▲?✕✓]*)?[▲?✕✓]/;
// the isometric models' plain words (src/app/iso/geo.ts M): a model's button reads its word, the fleet's name and its state
const ISO_WORDS = [...fs.readFileSync(path.join(HERE, '../src/app/iso/geo.ts'), 'utf8').matchAll(/\['[^']+', '([^']+)', '(?:Block kinds|Offering families|Fleet entities|Delivery)'/g)].map((m) => m[1]);
// a word of the model's own text may be one the crawler folds as the fleet's data (the demo's team "platform" makes
// "drawn as a raised platform" read "drawn as a raised *"), so each of its words matches itself or *
const ISO_RES = ISO_WORDS.map((w) => [w, new RegExp('^' + w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/[a-z]{3,}/g, (m) => `(?:${m}|\\*)`) + ' ')]);
const isoModel = (l) => ISO_RES.some(([w, re]) => re.test(l) && (/[(:]/.test(w) || /[,*#]/.test(l)));
const fold = (key0) => {
  const key = counts(key0.split(' > ').map(envs).join(' > '));
  const top = key.split(' > ')[0], k = top.split(':')[0], l = top.slice(k.length + 1);
  // a federated installation's node reads its name, its state mark and the words "read-only, federated": the baseline's name
  // folds to *, the demo's retail stays a word, so one class for the node
  if (k === 'button' && !key.includes(' > ') && /^[a-z0-9*-]+[✓?▲✕]\*, federated$/.test(l)) return 'button:<installation>, federated';
  if (ENV_MAP && k === 'button' && (l === '*' || l === 'Why *?')) return key.replace(/^button:(Why )?\*/, 'button:$1<env>');
  if (k === 'button' && /^Ask an agent$/.test(l)) return 'button:<agent prompts>';
  // an isometric stage's model, rung, gate step or cluster chip names the fleet's data with its kind and state (#600 M15e:
  // "Service *, Needs attention", "Environment *, now: Select to open this Stage", "Gate check +#"): a node of a figure,
  // as the 2D figure's links it stands in for, so a row of the fleet's data
  if (k === 'button' && !key.includes(' > ') && (isoModel(l) || /, (OK|Needs attention|Unknown|Breaking)$/.test(l) || /^(Environment \S+(, (reached|now|ahead))?(: |$)|(Next gate|Gate) |# more clusters in )/.test(l))) return 'link:<data rows>';
  // the map toolbar's #only-problems reads "Only problems" on both; the baseline's page links an address with problems= in it,
  // so the crawler took the word for an entity name and recorded "Only *": product copy, never a row of the fleet
  if (k === 'button' && !key.includes(' > ') && l === 'Only *') return 'button:Only problems';
  // the control plane's node names the fleet's hub: the baseline's hub, the demo's production (names.mjs maps the hub by id)
  if (k === 'button' && !key.includes(' > ') && /^[a-z][a-z0-9-]*control plane(# managed · # observed)?$/.test(l)) return 'button:<hub>' + l.replace(/^[a-z][a-z0-9-]*/, '');
  // a Data sources map node reads its kind, then the state, counts and age of what it read: the fleet's data, so one
  // control per kind ("Argo CD · 2✕Refused: ApplierOverlap▲1 connected" on the baseline, "Argo CD✓1 connected" here)
  { const m = k === 'button' && !key.includes(' > ') && l.match(SRC_NODE); if (m) return 'button:<source> ' + m[1].replace(/^CI publisher trust$/, 'CI'); }
  if (k === 'button' && /^[▲?✕✓]/.test(l)) return 'button:<problem marks>';
  // an offering chip's × names the offering and where it is available or bundled (an environment, a golden path): the
  // fleet's offerings, one class with the dialog it opens
  if (k === 'button' && /^Remove (?!this )[a-z0-9*<>#-]+ from [a-z0-9*<>#/-]+$/.test(l)) return 'button:Remove <offering> from <block>';
  if (k === 'button' && !key.includes(' > ') && GATE_RULE.test(l)) return 'button:<gate rules>';
  // a block's published version row names its version, its date, signer and
  // digest: the fleet's data, one class per route (a settings document's rows stay named: UC-SETTINGS lists them); a block
  // the page links nowhere keeps its name unmasked, so the name may be any block's
  // (the date reads in the reader's zone: GMT+1 where the baseline was recorded, UTC on CI, so the zone is never the key)
  if (k === 'button' && !key.includes(' > ') && /^(\*|[a-z][a-z0-9-]*)@(?!settings-)[a-z*.-]*#published · /.test(l)) return 'button:<published versions>';
  if (k === 'button' && !key.includes(' > ') && catTile(l)) return 'button:<catalog tiles>';
  // a chip linking an offering by its catalog name is a row of the fleet's offerings
  if (k === 'link' && !key.includes(' > ') && STARTERS.has(l)) return 'link:<data rows>';
  // (its ladder is one name or a chain of stations, and it lists gates or what they hold: a template's "a database and an
  // optional cache: # slots" and a version picker's "*: pick * for *" are copy, never a marker)
  if (k === 'button' && !key.includes(' > ') && /^[a-z*][a-z0-9*-]*( → [a-z0-9*/-]+)*: [*a-z0-9#, -]+( · w[a-z #]*)?$/.test(l) && /,| · w|→/.test(l)) return 'button:<gate markers>';
  // a pull reference is the fleet's data too: cut at 60 then 48 characters, its digest shows a few hex letters or none
  // depending on the length of the repository, so one class on both sides (before <data rows>, which those letters hit)
  if (k === 'button' && !key.includes(' > ') && /^Copy oci:\/\//.test(l)) return 'button:Copy oci://*';
  if (/^(button|link)$/.test(k) && /^[→⧗⏸●○◆]/.test(l)) return k + ':<data rows>';
  // a link that opens with a state mark and reads no sentence is a row of a list (a service card, a Stage chip): its name
  // is the fleet's data ("✓ 12 changes went through the gate" reads a sentence and stays itself)
  if (k === 'link' && /^[✓▲✕?]\S/.test(l) && !/\b[a-z]{3,} [a-z]{3,}\b/.test(l)) return 'link:<data rows>';
  // a chain ghost names the digest of the subject the filters hide, a few hex letters or none (before <data rows>)
  if (k === 'button' && /^subject hidden by the filters/.test(l)) return 'button:subject hidden by the filters';
  // a digest of digits only folds to sha#, with no hex letter left to say it is one
  if (/^(button|link)$/.test(k) && /agent:|@#|repo:|keyless|#[a-f]#|[a-f]#[a-f]|\bsha#|\*#[a-f]{2,}\b/.test(l)) return k + ':<data rows>';
  // a copied URL is the fleet's data: cut at 48 characters, its shape follows the length of the names in it
  if (k === 'button' && !key.includes(' > ') && /^Copy https?:\/\//.test(l)) return 'button:Copy https://*';
  // a README badge's Markdown names the host that serves it, the fleet's data like a copied URL: the baseline's
  // pacto.acme.io, the demo's own address; its alt text stays
  if (k === 'button' && !key.includes(' > ') && /^Copy \[!\[[^\]]*\]\(/.test(l)) return 'button:' + l.match(/^Copy \[!\[[^\]]*\]\(/)[0] + '*';
  if (key.includes(' > ')) return key;
  // a finding row names its code and environment, the fleet's findings: the baseline's CONFIG_KEY_UNKNOWN in staging, the
  // demo's INTERFACE_ABSENT in staging; a figure wraps a long code after an underscore, so its text may hold a space there
  if (k === 'link' && /^[A-Z][A-Z0-9]*(_ ?[A-Z0-9]+)+ in ?[a-z]/.test(l)) return 'link:<data rows>';
  const words = l.replace(/[*#]/g, ' ').replace(/\b[0-9a-f]{6,}\b/g, ' ').match(/[A-Za-z]{3,}/g) || [];
  // a Stage history link opens with the Stage's environment, the baseline's "Production", the demo's "prod"
  if (k === 'link' && /^\S+ Stage history: what ran when$/.test(l)) return 'link:<env> Stage history: what ran when';
  // the further Stage links name only the environment: the baseline's capitalised "Staging", the demo's "test" (already <env>)
  if (k === 'link' && /^(Staging|Production)$/.test(l)) return 'link:<env>';
  if (k === 'link' && /[*#]/.test(l)) return 'link:<data rows>';
  if (k === 'button' && /[*#]/.test(l) && words.length < 2) return 'button:<data rows>';
  return key;
};
const RANK = ['none', 'disabled', 'current', 'self', 'acts', 'value', 'nav', 'external', 'download'];
// a class folds a control and the controls of what it opens (a mark and its dialog's Close); on a tie the control itself
// stands for the class, so what it opens is compared
// keys in one order on both sides, so a tie picks the same control of a class on the baseline and the page
// what a real class opens is what any of its members opens (titles, buttons and headings together), so the baseline's
// member that stands for the class is matched whichever demo row the page's order puts first (the baseline's order of its
// fleet's rows is not the demo's)
const union = (a, b) => (!a ? b : !b ? a : { title: a.title, titles: [...new Set([...(a.titles || [a.title]), ...(b.titles || [b.title])])], buttons: [...new Set([...a.buttons, ...b.buttons])], headings: [...new Set([...a.headings, ...b.headings])] });
// on an environment map (each node has its "Why <env>?" button) a node named by a word the crawler took for the fleet's data
// ("*": the baseline's production, the demo's edge-cluster/staging, both linked elsewhere on the page) is an environment
// node like the others, one <env> class with them, never a row of a list
let ENV_MAP = false;
const merge = (d, all) => { ENV_MAP = Object.keys(d).some((k) => /^button:Why \S+\?$/.test(k)); const o = {}, op = {}; for (const [k, v] of Object.entries(d).sort(([x], [y]) => (x < y ? -1 : x > y ? 1 : 0))) { const f = fold(k); if (f === k) { o[k] = v; continue; } if (!k.includes(' > ')) op[f] = union(op[f], v.opens); const c = o[f], r = RANK.indexOf(cls(v.eff)), rc = c ? RANK.indexOf(cls(c.eff)) : -1, sub = k.includes(' > '); if (!c || r > rc || (r === rc && c.sub && !sub)) o[f] = { ...v, editable: undefined, suggest: undefined, sub }; } if (all) for (const f of Object.keys(op)) if (op[f] && o[f]) o[f].opens = op[f]; return o; };

// what a control does, in classes that differ in kind rather than in detail
const cls = (e) => /^disabled$/.test(e) ? 'disabled' : e === 'current' ? 'current' : e === 'self' ? 'self' : /^(none|error|fail-toast)$/.test(e) ? 'none' : /download/.test(e) ? 'download' : /popup|external/.test(e) ? 'external' : /nav/.test(e) ? 'nav' : e === 'value' ? 'value' : 'acts';
const sim = (a, b) => { const g = (s) => { const o = new Map(); for (let i = 0; i < s.length - 1; i++) { const k = s.slice(i, i + 2).toLowerCase(); o.set(k, (o.get(k) || 0) + 1); } return o; }; const A = g(a), B = g(b); let n = 0; for (const [k, v] of A) n += Math.min(v, B.get(k) || 0); return (2 * n) / Math.max(1, a.length - 1 + b.length - 1); };
const label = (k) => k.split(' > ').pop().replace(/^[a-z-]+:/, '');
// the same copy once the fleet's data is set aside: word by word, a * on either side is a word the crawler took for the
// fleet's data, a count's noun follows its count (# consumer, # consumers), and the shorter label may stop inside a word
// (labels are cut at 60 characters before the data words fold, then at 48)
// a label the crawler could have cut: long enough to reach the cut, or shortened by a name folded to * (a number folded
// to # loses a few characters at most, so a short label with no * was drawn whole and a shorter word in it is different
// copy: "Delete claim", "Delete claims")
const cutOk = (x) => x.length >= 40 || x.includes('*');
const sameCopy0 = (m, r) => { const a = m.trim().split(' '), b = r.trim().split(' '); if (b.length > a.length) return sameCopy0(r, m);
  const short = b.join(' ');
  const n = b.length - 1, cut = (x, y) => x !== y && y !== '*' && (x === '*' || (cutOk(short) && (x.startsWith(y) || y.startsWith(x)))); // only a cut label is shorter
  // a long label may also be cut at a word boundary
  if (b.length < a.length && !cut(a[n], b[n]) && !(a[n] === b[n] && cutOk(short) && m.length >= 20)) return false;
  return b.every((y, i) => { const x = a[i]; return x === y || x === '*' || y === '*' || (a[i - 1] === '#' && x.replace(/s$/, '') === y.replace(/s$/, '')) || (i === n && cut(x, y)); }); };
const kindOf = (k) => k.split(' > ').pop().split(':')[0];

// what a control opens names the fleet's data too (the baseline's billing and dev → staging, the demo's own services and
// test → prod): environment names and the words the crawler took for data (*) match any one word, on either side, and a
// long label matches without its last few characters (cut at 48 before a name was folded to *, so its folded length varies)
const VOCAB = /^(the|a|an|and|or|of|in|on|to|for|by|with|all|every|its|this|that|no|not|new|claim|claims|stage|stages|cluster|clusters|service|services|contract|contracts|offering|offerings|team|teams|owner|owners|environment|environments|revision|revisions|version|versions|change|changes|gate|gates|ladder|ladders|target|targets|domain|domains|person|people|agent|agents|path|paths|template|templates|source|sources|record|records|policy|operation|operations|consumer|consumers|provider|providers|registry|repository|plan|draft|drafts|request|requests|approval|approve|reject|publish|delete|retire|deprecate|rollback|restore|scale|pause|resume|open|close|copy|code|prompt)$/;
// the crawler folds a fleet name inside a dotted or slashed value before the value itself, so the same value folds to
// another shape by which of its parts some link names (the baseline's spiffe://*.*/*, its acme a publisher link; the
// demo's spiffe://*/*/sa/*, its payments a team link; the baseline's app.*.enabled, the demo's app.queue.enabled folded
// whole to *): a chain holding a * is one *
const coarse = (x) => x.replace(/[\w*#]+(?:[-.@/][\w*#]+)+/g, (c) => (c.includes('*') ? '*' : c));
const same = (a, b) => {
  if (a === b) return true;
  // a fold whose list is empty says "none" where one that lists says how many ("What Pacto cannot see# limitation"): the
  // count is the fleet's data
  // a target's label may carry where it runs in parentheses (the baseline's "production (eu-prod-dev)"): the fleet's names
  const n = (x) => x.replace(/^(Why is \S+) \([^)]*\) here\?$/, '$1 here?').replace(/readiness #–#/g, 'readiness #').replace(ENV, '*').replace(/(?<=[a-z])none$/, '# *');
  const re = (x) => { const cut = x.length >= 36 && cutOk(x), c = cut ? x.slice(0, -8) : x; return new RegExp('^' + c.replace(/[.+?^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '\\S+') + (cut ? '' : '$')); };
  const A = n(a), B = n(b);
  if (re(A).test(B) || re(B).test(A)) return true;
  if (A.includes('*') && B.includes('*') && coarse(A) === coarse(B)) return true;
  // a label cut at 48 characters before its names were folded may end anywhere: the shorter one, if long enough to say
  // something, is the start of the other
  const pre = (x) => new RegExp('^' + x.replace(/[.+?^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '\\S*'));
  const [s1, l1] = A.length <= B.length ? [A, B] : [B, A];
  if (s1.length >= 20 && cutOk(s1) && pre(s1).test(l1)) return true;
  // one service name the crawler did not take for data: the same copy with one
  // other lower-case name in it, never its first word
  const x = A.split(' '), y = B.split(' '), d = x.map((w, i) => (w === y[i] ? -1 : i)).filter((i) => i >= 0);
  // the product's own nouns are copy, never a fleet's name: "Open the cluster" and "Open the stage" differ
  // nor a state or a verb ("held", "failed", "running"): those are copy that says something else
  const name = (w) => /^[a-z][a-z0-9-]*$/.test(w) && !VOCAB.test(w) && !/(ed|ing)$/.test(w);
  return x.length === y.length && d.length === 1 && d[0] > 0 && name(x[d[0]]) && name(y[d[0]]);
};
dropNotInChart(MOCK);
const items = new Map(); // line -> Set(widths)
const add = (route, type, key, w, why) => { const line = `${route} ${type} ${key}${why ? ` (${why})` : ''}`; (items.get(line) || items.set(line, new Set()).get(line)).add(w); };
const routes = [...new Set(Object.keys(REAL).map((k) => k.split('@')[0]))].sort();
// an offering request's values form names each field by the offering's parameter, the fleet's data (the baseline's
// postgresql sets size, storageGiB and backupRetentionDays, the demo's size, storageGi, highAvailability and
// backups.retentionDays): its fields of one kind are one class, compared by presence and by whether they edit
const PARAMS = /^(offering-create)$/;
// (an editable field stands for its class)
const params = (route, d) => { if (!PARAMS.test(route)) return d; const o = {}; for (const [k0, v] of Object.entries(d)) { const k = /^(text|select|toggle):[A-Za-z][\w.]*(\.\*)?$/.test(k0) && k0 !== 'text:svc' ? k0.split(':')[0] + ':<offering parameter>' : k0; if (!o[k] || (v.editable && !o[k].editable)) o[k] = v; } return o; };
// a Connect page plans as it opens: its Code dialog names the plan's digest only once the plan answered, so the crawl
// reads it before or after (crawl 10 and 42 saw it both ways); on those routes the digest is the plan's data, not a control
const inFlight = (route, d) => { if (!/^x-connect-/.test(route)) return d; const o = { ...d }; delete o['button:{ } Code > button:digest']; return o; };
for (const rk of Object.keys(REAL).sort()) {
  const [route, w] = rk.split('@'); const m = merge(params(route, inFlight(route, MOCK[rk] || {}))), r = merge(params(route, inFlight(route, REAL[rk])), true);
  const missing = Object.keys(m).filter((k) => !(k in r)), extra = Object.keys(r).filter((k) => !(k in m));
  // pair a missing control with the most similar extra one of the same kind: the same control with different copy
  const used = new Set();
  const pre = (x) => x.split(' > ').slice(0, -1).join(' > ');
  // a * in a key is a word the crawler took for the fleet's data (a name some link on the page carries): the same copy
  // with a real word there is the same control, not a copy asymmetry
  // (a label cut at 48 characters is compared without its last few, which the longer word pushed out)
  const wild = (k, cut) => new RegExp('^' + (cut ? k.slice(0, -8) : k).replace(/[.+?^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '\\S+') + (cut ? '' : '$'));
  // an environment chip whose word the crawler took for the fleet's data (its own href carries it, ?env=test) is still an
  // environment chip: a bare * whose real label is an environment name pairs with the baseline's <env>
  const ENV1 = new RegExp('^(?:' + ENV.source + ')$');
  const envChip = (k) => /^(link|button):<env>$/.test(k) && Object.entries(REAL[rk]).some(([rk2, v]) => rk2 === kindOf(k) + ':*' && [v.label || '', ...(v.envs || [])].some((l) => ENV1.test(l)));
  // the baseline's control whose name the crawler kept (its fleet's bucket, a claim no link of that page names) and whose
  // class it folded too (Delete claim *, from a claim a link does name): the fleet has more such rows than the demo, and
  // the class both draw is compared below
  const inClass = (k) => Object.keys(m).some((c) => c !== k && c.includes('*') && c.split(' > ')[0].replace(/^[a-z-]+:|[*#\s]/g, '') && c in r && kindOf(c) === kindOf(k) && wild(c).test(k));
  // a control paired with its twin keeps the pairing for what it opens: the baseline's Delete claim postgresql (a claim no link
  // of that page names) and the demo's Delete claim objectstore (folded to *) open the same dialog, whose Close is no copy
  const twins = new Map();
  for (const k of missing) { // sorted: a parent comes before what it opens
    if (envChip(k) || inClass(k)) continue;
    // a pager is drawn when the fleet's list outgrows a page: the baseline's longer list pages where the demo's shorter one
    // does not (the same rule as an extra pager below)
    if (/^button:(Next page|Previous page|Page #)$/.test(k)) continue;
    // the same control under the same parent whose label differs only in the fleet's data (a name, a cut, an environment)
    const twin = extra.find((e) => !used.has(e) && kindOf(e) === kindOf(k) && (pre(e) === pre(k) || pre(e) === twins.get(pre(k))) && same(label(k), label(e)));
    if (twin) { used.add(twin); twins.set(k, twin); continue; }
    // the same value class the page draws too (its own value folded whole to the * this one's chain folds to)
    if (label(k).includes('*') && coarse(label(k)) !== label(k) && fold(`${pre(k) ? pre(k) + ' > ' : ''}${kindOf(k)}:${coarse(label(k))}`) in r) continue;
    if (k.includes('*')) { const re = wild(k, label(k).length >= 48); const same = extra.find((e) => !used.has(e) && kindOf(e) === kindOf(k) && re.test(e)); if (same) { used.add(same); continue; } }
    let best = null, bs = 0.6;
    for (const e of extra) if (!used.has(e) && kindOf(e) === kindOf(k)) { const s = sim(label(k), label(e)); if (s > bs) { bs = s; best = e; } }
    // two promoter gates of the fleet's own types paired by their likeness (the baseline's impact into production, the
    // demo's soak into prod): each fleet gates its own environments, as an extra gate below
    const pg = (x) => /^button:Gate into <env>: (check|impact|readiness|person|verify|soak|vulnerabilities)\b/.test(x.split(' > ').pop());
    if (best && pg(k) && pg(best)) { used.add(best); continue; }
    // a dialog's furniture (Close, Code) under a control the page lacks: the missing control is reported itself,
    // and the same button under another dialog is no copy of it
    if (best && k.includes(' > ') && (label(k) === label(best) || [k, best].every((x) => /^Ask an agent$/.test(label(x)))) && !(pre(k) in r)) { used.add(best); add(route, 'missing', k, w); continue; }
    if (best) { used.add(best); if (k.split(' > ').length !== best.split(' > ').length || !k.split(' > ').every((seg, i) => sameCopy0(seg.replace(/^[a-z-]+:/, ''), best.split(' > ')[i].replace(/^[a-z-]+:/, '')))) add(route, 'copy', `${k} => ${best}`, w); } else add(route, 'missing', k, w);
  }
  // the baseline's control with a word the crawler took for the fleet's data folded into <data rows> above; the real one
  // with the same copy and a real word there is the same control, not an extra (a pattern with no copy besides * never pairs)
  const raw = Object.keys(MOCK[rk] || {}).filter((k) => k.includes('*') && !k.includes(' > ') && fold(k) !== k && label(k).replace(/[*#\s]/g, ''));
  const sameCopy = (e) => raw.some((k) => kindOf(k) === kindOf(e) && wild(k, label(k).length >= 48).test(e));
  // a gate the demo's Stages declare and the baseline's ladders do not (a promoter gate type, and what its mark opens) is the
  // fleet's data: each fleet gates its own environments
  // a pager is drawn when the fleet's list outgrows a page: the demo's longer
  // list pages where the baseline's shorter one did not
  const pager = (e) => /^button:(Next page|Previous page|Page #)$/.test(e);
  // only on a route where the baseline draws gates too: a gate on a page whose baseline draws none is a real extra
  const gated = Object.keys(m).some((k) => /^button:Gate into <env>: /.test(k));
  const fleetGate = (e) => gated && /^(button:.+? > )?button:Gate into <env>: (check|impact|readiness|person|verify|soak|vulnerabilities)\b/.test(e);
  // a control whose click failed on the baseline recorded nothing under it: what the real one opens cannot be extra
  //
  const star = (x) => x.replace(/<env>/g, '*');
  const blind = (e) => e.includes(' > ') && Object.entries(MOCK[rk] || {}).some(([mk, v]) => v.eff === 'error' && (mk === pre(e) || star(mk) === star(pre(e))));
  // a gate block the demo's Stages run that the baseline's fleet does not (a row of the Build list, named by its type),
  // on a list whose baseline names its own gate blocks
  const fleetGateRow = (e) => 'link:Who approves what' in m && /^link:(check|verify|soak|vuln|vulnerabilities|budget|waves)$/.test(e); // budget and waves: the demo's progressive rollout gate
  // a Delivery step folds its gates into one chip ("N gates into <env>") only when its ladders' gates do not fit beside the
  // stations (mtPlace, the baseline's): how many ladders share a step is the fleet's, so on a route whose baseline draws
  // gates the chip may be drawn by one side only; its gates are compared one by one wherever they are drawn unfolded
  const stepChip = (e) => gated && /^button:# gates into [^>]+$/.test(e);
  for (const e of extra) if (!used.has(e) && !sameCopy(e) && !fleetGate(e) && !fleetGateRow(e) && !blind(e) && !pager(e) && !stepChip(e)) add(route, 'extra', e, w);
  for (const k of Object.keys(m)) {
    if (!(k in r)) continue;
    const a = m[k], b = r[k], ca = cls(a.eff), cb = cls(b.eff);
    // a control an earlier click replaced (a Code dialog's Download follows the file shown) was never clicked: no effect to compare
    if (b.eff === 'unexercised') continue;
    // the baseline is one file with no docs site, so its links to the docs open its own page (the glossary's "Read more in
    // the docs" is #/glossary there); the page opens the docs site
    const docs = ca === 'self' && cb === 'external' && /^link:Read more in the docs$/.test(k.split(' > ').pop());
    if (ca !== 'none' && ca !== cb && !docs) add(route, 'effect', k, w, `baseline ${a.eff}, real ${b.eff}`);
    else if (a.editable && b.editable === false && ca === cb) add(route, 'effect', k, w, 'baseline edits, real does not');
    if (a.suggest && !b.suggest && b.editable) add(route, 'effect', k, w, 'baseline suggests, real does not');
    // what the control opens: the baseline's dialog title, buttons and section headings (blind audit suite change 2)
    if (a.opens) {
      const o = b.opens || { title: '', buttons: [], headings: [] };
      if (!b.opens) add(route, 'missing', `${k} > opens`, w);
      else {
        if (a.opens.title && !(o.titles || [o.title]).some((u) => same(a.opens.title, u) || sameCopy0(a.opens.title, u))) add(route, 'copy', `${k} > opens-title:${a.opens.title} => ${o.title}`, w);
        for (const x of a.opens.buttons) if (!o.buttons.some((y) => same(x, y) || sameCopy0(x, y))) add(route, 'missing', `${k} > opens-button:${x}`, w);
        for (const x of a.opens.headings) if (!o.headings.some((y) => same(x, y) || sameCopy0(x, y))) add(route, 'missing', `${k} > opens-heading:${x}`, w);
      }
    }
  }
}

// coverage
const bad = []; const hit = new Set(); const rows = [];
for (const k of COVER) {
  if (k.defect && !DEF.has(k.defect)) bad.push(`known-defects.yaml asymmetry entry names ${k.defect}, which has no DEFECTS.md row`);
  if (k.spec && !UCS.has(k.spec)) bad.push(`known-defects.yaml asymmetry entry names ${k.spec}, which is not a use case`);
  if (!k.defect && !k.spec) bad.push(`known-defects.yaml asymmetry entry ${k.match} names neither a defect nor a spec`);
}
const by = {};
for (const [line, ws] of items) {
  const route = line.split(' ')[0], type = line.split(' ')[1];
  const c = COVER.find((k) => new RegExp(k.match).test(line)); if (c) hit.add(c);
  const s = (by[route] ||= { missing: 0, copy: 0, effect: 0, extra: 0, uncovered: 0 }); s[type]++;
  if (!c) { s.uncovered++; bad.push(`uncovered asymmetry: ${line} @${[...ws].join(',')}`); }
  rows.push(`${line} @${[...ws].sort().join(',')}  <- ${c ? c.defect || c.spec : 'UNCOVERED'}`);
}
fs.mkdirSync(OUTD, { recursive: true });
fs.writeFileSync(path.join(OUTD, 'asymmetry.txt'), rows.sort().join('\n') + '\n');
for (const b of bad) console.log('FAIL ' + b);
const all = routes.length === new Set(Object.keys(MOCK).map((k) => k.split('@')[0])).size; // a slice cannot tell a stale entry
for (const k of COVER) if (all && !hit.has(k)) console.log(`STALE? asymmetry entry ${k.defect || k.spec} (${k.match}) matched nothing: delete it`);
for (const r of routes) { const s = by[r] || { missing: 0, copy: 0, effect: 0, extra: 0, uncovered: 0 }; console.log(`asym ${r}: missing ${s.missing}, copy ${s.copy}, effect ${s.effect}, extra ${s.extra}${s.uncovered ? `, UNCOVERED ${s.uncovered}` : ''}`); }
const tot = Object.values(by).reduce((a, s) => ({ missing: a.missing + s.missing, copy: a.copy + s.copy, effect: a.effect + s.effect, extra: a.extra + s.extra }), { missing: 0, copy: 0, effect: 0, extra: 0 });
console.log(`asym: ${bad.length ? 'FAILS ' + bad.length : 'ALL COVERED'} (${items.size} asymmetries on ${routes.length} routes: missing ${tot.missing}, copy ${tot.copy}, effect ${tot.effect}, extra ${tot.extra}; list in e2e-functional/.out/asymmetry.txt)`);
process.exit(bad.length ? 1 : 0);
