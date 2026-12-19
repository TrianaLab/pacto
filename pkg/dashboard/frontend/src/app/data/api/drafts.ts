// Pending agent drafts (#600 M15a, from the HTTP MCP drafts of wave 8): what an agent planned over /mcp waits in Needs you
// for a person. Review and publish plans it again for the person and publishes it signed by their fresh login on a shared
// dashboard; Withdraw closes it so nobody publishes it. Restricted views stay restricted: the server lists only the drafts
// whose blocks the viewer's view holds and counts the rest.
import { api, type BlockDraftList, type BlockPlan } from '../../../lib/api.ts';
import { hostSignsIn } from '../../../lib/session.svelte.ts';
import { actions, type Done } from '../../kit/acting.ts';
import type { ActionPlan } from '../../kit/prompts.ts';
import { localStamp, plural } from '../../kit/kit.ts';
import { toast } from '../../ui.svelte.ts';
import { forget } from '../core.ts';
import { live } from '../../../lib/live.svelte.ts';
import type { NeedsYou } from './delivery.ts';
import { untilServed } from '../blockFlow.svelte.ts';
import { beforeAfter, publishedOf, resultOf } from '../changeFlow.ts';
import { markActed } from '../attention.svelte.ts';
import { personLine } from '../errors.ts';
import { andList } from '../../kit/kit.ts';
import { labelOf, inSentence } from '../../kit/SchemaForm.svelte';
import { whoSaid } from '../../../lib/session.svelte.ts';
import type { AskedRow } from './delivery.ts';

type Draft = NonNullable<BlockDraftList['drafts']>[number];

// a dashboard with no drafts store answers 404; any other failure leaves the drafts unknown, never "none pending"
export const readDrafts = (): Promise<BlockDraftList | null> => Promise.resolve().then(() => api.blockDrafts({})).catch(() => null);

const what = (d: Pick<Draft, 'kind' | 'name'>) => `${d.kind}${d.name ? ' ' + d.name : ''}`;
// The page that lists a draft beside what it changes (kit/PendingDrafts), with the same Review and publish and Withdraw as
// Needs you, so a draft's link always opens a page that shows it (#600 M15l): a service, an offering, a golden path, an
// interface and an adapter open their own; settings and agent access open Settings, a source Data sources; every other
// kind (a gate, a ladder, a placement, a kind Pacto does not know yet) opens Build, which lists them.
// an offering and a golden path are changed on their Build page (#600 M16 phase 13b-2), so their drafts are listed there
const PAGE: Record<string, string> = { service: 'services', offering: 'build/offer', 'golden-path': 'build/golden-paths', interface: 'interfaces', adapter: 'adapters' };
const OWNER: Record<string, string> = { settings: '#/settings', 'agent-access': '#/settings?open=set-agents', source: '#/sources' };
export const ownPage = (d: Pick<Draft, 'kind' | 'name'>) => (d.name && PAGE[d.kind] ? `#/${PAGE[d.kind]}/${encodeURIComponent(d.name)}` : '');
export const draftHref = (d: Pick<Draft, 'kind' | 'name'>) => ownPage(d) || OWNER[d.kind] || '#/build';
// the draft kinds a page with no object of its own lists (Settings, Data sources), from OWNER
export const draftKindsAt = (page: string) => Object.keys(OWNER).filter((k) => OWNER[k].split('?')[0] === page);
const hrefOf = draftHref;

// A draft's title says what it changes, from the fields the server lists (cold test 12 C18: two drafts read the same);
// its credit names who planned it, and says agent only when an agent did.
const fieldWord = (f: string) => inSentence(labelOf(f.replace(/^service\./, '').split('.')[0]));
export function draftTitle(d: Pick<Draft, 'kind' | 'name' | 'fields'>): string {
  const ws = [...new Set((d.fields ?? []).map(fieldWord))];
  return ws.length ? `Change ${andList(ws)} of ${what(d)}` : what(d);
}
export const draftCredit = (d: Pick<Draft, 'author' | 'actorClass'>) => (d.actorClass === 'agent' ? `an agent's draft, planned by ${d.author}` : `proposed by ${whoSaid(d.author)}`);
// the drafts last listed, by id: the review dialog names the draft as its row did
const listed = new Map<string, Draft>();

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
    ev: `${d.id}, ${draftCredit(d)} and never applied; a person reviews and signs it before ${localStamp(d.expiresAt)}` +
      (i === ds.length - 1 && l?.hidden ? `. ${plural(l.hidden, 'more draft')} you may not see` : ''),
    acts: [[`draft-publish:${d.id}`, 'Review and publish'], [`draft-withdraw:${d.id}`, 'Withdraw']],
  }));
}
// The person's own drafts, waiting on whoever may publish them: Waiting lists them beside the decisions they asked for.
export function draftAsked(l: BlockDraftList | null, me: string): AskedRow[] {
  return (l?.drafts ?? []).filter((d) => d.notPublishable && me && d.author === me)
    .map((d) => ({ key: `draft:${d.id}`, title: draftTitle(d), why: `Waits for review: ${d.notPublishable}`, href: hrefOf(d) }));
}

