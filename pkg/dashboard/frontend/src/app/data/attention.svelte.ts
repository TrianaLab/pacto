// The attention model (#600 M16 phase 1): one query, attention(scope), feeds every "to do" number. Each item is one subject
// plus one action, in exactly one group:
// - Decide: a promotion waiting for a person (promotions only);
// - Fix: a Problem on a service in scope, saying which release it keeps waiting, if any;
// - Review: an agent draft, a sign-off (any other change waiting for a person, an offering request a person drafted, the
//   installation's new environment) and repositories with a contract but no CI run.
// Not counted: changes moving normally, Can't tell findings, frozen Stages (a delivery state Delivery shows), other teams'
// items. Scope is the Showing team plus what waits for the signed-in person by name (their delivery inbox). Agents get no
// count. The total appears on the Home badge, the Home headline and the team page; every other number is a part of it.
import { actorWord, samePerson } from '../../lib/format.ts';
import { api, type ProductAttentionList, type DeliveryInbox, type DeliveryInflight, type BlockDraftList } from '../../lib/api.ts';
import { cached, soft } from './core.ts';
import { refreshFacts, factNow, type FactRow } from './fact.svelte.ts';
import { decisionKey, decisionOfRow, previewOfRow, pathOfRow, todoKeyOfRow, fixOfRow, reviewOfRow, draftOfRow } from './factRows.ts';
import { previewItem, previewRow } from './previewTodo.ts';
import { draftHref } from './draftPage.ts';
import type { FigId } from './figures.ts';
import { builderHref, declareHref } from '../kit/doors.ts';
import { hrefFor } from '../router.ts';
import { mineSet } from './mine.ts';
import { findingOf, keepsText, questionWords, fails, type Waits, type Finding, type GateVerdict } from './verdict.ts';
import { blockedFail, blockedDim, type StepEvaluation as Blocked } from './api/steps.ts';
import { findingName } from './api/findings.ts';
import { itemHref } from './factRows.ts';
import { plural, decisionHref, andList, askedToFix, withQ, pathOf } from '../kit/kit.ts';
import { toast } from '../ui.svelte.ts';
import { GATE_ID } from '../kit/vocab.ts';
import { draftTitle, draftOwner } from './draftWords.ts';
import { opAsk } from '../kit/human.ts';
import { possessive } from '../kit/words.ts';
import { actor } from '../../lib/session.svelte.ts';
import { sameOwner } from '../../lib/team.ts';
import { PLATFORM } from '../../lib/session.svelte.ts';
import { viewOnlyNow } from './flows/perm.ts';
import { prodEnv } from './states.ts';
import { scope, ownerKey, factScopeOf, EVERY_TEAM } from '../kit/scope.ts';
import { teamSaid, teamsSaid, teamHref } from './api/identity.ts';
import { sameTeam } from '../../lib/team.ts';
import { saysOf } from './facts.says.ts';

type AttRaw = NonNullable<ProductAttentionList['items']>[number];
type Held = NonNullable<DeliveryInbox['held']>[number];
type Dec = NonNullable<DeliveryInflight['decisions']>[number];
type Draft = NonNullable<BlockDraftList['drafts']>[number];

export type Group = 'decide' | 'fix' | 'review';
export type AttItem = {
  key: string; group: Group; svc: string; title: string; why: string; href: string;
  // the CI step's reach: the server's count of the repositories in scope with no CI step (fact todo.repositories)
  repos?: number;
  // a Decide item that is a day-2 operation, not a promotion: its kind ('restore', 'backup'); the data page lists it
  op?: string;
  // the item's buttons: data-act id and label, the primary first; none when this person may not act on it
  acts: [string, string][];
  // owner: the team the acts' object belongs to, which every act asks the one permission result of (R11-16, RC02); absent
  // when Pacto reads none, and an act with no owner is not offered on a shared dashboard (kit/acting.ts actMay)
  owner?: string;
  // a Decide item's version and environment: '2.2.0 is waiting for you at prod'; newer: the newer version of the same
  // service also waiting, which replaces this one (r4 C1)
  ver?: string; env?: string; newer?: string;
  // prod: the server marks the environment production (environmentTiers prod, delivery.ProductionEnvironment; R15-fields)
  prod?: boolean;
  // a promotion's operation, what its one change summary reads (cold test 16 C2: Home says what it ships and supersedes)
  move?: Move;
  // a Decide item's proposer and since when it waits, as the server read them (cold test 13 C8: the order To decide reads)
  by?: string; since?: string;
  // a Decide item inside its Undo window: what it says instead of its buttons (sendingSaid)
  sending?: string;
  // a Fix item's delivery consequence: 'Keeps <svc> <v> waiting at <env>' or 'Not keeping a release waiting'
  keeps?: string;
  // the finding a Fix item is about (its name and owner, from the verdict source), and the server's item it reads
  finding?: Finding;
  raw?: AttRaw;
};
// known: a group whose read failed is unknown, never empty: the list says so instead of 'Nothing to decide'
// pending: the promotions this tab approved that sit in their undo window (R18-39): done for supersede and for the count,
// and the next step reads them as on their way
// empty: the scope holds no service (a team nobody is called, or one with nothing yet, V09): every surface draws the shared
// empty state with Show your team, never another scope's to-dos
export type Known = { decide: boolean; fix: boolean; review: boolean };
export type Attention = { label: string; items: AttItem[]; decide: AttItem[]; fix: AttItem[]; review: AttItem[]; known: Known; pending?: AttItem[]; empty?: boolean; orgEmpty?: boolean; viewOnly?: boolean };

