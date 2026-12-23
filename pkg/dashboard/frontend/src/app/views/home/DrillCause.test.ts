// W13 (RC21): a drill's next step always opens a fix that exists. Over every finding family, a cause never says "Fix below"
// unless the dialog draws a Fix, never links back to the page it is on, and never prints a CLI command in the sentence.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import DrillCause from './DrillCause.svelte';
import { FAMILY } from './cause.ts';

describe('the drill names a next step that exists', () => {
  afterEach(() => { document.body.innerHTML = ''; location.hash = ''; });
  const cats = Object.keys(FAMILY);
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
  const drift = { category: 'non-compliant', code: 'NON_COMPLIANT', severity: 'error', service: 'orders', label: 'orders', summary: 'Operational target has confirmed drift', reason: 'the target has confirmed compliance drift', nextStep: 'Open the findings for this operational target', entity: { kind: 'target', key: 't1', label: 'orders', environment: 'prod' } } as never;
  const chk = (code: string, name: string, target = 't1') => ({ code, env: 'prod', path: '', message: `${code} message`, severity: 'error', by: '', at: '', subject: { name }, target });
  it('a selected check names its object and opens the editor on it', () => {
    location.hash = '#/?drill=checks%3Aorders%3Aruntime';
    const t = document.body.appendChild(document.createElement('div'));
    const c = mount(DrillCause, { target: t, props: { it: drift, find: chk('DEPENDENCY_UNDECLARED', 'fraud-service'), impactHref: '#/' } });
    flushSync();
    const a = t.querySelector<HTMLAnchorElement>('[data-dc-next]')!;
    expect(a.textContent).toBe('Declare the call to fraud-service in the contract of orders, or stop the call');
    expect(a.getAttribute('href')).toBe('#/services/orders?edit=1&focus=fraud-service');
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
