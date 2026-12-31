// The short demos (#600 M16 phase 12b): one per user story, 3 to 6 steps each, over the same engine and the same
// guiding motion as the long tour (frames.ts). Each frame opens a route, spotlights one control, detects its one action
// from the address and the dashboard's own landmarks, and Skip performs that same action.
//   who-breaks   see who a change breaks: the proposal in the Audit log > its breaking change > the consumer it breaks > Changes
//   delivery     ship a change through Delivery: see it wait at prod, read why, approve it, watch it move, find the record
//   offer        offer something to teams: Build > The catalog > Offer to teams > an interface and its name > the adapter > Publish > Offerings
//   request      request infrastructure: Offerings > PostgreSQL > for a service > Requested, then Ready > Data and Requested by
//   environment  add an environment: Path to production > '+' between test and prod > staging > publish > the new ladder
//   preview      try a change before it ships: Build a service > from scratch > Try in a temporary environment > ready > Discard
import { api } from '../lib/api.ts';
import { builderHref } from '../app/kit/doors.ts';
import type { Frame, Story } from './frames.types.ts';
import { actAs, approve, approved, approveHeld, bookend, decisionHref, goto, path, q, signin, stay, until, verdict } from './frames.ts';

type Step = Omit<Frame, 'world' | 'route' | 'result' | 'skip'> & { world?: Frame['world']; route: () => string; result?: () => Element | null; skip?: () => Promise<void> };
// a step of a short demo: its world is the demo's first unless it names one, its result its target unless it names one,
// and its Skip clicks its target, on the frame's own page (a reader who wandered off is taken back there first)
const step = (s: Step): Frame => ({ world: 1, result: s.target, skip: async () => { await goto(s.route(), s.target); click(s.target()); }, ...s });
const click = (el: Element | null | undefined) => (el as HTMLElement | null | undefined)?.click();

// ---- See who a change breaks ----
// The agent's proposal of payments-api 5.0.0 (the story world's first request), which removes POST /v1/refunds: the
// Audit log opens it on payments-api's Changes tab, compared with the version that runs. Who it breaks is the page's own
// answer (the served impact), never a name written here: the coach points at the first consumer under incompatible and
// words the rule every one of them breaks by (each accepts only payments-api 4.x).
const WSVC = 'payments-api';
const WTO = '5.0.0';
type StoryWorld = { __pactoStoryWorld?: (k: number) => unknown };
const onProposal = () => path() === `/services/${WSVC}/changes` && new URLSearchParams(location.hash.split('?')[1] ?? '').has('proposal');
const proposalLink = () => q<HTMLElement>(`#app a[href^="#/services/${WSVC}/changes?proposal="]`);
const impactFig = () => q<HTMLElement>('#app [data-fig-home="impact"]');
const whatChanged = () => (onProposal() ? q<HTMLElement>('#app details.md:has(pre.code) > summary') : null);
const changesOpen = () => !!q('#app details.md[open]:has(pre.code)');
const brokenChip = () => (onProposal() ? q<HTMLElement>('#app .vl-err a[data-ent^="svc:"]') : null);
// the proposal's own address, once the reader stood on it: the ending stays there
let proposalAt = '';

