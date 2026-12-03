<script lang="ts">
  // The demo bar: in the page flow above the app, never floating. Act names with
  // their dots (a name jumps to the act's first frame), Leave, Back and Next. On a
  // phone it folds to "Pacto · Gate · 3 of 8".
  import Button from '../lib/primitives/Button.svelte';
  import Logo from '../lib/primitives/Logo.svelte';
  import type { Act } from './frames.types.ts';

  interface Props {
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
  let { acts, act, at, total, ended, canNext, onjump, onleave, onback, onnext, onreplay }: Props = $props();
  const NAME: Record<Act, string> = { open: 'Opening', see: 'See', gate: 'Gate', deliver: 'Deliver', end: 'Explore' };
</script>

<div class="bar" role="region" aria-label="Pacto demo" data-testid="story-bar">
  <span class="brand"><Logo /> Pacto demo</span>
  <nav class="acts" aria-label="Story acts">
    {#each acts as a (a.act)}
      <button type="button" class="act" data-act={a.act} aria-current={a.current ? 'step' : undefined} onclick={() => onjump(a.act)}>
        {NAME[a.act]}
        <span class="dots" aria-hidden="true">
          {#each { length: a.total } as _, i (i)}<span class="dot" class:done={i < a.done} class:current={a.current && i === a.done}></span>{/each}
        </span>
        <span class="visually-hidden">, {a.done} of {a.total} done</span>
      </button>
    {/each}
  </nav>
  <span class="compact" data-testid="story-compact"><Logo /> Pacto · {NAME[act]} · {at} of {total}</span>
  <span class="end">
    {#if ended}
      <span class="fine">Story complete</span>
      <Button size="sm" onclick={onreplay}>Replay the story</Button>
    {:else}
      <button type="button" class="leave" onclick={onleave}>Leave the story (Esc)</button>
      <Button size="sm" onclick={onback}>Back</Button>
      {#if canNext}<Button size="sm" variant="primary" onclick={onnext}>Next</Button>{/if}
    {/if}
  </span>
</div>

<style>
  .bar {
    display: flex; align-items: center; gap: var(--sp-4);
    padding: var(--sp-2) var(--sp-4);
    background: var(--c-surface); color: var(--c-text);
    border-bottom: 1px solid var(--c-border-subtle);
    font-size: var(--text-xs);
  }
  .brand, .compact { display: inline-flex; align-items: center; gap: var(--sp-2); font-family: var(--font-display); font-weight: var(--weight-bold); font-size: var(--text-sm); }
  .acts { display: flex; flex: 1; gap: var(--sp-2); }
  .act { appearance: none; display: inline-flex; align-items: center; gap: var(--sp-2); min-height: var(--touch-min); padding: 0 var(--sp-2); border: 0; border-radius: var(--radius-sm); background: none; color: var(--c-text-3); font: inherit; cursor: pointer; }
  .act[aria-current] { color: var(--c-text); font-weight: var(--weight-semibold); }
  .act:hover { background: var(--c-surface-hover); }
  .act:focus-visible, .leave:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; }
  .dots { display: inline-flex; gap: var(--sp-1); }
  .dot { width: 6px; height: 6px; border-radius: var(--radius-pill); background: var(--c-border); }
  .dot.done { background: var(--c-text-3); }
  .dot.current { background: var(--c-accent); }
  .compact { display: none; }
  .end { display: inline-flex; align-items: center; gap: var(--sp-2); }
  .fine { color: var(--c-text-3); }
  .leave { appearance: none; min-height: var(--touch-min); padding: 0 var(--sp-2); border: 0; background: none; color: var(--c-text-3); font: inherit; cursor: pointer; }
  .leave:hover { color: var(--c-text); }
  @media (max-width: 640px) {
    .brand, .acts, .end { display: none; }
    .compact { display: inline-flex; }
  }
</style>
