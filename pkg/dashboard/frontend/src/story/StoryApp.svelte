<script lang="ts">
  // The story's root (plan #640, P2). It drives the real dashboard from outside: it
  // reads the URL, the frames' detectors and the app's own ARIA state, and the app
  // holds no story code. The engine (engine.ts) owns every rule; this file wires it
  // to the page: the timer, the keys, the world steps, the URL and focus.
  import { onMount, tick } from 'svelte';
  import { STORAGE_KEY, createStory, parseDeepLink, progress, resume, type State, type StoryStorage } from './engine.ts';
  import { storyKey } from './keys.ts';
  import type { Frame, StoryChanges } from './frames.types.ts';
  import { prefersReducedMotion } from '../lib/motion.ts';
  import DemoBar from './DemoBar.svelte';
  import Coach from './Coach.svelte';
  import Spotlight from './Spotlight.svelte';
  import Opening from './Opening.svelte';
  import Ending from './Ending.svelte';
  import ThumbBar from './ThumbBar.svelte';

  interface Props {
    frames: Frame[];
    // Brings the engine to what a frame needs (Frame.world); idempotent.
    world: (k: number) => Promise<unknown>;
    // Brings the engine to the whole world, for the full dashboard after the story; idempotent.
    whole?: () => Promise<unknown>;
    // Resolves once the engine in the worker answers.
    ready: Promise<unknown>;
    downloadBytes?: number | null;
    storage?: StoryStorage;
    changes?: () => Promise<StoryChanges>;
    tickMs?: number;
    onreplay?: () => void;
  }
  let {
    frames, world, whole = async () => {}, ready, downloadBytes = null, storage = sessionStorage,
    changes = () => Promise.reject(new Error('no reader')), tickMs = 200,
    onreplay = () => location.assign(location.pathname),
  }: Props = $props();

  let view = $state<State | null>(null);
  let announce = $state('');
  let waiting = $state<number | null>(null);
  let rect = $state<{ top: number; left: number; width: number; height: number } | null>(null);
  let sentence = $state<HTMLElement | null>(null);
  let dock = $state<HTMLElement | null>(null);
  let coachHost = $state<HTMLElement | null>(null);
  const reduced = prefersReducedMotion();
  // On a phone the coach line sits in the page under what it points at (storyboard phone
  // frames); the controls stay in the thumb bar.
  const phone = typeof matchMedia === 'undefined' ? null : matchMedia('(max-width: 640px)');
  // What the story keeps in view: the frame's control, then its result, per frame,
  // detection and window size. Once the reader scrolls, clicks or types, it stops: a
  // reader who looks elsewhere is never pulled back.
  let keptFor = '';
  let touched = false;
  let lastY = -1;
  let still = 0;
  let nudges = 0;
  // The spotlight waits until what it points at is in view and has stopped moving (one tick
  // at the same place): the scroll comes first, then the highlight, one thing at a time.
  let lastR: DOMRect | null = null;
  // the spotlight has come to rest on this frame's element: the story moves the window no more for it
  let lit = false;
  let instant = $state(false);
  // a dialog of the dashboard is open: the coach line and the spotlight go over the dialog,
  // so the reader can act in it and still reach Next
  let raised = $state(false);
  const FIRST_READY = 'pacto:frame1-ready';
  const frameOf = (id: string) => frames.find((f) => f.id === id)!;
  const story = boot();
  const frame = $derived(view ? frameOf(view.frame) : null);
  const canNext = $derived.by(() => (view ? story.canNext() : false));
  const canSkip = $derived(!!view && !!frame && frame.pace !== 'button' && !view.detected);
  const prog = $derived(view ? progress(view, story.frames) : null);
  const at = $derived(view ? story.frames.filter((f) => f.act !== 'open').findIndex((f) => f.id === view!.frame) + 1 : 0);

  function boot() {
    const link = parseDeepLink(location.search);
    const saved = link.frame ? null : resume(storage);
    return createStory({ frames, frame: link.frame ?? saved?.frame ?? null, storage, onChange: handle });
  }

  function handle(s: State) {
    const prev = view;
    view = s;
    if (s.phase === 'done') {
      if (prev?.phase !== 'done') left();
    } else if (s.frame !== prev?.frame || prev.phase === 'done') {
      enter(s);
    } else if (s.detected && !prev.detected) {
      announce = `Detected: ${frameOf(s.frame).detected} ✓`;
    }
  }

  // Still on this frame: a later Next, Back or Leave cancels a step that was waiting.
  const current = (id: string) => view?.frame === id && view.phase !== 'done';

  async function enter(s: State) {
    const f = frameOf(s.frame);
    announce = f.act === 'open' ? '' : f.narration;
    const q = new URLSearchParams({ frame: f.id });
    history.replaceState(history.state, '', `${location.pathname}?${q}${location.hash}`);
    await tick();
    if (!current(f.id)) return;
    // Focus goes to the sentence, unless the visitor is already on the control it names.
    if (f.act !== 'open' && f.act !== 'end' && !f.target()?.contains(document.activeElement)) sentence?.focus();
    await world(f.world);
    if (!current(f.id)) return;
    const route = f.route(f.world);
    if (route && location.hash !== route) location.hash = route;
  }

  // Leaving at any frame opens the full dashboard over the whole world.
  async function left() {
    announce = '';
    history.replaceState(history.state, '', `${location.pathname}${location.hash}`);
    await whole();
    if (!location.hash || location.hash === '#') location.hash = '#/';
  }

  async function start() {
    if (waiting !== null) return;
    waiting = 0;
    const counter = setInterval(() => (waiting = (waiting ?? 0) + 1), 1000);
    try {
      await ready;
    } finally {
      clearInterval(counter);
      waiting = null;
    }
    story.start();
  }
  const next = () => (frame?.act === 'open' ? start() : story.next());
  const replay = () => {
    storage.removeItem(STORAGE_KEY);
    onreplay();
  };

  function key(e: KeyboardEvent) {
    if (!view || view.phase === 'done') return;
    const k = storyKey(e, document.activeElement, canNext);
    if (!k) return;
    e.preventDefault();
    if (k === 'next') next();
    else if (k === 'back') story.back();
    else story.leave();
  }

  // fromScroll: the window scrolled under a shown spotlight, which follows at once instead of gliding behind.
  function measure(fromScroll = false) {
    const f = frame;
    const el = !view || !f || f.act === 'open' || f.act === 'end' || view.phase === 'done' ? null : ((view.detected ? f.result() : null) ?? f.target());
    raised = !!el && !!document.querySelector('#dlg-root .dlg');
    if (coachHost) place(coachHost, phone?.matches ? el : null);
    // The first frame's control is on screen and its detector armed (the timing budget).
    if (el && f === story.frames.find((x) => x.act !== 'open') && !view!.detected && !performance.getEntriesByName(FIRST_READY).length) performance.mark(FIRST_READY);
    const shown = !!el && !!view && keep(el, `${view.frame}:${view.detected}:${innerWidth}x${innerHeight}`);
    const r = el?.getBoundingClientRect();
    const steady = !!r && !!lastR && Math.abs(r.top - lastR.top) < 1 && Math.abs(r.left - lastR.left) < 1 && Math.abs(r.width - lastR.width) < 1 && Math.abs(r.height - lastR.height) < 1;
    lastR = r ?? null;
    if (!r || !shown) { rect = null; if (coachHost) float(coachHost, null); return; }
    if (!rect && !steady) return;
    // What shows of el is outlined: a result taller than the room, between the top bar and the coach's strip.
    const cs = getComputedStyle(document.documentElement);
    const top = parseFloat(cs.scrollPaddingTop) || 0, room = innerHeight - (parseFloat(cs.scrollPaddingBottom) || 0);
    const t = Math.max(r.top, top), b = Math.min(r.bottom, room);
    const next = { top: t, left: r.left, width: r.width, height: Math.max(0, b - t) };
    if (coachHost) float(coachHost, next);
    if (rect && rect.top === next.top && rect.left === next.left && rect.width === next.width && rect.height === next.height) return;
    instant = fromScroll && !!rect;
    rect = next;
  }

  // On a wider screen the coach line stands next to what it points at: under it when there
  // is room, else above it, else in its strip at the foot of the window, which the scroll
  // keeps clear. It never covers the spotlit element. A new place fades in, never slides.
  const GAP = 14;
  // where the coach stands now: 'dock', or its place beside the target; a target that moves a little leaves it there
  let at0: 'dock' | { x: number; y: number } | '' = '';
  function float(host: HTMLElement, r: { top: number; left: number; width: number; height: number } | null) {
    if (!r || phone?.matches) {
      if (host.dataset.float && phone?.matches) { host.removeAttribute('style'); delete host.dataset.float; at0 = ''; }
      return;
    }
    const top = parseFloat(getComputedStyle(document.documentElement).scrollPaddingTop) || 0;
    const w = Math.min(640, innerWidth - 32);
    host.style.width = `${w}px`;
    const h = host.offsetHeight;
    const left = Math.round(Math.min(Math.max(16, r.left), innerWidth - w - 16));
    let y: number | null = Math.round(r.top + r.height + 6 + GAP);
    if (y + h > innerHeight - 8) y = Math.round(r.top - 6 - GAP - h);
    if (y < top + 4) y = null;
    const at = y === null ? 'dock' as const : { x: left, y };
    if (at === at0 || (typeof at === 'object' && typeof at0 === 'object' && Math.abs(at.x - at0.x) < 24 && Math.abs(at.y - at0.y) < 24 && !covers(at0, h, w, r))) return;
    at0 = at;
    if (y === null) { host.removeAttribute('style'); host.dataset.float = 'dock'; }
    else { Object.assign(host.style, { position: 'fixed', top: `${y}px`, left: `${left}px`, width: `${w}px` }); host.dataset.float = 'next'; }
    if (!reduced) host.animate?.([{ opacity: 0 }, { opacity: 1 }], { duration: 400, easing: 'ease-out' });
  }
  const covers = (p: { x: number; y: number }, h: number, w: number, r: { top: number; left: number; width: number; height: number }) =>
    p.x < r.left + r.width + 6 && p.x + w > r.left - 6 && p.y < r.top + r.height + 6 && p.y + h > r.top - 6;

  // Keeps the control, then the result, between the dashboard's top bar and the fixed
  // coach and thumb bar (both are the page's scroll padding), through the page filling
  // in around it. Only the window scrolls: a clipped preview opens through its own Show
  // all, never by scrolling a box that hides its overflow. At rest, no other control is
  // left half under the top bar or the chrome: the smaller move that keeps the element
  // in view takes it fully out from under, or fully under.
  // Answers whether the spotlight may show on el: el is in view and the window has come to
  // rest (two ticks without a scroll, the story's own nudges done). Once it shows, it stays
  // while el is in view and the story moves the window no more.
  function keep(el: Element, at: string): boolean {
    if (at !== keptFor) { keptFor = at; touched = false; still = 0; nudges = 0; lit = false; }
    const cs = getComputedStyle(document.documentElement);
    const top = parseFloat(cs.scrollPaddingTop) || 0;
    const room = innerHeight - (parseFloat(cs.scrollPaddingBottom) || 0);
    const r = el.getBoundingClientRect();
    const tall = r.height > room - top;
    const fits = (d: number) => (tall ? r.top - d >= top && r.top - d < room : r.top - d >= top && r.bottom - d <= room);
    // A reader who looked elsewhere is never pulled back: the spotlight shows while el is anywhere on screen.
    if (touched) return r.bottom > top && r.top < room;
    if (!fits(0)) {
      const clip = clippedBy(el, r);
      const more = clip?.closest('[data-testid="preview-section"]')?.querySelector<HTMLElement>('[data-testid="preview-show-all"][aria-expanded="false"]');
      if (more) more.click();
      else scrollBy({ top: tall ? r.top - top : r.top + r.height / 2 - (top + room) / 2, behavior: reduced ? 'auto' : 'smooth' });
      still = 0;
      lit = false;
      return false;
    }
    still = scrollY === lastY ? still + 1 : 0;
    lastY = scrollY;
    if (lit) return true;
    if (still < 2) return false;
    // A few nudges at most: two controls a chrome's height apart could trade places forever.
    if (nudges >= 3) return (lit = true);
    const lines = [top, room].filter((l) => l > 0 && l < innerHeight);
    for (const c of document.querySelectorAll('#shell-wrap :is(a[href], button, input, select, textarea, summary, [tabindex="0"])')) {
      const b = c.getBoundingClientRect();
      const line = b.width > 0 ? lines.find((l) => b.top < l && b.bottom > l) : undefined;
      if (line === undefined || c.contains(el) || el.contains(c) || stuck(c)) continue;
      // Whole pixels past the line: a fraction of a pixel scrolls nowhere and still overlaps.
      const d = [Math.ceil(b.bottom - line) + 1, Math.floor(b.top - line) - 1].sort((x, y) => Math.abs(x) - Math.abs(y)).find(fits);
      if (d === undefined) continue;
      nudges++;
      still = 0;
      scrollBy(0, d);
      return false;
    }
    return (lit = true);
  }
  // A control in a sticky or fixed box stays where it is whatever the window does.
  function stuck(c: Element): boolean {
    for (let p: Element | null = c; p && p.id !== 'shell-wrap'; p = p.parentElement) {
      if (/^(sticky|fixed)$/.test(getComputedStyle(p).position)) return true;
    }
    return false;
  }
  function clippedBy(el: Element, r: DOMRect): Element | null {
    for (let p = el.parentElement; p && p !== document.body; p = p.parentElement) {
      if (getComputedStyle(p).overflowY === 'visible') continue;
      const b = p.getBoundingClientRect();
      if (r.top < b.top || r.bottom > b.bottom) return p;
    }
    return null;
  }

  // The block the phone coach follows: climbs out of lists, tables, drawings, links, rows
  // and clipped previews, to a box laid out top to bottom that shows all it holds, so the
  // sentence never splits a row or a list and is never cut.
  const NO_HOST = 'ul, ol, dl, table, svg, a, button, p, h1, h2, h3, h4, h5, h6, summary, label';
  function blockOf(el: Element): Element {
    let e = el;
    for (let p = e.parentElement; p && p.id !== 'shell-wrap' && p !== document.body; e = p, p = p.parentElement) {
      const cs = getComputedStyle(p);
      const flow = (cs.display === 'block' || cs.display === 'flow-root' || (cs.display.endsWith('flex') && cs.flexDirection.startsWith('column')))
        && cs.overflowX === 'visible' && cs.overflowY === 'visible';
      if (flow && !p.closest(NO_HOST) && !getComputedStyle(e).display.startsWith('inline')) break;
    }
    return e;
  }
  function place(host: HTMLElement, el: Element | null) {
    const block = el ? blockOf(el) : null;
    if (block) {
      if (block.nextElementSibling !== host) block.after(host);
    } else if (dock && host.parentElement !== dock) dock.prepend(host);
    host.dataset.inline = block ? 'true' : 'false';
  }

  onMount(() => {
    const timer = setInterval(() => { story.tick(); measure(); }, tickMs);
    const input = () => { story.inputAt(); touched = true; };
    const INPUT = ['pointerdown', 'wheel', 'keydown'] as const;
    for (const ev of INPUT) window.addEventListener(ev, input, { capture: true, passive: true });
    const scrolled = () => measure(true);
    window.addEventListener('scroll', scrolled, true);
    return () => {
      clearInterval(timer);
      for (const ev of INPUT) window.removeEventListener(ev, input, { capture: true });
      window.removeEventListener('scroll', scrolled, true);
    };
  });

  // The opening and the ending cover the app: keep it out of the tab order meanwhile.
  // Only then: the dashboard's own dialogs make it inert too, and a frame change never undoes that.
  $effect(() => {
    const app = document.getElementById('shell-wrap');
    if (!app || !view || view.phase === 'done' || (frame?.act !== 'open' && frame?.act !== 'end')) return;
    app.inert = true;
    return () => { app.inert = false; };
  });

  // The coach host moves into the page on a phone: take it out with the frame.
  $effect(() => {
    const h = coachHost;
    return () => h?.remove();
  });

  // The coach is fixed at the foot of the page: reserve its height so it never covers
  // the control or the result it points at.
  $effect(() => {
    const el = dock;
    if (!el) return;
    const root = document.documentElement.style;
    // The scroll padding keeps a focused control, and what the story points at, out from
    // under the top bar and the coach. The room goes at the foot of the dashboard's own
    // page, so its sidebar still runs to the window bottom there.
    root.scrollPaddingTop = 'var(--navbar-h)';
    // A coach that stands next to its target still keeps its strip at the foot, where it goes when there is no room beside.
    const ro = new ResizeObserver(() => {
      const h = phone?.matches || !coachHost ? el.offsetHeight : Math.max(el.offsetHeight, coachHost.offsetHeight + 16);
      root.setProperty('--story-dock', `${h}px`);
      root.scrollPaddingBottom = `${h}px`;
    });
    ro.observe(el);
    if (coachHost) ro.observe(coachHost);
    return () => { ro.disconnect(); root.removeProperty('--story-dock'); root.scrollPaddingTop = ''; root.scrollPaddingBottom = ''; };
  });