export const WHO_BREAKS: Story = {
  id: 'who-breaks', title: 'See who a change breaks', line: 'Open a proposed change, read what breaks and find the consumer it breaks before it ships.',
  acts: { change: 'The change', breaking: 'What breaks', consumer: 'Who it breaks' },
  recap: [
    ['The change', `${WSVC} ${WTO}, proposed by an agent and refused`],
    ['What breaks', 'the operation it removes'],
    ['Who it breaks', 'the consumers under incompatible, which accept only 4.x'],
  ],
  // the agent's three requests: the proposal of 5.0.0, then 4.3.0 and refunds-worker 0.2.0 published (the Audit log's rows)
  world: async () => { await actAs('alice'); await (window as unknown as StoryWorld).__pactoStoryWorld?.(3); },
  frames: [
    bookend({ id: 'open', act: 'open', world: 1, route: '', action: 'Start the demo.', narration: 'See who a change breaks.' }),
    step({
      id: 'change', act: 'change', pace: 'hold', action: `Open ${WSVC}'s proposed ${WTO}.`, detected: 'proposal opened',
      narration: `The Audit log keeps every change and every proposal. An agent proposed ${WSVC} ${WTO} and Pacto refused it. Open the proposal.`,
      route: () => stay(path() === '/audit' || onProposal(), `#/audit?obj=${encodeURIComponent(WSVC)}`),
      target: proposalLink,
      done: () => { if (onProposal()) proposalAt = location.hash; return onProposal(); },
      result: impactFig,
    }),
    step({
      id: 'breaking', act: 'breaking', pace: 'hold', action: 'Open What changed.', detected: 'the breaking change read',
      narration: `${WSVC}'s Changes tab compares ${WTO} with the version that runs. Open What changed: the operation ${WTO} removes is the breaking change, so Pacto stops it.`,
      route: () => stay(onProposal(), proposalAt || `#/audit?obj=${encodeURIComponent(WSVC)}`),
      target: whatChanged,
      done: changesOpen,
      result: () => q<HTMLElement>('#app details.md[open] pre.code'),
    }),
    step({
      id: 'consumer', act: 'consumer', pace: 'button', action: 'Find the consumers it breaks.', detected: '',
      narration: `The services under incompatible are the consumers ${WTO} breaks: each accepts only ${WSVC} 4.x, and the refusal above names each range. Pacto names them before anything ships.`,
      route: () => stay(onProposal(), proposalAt || `#/audit?obj=${encodeURIComponent(WSVC)}`),
      target: () => brokenChip() ?? impactFig(),
      done: () => false,
    }),
    { ...bookend({ id: 'explore', act: 'end', world: 1, route: '', action: 'Explore freely.',
      narration: `You opened a proposed change, read what it breaks and found the consumers it breaks on ${WSVC}'s Changes tab. The dashboard is yours now, with the same data.` }),
    route: () => stay(onProposal(), proposalAt || `#/audit?obj=${encodeURIComponent(WSVC)}`) },
  ],
};

// ---- Ship a change through Delivery ----
const DSVC = 'payments-service';
// the decision payments-service 2.2.0 waits on at prod, read from the inbox once
let decision = '';
let held: { ns: string; name: string } | undefined;
async function readDecision() {
  if (decision) return;
  const inbox = await api.deliveryInbox().catch(() => null);
  const op = (inbox?.held ?? []).find((h) => h.stage === DSVC && h.namespace === 'prod');
  if (op) { decision = decisionHref(op.namespace, op.name); held = { ns: op.namespace, name: op.name }; }
}
const DLOADED = new Date(Date.now() - 5_000).toISOString();
const onDecision = () => !!decision && location.hash.split('?')[0] === decision;
const where = () => q<HTMLElement>('#app figure:has(.flow .stn)');
const dAudit = () => (onDecision() ? q<HTMLElement>(`#app a[href^="#/audit?obj=${encodeURIComponent(DSVC)}"]`) : null);
const gates = () => q<HTMLElement>('#app section[aria-labelledby="dg-h"]');

