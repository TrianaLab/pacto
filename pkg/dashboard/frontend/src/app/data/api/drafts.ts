// Pending agent drafts (#600 M15a, from the HTTP MCP drafts of wave 8): what an agent planned over /mcp waits in Needs you
// for a person. Review and publish plans it again for the person and publishes it signed by their fresh login on a shared
// dashboard; Withdraw closes it so nobody publishes it. Restricted views stay restricted: the server lists only the drafts
// whose blocks the viewer's view holds and counts the rest.
import { api, type BlockDraftList, type BlockPlan } from '../../../lib/api.ts';
import { hostSignsIn, session } from '../../../lib/session.svelte.ts';
import { actions, type Done } from '../../kit/acting.ts';
import type { ActionPlan } from '../../kit/prompts.ts';
import { localStamp, plural } from '../../kit/kit.ts';
import { toast } from '../../ui.svelte.ts';
import { forget } from '../core.ts';
import { actorWord, samePerson } from '../../../lib/format.ts';
import { live } from '../../../lib/live.svelte.ts';
import type { NeedsYou } from './delivery.ts';
import { write, pendingAll, waits, type Pending } from '../write.ts';
import { resultOf, planDeltas, planCode, type Delta } from '../changeFlow.ts';
import { markActed } from '../attention.svelte.ts';
import { personLine, refusalOf } from '../errors.ts';
import { draftTitle, draftCredit, withdrawnSaid, draftOwner } from '../draftWords.ts';
import type { AskedRow } from './delivery.ts';
// the refusal table loads when a refusal arrives: this module is in the first load
const said = () => import('../refusal.ts');

type Draft = NonNullable<BlockDraftList['drafts']>[number];
export { draftTitle, draftCredit };

// the drafts last listed, by id: the review dialog names and credits a draft as its row did, whichever page listed it
const listed = new Map<string, Draft>();
// a dashboard with no drafts store answers 404; any other failure leaves the drafts unknown, never "none pending"
// R9-09 (RC03): the one pending read. What the server's drafts store lists, plus every proposal the one write path filed
// that waits for someone and lives in another store (an accepted offering's draft-<n>, an acceptance draft, a new
// service's draft, a publish saved as a draft for its owners): each is a row of the same list, on the object the write
// named (write.ts Obj), so Pending drafts, Waiting for review, Build, the catalog, Needs you and Waiting all list it and
// none offers it again. A row the server lists itself (an ask, a draft id) or a decision Delivery lists (an operation) is
// never added twice.
export const readDrafts = (): Promise<BlockDraftList | null> => Promise.resolve().then(() => api.blockDrafts({})).then((l) => withFiled(l), () => null);
export type FiledDraft = Draft & { filed: true };
export const FILED = 'filed:';
export const isFiled = (d: Draft): d is FiledDraft => (d as Partial<FiledDraft>).filed === true;
// filedRows: the proposals the write path filed that l does not list, as draft rows by me
export function filedRows(l: BlockDraftList | null, me = session.data?.user ?? '', filed: readonly Pending[] = pendingAll()): FiledDraft[] {
  const has = new Set((l?.drafts ?? []).map((d) => `${d.kind}:${d.name ?? ''}`));
  const iso = (t: number) => new Date(t).toISOString();
  return filed.filter((p) => waits(p) && !p.draft && !p.oper && !has.has(`${p.kind}:${p.name}`))
    .map((p) => ({ id: FILED + p.id, kind: p.kind, name: p.name, author: me, authorSource: 'local', actorClass: 'person', intentDigest: '', notPublishable: `it waits for ${p.who} to accept it`, createdAt: iso(p.at), expiresAt: iso(p.at + 86_400_000), filed: true }) as FiledDraft);
}
export function withFiled(l: BlockDraftList): BlockDraftList {
  const out = { ...l, drafts: [...filedRows(l), ...(l.drafts ?? [])] };
  for (const d of out.drafts) listed.set(d.id, d);
  return out;
}

