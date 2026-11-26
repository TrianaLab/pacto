// StatusStrip (#600 D7): five named parts from entityStatus, the worst one's reason under them.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
// @ts-expect-error — Svelte components have no declaration files
import StatusStrip from './StatusStrip.svelte';
import { headerAndBodyAgree, statusCells, statusHeadline, worstState, type EntityStatus } from '../lib/status';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });
const render = (status: EntityStatus | null) => {
  app = mount(StatusStrip, { target: document.body, props: { status } as never });
  flushSync();
  return document.body;
};

const ES: EntityStatus = {
  worst: 2,
  reason: 'billing-gateway range ^1.8 excludes 2.7.16',
  parts: [
    { name: 'contract', state: 'ok', reason: 'The contract is valid' },
    { name: 'runtime', state: 'unknown', reason: 'No cluster reports it' },
    { name: 'dependencies', state: 'err', reason: 'billing-gateway range ^1.8 excludes 2.7.16', drill: { kind: 'service', key: 'billing-gateway', label: 'billing-gateway' } },
    { name: 'health', state: 'ok', reason: 'Healthy' },
    { name: 'readiness', state: 'warn', reason: 'Score 60 below 80' },
  ],
};

describe('StatusStrip', () => {
  it('draws five cells, each a glyph, a word and a link, and the worst part as the headline', () => {
    const b = render(ES);
    const cells = [...b.querySelectorAll('.ss-cell')];
    expect(cells.map((c) => c.getAttribute('data-part'))).toEqual(['contract', 'runtime', 'dependencies', 'health', 'readiness']);
    expect(cells.map((c) => c.querySelector('.ss-glyph')?.textContent)).toEqual(['✓', '?', '✕', '✓', '▲']);
    expect(cells[1].textContent).toContain('Runtime conforms');
    expect(cells[1].textContent).toContain('Unknown');
    for (const c of cells) expect(c.querySelector('a')?.getAttribute('href')).toBeTruthy();
    expect(cells[2].querySelector('a')?.getAttribute('href')).toBe('#/fleet/services/billing-gateway');
    expect(cells[0].querySelector('a')?.getAttribute('href')).toBe('#validation');
    // Only the worst part takes colour.
    expect(b.querySelectorAll('.ss-worst')).toHaveLength(1);
    expect(cells[2].classList.contains('ss-worst')).toBe(true);
    expect(b.querySelector('[data-testid="status-strip-headline"]')?.textContent).toBe('Dependencies fit: billing-gateway range ^1.8 excludes 2.7.16');
  });

  it('keeps five cells when the answer has none, every one unknown and none ok', () => {
    const b = render(null);
    const cells = [...b.querySelectorAll('.ss-cell')];
    expect(cells).toHaveLength(5);
    expect(cells.every((c) => c.getAttribute('data-state') === 'unknown')).toBe(true);
    expect(b.querySelector('[data-testid="status-strip-headline"]')).toBeNull();
  });

  it('reads a state it does not know as unknown, never ok', () => {
    const odd = { worst: 0, reason: '', parts: [{ name: 'contract', state: 'fine' as never, reason: '' }] } as EntityStatus;
    expect(statusCells(odd)[0].state).toBe('unknown');
    expect(worstState(odd)).toBe('unknown');
  });

  it('says nothing under the strip when every part is ok', () => {
    const ok: EntityStatus = { worst: 0, reason: '', parts: ES.parts!.map((p) => ({ ...p, state: 'ok' as const })) };
    expect(statusHeadline(ok)).toBe('');
  });

  it('headerAndBodyAgree holds when the header shows the worst part', () => {
    expect(headerAndBodyAgree(ES, 'err')).toBe(true);
    expect(headerAndBodyAgree(ES, 'ok')).toBe(false);
    expect(headerAndBodyAgree(null, 'unknown')).toBe(true);
  });
});