export const DELIVERY: Story = {
  id: 'delivery', title: 'Ship a change through Delivery', line: 'See a change wait at prod, read why, approve it and watch it move on.',
  acts: { see: 'Waiting', why: 'Why', approve: 'Approve', move: 'Moves on', audit: 'Audit log' },
  recap: [
    ['Waiting', 'payments-service 2.2.0 waited at the gate into prod'],
    ['Why', 'prod asks a person of team payments-leads'],
    ['Approve', 'by you, signed'],
    ['Moves on', 'the promoter took 2.2.0 into prod'],
    ['Audit log', 'the signed record of your approval'],
  ],
  // world 2 (Moves on and Audit log, opened from their own link or after a reload): 2.2.0 approved, its record written
  world: async (k) => { await actAs('alice'); await readDecision(); if (k >= 2) await approveHeld(held, DSVC, DLOADED); },
  frames: [
    bookend({ id: 'open', act: 'open', world: 1, route: '', action: 'Start the demo.', narration: 'Ship a change through Delivery.' }),
    step({
      id: 'see', act: 'see', pace: 'hold', action: 'Open the change waiting at prod.', detected: 'decision opened',
      narration: 'Delivery shows what is moving to production and what waits for you. payments-service 2.2.0 waits at the gate into prod. Open it.',
      route: () => stay(path() === '/delivery' || onDecision(), '#/delivery'),
      // the to do rail shows three decisions and folds the rest: Show more first when this one is folded
      target: () => (decision ? q<HTMLElement>(`#app a[href="${decision}"]`) ?? q<HTMLElement>('#todo-rail button.mq-more[aria-expanded="false"]') : null),
      done: onDecision,
      result: verdict,
      async skip() { location.hash = decision; await until(onDecision); },
    }),
    step({
      id: 'why', act: 'why', pace: 'button', action: 'Read why it waits.', detected: '',
      narration: 'The decision says in one line why it waits: prod needs a person from team payments-leads, and you are on that team. The gates it passed are listed under it.',
      route: () => stay(onDecision(), decision),
      // the gates it names, so the coach goes under the list, never over it
      target: () => gates() ?? verdict(), done: () => false,
    }),
    step({
      id: 'approve', act: 'approve', pace: 'hold', thumb: 'Approve 2.2.0', action: 'Approve 2.2.0.', detected: '2.2.0 approved',
      narration: 'Approve it. Pacto asks you to confirm, then signs the approval as you.',
      route: () => stay(onDecision(), decision),
      target: () => q<HTMLElement>('[data-accept-gate]:not(:checked)') ?? q<HTMLElement>('[data-confirm]') ?? approve(), // an unknown gate is accepted first (cold test 7 C1)
      done: approved,
      result: verdict,
      async skip() {
        await goto(decision, () => q('[data-confirm]') || approve());
        if (!q('[data-confirm]')) { click(approve()); await until(() => q('[data-confirm]')); }
        document.querySelectorAll<HTMLInputElement>('[data-accept-gate]:not(:checked)').forEach((i) => i.click());
        await until(() => !q<HTMLButtonElement>('[data-confirm]')?.disabled); // Approve enables a render after the ticks
        click(q('[data-confirm]'));
        await until(approved);
      },
    }),
    step({
      id: 'move', act: 'move', pace: 'hold', world: 2, action: 'Watch it reach prod.', detected: '2.2.0 in prod',
      narration: 'Once the 10 s window to undo closes, the promoter takes 2.2.0 into prod and checks it there: about half a minute. Watch Where is it now? reach prod.',
      route: () => stay(onDecision(), decision),
      target: where,
      done: () => /^Done\b/.test(verdict()?.textContent?.trim() ?? ''),
      // ponytail: waits up to 60 s; the demo's promoter takes about 15 s
      async skip() { await until(() => /^Done\b/.test(verdict()?.textContent?.trim() ?? ''), 600); },
    }),
    step({
      id: 'audit', act: 'audit', pace: 'hold', world: 2, action: 'See it in the Audit log.', detected: 'Audit log opened',
      narration: 'Your approval is a signed record. Open the Audit log about payments-service.',
      route: () => stay(onDecision() || path() === '/audit', decision),
      target: dAudit,
      done: () => path() === '/audit',
      result: () => q<HTMLElement>('#app .aud-e'),
      async skip() { const a = dAudit(); if (a) a.click(); else location.hash = `#/audit?obj=${encodeURIComponent(DSVC)}`; await until(() => path() === '/audit'); },
    }),
    bookend({ id: 'explore', act: 'end', world: 1, route: '#/delivery', action: 'Explore freely.',
      narration: 'You found a change waiting at prod, read why, approved it and watched it move on. Delivery is yours now, with the same data.' }),
  ],
};

// ---- Offer something to teams ----
// Build > The catalog > Offer to teams, built from an interface (#600 M16 phase 13b-2): the starter catalog's queue
// interface, the adapter that builds it in every environment, then Review and publish; teams find it in Offerings.
const IFACE = 'queue'; // a starter interface the demo's platform imported, with its adapter
const NEWOFF = 'jobs-queue'; // the starter catalog's own queue offering already takes the name queue
const ifaceTab = () => q<HTMLElement>('#app [data-cftab="iface"]');
const ifaceCard = () => q<HTMLElement>(`#app [data-cfpick="iface|${IFACE}"]`);
const pickedIface = () => !!q(`#app .cf-card.on [data-cfpick="iface|${IFACE}"]`);
const nameInput = () => q<HTMLInputElement>('#app [data-cff="name"]');
const named = () => nameInput()?.value === NEWOFF;
const adapterSel = () => q<HTMLSelectElement>('#app [data-cfadapter="default"]');
const adapterPicked = () => !!adapterSel()?.value;
// the select's themed combobox (kit/post.ts) and, while its list is open, the first adapter in it
const adapterBox = () => adapterSel()?.nextElementSibling?.querySelector<HTMLElement>('[role=combobox]') ?? null;
const adapterOpt = () => { const lb = document.getElementById(`${adapterSel()?.dataset.dd}-lb`); return lb && !lb.hidden ? lb.querySelector<HTMLElement>('[role=option]:nth-child(2)') : null; };
const cfStep = () => q<HTMLElement>('#app [data-cfstep]')?.dataset.cfstep ?? '';
const nextBtn = () => q<HTMLElement>('#app [data-cfnext]');
const publishBtn = () => q<HTMLButtonElement>('#app [data-cf-publish]'); // the one Review and publish (ChangeFlow, R5-04)
const toCatalog = () => q<HTMLElement>('#app [data-cf-next]');
const offCard = () => q<HTMLElement>(`#app [data-ent="off:${NEWOFF}"]`);
const onNew = () => path() === '/build/new';
// the reader's own moves, for a skip: type into a field, pick the first option, press Continue until a step
const typeIn = (i: HTMLInputElement | null, v: string) => { if (i) { i.focus(); i.value = v; i.dispatchEvent(new Event('input', { bubbles: true })); } };
const choose = (sel: HTMLSelectElement | null) => { const o = sel?.querySelector<HTMLOptionElement>('option:not([value=""])'); if (sel && o) { sel.value = o.value; sel.dispatchEvent(new Event('change', { bubbles: true })); } };
async function continueTo(step: string) { for (let i = 0; i < 3 && cfStep() !== step; i++) { const s = cfStep(); click(nextBtn()); await until(() => cfStep() !== s); } }
async function pickIface() { if (!pickedIface()) { click(ifaceTab()); await until(ifaceCard); click(ifaceCard()); await until(pickedIface); } }