// knownOf: which reads of an input answered, each answered when the input does not say (a test's input, a scope with no read),
// a part whose served rows are unread never answered
export const knownOf = (i: Pick<AttInput, 'known' | 'review' | 'served'>): Known => ({ decide: i.known?.decide !== false && i.served.decide != null, fix: i.known?.fix !== false && i.served.fix != null, review: !i.review || i.review.state === 'known' });
// A change waiting at a Stage: the service, version and environment, and the op that asks.
export type Move = Pick<Held, 'namespace' | 'name' | 'service' | 'stage' | 'to' | 'from' | 'toVersion' | 'fromVersion'>;
export type WaitingDecision = { key: string; svc: string; ver: string; env: string; prod?: boolean; type: string; title: string; why: string; href: string; acts: [string, string][]; by?: string; since?: string; move?: Move };
export type AttInput = {
  agent: boolean;
  // who acts may change nothing (lib/session.svelte.ts viewOnly, U02): the served To do asks nothing of them, and their
  // Fix list is the problems their owners fix (problems.open); only the words say so
  viewOnly?: boolean;
  // RC02: the served rows of each part, the only source of what the model lists (pkg/facts todo.decide, todo.fix (or
  // problems.open for a view-only reader, fixKey) and todo.review over the same scope, which keep only the rows MayOf lets
  // the reader act on); the reads below only dress them. null: a part not read, or unknown, which lists nothing and is
  // said unknown
  served: Record<Group, readonly FactRow[] | null>;
  // the scope in words, as it reads next to every number ('the payments team', 'all teams')
  label: string;
  // the scope's open findings (the server's attention list, scoped)
  findings: AttRaw[];
  // the scope's services at their worst open finding, counted by the server (facts services.error, services.warning)
  services?: { errors: number; warnings: number; erring: string[] | null } | null;
  ownerOf?: (svc: string) => string;
  // the changes the promoter will not move on in scope, each with the check that keeps it
  waits: (Waits & { why: string; href: string })[];
  // promotions and other changes waiting for a person: the scope's and the signed-in person's own
  decisions: WaitingDecision[];
  drafts: { key: string; title: string; why: string; href: string; acts: [string, string][]; owner?: string }[];
  extra?: AttItem[];
  // the served Review (pkg/facts todo.review): known with what the previews the signed-in person asked for ask of them (its
  // preview rows, previewTodo.ts), or unknown when Pacto cannot tell it, which Review then says; none read when absent
  review?: { state: 'known'; previews: AttItem[] } | { state: 'unknown' };
  ciGap: { n: number; names: FactRow[] } | null;
  // which reads answered: the delivery read (Decide) and the attention list (Fix); both when absent
  known?: { decide: boolean; fix: boolean };
  // keys acted on in this tab and not read back yet: they leave every surface at once
  acted?: ReadonlySet<string>;
  // decisions this tab confirmed that sit in their Undo window, key -> verb: their row stays, counted, saying it is on its
  // way (sendingSaid) until the write answers; then acted takes it out of the rows and the count in the same render
  sending?: Readonly<Record<string, string>>;
  // the versions this person published in this tab ("svc@ver", data/mine.ts): their decisions come first (r4 C1)
  mine?: ReadonlySet<string>;
  // the signed-in person: a change the server says they proposed comes first too, after a reload as well (cold test 13 C8)
  me?: string;
  // the served decisions waiting over every decision the reader sees (pkg/facts decisions.waiting rows, "<ns>/<op> <service> <version> <environment>"; convergence
  // round 4, item 10): which waiting decisions count, a promotion a newer version of the same service replaces left out by
  // the server's own semver order (newestPromotions). null while it is read or when Pacto cannot tell: nothing is marked
  // replaced then, and nothing here orders versions itself
  decideRows?: readonly FactRow[] | null;
  // the scope holds no service (V09): nothing is listed or counted for it
  empty?: boolean;
  // orgEmpty: the whole installation holds no service yet (the served services fact over every team reads 0): Home draws
  // the organization's empty state with its first step, never a team's to-dos (crawl 2026-12-31: ?state=empty drew none)
  orgEmpty?: boolean;
};
const PROMOTE = 'delivery.pacto.trianalab.io/promote';
// cold test 17 C4: what a replaced decision says, the one line the To decide list and every Home item read: the newer
// version carries its changes, so nobody approves the older one first
// the one count rule of the to-do list (cold test 17 C16, U13 U36): a replaced decision is listed and marked but never counted,
// so the badge, Home's lead, To decide's count and the Decide + Fix + Review sum always add up
export const notReplaced = (x: { newer?: string }) => !x.newer;
export const replacedSaid = (newer: string) => `Replaced by ${newer}, which ships its changes too: no separate approval needed`;
// actionOf: what a person does about a finding, the words a Fix item leads with ('accept postgresql 17.0.0'); a finding
// with no action of its own reads its summary
export function actionOf(it: AttRaw): string {
  const p = it.provider?.label;
  if (it.code === 'SUCCESSOR_OUT_OF_RANGE' && p) return `accept ${p}${it.successor ? ' ' + it.successor : "'s next version"}`;
  if (it.category === 'lifecycle' && p) return `move off ${p} before it retires`;
  if (it.category === 'out-of-range' && p) return `accept the ${p} version that runs`;
  // R15-fields: the minimum is the item's served field (pkg/fleet AttentionItem.minScore), never read out of its reason
  // R17-03: it names the score it raises and the revision it is about (served score and entity), so it never reads as a
  // contradiction of a candidate whose declared readiness meets the same minimum ("raise readiness to 80" beside "100 meets 80")
  if (it.category === 'readiness') return `raise readiness${it.score != null ? ' from ' + it.score : ''}${it.minScore != null ? ' to ' + it.minScore : ''}${it.entity?.kind === 'revision' && it.entity.label ? ' in ' + it.entity.label : ''}`;
  const t = findingName(it);
  return t ? t[0].toLowerCase() + t.slice(1) : 'look at it';
}

// fixKey: the served fact a reader's Fix list is (RC02): todo.fix, the problems they may fix, or for a view-only reader,
// who may fix none, problems.open, the problems their owners fix
export const fixKey = (viewOnly: boolean | undefined) => (viewOnly ? 'problems.open' : 'todo.fix');
// the rows each part's membership is read with: the attention list's own limit, so the served set covers what it dresses
export const TODO_READ = 500;

