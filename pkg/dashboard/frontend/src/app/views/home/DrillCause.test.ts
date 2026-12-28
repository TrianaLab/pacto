// W13 (RC21): a drill's next step always opens a fix that exists. Over every finding family, a cause never says "Fix below"
// unless the dialog draws a Fix, never links back to the page it is on, and never prints a CLI command in the sentence.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import DrillCause from './DrillCause.svelte';
import { CATEGORIES } from './cause.ts';

describe('the drill names a next step that exists', () => {
  afterEach(() => { document.body.innerHTML = ''; location.hash = ''; });
  const cats = CATEGORIES;
  for (const cat of cats) for (const next of ['', 'Raise readiness to 80']) {
    it(`${cat}${next ? ' with' : ' without'} a next step`, () => {
      location.hash = '#/services/payments-service';
      const it0 = { category: cat, code: 'X_CODE', severity: 'error', service: 'payments-service', label: 'payments-service', summary: 'Something is wrong', reason: 'something is wrong', owner: '2 owners claim it', nextStep: next, nextAction: next ? { verb: 'other', cli: 'pacto ci' } : undefined } as never;
      const t = document.body.appendChild(document.createElement('div'));
      const c = mount(DrillCause, { target: t, props: { it: it0, impactHref: '#/', owner: 'payments' } });
      flushSync();
      const txt = t.textContent ?? '';
      const fixDrawn = !!t.querySelector('[data-fix], [data-dc-fix], [data-act^="accept:"]');
      if (/Fix below/.test(txt)) expect(fixDrawn, txt).toBe(true);
      // R10-05 (RC21): one fix control per finding, never "Fix" beside "Fix the range of …"
      expect(t.querySelectorAll('[data-fix], [data-dc-fix], [data-act^="accept:"]').length, txt).toBeLessThanOrEqual(1);
      for (const a of t.querySelectorAll<HTMLAnchorElement>('[data-dc-next]')) expect(a.getAttribute('href'), 'no self-link').not.toBe('#/services/payments-service');
      expect(txt).not.toMatch(/pacto ci/);
      // the drill's own subject's owner, never another entity's label
      expect(txt).toContain('The payments team is asked to fix it.');
      unmount(c);
    });
  }
});

// R5-15 (RC21): a selected conformance check opens its own fix, and a drift item lists its checks as children
describe('conformance checks open their own fix', () => {
  afterEach(() => { document.body.innerHTML = ''; location.hash = ''; });
  const drift = { fixKey: 'checks:orders:runtime', category: 'non-compliant', code: 'NON_COMPLIANT', severity: 'error', service: 'orders', label: 'orders', summary: 'Operational target has confirmed drift', reason: 'the target has confirmed compliance drift', nextStep: 'Open the findings for this operational target', entity: { kind: 'target', key: 't1', label: 'orders', environment: 'prod' } } as never;
  const chk = (code: string, name: string, target = 't1') => ({ code, env: 'prod', path: '', message: `${code} message`, severity: 'error', by: '', at: '', subject: { name }, target });
  it('a selected check names its object and opens the editor on it: an undeclared call searched in the Add list (R17-09)', () => {
    location.hash = '#/?drill=checks%3Aorders%3Aruntime';
    const t = document.body.appendChild(document.createElement('div'));
    const c = mount(DrillCause, { target: t, props: { it: drift, find: chk('DEPENDENCY_UNDECLARED', 'fraud-service'), impactHref: '#/' } });
    flushSync();
    const a = t.querySelector<HTMLAnchorElement>('[data-dc-next]')!;
    expect(a.textContent).toBe('Declare the call to fraud-service in the contract of orders, or stop the call');
    // R17-09 (RC21): in the environment the check failed in
    expect(a.getAttribute('href')).toBe('#/services/orders?edit=1&find=fraud-service&env=prod');
    expect(t.textContent).not.toMatch(/operational target|NON_COMPLIANT/);
    unmount(c);
  });
  it('a drift item opens its checks and lists each one with its fix', () => {
    location.hash = '#/';
    const t = document.body.appendChild(document.createElement('div'));
    const c = mount(DrillCause, { target: t, props: { it: drift, checks: [chk('INTERFACE_ABSENT', 'http'), chk('HEALTH_FAILING', '', 't2')], impactHref: '#/' } });
    flushSync();
    expect(t.querySelector('[data-dc-next]')?.getAttribute('data-flow')).toBe('drill');
    const kids = [...t.querySelectorAll<HTMLAnchorElement>('[data-dc-check]')];
    expect(kids.map((k) => k.dataset.dcCheck), 'only its own target\'s checks').toEqual(['INTERFACE_ABSENT']);
    expect(new URLSearchParams(kids[0].getAttribute('href')!.split('?')[1]).get('drill')).toBe('checks:orders:runtime');
    expect(t.textContent).toMatch(/Serve the http interface from orders/);
    unmount(c);
  });
});

// R10-05 (RC21): a range finding the contract line can fix, with an editor link too, draws ONE fix: the in-place one, whose
// label says what it changes; every finding family over every fix source resolves to at most one action (fixActionOf)
import { fixActionOf } from '../../data/fix.ts';
describe('one fix action per finding (R10-05)', () => {
  afterEach(() => { document.body.innerHTML = ''; location.hash = ''; });
  const range = { fixKey: 'range:orders', category: 'out-of-range', code: 'RANGE_UNSATISFIED', severity: 'error', service: 'orders', label: 'orders', summary: 'Range does not fit', reason: 'orders accepts ^16 of postgresql', provider: { label: 'postgresql', key: 'postgresql' }, providerVersions: ['17.0.0'], accepts: '^16.0.0', fixRange: '^16.0.0 || ^17.0.0', nextAction: { verb: 'edit-contract' } } as never;
  it('a fixable range draws only its contract-line fix', () => {
    location.hash = '#/services/orders';
    const t = document.body.appendChild(document.createElement('div'));
    const c = mount(DrillCause, { target: t, props: { it: range, impactHref: '#/' } });
    flushSync();
    expect(t.querySelectorAll('[data-fix], [data-dc-fix], [data-act^="accept:"]').length).toBe(1);
    expect(t.querySelector('[data-fix]')?.textContent).toMatch(/Fix the range of postgresql/);
    unmount(c);
  });
  it.each(CATEGORIES)('%s: one action whatever the fix sources', (cat) => {
    for (const verb of ['', 'accept', 'edit-contract']) for (const fixTo of ['', '#/services/x?edit=1']) for (const onEntity of [false, true]) {
      const a = fixActionOf({ category: cat, service: 'x', provider: { label: 'p' }, providerVersions: ['2.0.0'], fixRange: '^2.0.0' } as never, { verb, pk: 'range:x', fixTo, onEntity });
      expect(['accept', 'line', 'editor', '']).toContain(a);
    }
  });
});
