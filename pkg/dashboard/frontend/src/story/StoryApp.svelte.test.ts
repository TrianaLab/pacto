// The story chrome (plan #640, P2): opening, demo bar, coach line, spotlight, ending
// and phone thumb bar, mounted over fixture frames. Motion and layout are checked in a
// real browser (P9); here the rules: what shows when, what is announced, where focus goes.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import type { Frame } from './frames.types.ts';
import { STORAGE_KEY } from './engine.ts';
import StoryApp from './StoryApp.svelte';
import ThumbBar from './ThumbBar.svelte';

const flags: Record<string, boolean> = {};
function fixture(): Frame[] {
  const f = (id: Frame['id'], act: Frame['act'], pace: Frame['pace']): Frame => ({
    id, act, pace, world: 1,
    route: () => (act === 'open' ? '' : `#/fixture/${id}`),
    narration: `Narration of ${id}.`,
    action: `Action of ${id}.`,
    detected: `${id} selected`,
    target: () => document.getElementById(`t-${id}`),
    result: () => document.getElementById(`r-${id}`),
    done: () => flags[id] === true,
    skip: async () => { flags[id] = true; },
  });
  return [
    f('open', 'open', 'button'),
    f('proposal', 'see', 'settle'),
    f('callers', 'see', 'hold'),
    f('refused', 'gate', 'hold'),
    f('why', 'gate', 'hold'),
    f('published', 'gate', 'hold'),
    f('request', 'deliver', 'hold'),
    f('approve', 'deliver', 'hold'),
    f('explore', 'end', 'button'),
  ];
}

function memStorage() {
  const data = new Map<string, string>();
  return { data, getItem: (k: string) => data.get(k) ?? null, setItem: (k: string, v: string) => void data.set(k, v), removeItem: (k: string) => void data.delete(k) };
}

let app: ReturnType<typeof mount> | null = null;
let storage: ReturnType<typeof memStorage>;
function open(props: Record<string, unknown> = {}) {
  const target = document.createElement('div');
  target.id = 'pacto-story-root';
  document.body.appendChild(target);
  app = mount(StoryApp, { target, props: { frames: fixture(), storage, world: vi.fn(async () => {}), ready: Promise.resolve(), tickMs: 100, ...props } });
  flushSync();
  return target;
}
const q = (sel: string) => document.querySelector<HTMLElement>(sel);
const byText = (text: string) => [...document.querySelectorAll<HTMLElement>('button, a')].find((b) => b.textContent?.trim() === text);
const nextButtons = () => [...document.querySelectorAll('button')].filter((b) => b.textContent?.trim() === 'Next');

