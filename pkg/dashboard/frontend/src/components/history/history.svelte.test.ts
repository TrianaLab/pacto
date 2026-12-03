// The contract history (#600 P21): the strip, the steps, the jump, the compare and the
// section that composes them over GET /api/fleet/history and GET /api/fleet/compare.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
// @ts-expect-error — Svelte components have no declaration files
import HistoryStrip from './HistoryStrip.svelte';
// @ts-expect-error — Svelte components have no declaration files
import HistorySteps from './HistorySteps.svelte';
// @ts-expect-error — Svelte components have no declaration files
import JumpTo from './JumpTo.svelte';
// @ts-expect-error — Svelte components have no declaration files
import CompareView from './CompareView.svelte';
// @ts-expect-error — Svelte components have no declaration files
import ContractHistory from './ContractHistory.svelte';
import { STEP_CAP } from '../../lib/history.ts';

const { historyFn, compareFn } = vi.hoisted(() => ({ historyFn: vi.fn(), compareFn: vi.fn() }));
vi.mock('../../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../lib/api.ts')>();
  return { ...actual, api: { ...actual.api, fleetHistory: historyFn, fleetCompare: compareFn } };
});

const iso = (d: number) => new Date(Date.UTC(2026, 0, 1) + d * 86_400_000).toISOString().replace('.000', '');
/** A thousand-revision history: 160 bins, one minor of 120 unfolded steps open. */
function big() {
  const bins = Array.from({ length: 160 }, (_, i) => ({ start: iso(i * 6), end: iso((i + 1) * 6), revisions: 6, unknown: i % 3 === 0 ? 1 : 0 }));
  const steps = Array.from({ length: 120 }, (_, i) => ({ key: `rev-${i}`, version: `9.9.${119 - i}`, at: iso(900 - i), digest: `sha256:${String(i).padStart(64, 'a')}`, class: i === 5 ? 'breaking' : 'unknown' }));
  return {
    service: { kind: 'service', key: 'payments' }, revisions: 1000, matching: 1000, bins,
    ticks: [{ key: 'r0', version: '1.0.0', at: iso(0) }, { key: 'r9', version: '9.0.0', at: iso(800) }],
    marks: bins.map((b, i) => ({ key: `m${i}`, version: `x${i}`, at: b.start, class: 'unknown' })),
    running: [{ key: 'rev-3', version: '9.9.116', at: iso(897), environment: 'prod-eu', targets: 3 }],
    anchors: { latest: { key: 'rev-0', version: '9.9.119' }, first: { key: 'r0', version: '1.0.0' }, lastBreaking: { key: 'rev-5', version: '9.9.114' } },
    groups: [{ label: '9.9', steps }, { label: '9.8', steps: [{ key: 'old', version: '9.8.0', at: iso(700), class: 'compatible', folded: 10, through: { key: 'old9', version: '9.8.9' } }] }],
    completeness: 'complete', meta: { asOf: iso(1000), completeness: 'complete' },
  };
}

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; location.hash = ''; vi.clearAllMocks(); });
const render = (C: unknown, props: Record<string, unknown>) => {
  app = mount(C as never, { target: document.body, props: props as never });
  flushSync();
  return document.body;
};
const key = (el: Element, k: string, shiftKey = false) => { el.dispatchEvent(new KeyboardEvent('keydown', { key: k, shiftKey, bubbles: true })); flushSync(); };

describe('HistoryStrip', () => {
  it('draws one image with its sentence, ticks per major and unknown thinned to one per 12px', () => {
    const b = render(HistoryStrip, { window: big(), brush: null, onbrush: () => {} });
    const img = b.querySelector('[role="img"]')!;
    expect(img.getAttribute('aria-label')).toMatch(/^1,000 revisions from 2026-01-01 .*2 major releases/);
    expect(b.querySelectorAll('.hs-bar')).toHaveLength(160);
    expect([...b.querySelectorAll('.hs-tick')].map((t) => t.textContent)).toEqual(['v1', 'v9']);
    // jsdom has no layout: width 0 keeps every mark; the model test pins the thinning.
    expect(b.querySelector('[data-testid="history-running"]')?.textContent).toContain('prod-eu 9.9.116');
    expect(b.querySelector('[data-testid="how-to-read"]')).not.toBeNull();
  });

  it('says so when no source dated the revisions, with no window to move', () => {
    const b = render(HistoryStrip, { window: { ...big(), bins: [], marks: [], ticks: [], undated: 7, revisions: 7 }, brush: null, onbrush: () => {} });
    expect(b.querySelector('[role="img"]')?.textContent).toContain('nothing to place in time');
    expect(b.querySelector('[role="img"]')?.getAttribute('aria-label')).toMatch(/7 revisions no source dated/);
    expect(b.querySelector('[role="slider"]')).toBeNull();
  });

  it('keyboard brush: arrows move the window, Shift+arrows resize it, Escape clears it', () => {
    const onbrush = vi.fn();
    const b = render(HistoryStrip, { window: big(), brush: [10, 20], onbrush });
    const s = b.querySelector('[role="slider"]')!;
    key(s, 'ArrowRight');
    expect(onbrush).toHaveBeenLastCalledWith([11, 21]);
    key(s, 'ArrowRight', true);
    expect(onbrush).toHaveBeenLastCalledWith([10, 21]);
    key(s, 'Escape');
    expect(onbrush).toHaveBeenLastCalledWith(null);
  });
});

