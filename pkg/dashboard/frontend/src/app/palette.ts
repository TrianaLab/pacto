// The redesigned command palette (paletteIndex filtering, ranking and grouping, palMark), without the DOM.
import { drillKey } from './data/shell/home.ts';
import { inTeamForm, sameTeam } from '../lib/team.ts';
import { W } from './kit/words.ts';
import { NAV, type PaletteItem } from './ui.svelte.ts';
import { BUILD_GOALS as G, COMBINE, doorOf, TRY_WORD, INSTALL_PRODUCER } from './kit/vocab.ts';
import { GLOSSARY, addDataHref } from './kit/kit.ts';
import { builderHref, DOOR_TITLE } from './kit/doors.ts';
import { SETI, setWords, FIRST_RUN } from './data/shell/home.ts';
import { stageOps, opHref, DAY2, ON_BOX, type StageState } from './data/stageOps.ts';
import { hrefFor } from './router.ts';
import type { AuditQuery } from '../lib/api.ts';

export type Group = { g: string; list: PaletteItem[]; n: number };

// paletteIndex() commands: navigation, the frame's own commands (theme, shortcuts, agents, prompts) and the
// Showing scope. s holds the words a command also answers to; they are matched, never shown. The decisions waiting for
// the person join them from the Delivery inbox (data layer).
// the data source kinds a 'connect <kind>' search opens directly (views/ops/ops.ts SRC_DOC holds each id; palette.test.ts
// fails a kind it does not know)
export const CONNECT: [id: string, name: string, words: string][] = [['argocd', 'Argo CD', 'argo argocd gitops'], ['flux', 'Flux', 'flux fluxcd gitops'], ['backstage', 'Backstage', 'backstage portal catalog'], ['crossplane', 'Crossplane', 'crossplane'], ['oci', 'a registry', 'registry oci'], ['ci', 'CI', 'ci github actions pipeline'], ['tfstate', 'Terraform state', 'terraform tfstate'], ['cloud', 'a cloud account', 'cloud aws gcp azure account inventory'], ['traces', 'traces', 'traces grafana tempo'], ['opencost', 'OpenCost', 'opencost cost']];
// the verb an operation's label puts in the search ('Roll back' is 'roll back', 'Emergency access' stays whole)
export const verbOf = (label: string): string => label.toLowerCase();
// an operation's command in words, on what it acts ('Rotate a secret of payments', never 'Rotate secret payments')
const OP_SAID: Record<string, (x: string) => string> = { 'rotate-secret': (x) => `Rotate a secret of ${x}`, 'break-glass': (x) => `Emergency access to ${x}` };
export const opSaid = (id: string, label: string, x: string): string => OP_SAID[id]?.(x) ?? `${label} ${x}`;
// the other words people use for a Stage operation
const OP_WORDS: Record<string, string> = { promote: 'deliver release ship', restart: 'rollout redeploy bounce reboot', 'scale-override': 'replicas scale up scale down', 'rotate-secret': 'rotate secret credential password', pause: 'freeze hold stop deliveries pause promotions', resume: 'unfreeze resume', rollback: 'rollback undo revert previous version', 'break-glass': 'break glass breakglass emergency elevated access' };
export const A = (t: string, h: string, s = '', pin = 0): PaletteItem => ({ k: 'Action', t, h, ...(s ? { s } : {}), ...(pin ? { pin } : {}) });
const NAV_WORDS: Record<string, [words: string, pin?: number]> = {
  home: ['home my work overview start page', 1], delivery: ['inbox approve decisions waiting confirm promote stage'], offerings: ['catalog what teams can add'],
  build: ['new block, environment, offering, golden path, gate, agent access, integration, interface, adapter, producer or catalog', 1], metrics: ['stats verdicts cost run records dora mttr'],
  audit: ['registry artifacts signatures history'], settings: ['installation parameters, chart values, Helm, OIDC, agents, break glass, emergency access'],
};
const FR_WORDS: Record<string, string> = { 'Invite a teammate': 'invite add a person teammate colleague approver sign in link share', 'Set a spending budget': 'budget spending cost ceiling money monthly' };
export const PAL_ACTIONS: PaletteItem[] = [
  // Build's three doors (maintainer, 2026-12-17): every older Build word below lands on one of them (BUILD_GOALS); a
  // door already a goal's start (a service, the platform) is that entry, so no address is listed twice
  // the sidebar's seven entries (ui.svelte.ts NAV, #706 4.1), each with the words people search it by
  ...NAV.map((n) => A(`Go to ${n.label}`, hrefFor(n.route === 'home' ? '/' : `/${n.route}`), NAV_WORDS[n.route][0], NAV_WORDS[n.route][1])),
  A(`Build: ${DOOR_TITLE.catalog}`, doorOf('catalog').h, 'offer something to teams offerings golden paths templates add from a reference'),
  A(COMBINE.t, G.combine[1], `combine group bundle stack blocks ${COMBINE.ex}`),
  A('Start a new service', G.service[1], 'new service build a service create a service golden path template start data route certificate agent'), A('Create an offering', G.offer[1]), A('Create a golden path', G['golden-path'][1]), A('Add a gate on a step', G.gate[1], 'the platform path to production ladders gates release check release checks data sources agent permissions'),
  A(W.newEnvironment, G.environment[1], 'create an environment add environment add an environment staging namespace cluster'), A('New ladder', G.ladder[1], 'create a ladder promotion order'),
  A('Connect a data source', G.source[1], 'connect integration tool argo flux backstage crossplane registry ci'), A('Add a cluster', G.cluster[1], 'join member cluster fleet'),
  // R4-21 (RC15): 'connect argo' opens that kind's own step, the same address as its card on Connect a data source
  ...CONNECT.map(([id, t, kw]) => A(`Connect ${t}`, hrefFor('/sources/connect', { kind: id, step: 2 }), `connect ${kw} data source integration`)),
  // the day-2 verbs with no service named ('freeze', 'restart') open the Stages, where each is operated; named, the
  // service's own Stage operation comes from svcCommands
  // R5-19 (RC15): a palette action asks for its object and opens that object's own action: 'Freeze a Stage' puts 'freeze '
  // in the search, so the services it names each offer their own Freeze on their Stage (svcCommands), never Delivery
  // R8-10 (RC15): every Stage operation of the one registry (data/stageOps.ts DAY2) is a command under its own verb, so
  // 'restart orders' or 'roll back payments' offers the operation, never only objects (opAsks below)
  ...DAY2.filter(([id]) => !ON_BOX.includes(id)).map(([id, label]) => A(opSaid(id, label, id === 'restart' ? 'a service' : 'a Stage'), `ask:${verbOf(label)} `, `${label.toLowerCase()} ${OP_WORDS[id] ?? ''} day 2 operation`)),
  // R8-19 (RC38): one verb for taking ownership, the button's (W.takeOwnership); 'claim' is a word it answers to, never its name
  A('Take ownership of a service', 'ask:take ownership of ', 'claim take ownership own adopt unowned'),
  // the to-do on Home under the words people use for it (R5-19: 'to do', 'attention', 'urgent' never only the glossary)
  A('Open your to do on Home', hrefFor('/'), 'to do todo attention needs attention urgent what needs me my queue waiting for me', 1),
  // spec 5.2: Home's first-run steps are commands too (a builder step is already its goal's start above)
  ...FIRST_RUN.filter((s) => s.page && !s.page.startsWith('#/build')).map((s) => A(s.name, s.page!, FR_WORDS[s.name] ?? '')),
  A('New agent access', G.agent[1], 'agent access mcp read only view only propose changes restricted'),
  // R13-24 (RC15): an outside system (Stripe) is no owned service: taking ownership of one is its own command, under claim too
  A('Take ownership of an external system', hrefFor('/', { fold: 'externals' }), 'claim own take ownership external system outside third party vendor stripe saas'),
  // the import or install of every other catalog kind, each opening its door's Add to the catalog from a reference
  A('Import an interface', G.interface[1], 'add interface canonical'), A('Import an adapter', G.adapter[1], 'add adapter implementation'),
  // cold test 11 m10: changing how an offering is built has a command: the catalog, where each offering opens How it is built
  A('Change the adapter of an offering', hrefFor('/build/catalog'), 'change adapter switch adapter binding implementation cloud accounts how it is built'),
  A('Install a producer', INSTALL_PRODUCER, 'add producer crossplane provider package'), A('Share a catalog', hrefFor('/build/registry', { share: 1 }), 'share export starter catalog give another installation'), A('Import a catalog', G.catalog[1], 'add remote signed catalog starter'),
  A('Request an offering for a service', hrefFor('/offerings', { tab: 'add' }), 'use offering claim request infrastructure database', 1),
  // a change of a service you have not named yet: Build a service asks which (cold test 1, B4/B5). Restore has no
  // command of its own: it is an action on a backed-up data box, so the search lists those boxes (databox.ts boxCommands)
  A(TRY_WORD, builderHref(), 'preview a change temporary environment try a change before it ships change a service edit'),
  // the lenses and lists Home draws (unified audit round 1, U16): each is a command, so a search for what it shows lands on it
  // R8-17 (RC32): a lens narrows what Showing shows and never changes it, so its command names no scope of its own
  A('Security lens: services with open vulnerabilities', hrefFor('/', { lens: 'security' }), 'security vulnerabilities vulnerability cve cves advisories advisory exceptions vex scan', 2),
  A('Services found running with no contract', hrefFor('/', { show: 'all', lens: 'inferred' }), 'undeclared uncontracted found running inferred no contract discovered workloads'),
  // V25: the words people use for a service nobody owns, and for adding a cache before naming the service
  A('Services with no owner', hrefFor('/', { show: 'all', lens: 'unowned' }), 'unowned unclaimed no owner ownerless orphan orphaned nobody owns take ownership claim'),
  // D1: adding an offering to a service is the service builder (Build a service picks the service), searched for the kind
  A('Add a cache to a service', builderHref({ find: 'cache' }), 'add cache redis valkey memcached request', 1), A('Add a database to a service', builderHref({ find: 'database' }), 'add database data box postgres postgresql mysql data request', 1),
  A('Switch person', 'menu:user', 'switch person change user sign in as another persona who am i'),
  A('Home grouped by domain', hrefFor('/', { group: 'domain' }), 'services domains map list', 1), A('Home grouped by team', hrefFor('/', { group: 'team' }), 'owners teams who owns what', 1), A('Home grouped by environment', hrefFor('/', { group: 'env' }), 'environments clusters hub members', 1),
  A('Home: everything', hrefFor('/', { show: 'all' }), 'overview fleet map platform'),
  // R6-21 (RC15): a metric's name opens that metric's own records, never only the Metrics page
  A('Deploy frequency: the promotions', hrefFor('/metrics/runs', { metric: 'promotions' }), 'deploy frequency deployment frequency deploys releases dora'), A('Lead time for changes', hrefFor('/metrics/runs', { metric: 'leadTime' }), 'lead time dora'), A('Change failure rate: the changes that failed', hrefFor('/metrics/runs', { metric: 'changeFailures' }), 'change failure rate failed changes dora'),
  A('Open the data sources', hrefFor('/sources'), 'connect clusters providers coverage registry share export starter catalog'), A('Open the glossary', 'gloss:', 'words terms meaning what does mean'),
  A('Show everything on Home', 'scope:fleet'), A('Show my team on Home', 'scope:me', 'my work what needs you queue decide fix review'),
  A('Switch theme', 'theme', 'dark light mode'), A('Show keyboard shortcuts', 'help', 'keys'),
  A('Copy agent prompt for this page', 'ap:page'), A('Agents: what an agent can do here', 'ap:agents', 'mcp tools'), A('Connect an agent', 'ap:connect', 'mcp connect agent'),
];

