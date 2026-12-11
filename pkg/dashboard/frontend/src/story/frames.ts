// The demo story's frames: the opening, seven frames over the real dashboard and the
// ending. Each frame opens a route built from what the engine answers (readFacts), detects
// its one action from the address and the dashboard's own landmarks, and Skip performs that
// same action. Where the dashboard states a fact in its own words, the dashboard wins.
import { api } from '../lib/api.ts';
import type { Frame } from './frames.types.ts';

const SERVICE = 'payments-api';
const CALLERS = ['checkout-api', 'support-portal', 'ledger-sync'];
const CONSUMER = 'checkout-api';
const WORKER = 'refunds-worker';
const OFFERING = 'postgresql';

// What the routes name, read from the engine as the world grows: the agent's proposal (a
// reference no fleet source names yet), the version the agent published and the production
// decision the agent could not make.
interface StoryFacts { proposal: string; published: string; decision: string }
const facts: StoryFacts = { proposal: '', published: '', decision: '' };

export async function readFacts(f: StoryFacts = facts): Promise<void> {
  const [page, history] = await Promise.all([
    api.audit({ object: [SERVICE], action: ['proposed', 'published'], limit: 10 }),
    api.deliveryHistory('production', WORKER).catch(() => null),
  ]);
  const events = page.events ?? [];
  const p = events.find((e) => e.action === 'proposed' && !e.subject);
  if (p) f.proposal = `oci://${p.registry}/${p.repository}@${p.digest}`;
  const pub = events.find((e) => e.action === 'published' && !e.subject);
  f.published = pub?.tags?.find((t) => /^\d/.test(t)) ?? '';
  const op = (history?.histories ?? []).flatMap((h) => h.entries ?? []).find((e) => /provision/.test(e.type ?? ''));
  f.decision = op ? `#/delivery/decisions/${encodeURIComponent(op.operation)}` : '';
}

const path = () => decodeURIComponent(location.hash.replace(/^#/, '').split('?')[0]);
const query = () => new URLSearchParams(location.hash.split('?')[1] ?? '');
const q = <T extends Element = HTMLElement>(sel: string, root: ParentNode = document) => root.querySelector<T>(sel);
const svcHref = (name: string) => `#/services/${encodeURIComponent(name)}`;
const onService = (names: string[]) => names.some((n) => path() === `/services/${n}`);
const changesOf = `/services/${SERVICE}/changes`;
const proposalUrl = () => `#${changesOf}?proposal=${encodeURIComponent(facts.proposal)}`;
const onProposal = () => path() === changesOf && !!facts.proposal && query().get('proposal') === facts.proposal;
// The route a frame opens, unless the visitor already stands on it (a reload of the same
// answer would replay its drawing).
const stay = (here: boolean, url: string) => (here ? location.hash : url);
// Skip clicks the frame's own control when it is on screen, else goes where that click goes. A
// model of the isometric drawing is an SVG element, which has no click(): it gets the event.
const perform = (el: Element | null, url: string) => async () => {
  if (el) el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, view: window }));
  else location.hash = url;
};

// A node of a page's drawing that links an entity's page: the isometric model when the page
// draws one, else the flat drawing's link.
// A model's name reads "<kind> <name>, <state>".
const node = (name: string) => q<HTMLElement>(`#app figure svg.iso-svg [role="link"][aria-label*=" ${name},"]`)
  ?? q<HTMLElement>(`#app figure a[href="${svcHref(name)}"]`);
const changed = () => [...document.querySelectorAll<HTMLDetailsElement>('#app figure details.md')].find((d) => /^What changed/.test(d.querySelector('summary')?.textContent ?? '')) ?? null;
const proposalRow = () => q<HTMLElement>('#app .aud-mini a[href*="proposal="]');
const lane = (name: string) => q<HTMLElement>(`#app .vlane.vl-err a.chipl[data-ent="svc:${name}"]`);
// the service page's Changes tab (#600 M16 phase 7) asks what the next version breaks
const impactAsk = () => q<HTMLElement>(`#app nav.tabs a[href="#${changesOf}"], #app .ph-actions a[href="#${changesOf}"], #app a.btn[href="#${changesOf}"]`);
const onPublished = () => path() === changesOf && !query().get('proposal') && !query().get('event') && !!facts.published && (q('.chg-f')?.getAttribute('data-from') ?? '') !== '' && !!q(`#app figure h2.fq`)?.textContent?.includes(`${facts.published} break`);
const claim = () => q<HTMLElement>(`#svc-infra a[href="#/offerings/${OFFERING}"]`);
const approve = () => q<HTMLElement>('#app .actions button[data-act^="approve"]');
// The decision reads approved by the visitor (signed once the undo window ends), then done.
const signed = () => /Approved by you|Done at/.test(q('#app .headline')?.textContent ?? '');

const bookend = (f: Pick<Frame, 'id' | 'act' | 'world' | 'narration' | 'action'> & { route: string }): Frame => ({
  ...f, detected: '', pace: 'button', route: () => f.route,
  target: () => null, result: () => null, done: () => false, skip: async () => {},
});

