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
    // Runs the agent's requests 1..k that have not run yet (P4); idempotent.
    world: (k: number) => Promise<unknown>;
    // Resolves once the engine in the worker answers.
    ready: Promise<unknown>;
    downloadBytes?: number | null;
    storage?: StoryStorage;
    changes?: () => Promise<StoryChanges>;
    tickMs?: number;
    onreplay?: () => void;
  }
  let {
    frames, world, ready, downloadBytes = null, storage = sessionStorage,
    changes = () => Promise.reject(new Error('no reader')), tickMs = 200,
    onreplay = () => location.assign(location.pathname),
  }: Props = $props();

  let view = $state<State | null>(null);
  let announce = $state('');
  let waiting = $state<number | null>(null);
  let rect = $state<{ top: number; left: number; width: number; height: number } | null>(null);
  let sentence = $state<HTMLElement | null>(null);
  let dock = $state<HTMLElement | null>(null);
  const reduced = prefersReducedMotion();
  const frameOf = (id: string) => frames.find((f) => f.id === id)!;
  let story = $state.raw(boot());
  const frame = $derived(view ? frameOf(view.frame) : null);
  const canNext = $derived.by(() => (view ? story.canNext() : false));
  const canSkip = $derived(!!view && !!frame && frame.pace !== 'button' && !view.detected);
  const prog = $derived(view ? progress(view, story.frames) : null);
  const at = $derived(view ? story.frames.filter((f) => f.act !== 'open').findIndex((f) => f.id === view!.frame) + 1 : 0);

  function boot() {
    const link = parseDeepLink(location.search);
    const saved = link.frame ? null : resume(storage);
    return make(link.frame ? link.short : (saved?.short ?? false), link.frame ?? saved?.frame ?? null);
  }
  function make(short: boolean, frame: string | null) {
    return createStory({ frames, short, frame, storage, onChange: handle });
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
    if (s.short) q.set('short', '1');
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
    await world(3);
    if (!location.hash || location.hash === '#' || location.hash === '#/') location.hash = '#/fleet';
  }

  async function start(short: boolean) {
    if (waiting !== null) return;
    waiting = 0;
    const counter = setInterval(() => (waiting = (waiting ?? 0) + 1), 1000);
    try {
      await ready;
    } finally {
      clearInterval(counter);
      waiting = null;
    }
    if (short !== story.state.short) story = make(short, 'open');
    story.start();
  }
  const next = () => (frame?.act === 'open' ? start(story.state.short) : story.next());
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

  function measure() {
    const f = frame;
    const el = !view || !f || f.act === 'open' || f.act === 'end' || view.phase === 'done' ? null : ((view.detected ? f.result() : null) ?? f.target());
    const r = el?.getBoundingClientRect();
    if (!r) { rect = null; return; }
    if (rect && rect.top === r.top && rect.left === r.left && rect.width === r.width && rect.height === r.height) return;
    rect = { top: r.top, left: r.left, width: r.width, height: r.height };
  }

  onMount(() => {
    const timer = setInterval(() => { story.tick(); measure(); }, tickMs);
    const input = () => story.inputAt();
    const INPUT = ['pointerdown', 'wheel', 'keydown'] as const;
    for (const ev of INPUT) window.addEventListener(ev, input, { capture: true, passive: true });
    window.addEventListener('scroll', measure, true);
    return () => {
      clearInterval(timer);
      for (const ev of INPUT) window.removeEventListener(ev, input, { capture: true });
      window.removeEventListener('scroll', measure, true);
    };
  });

  // The opening and the ending cover the app: keep it out of the tab order meanwhile.
  $effect(() => {
    const app = document.getElementById('app');
    if (app) app.inert = !!view && view.phase !== 'done' && (frame?.act === 'open' || frame?.act === 'end');
  });

  // The coach is fixed at the foot of the page: reserve its height so it never covers
  // the control or the result it points at.
  $effect(() => {
    const el = dock;
    if (!el) return;
    const ro = new ResizeObserver(() => { document.body.style.paddingBottom = `${el.offsetHeight}px`; });
    ro.observe(el);
    return () => { ro.disconnect(); document.body.style.paddingBottom = ''; };
  });
</script>

<svelte:window onkeydown={key} />

<div class="visually-hidden" role="status" aria-live="polite">{announce}</div>
{#if view && frame && prog}
  {#if view.phase === 'done'}
    <div class="replay"><button type="button" onclick={replay}>Replay the story</button></div>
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
      <Spotlight {rect} {reduced} />
      <div class="dock" bind:this={dock}>
        <Coach
          narration={frame.narration} detected={view.detected ? frame.detected : null} {canSkip} {canNext}
          bind:sentence onskip={() => story.skip()} onnext={next}
        />
        <ThumbBar {canSkip} {canNext} onskip={() => story.skip()} onnext={next} onback={() => story.back()} />
      </div>
    {/if}
  {/if}
{/if}

<style>
  .dock { position: fixed; left: 0; right: 0; bottom: 0; z-index: var(--z-sticky); display: grid; padding: 0 var(--sp-4) var(--sp-4); pointer-events: none; }
  .dock > :global(*) { pointer-events: auto; width: 100%; max-width: var(--container-max); justify-self: center; }
  .replay { display: flex; justify-content: flex-end; padding: var(--sp-1) var(--sp-4); background: var(--c-bg); }
  .replay button { appearance: none; border: 0; background: none; padding: 0; min-height: var(--touch-min); color: var(--c-accent); font: inherit; font-size: var(--text-xs); text-decoration: underline; cursor: pointer; }
  .replay button:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; }
  @media (max-width: 640px) {
    .dock { padding: 0; }
  }
</style>