export const OFFER: Story = {
  id: 'offer', title: 'Offer something to teams', line: 'Build a new offering from an interface, with the adapter each environment uses, and publish it for every team.',
  acts: { build: 'Build', pick: 'Start', built: 'How it is built', publish: 'Publish', see: 'Offerings' },
  recap: [
    ['Build', 'The catalog > Offer to teams'],
    ['Start', `${NEWOFF}, from the ${IFACE} interface teams ask for on every platform`],
    ['How it is built', 'the adapter that builds it in every environment'],
    ['Publish', `${NEWOFF} 0.1.0, signed as you`],
    ['Offerings', 'teams can request it now'],
  ],
  world: async () => { await actAs('pat'); },
  frames: [
    bookend({ id: 'open', act: 'open', world: 1, route: '', action: 'Start the demo.', narration: 'Offer something to teams.' }),
    step({
      id: 'build', act: 'build', pace: 'hold', action: 'Open The catalog.', detected: 'The catalog opened',
      narration: 'You are Pat, of the platform team. Build is where the platform team builds what teams get. Open The catalog.',
      route: () => stay(path() === '/build/catalog', '#/build'),
      target: () => q<HTMLElement>('#app [data-bk-door="catalog"]'),
      done: () => path() === '/build/catalog' || onNew(),
      // the list the next step talks about, never the next step's control
      result: () => q<HTMLElement>('#app .bk-offs'),
    }),
    step({
      id: 'new', act: 'build', pace: 'hold', action: 'Offer something to teams.', detected: 'New offering opened',
      narration: 'It lists what teams can request today, the starter catalog included. Choose Offer to teams.',
      route: () => stay(path() === '/build/catalog' || onNew(), '#/build/catalog'),
      target: () => q<HTMLElement>('#app [data-bk-newo]'),
      done: onNew,
      // the tabs the next step opens, never the heading above them
      result: () => q<HTMLElement>('#app [role=tablist]'),
    }),
    step({
      id: 'pick', act: 'pick', pace: 'hold', action: `Pick ${IFACE} under Interface and name it ${NEWOFF}.`, detected: `${NEWOFF} from ${IFACE}`,
      narration: `Build it from an interface: what teams ask for, the same on every platform. Open Interface, pick ${IFACE} and name yours ${NEWOFF}: the starter catalog's own ${IFACE} offering already takes that name.`,
      route: () => stay(onNew(), '#/build/new?goal=offer&step=1'),
      target: () => (pickedIface() ? nameInput() : ifaceTab()?.getAttribute('aria-selected') === 'true' ? ifaceCard() : ifaceTab()),
      done: () => pickedIface() && named(),
      result: nextBtn,
      async skip() { await pickIface(); typeIn(nameInput(), NEWOFF); await until(named); },
    }),
    step({
      id: 'adapter', act: 'built', pace: 'hold', action: 'Continue, then pick the adapter for every environment.', detected: 'adapter picked',
      narration: `Continue to Where can teams use it. An adapter builds ${IFACE} on your platform: pick the one for every environment. A different adapter in one environment overrides it where you need it.`,
      route: () => stay(onNew(), '#/build/new?goal=offer&step=1'),
      target: () => (cfStep() === '3' ? adapterOpt() ?? adapterBox() : nextBtn()),
      done: () => cfStep() === '3' && adapterPicked(),
      result: nextBtn,
      async skip() { await continueTo('3'); await until(adapterSel); choose(adapterSel()); await until(adapterPicked); },
    }),
    step({
      id: 'publish', act: 'publish', pace: 'hold', action: `Review and publish ${NEWOFF}.`, detected: `${NEWOFF} published`,
      narration: 'Continue to Review and publish: Pacto plans it and finds nothing to refuse. Publish it: Pacto asks you to sign in again, then publishes it as you.',
      route: () => stay(onNew(), '#/build/new?goal=offer&step=3'),
      target: () => (cfStep() === '3' ? nextBtn() : signin() ?? publishBtn()),
      // published: the result step, or already the new offering in Offerings (a slow sign-in round trip can land there first)
      done: () => cfStep() === '5' || (path() === '/offerings' && !!offCard()),
      result: () => toCatalog() ?? offCard(),
      async skip() {
        await continueTo('4');
        await until(() => publishBtn() && !publishBtn()!.disabled);
        click(publishBtn());
        await until(() => signin() || cfStep() === '5');
        click(signin());
        await until(() => cfStep() === '5' || (path() === '/offerings' && !!offCard()), 200);
      },
    }),
    step({
      id: 'see', act: 'see', pace: 'hold', action: 'See it in Offerings.', detected: `${NEWOFF} in Offerings`,
      narration: `Open Offerings, the catalog teams read: ${NEWOFF} is there for every team to request, built the same way everywhere.`,
      route: () => stay(cfStep() === '5' || path() === '/offerings', '#/offerings'),
      target: () => toCatalog() ?? q<HTMLElement>('.side a[href="#/offerings"]'),
      done: () => path() === '/offerings' && !!offCard(),
      result: offCard,
      async skip() { location.hash = '#/offerings'; await until(offCard); },
    }),
    bookend({ id: 'explore', act: 'end', world: 1, route: '#/offerings', action: 'Explore freely.',
      narration: `You built ${NEWOFF} from an interface in Build and published it: teams find it in Offerings. Build is yours now, with the same data.` }),
  ],
};