// The commands one service answers to (cold test 1, B4/B5): change it in its builder, where Review and publish and Preview
// live; add a database to it. On the service's own page, and for each service a search names.
// may: the person may change it; another team's service brings only its delivery (cold test 4 M11), never Change or Add.
// stage: the service's Stage as stageOps reads it (undefined or null: unread or none, so no operation is offered, W21 RC11)
// can: whether the person may run one Stage operation on it (kit/acting.ts canAct, the one permission check); by default
// whether they may change it
export function svcCommands(n: string, may = true, stage?: StageState | null, can: (op: string) => boolean = () => may): PaletteItem[] {
  const e = encodeURIComponent(n), b = builderHref({ svc: n });
  // R12-20 (RC15): the verb survives the typed name: 'add cache to payments-worker' on another team's service still offers
  // Add a cache, which opens the builder where the one permission check offers Ask for access; such a command shows only
  // when its verb is typed (verb), so a bare name never lists changes the person may not make (cold test 4 M11)
  const asks = (x: PaletteItem, verb: string): PaletteItem => (may ? x : { ...x, verb, s: `${x.s ?? ''} ask for access`.trim() });
  return [asks(A(`Change ${n}`, b, 'change edit modify update try a change'), 'change'), asks(A(`Add a database to ${n}`, addDataHref(n), 'add data database resource postgres postgresql cache queue bucket request offering'), 'add'),
    asks(A(`Add a cache to ${n}`, addDataHref(n).replace('find=database', 'find=cache'), 'add cache redis memcached valkey'), 'add'),
    ...(may ? [
    A(`${TRY_WORD}: ${n}`, b, 'preview a change temporary environment try a change before it ships'),
    // its day-2 operations (U16): each opens on its Stage page, the one page that operates it, with the operation's own
    // confirm (views/entity OpsGroup ?op=); none while the Stage's environment is unknown
    // R7-11 (RC15): each names the environment it operates in, so 'freeze payments prod' finds it and says where
    ] : []),
    // each operation the one permission check (can, canAct) lets this person run, whether or not they may change it
    ...opCommands(n, stage, can),
    // R14-26 (RC15): an operation the person may not run (canAct refuses) is never offered: 'restart orders' on another
    // team's service lists the service, whose Stage page says who may restart it, never a Restart for this person
    // what runs and whether it matches its contract
    // R12-14 (RC21): the runtime checks open the one drill every door opens (checks:<service>:runtime), on the service's page
    A(`Runtime of ${n}`, hrefFor(`/services/${e}`, { drill: drillKey(n, 'runtime'), dp: 'fleet,svc' }), 'runtime conforms conformance readiness what runs pods running checks'),
    // why it is not healthy: its problems, the service page's one drill (R4-21: 'why orders-service')
    A(`Why ${n} has problems`, hrefFor(`/services/${e}`, { drill: drillKey(n) }), 'why problem problems failing broken wrong error errors callers consumers'),
    // its delivery under the product's verbs (cold test 3 M22): its page names what runs where and holds the decision waiting
    A(`Deliver ${n}`, hrefFor(`/services/${e}`), 'deliver promote release ship approve')];
}
// The commands one offering answers to (cold test 11 m10): change how it is built (its adapter per environment and the
// cloud accounts it may reach), on its How it is built tab, for each offering a search names
// opCommands (R8-10, RC15): the Stage operations of one service's Stage that apply now (stageOps, the one registry and its
// state rule) and that the person may run (can, canAct), each opening that operation on its Stage page; several Stages
// of one service each bring theirs, named by environment
export const opCommands = (n: string, stage: StageState | null | undefined, can: (op: string) => boolean = () => true): PaletteItem[] =>
  stageOps(stage).filter(([op]) => !!opHref(n, stage, op) && can(op)).map(([op, v]) => A(`${opSaid(op, v, n)} in ${stage!.env}`, opHref(n, stage, op), `${v.toLowerCase()} ${verbOf(v)} ${op} ${OP_WORDS[op] ?? ''} operation day 2 day-2 ${stage!.env}`));
