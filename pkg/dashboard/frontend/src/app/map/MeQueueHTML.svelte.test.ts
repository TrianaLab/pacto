// The queue beside the map draws the attention model. It highlights its most important Fix item once, on arrival; when
// that item leaves the list (the scope resolved after the first answer) the new top item is highlighted, so the map never
// keeps a stale highlight.
import { describe, it, expect } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import MeQueueHTML from './MeQueueHTML.svelte';
import { attentionOf, draftsOf, type AttInput } from '../data/attention.svelte.ts';
import { draftHref } from '../data/api/drafts.ts';

const finding = (svc: string) => ({ code: 'X', category: 'invalid', severity: 'error', service: svc, summary: 'invalid', entity: { key: `service:${svc}`, label: svc } }) as never;
const input = (svcs: string[], over: Partial<AttInput> = {}): AttInput => ({ agent: false, label: 'the payments team', findings: svcs.map(finding), waits: [], decisions: [], drafts: [], ciGap: null, ...over });

describe('MeQueueHTML', () => {
  it('is busy and counts nothing while the list is unread, then counts what it read', () => {
    const props = $state({ probs: [], model: null as ReturnType<typeof attentionOf> });
    const app = mount(MeQueueHTML, { target: document.body, props });
    flushSync();
    expect(document.querySelector('#me-queue')!.getAttribute('aria-busy')).toBe('true');
    expect(document.querySelector('#mq-fix')!.textContent).toBe('Fix ');
    props.model = attentionOf(input(['catalog']));
    flushSync();
    expect(document.querySelector('#me-queue')!.getAttribute('aria-busy')).toBe('false');
    expect(document.querySelector('#mq-fix')!.textContent).toBe('Fix 1');
    unmount(app);
  });

  it('re-highlights the top item when the highlighted one leaves the list, and not on a refresh that keeps it', () => {
    const calls: (string | null)[] = [];
    const props = $state({ probs: [], model: attentionOf(input(['catalog', 'orders'])), onhi: (pk: string | null) => calls.push(pk) });
    const app = mount(MeQueueHTML, { target: document.body, props });
    flushSync();
    expect(calls).toEqual(['checks:catalog:contract']);
    props.model = attentionOf(input(['catalog', 'orders', 'ledger']));
    flushSync();
    expect(calls).toEqual(['checks:catalog:contract']);
    props.model = attentionOf(input(['payments', 'orders']));
    flushSync();
    expect(calls).toEqual(['checks:catalog:contract', 'checks:payments:contract']);
    unmount(app);
  });

  it('lists the agent drafts waiting for a person under Review, linked to the page that owns them, with the sum shown', () => {
    const drafts = draftsOf({ drafts: [{ id: 'd-1', kind: 'settings', name: 'pacto-settings', author: 'claude@acme', authorSource: 'reviewed', actorClass: 'agent', intentDigest: 'sha256:a', createdAt: '2026-12-07T10:00:00Z', expiresAt: '2026-12-14T10:00:00Z' }], hidden: 0, asOf: '2026-12-07T10:00:00Z' } as never, draftHref);
    const app = mount(MeQueueHTML, { target: document.body, props: { probs: [], model: attentionOf(input([], { drafts })) } });
    flushSync();
    const li = document.querySelector('[data-mqdraft="draft:d-1"]')!;
    expect(li.querySelector('a')!.getAttribute('href')).toBe('#/settings');
    expect(li.querySelector('.mq-t')!.textContent).toBe("Review claude@acme's draft of settings pacto-settings");
    expect([...li.querySelectorAll('button')].map((b) => b.dataset.act)).toEqual(['draft-publish:d-1']);
    expect(document.querySelector('#mq-review')!.textContent).toBe('Review 1');
    expect(document.querySelector('#mq-sum')!.textContent).toBe('Decide 0 + Fix 0 + Review 1 = 1 for the payments team');
    unmount(app);
  });

  // #600 M16 phase 6: each item leads with its action and offers Why? and its one primary verb; a Fix says which release
  // it keeps waiting, in text and never only in a tooltip; the first three of Fix show and the rest fold under Show all
  it('leads each item with its action, offers Why? and the primary verb, and folds Fix after three', () => {
    const svcs = ['a', 'b', 'c', 'd', 'e'];
    const findings = svcs.map((s) => ({ code: 'READINESS_BELOW_MINIMUM', category: 'readiness', severity: 'warning', service: s, summary: 'Readiness is below its minimum', reason: 'readiness scores 50, below its minimum of 80', entity: { key: `service:${s}`, label: s, owner: 'payments' } })) as never;
    const waits = [{ svc: 'e', ver: '1.3.0', env: 'prod', dim: 'readiness', why: 'Readiness 50 of 80: Problem', href: '#/stages/e/prod' }];
    const decisions = [{ key: 'prod/op', svc: 'pay', ver: '2.2.0', env: 'prod', type: 'delivery.pacto.trianalab.io/promote', title: 'Approve pay 2.2.0 to prod', why: 'every caller accepts it', href: '#/delivery/decisions/op', acts: [['approve:prod/op', 'Approve'], ['hold:prod/op', 'Reject']] as [string, string][] }];
    const app = mount(MeQueueHTML, { target: document.body, props: { probs: [], model: attentionOf(input([], { findings, waits, decisions })) } });
    flushSync();
    const fix = [...document.querySelectorAll('#mq-fix ~ ol .mq-i')] as HTMLElement[];
    expect(fix.length).toBe(3);
    // the one that keeps a release waiting comes first, saying so in text
    expect(fix[0].querySelector('.mq-t')!.textContent).toBe('e: raise readiness to 80');
    expect(fix[0].querySelector('.mq-keeps')!.textContent).toBe('Keeps e 1.3.0 waiting at prod');
    expect(fix[1].querySelector('.mq-keeps')!.textContent).toBe('Not keeping a release waiting');
    expect([...fix[0].querySelectorAll('.mq-acts > a, .mq-acts > button')].map((b) => b.textContent)).toEqual(['Why?', 'Fix']);
    expect(fix[0].querySelector('a.mq-main')!.getAttribute('href')).toMatch(/drill=checks%3Ae%3Areadiness/);
    // no text lives only in a tooltip
    for (const el of document.querySelectorAll('#me-queue [title]')) expect(document.querySelector('#me-queue')!.textContent).toContain(el.getAttribute('title'));
    const dec = document.querySelector('#mq-decide ~ ol .mq-i')!;
    expect([...dec.querySelectorAll('.mq-acts > a, .mq-acts > button')].map((b) => b.textContent)).toEqual(['Why?', 'Approve']);
    (document.querySelector('#mq-fix ~ .mq-more button') as HTMLButtonElement).click();
    flushSync();
    expect(document.querySelectorAll('#mq-fix ~ ol .mq-i').length).toBe(5);
    unmount(app);
  });
});
