<script lang="ts">
  // The ending ("Explore freely"): what the story changed, read from the Audit
  // log, the platform from the overview, then the way out.
  import type { StoryChanges } from './frames.types.ts';

  interface Props {
    title: string;
    // each act and what it left
    recap: [string, string][];
    narration: string;
    changes: () => Promise<StoryChanges>;
    onexplore: () => void;
    onreplay: () => void;
  }
  let { title, recap, narration, changes, onexplore, onreplay }: Props = $props();
  let heading = $state<HTMLElement | null>(null);
  $effect(() => heading?.focus());
</script>

<div class="sx-scrim" data-overlay>
  <div class="sx-card" role="dialog" aria-labelledby="story-ending-title" data-testid="story-ending">
    <h2 id="story-ending-title" tabindex="-1" bind:this={heading}>{title}</h2>
    <p>{narration}</p>
    <ul class="sx-acts">
      {#each recap as [name, line] (name)}<li><span class="sx-act">{name}</span> {line}</li>{/each}
    </ul>
    {#await changes() then c}
      {#if c.changed.length}
        <h3>What changed</h3>
        <ul class="sx-changed">
          {#each c.changed as e, i (i)}<li><span aria-hidden="true">✓</span> {e.action} {e.what}</li>{/each}
        </ul>
      {/if}
      <p class="sx-fine">Your platform: {c.services === 1 ? '1 service' : c.services + ' services'} in {c.domains === 1 ? '1 domain' : c.domains + ' domains'}</p>
    {:catch}
      <!-- The facts are a bonus; the way out never waits on them. -->
    {/await}
    <div class="sx-actions">
      <button type="button" class="btn primary" onclick={onexplore}>Explore freely</button>
      <a class="btn" href="../installation/">Install Pacto</a>
      <button type="button" class="btn" onclick={onreplay}>Replay the story</button>
    </div>
  </div>
</div>

<style>
  .sx-scrim { position: fixed; inset: 0; z-index: var(--z-overlay); display: grid; place-items: center; padding: var(--sp-4); background: var(--c-raw-rgba-0-0-0-45); }
  .sx-card { display: flex; flex-direction: column; gap: var(--sp-3); max-width: 32rem; padding: var(--sp-5); background: var(--c-surface-raised); color: var(--c-text); border: 1px solid var(--c-border); border-radius: var(--radius-md); box-shadow: var(--shadow-md); }
  h2 { margin: 0; font-family: var(--font-display); font-size: var(--text-lg); font-weight: var(--weight-bold); }
  h2:focus { outline: none; }
  h3 { margin: 0; font-size: var(--text-sm); font-weight: var(--weight-semibold); }
  p { margin: 0; color: var(--c-text-2); font-size: var(--text-sm); }
  ul { display: flex; flex-direction: column; gap: var(--sp-1); margin: 0; padding: 0; list-style: none; font-size: var(--text-sm); }
  .sx-act { color: var(--c-accent); }
  .sx-changed span { color: var(--c-ok); }
  .sx-fine { color: var(--c-text-3); font-size: var(--text-xs); }
  .sx-actions { display: flex; flex-wrap: wrap; gap: var(--sp-2); margin-top: var(--sp-2); }
</style>