export const offCommands = (n: string): PaletteItem[] => [A(`Change the adapter of ${n}`, hrefFor(`/build/offer/${encodeURIComponent(n)}`, { tab: 'built' }), 'change adapter switch adapter binding implementation cloud accounts how it is built')];
// whether a search asks to restore or back up something, so the boxes with a backup join its results
const RESTORE_RE = /\b(restor|recover|back ?up|snapshot|point in time|roll ?back|data ?box)\w*/gi;
export const asksRestore = (text: string) => new RegExp(RESTORE_RE.source, 'i').test(text);
// what a restore search names besides its verb ("restore payments-webhooks" names payments-webhooks)
export const restoreTarget = (text: string) => text.replace(RESTORE_RE, ' ').replace(/\s+/g, ' ').trim();
// searchWords (W20, RC15): the words of a search that name an object, which every search box sends the server: a command
// verb ('restart orders'), a restore word and a kind word ('payments team') say what to do or which kind, never a name
// (R4-21: a question word before a name, 'runtime orders-service' or 'why orders-service', names orders-service too)
const VERBS = /^(?:restart|freeze|unfreeze|pause|resume|scale|rotate(?: secret)?|roll ?back|emergency access|break[- ]?glass|deliver|promote|change|edit|open|show|find|go to|claim|own|take ownership(?: of)?|runtime(?: of)?|why(?: is| does)?|who (?:owns|calls)|callers of|owner of|stage|add (?:a |an )?(?:database|cache|bucket|queue|backup|route)(?: to)?|try|preview)\s+/i;
// R11-12 (RC15): a verb after the name ('orders restart', 'orders restart prod') is the same command as before it: the
// server's search is a substring match (pkg/fleet query.go), so the verb leaves the name either way
const VERBS_AFTER = /\s+(restart|freeze|unfreeze|pause|resume|scale|rotate(?: secret)?|roll ?back|emergency access|break[- ]?glass|deliver|promote|change|edit|claim|own|take ownership)(\s+\S+)?$/i;
export const verbFirst = (text: string): string => { const t = text.trim(), m = VERBS_AFTER.exec(t); return m && m.index > 0 && (!m[2] || envIn(m[2].trim())) ? `${m[1]} ${t.slice(0, m.index)}${m[2] ?? ''}` : text; };
const KINDS = /\s+(?:team|teams|domain|domains|service|services|offering|offerings|cluster|clusters|callers|consumers|runtime|owner|stage)$/i;
// a kind word before the name ('team payments') says the kind as much as after it (R5-19)
const KINDS_BEFORE = /^(?:team|domain|service|offering|cluster|stage|person)\s+/i;
// R7-11 (RC15): an environment word ('freeze payments prod') says where, never a name: it leaves the object's words and
// envWord answers it, so the command on that environment's Stage is offered
const envIn = (w: string) => ENV_WORDS.has(w.toLowerCase());
export const envWord = (text: string): string => { const ws = text.trim().split(/\s+/); return ws.length > 1 ? ws.slice(1).find(envIn)?.toLowerCase() ?? '' : ''; };
const dropEnv = (t: string) => { const ws = t.split(/\s+/), kept = ws.filter((w, i) => i === 0 || !envIn(w)); return kept.join(' '); };
export const searchWords = (text: string): string => { text = verbFirst(text); const t = dropEnv(restoreTarget(text).replace(VERBS, '').replace(KINDS, '').trim().replace(KINDS_BEFORE, '')); return t || text.trim(); };