describe('HistorySteps', () => {
  it('opens one group at a time and keeps at most one page of steps in the DOM', () => {
    const onopen = vi.fn();
    const b = render(HistorySteps, { window: big(), open: '9.9', offset: 0, picks: { a: '', b: '' }, onopen, onoffset: () => {}, onpick: () => {} });
    expect(b.querySelectorAll('[data-testid="history-group"]')).toHaveLength(2);
    expect(b.querySelectorAll('[data-testid="history-step"]').length).toBeLessThanOrEqual(STEP_CAP);
    expect(b.querySelector('.hst-pager')?.textContent).toContain('of 120');
    const toggles = [...b.querySelectorAll('.hst-toggle')] as HTMLButtonElement[];
    expect(toggles[0].getAttribute('aria-expanded')).toBe('true');
    toggles[1].click();
    expect(onopen).toHaveBeenCalledWith('9.8');
  });

  it('shows six groups first and the rest on request', () => {
    const w = { ...big(), groups: Array.from({ length: 9 }, (_, i) => ({ label: `1.${i}`, steps: [{ key: `k${i}`, version: `1.${i}.0`, class: 'compatible' }] })) };
    const b = render(HistorySteps, { window: w, open: '', offset: 0, picks: { a: '', b: '' }, onopen: () => {}, onoffset: () => {}, onpick: () => {} });
    expect(b.querySelectorAll('[data-testid="history-group"]')).toHaveLength(6);
    (b.querySelector('[data-testid="history-more-groups"]') as HTMLButtonElement).click(); flushSync();
    expect(b.querySelectorAll('[data-testid="history-group"]')).toHaveLength(9);
  });

  it('says a group in one line with singular grammar and a folded run in words', () => {
    const b = render(HistorySteps, { window: big(), open: '9.8', offset: 0, picks: { a: '', b: '' }, onopen: () => {}, onoffset: () => {}, onpick: () => {} });
    expect(b.textContent).toContain('10 revisions');
    expect(b.querySelector('[data-testid="history-step"]')?.textContent).toContain('10 compatible revisions');
    expect(b.textContent).not.toMatch(/\b1 revisions\b/);
  });

  it('is one tab stop; Shift+arrow picks A and B, and every card is a link to its revision', () => {
    const onpick = vi.fn();
    const b = render(HistorySteps, { window: big(), open: '9.9', offset: 0, picks: { a: '', b: '' }, onopen: () => {}, onoffset: () => {}, onpick });
    const cards = [...b.querySelectorAll('.hst-card')] as HTMLAnchorElement[];
    expect(cards.filter((c) => c.tabIndex === 0)).toHaveLength(1);
    expect(cards[0].getAttribute('href')).toContain('/fleet/revisions/rev-0');
    key(cards[0], 'ArrowRight', true);
    expect(onpick).toHaveBeenNthCalledWith(1, '9.9.119', 'a');
    expect(onpick).toHaveBeenNthCalledWith(2, '9.9.118', 'b');
  });
});

describe('JumpTo', () => {
  it('jumps to what was typed on Enter and offers the anchors, a disabled one saying why', () => {
    const onjump = vi.fn();
    const b = render(JumpTo, { anchors: [{ id: 'first', label: 'First version', jump: '1.0.0', why: '' }, { id: 'since-visit', label: 'Since my last visit', jump: '', why: 'Nothing new' }], onjump });
    const input = b.querySelector('input[role="combobox"]') as HTMLInputElement;
    expect(b.querySelector('select')).toBeNull();
    input.value = 'abc1234'; input.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    expect(b.querySelector('[role="listbox"]')?.textContent).toContain('Jump to “abc1234”');
    key(input, 'Enter');
    expect(onjump).toHaveBeenCalledWith('abc1234');
    const since = b.querySelector('[data-testid="history-anchor-since-visit"]') as HTMLButtonElement;
    expect(since.disabled).toBe(true);
    expect(since.title).toBe('Nothing new');
    (b.querySelector('[data-testid="history-anchor-first"]') as HTMLButtonElement).click();
    expect(onjump).toHaveBeenLastCalledWith('1.0.0');
  });
});