// ---- Request infrastructure ----
// Request opens the service builder with the offering added (cold test 1, R3): one flow, one review, what the app receives
// a payments service with no database yet whose test Stage takes everything on its own, so its database turns Ready as
// the promoter delivers the request there (payments-webhooks asks a person for every change: its request stays Creating)
const RSVC = 'settlement-reports';
const ROFF = 'postgresql';
const pickIn = () => q<HTMLInputElement>('#app [data-cb-pick]');
// the service's builder is its page in Edit (cold test 5 M14)
const onBuilder = () => path() === `/services/${RSVC}` && new URLSearchParams(location.hash.split('?')[1] ?? '').get('edit') === '1';
const added = () => onBuilder() && !!q('#app .cb-room .iso-n[data-name^="' + ROFF + '"]');
const follow = () => q<HTMLAnchorElement>(`#app [data-cb-follow-off="${ROFF}"]`);
const onResult = () => path() === `/offerings/requests/${RSVC}.${ROFF}`;
const rqAt = () => q<HTMLElement>('#app [data-rq-at]');
// M11 (cold test 3): a database is listed under Data, with a link to the offering it comes from
const usesLink = () => q<HTMLElement>(`#app [data-svc-box] a[href="#/offerings/${ROFF}"]`);
const onOffering = () => path() === `/offerings/${ROFF}`;

