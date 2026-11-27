// The contract page's configuration, values per environment and readiness at real size
// (#600 P19): 150 keys page at fifty, a secret never reaches the DOM, 120 environments
// by 100 keys draw without a sideways scroll and 120 claims page at fifty.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
// @ts-expect-error — Svelte components have no declaration files
import ContractConfiguration from './ContractConfiguration.svelte';
// @ts-expect-error — Svelte components have no declaration files
import ContractEnvironments from './ContractEnvironments.svelte';
// @ts-expect-error — Svelte components have no declaration files
import ContractReadiness from './ContractReadiness.svelte';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; location.hash = ''; });
const render = (C: unknown, props: Record<string, unknown>) => {
  app = mount(C as never, { target: document.body, props: props as never });
  flushSync();
  return document.body;
};
const preview = <T,>(items: T[]) => ({ total: items.length, count: items.length, truncated: false, items });
const props = (n: number) => Array.from({ length: n }, (_, i) => ({ key: `server.k${i}`, type: 'string', value: i === 0 ? '(sensitive)' : '30', required: i % 2 === 0, description: `key ${i}` }));
const configurations = (n: number) => preview([{ name: 'api', required: true, schema: 'config/api.json', content: { properties: props(n), total: n, truncated: false }, values: preview([{ key: 'server.k0', value: 'hunter2' }, { key: 'dbPassword', value: 's3cret' }]) }]);

describe('contract configuration', () => {
  it('config150KeysPage: shows fifty key cards of 150 and pages the rest', () => {
    const el = render(ContractConfiguration, { revision: { configurations: configurations(150), policies: preview([]) } });
    expect(el.querySelectorAll('[data-testid="config-key"]').length).toBe(50);
    expect(el.querySelector('[data-testid="config-keys-pager"]')?.textContent).toContain('of 151');
    expect(el.querySelector('[data-testid="config-block"]')?.textContent).toContain('150 keys in its schema');
  });

  it('secretNeverRendered: a secret key shows its name and a lock, never its value', () => {
    const el = render(ContractConfiguration, { revision: { configurations: configurations(3), policies: preview([]) } });
    expect(el.textContent).not.toMatch(/hunter2|s3cret|\(sensitive\)/);
    const secret = el.querySelector('[data-secret]');
    expect(secret?.textContent).toContain('server.k0');
    expect(secret?.textContent).toContain('never shown');
  });
});

describe('values per environment', () => {
  it('matrix120x100Responsive: pages rows and columns to fit, temporary environments aggregate', () => {
    const envs = Array.from({ length: 120 }, (_, i) => ({ name: `env-${i}`, file: `values/${i}.yaml`, lifetime: i < 20 ? 'persistent' : 'temporary', expired: i >= 116, status: 'pass', findings: preview([]),
      sets: [{ configuration: 'api', path: 'server.k1' }, { configuration: 'api', path: 'server.k0' }] }));
    const el = render(ContractEnvironments, { revision: { configurations: configurations(100), environments: { ...preview(envs), failed: 0, unverified: 0, skipped: 0 } } });
    const grid = el.querySelector('[data-testid="environment-matrix-grid"]') as HTMLElement;
    // jsdom has no width: one environment column fits, never all 120.
    expect(grid.querySelectorAll('.mx-h').length).toBe(2);
    expect(grid.querySelectorAll('.mx-k').length).toBe(50);
    expect(grid.textContent).not.toMatch(/hunter2|s3cret/);
    expect(grid.querySelector('[data-cell="secret"]')).toBeTruthy();
    expect(grid.querySelector('[data-cell="file"]')).toBeTruthy();
    expect(el.querySelector('[data-testid="environment-temporary"]')?.textContent).toContain('100 temporary environments, 4 expired');
    expect(el.querySelectorAll('[data-testid="environment"]').length).toBe(20);
    expect(el.querySelector('table')).toBeNull(); // the table waits behind its toggle
  });
});

describe('readiness', () => {
  const checks = Array.from({ length: 120 }, (_, i) => ({ id: `check-${i}`, category: i % 2 ? 'security' : 'operations', status: i % 3 ? 'done' : 'not-done', weight: 2, earnedWeight: i % 3 ? 2 : 0, excluded: i === 5, evidence: i === 1 ? 'https://example.com/run/1' : 'docs/runbook.md' }));
  const r = { score: 60, minScore: 80, passing: false, expired: true, expires: '2026-11-01', earnedWeight: 160, totalWeight: 240, partialCredit: 0.5, doneCount: 80, partialCount: 0, notDoneCount: 40, deferredCount: 0, checks: preview(checks) };

  it('readiness120Claims: fifty claims a page, grouped, each status in a glyph and a word', () => {
    const el = render(ContractReadiness, { readiness: r, history: Array.from({ length: 9 }, (_, i) => ({ date: `2026-0${i + 1}-01`, version: `${i + 1}`, author: 'a@example.com', description: `entry ${i}` })) });
    expect(el.querySelectorAll('[data-testid="readiness-claim"]').length).toBe(50);
    expect(el.querySelector('[data-testid="readiness-pager"]')?.textContent).toContain('of 120');
    expect(el.querySelector('[data-testid="readiness-line"]')?.textContent).toMatch(/✕\s*Below the minimum · score 60.*expired 2026-11-01/s);
    expect(el.querySelector('[data-testid="readiness-excluded"]')).toBeTruthy();
    expect(el.querySelector('a[href="https://example.com/run/1"]')?.textContent).toBe('Evidence');
    const hist = el.querySelector('[data-testid="readiness-history"]')!;
    expect(hist.querySelector('ol li')?.textContent).toContain('entry 8'); // newest first
    expect(hist.textContent).toContain('3 earlier entries');
    expect(el.textContent).not.toMatch(/healthz/);
  });
});