// Every glossary word as a result (#600 M16 phase 3): its word and its old names find it ('rung' finds Step), never
// its sentence, so a name in an example does not pull the word in; it opens the Glossary on that word.
// Every setting as a result (U16): its label, its key in words and its help find it, and it opens Settings filtered to it
export const PAL_SETTINGS: PaletteItem[] = SETI.map((it) => ({ k: 'Setting', t: it.label, s: it.help, h: hrefFor('/settings', { q: it.label }), kw: setWords(it) }));
export const PAL_TERMS: PaletteItem[] = GLOSSARY.map((e) => ({ k: 'Term', t: e.t, s: 'Glossary: ' + e.d, h: 'gloss:' + e.k, kw: [e.k, ...e.aka].join(' ') }));

// the one search rule (kit/match.ts): norm, filler words and where a word matches, shared with every search box
import { norm, queryWords, atWord, inName, nearName } from './kit/match.ts';
import { teamKey, personHref } from './data/shell/identity.ts';
export { norm };

// A question about who did what (#600 M16 phase 3): 'who changed prod yesterday' is the Audit log with Where prod and
// When yesterday (#600 M16 phase 11: the Timeline's own Yesterday). ponytail: environment words are a fixed list (prod, staging, …); any other subject is the
// object it names, exactly (RC33: never the log's free-text search, which matched every event naming the word).
// every verb the Audit log answers, as the server serves them (get-audit's did): the compiler refuses one it does not
// serve and one it leaves out, so the question asks only what the server can answer
type Did = NonNullable<AuditQuery['did']>[number];
const DID: Record<Did, true> = { approved: true, decided: true, deleted: true, deployed: true, froze: true, promoted: true, published: true, rejected: true, signed: true, unfroze: true };
const isDid = (v: string): v is Did => Object.hasOwn(DID, v);
const WHO = new RegExp(`^who (changed|edited|${Object.keys(DID).join('|')})\\b(.*)$`);
const ENV_WORDS = new Set(['prod', 'production', 'staging', 'stage', 'test', 'dev', 'qa', 'preview', 'sandbox']);
const STOP = new Set(['the', 'in', 'on', 'to', 'at', 'of', 'a', 'an', 'last', 'this', 'did', 'has', 'have', 'was', 'what']);
export function auditAnswer(input: string): PaletteItem | null {
  const m = input.toLowerCase().replace(/\s+/g, ' ').trim().replace(/\?$/, '').match(WHO);
  if (!m) return null;
  const words = m[2].split(' ').filter(Boolean);
  const p = new URLSearchParams();
  const rest: string[] = [];
  for (const w of words) {
    if (w === 'yesterday') p.set('range', 'yesterday');
    else if (w === 'today') p.set('range', '24h');
    else if (w === 'week') p.set('range', '7d');
    else if (w === 'month') p.set('range', '30d');
    else if (ENV_WORDS.has(w)) p.set('env', w);
    else if (!STOP.has(w)) rest.push(w);
  }
  // R6-21 (RC15, RC33): the verb asked about narrows the log too ('who approved' is the approvals, never the whole log): the
  // server reads the verb (did) against the actions its writers record (pkg/auditlog Verbs); a verb that names any change
  // (changed, edited) leaves it open. The subject is one object, exactly: a name a person types with spaces is its dashed
  // name (ponytail: objects are DNS names, so 'payments api' is payments-api)
  if (rest.length) p.set('obj', rest.join('-'));
  if (isDid(m[1])) p.set('did', m[1]);
  const where = [p.get('env') && `in ${p.get('env')}`, p.get('obj') && `about ${p.get('obj')}`, p.get('range') && { yesterday: 'yesterday', '24h': 'the last 24 hours', '7d': 'the last 7 days', '30d': 'the last 30 days' }[p.get('range')!]].filter(Boolean).join(', ');
  return { k: 'Action', t: `Audit log: who ${m[1]}${where ? ', ' + where : ''}`, h: hrefFor('/audit', Object.fromEntries(p)), pin: 2 };
}