// rowItem: a served row no read dresses yet (a row past the read's first page, a read on its way), drawn in its own words,
// so every list is its part's served rows whatever the reads answered (RC02: todo.decide '<ns>/<name> <service> <version>
// <environment>', a decision the server says the caller may answer, which offers its Approve; todo.fix the Fix's key;
// todo.review '<draft id> <kind> <name>', ladder:, preview: or review:ci)
export function rowItem(r: FactRow, group: Group): AttItem {
  if (group === 'decide') { const { key: k, ns, name, svc, ver, env } = decisionOfRow(r); return { key: k, group, svc, ver, env, title: `${[svc, ver].filter(Boolean).join(' ')} waits for a person at ${env}`, why: '', href: decisionHref(ns || name, name), acts: [[`approve:${k}`, 'Approve']] }; }
  if (group === 'fix') { const { key: k, svc } = fixOfRow(r); return { key: todoKeyOfRow('fix', r), group, svc, title: `${svc}: open its findings`, why: '', href: withQ(pathOf(), { drill: k, dp: '', df: '', dk: '' }), acts: [], keeps: keepsText(null) }; }
  const v = reviewOfRow(r);
  // the installation ladder proposal the reader may confirm (todo.review 'ladder:<digest>'): its one signed confirmation
  if (v.type === 'ladder') return { key: v.key, group, svc: '', title: 'Confirm the new environment', why: 'One signed confirmation adds it', href: '#/delivery', acts: [[v.key, 'Confirm']], owner: PLATFORM };
  // a preview the reader asked for (the server serves one only while it asks something: ready, or ending within the hour)
  if (v.type === 'preview') return previewItem(v.preview);
  if (v.type === 'ci') return { key: v.key, group, svc: '', title: 'Add the CI step to the repositories with a contract', why: 'Pacto checks every push once the repository runs it', href: hrefFor('/sources/repositories', { rf: 'gap' }), acts: [] };
  // R11-01: the services in scope Pacto found running with no contract: the only one opens its declare door, several open
  // Home's found-running lens (how many is the lens's own figure: a to-do title carries no count, one figure one place)
  if (v.type === 'found') return v.svcKey ? { key: v.key, group, svc: v.name, title: `Declare ${v.name}, which Pacto found running with no contract`, why: FOUND_WHY, href: declareHref({ name: v.name, key: v.svcKey }), acts: [] }
    : { key: v.key, group, svc: '', title: 'Declare the services Pacto found running with no contract', why: FOUND_WHY, href: hrefFor('/', { show: 'all', lens: 'inferred' }), acts: [] };
  const { kind, name } = draftOfRow(r);
  return { key: todoKeyOfRow('review', r), group, svc: '', title: `Review the draft: ${kind} ${name}`, why: '', href: draftHref({ kind, name }), acts: [] };
}

// dressingsOf: what the reads say about each item a served row may name, keyed as todoKeyOfRow reads the row: a Fix by its
// finding's served key (AttentionItem.fixKey), a decision by its operation, a draft by its id. A dressing lists nothing on
// its own: attentionOf lists the served rows, each in its dressing's words (rowItem's when none).
export function dressingsOf(i: Omit<AttInput, 'served'>): Map<string, AttItem> {
  const out = new Map<string, AttItem>();
  const add = (it: AttItem) => { if (!out.has(it.key)) out.set(it.key, it); };
  const decs = [...i.decisions.filter(isPromo), ...i.decisions.filter((d) => !isPromo(d))];
  for (const d of decs.filter(isPromo)) add({ key: d.key, group: 'decide', svc: d.svc, ver: d.ver, env: d.env, prod: d.prod, title: d.title, why: d.why, href: d.href, acts: d.acts, by: d.by, since: d.since, ...(d.move ? { move: d.move } : {}) });
  // a waiting change is a Decide item when a person can approve it; otherwise the Fix of its service says it keeps it waiting
  const decided = new Set(decs.filter(isPromo).map((d) => `${d.svc}\u0000${d.env}`));
  const waits = i.waits.filter((w) => !decided.has(`${w.svc}\u0000${w.env}`));
  for (const it of i.findings) {
    const f = findingOf(it, { ownerOf: i.ownerOf, waits });
    if (f.tri !== 'Problem') continue;
    const k = `fix:${f.pk}`;
    const prev = out.get(k);
    // one subject plus one action: two findings of one dimension of one service are one Fix; a waiting one wins
    if (prev) { if (!prev.finding?.waits && f.waits) out.set(k, { ...prev, keeps: keepsText(f.waits), finding: f, raw: it }); continue; }
    add({ key: k, group: 'fix', svc: f.svc, title: `${f.svc}: ${actionOf(it)}`, why: f.owner ? askedToFix(f.owner).replace(/\.$/, '') : '', href: itemHref(it), acts: [], keeps: keepsText(f.waits), finding: f, raw: it });
  }
  for (const d of decs) if (!isPromo(d)) add({ key: d.key, group: 'decide', svc: d.svc, ver: d.ver, env: d.env, prod: d.prod, op: d.type.split('/').pop(), title: d.title, why: d.why, href: d.href, acts: d.acts, by: d.by, since: d.since });
  for (const d of i.drafts) add({ ...d, group: 'review', svc: '' });
  for (const x of i.extra ?? []) add(x);
  if (i.review?.state === 'known') for (const x of i.review.previews) add(x);
  // R8-09 (RC52): the href is built by the target's parser (hrefFor): one repository opens its page, where Ask an agent
  // has the CI step; several open Data sources > Repositories filtered to those with no CI run
  if (i.ciGap?.n) add({ key: 'review:ci', group: 'review', svc: '', repos: i.ciGap.n, title: `Add the CI step to ${plural(i.ciGap.n, 'repository', 'repositories')} with a contract`, why: 'Pacto checks every push once the repository runs it', href: i.ciGap.n === 1 && i.ciGap.names[0] ? hrefFor(`/repositories/${pathOfRow(i.ciGap.names[0])}`) : hrefFor('/sources/repositories', { rf: 'gap' }), acts: [] });
  return out;
}
const isPromo = (d: { type: string }) => d.type === PROMOTE || !d.type;
const FOUND_WHY = 'A contract says who owns it and what it calls, so Pacto can check it';