</script>

<svelte:window onkeydown={key} />

<div class="visually-hidden" role="status" aria-live="polite">{announce}</div>
{#if view && frame && prog}
  {#if view.phase === 'done'}
    <div class="sx-replay"><button type="button" onclick={replay}>Replay the story</button></div>
  {:else if frame.act === 'open'}
    <Opening {downloadBytes} {waiting} onstart={start} onleave={() => story.leave()} />
  {:else}
    <DemoBar
      acts={prog.acts} act={frame.act} {at} total={prog.total} ended={frame.act === 'end'} {canNext}
      onjump={(a) => story.jumpToAct(a)} onleave={() => story.leave()} onback={() => story.back()} onnext={next} onreplay={replay}
    />
    {#if frame.act === 'end'}
      <Ending narration={frame.narration} {changes} onexplore={() => story.leave()} onreplay={replay} />
    {:else}
      <Spotlight {rect} {reduced} {instant} {raised} />
      <div class="sx-dock" class:raised data-over-dialog={raised ? '' : undefined} bind:this={dock}>
        <div class="sx-coach-host" bind:this={coachHost}>
          <Coach
            narration={frame.narration} detected={view.detected ? frame.detected : null} {canSkip} {canNext}
            bind:sentence onskip={() => story.skip()} onnext={next}
          />
        </div>
        <ThumbBar action={frame.thumb ?? null} {canSkip} {canNext} onskip={() => story.skip()} onnext={next} onback={() => story.back()} />
      </div>
    {/if}
  {/if}
{/if}

<style>
  .sx-dock { position: fixed; left: 0; right: 0; bottom: 0; z-index: var(--z-topbar); display: grid; padding: 0 var(--sp-4) var(--sp-4); pointer-events: none; }
  .sx-dock.raised { z-index: var(--z-skip); }
  .sx-dock > :global(*) { pointer-events: auto; width: 100%; max-width: 72rem; justify-self: center; }
  :global(.sx-coach-host[data-inline='true']) { margin: var(--sp-3) 0; }
  .sx-replay { display: flex; justify-content: flex-end; padding: var(--sp-1) var(--sp-4); background: var(--c-bg); }
  .sx-replay button { appearance: none; border: 0; background: none; padding: 0; min-height: var(--touch-min); color: var(--c-accent); font: inherit; font-size: var(--text-xs); text-decoration: underline; cursor: pointer; }
  .sx-replay button:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; }
  @media (max-width: 640px) {
    .sx-dock { padding: 0; }
  }
  /* The coach's room at the foot of the dashboard's page (--story-dock, set above). */
  :global(#main::after) { content: ''; display: block; block-size: var(--story-dock, 0); }
  /* A finger gets 44px targets in the story's chrome too, as the dashboard gives its own. */
  @media (pointer: coarse) {
    :global(#pacto-story-root :is(button, a[href])) { min-block-size: 44px; min-inline-size: 44px; }
  }
</style>
