// The demo story's frames (plan #640, Decision 3 and the Frame map): the opening, seven
// frames over the real dashboard and the ending. Each frame opens a route built from
// what the engine answers (readFacts), detects its one action from the URL and the app's
// own test ids and ARIA state, and Skip performs that same action. Narration is the
// storyboard's; where the dashboard states a fact differently, the dashboard wins.
import { api } from '../lib/api.ts';
import { parseHash, contractUrl, fleetChangesUrl, fleetEntityUrl, deliveryChangeUrl } from '../lib/router.ts';
import { pendingProposals, refOf, versionOf } from '../lib/audit.ts';
import type { Frame } from './frames.types.ts';

const SERVICE = 'payments-api';
const OPERATION = 'POST /v1/refunds';
const CALLERS = ['checkout-api', 'support-portal', 'ledger-sync'];
const CONSUMER = 'checkout-api';
const WORKER = 'refunds-worker';
const OFFERING = 'postgresql';
const PERSON = 'alice@acme.io';

// What the routes name, read from the engine as the world grows: the revision that runs
// (base), the agent's proposal (a reference no fleet source names yet), the revision the
// agent published (published) and the production decision the agent could not make.
export interface StoryFacts { base: string; proposal: string; published: string; decision: string }
export const facts: StoryFacts = { base: '', proposal: '', published: '', decision: '' };

export async function readFacts(f: StoryFacts = facts): Promise<void> {
  const [detail, page, history] = await Promise.all([
    api.fleetEntityDetail('service', SERVICE),
    api.audit({ object: [SERVICE], action: ['proposed', 'published'], limit: 10 }),
    api.deliveryHistory('production', WORKER).catch(() => null),
  ]);
  const events = page.events ?? [];
  f.base = detail.service?.currentRevision?.key ?? '';
  const p = pendingProposals(events)[0];
  if (p) f.proposal = refOf(p);
  const pub = events.find((e) => e.action === 'published' && versionOf(e) !== '');
  f.published = pub ? `${SERVICE}@${pub.digest}` : '';
  const op = (history?.histories ?? []).flatMap((h) => h.entries ?? []).find((e) => /provision/.test(e.type ?? ''));
  f.decision = op ? deliveryChangeUrl('production', op.operation) : '';
}

const route = () => parseHash(location.hash);
const q = <T extends Element = HTMLElement>(sel: string, root: ParentNode = document) => root.querySelector<T>(sel);
const named = (sel: string, text: string) => [...document.querySelectorAll<HTMLElement>(sel)].find((e) => (e.textContent ?? '').trim() === text || e.title === text) ?? null;
const onService = (keys: string[]) => { const r = route(); return r.view === 'fleet-entity' && r.params.kind === 'service' && keys.includes(r.params.key); };
const proposalUrl = () => fleetChangesUrl(SERVICE, { old: facts.base, proposal: facts.proposal });
const onProposal = () => { const r = route(); return r.view === 'changes' && !!facts.proposal && r.params.proposal === facts.proposal; };
// The route a frame opens, unless the visitor already stands on it (a reload of the same
// answer would replay its drawing).
const stay = (here: boolean, url: string) => (here ? location.hash : url);
// Skip clicks the frame's own control when it is on screen, else goes where that click goes.
const perform = (el: HTMLElement | null, url: string) => async () => { if (el) el.click(); else location.hash = url; };

const removedRow = () => q('[data-testid="operation-removed"]')?.closest<HTMLElement>('[data-testid="contract-operation"]') ?? null;
const offeringUrl = () => fleetEntityUrl('offering', OFFERING);
const requestRow = () => [...document.querySelectorAll<HTMLElement>('[data-testid="offering-consumer"]')].find((li) => li.textContent?.includes(WORKER)) ?? null;
const approved = () => [...document.querySelectorAll('[data-testid="audit-card-row"]')].find((r) => /approved/.test(r.textContent ?? '') && r.textContent?.includes(PERSON)) ?? null;

const bookend = (f: Pick<Frame, 'id' | 'act' | 'world' | 'narration' | 'action'> & { route: string }): Frame => ({
  ...f, optional: false, detected: '', pace: 'button', route: () => f.route,
  target: () => null, result: () => null, done: () => false, skip: async () => {},
});