// attentionOf is the attention query over what the data layer read. Agents get no count: null. RC02: its lists are its
// parts' served rows and nothing else, each row in what the reads say of it (dressingsOf) or in its own words (rowItem);
// a decision a newer version replaced, which no row names, stays right after the newer one, counted by nobody.
export function attentionOf(i: AttInput): Attention | null {
  if (i.agent) return null;
  const known = knownOf(i);
  if (i.empty || i.orgEmpty) return { label: i.label, items: [], decide: [], fix: [], review: [], known, pending: [], empty: true, ...(i.orgEmpty ? { orgEmpty: true } : {}) };
  const acted = i.acted ?? new Set<string>();
  const sending = i.sending ?? {};
  const dress = dressingsOf(i);
  const shown = (it: AttItem): AttItem => { const v = sending[it.key]; return v ? { ...it, acts: [], sending: sendingSaid(v) } : it; };
  const listed = (g: Group) => {
    const seen = new Set<string>();
    return (i.served[g] ?? []).flatMap((r) => { const k = todoKeyOfRow(g, r); if (acted.has(k) || seen.has(k)) return []; seen.add(k); return [shown(dress.get(k) ?? rowItem(r, g))]; });
  };
  // a newer version of the same service waiting anywhere replaces an older one (r4 C1). Which is replaced is the server's
  // (decisions.waiting leaves it out); the version that replaces it is the one the server keeps
  const promos = i.decisions.filter(isPromo);
  const served = i.decideRows ? i.decideRows.map(decisionOfRow) : null;
  const kept = new Set(served?.map((r) => r.key) ?? []);
  const keptVer = new Map(served?.map((r) => [r.svc, r.ver] as const) ?? []);
  const replacedBy = (d: { key: string; svc: string }) => (served && !kept.has(d.key) ? keptVer.get(d.svc) || 'a newer version' : '');
  // cold test 12 C5: a replaced decision is withdrawn: it offers no Approve (only Reject, which dismisses it) and counts
  // nothing, while its label says which version replaced it; one no served row names is listed beside the newer one
  const withdrawn = (x: AttItem, n: string): AttItem => { const { move: _, ...rest } = x; return { ...rest, acts: x.acts.filter(([id]) => !/^(approve|accept):/.test(id)), newer: n }; };
  const promoKeys = new Set(promos.map((d) => d.key));
  const decide0 = listed('decide').map((x) => (promoKeys.has(x.key) && replacedBy(x) ? withdrawn(x, replacedBy(x)) : x));
  const replaced = promos.flatMap((d): AttItem[] => {
    const n = replacedBy(d), x = dress.get(d.key);
    if (!n || !x || acted.has(d.key) || decide0.some((y) => y.key === d.key) || !decide0.some((y) => y.svc === d.svc && y.ver === n)) return [];
    return [shown(withdrawn(x, n))];
  });
  // To decide, one order for every surface (r4 C1): the person's own changes first (the server's proposer, or a version they
  // published in this tab), a replaced one last; between them a change only a person holds back before one a gate keeps,
  // nearest to production first, and within each the newest first (cold test 13 C8: from the server's data, never the tab's)
  const mine = i.mine ?? new Set<string>();
  const own = (x: AttItem) => mine.has(`${x.svc}@${x.ver}`) || samePerson(x.by, i.me);
  const rank = (x: AttItem) => (own(x) ? 0 : 100) + (x.newer ? 50 : 0) + (x.why.startsWith('Waiting for a person') ? 0 : 2) + (x.prod ? 0 : 1);
  const decide = [...decide0, ...replaced].sort((a, b) => rank(a) - rank(b) || (b.since ?? '').localeCompare(a.since ?? ''));
  // a Fix that keeps a release waiting comes first: it is what stops a change on its way to prod
  const fix = listed('fix').sort((a, b) => +(b.keeps !== keepsText(null)) - +(a.keeps !== keepsText(null)));
  const review = listed('review');
  const pending = promos.filter((d) => acted.has(d.key) && !replacedBy(d)).map((d): AttItem => ({ key: d.key, group: 'decide', svc: d.svc, ver: d.ver, env: d.env, prod: d.prod, title: d.title, why: d.why, href: d.href, acts: [] }));
  // R4-09 (RC60): a part Pacto could not read leaves the total unknown, never the sum of what answered (known, above)
  return { label: i.label, items: [...decide, ...fix, ...review], decide, fix, review, known, pending, ...(i.viewOnly ? { viewOnly: true } : {}) };
}

// The one sentence the to-do sum reads (W12 RC12): parts and total from the figure registry's one to-do selector
// (data/figures.ts todoFigs), so it never states a false sum. A view-only person counts nothing (the badge reads 0): their
// Fix list is what its owners fix, said as such. of: an entity page's slice of the reader's own work, read against the
// badge's figure ('1 of your 27'), the one number Your work shows on every page; a slice outside it names its own scope.
export function sumSaid(M: Pick<Attention, 'label' | 'viewOnly'>, v: Partial<Record<FigId, number | null>>, of: { own: number | null | undefined } | null = null): string {
  // R4-09 (RC60): a part Pacto could not read (null) is said unknown, and so is the sum; a part still on its way
  // (undefined) reads … as every figure being read does (factSaid), never unknown
  const w = (x: number | null | undefined) => (x === undefined ? '…' : x === null ? 'unknown' : String(x));
  // the Fix part is said in its population's words (FactDef.says), never a bare "Fix 15" beside the open problems' count
  const says = (k: 'todo.fix' | 'problems.open', x: number | null | undefined) => { const [one, many] = saysOf(k)!; return typeof x === 'number' ? plural(x, one, many) : `${w(x)} ${many}`; };
  const d = v['todo.decide'], f = says('todo.fix', v['todo.fix']), r = v['todo.review'], n = v['todo.view'];
  // RC02: a view-only reader's Fix is the served problems.open (fixKey), the list their rail draws under it
  if (M.viewOnly) return `${says('problems.open', v['problems.open'])} for their owners to fix: you have view-only access, so nothing waits for you`;
  if (n === undefined) return `To decide ${w(d)} + ${f} + Review ${w(r)} = … for ${M.label}`;
  if (n === null) return `To decide ${w(d)} + ${f} + Review ${w(r)}: the total for ${M.label} is unknown`;
  return `To decide ${w(d)} + ${f} + Review ${w(r)} = ${of && of.own != null && n < of.own ? `${n} of your ${of.own}` : `${n} for ${M.label}`}`;
}
// the order To decide reads in, stated beside it (W12): the rank attentionOf sorts by, in words
// inDecideOrder: the served To decide rows in the model's DECIDE_ORDER, as Fix reads its order: the set and its count stay the
// served fact's, so a row never moves under the reader once the fact lands; a replaced decision stays right after the newer
// one that ships it
export function inDecideOrder(rows: AttItem[], model: readonly AttItem[]): AttItem[] {
  const at = new Map(model.map((x, i) => [x.key, i]));
  const heads = rows.filter((x) => !x.newer).sort((a, b) => (at.get(a.key) ?? model.length) - (at.get(b.key) ?? model.length));
  const after = (h: AttItem) => rows.filter((y) => y.newer && y.svc === h.svc && y.newer === h.ver);
  return [...heads.flatMap((h) => [h, ...after(h)]), ...rows.filter((y) => y.newer && !heads.some((h) => y.svc === h.svc && y.newer === h.ver))];
}
export const DECIDE_ORDER = 'Your own changes first, then changes waiting for a person, nearest to production, newest first';

