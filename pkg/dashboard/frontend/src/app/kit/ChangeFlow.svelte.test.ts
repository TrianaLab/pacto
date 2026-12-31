// ChangeFlow (#600 M16 phase 5): edit, Review and publish, result. One verb per outcome, Nothing to publish at none, the
// change as plain sentences each with Remove from draft, and a result that names the revision, links to the Audit log and
// the object's home and never says Published for a write that waits for a second signature.
import { describe, it, expect, afterEach, vi } from 'vitest';
import '../data/freshSignIn.ts'; // loaded already, as after the first publish
import { mount, unmount, flushSync, tick, createRawSnippet } from 'svelte';
import ChangeFlow from './ChangeFlow.svelte';
import { createBlockFlow } from '../data/blockFlow.svelte.ts';
import { verbOf, resultOf, whoPublishes } from '../data/changeFlow.ts';
import { api } from '../../lib/api.ts';
import { resetPending } from '../data/write.ts';
import { serveFacts } from '../data/facts.testkit.ts';
import { fromServer } from '../data/served.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); resetPending(); });
// a macrotask too: a publish loads the fresh sign-in (data/freshSignIn.ts) lazily first
const settle = async () => { await new Promise((ok) => setTimeout(ok)); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const edit = createRawSnippet(() => ({ render: () => '<p class="the-form">form</p>' }));
function put(o: { sentences: { text: string; remove?: () => void }[]; drawer?: boolean; version?: string; ver?: string; from?: import("./ChangeFlow.svelte").From; checks?: import("./ChangeFlow.svelte").Check[]; then?: import("./readiness.ts").Step[]; blocked?: string; notes?: string[]; after?: { text: string; href: string; act: string } | null; gateways?: { name: string; owner: string }[]; holds?: string; keep?: string; what?: string }) {
  const flow = createBlockFlow(() => [{ kind: 'service', name: 'pay', edit: { 'service.owner.team': 'billing' } }]);
  const d = document.createElement('div'); document.body.append(d);
  apps.push(mount(ChangeFlow, { target: d, props: { flow, kind: 'service', name: 'pay', home: '#/services/pay', edit, ...o } }));
  flushSync();
  return { d, flow, q: <T extends Element = HTMLElement>(s: string) => d.querySelector<T>(s) };
}

describe('the change flow words', () => {
  it('ends with one verb per outcome', () => {
    expect(verbOf({})).toBe('Publish');
    expect(verbOf({ plan: { needsPerson: ['SensitiveEdit'] } }), 'a person publishes what only a person changes').toBe('Publish');
    expect(verbOf({ agent: true, plan: { needsPerson: ['SensitiveEdit'] } })).toBe('Send for approval');
    expect(whoPublishes({ agent: true, plan: { needsPerson: ['SettingNeedsPerson'], personKeys: ['SettingNeedsPerson', 'environments', 'ladders'] } }), 'no code in the words').toBe('A person publishes it: only a person changes the environments and the ladders.');
    // R16-14: a key reads by its field's label, never the key (only a person changes timezone, type)
    expect(whoPublishes({ agent: true, plan: { needsPerson: ['SettingNeedsPerson'], personKeys: ['timezone', 'type', 'approval.minApprovers'] } })).toBe('A person publishes it: only a person changes the timezone, the type and the min approvers.');
    expect(whoPublishes({ plan: { personKeys: ['environments'] } })).toBe('You. No second person needed.');
    expect(verbOf({ request: true })).toBe('Request');
    expect(verbOf({ review: true })).toBe('Approve and publish');
  });
  it('a write that waits for a second signature is never Published', () => {
    // a plain sentence names the service and the version just published, never the registry reference (cold test 3 M7)
    expect(resultOf({ ref: 'oci://demo.pacto.local/pay:1.1.0@sha256:ab', draft: false })).toEqual({ state: 'Published', text: 'pay 1.1.0 is published.', ref: 'demo.pacto.local/pay:1.1.0', digest: 'sha256:ab', object: 'pay' });
    expect(resultOf({ ref: 'r/pay@sha256:ab', draft: false }).text, 'a reference with no tag names the block').toBe('pay is published.');
    const w = resultOf({ ref: 'oci://r/pay:1.1.0-draft.1', draft: true });
    expect(w.state).toBe('Needs a second signature');
    expect(w.text).not.toMatch(/Published/);
  });
});

describe('ChangeFlow', () => {
  // r6 B4: Review pressed while the page's changes hold (a read still on its way) opened nothing: the press answers in the
  // review with the hold's line, and the review plans once the hold lifts
  it('a Review pressed while the changes hold opens the review and says what it waits for', async () => {
    let held = true;
    const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ intentDigest: 'sha256:1', refusals: [] } as never);
    const flow = createBlockFlow(() => (held ? { hold: 'reading', why: 'Pacto is reading what postgresql brings to the service' } : [{ kind: 'service', name: 'pay' }]));
    const d = document.createElement('div'); document.body.append(d);
    apps.push(mount(ChangeFlow, { target: d, props: { flow, kind: 'service', name: 'pay', home: '#/services/pay', edit, sentences: [{ text: 'Add postgresql' }], drawer: true } }));
    flushSync();
    document.querySelector<HTMLElement>('[data-cf-review]')!.click(); await settle();
    expect(document.querySelector('[data-cf-drawer]'), 'the press opened the review').not.toBeNull();
    expect(document.querySelector('[data-cf-drawer] [data-cf-checking]')?.textContent).toContain('Pacto is reading what postgresql brings');
    expect(plan).not.toHaveBeenCalled();
    held = false; await flow.preview(); await settle();
    expect(plan).toHaveBeenCalledOnce();
    expect(document.querySelector('[data-cf-drawer] [data-cf-checking]'), 'planned once the hold lifts').toBeNull();
  });
  it('says Nothing to publish when the draft holds no change', () => {
    const { q } = put({ sentences: [] });
    expect(q<HTMLButtonElement>('[data-cf-review]')!.disabled).toBe(true);
    expect(q('[data-cf-review]')!.textContent).toBe('Nothing to publish');
    expect(q('.the-form')).not.toBeNull();
  });
  // one control per action per view: two empty flows on one page (a producer's install and its identity binding) each name
  // what they review, so neither reads as the other's twin
  // a kind then a name equal to it reads once ("Nothing to publish: adapter adapter", an import named after its kind): every
  // review label names what it reviews through whatSaid, and no label of any flow holds a doubled word
  it('never says a word twice in a row in a review label', async () => {
    const { whatSaid, publishLabel } = await import('../data/changeFlow.ts');
    const doubled = (t: string) => /(^|\s)([\p{L}\p{N}][\p{L}\p{N}._-]*)\s\2(?=\s|$)/u.test(t);
    for (const kind of ['adapter', 'interface', 'offering', 'producer', 'source']) for (const name of [kind, `${kind}-2`, 'pg', '']) {
      const w = `${kind} ${name}`; expect(doubled(whatSaid(w)), w).toBe(false); expect(doubled(publishLabel('Publish', { n: 1, what: w })), w).toBe(false);
      if (name !== kind) expect(whatSaid(w), 'a distinct name stays').toBe(w.trim());
    }
    const a = put({ sentences: [], what: 'adapter adapter' });
    expect(a.q('[data-cf-review]')!.getAttribute('aria-label')).toBe('Nothing to publish: adapter');
    const src = (await import('node:fs')).readFileSync((await import('node:path')).join(__dirname, 'ChangeFlow.svelte'), 'utf8');
    expect(src.match(/\$\{what\}|\{what\}/g) ?? [], 'what reaches a label only through whatSaid or publishLabel').toEqual([]);
  });
  it('names what an empty flow reviews, so two flows on one view draw two different controls', () => {
    const a = put({ sentences: [], what: 'the install of the producer' }), b = put({ sentences: [], what: 'the identity binding on hub' });
    const name = (x: typeof a) => x.q('[data-cf-review]')!.getAttribute('aria-label');
    expect(name(a)).toBe('Nothing to publish: the install of the producer');
    expect(name(a)).not.toBe(name(b));
    expect(a.q('[data-cf-review]')!.textContent, 'the words on it stay').toBe('Nothing to publish');
  });

  it('reviews the change in plain sentences, each removable, with what it reaches and who publishes', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'service:\n  owner:\n    team: billing\n', intentDigest: 'sha256:o', impact: [{ service: 'checkout', why: 'reads it' }, { service: 'ledger', why: 'reads it' }], needsPerson: ['OwnerChange'] } as never);
    const removed = vi.fn();
    const { q, d } = put({ sentences: [{ text: 'Owner: team payments → team billing', remove: removed }, { text: 'Summary: payments' }] });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect([...d.querySelectorAll('.cf-sents .t1')].map((e) => e.textContent)).toEqual(['Owner: team payments → team billing', 'Summary: payments']);
    expect(q('[data-cf-impact]')!.textContent).toBe('It also affects checkout (reads it) and ledger (reads it).');
    expect(q('[data-cf-who]')!.textContent).toBe('You. No second person needed.');
    expect(q('[data-cf-signs]')!.textContent, 'the fresh sign-in is said before Publish (r4 M5)').toBe('Publish asks you to sign in again: that sign-in signs the change.');
    expect(q('[data-cf-publish]')!.textContent).toBe('Publish 2 changes');
    expect(q('details.md summary')!.textContent).toBe('Show the change (YAML)');
    expect(q('details.md')!.hasAttribute('open')).toBe(false);
    q<HTMLButtonElement>('[data-cf-remove="0"]')!.click(); await settle();
    expect(removed).toHaveBeenCalled();
  });

  it('cold test 12 B8: disables Publish with the server\'s permission answer, read from the plan, as visible text', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering', name: 'pg', declarations: 'x: 1\n', intentDigest: 'sha256:o', notPublishable: 'only team platform publishes an offering' } as never);
    const pub = vi.spyOn(api, 'blockPublish');
    const { q } = put({ sentences: [{ text: 'Summary: x' }] });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(q<HTMLButtonElement>('[data-cf-publish]')!.disabled).toBe(true);
    expect(q('[data-cf-publish] + [data-act-why]')!.textContent).toBe('only team platform publishes an offering');
    q<HTMLButtonElement>('[data-cf-publish]')!.click(); await settle();
    expect(pub).not.toHaveBeenCalled();
  });

  it('never says Published for a publish that waits for a second signature, and links to the Audit log and the home', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/pay:1.1.0-draft.1', draft: true } as never);
    const { q, d } = put({ sentences: [{ text: 'Owner: team payments → team billing' }] });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(q('[data-cf-publish]')!.textContent).toBe('Publish pay');
    q<HTMLButtonElement>('[data-cf-publish]')!.click(); await settle();
    expect(q('[data-cf-result]')!.getAttribute('data-cf-result')).toBe('Needs a second signature');
    expect(d.textContent).not.toMatch(/Published/);
    expect(q<HTMLAnchorElement>('[data-cf-audit]')!.getAttribute('href')).toBe('#/audit?obj=pay&show=all');
    expect(q<HTMLAnchorElement>('[data-cf-home]')!.getAttribute('href')).toBe('#/services/pay');
  });

  // U03: a publish the store answers without is never said Published: the result says it may not have published
  it('U03: a service publish its page does not read back says so, never Published', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://demo.pacto.local/pay:1.1.0@sha256:ab', draft: false } as never);
    vi.spyOn(api, 'fleetEntityDetail').mockResolvedValue({ service: { publishedRevision: { key: 'revision:pay@1.0.0', label: 'pay 1.0.0' } } } as never);
    try {
      const { q } = put({ sentences: [{ text: 'Owner: team payments → team billing' }] });
      q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
      q<HTMLButtonElement>('[data-cf-publish]')!.click();
      await vi.advanceTimersByTimeAsync(3000); await settle();
      expect(q('[data-cf-result]')!.getAttribute('data-cf-result')).toBe('Not confirmed');
      expect(q('[data-cf-result] .callout')!.textContent).toContain('may not have published');
    } finally { vi.useRealTimers(); }
  });

  it('B1: in the browser demo the result says the change stays in this browser; a real installation says nothing of it (cold test 3)', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://demo.pacto.local/pay:1.1.0@sha256:ab', draft: false } as never);
    vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ name: 'pay', ref: 'oci://demo.pacto.local/pay:1.1.0@sha256:ab' }] } as never); // the store serves it at once
    vi.spyOn(api, 'fleetEntityDetail').mockResolvedValue({ service: { publishedRevision: { key: 'revision:pay@1.1.0', label: 'pay 1.1.0' } } } as never); // a service reads back from its page
    const w = window as unknown as { __pactoKeepsWrites?: string };
    w.__pactoKeepsWrites = 'This demo keeps your changes in this browser.';
    try {
      const { q } = put({ sentences: [{ text: 'Owner: team payments → team billing' }] });
      q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
      q<HTMLButtonElement>('[data-cf-publish]')!.click(); await settle();
      expect(q('[data-cf-result] .callout')!.textContent).toContain('pay 1.1.0 is published.');
      expect(q('[data-cf-kept]')!.textContent).toBe('This demo keeps your changes in this browser.');
    } finally { delete w.__pactoKeepsWrites; }
    const { q } = put({ sentences: [{ text: 'Owner: team payments → team billing' }] });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    q<HTMLButtonElement>('[data-cf-publish]')!.click(); await settle();
    expect(q('[data-cf-kept]'), 'a real installation keeps it in its registry').toBeNull();
  });

  it('opens the review as a side panel over the page, with its title and a close control, closed by Keep editing', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    const { q } = put({ sentences: [{ text: 'Owner: team payments → team billing' }], drawer: true });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    // C2: the panel sits on the page itself, above the top bar, never inside the box that holds the form
    const d = document.querySelector<HTMLElement>('body > .cf-portal > [data-cf-drawer]')!;
    expect(d, 'drawn on the page, never clipped by the form\'s box').not.toBeNull();
    expect(q('[data-cf-drawer]'), 'not inside the form').toBeNull();
    expect(d.querySelector('header h2')!.textContent, 'its heading names the step and counts nothing (one figure, one place)').toBe('Review and publish');
    expect(d.querySelector('header h2')!.getAttribute('data-cf-n'), 'how many objects it changes stays readable to the walkers').toBe('1');
    expect(d.querySelector('[data-cf-publish]')).not.toBeNull();
    expect(q('.the-form'), 'the page stays behind the panel').not.toBeNull();
    d.querySelector<HTMLButtonElement>('header [aria-label="Close"]')!.click(); flushSync();
    expect(document.querySelector('[data-cf-drawer]')).toBeNull();
    expect(document.querySelector('.drawer-bg'), 'its backdrop goes with it').toBeNull();
  });

  // R6-12 (RC50): a change that holds services the plan names none of (a gate: every Stage on its ladder) says who it
  // holds; Keep editing goes back to a wizard's own step when the form is a page of its own
  it('R6-12: says who a gate holds and goes back to the form by its address', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    const { q } = put({ sentences: [{ text: 'Gate window-into-prod' }], holds: 'It applies to 14 services on the main ladder: each of their Stages checks it.', keep: '#/x?step=2' });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(q('[data-cf-impact]')!.textContent).toBe('It applies to 14 services on the main ladder: each of their Stages checks it.');
    expect(q('a[data-cf-keep]')!.getAttribute('href')).toBe('#/x?step=2');
  });
  it('C2: says what the change affects, that it is ready and why the version moves, in plain sentences', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o', grade: 'NON_BREAKING' } as never);
    // known to have no caller: only then is no other service affected (survivor 5: an unknown caller list never reads so)
    serveFacts({ 'service.callers': { total: 0, known: true, rows: [], unit: 'caller' } });
    const { q, d } = put({ sentences: [{ text: 'pay gets a postgresql database in test and prod' }], version: 'pay goes from 1.8.0 to 1.9.0: each publish is a new version, and what runs today keeps its version until it is delivered.' });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(q('[data-cf-impact]')!.textContent).toBe('No other service is affected. Nothing that is published breaks.');
    expect(q('[data-tri="OK"]')!.textContent).toContain('Ready to publish: Pacto checked the change and found no problem.');
    expect(q('[data-cf-version]')!.textContent).toBe('pay goes from 1.8.0 to 1.9.0: each publish is a new version, and what runs today keeps its version until it is delivered.');
    expect(d.textContent).not.toMatch(/refusal|is reached/);
  });

  it('cold test 17 C4: the version facts read one a line, never one dense paragraph', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o', grade: 'NON_BREAKING' } as never);
    const { q } = put({ sentences: [{ text: 'pay gets a cache' }], version: 'pay 1.9.0 follows 1.8.0, the newest published.\nTest runs 1.8.0 and prod runs 1.7.0.\nDelivering 1.9.0 to prod also ships 1.8.0.' });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(q('[data-cf-version]')!.querySelectorAll('br').length).toBe(2);
    expect(q('[data-cf-version]')!.textContent).toBe('pay 1.9.0 follows 1.8.0, the newest published. Test runs 1.8.0 and prod runs 1.7.0. Delivering 1.9.0 to prod also ships 1.8.0.');
  });

  it('M11: Nothing to publish looks disabled, never like the primary action', () => {
    const { q } = put({ sentences: [] });
    expect(q('[data-cf-review]')!.classList.contains('primary')).toBe(false);
    // cold test 4 C18: and says why beside it (kit/Act)
    expect(q('[data-act-why]')!.textContent).toBe('Add or change something first.');
  });

  it('M4: offers no link to the page you are already on', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/pay:1.1.0-draft.1', draft: true } as never);
    const { q } = put({ sentences: [{ text: 'x' }] });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    location.hash = '#/services/pay?edit=1';
    q<HTMLButtonElement>('[data-cf-publish]')!.click(); await settle();
    expect(q('[data-cf-result]')).not.toBeNull();
    expect(q('[data-cf-home]'), 'already on pay').toBeNull();
    location.hash = '';
  });

  it('M8 C9: one heading in the drawer, the checks that would fail after publishing said before it, once each, callers named, and a warning before the preview goes', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    const chk = fromServer({ code: 'PROVISIONING_NONCONFORMANT', message: 'Until 1.2.0 is delivered, the workload does not read the cache connection Secret.', next: 'Deliver 1.2.0 after you publish.' });
    // RC84: the callers are the object's one served caller list (service.callers), never a list the host passes
    serveFacts({ 'service.callers': { total: 1, known: true, rows: ['name=router'], unit: 'caller' } });
    const { q } = put({ sentences: [{ text: 'x' }], drawer: true, checks: [chk, { ...chk }], from: { label: 'What pv-1 runs', note: 'n', ready: true, same: false, removes: 'pv-1', publish: vi.fn() } });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    const dr = document.querySelector('[data-cf-drawer]')!;
    expect([...dr.querySelectorAll('h2, h3')].filter((h) => /Review and publish/.test(h.textContent ?? '')).length, 'one heading').toBe(1);
    const warn = [...dr.querySelectorAll('[data-tri="Warning"][data-cf-check]')];
    expect(warn.length, 'identical checks once').toBe(1);
    expect(dr.querySelector('[data-tri="OK"]'), 'never a green tick next to a warning').toBeNull();
    expect(dr.querySelector('[data-cf-verdict]')!.getAttribute('data-cf-verdict')).toBe('warn');
    expect(warn[0].textContent).toContain('does not read the cache connection Secret');
    expect(warn[0].textContent).toContain('Deliver 1.2.0 after you publish.');
    expect(warn[0].textContent, 'no raw code').not.toContain('PROVISIONING');
    expect(dr.querySelector('[data-cf-impact]')!.textContent, 'cold test 8 M7: one caller is it, never none of them').toContain('router calls pay; it needs no change.');
    expect(dr.querySelector('[data-cf-from]')!.textContent, 'says whether the two differ').toContain('They differ');
    const opts = [...dr.querySelectorAll<HTMLInputElement>('[data-cf-from] input[type=radio]')];
    opts[1].click(); flushSync();
    expect(dr.querySelector('[data-cf-gone]')!.textContent, 'warns before the preview goes').toContain('removes the temporary environment pv-1');
  });

  it('r4 B2, R15-fields: a finding is a warning with its fix; only the plan\'s refusal stops the publish', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    const { q } = put({ sentences: [{ text: 'x' }], checks: [fromServer({ code: 'W', message: 'a warning' }), fromServer({ code: 'NoBackup', message: 'db keeps no backup', next: 'Add a backup' }, { href: '#/services/pay' })] });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(q('[data-cf-verdict]')!.textContent).toContain('You can publish, but read the warnings');
    expect([...document.querySelectorAll('[data-cf-check]')].map((x) => x.getAttribute('data-tri')), 'every finding is a warning').toEqual(['Warning', 'Warning']);
    expect(q<HTMLAnchorElement>('[data-cf-fix="NoBackup"]')!.getAttribute('href'), 'its fix is a link').toBe('#/services/pay');
    // cold test 17 M3: a finding's action renders as a button, as the approve dialog's Add a backup does
    expect(q('[data-cf-fix="NoBackup"]')!.classList.contains('btn')).toBe(true);
    expect(q<HTMLButtonElement>('[data-cf-publish]')!.disabled).toBe(false);
  });

  it('R15-fields: the plan\'s refusal says Not ready and closes Publish, with its reason beside it', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', refusals: [{ code: 'ParameterRequired', path: 'values.class', message: 'values.class is required by this offering and has no value' }] } as never);
    const { q } = put({ sentences: [{ text: 'x' }], checks: [fromServer({ code: 'W', message: 'a warning' })] });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(q('[data-refusal]')!.getAttribute('data-code')).toBe('ParameterRequired');
    expect(q('[data-tri="OK"]')).toBeNull();
    expect(q<HTMLButtonElement>('[data-cf-publish]')!.disabled).toBe(true);
    expect(q(`[id="${q('[data-cf-publish]')!.getAttribute('aria-describedby')}"]`)!.textContent, 'its reason beside it (kit/Act)').toBe('Fix the problems above first.');
  });

  it('R15-fields: a plan note the server marks a warning lowers the verdict by its flag, never by its words', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o', notes: [
      { code: 'ConformanceUnknown', message: 'aws-rds 1.1.0: its proofs are unknown', person: 'Conformance unknown: Pacto could not read the proofs of aws-rds 1.1.0.', warning: true },
      { code: 'AvailabilityUnchecked', message: 'the platform map could not be read' }] } as never);
    const { q } = put({ sentences: [{ text: 'x' }] });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(q('[data-cf-verdict]')!.getAttribute('data-cf-verdict')).toBe('warn');
    expect([...document.querySelectorAll('[data-cf-check]')].map((x) => x.textContent), 'the served words, once; a note the server does not mark is no finding').toEqual([expect.stringContaining('Conformance unknown: Pacto could not read the proofs of aws-rds 1.1.0.')]);
    expect([...document.querySelectorAll('[data-cf-note]')].map((x) => x.textContent), 'a warning is listed once, as a finding; an advisory note stays a line').toEqual(['the platform map could not be read']);
  });

  it('r5 C2: a step that happens after publishing is a Next step, never a warning, and leaves the verdict ready', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    const { q, d } = put({ sentences: [{ text: 'x' }], then: [{ code: 'PROVISIONING_NONCONFORMANT', text: 'After publishing, approve 1.9.0 into test, then prod; then pay uses postgresql.' }] });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(q('[data-cf-verdict]')!.getAttribute('data-cf-verdict')).toBe('ok');
    expect(q('[data-cf-check]'), 'no finding').toBeNull();
    expect(q('[data-cf-nextstep="PROVISIONING_NONCONFORMANT"]')!.textContent).toContain('After publishing, approve 1.9.0 into test, then prod; then pay uses postgresql.');
    expect(d.textContent, 'never a fix before publishing').not.toContain('Fix: Deliver');
    expect(q<HTMLButtonElement>('[data-cf-publish]')!.disabled).toBe(false);
  });

  it('minor 6 (cold test 11): every review has a Next step, the next step once published when no check names one', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    const { q } = put({ sentences: [{ text: 'x' }], after: { text: 'Next: deliver 1.9.0.', href: '#/services/pay', act: 'Follow 1.9.0 to production' } });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(q('[data-cf-nextstep="after"]')!.textContent).toContain('Next: deliver 1.9.0. Follow 1.9.0 to production');
  });

  it('cold test 14 C2: with nothing to publish, the next step the server holds stands beside the button, so a reload keeps it', () => {
    const { q } = put({ sentences: [], after: { text: 'Next: approve 1.9.0 into test.', href: '#/delivery/d/a', act: 'Approve 1.9.0 into test' } });
    expect(q('[data-cf-next-standing]')!.textContent).toBe('Add or change something first. Next: Approve 1.9.0 into test');
    expect(q('[data-cf-next-standing] a')!.getAttribute('href')).toBe('#/delivery/d/a');
    // the disabled button still points at its reason
    expect(q('[data-cf-review]')!.getAttribute('aria-describedby')).toBe('cf-why');
  });

  it('r5 C4: Who publishes says why the owner of a shared gateway does not sign', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    const { q } = put({ sentences: [{ text: 'x' }], gateways: [{ name: 'edge-gateway', owner: 'team-bookings' }] });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(q('[data-cf-who]')!.textContent).toBe('You. No second person needed. edge-gateway belongs to team bookings, who do not need to sign: a route is owned by the service the gateway sends traffic to, and team bookings keeps the shared gateway running for every service that routes through it.');
  });

  it('r4 B1: the result names the next step and links to it', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/pay:1.9.0-draft.1', draft: true } as never);
    const { q } = put({ sentences: [{ text: 'x' }], after: { text: 'Next: approve 1.9.0 into test.', href: '#/delivery/d', act: 'Approve 1.9.0 into test' } });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    q<HTMLButtonElement>('[data-cf-publish]')!.click(); await settle();
    const a = q<HTMLAnchorElement>('[data-cf-next]')!;
    expect([a.textContent, a.getAttribute('href'), a.title]).toEqual(['Next: Approve 1.9.0 into test', '#/delivery/d', 'Next: approve 1.9.0 into test.']);
  });

  it('C8: the review button and its reason come from one check: closed, with the reason beside it, never a code', () => {
    const { q } = put({ sentences: [{ text: 'x' }], blocked: 'http-route needs its host: select it and fill it in.' });
    expect(q<HTMLButtonElement>('[data-cf-review]')!.disabled).toBe(true);
    expect(q(`[id="${q('[data-cf-review]')!.getAttribute('aria-describedby')}"]`)!.textContent).toBe('http-route needs its host: select it and fill it in.');
  });

  it('C8: says where a route answers and who must accept it, under What changes', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    const { q } = put({ sentences: [{ text: 'x' }], notes: ['http-route answers at https://webhooks.apps.example.io/ through edge-gateway.'] });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(q('[data-cf-note]')!.textContent).toBe('http-route answers at https://webhooks.apps.example.io/ through edge-gateway.');
  });

  it('C7: one ship action: the review offers to publish exactly what the preview runs instead', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    const pub = vi.spyOn(api, 'blockPublish');
    const run = vi.fn().mockResolvedValue(undefined);
    const { q, d } = put({ sentences: [{ text: 'x' }], from: { label: 'What the preview pv-1 runs', note: 'The plans it ran, as they are: nothing is planned again.', ready: true, publish: run } });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    const opts = [...d.querySelectorAll<HTMLInputElement>('[data-cf-from] input[type=radio]')];
    expect(opts.map((o) => o.closest('label')!.textContent!.trim())).toEqual(['The change as it is planned now', 'What the preview pv-1 runs']);
    opts[1].click(); flushSync();
    expect(q('[data-cf-from]')!.textContent).toContain('nothing is planned again');
    q<HTMLButtonElement>('[data-cf-publish]')!.click(); await settle();
    expect(run).toHaveBeenCalledOnce();
    expect(pub).not.toHaveBeenCalled();
  });

  it('offers no choice between two identical options (cold test 6, M11)', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    const { q } = put({ sentences: [{ text: 'x' }], drawer: true, from: { label: 'What pv-1 runs', note: 'n', ready: true, same: true, removes: 'pv-1', publish: vi.fn() } });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(document.querySelector('[data-cf-drawer] [data-cf-from]')).toBeNull();
    expect(document.querySelector('[data-cf-drawer] [data-cf-same]')?.textContent).toContain('keeps running until you discard it');
  });
});