export const REQUEST: Story = {
  id: 'request', title: 'Request infrastructure', line: 'Ask for a database for your service and watch the platform create it.',
  acts: { find: 'Offerings', pick: 'For', review: 'Request', ready: 'Ready', uses: 'Data' },
  recap: [
    ['Offerings', `${ROFF}, a database your platform offers`],
    ['For', `${RSVC}, a payments service with no database yet`],
    ['Request', `a new version of ${RSVC}'s contract, signed as you`],
    ['Ready', 'the platform created it in test and named its Secret'],
    ['Data', `${RSVC} keeps its data in ${ROFF}, and ${ROFF} lists ${RSVC}`],
  ],
  world: async () => { await actAs('alice'); },
  frames: [
    bookend({ id: 'open', act: 'open', world: 1, route: '', action: 'Start the demo.', narration: 'Request infrastructure.' }),
    step({
      id: 'find', act: 'find', pace: 'hold', action: `Request ${ROFF}.`, detected: 'request opened',
      narration: `Offerings lists what your platform offers. Request ${ROFF}, the database.`,
      route: () => stay(path() === '/offerings' || path().startsWith('/build/service'), '#/offerings'),
      target: () => q<HTMLElement>(`#app [data-request="${ROFF}"]`),
      done: () => path().startsWith('/build/service'),
      result: pickIn,
    }),
    step({
      id: 'pick', act: 'pick', pace: 'hold', action: `Pick ${RSVC}.`, detected: `${RSVC} picked`,
      narration: `Type ${RSVC}, a payments service with no database yet, and pick it: its builder opens with ${ROFF} added, listed under Connections.`,
      route: () => stay(path().startsWith('/build/service') || onBuilder(), builderHref({ add: ROFF })),
      target: () => pickIn() ?? q<HTMLElement>('#app .cb-room'),
      done: added,
      // the new connection under Your changes, which says where to read what the app receives, not the whole tall side panel
      result: () => q<HTMLElement>(`#app [data-cb-conns] [data-cb-conn^="${RSVC} uses ${ROFF}"]`)?.closest<HTMLElement>('li') ?? null,
      async skip() {
        const i = pickIn();
        if (i) { i.focus(); i.value = RSVC; i.dispatchEvent(new Event('change', { bubbles: true })); }
        await until(added, 150);
      },
    }),
    step({
      id: 'review', act: 'review', pace: 'hold', action: 'Review and publish.', detected: 'requested',
      narration: `Review and publish: Pacto says in one sentence what ${RSVC} gets and checks it. Then publish it: Pacto asks you to sign in again, then publishes it as you.`,
      route: () => stay(onBuilder() || onResult(), builderHref({ svc: RSVC, add: ROFF })),
      target: () => signin() ?? q<HTMLElement>('[data-cf-drawer] [data-cf-publish]') ?? q<HTMLElement>('#app [data-cf-review]'),
      done: () => !!follow() || onResult(),
      result: follow,
      async skip() {
        if (!q('[data-cf-drawer] [data-cf-publish]')) { click(q('#app [data-cf-review]')); await until(() => q<HTMLButtonElement>('[data-cf-drawer] [data-cf-publish]:not([disabled])'), 150); }
        click(q('[data-cf-drawer] [data-cf-publish]'));
        await until(() => signin() || follow(), 150);
        click(signin());
        await until(follow, 300);
      },
    }),
    step({
      id: 'ready', act: 'ready', pace: 'hold', action: 'Watch it become Ready.', detected: 'Ready',
      narration: `The request is a new version of ${RSVC}'s contract. The promoter delivers it to test, and the platform's adapter creates the database there: watch the request turn Ready, with the name and the Secret filled in.`,
      route: () => stay(onResult(), follow()?.getAttribute('href') ?? `#/offerings/requests/${RSVC}.${ROFF}`),
      // the steps and the facts that fill in, so the coach goes under both
      target: () => q<HTMLElement>('#app [data-rq-status]') ?? rqAt(),
      done: () => rqAt()?.dataset.rqAt === 'Ready',
      result: () => q<HTMLElement>('#app .rq-facts'),
      async skip() { await until(() => rqAt()?.dataset.rqAt === 'Ready', 300); },
    }),
    step({
      id: 'uses', act: 'uses', pace: 'hold', action: `Open ${RSVC}.`, detected: `${RSVC} keeps its data in ${ROFF}`,
      narration: `Open ${RSVC}: ${ROFF} shows under its Data.`,
      route: () => stay(onResult() || path() === `/services/${RSVC}`, `#/offerings/requests/${RSVC}.${ROFF}`),
      target: () => q<HTMLElement>('#app [data-rq-open]'),
      done: () => path() === `/services/${RSVC}` && !!usesLink(),
      result: usesLink,
      async skip() { click(q('#app [data-rq-open]')); await until(usesLink); },
    }),
    step({
      id: 'requested', act: 'uses', pace: 'hold', action: `Open ${ROFF}.`, detected: `${ROFF} opened`,
      narration: `Open ${ROFF}: ${RSVC} now counts among the services that request it. The drawing shows the first few; its table view lists every one.`,
      route: () => stay(path() === `/services/${RSVC}` || onOffering(), `#/services/${RSVC}`),
      target: usesLink,
      done: onOffering,
      result: () => q<HTMLElement>('#app details.tv > summary'),
      async skip() { click(usesLink()); await until(onOffering); },
    }),
    bookend({ id: 'explore', act: 'end', world: 1, route: '#/offerings', action: 'Explore freely.',
      narration: `You requested ${ROFF} for ${RSVC} and watched the platform create it. Offerings is yours now, with the same data.` }),
  ],
};