// deliverHref: where a link that delivers a version goes (r4 C1): the decision waiting for that version, in that
// environment first, else wherever it waits now; with none, the service's Stage page in that environment
export function deliverHref(A: Attention | null, svc: string, ver: string, env: string): string {
  const ds = (A?.decide ?? []).filter((x) => x.svc === svc && x.ver === ver);
  return (ds.find((x) => x.env === env) ?? ds[0])?.href ?? `#/stages/${encodeURIComponent(svc)}/${encodeURIComponent(env)}`;
}

// canvasHref opens a preview in the service builder on the service it runs (cold test 5 B3: the link names it, so one
// reopened after the preview ended still opens that service), at the one editor address (r4 M14), in the environment it
// previews from: the builder offers Open app, Extend, Discard and Publish
export const canvasHref = (name: string, service = '', from = '') => builderHref({ svc: service, env: from, preview: name });

// The parts of the one answer other pages list, never a new total: Delivery lists the rows of its own the answer holds
// (all of them while the answer is unread, and for an agent, who has none), the service page its own items.
export const partOf = <T extends { key: string }>(rows: T[], A: Attention | null): T[] => { if (!A) return rows; const ks = new Set(A.items.map((x) => x.key)); return rows.filter((r) => ks.has(r.key)); };
export const todoOf = (A: Attention | null, svc: string): AttItem[] => (A ? A.items.filter((x) => x.svc === svc) : []);
// What happens next after a publish (cold test 4, B1), one model for the builder, the service page and Delivery: the
// decision waiting for this version (or, with no version, the service's first), else the delivery still ahead of it.
// Publishing never delivers, so a published version always has a next step until it runs everywhere.
// acts: the step asks the reader to take an operation where it lands (Approve, Place), never to look or to ask someone: what
// the page draws as data-next-role, the role rule 7's landing check reads
export type Next = { text: string; href: string; act: string; acts: boolean };
// What publishing leaves to delivery (cold test 11 C20), the one sentence Review and the next step say: per environment the
// service runs in, what its Stage does with a new version, from the Stage's own status (takes: StageRow.takes, the server's
// delivery.Takes over its level and approval rule; R11-04, RC06): on its own, on its own when it breaks no consumer, once a
// person approves it, or when GitOps delivers it. An environment whose Stage reports none, or envs null (not known here), is
// said as the Stage's level decides, never as an approval the Stage may not ask for.
const TAKES: Record<string, (e: string) => string> = {
  own: (e) => `moves into ${e} on its own once its gates pass`,
  nonbreaking: (e) => `moves into ${e} on its own if it breaks no consumer, and otherwise waits for an approval there`,
  person: (e) => `waits for an approval into ${e}`,
  gitops: (e) => `reaches ${e} when GitOps delivers it, which Pacto only watches`,
};
export function deliverWords(envs: readonly string[] | null, takes: Readonly<Record<string, string>> = {}): string {
  if (envs && !envs.length) return 'Publishing does not deliver it: it runs nowhere until you choose where, and then each place you choose waits for an approval.';
  if (!envs) return 'Publishing does not deliver it: each environment\'s Stage then takes it as its level says, on its own or once a person approves it.';
  const known = envs.filter((e) => TAKES[takes[e]]), rest = envs.filter((e) => !TAKES[takes[e]]);
  const by = new Map<string, string[]>();
  for (const e of known) by.set(takes[e], [...(by.get(takes[e]) ?? []), e]);
  const parts = [...[...by].map(([t, es]) => TAKES[t](andList(es))), ...(rest.length ? [`goes into ${andList(rest)} as its Stage's level says`] : [])];
  return `Publishing does not deliver it: it then ${andList(parts)}.`;
}
// envs: where the service runs, when the caller knows it; none (a new service) makes choosing where the next step, the
// same words Review says before the publish (deliverWords), never a delivery that cannot happen (cold test 14 C13)
export function nextOf(A: Attention | null, svc: string, ver = '', envs?: readonly string[]): Next | null {
  // a version's next step is a promotion: an operation with no version (a restore) is decided, never "next"
  // R18-39: an approval in its undo window is the next step, on its way; then what follows it, never an older version
  const p = (A?.pending ?? []).find((x) => x.svc === svc && (!ver || x.ver === ver));
  const d = (A?.decide ?? []).filter((x) => x.svc === svc && !!x.ver && !x.newer && (!ver || x.ver === ver) && x.key !== p?.key)[0]; // a replaced decision is never next (the server's todo.decide)
  if (p) return { text: `Next: approving ${p.ver} into ${p.env}… then ${d ? `${d.ver} into ${d.env}` : `${p.ver} moves on to the next environment`}.`, href: p.href, act: `Approving ${p.ver} into ${p.env}…`, acts: false };
  if (d) return { text: `Next: ${d.acts.length ? 'approve' : 'a person approves'} ${d.ver || ver} into ${d.env}.`, href: d.href, act: d.acts.length ? `Approve ${d.ver || ver} into ${d.env}` : `See ${d.ver || ver} at ${d.env}`, acts: d.acts.length > 0 };
  // cold test 17 M4: the next step says what to do, never Review's "Publishing does not deliver it" a second time
  // R17-09 (RC21): where a service runs is the platform's map, at the platform's level: a person on team platform places it
  // on their Path to production; anyone else is told who does it and reaches them through their page, never sent down to
  // a platform page they can only read
  if (envs && !envs.length) return actor().teams.some((t) => sameOwner(t, PLATFORM))
    ? { text: `Next: place ${svc} on the Path to production. It runs nowhere until you do, and each place you choose waits for an approval.`, href: '#/build/path', act: `Place ${svc} on the Path to production`, acts: true }
    : { text: `Next: ${teamSaid(PLATFORM)} places ${svc} on the Path to production. It runs nowhere until they do; ask them through their page.`, href: teamHref(PLATFORM), act: `Ask ${teamSaid(PLATFORM)} to place ${svc}`, acts: false };
  if (!ver) return null;
  return { text: `Next: deliver ${ver}. ${deliverWords(null).replace(/\.$/, '')}; it shows up on ${possessive(svc)} page and in Delivery.`, href: `#/services/${encodeURIComponent(svc)}`, act: `Follow ${ver} to production`, acts: false };
}