// W16 RC50: the review's next step is projected from the planned change: a service's new version is delivered next,
// never "once published, the change is done"
describe('the projected next step', () => {
  it('names delivery for a new version of a service', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x', intentDigest: 'sha256:o', after: { code: 'deliver', service: 'pay', version: '1.5.0', text: 'Deliver pay 1.5.0. Publishing does not deliver it.' } } as never);
    const { q, d } = put({ sentences: [{ text: 'Owner: a → b' }], ver: '1.5.0' });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(d.querySelector('[data-cf-nextstep="deliver"]')?.textContent).toContain('Deliver pay 1.5.0');
    expect(d.textContent).not.toMatch(/the change is done/);
  });
});

// R5-03 (RC64): the review shows every file the plan publishes (an offering's adapter lives in producers.yaml) and what the
// plan says it keeps elsewhere; R5-04 (RC50): the result names the planned object even when the page's name moves on
describe('R5-03 / R5-04: one planned change, one result', () => {
  it('shows the plan\'s other files and notes, and names the result from the planned change', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'service: pay\n', files: { 'producers.yaml': 'adapter: cloudnativepg\n' }, notes: [{ code: 'Info', message: 'Backstage keeps the template' }], changed: ['service.owner.team'], intentDigest: 'sha256:o' } as never);
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://demo.pacto.local/pay:1.1.0@sha256:ab', draft: false } as never);
    vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ name: 'pay', ref: 'oci://demo.pacto.local/pay:1.1.0@sha256:ab' }] } as never);
    vi.spyOn(api, 'fleetEntityDetail').mockResolvedValue({ service: { publishedRevision: { key: 'revision:pay@1.1.0', label: 'pay 1.1.0' } } } as never);
    const flow = createBlockFlow(() => [{ kind: 'service', name: 'pay', edit: { 'service.owner.team': 'billing' } }]);
    const props = $state({ flow, kind: 'service', name: 'pay', home: '#/services/pay', edit, sentences: [{ text: 'Owner: billing' }], done: 'pay is owned by billing.' });
    const d = document.createElement('div'); document.body.append(d);
    apps.push(mount(ChangeFlow, { target: d, props }));
    flushSync();
    d.querySelector<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(d.querySelector('[data-cf-yaml]')!.textContent).toContain('# producers.yaml\nadapter: cloudnativepg');
    expect([...d.querySelectorAll('[data-cf-note]')].map((x) => x.textContent)).toContain('Backstage keeps the template');
    expect(d.querySelector('[data-cfchanged]')!.textContent).toBe('Changes service.owner.team');
    d.querySelector<HTMLButtonElement>('[data-cf-publish]')!.click(); await settle();
    props.name = 'orders'; props.home = '#/services/orders'; props.done = 'orders is owned by billing.'; await settle();
    expect(d.querySelector('[data-cf-result] .callout')!.textContent).toContain('pay is owned by billing.');
    expect(d.querySelector('[data-cf-home]')!.textContent).toBe('Open pay');
  });
});
