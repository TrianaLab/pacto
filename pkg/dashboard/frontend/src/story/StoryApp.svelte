<script lang="ts">
  // The story's root (plan #640, P2). It drives the real dashboard from outside: it
  // reads the URL, the frames' detectors and the app's own ARIA state, and the app
  // holds no story code. The engine (engine.ts) owns every rule; this file wires it
  // to the page: the timer, the keys, the world steps, the URL and focus.
  import { onMount, tick } from 'svelte';
  import { bootParam } from '../app/data/bootParam.ts';
  import { STORAGE_KEY, createStory, progress, resume, type State, type StoryStorage } from './engine.ts';
  import { storyKey } from './keys.ts';
  import type { Frame, Story, StoryChanges } from './frames.types.ts';
  import { prefersReducedMotion } from '../lib/motion.ts';
  import DemoBar from './DemoBar.svelte';
  import Coach from './Coach.svelte';
  import Spotlight from './Spotlight.svelte';
  import Opening from './Opening.svelte';
  import Ending from './Ending.svelte';
  import ThumbBar from './ThumbBar.svelte';

  interface Props {
    // the demos, one per user story (#600 M16 phase 12b); the first is the long tour a bare address opens
    stories: Story[];
    // Brings the engine to the whole world, for the full dashboard after the story; idempotent.
    whole?: () => Promise<unknown>;
    // Resolves once the engine in the worker answers.
    ready: Promise<unknown>;
    downloadBytes?: number | null;
    storage?: StoryStorage;
    // what the reader changed: the Audit log's records outside setup, the windows the engine brought a frame's world in
    changes?: (setup: readonly [number, number][]) => Promise<StoryChanges>;
    tickMs?: number;
    onreplay?: () => void;
  }
  let {
    stories, whole = async () => {}, ready, downloadBytes = null, storage = sessionStorage,
    changes = () => Promise.reject(new Error('no reader')), tickMs = 200,
    onreplay = () => location.assign(location.pathname),
  }: Props = $props();

  let view = $state<State | null>(null);
  // the windows a frame's world() ran in: what the engine wrote then is the story's setup, never what the reader did
  const setup: [number, number][] = [];
  let announce = $state('');
  // seconds the engine has been starting, null once it is ready; the demo starting, '' for none
  let waiting = $state<number | null>(null);
  let up = $state(false);
  let starting = $state('');
  // ticks the frame's control has been missing or hidden: past WAIT_TICKS the coach says the story waits for it
  let unseen = $state(0);
  const WAIT_TICKS = 15;
  // the engine is bringing the world to the frame (world() runs): the coach says so instead of waiting for the page
  let preparing = $state(false);
  // the hash the frame lives on, once applied: a reader who wandered off is offered the way back to it
  let home = $state('');
  // the reader is elsewhere than the frame's page (read on each measure: the address is no state)
  let away = $state(false);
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
  let keptEl: Element | null = null;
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
  // ?story names one of the demos (none: the first, the long tour); ?frame a frame of it, read as every host switch is
  // (public/host.js through bootParam: the query, else the hash's query), as boot.js decides story mode
  const link = { story: bootParam('story'), frame: bootParam('frame') };
  // The demo and the frame the page opens on: its link's, else the one this tab was at, else the first demo's opening.
  function opening() {
    const saved = link.frame || link.story ? null : resume(storage);
    return { demo: stories.find((x) => x.id === (link.story ?? saved?.story)) ?? stories[0], frame: link.frame ?? (link.story ? null : saved?.frame) ?? null };
  }
  const init = opening();
  let cur = $state.raw(init.demo);
  const frameOf = (id: string) => cur.frames.find((f) => f.id === id)!;
  let story = $state.raw(boot(init.frame));
  const frame = $derived(view ? frameOf(view.frame) : null);
  const canNext = $derived.by(() => (view ? story.canNext() : false));
  const canSkip = $derived(!!view && !!frame && frame.pace !== 'button' && !view.detected);
  const prog = $derived(view ? progress(view, story.frames) : null);
  const at = $derived(view ? story.frames.filter((f) => f.act !== 'open').findIndex((f) => f.id === view!.frame) + 1 : 0);

  function boot(frame: string | null) {
    return createStory({ story: cur === stories[0] ? undefined : cur.id, frames: cur.frames, frame, storage, onChange: handle });
  }
  // The query a frame writes: ?frame, and ?story for every demo but the first.
  function query(id: string) { return new URLSearchParams(cur === stories[0] ? { frame: id } : { story: cur.id, frame: id }); }

  function handle(s: State) {
    const prev = view;
    view = s;
    if (s.phase === 'done') {
      if (prev?.phase !== 'done') left();
    } else if (s.frame !== prev?.frame || prev.phase === 'done') {
      enter(s);
    } else if (s.detected && !prev.detected) {
      announce = `Detected: ${frameOf(s.frame).detected} ✓`;
      // Next shows now: over the dialog the action opened at once, never under its backdrop until the next measure
      raised = !!document.querySelector('#dlg-root .dlg');
    }
  }

  // Still on this frame: a later Next, Back or Leave cancels a step that was waiting.
  const current = (id: string) => view?.frame === id && view.phase !== 'done';

  async function enter(s: State) {
    const f = frameOf(s.frame);
    announce = f.act === 'open' ? '' : s.skipped ? `Skipped: ${frameOf(s.skipped).action} It did not happen. ${f.narration}` : f.narration;
    unseen = 0;
    home = '';
    writeFrame(f.id);
    await tick();
    if (!current(f.id)) return;
    // Focus goes to the sentence, unless the visitor is already on the control it names.
    if (f.act !== 'open' && f.act !== 'end' && !f.target()?.contains(document.activeElement)) sentence?.focus();
    preparing = true;
    try {
      await ready;
      const t0 = Date.now();
      await cur.world(f.world);
      setup.push([t0, Date.now()]);
    } finally {
      if (current(f.id)) preparing = false;
    }
    if (!current(f.id)) return;
    const route = f.route(f.world);
    if (route && location.hash !== route) location.hash = route;
    home = route || location.hash;
    unseen = 0;
  }
  // The address names the frame the story is on (?frame), in the history entry the reader is at.
  function writeFrame(id: string) { history.replaceState(history.state, '', `${location.pathname}?${query(id)}${location.hash}`); }
  // Browser Back and Forward change the query with the hash, which fires popstate and no hashchange: the dashboard
  // routes on hashchange, so the story hands it one. The address keeps the frame the story is on; Back from the first
  // step to a bare address returns to the opening.
  // routedAt: the address the dashboard last routed on (every hashchange, real or handed over). The hand-over carries
  // both addresses, as a browser's does, since the dashboard's listeners read oldURL and newURL (new URL(e.oldURL)).
  // Compared by hash: the story's own replaceState of ?frame moves the query and routes nothing.
  let routedAt = location.href;
  const hashOf = (u: string) => u.slice(u.indexOf('#') < 0 ? u.length : u.indexOf('#'));
  const routed = (e: HashChangeEvent) => { routedAt = e.newURL || location.href; };
  function handOver() {
    if (hashOf(location.href) === hashOf(routedAt)) return;
    window.dispatchEvent(new HashChangeEvent('hashchange', { oldURL: routedAt, newURL: location.href }));
  }
  function popped() {
    if (!view || view.phase === 'done') return;
    handOver();
    const first = story.frames.find((f) => f.act !== 'open');
    if ((!location.hash || location.hash === '#') && frame === first) return story.back();
    writeFrame(view.frame);
  }
  // The way back to the frame's page, offered once the story waits and the reader is elsewhere.
  const takeBack = $derived(away && unseen >= WAIT_TICKS && !preparing ? () => { unseen = 0; location.hash = home; } : null);
  function hashed() { if (home && location.hash === home) unseen = 0; }

  // Leaving at any frame opens the full dashboard over the whole world.
  async function left() {
    announce = '';
    history.replaceState(history.state, '', `${location.pathname}${location.hash}`);
    await whole();
    if (!location.hash || location.hash === '#') location.hash = '#/';
  }

  // Starts a demo from its first step; a demo other than the one open replaces it.
  // The opening's demos stay disabled until the engine is ready (cold test C9), so a click always starts the demo it
  // names; one a link started (?story) is the one marked while the engine starts.
  async function start(id = cur.id) {
    if (starting) return;
    if (id !== cur.id) {
      cur = stories.find((x) => x.id === id) ?? cur;
      story = boot(null);
    }
    starting = id;
    try {
      await ready;
    } finally {
      starting = '';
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
    entered++;
    const f = frame;
    away = !!home && location.hash !== home;
    // once detected, the result only: the control the reader already used is never pointed at again
    const el = !view || !f || f.act === 'open' || f.act === 'end' || view.phase === 'done' ? null : view.detected ? f.result() : f.target();
    raised = !!el && !!document.querySelector('#dlg-root .dlg');
    mark(el);
    clearToast(el);
    if (coachHost) place(coachHost, phone?.matches ? el : null);
    // The first frame's control is on screen and its detector armed (the timing budget).
    if (el && f === story.frames.find((x) => x.act !== 'open') && !view!.detected && !performance.getEntriesByName(FIRST_READY).length) performance.mark(FIRST_READY);
    const shown = !!el && !!view && keep(el, `${view.frame}:${view.detected}:${innerWidth}x${innerHeight}`, fromScroll);
    const r = el?.getBoundingClientRect();
    const steady = !!r && !!lastR && Math.abs(r.top - lastR.top) < 1 && Math.abs(r.left - lastR.left) < 1 && Math.abs(r.width - lastR.width) < 1 && Math.abs(r.height - lastR.height) < 1;
    lastR = r ?? null;
    document.documentElement.dataset.storyDark = `${shown ? (!rect && !steady ? 'moving' : '') : !el ? 'no target' : touched ? 'touched' : dark} (measure ${++measured} of ${entered})`;
    if (!r || !shown) {
      rect = null;
      if (coachHost) float(coachHost, null);
      // only the timer counts: a smooth scroll fires dozens of scroll events in a moment
      if (!fromScroll) unseen = f && f.act !== 'open' && f.act !== 'end' && view && !view.detected && view.phase !== 'done' && !preparing ? unseen + 1 : 0;
      return;
    }
    unseen = 0;
    if (!rect && !steady) return;
    // What shows of el is outlined: a result taller than the room, between the top bar and the coach's strip.
    const cs = getComputedStyle(document.documentElement);
    const top = parseFloat(cs.scrollPaddingTop) || 0, room = innerHeight - (parseFloat(cs.scrollPaddingBottom) || 0);
    const t = Math.max(r.top, top), b = Math.min(r.bottom, room);
    const next = { top: t, left: r.left, width: r.width, height: Math.max(0, b - t) };
    if (coachHost) float(coachHost, around(el, next));
    if (rect && rect.top === next.top && rect.left === next.left && rect.width === next.width && rect.height === next.height) return;
    instant = fromScroll && !!rect;
    rect = next;
  }

  // What the coach must not cover besides the spotlit element: the list an input has open, and the dialog it sits in
  // (the coach stands beside the whole dialog, never over its fields and buttons).
  type Box = { top: number; left: number; width: number; height: number };
  function around(el: Element, r: Box): Box {
    const join = (a: Box, b: DOMRect): Box => {
      const top = Math.min(a.top, b.top), left = Math.min(a.left, b.left);
      return { top, left, width: Math.max(a.left + a.width, b.right) - left, height: Math.max(a.top + a.height, b.bottom) - top };
    };
    let out = r;
    const list = el.getAttribute('aria-expanded') === 'true' ? document.getElementById(el.getAttribute('aria-controls') ?? '') : el.closest('[role=listbox]');
    if (list && list.getClientRects().length) out = join(out, list.getBoundingClientRect());
    const dlg = el.closest('#dlg-root .dlg') ?? (raised ? document.querySelector('#dlg-root .dlg') : null);
    if (dlg) out = join(out, dlg.getBoundingClientRect());
    return out;
  }
  // On a wider screen the coach line stands next to what it points at: under it when there
  // is room, else above it, else in its strip at the foot of the window, which the scroll
  // keeps clear. It never covers the spotlit element. A new place fades in, never slides.
  const GAP = 14;
  // where the coach stands now: 'dock', or its place beside the target; a target that moves a little leaves it there
  let at0: 'dock' | { x: number; y: number } | '' = '';
  function float(host: HTMLElement, r: { top: number; left: number; width: number; height: number } | null) {
    if (phone?.matches) {
      if (host.dataset.float) { host.removeAttribute('style'); delete host.dataset.float; at0 = ''; }
      return;
    }
    // nothing to point at: the coach goes back to its strip at the foot, never left over what the page shows now
    if (!r) {
      if (at0 !== 'dock' && host.dataset.float) { host.removeAttribute('style'); host.dataset.float = 'dock'; at0 = 'dock'; }
      return;
    }
    const top = parseFloat(getComputedStyle(document.documentElement).scrollPaddingTop) || 0;
    const w = Math.min(640, innerWidth - 32);
    host.style.width = `${w}px`;
    const h = host.offsetHeight;
    const x = Math.round(Math.min(Math.max(16, r.left), innerWidth - w - 16));
    const below = Math.round(r.top + r.height + 6 + GAP), above = Math.round(r.top - 6 - GAP - h);
    // under it, else above it, else beside it, else in the strip at the foot of the window
    const p = below + h <= innerHeight - 8 ? { x, y: below, w, h } : above >= top + 4 ? { x, y: above, w, h } : side(host, r, top);
    if (!p) host.style.width = `${w}px`;
    const at = p ? { x: p.x, y: p.y } : 'dock' as const;
    // a target that moves a little leaves it there; so does the switch to the result once detected, unless it would cover it
    // (the reader's hand is on its Next)
    if (at === at0 || (p && typeof at0 === 'object' && !covers(at0, p.h, p.w, r) && ((Math.abs(p.x - at0.x) < 24 && Math.abs(p.y - at0.y) < 24) || !!view?.detected))) return;
    at0 = at;
    if (!p) { host.removeAttribute('style'); host.dataset.float = 'dock'; }
    else { Object.assign(host.style, { position: 'fixed', top: `${p.y}px`, left: `${p.x}px`, width: `${p.w}px` }); host.dataset.float = 'next'; }
    if (!reduced) host.animate?.([{ opacity: 0 }, { opacity: 1 }], { duration: 400, easing: 'ease-out' });
  }
  // Beside the target, on the side with more room, level with it, when neither under nor above has room: a narrower line.
  const SIDE_W = 320;
  function side(host: HTMLElement, r: { top: number; left: number; width: number; height: number }, top: number) {
    const right = innerWidth - (r.left + r.width) - 6 - GAP - 16, left = r.left - 6 - GAP - 16;
    if (Math.max(right, left) < SIDE_W) return null;
    host.style.width = `${SIDE_W}px`;
    const h = host.offsetHeight;
    const y = Math.round(Math.min(Math.max(r.top, top + 4), innerHeight - h - 8));
    if (y < top + 4) return null;
    return { x: Math.round(right >= left ? r.left + r.width + 6 + GAP : r.left - 6 - GAP - SIDE_W), y, w: SIDE_W, h };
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
  // why the spotlight is dark, on the page (data-story-dark) so a check that finds it dark names the cause
  let dark = '', measured = 0, entered = 0;
  function keep(el: Element, at: string, fromScroll = false): boolean {
    // a new element to show (the control the frame asks for next, say Publish once Review is pressed) starts afresh
    // the same frame's control turning into another (the verdict into Review the decision as the version arrives) keeps
    // the spotlight on when the new one already shows: it glides there instead of going dark while the page settles
    const carry = at === keptFor && lit;
    if (at !== keptFor || el !== keptEl) { keptFor = at; keptEl = el; touched = false; still = 0; nudges = 0; lit = false; }
    const cs = getComputedStyle(document.documentElement);
    const top = parseFloat(cs.scrollPaddingTop) || 0;
    const room = innerHeight - (parseFloat(cs.scrollPaddingBottom) || 0);
    const r = el.getBoundingClientRect();
    const tall = r.height > room - top;
    const fits = (d: number) => (tall ? r.top - d >= top && r.top - d < room : r.top - d >= top && r.bottom - d <= room);
    // A reader who looked elsewhere is never pulled back: the spotlight shows while el is anywhere on screen.
    if (touched) return r.bottom > top && r.top < room && seen(el, r, top, room);
    // A box that scrolls (a dialog, a drawer, a panel) and hides el scrolls first; then the window.
    const box = scroller(el, r, top, room);
    if (box) {
      box[0].scrollBy({ top: box[1], behavior: reduced ? 'auto' : 'smooth' });
      still = 0;
      lit = false;
      dark = `box ${box[1]}`; return false;
    }
    if (!fits(0)) {
      const clip = clippedBy(el, r);
      const more = clip?.closest('[data-testid="preview-section"]')?.querySelector<HTMLElement>('[data-testid="preview-show-all"][aria-expanded="false"]');
      if (more) more.click();
      else scrollBy({ top: tall ? r.top - top : r.top + r.height / 2 - (top + room) / 2, behavior: reduced ? 'auto' : 'smooth' });
      still = 0;
      lit = false;
      dark = 'window'; return false;
    }
    // the window is still once it stayed put for two timer ticks: a scroll event (the window's last sub-pixel frames of a
    // smooth scroll, a dialog scrolling) counts no time, so it never lights the spotlight while the window moves
    still = scrollY !== lastY ? 0 : fromScroll ? still : still + 1;
    lastY = scrollY;
    // never on what does not show: hidden, zero-size, clipped by a box or covered by something else
    if (!seen(el, el.getBoundingClientRect(), top, room)) { lit = false; dark = 'unseen'; return false; }
    if (lit) return true;
    if (carry && still > 0) return (lit = true); // and only once the window stands still
    if (still < 2) { dark = `still ${still}`; return false; }
    // A few nudges at most: two controls a chrome's height apart could trade places forever.
    if (nudges >= 1) return (lit = true);
    const lines = [top, room].filter((l) => l > 0 && l < innerHeight);
    for (const c of document.querySelectorAll('#shell-wrap :is(a[href], button, input, select, textarea, summary, [tabindex="0"])')) {
      const b = c.getBoundingClientRect();
      const line = b.width > 0 ? lines.find((l) => b.top < l && b.bottom > l) : undefined;
      if (line === undefined || c.contains(el) || el.contains(c) || stuck(c)) continue;
      // Whole pixels past the line: a fraction of a pixel scrolls nowhere and still overlaps.
      const d = [Math.ceil(b.bottom - line) + 1, Math.floor(b.top - line) - 1].sort((x, y) => Math.abs(x) - Math.abs(y)).find(fits);
      // a nudge under 16 px reads as a jitter: the overlap is left
      if (d === undefined || Math.abs(d) < 16) continue;
      nudges++;
      still = 0;
      scrollBy(0, d);
      dark = 'nudge'; return false;
    }
    return (lit = true);
  }
  // The nearest box that scrolls and keeps el out of what shows of it, and how far it must scroll to bring el in (a
  // margin past each edge); null when every box shows el. What shows of a box ends at the top bar and the coach's strip.
  function scroller(el: Element, r: DOMRect, top: number, room: number): [Element, number] | null {
    for (let p = el.parentElement; p && p !== document.body && p !== document.documentElement; p = p.parentElement) {
      if (!/^(auto|scroll)$/.test(getComputedStyle(p).overflowY) || p.scrollHeight <= p.clientHeight + 1) continue;
      const b = p.getBoundingClientRect();
      // a foot that sticks to the box's bottom (a dialog's Approve and Cancel) covers what scrolls under it, never what it
      // holds itself: Publish in the drawer's foot shows wherever the box scrolls, so no scroll ever uncovers it
      const foot = [...p.children].reduce((h, c) => { const cs = getComputedStyle(c); return cs.position === 'sticky' && cs.bottom !== 'auto' && !c.contains(el) ? h + c.getBoundingClientRect().height : h; }, 0);
      const t = Math.max(b.top, top), bot = Math.min(b.bottom - foot, room);
      // too little of the box shows to hold el: the window brings the box in first
      if (bot - t < Math.min(r.height, 40)) return null;
      const d = r.top < t ? r.top - t - 8 : r.bottom > bot ? Math.min(r.bottom - bot + 8, r.top - t - 8) : 0;
      const can = d < 0 ? p.scrollTop > 0 : p.scrollTop + p.clientHeight < p.scrollHeight - 1;
      if (Math.abs(d) >= 1 && can) return [p, d];
    }
    return null;
  }
  // Whether el shows: laid out with a size, visible, clipped by no box, under the top bar and the coach's strip, and the
  // topmost element at its centre is el or inside it (the story's own chrome aside).
  function seen(el: Element, r: DOMRect, top: number, room: number): boolean {
    if (r.width < 1 || r.height < 1) return false;
    if ((el as HTMLElement).checkVisibility && !(el as HTMLElement).checkVisibility({ visibilityProperty: true, opacityProperty: true })) return false;
    if (clippedBy(el, r)) return false;
    if (!document.elementsFromPoint) return true;
    const y = (Math.max(r.top, top) + Math.min(r.bottom, room)) / 2;
    const hit = document.elementsFromPoint(r.left + r.width / 2, y).find((e) => !e.closest('#pacto-story-root, .sx-coach-host'));
    return !!hit && (hit === el || el.contains(hit));
  }
  // A note of the dashboard (its toast, a to-do that joined Home, say) never covers what the story points at: while it
  // would, it stands under the top bars instead of in them, until it goes or the target changes.
  let toastFor: Element | null = null;
  function clearToast(el: Element | null) {
    const t = document.getElementById('toast'), h = document.documentElement;
    if (!el || !t || t.hidden) { toastFor = null; h.removeAttribute('data-toast-up'); return; }
    if (toastFor === el && h.hasAttribute('data-toast-up')) return;
    h.removeAttribute('data-toast-up');
    toastFor = el;
    const a = t.getBoundingClientRect(), b = el.getBoundingClientRect();
    if (a.left < b.right && a.right > b.left && a.top < b.bottom && a.bottom > b.top) h.setAttribute('data-toast-up', '');
  }
  // The element the spotlight points at carries data-story-target, so a check can find it (e2e/story-timing.spec.ts).
  let marked: Element | null = null;
  function mark(el: Element | null) {
    if (el === marked) return;
    marked?.removeAttribute('data-story-target');
    el?.setAttribute('data-story-target', '');
    marked = el;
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
      if (r.top < b.top - 1 || r.bottom > b.bottom + 1) return p;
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
    waiting = 0;
    const counter = setInterval(() => (waiting = (waiting ?? 0) + 1), 1000);
    const done = () => { clearInterval(counter); waiting = null; up = true; };
    ready.then(done, done);
    // ?story with no frame (a page's Show me how): that demo starts at its first step
    if (link.story && !link.frame) start();
    const timer = setInterval(() => { story.tick(); measure(); }, tickMs);
    // Frame 1's control is drawn while the rest of the dashboard's first render still runs, and the timer waits behind
    // that render (120 to 310 ms at 10 Mbit/s): the story measures the moment the control appears, then stops watching.
    const firstOf = () => story.frames.find((x) => x.act !== 'open');
    const drawn = new MutationObserver(() => {
      const f = frame;
      if (performance.getEntriesByName(FIRST_READY).length || (f && f.act !== 'open' && f !== firstOf())) drawn.disconnect();
      else if (f && f === firstOf() && f.target()) { drawn.disconnect(); measure(); }
    });
    drawn.observe(document.body, { childList: true, subtree: true });
    const input = () => { story.inputAt(); touched = true; };
    const INPUT = ['pointerdown', 'wheel', 'keydown'] as const;
    for (const ev of INPUT) window.addEventListener(ev, input, { capture: true, passive: true });
    const scrolled = () => measure(true);
    window.addEventListener('scroll', scrolled, true);
    window.addEventListener('hashchange', routed, true);
    window.addEventListener('popstate', popped);
    window.addEventListener('hashchange', hashed);
    const escaped = () => story.layerEscaped();
    window.addEventListener('pacto:layer-escaped', escaped);
    return () => {
      clearInterval(timer);
      clearInterval(counter);
      drawn.disconnect();
      for (const ev of INPUT) window.removeEventListener(ev, input, { capture: true });
      window.removeEventListener('scroll', scrolled, true);
      window.removeEventListener('hashchange', routed, true);
      window.removeEventListener('popstate', popped);
      window.removeEventListener('hashchange', hashed);
      window.removeEventListener('pacto:layer-escaped', escaped);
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

  // While a demo runs the page knows it (html[data-story]): the dashboard's own Show me how stands aside.
  $effect(() => {
    if (!view || view.phase === 'done') return;
    document.documentElement.dataset.story = cur.id;
    return () => { delete document.documentElement.dataset.story; delete document.documentElement.dataset.storyDark; mark(null); };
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
    root.scrollPaddingTop = 'calc(var(--navbar-h) + var(--story-bar, 0px))';
    // A coach that stands next to its target still keeps its strip at the foot, where it goes when there is no room beside:
    // the strip it takes there, never its height where it floats. Beside a tall target it floats narrower, so taller, and
    // a strip that grew with it shrank the room the target is outlined in, which moved the coach back under it and the
    // strip back down, the spotlight gliding between the two for good.
    let docked = 0;
    const ro = new ResizeObserver(() => {
      if (coachHost && coachHost.dataset.float !== 'next') docked = coachHost.offsetHeight;
      const h = phone?.matches || !coachHost ? el.offsetHeight : Math.max(el.offsetHeight, docked + 16);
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
    <Opening {stories} {downloadBytes} {waiting} {up} {starting} onstart={start} onleave={() => story.leave()} />
  {:else}
    <DemoBar
      names={cur.acts} acts={prog.acts} act={frame.act} {at} total={prog.total} ended={frame.act === 'end'} {canNext}
      onjump={(a) => story.jumpToAct(a)} onleave={() => story.leave()} onback={() => story.back()} onnext={next} onreplay={replay}
    />
    {#if frame.act === 'end'}
      <Ending title={cur.title} recap={cur.recap} narration={frame.narration} changes={() => changes(setup)} onexplore={() => story.leave()} onreplay={replay} />
    {:else}
      <Spotlight {rect} {reduced} {instant} {raised} />
      <div class="sx-dock" class:raised data-over-dialog={raised ? '' : undefined} bind:this={dock}>
        <div class="sx-coach-host" bind:this={coachHost}>
          <Coach
            narration={frame.narration} detected={view.detected ? frame.detected : null} {canSkip} {canNext}
            waiting={preparing ? 'Getting the engine ready…' : unseen >= WAIT_TICKS ? 'Waiting for the page to show it.' : null}
            ontakeback={takeBack} skipped={view.skipped ? frameOf(view.skipped).action : null}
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
  /* The dashboard's toast stands in its top bar; where it would cover what the story points at (clearToast), under it. */
  :global(html[data-story][data-toast-up] #toast) { inset-block-start: calc(var(--navbar-h) + var(--story-bar, 0px) + 8px); }
  /* A finger gets 44px targets in the story's chrome too, as the dashboard gives its own. */
  @media (pointer: coarse) {
    :global(#pacto-story-root :is(button, a[href])) { min-block-size: 44px; min-inline-size: 44px; }
  }
</style>
