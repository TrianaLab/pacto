// ChangeFlow (#600 M16 phase 5): edit, Review and publish, result. One verb per outcome, Nothing to publish at none, the
// change as plain sentences each with Remove from draft, and a result that names the revision, links to the Audit log and
// the object's home and never says Published for a write that waits for a second signature.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick, createRawSnippet } from 'svelte';
import ChangeFlow from './ChangeFlow.svelte';
import { createBlockFlow } from '../data/blockFlow.svelte.ts';
import { verbOf, resultOf, beforeAfter, whoPublishes } from '../data/changeFlow.ts';
import { api } from '../../lib/api.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const edit = createRawSnippet(() => ({ render: () => '<p class="the-form">form</p>' }));
function put(o: { sentences: { text: string; remove?: () => void }[]; drawer?: boolean }) {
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
    expect(whoPublishes({ agent: true, plan: { needsPerson: ['SettingNeedsPerson'], personKeys: ['SettingNeedsPerson', 'environments', 'ladders'] } }), 'no code in the words').toBe('A person publishes it: only a person changes environments, ladders.');
    expect(whoPublishes({ plan: { personKeys: ['environments'] } })).toBe('You. No second person needed.');
    expect(verbOf({ request: true })).toBe('Request');
    expect(verbOf({ review: true })).toBe('Approve and publish');
  });
  it('a write that waits for a second signature is never Published', () => {
    expect(resultOf({ ref: 'oci://r/pay:1.1.0@sha256:ab', draft: false })).toEqual({ state: 'Published', text: 'Published r/pay:1.1.0.', ref: 'r/pay:1.1.0', digest: 'sha256:ab' });
    const w = resultOf({ ref: 'oci://r/pay:1.1.0-draft.1', draft: true });
    expect(w.state).toBe('Needs a second signature');
    expect(w.text).not.toMatch(/Published/);
  });
  it('lists before and after for every field that differs', () => {
    expect(beforeAfter('a: 1\nb:\n  c: x\n', 'a: 1\nb:\n  c: y\nd: [p, q]\n')).toEqual([{ key: 'b.c', from: 'x', to: 'y' }, { key: 'd', from: '', to: 'p, q' }]);
    expect(beforeAfter('a: 1\n', 'a: 1\n')).toEqual([]);
  });
});

describe('ChangeFlow', () => {
  it('says Nothing to publish when the draft holds no change', () => {
    const { q } = put({ sentences: [] });
    expect(q<HTMLButtonElement>('[data-cf-review]')!.disabled).toBe(true);
    expect(q('[data-cf-review]')!.textContent).toBe('Nothing to publish');
    expect(q('.the-form')).not.toBeNull();
  });

  it('reviews the change in plain sentences, each removable, with what it reaches and who publishes', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'service:\n  owner:\n    team: billing\n', intentDigest: 'sha256:o', impact: [{ service: 'checkout', why: 'reads it' }, { service: 'ledger', why: 'reads it' }], needsPerson: ['OwnerChange'] } as never);
    const removed = vi.fn();
    const { q, d } = put({ sentences: [{ text: 'Owner: team payments → team billing', remove: removed }, { text: 'Summary: payments' }] });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect([...d.querySelectorAll('.cf-sents .t1')].map((e) => e.textContent)).toEqual(['Owner: team payments → team billing', 'Summary: payments']);
    expect(q('[data-cf-impact]')!.textContent).toContain('2 services that use pay are reached: checkout, ledger.');
    expect(q('[data-cf-who]')!.textContent).toBe('You. No second person needed.');
    expect(q('[data-cf-publish]')!.textContent).toBe('Publish 2 changes');
    expect(q('details.md summary')!.textContent).toBe('Show the change (YAML)');
    expect(q('details.md')!.hasAttribute('open')).toBe(false);
    q<HTMLButtonElement>('[data-cf-remove="0"]')!.click(); await settle();
    expect(removed).toHaveBeenCalled();
  });

  it('never says Published for a publish that waits for a second signature, and links to the Audit log and the home', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/pay:1.1.0-draft.1', draft: true } as never);
    const { q, d } = put({ sentences: [{ text: 'Owner: team payments → team billing' }] });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(q('[data-cf-publish]')!.textContent).toBe('Publish');
    q<HTMLButtonElement>('[data-cf-publish]')!.click(); await settle();
    expect(q('[data-cf-result]')!.getAttribute('data-cf-result')).toBe('Needs a second signature');
    expect(d.textContent).not.toMatch(/Published/);
    expect(q<HTMLAnchorElement>('[data-cf-audit]')!.getAttribute('href')).toBe('#/audit?q=pay%3A1.1.0-draft.1');
    expect(q<HTMLAnchorElement>('[data-cf-home]')!.getAttribute('href')).toBe('#/services/pay');
  });

  it('opens the review as a side panel over the page, closed by Keep editing', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
    const { q } = put({ sentences: [{ text: 'Owner: team payments → team billing' }], drawer: true });
    q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    expect(q('[data-cf-drawer] [data-cf-publish]')).not.toBeNull();
    expect(q('.the-form'), 'the page stays behind the panel').not.toBeNull();
    q<HTMLButtonElement>('[data-cf-drawer] .icon-btn')!.click(); flushSync();
    expect(q('[data-cf-drawer]')).toBeNull();
  });
});