const what = (d: Pick<Draft, 'kind' | 'name'>) => `${d.kind}${d.name ? ' ' + d.name : ''}`;
// The page that lists a draft beside what it changes (kit/PendingDrafts), with the same Review and publish and Withdraw as
// Needs you, so a draft's link always opens a page that shows it (#600 M15l): a service, an offering, a golden path, an
// interface and an adapter open their own; settings and agent access open Settings, a source Data sources; every other
// kind (a gate, a ladder, a placement, a kind Pacto does not know yet) opens Build, which lists them.
// an offering and a golden path are changed on their Build page (#600 M16 phase 13b-2), so their drafts are listed there
const PAGE: Record<string, string> = { service: '#/services/', offering: '#/build/offer/', 'golden-path': '#/build/golden-paths/', interface: '#/interfaces/', adapter: '#/adapters/' };
const OWNER: Record<string, string> = { settings: '#/settings', 'agent-access': '#/settings/agents', source: '#/sources' };
// R5-02: a new service started from a golden path has no page of its own until it publishes, so Build lists its draft
export const ownPage = (d: Pick<Draft, 'kind' | 'name'> & { origin?: string }) => (d.origin ? '' : d.name && PAGE[d.kind] ? PAGE[d.kind] + encodeURIComponent(d.name) : '');
export const draftHref = (d: Pick<Draft, 'kind' | 'name'> & { origin?: string }) => ownPage(d) || OWNER[d.kind] || '#/build';
// the draft kinds a page with no object of its own lists (Settings, Data sources), from OWNER
// BUILD_DRAFTS: the served drafts scope of Build's list, every kind but those another page lists (pkg/facts draftIn)
const BUILD_HOME = draftHref({ kind: '', name: '' });
export const BUILD_DRAFTS = '!' + [...Object.keys(PAGE).filter((k) => !PAGE[k].startsWith(BUILD_HOME)), ...Object.keys(OWNER)].join(',');
export const draftKindsAt = (page: string) => Object.keys(OWNER).filter((k) => OWNER[k].split('?')[0] === page);
const hrefOf = draftHref;


// One Needs-you line per draft the person may publish, newest first, as the server orders them; the drafts the view hides
// are counted on the last. A draft the server says they may not publish (cold test 12 B8: their own, or a block they may not
// publish) is never theirs to decide: their own waits on others (draftAsked) and the rest is listed on its page only, so no
// count says it needs them (C4).
export function draftNeeds(l: BlockDraftList | null): NeedsYou[] {
  const all = l?.drafts ?? [];
  for (const d of all) listed.set(d.id, d);
  const ds = all.filter((d) => !d.notPublishable);
  return ds.map((d, i) => ({
    key: `draft:${d.id}`, title: `${draftTitle(d)}: ${d.actorClass === 'agent' ? "an agent's draft" : 'a draft'} to review`, held: false, href: hrefOf(d),
    // an agent's service account reads in words (actorWord)
    ev: `${up(draftCredit(d.actorClass === 'agent' ? { ...d, author: actorWord(d.author) } : d))} and never applied; a person reviews and signs it before ${localStamp(d.expiresAt)}` +
      (i === ds.length - 1 && l?.hidden ? `. ${plural(l.hidden, 'more draft')} you may not see` : ''),
    acts: [[`draft-publish:${d.id}`, 'Review and publish'], [`draft-withdraw:${d.id}`, 'Withdraw']],
  }));
}
// The person's own drafts, waiting on whoever may publish them: Waiting lists them beside the decisions they asked for.
export function draftAsked(l: BlockDraftList | null, me: string): AskedRow[] {
  return (l?.drafts ?? []).filter((d) => d.notPublishable && samePerson(d.author, me))
    .map((d) => ({ key: `draft:${d.id}`, title: draftTitle(d), why: `Waits for review: ${d.notPublishable}`, href: hrefOf(d) }));
}

const plans = new Map<string, BlockPlan>();