export const FRAMES: Frame[] = [
  bookend({ id: 'open', act: 'open', world: 1, route: '', action: 'Start the demo.',
    narration: 'An agent changed this platform a minute ago. Follow its three changes in the dashboard and see what Pacto let through.' }),
  {
    id: 'proposal', act: 'see', world: 1, pace: 'hold',
    narration: 'An agent proposed payments-api 5.0.0 for alice@acme.io. Open what it changes.',
    action: 'Open What changed: it removes /v1/refunds.', detected: 'change opened',
    route: () => stay(onProposal(), proposalUrl()),
    target: () => changed()?.querySelector<HTMLElement>('summary') ?? null,
    done: () => !!changed()?.open,
    result: changed,
    skip: async () => { const d = changed(); if (d && !d.open) d.querySelector<HTMLElement>('summary')?.click(); },
  },
  {
    id: 'callers', act: 'see', world: 1, pace: 'hold',
    narration: 'Two services call payments-api in production and Pacto cannot see a third. Unknown stays unknown; it never counts as safe.',
    action: 'Select a caller in the drawing.', detected: 'caller selected',
    route: () => stay(onService([SERVICE]), svcHref(SERVICE)),
    target: () => node(CONSUMER),
    done: () => onService(CALLERS),
    result: () => q('#app h1'),
    skip: async () => perform(node(CONSUMER), svcHref(CONSUMER))(),
  },
  {
    id: 'refused', act: 'gate', world: 1, pace: 'hold',
    narration: "Pacto refused the agent's change with one code, named the services that would break in production and gave the next command.",
    action: 'Open the proposal from the Audit log on payments-api.', detected: 'proposal opened',
    // the Audit log about a service is its History tab
    route: () => stay(onService([SERVICE]) && query().get('tab') === 'history', `${svcHref(SERVICE)}?tab=history`),
    target: proposalRow,
    done: onProposal,
    result: () => q('#app .chg-ref') ?? q('#app .gate'),
    skip: async () => perform(proposalRow(), proposalUrl())(),
  },
  {
    id: 'why', act: 'gate', world: 1, pace: 'hold',
    narration: 'Every refusal names its origin: the range checkout-api accepts and the calls Pacto saw in production.',
    action: 'Select checkout-api among the incompatible.', detected: 'checkout-api selected',
    route: () => stay(onProposal(), proposalUrl()),
    target: () => lane(CONSUMER),
    done: () => onService([CONSUMER]),
    result: () => q('#app h1'),
    skip: async () => perform(lane(CONSUMER), svcHref(CONSUMER))(),
  },
  {
    id: 'published', act: 'gate', world: 2, pace: 'hold',
    narration: 'The agent followed the next command and published 4.3.0, which deprecates the operation and keeps it. Check who it breaks.',
    action: 'Check the impact of the next version.', detected: 'impact checked',
    // its History tab shows the agent's publish arriving, and its Changes tab what it breaks
    route: () => stay(onService([SERVICE]) && query().get('tab') === 'history', `${svcHref(SERVICE)}?tab=history`),
    target: impactAsk,
    done: onPublished,
    result: () => q('#app .gate'),
    skip: async () => perform(impactAsk(), `#${changesOf}`)(),
  },
  {
    id: 'request', act: 'deliver', world: 3, pace: 'hold',
    narration: "The agent asked for a database for refunds-worker through the platform's postgresql offering. It could set only what the offering exposes.",
    action: 'Open the offering refunds-worker claims.', detected: 'offering opened',
    route: () => stay(onService([WORKER]), svcHref(WORKER)),
    target: claim,
    done: () => path() === `/offerings/${OFFERING}`,
    result: () => [...document.querySelectorAll<HTMLElement>('#app .folds details')].find((d) => /What a consumer may set/.test(d.querySelector('summary')?.textContent ?? '')) ?? null,
    skip: async () => perform(claim(), `#/offerings/${OFFERING}`)(),
  },
  {
    id: 'approve', act: 'deliver', world: 3, pace: 'hold',
    narration: 'Dev and staging applied on their own. An agent tried to approve production and Pacto refused it with AgentsMayNotApprove: a person decides. Approve as alice@acme.io.',
    action: 'Approve as alice@acme.io.', detected: 'production approved', thumb: 'Approve as alice@acme.io',
    route: () => facts.decision,
    target: approve,
    done: signed,
    result: () => q('#app .headline'),
    // The visitor's own path: the real Approve button and its confirmation.
    async skip() {
      approve()?.click();
      for (let i = 0; i < 50 && !q('[data-confirm]'); i++) await new Promise((r) => setTimeout(r, 100));
      q<HTMLElement>('[data-confirm]')?.click();
    },
  },
  bookend({ id: 'explore', act: 'end', world: 3, route: '#/', action: 'Explore freely.',
    narration: "You followed an agent's changes through Pacto. The whole dashboard is yours now, with the same data." }),
];