const plans = new Map<string, BlockPlan>();

const whyOf = (id: string) => (listed.get(id)?.actorClass === 'person' ? 'Who proposes never decides: a person who may publish it reviews it and signs it.' : 'An agent never publishes: a person reviews its draft and signs it.');
async function publishPlan(id: string): Promise<ActionPlan> {
  let p: BlockPlan;
  try { p = await api.blockDraftPlan(id); } catch (e) {
    const bp = (e as { blockPlan?: BlockPlan }).blockPlan;
    const r = bp?.refusals?.[0];
    return { title: `Publish the draft ${id}`, plan: [], impact: '', why: whyOf(id), signed: true, done: 'Published',
      refused: r ? `${r.code}: ${r.message}` : (e as Error).message, facts: bp?.intentDigest ? [['Intent digest', bp.intentDigest]] : undefined };
  }
  plans.set(id, p);
  const d = listed.get(id);
  const r = p.refusals?.[0];
  const fresh = !!p.signTicket || hostSignsIn();
  // the draft opens on what it changes, before and after, against the revision it was planned on, which the server answers
  // (cold test 12 B5); a draft with none starts a block (every field is new) or changes a document published elsewhere
  const deltas = beforeAfter(p.base ?? (p.name ? await publishedOf(p.kind, p.name) : ''), p.declarations ?? '');
  return {
    title: `Approve and publish: ${d ? draftTitle(d) : `${p.kind}${p.name ? ' ' + p.name : ''}`}, ${d ? draftCredit(d) : 'a draft'} (${id})`, deltas,
    plan: ['Pacto planned the change again for you; publishing refuses it if it moved since', fresh ? 'It publishes signed by your fresh login' : 'It saves a draft you accept with your own signature',
      ...(p.impact ?? []).map((a) => `${a.service}: ${a.why}`)],
    impact: p.grade ? `graded ${p.grade} against what is published` : '',
    why: whyOf(id), signed: true, done: 'Published',
    facts: [['Intent digest', p.intentDigest ?? ''], ...(personLine(p) ? [['Needs a person', personLine(p)] as [string, string]] : [])],
    // the one permission check (cold test 12 B8): what the server refuses is refused here, the reason in words
    refused: d?.notPublishable || (r ? `${r.code}: ${r.message}` : undefined),
  };
}

const withdrawPlan = (id: string): ActionPlan => ({
  title: `Withdraw the draft ${id}`, plan: ['The draft closes; nobody publishes it', 'Its author sees it withdrawn by you'], impact: '',
  why: 'You may withdraw a draft your view holds.', signed: false, done: 'Withdrawn',
});

const refresh = () => { forget(); live.tick++; };

async function publish(id: string): Promise<Done> {
  const r = await api.blockDraftPublish(id);
  // the store serves the published revision before anything says Published (store consistency)
  const p = plans.get(id);
  if (r.ref && !r.draft && p?.name) await untilServed(p.kind, p.name, r.ref);
  plans.delete(id); markActed(`draft:${id}`); refresh();
  // a draft that waits for a second signature is never said Published
  const res = r.ref ? resultOf({ ref: r.ref, draft: !!r.draft }) : null;
  return { said: res?.state === 'Needs a second signature' ? res.text : undefined, receipt: res?.state === 'Published' ? res.ref : undefined };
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
    if (id.startsWith('draft-withdraw:')) { await api.blockDraftWithdraw(id.slice(15)); markActed(`draft:${id.slice(15)}`); refresh(); return { receipt: `${id.slice(15)} withdrawn` }; }
    return confirm(id);
  };
}