// ── the reads ──
export type Sq = { scope?: 'me' | 'teams' | 'fleet'; teams?: string };
const verOf = (d: Pick<Dec, 'toVersion'>) => d.toVersion ?? '';
// where a change waits, as a person names it: the environment of its Stage, never a digest (it stays on the decision page)
// envOf: the environment the delivery read names for a Stage (namespace, stage); the Stage's namespace when it names none
export type EnvOf = (ns: string, stage: string) => string;
const waitingTitle = (d: Pick<Held, 'service' | 'toVersion' | 'type'>, env: string) =>
  (d.type === PROMOTE || !d.type ? `Approve ${d.service ?? ''} ${d.toVersion ?? ''} to ${env}` : `Approve ${opAsk(d.type, `${d.service ?? ''}${d.toVersion ? ' ' + d.toVersion : ''}`)} in ${env}`).replace(/\s+/g, ' ').trim();

// waitWhy: why a change waits, in one short line. A check that keeps it names the check in words ('Error budget: 12%
// left'); a change only a person may move on says so, whether an agent raised it, and who is asked.
export function waitWhy(d: Pick<Held, 'question' | 'reason' | 'owners' | 'toVersion'>): string {
  const q = d.question || d.reason || '';
  if (GATE_ID.test(q)) return questionWords(q, verOf(d)).replace(/\.? Approve [^?]*\?$/, '');
  const who = d.owners?.length ? ` Asked of ${teamsSaid(d.owners)}.` : '';
  return `Waiting for a person${/did not raise|\bagent\b/i.test(q) ? ': an agent raised it' : ''}.${who}`;
}

// decisionsOf words the waiting changes the server lists: the reader's inbox (each one the promoter would count their
// decision on) and the scope's changes on their way (in flight), each change once. Whether one offers Approve and Reject
// is the server's answer per change (mayDecide: the inbox lists it), never decided here; which of them count, and which a
// newer version replaces, is the served decisions.waiting (attentionOf, decideRows).
// prodOf: whether the server marks an environment production (the environments answer's environmentTiers, R15-fields)
export function decisionsOf(inflight: Pick<DeliveryInflight, 'decisions'> | null, inbox: Pick<DeliveryInbox, 'held'> | null, envOf: EnvOf = (ns) => ns, prodOf: (env: string) => boolean = () => false): WaitingDecision[] {
  const all = new Map<string, WaitingDecision>();
  const put = (d: Pick<Held, 'namespace' | 'name' | 'service' | 'stage' | 'toVersion' | 'type' | 'question' | 'reason' | 'owners' | 'actor' | 'since'> & Partial<Pick<Held, 'to' | 'from' | 'fromVersion'>>, may: boolean) => {
    const k = decisionKey(d.namespace, d.name); if (all.has(k)) return;
    const env = envOf(d.namespace, d.stage) || d.namespace;
    all.set(k, { key: k, svc: d.service ?? '', ver: verOf(d), env, prod: prodOf(env), type: d.type ?? '', title: waitingTitle(d, env), why: waitWhy(d), href: decisionHref(d.namespace, d.name),
      // home: decide (the To do's decision acts feed its agent prompt; its row's button opens the decision page)
      acts: may ? [[`approve:${k}`, 'Approve'], [`hold:${k}`, 'Reject']] : [], by: d.actor ?? '', since: d.since ?? '',
      ...(d.to ? { move: { namespace: d.namespace, name: d.name, service: d.service, stage: d.stage, to: d.to, from: d.from, toVersion: d.toVersion, fromVersion: d.fromVersion } } : {}) });
  };
  for (const h of inbox?.held ?? []) if (!h.readOnly) put(h, true);
  for (const d of inflight?.decisions ?? []) if (!d.readOnly) put(d, d.mayDecide);
  return [...all.values()];
}

// draftsOf: one Review item per draft the viewer may publish; an agent's draft asks for a review, a person's for a sign-off,
// each titled by what it changes (draftWords). A draft the server says they may not publish (cold test 12 B8: their own, or a
// block they may not publish) is not theirs to review and counts nothing (C4)
export function draftsOf(l: BlockDraftList | null, hrefOf: (d: Draft) => string) {
  return (l?.drafts ?? []).filter((d) => !d.notPublishable).map((d) => ({
    key: `draft:${d.id}`, title: `${d.actorClass === 'agent' ? `Review ${possessive(actorWord(d.author).replace(/ \(agent\)$/, ''))} draft` : 'Sign off'}: ${draftTitle(d)}`,
    why: `Planned by ${actorWord(d.author)}; nothing is applied until a person publishes it`, href: hrefOf(d),
    acts: [[`draft-publish:${d.id}`, 'Review and publish'], [`draft-withdraw:${d.id}`, 'Withdraw']] as [string, string][], owner: draftOwner(d),
  }));
}

// a blocked Stage's wait: the server's step evaluation names the failing gate and its reason ("readiness 50 below 80")
export function waitsOf(blocked: readonly Blocked[]): AttInput['waits'] {
  return blocked.flatMap((b) => {
    const v = blockedFail(b); if (!v) return [];
    return [{ svc: b.service, ver: b.candidate ?? '', env: b.environment, dim: blockedDim(b), why: v.reason || v.rule, href: `#/stages/${encodeURIComponent(b.service)}/${encodeURIComponent(b.environment)}` }];
  });
}

