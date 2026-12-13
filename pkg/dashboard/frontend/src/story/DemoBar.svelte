<script lang="ts">
  // The demo bar: fixed at the top of the window above the app, so a story scroll never takes Back and Leave away;
  // its slot keeps its room in the page flow and its height is --story-bar, under which the app's top bar sticks. Act names with
  // their dots (a name jumps to the act's first frame), Leave, Back and Next. On a
  // phone it folds to "Pacto · Approve · 4 of 6".
  import Logo from './Logo.svelte';
  import type { Act } from './frames.types.ts';

  interface Props {
    // the story's name of each act
    names: Record<Act, string>;
    acts: { act: Act; total: number; done: number; current: boolean }[];
    act: Act;
    at: number;
    total: number;
    ended: boolean;
    canNext: boolean;
    onjump: (act: Act) => void;
    onleave: () => void;
    onback: () => void;
    onnext: () => void;
    onreplay: () => void;
  }
  let { names, acts, act, at, total, ended, canNext, onjump, onleave, onback, onnext, onreplay }: Props = $props();
  let bar = $state<HTMLElement | null>(null);
  $effect(() => {
    const el = bar;
    if (!el) return;
    const root = document.documentElement.style;
    const ro = new ResizeObserver(() => root.setProperty('--story-bar', `${el.offsetHeight}px`));
    ro.observe(el);
    return () => { ro.disconnect(); root.removeProperty('--story-bar'); };
  });
  const NAME = $derived<Record<Act, string>>({ open: 'Opening', end: 'Explore', ...names });
</script>

<div class="sx-slot"></div>
<div class="sx-bar" role="region" aria-label="Pacto demo" data-testid="story-bar" bind:this={bar}>
  <span class="sx-brand"><Logo /> Pacto demo</span>
  <nav class="sx-acts" aria-label="Story chapters">
    {#each acts as a (a.act)}
      <button type="button" class="sx-act" data-act={a.act} aria-current={a.current ? 'step' : undefined} onclick={() => onjump(a.act)}>
        {NAME[a.act]}
        <span class="sx-dots" aria-hidden="true">
          {#each { length: a.total } as _, i (i)}<span class="sx-dot" class:sx-done={i < a.done} class:sx-current={a.current && i === a.done}></span>{/each}
        </span>
        <span class="visually-hidden">, {a.done} of {a.total} done</span>
      </button>
    {/each}
  </nav>
  <span class="sx-compact" data-testid="story-compact"><Logo /> Pacto · {NAME[act]} · {at} of {total}</span>
  <span class="sx-end">
    {#if ended}
      <span class="sx-fine">Story complete</span>
      <button type="button" class="btn sm" onclick={onreplay}>Replay the story</button>
    {:else}
      <button type="button" class="sx-leave" onclick={onleave}>Leave the story (Esc)</button>
      <button type="button" class="btn sm" onclick={onback}>Back</button>
      {#if canNext}<button type="button" class="btn primary sm" onclick={onnext}>Next</button>{/if}
    {/if}
  </span>
</div>

<style>
  .sx-slot { block-size: var(--story-bar, 0); }
  /* above the spotlight's veil, the app's top bar and the dashboard's dialogs and their backdrop: Back, Leave and Next stay
     in reach whatever the page opens (the dialogs open below it) */
  .sx-bar {
    position: fixed; inset-block-start: 0; inset-inline: 0; z-index: var(--z-skip);
    display: flex; align-items: center; gap: var(--sp-4);
    padding: var(--sp-2) var(--sp-4);
    background: var(--c-surface); color: var(--c-text);
    border-bottom: 1px solid var(--c-border);
    font-size: var(--text-xs);
  }
  .sx-brand, .sx-compact { display: inline-flex; align-items: center; gap: var(--sp-2); font-family: var(--font-display); font-weight: var(--weight-bold); font-size: var(--text-sm); }
  .sx-acts { display: flex; flex: 1; gap: var(--sp-2); }
  .sx-act { appearance: none; display: inline-flex; align-items: center; gap: var(--sp-2); min-height: var(--touch-min); padding: 0 var(--sp-2); border: 0; border-radius: var(--radius-sm); background: none; color: var(--c-text-3); font: inherit; cursor: pointer; }
  .sx-act[aria-current] { color: var(--c-text); font-weight: var(--weight-semibold); }
  .sx-act:hover { background: var(--c-surface-hover); }
  .sx-act:focus-visible, .sx-leave:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; }
  .sx-dots { display: inline-flex; gap: var(--sp-1); }
  .sx-dot { width: 6px; height: 6px; border-radius: var(--radius-pill); background: var(--c-border); }
  .sx-dot.sx-done { background: var(--c-text-3); }
  .sx-dot.sx-current { background: var(--c-accent); }
  .sx-compact { display: none; }
  .sx-end { display: inline-flex; align-items: center; gap: var(--sp-2); }
  .sx-fine { color: var(--c-text-3); }
  .sx-leave { appearance: none; min-height: var(--touch-min); padding: 0 var(--sp-2); border: 0; background: none; color: var(--c-text-3); font: inherit; cursor: pointer; }
  .sx-leave:hover { color: var(--c-text); }
  @media (max-width: 640px) {
    .sx-brand, .sx-acts, .sx-end { display: none; }
    .sx-compact { display: inline-flex; }
  }
</style>