beforeEach(() => {
  vi.useFakeTimers();
  storage = memStorage();
  for (const k of Object.keys(flags)) delete flags[k];
  document.body.innerHTML = '<button id="t-callers">checkout-api</button><div id="r-callers">detail</div>';
  history.replaceState(null, '', '/demo/');
});
afterEach(() => {
  if (app) unmount(app);
  app = null;
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('story chrome', () => {
  it('TestOpeningCopyMatchesStoryboard', () => {
    open({ downloadBytes: 7_100_000 });
    expect(q('h1')?.textContent).toBe('Let agents change your platform safely.');
    const text = document.body.textContent ?? '';
    expect(text).toContain('An agent changed this platform a minute ago. Follow its three changes in the dashboard and see what Pacto let through.');
    expect(text).toContain('Downloads about 7 MB, then runs in your browser. Nothing leaves this page.');
    expect(byText('Start the demo')).toBeTruthy();
    expect(byText('Shorter story')).toBeFalsy();
    expect(byText('Open the dashboard without the story')).toBeTruthy();
    for (const line of ['Seewho owns it and who calls it', 'Gatewhat breaks and what passes', 'Deliverinfrastructure through an offering']) {
      expect([...document.querySelectorAll('[data-testid="story-act-line"]')].map((e) => e.textContent?.replace(/\s+/g, ''))).toContain(line.replace(/\s+/g, ''));
    }
  });

  it('states no size the build did not measure', () => {
    open({ downloadBytes: null });
    expect(document.body.textContent).not.toMatch(/about \d+ MB/);
    expect(document.body.textContent).toContain('then runs in your browser. Nothing leaves this page.');
  });

  it('starts at the first frame of See once the engine is ready', async () => {
    const world = vi.fn(async () => {});
    open({ world });
    byText('Start the demo')!.click();
    await vi.advanceTimersByTimeAsync(0);
    expect(location.search).toBe('?frame=proposal');
    expect(location.hash).toBe('#/fixture/proposal');
    expect(world).toHaveBeenCalledWith(1);
  });

  it('the opening offers one Start and no shorter story', async () => {
    open();
    expect(byText('Shorter story')).toBeFalsy();
    expect(q('[data-testid="story-short"]')).toBeNull();
    q('[data-testid="story-start"]')!.click();
    await vi.advanceTimersByTimeAsync(0);
    expect(location.search).toBe('?frame=proposal');
    expect(q('[data-act="gate"]')?.querySelectorAll('.sx-dot').length).toBe(3);
  });

  it('TestNextHiddenWhileActingOnHoldFrames', async () => {
    history.replaceState(null, '', '/demo/?frame=callers');
    open();
    await vi.advanceTimersByTimeAsync(300);
    expect(nextButtons()).toEqual([]);
    expect(byText('Skip')).toBeTruthy();
    flags.callers = true;
    await vi.advanceTimersByTimeAsync(300);
    expect(nextButtons().length).toBeGreaterThan(0);
    expect(q('[data-testid="story-detected"]')?.textContent).toBe('Detected: callers selected ✓');
    await vi.advanceTimersByTimeAsync(10_000);
    expect(location.search).toBe('?frame=callers');
  });

  it('TestDotsGroupedByAct', () => {
    history.replaceState(null, '', '/demo/?frame=refused');
    open();
    const dots = (act: string) => q(`[data-act="${act}"]`)!.querySelectorAll('.sx-dot');
    expect([dots('see').length, dots('gate').length, dots('deliver').length]).toEqual([2, 3, 2]);
    expect(q('[data-act="see"]')!.querySelectorAll('.sx-dot.sx-done').length).toBe(2);
    expect(q('[data-act="gate"]')!.querySelectorAll('.sx-dot.sx-current').length).toBe(1);
    expect(q('[data-act="gate"]')!.getAttribute('aria-current')).toBe('step');
    expect(q('[data-testid="story-compact"]')?.textContent?.trim()).toBe('Pacto · Gate · 3 of 8');
  });

  it('TestActNameJumps', async () => {
    history.replaceState(null, '', '/demo/?frame=callers');
    open();
    q('[data-act="deliver"]')!.click();
    await vi.advanceTimersByTimeAsync(0);
    expect(location.search).toBe('?frame=request');
    expect(q('[data-testid="story-narration"]')?.textContent).toBe('Narration of request.');
  });

  it('TestNarrationAnnouncedOnce', async () => {
    history.replaceState(null, '', '/demo/?frame=callers');
    const root = open();
    const live = root.querySelectorAll('[role="status"]');
    expect(live.length).toBe(1);
    const seen: string[] = [];
    const take = () => { const t = live[0].textContent ?? ''; if (seen.at(-1) !== t) seen.push(t); };
    for (let i = 0; i < 5; i++) { await vi.advanceTimersByTimeAsync(100); take(); }
    flags.callers = true;
    for (let i = 0; i < 5; i++) { await vi.advanceTimersByTimeAsync(100); take(); }
    expect(seen).toEqual(['Narration of callers.', 'Detected: callers selected ✓']);
  });

  it('TestFocusMovesToNarration', async () => {
    history.replaceState(null, '', '/demo/?frame=callers');
    open();
    await vi.advanceTimersByTimeAsync(0);
    expect(document.activeElement).toBe(q('[data-testid="story-narration"]'));
  });

  it('leaves focus on the target when the visitor is already on it', async () => {
    history.replaceState(null, '', '/demo/?frame=callers');
    q('#t-callers')!.focus();
    open();
    await vi.advanceTimersByTimeAsync(0);
    expect(document.activeElement).toBe(q('#t-callers'));
  });

  it('TestReducedMotionNoTransition', async () => {
    const media = (reduce: boolean) => ((query: string) => ({ matches: reduce && query.includes('reduce'), media: query, addEventListener() {}, removeEventListener() {} })) as unknown as typeof matchMedia;
    history.replaceState(null, '', '/demo/?frame=callers');
    vi.stubGlobal('matchMedia', media(false));
    open();
    // the spotlight waits for the window to rest (two quiet ticks) before it shows
    await vi.advanceTimersByTimeAsync(200);
    expect(q('[data-testid="story-spotlight"]')).toBeNull();
    await vi.advanceTimersByTimeAsync(800);
    expect(q('[data-testid="story-spotlight"]')!.style.transition).not.toBe('none');
    unmount(app!);
    vi.stubGlobal('matchMedia', media(true));
    open();
    await vi.advanceTimersByTimeAsync(1000);
    expect(q('[data-testid="story-spotlight"]')!.style.transition).toBe('none');
    expect(q('[data-testid="story-spotlight"]')!.classList.contains('still')).toBe(true);
  });

  it('TestThumbBarTargets44px', () => {
    const target = document.createElement('div');
    document.body.appendChild(target);
    app = mount(ThumbBar, { target, props: { canNext: true, canSkip: true, onnext() {}, onskip() {}, onback() {} } });
    flushSync();
    const buttons = target.querySelectorAll('button');
    expect(buttons.length).toBe(2);
    for (const b of buttons) expect(getComputedStyle(b).minHeight).toBe('44px');
  });

  it('TestThumbBarNamesTheFrameAction', () => {
    const target = document.createElement('div');
    document.body.appendChild(target);
    let skipped = 0;
    app = mount(ThumbBar, { target, props: { action: 'Approve as alice@acme.io', canNext: false, canSkip: true, onnext() {}, onskip() { skipped++; }, onback() {} } });
    flushSync();
    const buttons = [...target.querySelectorAll('button')].map((b) => b.textContent?.trim());
    expect(buttons).toEqual(['Approve as alice@acme.io']);
    target.querySelector('button')!.click();
    expect(skipped).toBe(1);
  });

  it('TestSwipeLeftIsNext', async () => {
    history.replaceState(null, '', '/demo/?frame=callers');
    open();
    const swipe = (from: number, to: number, pointerType = 'touch') => {
      for (const [type, x] of [['pointerdown', from], ['pointerup', to]] as const) {
        const e = new MouseEvent(type, { clientX: x, clientY: 200, bubbles: true });
        Object.defineProperty(e, 'pointerType', { value: pointerType });
        window.dispatchEvent(e);
      }
    };
    swipe(300, 100);
    await vi.advanceTimersByTimeAsync(0);
    expect(location.search).toBe('?frame=callers');
    flags.callers = true;
    await vi.advanceTimersByTimeAsync(200);
    swipe(300, 100, 'mouse');
    await vi.advanceTimersByTimeAsync(0);
    expect(location.search).toBe('?frame=callers');
    swipe(300, 100);
    await vi.advanceTimersByTimeAsync(0);
    expect(location.search).toBe('?frame=refused');
    swipe(100, 300);
    await vi.advanceTimersByTimeAsync(0);
    expect(location.search).toBe('?frame=callers');
  });

  it('Escape leaves the story for the full dashboard', async () => {
    const world = vi.fn(async () => {});
    history.replaceState(null, '', '/demo/?frame=callers');
    open({ world });
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    await vi.advanceTimersByTimeAsync(0);
    expect(location.search).toBe('');
    expect(world).toHaveBeenLastCalledWith(3);
    expect(storage.data.has(STORAGE_KEY)).toBe(false);
    expect(q('[data-testid="story-bar"]')).toBeNull();
    expect(byText('Replay the story')).toBeTruthy();
  });

  it('hides the dashboard\'s Start here strip while the story runs and gives it back on leaving', async () => {
    history.replaceState(null, '', '/demo/?frame=callers');
    open();
    expect(document.documentElement.hasAttribute('data-story')).toBe(true);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    await vi.advanceTimersByTimeAsync(0);
    expect(document.documentElement.hasAttribute('data-story')).toBe(false);
  });

  it('resumes the saved frame on reload', () => {
    storage.setItem(STORAGE_KEY, JSON.stringify({ frame: 'published', short: true }));
    open();
    expect(q('[data-testid="story-narration"]')?.textContent).toBe('Narration of published.');
    expect(q('[data-act="gate"]')!.querySelectorAll('.sx-dot').length).toBe(3);
  });

  it('the ending lists what changed and the platform, then Explore freely leaves', async () => {
    history.replaceState(null, '', '/demo/?frame=explore');
    const changes = vi.fn(async () => ({
      changed: [{ action: 'refused', what: 'payments-api 5.0.0' }, { action: 'published', what: 'payments-api 4.3.0' }],
      services: 92, domains: 18,
    }));
    open({ changes });
    await vi.advanceTimersByTimeAsync(0);
    const card = q('[data-testid="story-ending"]')!;
    expect(card.querySelector('h2')?.textContent).toBe('See, Gate and Deliver');
    expect(card.textContent).toContain('Narration of explore.');
    expect(card.textContent).toContain('refused payments-api 5.0.0');
    expect(card.textContent).toContain('92 services in 18 domains');
    expect(byText('Install Pacto')?.getAttribute('href')).toBe('../installation/');
    expect(q('[data-testid="story-bar"]')?.textContent).toContain('Story complete');
    byText('Explore freely')!.click();
    await vi.advanceTimersByTimeAsync(0);
    expect(q('[data-testid="story-ending"]')).toBeNull();
    expect(q('[data-testid="story-bar"]')).toBeNull();
    expect(byText('Replay the story')).toBeTruthy();
  });
});