// readInput reads everything the attention query needs for one scope; every read is cached per snapshot and shared with
// Home and Delivery, so they draw from the same answers.
// service: one service's part of that scope (its page's to-do list): its findings are read for it alone, never filtered
// out of a team's first page, and the scope's CI gap (a Home line) is not read
export async function readInput(sq: Sq, label: string, service?: string): Promise<AttInput> {
  const sk = `${sq.scope ?? ''}:${sq.teams ?? ''}`;
  const [{ readRaw, readCaller, DLV_PART }, { frame }] = await Promise.all([import('./api/delivery.ts'), import('./frame.svelte.ts')]);
  // V09 RC32: a team scope reads whether it holds any service; the person's own inbox joins only their own scope, so another
  // team's page never lists their decisions
  const team = sq.scope === 'teams' && !service ? sq.teams ?? '' : '';
  const own = !team || scope.teams.some((t) => sameTeam(ownerKey(t), team));
  const factScope = service ? { service } : factScopeOf(sq);
  // RC02: each part's served rows are what the model lists (membership), read whole up to the attention list's own limit
  const part = (key: string) => soft(factNow(key, { ...factScope, rows: TODO_READ })).then((f) => (f?.state === 'known' ? f.rows : null));
  const [caller, att, raw, drafts, gap, held, dec, viewOnly, rev, sDecide, sFix, every] = await Promise.all([
    readCaller(),
    soft(service ? cached(`attention:svc:${service}`, () => api.fleetAttention({ service, limit: TODO_READ })) : cached(`attention:${sk}`, () => api.fleetAttention({ ...sq, limit: TODO_READ }))),
    soft(readRaw(sq)),
    soft(cached('attention:drafts', () => api.blockDrafts({}))),
    // R11 item 18: the CI gap is the served todo.repositories (pkg/facts: the repositories in scope with no CI run), the one
    // figure the CLI and MCP summaries print, never a raw entity read's total
    service ? null : soft(factNow('todo.repositories', factScope)),
    team && !own ? soft(cached(`attention:held:${sk}`, () => api.fleetEntities({ kinds: ['service'], viewScope: sq.scope, teams: sq.teams, limit: 1 }))) : null,
    // (convergence round 4, item 10) the served decisions waiting over every decision the reader sees (a decision in their
    // inbox on another team's service included): which decisions count, the ones a newer version replaces left out. The
    // fleet's decisions.waiting, never the reader's To decide, which lists only what they may decide (RC02)
    soft(factNow('decisions.waiting', EVERY_TEAM)),
    viewOnlyNow(),
    // the served Review (pkg/facts todo.review) of the same scope: its rows are what Review lists, the previews that ask
    // something of the reader among them, never a client list of the temporary environments
    part('todo.review'),
    part('todo.decide'),
    viewOnlyNow().then((v) => part(fixKey(v))),
    // the installation's services over every team (the served services fact): none at all is the organization's empty state
    service ? null : soft(factNow('services', EVERY_TEAM)),
  ]);
  // the Review's previews, only when Pacto tells it: one it cannot tell stays unknown (its served figure reads unknown and
  // Review says so), never no preview
  const review: AttInput['review'] = rev ? { state: 'known', previews: rev.filter((r) => previewOfRow(r)).flatMap((r) => previewRow(r) ?? []) } : { state: 'unknown' };
  const dp = decisionPart(raw, own, DLV_PART);
  return {
    agent: caller?.class === 'agent', label, viewOnly,
    served: { decide: sDecide, fix: sFix, review: rev },
    findings: att?.items ?? [],
    services: att?.services ?? null,
    waits: waitsOf(raw?.blocked ?? []),
    empty: !!held && !held.total,
    orgEmpty: every?.state === 'known' && !every.total,
    decisions: dp.decisions,
    drafts: draftsOf(drafts, draftHref),
    extra: raw?.inbox?.ladder?.canConfirm && raw.inbox.ladder.proposal?.length && !raw.inbox.ladder.unread
      ? [{ key: `ladder:${raw.inbox.ladder.proposalDigest}`, group: 'review', svc: '', title: `Confirm the new environment ${raw.inbox.ladder.proposal.map((r) => r.name).join(', ')}`, why: 'One signed confirmation adds it', href: '#/delivery', acts: [[`ladder:${raw.inbox.ladder.proposalDigest}`, 'Confirm']], owner: PLATFORM }] : [],
    review,
    ciGap: gap?.state === 'known' ? { n: gap.total, names: gap.rows } : null,
    // R4-09 (RC60): the decisions are known only when the inbox and the changes on their way both answered
    // (an installation that runs no delivery engine has no decisions, which is none, not unknown)
    known: { decide: dp.known ?? frame.caps?.delivery !== true, fix: !!att },
    mine: mineSet(), me: caller?.user ?? '',
    decideRows: dec?.state === 'known' ? dec.rows : null,
  };
}

// decisionPart (R11-16, RC02): the decisions of one attention input from one delivery read, the one assembly every Home's
// To decide and the approvers' check read: the changes on their way, the reader's inbox only when inbox, each decision's
// environment and whether the decisions are known (null: no read)
type RawRead = Awaited<ReturnType<typeof import('./api/delivery.ts').readRaw>>;
function decisionPart(raw: RawRead | null, inbox: boolean, part: { inbox: string; inflight: string }) {
  return {
    decisions: decisionsOf(raw?.inflight ?? null, inbox ? raw?.inbox ?? null : null, (ns, st) => raw?.all?.find((r) => r.namespace === ns && r.stage === st)?.environment ?? '', (e) => prodEnv(e, raw?.env.environmentTiers)),
    known: raw ? !raw.missing.some((m) => m === part.inbox || m === part.inflight) : null,
  };
}

// waitsInToDecide (R11-16, RC02; convergence round 4, item 10): whether a decision is in the To decide of the teams asked to
// approve it: its key is among the rows of each team's served decisions.waiting (pkg/facts, the decisions that team's people
// read in their To decide), so a paused, stopped, replaced or concluded decision is in no team's To decide and no sentence
// claims it is. Never todo.decide, which lists only what the reader may decide themselves.
export async function waitsInToDecide(key: string, teams: readonly string[]): Promise<boolean> {
  for (const t of teams) {
    const f = await soft(factNow('decisions.waiting', { team: ownerKey(t) }));
    if (f?.state === 'known' && f.rows.some((r) => decisionOfRow(r).key === key)) return true;
  }
  return false;
}

