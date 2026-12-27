// The demo story's frames (#600 M16 phase 12): the opening, one frame per chapter over the rebuilt dashboard and the
// ending. 1 Fix payments-service on Home, 2 publish 2.3.0, 3 watch it reach prod and wait there in place of 2.2.0,
// 4 approve it, 5 find both in the Audit log. Each frame opens a route, spotlights one control, detects its one action
// from the address and the dashboard's own landmarks, and Skip performs that same action. Where the dashboard states a
// fact in its own words, the dashboard wins.
import { drillKey } from '../app/data/shell/home.ts';
import { api, type BlockChangeBody } from '../lib/api.ts';
import type { Frame, Story } from './frames.types.ts';
import { send } from '../app/data/write.ts';

const SERVICE = 'payments-service';
// The Fix Home offers on payments-service: it accepts postgresql ^16.0.0, which excludes the platform's 17.0.0.
const FIX = drillKey(SERVICE, 'lifecycle');
const FIXED: BlockChangeBody = { kind: 'service', name: SERVICE, edit: { 'dependencies.postgresql.compatibility': '^16.0.0 || ^17.0.0' } };
const HOME = `#/?focus=${SERVICE}`;
const SVC = `#/services/${SERVICE}`;
// The reader's records are the ones after the page loaded; the seeded history is older.
const LOADED = new Date(Date.now() - 5_000).toISOString();

// What the routes name, read from the engine as the reader acts: the version the reader published and the decision its
// promote into prod waits on.
export interface StoryFacts { published: string; decision: string; op?: { ns: string; name: string } }
export const facts: StoryFacts = { published: '', decision: '' };

export async function readFacts(f: StoryFacts = facts): Promise<void> {
  const [page, inbox] = await Promise.all([
    api.audit({ object: [SERVICE], action: ['published'], since: LOADED, limit: 5 }),
    api.deliveryInbox().catch(() => null),
  ]);
  f.published = (page.events ?? [])[0]?.tags?.find((t) => /^\d/.test(t)) ?? '';
  const op = (inbox?.held ?? []).find((h) => h.stage === SERVICE && h.namespace === 'prod' && !!f.published && h.toVersion === f.published);
  if (op) { f.decision = decisionHref(op.namespace, op.name); f.op = { ns: op.namespace, name: op.name }; }
  else if (!f.op) f.decision = ''; // a decision already taken keeps its page: it reads Approved, then Done
}

// Approves the decision the reader would have approved, unless the reader did inside the undo window (that write is the
// reader's own), then waits for the record in the Audit log: what the audit frame and the ending read.
export async function approveHeld(op: { ns: string; name: string } | undefined, object: string, since: string): Promise<void> {
  if (!op) return;
  const inbox = await api.deliveryInbox().catch(() => null);
  const held = (inbox?.held ?? []).some((h) => h.namespace === op.ns && h.name === op.name);
  // the page says the reader approved it (inside the undo window, the write still to come): that write is the reader's
  if (held && !approved()) await send('deliveryDecide', op.ns, op.name, 'approve').catch(() => null);
  // ponytail: 30 reads 500 ms apart; the undo window is 10 s
  for (let i = 0; i < 30; i++) {
    const page = await api.audit({ object: [object], action: ['approved'], since, limit: 1 }).catch(() => null);
    if (page?.events?.length) return;
    await pause(500);
  }
}

// Who the tab acts as (boot.js: __pactoAs, __pactoSetPersona): each demo acts as its own person, alice of the payments
// team or pat of the platform team.
type Personas = { __pactoAs?: string; __pactoSetPersona?: (who: string, fresh?: boolean) => Promise<string> };
export async function actAs(who: string): Promise<void> {
  const w = window as unknown as Personas;
  if (w.__pactoAs !== who) await w.__pactoSetPersona?.(who);
}

export const pause = (ms: number) => new Promise((r) => setTimeout(r, ms));