describe('CompareView', () => {
  it('answers what changed from A to B per category, each change naming its revision, the table behind its toggle', async () => {
    compareFn.mockResolvedValue({
      service: { kind: 'service', key: 'payments' }, a: { key: 'rev-3', version: '9.9.116' }, b: { key: 'rev-0', version: '9.9.119' },
      classification: 'BREAKING', steps: 3, completeness: 'complete', meta: {},
      changes: [
        { category: 'operations', path: 'openapi.paths./notes', type: 'added', classification: 'NON_BREAKING', introducedBy: { key: 'rev-1', version: '9.9.118' } },
        { category: 'dependencies', path: 'dependencies[0].compatibility', type: 'modified', classification: 'BREAKING', from: '^3.0', to: '^3.1' },
      ],
    });
    const b = render(CompareView, { service: 'payments', a: 'running:prod-eu', b: 'latest', onclose: () => {} });
    await vi.waitFor(() => expect(b.querySelector('[data-testid="compare-summary"]')).not.toBeNull());
    expect(compareFn).toHaveBeenCalledWith({ service: 'payments', a: 'running:prod-eu', b: 'latest' });
    expect(b.querySelector('h2')?.textContent).toBe('What changed from 9.9.116 to 9.9.119?');
    expect([...b.querySelectorAll('[data-testid="compare-category"]')].map((c) => c.getAttribute('data-category'))).toEqual(['operations', 'dependencies']);
    expect(b.querySelector('[data-testid="compare-introduced"]')?.getAttribute('href')).toContain('/fleet/revisions/rev-1');
    expect(b.querySelector('[data-testid="compare-introduced-unknown"]')?.textContent).toContain('unknown');
    expect(b.querySelector('table')).toBeNull();
  });

  it('says why it could not compare', async () => {
    compareFn.mockRejectedValue(new Error('revision "9.9.999" not found'));
    const b = render(CompareView, { service: 'payments', a: '9.9.999', b: 'latest', onclose: () => {} });
    await vi.waitFor(() => expect(b.querySelector('[data-testid="compare-error"]')?.textContent).toContain('not found'));
  });
});

describe('ContractHistory', () => {
  const revision = { service: { key: 'payments', label: 'payments' }, position: 4, revisions: 1000, previous: { kind: 'revision', key: 'rev-4', label: 'payments 9.9.115' } };

  it('reads the history once with the URL state and says where this revision sits', async () => {
    location.hash = '#/fleet/revisions/rev-3?hbrk=1&hsig=ci%40acme';
    historyFn.mockResolvedValue(big());
    const b = render(ContractHistory, { revision });
    await vi.waitFor(() => expect(b.querySelector('[data-testid="history-strip"]')).not.toBeNull());
    expect(historyFn).toHaveBeenCalledWith(expect.objectContaining({ service: 'payments', breaking: true, signer: 'ci@acme' }));
    expect(b.querySelector('[data-testid="history-position"]')?.textContent).toContain('Revision 4 of 1,000, newest first.');
    expect(b.querySelector('[data-testid="history-matching"]')?.textContent).toBe('1,000 of 1,000 revisions');
    expect(b.querySelector('table')).toBeNull();
  });

  it('writes ?compare=A..B, older first, when two steps are picked, and production vs latest names running', async () => {
    location.hash = '#/fleet/revisions/rev-3?hopen=9.9';
    historyFn.mockResolvedValue(big());
    const b = render(ContractHistory, { revision });
    await vi.waitFor(() => expect(b.querySelectorAll('.hst-pickbtn').length).toBeGreaterThan(2));
    const picks = [...b.querySelectorAll('.hst-pickbtn')] as HTMLButtonElement[];
    picks[0].click(); flushSync();
    picks[2].click(); flushSync();
    expect(decodeURIComponent(location.hash)).toContain('compare=9.9.117..9.9.119');
    (b.querySelector('[data-testid="history-prod-vs-latest"]') as HTMLButtonElement).click();
    expect(decodeURIComponent(location.hash)).toContain('compare=running:prod-eu..latest');
  });

  it('says when the history cannot be read', async () => {
    historyFn.mockRejectedValue(new Error('service "payments" not found'));
    const b = render(ContractHistory, { revision });
    await vi.waitFor(() => expect(b.querySelector('[data-testid="history-error"]')?.textContent).toContain('not found'));
  });
});