// ── the store: the current scope's answer, and what this tab acted on ──
// acted keys leave every surface in the same render: the store derives from them synchronously
// change: what the last change of the count added and removed, in words (cold test 16 C14: the badge went 27, 28, 27, 29
// with no word); '' before the count first changes in a scope
// own: the reader's own scope's answer when the page shows another (W11 RC32), so the badge never follows a page's filter
// osk: the key of the reader's own scope, so the badge reads the page's answer only while it is that scope's
export const att = $state<{ input: AttInput | null; acted: string[]; sending: Record<string, string>; sk: string; change: string; own: AttInput | null; osk?: string }>({ input: null, acted: [], sending: {}, sk: '', change: '', own: null });
// countChange: what joined and what left the to-do count between two answers of one scope, by title
export function countChange(was: readonly AttItem[], now: readonly AttItem[]): string {
  const add = now.filter((x) => !was.some((y) => y.key === x.key)), gone = was.filter((x) => !now.some((y) => y.key === x.key));
  if (!add.length && !gone.length) return '';
  // (convergence round 4, item 7) the change is said by what changed, never a count of it: the served todo.view beside it is
  // the figure, and this line only names the items
  const said = (xs: AttItem[]) => xs.slice(0, 3).map((x) => x.title).join('; ') + (xs.length > 3 ? '; and more' : '');
  return [add.length ? `Added: ${said(add)}` : '', gone.length ? `Done or gone: ${said(gone)}` : ''].filter(Boolean).join('. ');
}
const itemsOf = (i: AttInput | null) => (i ? attentionOf({ ...i, acted: new Set(att.acted), sending: att.sending })?.items ?? [] : []);
export function markActed(key: string) { refreshFacts('todo.'); if (!att.acted.includes(key)) { const was = itemsOf(att.input); att.acted = [...att.acted, key]; att.change = countChange(was, itemsOf(att.input)) || att.change; } }
export function unmarkActed(key: string) { att.acted = att.acted.filter((k) => k !== key); refreshFacts('todo.'); }
// a decision in its Undo window (markSending) and once it answers, written, refused or undone (unmarkSending)
export function markSending(key: string, verb: string) { att.sending = { ...att.sending, [key]: verb }; }
export function unmarkSending(key: string) { if (key in att.sending) { const { [key]: _, ...rest } = att.sending; att.sending = rest; } }
// what a decision inside the undo window says, everywhere it shows: on its way, nothing signed yet
export const sendingSaid = (verb: string) => `Your ${({ hold: 'rejection', withdraw: 'withdrawal', accept: 'acceptance' } as Record<string, string>)[verb] ?? 'approval'} sends when the Undo window closes; nothing is signed yet`;
// the current scope's attention; null while unread, and for agents
export function attention(): Attention | null { return att.input && attentionOf({ ...att.input, acted: new Set(att.acted), sending: att.sending }); }
// badge: the reader's own to-dos, the one number the Home badge reads on every page whatever the page shows (W11 RC32)
// the badge reads the reader's own answer, or the page's while the page shows that same scope; never another scope's answer,
// not even for the moment the own read is on its way (W11 RC32: 27 read 58 on Everything until it landed)
export function badge(): Attention | null { const i = att.own ?? (att.osk == null || att.sk === att.osk ? att.input : null); return i && attentionOf({ ...i, acted: new Set(att.acted), sending: att.sending }); }
// newTodoNote: what a preview to-do that joins the count says, wherever the person is (cold test 2, M13: the Home badge
// went up by one with no word). Only a to-do this read created is announced: the first read of a scope announces nothing,
// and one this browser already saw (shown, kept across page loads) never again (cold test 5, C7: it came back on every
// page load, as a read that missed it once made it look new on the next)
export function newTodoNote(was: readonly AttItem[] | null, now: readonly AttItem[], shown: ReadonlySet<string> = new Set()): string {
  if (!was) return '';
  const fresh = now.filter((x) => !shown.has(x.key) && !was.some((y) => y.key === x.key));
  return fresh.length ? `New to-do on Home: ${fresh.map((x) => x.title).join('; ')}` : '';
}
// the to-dos this browser has seen, so each is announced once across page loads
const SHOWN = 'pacto-todos-shown';
export const shownTodos = (): Set<string> => { try { const v = JSON.parse(localStorage.getItem(SHOWN) || '[]'); return new Set(Array.isArray(v) ? v : []); } catch { return new Set(); } };
// ponytail: the last 50 keys; a to-do older than fifty others is long gone
const seeTodos = (keys: string[]) => { try { localStorage.setItem(SHOWN, JSON.stringify([...new Set([...shownTodos(), ...keys])].slice(-50))); } catch { /* storage off: once per page */ } };
// keepKnown: a read that failed this poll keeps what the last poll of the same scope read, so the count moves only when an
// answer changes, never because one read missed (cold test 3, M21: the badge flipped between 28 and 29)
export function keepKnown(prev: AttInput, next: AttInput): AttInput {
  const pk = knownOf(prev), nk = knownOf(next);
  return { ...next,
    ...(nk.fix ? {} : { findings: prev.findings }),
    ...(nk.decide ? {} : { waits: prev.waits, decisions: prev.decisions, decideRows: prev.decideRows }),
    ...(nk.review ? {} : { review: prev.review }),
    // a part whose served rows a poll missed keeps the last poll's rows, as its reads do
    served: { decide: next.served.decide ?? prev.served.decide, fix: next.served.fix ?? prev.served.fix, review: next.served.review ?? prev.served.review },
    ciGap: next.ciGap ?? prev.ciGap,
    known: { decide: nk.decide || pk.decide, fix: nk.fix || pk.fix } };
}
// loadAttention reads the scope the address shows into the store (the frame calls it on every poll)
let seq = 0;
export async function loadAttention(sq: Sq, label: string) {
  const my = ++seq; const read = await readInput(sq, label);
  if (my !== seq) return;
  const sk = `${sq.scope ?? ''}:${sq.teams ?? ''}`;
  const input = att.input && att.sk === sk ? keepKnown(att.input, read) : read;
  // a key read back as gone is no longer pending; one still listed stays hidden until it leaves the answers
  const live = new Set([...input.decisions.map((d) => d.key), ...input.drafts.map((d) => d.key)]);
  att.acted = att.acted.filter((k) => live.has(k));
  // the preview to-dos of the list Home reads (the same answer as the badge), before and after this read
  const todos = (i: AttInput) => attentionOf({ ...i, acted: new Set(att.acted), sending: att.sending })?.review.filter((x) => x.key.startsWith('preview:')) ?? [];
  const now = todos(input);
  const note = newTodoNote(att.input && att.sk === sk ? todos(att.input) : null, now, shownTodos());
  seeTodos(now.map((x) => x.key));
  if (note) toast(note, { ms: 6000, href: '#/' });
  const ch = att.input && att.sk === sk ? countChange(itemsOf(att.input), itemsOf(input)) : '';
  att.input = input; att.change = att.sk === sk ? ch || att.change : ''; att.sk = sk;
}
// refreshAttention reads the attention of the scope attScope names, once the session's teams are known
export async function refreshAttention() {
  const [{ attScope, ownScope }, { scopeReady }] = await Promise.all([import('./api/home.ts'), import('./frame.svelte.ts')]);
  await scopeReady;
  const [sq, label] = attScope(), [osq, olabel] = ownScope();
  const sk = (q: Sq) => `${q.scope ?? ''}:${q.teams ?? ''}`;
  att.osk = sk(osq);
  await Promise.all([loadAttention(sq, label).catch(() => {}),
    sk(sq) === sk(osq) ? (att.own = null) : readInput(osq, olabel).then((i) => { att.own = i; }, () => {})]);
}
// the scope's words next to every number
export const teamLabel = (teams: string[]) => (teams.length ? andList(teams.map(teamSaid)) : 'all teams');