// A person by email address or @handle opens their page, which resolves either.
const personOf = (input: string): PaletteItem | null => {
  const t = input.trim();
  if (/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(t)) return { k: 'Person', t, s: 'person', h: personHref(t) };
  if (/^@[\w.-]+$/.test(t)) return { k: 'Person', t: t.slice(1), s: 'person', h: personHref(t.slice(1)) };
  return null;
};

// The right column of every result (flow audit M5): the kind, in the lexicon's words, the same for every row; a command
// has none, and a glossary word shows its line there (the answer in place). What a result says about itself (s) is its
// tooltip.
const KIND_WORDS: Record<string, string> = { Action: '', Term: 'Glossary', Setting: 'Setting', 'Inferred service': 'Found running', Advisory: 'Vulnerability' };
export const kindLabel = (k: string) => KIND_WORDS[k] ?? k;

// Which kind stands for a name several kinds share: the concept's main page first.
const KIND_RANK = ['Service', 'Offering', 'Golden path', 'Team', 'Person', 'Domain', 'External system', 'Inferred service', 'Stage', 'Environment', 'Ladder', 'Cluster', 'Repository', 'Interface', 'Adapter', 'Advisory', 'Contract', 'Action', 'Setting', 'Term'];
const rank = (k: string) => { const i = KIND_RANK.indexOf(k); return i < 0 ? KIND_RANK.length : i; };
// One concept, several kinds: an offering and the interface and adapters behind it, a service and its contract. Any
// other kind is its own concept, so a team and a domain that share a name stay two results.
const FAMILY: Record<string, string> = { Offering: 'offering', Interface: 'offering', Adapter: 'offering', Service: 'service', Contract: 'service', 'Inferred service': 'service' };
// R4-21 (RC38): one object under several spellings is one concept, read through the identity record: a team under any of
// its names (payments, payments-team, team/payments) and an external system under its 'external/' label
const conceptOf = (r: PaletteItem) => (FAMILY[r.k] ?? r.k) + ':' + (r.k === 'Team' ? teamKey(r.t) : norm(r.t).replace(/^external\//, ''));
const PARTS = new Set(['Stage', 'Contract']);
// Results show one per concept, at most eight; everything else is folded under 'More results (N)'.
export const TOP = 8;

// R7-11 (RC15): an action that needs its object ('Freeze a Stage' puts 'freeze ' in the search) asks for it: with only its
// verb typed the palette says what to type next, and never lists the asking action again (a click on it did nothing)
// R8-10: one ask per Stage operation of the registry, under the verb its command puts in the search
export const ASKS: Record<string, string> = {
  ...Object.fromEntries(DAY2.filter(([id]) => !ON_BOX.includes(id)).map(([, label]) => [verbOf(label), `${label} on which service? Type its name and, if you like, its environment`])),
  freeze: 'Freeze which Stage? Type the service and, if you like, its environment', restart: 'Restart which service? Type its name and, if you like, its environment', claim: 'Take ownership of which service? Type its name', 'take ownership of': 'Take ownership of which service? Type its name',
};
export const askOf = (input: string): { verb: string; said: string } | null => { const v = input.trim().toLowerCase().replace(/\s+/g, ' '); return /\s$/.test(input) && ASKS[v] ? { verb: v, said: ASKS[v] } : null; };
export function paletteGroups(input: string, items: PaletteItem[], recent: string[], versions: (name: string, major: string) => PaletteItem[]): { groups: Group[]; words: string[]; more: PaletteItem[]; ask?: { verb: string; said: string } | null } {
  const ask = askOf(input);
  if (ask) return { groups: [], words: [], more: [], ask };
  // R6-21, R6-22 (RC38): an external system's subject (external/stripe) is the external system, never a team of that name
  const all = items.filter((r) => !(r.k === 'Team' && /^external\//i.test(r.t.trim()))).map((r) => (r.k === 'Action' ? { ...r, kw: r.s || '', s: '' } : r)); // keywords match, they are never shown
  let s = norm(input);
  let ver: string | null = null;
  const m = s.match(/^(.+?)@(\d+)(\.\d+)?$/);
  if (m) { s = m[1]; ver = m[2]; }
  // V25: filler words ('add a cache', 'the payments team') match nothing on their own, so they never empty a search
  const words = queryWords(ver ? input.slice(0, input.lastIndexOf('@')) : input);
  if (!s) {
    const rec = recent.map((h) => all.find((r) => r.h === h)).filter((r): r is PaletteItem => !!r).slice(0, 5);
    return { words, more: [], groups: [{ g: 'Recent', list: rec, n: rec.length }, { g: 'Actions', list: all.filter((r) => r.k === 'Action').slice(0, 6), n: 6 }, { g: 'Services', list: all.filter((r) => r.mine && r.k === 'Service').slice(0, 6), n: 6 }].filter((g) => g.list.length) };
  }
  // a word that names a kind ('team', 'services') finds the results of that kind (W20: 'payments team' finds the team)
  const ofKind = (r: PaletteItem, w: string) => r.k !== 'Action' && [norm(r.k), norm(r.k) + 's'].includes(w);
  // R4-32 (RC26): an offering is read at its own level: the contract behind an offering of the same name is no second
  // result and never opens as a service page
  const offered = new Set(all.filter((r) => r.k === 'Offering').map((r) => norm(r.t)));
  // R5-19: an object is matched on the words that name it: a verb before it ('claim stripe', 'freeze orders') asks for an
  // action on it, so the object is found by its name and its own actions (svcCommands) by the verb
  const objWords = queryWords(searchWords(input.replace(/@\d+(?:\.\d+)?$/, '')));
  const wordsOf = (r: PaletteItem) => (r.k === 'Action' || r.k === 'Setting' || r.k === 'Term' || !objWords.length ? words : objWords);
  // R12-20: a command that keeps another team's verb shows only when that verb is typed, or when more than the name is
  // typed (R14-26: 'payments-worker cache' finds Add a cache to payments-worker, which asks for access there)
  let res = all.filter((r) => !r.verb || words.includes(r.verb) || words.length > 1).filter((r) => !(r.k === 'Service' && offered.has(norm(r.t)))).filter((r) => wordsOf(r).every((w) => inName(r.t, w) || (r.k !== 'Term' && atWord(r.s || '', w)) || atWord(r.kw || '', w) || ofKind(r, w)));
  if (ver) res = res.filter((r) => r.k === 'Contract' || r.k === 'Service').flatMap((r) => versions(r.t.split('@')[0], ver).map((x) => ({ ...x, mine: r.mine })));
  for (const extra of [auditAnswer(input), personOf(input)]) if (extra) res.unshift(extra);
  // an exact name first; then a name or command whose words start with what was typed, yours first; then a command its
  // keywords find; then a word found inside a name; then a match in what a result says about itself (cold test minor 7)
  // a setting or a glossary word whose name matches ranks with the commands its keywords find, after them (V25: 'argo'
  // opens Connect a data source first, the Argo CD setting next)
  // a kind word counts as part of the name ('payments team' names the team payments as fully as payments-team)
  const named = (r: PaletteItem, w: string) => atWord(r.t, w) || ofKind(r, w);
  const tier = (r: PaletteItem) => (wordsOf(r).every((w) => named(r, w)) ? 0 : r.k === 'Action' && words.every((w) => atWord(r.t, w) || atWord(r.kw || '', w)) ? 1 : wordsOf(r).every((w) => inName(r.t, w) || ofKind(r, w)) ? 2 : 3) + (r.k === 'Setting' || r.k === 'Term' ? 2 : 0);
  // (cold test 11 B1: an exact name leads even a pinned command, and a result that signs or approves comes after every
  // other match, so a fast Enter never lands on one)
  // a team named by any of its spellings is exact, and its own name (payments) leads its older ones (payments-team)
  const exact = (r: PaletteItem) => (norm(r.t) === s || (r.k === 'Team' && sameTeam(r.t, s)) ? 0 : 1);
  const alias = (r: PaletteItem) => (r.k === 'Team' && !inTeamForm(r.t) ? 1 : 0);
  // R8-10 (RC15): an object ranks before its parts (a service before its Stages and its contract), unless the search names
  // the part's own kind ('stage payments')
  // R9-20 (RC15): a command whose own name says every word typed ('new env': New environment) leads a pinned one that
  // only its keywords find (Go to Build lists environment among what Build makes)
  const titled = (r: PaletteItem) => (r.k === 'Action' && words.length > 1 && words.every((w) => atWord(r.t, w)) ? 0 : 1);
  const part = (r: PaletteItem) => (PARTS.has(r.k) && !words.some((w) => ofKind(r, w)) ? 1 : 0);
  res.sort((a, b) => exact(a) - exact(b) || alias(a) - alias(b) || part(a) - part(b) || (a.signs ? 1 : 0) - (b.signs ? 1 : 0) || titled(a) - titled(b) || (b.pin || 0) - (a.pin || 0) || tier(a) - tier(b) || (b.mine ? 1 : 0) - (a.mine ? 1 : 0) || (norm(a.t).startsWith(words[0]) ? 0 : 1) - (norm(b.t).startsWith(words[0]) ? 0 : 1) || rank(a.k) - rank(b.k) || a.t.length - b.t.length);
  // one row per object (flow audit C10): the same address, or the same kind and name reached two ways, shows once
  const seen = new Set<string>(), concepts = new Set<string>();
  res = res.filter((r) => { const ks = [r.h, r.k + ':' + norm(r.t)]; if (ks.some((k) => seen.has(k))) return false; ks.forEach((k) => seen.add(k)); return true; });
  const top: PaletteItem[] = [], more: PaletteItem[] = [];
  for (const r of res) {
    const c = conceptOf(r);
    if (top.length < TOP && !concepts.has(c)) { concepts.add(c); top.push(r); } else more.push(r);
  }
  // R10-19 (RC15): nothing found: the names one slip away from what was typed, as Did you mean (kit/match.ts nearName)
  if (!top.length) {
    const near = all.filter((r) => r.k !== 'Action' && r.k !== 'Setting' && r.k !== 'Term' && nearName(input, r.t)).slice(0, TOP);
    if (near.length) return { groups: [{ g: 'Did you mean', list: near, n: near.length }], words, more };
  }
  return { groups: top.length ? [{ g: 'Results', list: top, n: top.length }] : [], words, more };
}

// palMark: the first occurrence of each typed word, marked; text segments only, so nothing is parsed as markup.
export function marks(t: string, words: string[]): { t: string; mark?: boolean }[] {
  const ranges: [number, number][] = [];
  for (const w of words.filter((x) => x.length > 1)) {
    const i = t.toLowerCase().indexOf(w.toLowerCase());
    if (i >= 0 && !ranges.some(([a, b]) => i < b && i + w.length > a)) ranges.push([i, i + w.length]);
  }
  ranges.sort((a, b) => a[0] - b[0]);
  const out: { t: string; mark?: boolean }[] = [];
  let at = 0;
  for (const [a, b] of ranges) {
    if (a > at) out.push({ t: t.slice(at, a) });
    out.push({ t: t.slice(a, b), mark: true });
    at = b;
  }
  if (at < t.length) out.push({ t: t.slice(at) });
  return out;
}