// ---- Add an environment ----
const INS = '[data-mins="test>prod|1"]';
const nameIn = () => q<HTMLInputElement>('#app [data-envc-name]');
// R8-24: Use it here, then Put staging here once the move-checks choice is in sight
const useStaging = () => q<HTMLElement>('#app [data-envc-useadd="staging"]') ?? q<HTMLElement>('#app [data-envc-use="staging"]');
const chips = () => [...document.querySelectorAll('#app .ladp .ed-chip .t1')].map((e) => e.textContent?.trim()).join('>');
const NEW = 'test>staging>prod';
const pubBtn = () => signin() ?? q<HTMLElement>('[data-cf-drawer] [data-cf-publish]') ?? q<HTMLElement>('[data-bk-bar] [data-cf-review]');
const result = () => q<HTMLElement>('[data-cf-result]');
const ladder = () => q<HTMLElement>(`#app [data-mhl="${NEW}"]`);
// the whole drawing the caption reads, so the coach goes under or beside it
const drawing = () => q<HTMLElement>('#app #lm-host')?.closest<HTMLElement>('section') ?? ladder();
const INS_AT = '#/build/path?focus=' + encodeURIComponent('ins:test>prod:1');

export const ENVIRONMENT: Story = {
  id: 'environment', title: 'Add an environment', line: 'Put staging between test and prod on the main ladder and publish it.',
  acts: { insert: 'Insert', name: 'Name', publish: 'Publish', ladder: 'Ladder' },
  recap: [
    ['Insert', "'+' between test and prod on the main ladder"],
    ['Name', 'staging, the environment that exists'],
    ['Publish', 'the platform map, signed as you'],
    ['Ladder', 'main reads test, staging, prod everywhere'],
  ],
  world: async () => { await actAs('pat'); },
  frames: [
    bookend({ id: 'open', act: 'open', world: 1, route: '', action: 'Start the demo.', narration: 'Add an environment.' }),
    step({
      id: 'insert', act: 'insert', pace: 'hold', action: 'Add an environment between test and prod.', detected: 'insert opened',
      narration: "You are Pat, of the platform team. Path to production draws every ladder: the order a change moves through environments. Press '+' between test and prod on main.",
      route: () => stay(path() === '/build/path', '#/build/path'),
      target: () => q<HTMLElement>(`#app ${INS}`),
      done: () => !!nameIn() || chips() === NEW,
      result: nameIn,
    }),
    step({
      id: 'name', act: 'name', pace: 'hold', action: 'Name it staging.', detected: 'staging added',
      narration: 'Type staging. Pacto checks the name as you type and offers the staging that already exists: use it, keep the checks where they are, and put it here.',
      route: () => stay(!!nameIn() || chips() === NEW, INS_AT),
      target: () => useStaging() ?? nameIn(),
      done: () => chips() === NEW,
      // the step strip: test, staging, prod
      result: () => q<HTMLElement>('#app .ladp .ed-chip')?.parentElement ?? null,
      async skip() {
        if (chips() !== NEW) await goto(INS_AT, nameIn);
        const i = nameIn();
        if (i) { i.value = 'staging'; i.dispatchEvent(new Event('input', { bubbles: true })); }
        await until(useStaging);
        click(useStaging());
        await until(() => chips() === NEW || !!q<HTMLElement>('#app [data-envc-useadd="staging"]'));
        if (chips() !== NEW) click(useStaging());
        await until(() => chips() === NEW);
      },
    }),
    step({
      id: 'publish', act: 'publish', pace: 'hold', action: 'Review and publish.', detected: 'published',
      narration: 'Review the change, then publish the platform map: Pacto asks you to sign in again, then publishes it as you. The checks into prod stay on the step into prod.',
      route: () => stay(path() === '/build/path', '#/build/path'),
      target: pubBtn,
      done: () => !!result(),
      result,
      async skip() {
        if (!q('[data-cf-drawer] [data-cf-publish]')) { click(q('[data-bk-bar] [data-cf-review]')); await until(() => q('[data-cf-drawer] [data-cf-publish]:not([disabled])'), 150); }
        click(q('[data-cf-drawer] [data-cf-publish]'));
        await until(() => signin() || result(), 150);
        click(signin());
        await until(result, 150);
      },
    }),
    step({
      id: 'ladder', act: 'ladder', pace: 'hold', action: 'See it in Delivery.', detected: 'main through staging',
      narration: 'Open Delivery: the main ladder now reads test → staging → prod.',
      route: () => stay(path() === '/build/path' || path() === '/delivery', '#/build/path'),
      target: () => q<HTMLElement>('.side a[href="#/delivery"]'),
      done: () => path() === '/delivery' && !!ladder(),
      result: drawing,
      async skip() { location.hash = '#/delivery'; await until(ladder); },
    }),
    bookend({ id: 'explore', act: 'end', world: 1, route: '#/build/path', action: 'Explore freely.',
      narration: 'You put staging between test and prod and published it; every page reads the new ladder. Path to production is yours now, with the same data.' }),
  ],
};