const up = (x: string) => x[0].toUpperCase() + x.slice(1);
// a draft is named by its title, never by its id (cold test 14 B2): the id is the server's handle, which people never see
const named = (id: string) => { const d = listed.get(id); return d ? draftTitle(d) : 'this draft'; };
// the team a draft is asked of (its served owner), the one the Needs-you acts ask too (attention.svelte.ts)
const ownerOf = (id: string) => draftOwner(listed.get(id) ?? {});
const whyOf = (id: string) => (listed.get(id)?.actorClass === 'person' ? 'Who proposes never decides: a person who may publish it reviews it and signs it.' : 'An agent never publishes: a person reviews its draft and signs it.');
async function publishPlan(id: string): Promise<ActionPlan> {
  let p: BlockPlan;
  try { p = await api.blockDraftPlan(id); } catch (e) {
    const bp = (e as { blockPlan?: BlockPlan }).blockPlan;
    const r = bp?.refusals?.[0];
    return { title: `Publish: ${named(id)}`, owner: ownerOf(id), plan: [], impact: '', why: whyOf(id), signed: true, done: 'Published',
      refused: (await said()).refusalLine(r ?? refusalOf(e)), facts: bp?.intentDigest ? [['Intent digest', bp.intentDigest]] : undefined };
  }
  plans.set(id, p);
  const d = listed.get(id);
  const r = p.refusals?.[0];
  const fresh = !!p.signTicket || hostSignsIn();
  // the draft opens on what it changes, before and after, against the revision it was planned on, which the server answers
  // (cold test 12 B5, 15 B2); a draft with none starts a block (every field is new) or changes a document published elsewhere
  const deltas = planDeltas(p);
  return {
    title: `Approve and publish: ${d ? draftTitle(d) : `${p.kind}${p.name ? ' ' + p.name : ''}`}, ${d ? draftCredit(d) : 'a draft'}`, owner: ownerOf(id), deltas, code: planCode(p),
    plan: ['Pacto planned the change again for you; publishing refuses it if it moved since', fresh ? 'It publishes signed by your fresh login' : 'It saves a draft you accept with your own signature',
      ...(p.impact ?? []).map((a) => `${a.service}: ${a.why}`)],
    impact: p.grade ? `graded ${p.grade} against what is published` : '',
    why: whyOf(id), signed: true, done: 'Published',
    facts: [['Intent digest', p.intentDigest ?? ''], ...(personLine(p) ? [['Needs a person', personLine(p)] as [string, string]] : [])],
    // the one permission check (cold test 12 B8): what the server refuses is refused here, the reason in words
    refused: d?.notPublishable || (r ? (await said()).refusalLine(r) : undefined),
  };
}

const withdrawPlan = (id: string): ActionPlan => ({
  title: `Withdraw: ${named(id)}`, owner: ownerOf(id), plan: ['The draft closes; nobody publishes it', withdrawnSaid(listed.get(id)?.author)], impact: '',
  why: 'You may withdraw a draft your view holds.', signed: false, done: 'Withdrawn',
});

const refresh = () => { forget(); live.tick++; };

// What a pending draft changes against the published revision, for whoever opens it from its card (cold test 14 B1): the
// proposer and the reviewer read the same planDeltas the review dialog shows. A draft Pacto cannot plan again says why.
export async function draftChanges(id: string): Promise<{ deltas: Delta[]; code: string; refused: string }> {
  try { const p = await api.blockDraftPlan(id); return { deltas: planDeltas(p), code: planCode(p), refused: '' }; } catch (e) {
    const r = (e as { blockPlan?: BlockPlan }).blockPlan?.refusals?.[0];
    return { deltas: [], code: '', refused: r?.message ?? (e as Error).message };
  }
}

async function publish(id: string): Promise<Done> {
  // the one write path reads the published revision back before anything says Published (data/write.ts)
  const { result: r, visible } = await write('blockDraftPublish', id);
  plans.delete(id); markActed(`draft:${id}`); refresh();
  // a draft that waits for a second signature is never said Published
  const res = r.ref ? resultOf({ ref: r.ref, draft: !!r.draft }, !visible) : null;
  // the server's answer says it waits for a second signature (draft); it reads Published only once it is read back
  return { said: r.draft ? res?.text : undefined, receipt: res && !r.draft && visible ? res.ref : undefined };
}

async function confirmPublish(id: string): Promise<Done> {
  const p = plans.get(id);
  if (!p) throw new Error('plan the draft first');
  // every publish asks for a fresh sign-in first (data/freshSignIn.ts)
  const m = await import('../freshSignIn.ts');
  return (await m.publishSigned([p], () => publish(id))) ?? { said: m.NOT_SIGNED };
}

// installDrafts chains draft-publish:<id> and draft-withdraw:<id> in front of whatever plans the other actions.
let installed = false;
export function installDrafts() {
  if (installed) return;
  installed = true;
  const plan = actions.plan, confirm = actions.confirm;
  actions.plan = async (id) => (id.startsWith('draft-publish:') ? publishPlan(id.slice(14)) : id.startsWith('draft-withdraw:') ? withdrawPlan(id.slice(15)) : plan(id));
  actions.confirm = async (id) => {
    if (id.startsWith('draft-publish:')) return confirmPublish(id.slice(14));
    if (id.startsWith('draft-withdraw:')) { const t = named(id.slice(15)); await write('blockDraftWithdraw', id.slice(15)); markActed(`draft:${id.slice(15)}`); refresh(); return { receipt: `${t}: withdrawn` }; }
    return confirm(id);
  };
}
