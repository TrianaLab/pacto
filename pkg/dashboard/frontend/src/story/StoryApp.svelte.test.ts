// The story chrome (plan #640, P2): opening, demo bar, coach line, spotlight, ending
// and phone thumb bar, mounted over fixture frames. Motion and layout are checked in a
// real browser (P9); here the rules: what shows when, what is announced, where focus goes.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import type { Frame, Story } from './frames.types.ts';
import { STORAGE_KEY } from './engine.ts';
import StoryApp from './StoryApp.svelte';
import ThumbBar from './ThumbBar.svelte';

const flags: Record<string, boolean> = {};
function fixture(): Frame[] {
  const f = (id: string, act: Frame['act'], pace: Frame['pace']): Frame => ({
    id: id as Frame['id'], act, pace, world: 1,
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
    f('proposal', 'fix', 'settle'),
    f('callers', 'fix', 'hold'),
    f('refused', 'prod', 'hold'),
    f('why', 'prod', 'hold'),
    f('published', 'prod', 'hold'),
    f('request', 'approve', 'hold'),
    f('approve', 'approve', 'hold'),
    f('explore', 'end', 'button'),
  ];
}

function memStorage() {
  const data = new Map<string, string>();
  return { data, getItem: (k: string) => data.get(k) ?? null, setItem: (k: string, v: string) => void data.set(k, v), removeItem: (k: string) => void data.delete(k) };
}

// the fixture's demos: the tour over the frames above, and a second demo the opening's menu offers
const tour = (world: Story['world']): Story => ({
  id: 'fix', title: 'Fix a problem', line: 'The fixture tour.', frames: fixture(), world,
  acts: { fix: 'Fix', prod: 'Reach prod', approve: 'Approve' },
  recap: [['Fix', 'a fixed service'], ['Approve', 'by you']],
});
const other = (world: Story['world']): Story => ({
  id: 'delivery', title: 'Ship a change through Delivery', line: 'The fixture demo.', world,
  frames: [fixture()[0], { ...fixture()[2], id: 'see', act: 'see' }, fixture()[8]],
  acts: { see: 'Waiting' }, recap: [['Waiting', 'a change']],
});

let app: ReturnType<typeof mount> | null = null;
let storage: ReturnType<typeof memStorage>;
function open(props: Record<string, unknown> = {}) {
  const target = document.createElement('div');
  target.id = 'pacto-story-root';
  document.body.appendChild(target);
  const { world = vi.fn(async () => {}), ...rest } = props as { world?: Story['world'] };
  app = mount(StoryApp, { target, props: { stories: [tour(world), other(world)], storage, ready: Promise.resolve(), tickMs: 100, ...rest } });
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
  // jsdom lays nothing out: the target gets a box, and nothing covers it
  document.getElementById('t-callers')!.getBoundingClientRect = () => new DOMRect(10, 100, 100, 30);
  delete (document as { elementsFromPoint?: unknown }).elementsFromPoint;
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
    expect(text).toContain('Pick what you want to see.');
    expect(text).toContain('Downloads about 7 MB compressed, then runs in your browser. Nothing leaves this page.');
    expect(q('#sx-menu-h')?.textContent).toBe('Show me how');
    expect(byText('Shorter story')).toBeFalsy();
    expect(byText('Open the dashboard without the story')).toBeTruthy();
    // one menu, one demo per user story: the tour first, as the Start
    expect([...document.querySelectorAll('[data-story-pick]')].map((e) => e.getAttribute('data-story-pick'))).toEqual(['fix', 'delivery']);
    expect(q('[data-testid="story-start"]')?.getAttribute('data-story-pick')).toBe('fix');
  });

  it('states no size the build did not measure', () => {
    open({ downloadBytes: null });
    expect(document.body.textContent).not.toMatch(/about \d+ MB/);
    expect(document.body.textContent).toContain('then runs in your browser. Nothing leaves this page.');
  });

  it('starts at the first frame of Fix once the engine is ready', async () => {
    const world = vi.fn(async () => {});
    open({ world });
    await vi.advanceTimersByTimeAsync(0);
    q('[data-testid="story-start"]')!.click();
    await vi.advanceTimersByTimeAsync(0);
    expect(location.search).toBe('?frame=proposal');
    expect(location.hash).toBe('#/fixture/proposal');
    expect(world).toHaveBeenCalledWith(1);
  });

  it('marks frame 1 ready as soon as its control is drawn, never a timer tick later (the story timing budget)', async () => {
    const mark = vi.spyOn(performance, 'mark');
    open();
    await vi.advanceTimersByTimeAsync(0);
    q('[data-testid="story-start"]')!.click();
    await vi.advanceTimersByTimeAsync(0);
    const ready = () => mark.mock.calls.filter(([n]) => n === 'pacto:frame1-ready').length;
    expect(ready()).toBe(0);
    const b = document.createElement('button');
    b.id = 't-proposal';
    b.getBoundingClientRect = () => new DOMRect(10, 100, 100, 30);
    document.body.appendChild(b);
    await Promise.resolve();
    expect(ready(), 'before the next tick').toBe(1);
    mark.mockRestore();
  });

  it('the opening offers one Start and no shorter story', async () => {
    open();
    expect(byText('Shorter story')).toBeFalsy();
    expect(q('[data-testid="story-short"]')).toBeNull();
    await vi.advanceTimersByTimeAsync(0);
    q('[data-testid="story-start"]')!.click();
    await vi.advanceTimersByTimeAsync(0);
    expect(location.search).toBe('?frame=proposal');
    expect(q('[data-act="prod"]')?.querySelectorAll('.sx-dot').length).toBe(3);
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
    expect([dots('fix').length, dots('prod').length, dots('approve').length]).toEqual([2, 3, 2]);
    expect(q('[data-act="fix"]')!.querySelectorAll('.sx-dot.sx-done').length).toBe(2);
    expect(q('[data-act="prod"]')!.querySelectorAll('.sx-dot.sx-current').length).toBe(1);
    expect(q('[data-act="prod"]')!.getAttribute('aria-current')).toBe('step');
    expect(q('[data-testid="story-compact"]')?.textContent?.trim()).toBe('Pacto · Reach prod · 3 of 8');
  });

  it('TestActNameJumps', async () => {
    history.replaceState(null, '', '/demo/?frame=callers');
    open();
    q('[data-act="approve"]')!.click();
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
    const whole = vi.fn(async () => {});
    history.replaceState(null, '', '/demo/?frame=callers');
    open({ world, whole });
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    await vi.advanceTimersByTimeAsync(0);
    expect(location.search).toBe('');
    expect(whole, 'the full dashboard gets the whole world').toHaveBeenCalled();
    expect(world, 'leaving performs nothing the reader did not').not.toHaveBeenCalledWith(3);
    expect(storage.data.has(STORAGE_KEY)).toBe(false);
    expect(q('[data-testid="story-bar"]')).toBeNull();
    expect(byText('Replay the story')).toBeTruthy();
  });

  it('resumes the saved frame on reload', () => {
    storage.setItem(STORAGE_KEY, JSON.stringify({ frame: 'published', short: true }));
    open();
    expect(q('[data-testid="story-narration"]')?.textContent).toBe('Narration of published.');
    expect(q('[data-act="prod"]')!.querySelectorAll('.sx-dot').length).toBe(3);
  });

  it('the ending lists what changed and the platform, then Explore freely leaves', async () => {
    history.replaceState(null, '', '/demo/?frame=explore');
    const changes = vi.fn(async () => ({
      changed: [{ action: 'published', what: 'payments-service 2.3.0' }, { action: 'approved', what: 'payments-service 2.3.0' }],
      services: 92, domains: 18,
    }));
    open({ changes });
    await vi.advanceTimersByTimeAsync(0);
    const card = q('[data-testid="story-ending"]')!;
    expect(card.querySelector('h2')?.textContent).toBe('Fix a problem');
    expect(card.textContent).toContain('Fix a fixed service');
    expect(card.textContent).toContain('Narration of explore.');
    expect(card.textContent).toContain('approved payments-service 2.3.0');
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

describe('the demos', () => {
  it('a demo picked from the menu starts at its first step, its name in the address', async () => {
    open();
    await vi.advanceTimersByTimeAsync(0);
    q('[data-story-pick="delivery"]')!.click();
    await vi.advanceTimersByTimeAsync(0);
    expect(location.search).toBe('?story=delivery&frame=see');
    expect(q('[data-act="see"]')?.textContent).toContain('Waiting');
    expect(JSON.parse(storage.getItem(STORAGE_KEY)!)).toEqual({ story: 'delivery', frame: 'see' });
  });

  it('keeps every demo disabled until the engine is ready, then starts the one clicked (C9)', async () => {
    let up = () => {};
    open({ ready: new Promise<void>((r) => { up = r; }) });
    const picks = () => [...document.querySelectorAll<HTMLButtonElement>('[data-story-pick]')];
    expect(picks().every((b) => b.disabled)).toBe(true);
    await vi.advanceTimersByTimeAsync(2000);
    expect(q('.sx-fine')?.textContent).toBe('Starting the engine, 2 s: the demos open when it is ready.');
    up();
    await vi.advanceTimersByTimeAsync(0);
    expect(picks().every((b) => !b.disabled)).toBe(true);
    q('[data-story-pick="delivery"]')!.click();
    await vi.advanceTimersByTimeAsync(0);
    expect(location.search).toBe('?story=delivery&frame=see');
  });

  it('marks the demo a link starts while the engine starts, never the first one (C9)', async () => {
    history.replaceState(null, '', '/demo/?story=delivery');
    let up = () => {};
    open({ ready: new Promise<void>((r) => { up = r; }) });
    await vi.advanceTimersByTimeAsync(0);
    expect(q('[data-story-pick="delivery"]')?.getAttribute('aria-busy')).toBe('true');
    expect(q('[data-story-pick="fix"]')?.getAttribute('aria-busy')).toBe('false');
    up();
    await vi.advanceTimersByTimeAsync(0);
    expect(location.search).toBe('?story=delivery&frame=see');
  });

  it('?story with no frame (a page\'s Show me how) starts that demo at once', async () => {
    history.replaceState(null, '', '/demo/?story=delivery');
    open();
    await vi.advanceTimersByTimeAsync(0);
    expect(location.search).toBe('?story=delivery&frame=see');
    expect(q('[data-testid="story-opening"]')).toBeNull();
  });

  it('a reload resumes the demo the tab was in', () => {
    storage.setItem(STORAGE_KEY, JSON.stringify({ story: 'delivery', frame: 'see' }));
    open();
    expect(q('[data-act="see"]')).not.toBeNull();
  });
});

describe('the spotlight shows only what the reader can see', () => {
  const rect = (el: Element, top: number, h = 30) => { el.getBoundingClientRect = () => new DOMRect(10, top, 100, h); };
  it('never on a covered target, and says it waits for it', async () => {
    history.replaceState(null, '', '/demo/?frame=callers');
    const t = q('#t-callers')!;
    rect(t, 100);
    const cover = document.createElement('div');
    document.body.appendChild(cover);
    document.elementsFromPoint = () => [cover];
    open();
    await vi.advanceTimersByTimeAsync(1000);
    expect(q('[data-testid="story-spotlight"]'), 'covered: no spotlight').toBeNull();
    await vi.advanceTimersByTimeAsync(3000);
    expect(q('[data-testid="story-waiting"]')?.textContent).toBe('Waiting for the page to show it.');
    document.elementsFromPoint = () => [t];
    await vi.advanceTimersByTimeAsync(1000);
    expect(q('[data-testid="story-spotlight"]'), 'uncovered: the spotlight').not.toBeNull();
    expect(t.hasAttribute('data-story-target')).toBe(true);
    expect(q('[data-testid="story-waiting"]')).toBeNull();
  });

  it('a note (the toast) that covers the target moves to the top of the window, so the reader can press it', async () => {
    history.replaceState(null, '', '/demo/?frame=callers');
    const t = q('#t-callers')!;
    rect(t, 700);
    const toast = document.createElement('div');
    toast.id = 'toast';
    document.body.appendChild(toast);
    const up = () => document.documentElement.hasAttribute('data-toast-up');
    toast.getBoundingClientRect = () => new DOMRect(0, up() ? 80 : 690, 400, 40);
    document.elementsFromPoint = () => [up() ? t : toast];
    open();
    await vi.advanceTimersByTimeAsync(1000);
    expect(up(), 'the toast moved off the target').toBe(true);
    expect(q('[data-testid="story-spotlight"]')).not.toBeNull();
    // gone, it leaves no mark behind
    toast.hidden = true;
    await vi.advanceTimersByTimeAsync(500);
    expect(up()).toBe(false);
    toast.remove();
  });

  it('scrolls the box that hides the target before it points at it', async () => {
    history.replaceState(null, '', '/demo/?frame=callers');
    document.body.innerHTML = '<div id="box" style="overflow-y:auto"><button id="t-callers">checkout-api</button></div>';
    const box = q('#box')!, t = q('#t-callers')!;
    rect(box, 100, 200);
    Object.defineProperties(box, { scrollHeight: { value: 600 }, clientHeight: { value: 200 } });
    let top = 500;
    t.getBoundingClientRect = () => new DOMRect(10, top, 100, 30);
    box.scrollBy = ((o: ScrollToOptions) => { top -= o.top ?? 0; box.scrollTop += o.top ?? 0; }) as typeof box.scrollBy;
    document.elementsFromPoint = () => [t];
    open();
    await vi.advanceTimersByTimeAsync(2000);
    expect(top, 'the target is inside the box').toBeLessThanOrEqual(300 - 30);
    expect(top).toBeGreaterThanOrEqual(100);
    expect(q('[data-testid="story-spotlight"]')).not.toBeNull();
  });
});

describe('the story survives a curious reader (demo QA, #600 M16 phase 13b-1)', () => {
  it('a Skip whose action did not happen moves on and says so, never "Detected"', async () => {
    history.replaceState(null, '', '/demo/?frame=callers');
    const stories = [{ ...tour(async () => {}), frames: fixture().map((f) => (f.id === 'callers' ? { ...f, skip: async () => {} } : f)) }];
    open({ stories });
    await vi.advanceTimersByTimeAsync(300);
    byText('Skip')!.click();
    await vi.advanceTimersByTimeAsync(3500);
    expect(location.search).toBe('?frame=refused');
    expect(q('[data-testid="story-detected"]')).toBeNull();
    expect(q('[data-testid="story-skipped"]')?.textContent).toBe('Skipped: Action of callers. It did not happen.');
  });

  it('browser Back re-routes the dashboard and the address keeps the current frame', async () => {
    history.replaceState(null, '', '/demo/?frame=callers#/fixture/callers');
    open();
    await vi.advanceTimersByTimeAsync(300);
    const hashes: string[] = [];
    const on = () => hashes.push(location.hash);
    window.addEventListener('hashchange', on);
    history.replaceState(null, '', '/demo/?frame=proposal#/elsewhere');
    window.dispatchEvent(new PopStateEvent('popstate'));
    window.removeEventListener('hashchange', on);
    expect(hashes, 'the dashboard routes on hashchange only').toEqual(['#/elsewhere']);
    expect(location.search).toBe('?frame=callers');
  });

  it('a story scroll does not count as waiting: only the timer does', async () => {
    history.replaceState(null, '', '/demo/?frame=callers');
    document.body.innerHTML = '';
    open();
    await vi.advanceTimersByTimeAsync(200);
    for (let i = 0; i < 40; i++) window.dispatchEvent(new Event('scroll'));
    flushSync();
    expect(q('[data-testid="story-waiting"]')).toBeNull();
  });

  it('a reader who left the step is offered the way back once the story waits', async () => {
    history.replaceState(null, '', '/demo/?frame=callers#/fixture/callers');
    document.body.innerHTML = '';
    open();
    await vi.advanceTimersByTimeAsync(300);
    location.hash = '#/somewhere-else';
    await vi.advanceTimersByTimeAsync(4000);
    const back = q('[data-testid="story-take-back"]');
    expect(back?.textContent).toBe('Take me back');
    back!.click();
    expect(location.hash).toBe('#/fixture/callers');
  });

  it('while the engine prepares the step the coach says so, never that the page is missing', async () => {
    history.replaceState(null, '', '/demo/?frame=callers');
    document.body.innerHTML = '';
    let finish = () => {};
    open({ world: vi.fn(() => new Promise<void>((r) => { finish = r; })) });
    await vi.advanceTimersByTimeAsync(5000);
    expect(q('[data-testid="story-waiting"]')?.textContent).toBe('Getting the engine ready…');
    finish();
    await vi.advanceTimersByTimeAsync(5000);
    expect(q('[data-testid="story-waiting"]')?.textContent).toBe('Waiting for the page to show it.');
  });

  it('once detected the spotlight goes to the result only, never back to the control', async () => {
    history.replaceState(null, '', '/demo/?frame=callers');
    document.getElementById('r-callers')!.remove();
    open();
    flags.callers = true;
    await vi.advanceTimersByTimeAsync(1000);
    expect(q('#t-callers')!.hasAttribute('data-story-target')).toBe(false);
  });
});
