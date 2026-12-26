import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import SecLens from './SecLens.svelte';
import { serveFacts, settle } from '../../data/facts.testkit.ts';

// #600 M15l: the Security lens lists every open advisory and the exceptions in force (the soonest to expire first), and
// its toggle promises only what the map does.
const V = {
  total: 2, critical: 1, services: 3, unknown: 1, carriers: ['pay'],
  advisories: [{ id: 'CVE-2026-1', package: 'jsonkit', severity: 'critical', services: 2, production: 1, productionKnown: true }, { id: 'CVE-2026-2', severity: 'high', services: 1, production: 0, productionKnown: false }],
  exceptions: [{ id: 'CVE-2026-3', service: 'pay', version: '1.0.0', expires: '2026-12-03T00:00:00Z', signer: 'ana', reason: 'not reachable' }, { id: 'CVE-2026-4', service: 'web', expires: '2026-12-25T00:00:00Z', signer: 'bo' }],
};
let app: Record<string, unknown> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
const draw = (exc = '') => { app = mount(SecLens, { target: document.body, props: { V: V as never, base: '#/?show=all&lens=security', asOf: '2026-12-01T00:00:00Z', exc } }); flushSync(); return document.body; };

describe('the Security lens lists (M15l)', () => {
  it('lists every open advisory, each opening its page, with its package', async () => {
    // the list is the served security.advisories rows (RC12), worst first; the home read dresses each row
    serveFacts({ 'security.advisories': { total: 2, known: true, rows: ['CVE-2026-1', 'CVE-2026-2'], unit: 'advisory' } });
    const b = draw();
    await settle();
    expect([...b.querySelectorAll('[data-secadv] a')].map((a) => [a.textContent, a.getAttribute('href')])).toEqual([['CVE-2026-1', '#/vulnerabilities/CVE-2026-1'], ['CVE-2026-2', '#/vulnerabilities/CVE-2026-2']]);
    expect(b.querySelector('[data-secadv="CVE-2026-1"]')!.textContent).toContain('in jsonkit');
    expect(b.querySelector('[data-secadv="CVE-2026-2"]')!.textContent).toContain('production unknown');
  });
  it('lists the exceptions in force, each opening its own exception, and filters the ones that expire soon or one service', async () => {
    // how many expire soon is the served fact (pkg/facts security.expiringSoon), as the Go handler answers it
    // each list is the rows of the fact its heading draws (RC12): every exception, those expiring soon, one service's
    serveFacts({ 'security.expiringSoon': { total: 1, known: true, rows: ['pay|CVE-2026-3'], unit: 'exception' }, 'security.exceptions': { total: 2, known: true, rows: ['pay|CVE-2026-3', 'web|CVE-2026-4'], unit: 'exception' },
      'security.exceptions||||||web': { total: 1, known: true, rows: ['web|CVE-2026-4'], unit: 'exception' } });
    let b = draw();
    await settle();
    expect(b.querySelector('#sec-exc-h')!.textContent).toContain('1 expires within 7 days');
    expect(b.querySelector('[data-secexc="pay"] a')!.getAttribute('href')).toBe('#/vulnerabilities/CVE-2026-3?do=exception&exc=update%3Apay');
    expect(b.querySelector('[data-secexc="pay"]')!.textContent).toContain('expires 2026-12-03 (in 2 days)');
    unmount(app!); app = undefined; b = draw('soon');
    await settle();
    expect([...b.querySelectorAll('[data-secexc]')].map((x) => x.getAttribute('data-secexc'))).toEqual(['pay']);
    unmount(app!); app = undefined; b = draw('web');
    await settle();
    expect([...b.querySelectorAll('[data-secexc]')].map((x) => x.getAttribute('data-secexc'))).toEqual(['web']);
  });
  it('promises in its toggle only what the map draws', () => {
    // the toggle lives in the one fleet view's toolbar (#600 M15n3)
    const src = readFileSync(join(__dirname, '../../map/FleetMap.svelte'), 'utf8');
    expect(src).not.toMatch(/Colour services by their highest open vulnerability/);
    // U37: the lens recolours the map, and its toggle says so
    expect(src).toMatch(/Draw the services that carry an open advisory in red, and list the open advisories and the exceptions in force/);
  });
});
