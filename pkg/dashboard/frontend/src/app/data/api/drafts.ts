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
import { actorWord } from '../../../lib/format.ts';
import { live } from '../../../lib/live.svelte.ts';
import type { NeedsYou } from './delivery.ts';
import { untilServed } from '../blockFlow.svelte.ts';
import { beforeAfter, publishedOf, resultOf } from '../changeFlow.ts';
import { markActed } from '../attention.svelte.ts';
import { personLine, refusalOf } from '../errors.ts';
// the refusal table loads when a refusal arrives: this module is in the first load
const said = () => import('../refusal.ts');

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

// One Needs-you line per draft, newest first, as the server orders them; the drafts the view hides are counted on the last.
export function draftNeeds(l: BlockDraftList | null): NeedsYou[] {
  const ds = l?.drafts ?? [];
  return ds.map((d, i) => ({
    key: `draft:${d.id}`, title: `${what(d)}: an agent's draft to review`, held: false, href: hrefOf(d),
    ev: `${d.id}, planned by ${actorWord(d.author)} through Pacto and never applied; a person reviews and signs it before ${localStamp(d.expiresAt)}` +
      (i === ds.length - 1 && l?.hidden ? `. ${plural(l.hidden, 'more draft')} you may not see` : ''),
    acts: [[`draft-publish:${d.id}`, 'Review and publish'], [`draft-withdraw:${d.id}`, 'Withdraw']],
  }));
}

const plans = new Map<string, BlockPlan>();

async function publishPlan(id: string): Promise<ActionPlan> {
  let p: BlockPlan;
  try { p = await api.blockDraftPlan(id); } catch (e) {
    const bp = (e as { blockPlan?: BlockPlan }).blockPlan;
    const r = bp?.refusals?.[0];
    return { title: `Publish the agent's draft ${id}`, plan: [], impact: '', why: 'An agent never publishes: a person reviews its draft and signs it.', signed: true, done: 'Published',
      refused: (await said()).refusalLine(r ?? refusalOf(e)), facts: bp?.intentDigest ? [['Intent digest', bp.intentDigest]] : undefined };
  }
  plans.set(id, p);
  const r = p.refusals?.[0];
  const fresh = !!p.signTicket || hostSignsIn();
  // the draft opens on what it changes, before and after, against what is published now (a new block: every field is new)
  const deltas = beforeAfter(p.name ? await publishedOf(p.kind, p.name) : '', p.declarations ?? '');
  return {
    title: `Approve and publish: ${p.kind}${p.name ? ' ' + p.name : ''}, the agent's draft ${id}`, deltas,
    plan: ['Pacto planned the change again for you; publishing refuses it if it moved since', fresh ? 'It publishes signed by your fresh login' : 'It saves a draft you accept with your own signature',
      ...(p.impact ?? []).map((a) => `${a.service}: ${a.why}`)],
    impact: p.grade ? `graded ${p.grade} against what is published` : '',
    why: 'An agent never publishes: a person reviews its draft and signs it.', signed: true, done: 'Published',
    facts: [['Intent digest', p.intentDigest ?? ''], ...(personLine(p) ? [['Needs a person', personLine(p)] as [string, string]] : [])],
    refused: r ? (await said()).refusalLine(r) : undefined,
  };
}

const withdrawPlan = (id: string): ActionPlan => ({
  title: `Withdraw the agent's draft ${id}`, plan: ['The draft closes; nobody publishes it', 'Its author sees it withdrawn by you'], impact: '',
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