// ---- Try a change before it ships ----
// Build > Build a service (#452 Lane M items 12 and 15): start a new service in dev, run it in a preview (a temporary
// vcluster environment the demo's adapter makes ready a few seconds later), watch it turn ready, then discard it.
const PROOM = 'dev';
const CANVAS = builderHref({ env: PROOM });
const onCanvas = () => path().startsWith('/build/service');
// whether the builder's draft holds a change (data-cb-bar: 1 or 0, a flag the builder draws, never a count)
const changes = () => Number(q<HTMLElement>('#app [data-cb-bar]')?.dataset.cbBar ?? 0);
const pvBar = () => q<HTMLElement>('#app [data-cb-pv]');
// the preview's status line, what the spotlight frames: the whole row scrolls inside the builder's bar under the drawing
const pvLine = () => q<HTMLElement>('#app [data-cb-pv] .cb-pvst') ?? pvBar();
const pvReady = () => pvBar()?.dataset.cbPv === 'ready';

export const PREVIEW: Story = {
  id: 'preview', title: 'Try a change before it ships', line: 'Run a change in a temporary environment, see it work, then publish or discard it.',
  acts: { place: 'Place', preview: 'Preview', ready: 'Ready', discard: 'Discard' },
  recap: [
    ['Place', `a new service for ${PROOM}, a draft nobody published`],
    ['Preview', 'the change runs in a temporary environment of its own, as a prerelease'],
    ['Ready', 'its environment and every box read ready, with the time left'],
    ['Discard', 'the preview ends and the promoter retires its environment'],
  ],
  world: async () => { await actAs('alice'); },
  frames: [
    bookend({ id: 'open', act: 'open', world: 1, route: '', action: 'Start the demo.', narration: 'Try a change before it ships.' }),
    step({
      id: 'place', act: 'place', pace: 'hold', action: 'Place a new service from scratch.', detected: 'service placed',
      narration: `Build a service opens on its 3D view. Start a new one from scratch: it is a draft until you publish.`,
      route: () => stay(onCanvas(), CANVAS),
      target: () => q<HTMLElement>('#app [data-cb-start="scratch"]'),
      done: () => changes() > 0,
      result: () => q<HTMLElement>('#app [data-cb-bar]'),
      async skip() {
        await until(() => q('#app [data-cb-start="scratch"]'));
        click(q('#app [data-cb-start="scratch"]'));
        await until(() => changes() > 0);
      },
    }),
    step({
      id: 'preview', act: 'preview', pace: 'hold', action: 'Try it in a temporary environment.', detected: 'preview started',
      narration: 'Press Try in a temporary environment: the change runs in a temporary environment built from the vcluster offering, as a prerelease nobody else gets.',
      route: () => stay(onCanvas(), CANVAS),
      target: () => q<HTMLElement>('#app [data-cb-preview]'),
      done: () => !!pvBar(),
      result: pvLine,
    }),
    step({
      id: 'ready', act: 'ready', pace: 'hold', action: 'Watch it turn ready.', detected: 'ready',
      narration: 'The platform provisions the environment and runs the service there. In a few seconds every box reads ready, and the bar counts down the time left.',
      route: () => stay(onCanvas(), CANVAS),
      target: pvLine,
      done: pvReady,
      result: pvLine,
      async skip() { await until(pvReady, 300); },
    }),
    step({
      id: 'discard', act: 'discard', pace: 'hold', action: 'Discard the preview.', detected: 'preview discarded',
      narration: 'You saw it work. To ship it, Review and publish lets you pick what the temporary environment runs; Discard ends it and the promoter retires its environment. Discard it and confirm.',
      route: () => stay(onCanvas(), CANVAS),
      // R8-08: Discard opens the one confirm first; its Discard starts the 10 s Undo window
      target: () => q<HTMLElement>('[data-confirm^="discard:"]') ?? q<HTMLElement>('#app [data-cb-discard]'),
      done: () => onCanvas() && !pvBar(),
      result: () => q<HTMLElement>('#app [data-cb-bar]'),
    }),
    bookend({ id: 'explore', act: 'end', world: 1, route: CANVAS, action: 'Explore freely.',
      narration: 'You ran a change in a temporary environment, saw it ready and discarded it. The builder is yours now, with the same data.' }),
  ],
};
