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