export const FRAMES: Frame[] = [
  bookend({ id: 'open', act: 'open', world: 1, route: '', action: 'Start the demo.',
    narration: 'An agent changed this platform a minute ago. Follow its three changes in the dashboard and see what Pacto let through.' }),
  {
    id: 'proposal', act: 'see', world: 1, pace: 'settle',
    narration: 'An agent proposed a change to payments-api for alice@acme.io. Select the operation it removes.',
    action: 'Select POST /v1/refunds, marked removed in 5.0.0.', detected: 'operation selected',
    route: () => stay(route().params.against === facts.proposal, contractUrl(facts.base, { against: facts.proposal, section: 'interfaces' })),
    target: () => q('a.rt-path', removedRow() ?? document.createElement('i')),
    done: () => route().params.op === OPERATION,
    result: removedRow,
    skip: async () => perform(q('a.rt-path', removedRow() ?? document.createElement('i')), `${location.hash}&op=${encodeURIComponent(OPERATION)}`)(),
  },
  {
    id: 'callers', act: 'see', world: 1, pace: 'hold',
    narration: 'Two services call this endpoint in production and Pacto cannot see a third. Unknown stays unknown; it never counts as safe.',
    action: 'Select a caller in the drawing.', detected: 'caller selected',
    route: () => stay(onService([SERVICE]), fleetEntityUrl('service', SERVICE)),
    target: () => named('[data-testid="service-neighbourhood"] a.ff-l', CONSUMER),
    done: () => onService(CALLERS),
    result: () => q('main h1'),
    skip: async () => perform(named('[data-testid="service-neighbourhood"] a.ff-l', CONSUMER), fleetEntityUrl('service', CONSUMER))(),
  },
  {
    id: 'refused', act: 'gate', world: 1, pace: 'hold',
    narration: "Pacto refused the agent's change with one code, named the two services that would break in production and gave the next command.",
    action: 'Open the proposal from the banner on payments-api.', detected: 'proposal opened',
    route: () => stay(onService([SERVICE]), fleetEntityUrl('service', SERVICE)),
    target: () => q('[data-testid="proposal-open"]'),
    done: onProposal,
    result: () => q('[data-testid="refusal-header"]') ?? q('[data-testid="impact-figure"]'),
    skip: async () => perform(q('[data-testid="proposal-open"]'), proposalUrl())(),
  },
  {
    id: 'why', act: 'gate', world: 1, pace: 'hold', optional: true,
    narration: 'Every refusal drills to its origin: the range checkout-api accepts and the call Pacto saw in production.',
    action: "Select checkout-api's red mark on the refusal page.", detected: 'checkout-api selected',
    route: () => stay(onProposal(), proposalUrl()),
    target: () => named('[data-testid="impact-figure"] a.chip', CONSUMER),
    done: () => onService([CONSUMER]),
    result: () => q('main h1'),
    skip: async () => perform(named('[data-testid="impact-figure"] a.chip', CONSUMER), fleetEntityUrl('service', CONSUMER))(),
  },
  {
    id: 'published', act: 'gate', world: 2, pace: 'hold',
    narration: 'The agent followed the next command. The deprecation breaks nobody, every owner is told and Pacto published 4.3.0.',
    action: 'Select the new Audit log entry.', detected: 'entry opened',
    route: () => stay(onProposal(), proposalUrl()),
    target: () => q<HTMLElement>('a.ac-obj', [...document.querySelectorAll('[data-testid="audit-card-row"]')].find((r) => /published/.test(r.textContent ?? '')) ?? document.createElement('i')),
    done: () => { const r = route(); return r.view === 'changes' && !!facts.published && r.params.new === facts.published; },
    result: () => q('[data-testid="impact-figure"]'),
    skip: async () => {
      const row = [...document.querySelectorAll('[data-testid="audit-card-row"]')].find((r) => /published/.test(r.textContent ?? ''));
      return perform(row ? q('a.ac-obj', row) : null, fleetChangesUrl(SERVICE, { old: facts.base, new: facts.published }))();
    },
  },
  {
    id: 'request', act: 'deliver', world: 3, pace: 'hold',
    narration: "The agent asked for a database through the platform's postgresql offering. It could choose only what the offering exposes.",
    action: 'Open the request from the Offerings badge.', detected: 'request opened',
    route: () => stay(route().params.kind === 'offering' && route().params.key === OFFERING, offeringUrl()),
    target: () => q('[data-testid="provisioning-badge"]', requestRow() ?? document.createElement('i')),
    done: () => { const r = route(); return r.params.kind === 'offering' && r.params.request === WORKER; },
    result: () => q('[data-testid="offering-request"]'),
    skip: async () => perform(q('[data-testid="provisioning-badge"]', requestRow() ?? document.createElement('i')), `${offeringUrl()}?request=${WORKER}`)(),
  },
  {
    id: 'approve', act: 'deliver', world: 3, pace: 'hold',
    narration: 'Dev and staging applied on their own. The agent could not approve production; a person does. Approve as alice@acme.io.',
    action: 'Approve as alice@acme.io.', detected: 'production approved', thumb: 'Approve as alice@acme.io',
    route: () => facts.decision,
    target: () => q('[data-testid="decide-approve"]'),
    done: () => approved() !== null,
    result: () => approved()?.closest<HTMLElement>('[data-testid="audit-card"]') ?? null,
    // The visitor's own path: the real Approve button and its confirmation.
    async skip() {
      q('[data-testid="decide-approve"]')?.click();
      for (let i = 0; i < 50 && !q('[data-testid="confirm-go"]'); i++) await new Promise((r) => setTimeout(r, 100));
      q('[data-testid="confirm-go"]')?.click();
    },
  },
  bookend({ id: 'explore', act: 'end', world: 3, route: '#/fleet', action: 'Explore freely.',
    narration: "You followed an agent's changes through Pacto. The whole dashboard is yours now, with the same data." }),
];