// world(k) brings the engine to what frame k needs (Frame.world): a frame opened from its own link performs the Fix the
// reader would have published, through the same plan and publish, then waits for its promote into prod. Idempotent.
export async function reach(k: number, f: StoryFacts = facts): Promise<void> {
  await readFacts(f);
  if (k < 2) return;
  if (!f.published) {
    const plan = await api.blockPlan(FIXED);
    await send('blockPublish', { ...FIXED, intentDigest: plan.intentDigest! });
    await readFacts(f);
  }
  // ponytail: 30 reads 500 ms apart; the demo's promoter takes about 5 s to put the version at prod
  for (let i = 0; k >= 3 && !f.decision && i < 30; i++) {
    await pause(500);
    await readFacts(f);
  }
  if (k >= 4) await approveHeld(f.op, SERVICE, LOADED);
}

export const path = () => decodeURIComponent(location.hash.replace(/^#/, '').split('?')[0]);
export const q = <T extends Element = HTMLElement>(sel: string, root: ParentNode = document) => root.querySelector<T>(sel);
const onService = () => path() === `/services/${SERVICE}`;
const onDecision = () => !!facts.decision && location.hash === facts.decision;
// The route a frame opens, unless the reader already stands on it (a reload of the same answer would replay its drawing).
export const stay = (here: boolean, url: string) => (here ? location.hash : url);
// waits until ok() holds, 100 ms apart, for at most tries reads (5 s by default)
export const until = async (ok: () => unknown, tries = 50) => { for (let i = 0; i < tries && !ok(); i++) await pause(100); };
// A skip acts on the page its frame lives on: a reader who wandered off is taken there first.
export async function goto(hash: string, ready: () => unknown): Promise<void> {
  if (ready() || !hash) return;
  location.hash = hash;
  await until(ready);
}

const fixBtn = () => q<HTMLElement>(`#me-queue [data-fix="${FIX}"]`);
// the simulated sign-in every publish asks for first (data/freshSignIn.ts): the publish waits on it
export const signin = () => q<HTMLElement>('[data-testid="demo-signin-submit"]');
const fixOpen = () => !!q('[data-fix-line]') || !!q('[data-cf-review]') || !!q('[data-cf-publish]') || !!signin();
const published = () => q<HTMLElement>('[data-cf-result="Published"]');
// what the change asks for next: the sign-in once Publish asked for it, Publish once it is reviewed, Review and publish
// before, Fix before the dialog opens
const publishStep = () => signin() ?? q<HTMLElement>('[data-cf-publish]') ?? q<HTMLElement>('[data-cf-review]') ?? fixBtn();
// a decision's address, the app's decisionHref (kit.ts) to the letter: the story bundle carries none of the app's modules
// (frames.test.ts holds the two equal)
export const decisionHref = (ns: string, name: string) => `#/delivery/decisions/${ns ? encodeURIComponent(ns) + '/' : ''}${encodeURIComponent(name)}`;
export const verdict = () => q<HTMLElement>('#app .ph-verdict');
// the verdict says the version waits, or names the next step after a publish (the shared nextOf rule): approve it into prod
const waits = () => { const t = verdict()?.textContent ?? ''; return !!facts.published && (t.includes(`${facts.published} is waiting`) || t.includes(`approve ${facts.published} into`)); };
// the service header's Approve once the version waits: a button that opens the confirm dialog (cold test 15, r14 M14)
const review = () => (onService() && waits() ? q<HTMLElement>('#app .ph [data-svc-decide]') : null);
// the confirm dialog of a decision, opened from the service header or the decision page
// the confirm dialog of a decision, opened from the service header or the decision page; opened from the header, the
// decision it approves is remembered, so the audit frame can open its page where the window hides the side bar
const confirming = () => {
  const m = /^#\/delivery\/decisions\/(?:([^/]+)\/)?([^/]+)$/.exec(review()?.dataset.href ?? '');
  if (m && !facts.op) { facts.decision = m[0]; facts.op = { ns: decodeURIComponent(m[1] ?? ''), name: decodeURIComponent(m[2]) }; }
  return !!q('[data-confirm]');
};
const where = () => q<HTMLElement>('#app section.svc-lad');
export const approve = () => q<HTMLElement>('#app .ph [data-act^="approve:"]');
// the reader approved: inside the Undo window the page says the approval sends when it closes (sendingSaid), then the
// operation runs, verifies and is done
// operation runs, verifies and is done; approved from the service header, the toast says it (Approved by, then Signed)
export const approved = () => /^(Approved by|Your approval sends|Running|Verifying|Done)/.test(verdict()?.textContent?.trim() ?? '') ||
  // a Signed toast is the approval's only once its confirm closed and the header's Approve left: the step before (Reach
  // prod) signs too, and its toast still stood when this step began
  (/^(Approved by|Signed)/.test(q('#toast')?.textContent?.trim() ?? '') && !q('[data-confirm]') && !approve()) ||
  // approved from the service header, its Undo toast says the approval is on its way, as the decision page's verdict does
  /^Approve .+: in \d+ s\b/.test(q('#toast')?.textContent?.trim() ?? '');
// the side bar's Audit log where the window shows the side bar (a phone hides it)
// (a closed drawer keeps it laid out off the screen, so the test is that it stands inside the window)
const sideAudit = () => { const a = q<HTMLElement>('a[data-route="audit"]'), r = a?.getBoundingClientRect(); return a && r && r.width > 0 && r.left >= 0 && r.right <= innerWidth ? a : null; };
// the decision page's own link, never the Audit log's own links to itself (Chain view); approved from the service header,
// the side bar's Audit log, or on a phone the decision page the frame opens
const auditLink = () => (path().startsWith('/delivery/decisions/') ? q<HTMLElement>(`#app a[href^="#/audit?obj=${encodeURIComponent(SERVICE)}"]`) : onService() ? sideAudit() : null);

export const bookend = (f: Pick<Frame, 'id' | 'act' | 'world' | 'narration' | 'action'> & { route: string }): Frame => ({
  ...f, detected: '', pace: 'button', route: () => f.route,
  target: () => null, result: () => null, done: () => false, skip: async () => {},
});

export const FRAMES: Frame[] = [
  bookend({ id: 'open', act: 'open', world: 1, route: '', action: 'Start the demo.',
    narration: 'payments-service cannot take the platform\'s new PostgreSQL. Fix it, publish it, approve it into prod and find the record.' }),
  {
    id: 'fix', act: 'fix', world: 1, pace: 'hold',
    narration: 'Home lists what your team has to do. payments-service accepts only postgresql 16, so it cannot take the platform\'s 17. Open its Fix.',
    action: 'Open Fix on payments-service.', detected: 'Fix opened',
    route: () => stay(location.hash === HOME || fixOpen(), HOME),
    target: fixBtn,
    done: fixOpen,
    result: () => q<HTMLElement>('[data-fix-line]'),
    // a list that redraws as Home's reads land can drop a click on the row it replaced: press again, a few times
    async skip() { await goto(HOME, () => fixOpen() || fixBtn()); for (let i = 0; i < 6 && !fixOpen(); i++) { fixBtn()?.click(); await until(fixOpen, 25); } },
  },
  {
    id: 'publish', act: 'publish', world: 1, pace: 'hold',
    narration: 'Fix shows the one contract line it changes. Review the change, then publish payments-service 2.3.0. Pacto asks you to sign in again, then publishes it as you.',
    action: 'Review and publish.', detected: '2.3.0 published',
    route: () => stay(fixOpen() || !!published(), HOME),
    target: publishStep,
    done: () => !!published(),
    result: published,
    async skip() {
      for (const step of [fixBtn, () => q<HTMLElement>('[data-cf-review]'), () => q<HTMLElement>('[data-cf-publish]')]) {
        if (published()) return;
        if (step === fixBtn && fixOpen()) continue; // pressing Fix again would start the change over
        // Review and Publish wait for their plan: a press on a disabled button does nothing
        await until(() => { const b = step() as HTMLButtonElement | null; return published() || (b && !b.disabled) || (!b && !!q('[data-cf-publish]')); }, 150);
        if (!step()) continue; // the flow is past this step already
        step()?.click();
        await until(() => published() || signin() || q('[data-cf-publish]') || (step === fixBtn && q('[data-cf-review]')));
      }
      // Publish asks for a fresh sign-in first: sign in again as yourself
      await until(() => published() || signin(), 150);
      signin()?.click();
      // a publish signs and stores in the engine: seconds on a loaded machine, so the wait for it is longer
      await until(published, 200);
    },
  },
  {
    id: 'prod', act: 'prod', world: 2, pace: 'hold',
    narration: 'The promoter takes 2.3.0 through test, then stops at prod, where a person of team payments-leads approves. It replaces 2.2.0, which waited there. Approve it from the page header once it waits.',
    action: 'Open Approve.', detected: 'Approve opened',
    route: () => stay(onService(), SVC),
    // the header the whole step: its verdict, then Review the decision beside it once it waits (no scroll down and back)
    target: () => review() ?? (onService() ? verdict() : null) ?? where(),
    done: () => !!facts.published && (confirming() || (path().startsWith('/delivery/decisions/') && !!q('#app h1')?.textContent?.includes(facts.published))),
    // opened from the header, what it opened is the confirm dialog over the page
    result: () => q<HTMLElement>('#dlg-root .dlg h2') ?? verdict(),
    async skip() {
      // ponytail: 30 s; the demo's promoter puts the version at prod in about 5 to 15 s
      await until(() => review() || facts.decision, 300);
      const r = review();
      if (r) r.click();
      else if (facts.decision) location.hash = facts.decision;
      // the decision page reads its heading after the route loads (seconds on a slow WebKit): the skip waits for it, as
      // the reader would, before the frame is judged
      await until(() => this.done());
    },
  },
  {
    id: 'approve', act: 'approve', world: 3, pace: 'hold', thumb: 'Approve 2.3.0',
    narration: 'Approve says why 2.3.0 waits and lists the gates it passed. You are on team payments-leads, so you decide. Approve it.',
    action: 'Approve 2.3.0.', detected: '2.3.0 approved',
    route: () => stay(path().startsWith('/delivery/decisions/') || confirming() || approved(), facts.decision),
    // Approve, then its confirmation
    target: () => q<HTMLElement>('[data-accept-gate]:not(:checked)') ?? q<HTMLElement>('[data-confirm]') ?? approve(), // an unknown gate is accepted first (cold test 7 C1)
    done: approved,
    result: verdict,
    // The reader's own path: the real Approve button and its confirmation.
    async skip() {
      await goto(facts.decision, () => q('[data-confirm]') || approve());
      if (!q('[data-confirm]')) approve()?.click();
      await until(() => q('[data-confirm]'));
      // Approve enables once every gate is ticked (a render later): a gate whose facts are read after the dialog opened
      // joins the list late, so each try ticks what is still unticked; a click before that does nothing
      // ponytail: 30 s, like the promoter wait above
      await until(() => { document.querySelectorAll<HTMLInputElement>('[data-accept-gate]:not(:checked)').forEach((i) => i.click()); return !q<HTMLButtonElement>('[data-confirm]')?.disabled; }, 300);
      q<HTMLElement>('[data-confirm]')?.click();
      // the approval is written once its 10 s undo window closes and it reads back (R4-01): wait past that, never 5 s
      await until(approved, 200);
    },
  },
  {
    id: 'audit', act: 'audit', world: 4, pace: 'hold',
    narration: 'Every change leaves a signed record. Open the Audit log: your publish and your approval are at the top.',
    action: 'See it in the Audit log.', detected: 'Audit log opened',
    route: () => stay(path().startsWith('/delivery/decisions/') || path() === '/audit' || (onService() && !!sideAudit()), facts.decision),
    target: auditLink,
    done: () => path() === '/audit',
    result: () => q<HTMLElement>('#app .aud-e'),
    async skip() {
      const a = auditLink();
      if (a) a.click();
      else location.hash = `#/audit?obj=${encodeURIComponent(SERVICE)}`;
      await until(() => path() === '/audit');
    },
  },
  bookend({ id: 'explore', act: 'end', world: 1, route: '#/', action: 'Explore freely.',
    narration: 'You fixed a service, published it, approved it into prod and found the record. The whole dashboard is yours now, with the same data.' }),
];

// The long tour (#600 M16 phase 12): the first of the demos, the one a bare address opens.
export const FIX_STORY: Story = {
  id: 'fix', title: 'Fix a problem', line: 'Fix a service Home flags, publish it, approve it into prod and find the record.',
  acts: { fix: 'Fix', publish: 'Publish', prod: 'Reach prod', approve: 'Approve', audit: 'Audit log' },
  recap: [
    ['Fix', 'payments-service accepts postgresql 17'],
    ['Publish', '2.3.0, signed as you'],
    ['Reach prod', '2.3.0 replaced 2.2.0 at the gate into prod'],
    ['Approve', 'by you, the person prod asks for'],
    ['Audit log', 'a signed record of each'],
  ],
  frames: FRAMES,
  world: async (k) => { await actAs('alice'); await reach(k); },
};
