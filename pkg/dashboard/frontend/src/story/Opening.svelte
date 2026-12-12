<script lang="ts">
  // Frame 0 (storyboard "Opening"): one sentence, one button. Story chrome over a
  // blank app; it renders before the engine has landed.
  import Logo from './Logo.svelte';

  interface Props {
    downloadBytes: number | null;
    // Seconds spent waiting for the engine after Start, or null while not waiting.
    waiting: number | null;
    onstart: () => void;
    onleave: () => void;
  }
  let { downloadBytes, waiting, onstart, onleave }: Props = $props();
  // Measured by the demo build (plan #640, Decision 17); no number when it is absent.
  const size = $derived(downloadBytes ? `Downloads about ${Math.round(downloadBytes / 1e6)} MB` : 'Downloads the engine');
  // the five chapters (#600 M16 phase 12)
  const ACTS = [
    ['Fix', 'a service from what Home asks of your team'],
    ['Publish', 'the change as yourself'],
    ['Reach prod', 'watch it climb and wait for a person'],
    ['Approve', 'as the person prod asks for'],
    ['Audit log', 'the signed record of both'],
  ];
</script>

<div class="sx-opening" data-overlay data-testid="story-opening">
  <div class="sx-top"><span class="sx-brand"><Logo /> Pacto</span><span class="sx-tag">Demo</span></div>
  <div class="sx-body">
    <span class="sx-mark"><Logo /></span>
    <h1>Let agents change your platform safely.</h1>
    <p class="sx-lead">payments-service cannot take the platform's new PostgreSQL. Fix it, publish it, approve it into prod and find the record, one step at a time.</p>
    <div class="sx-actions">
      <button type="button" class="btn primary" onclick={onstart} aria-busy={waiting !== null} data-testid="story-start">
        {waiting === null ? 'Start the demo' : `Starting the engine, ${waiting} s`}
      </button>
    </div>
    <p class="sx-fine">{size}, then runs in your browser. Nothing leaves this page.</p>
    <button type="button" class="sx-link" onclick={onleave} data-testid="story-skip-all">Open the dashboard without the story</button>
    <ul class="sx-acts">
      {#each ACTS as [name, line] (name)}
        <li data-testid="story-act-line"><strong>{name}</strong> <span>{line}</span></li>
      {/each}
    </ul>
  </div>
</div>

<style>
  .sx-opening {
    position: fixed; inset: 0; z-index: var(--z-overlay);
    display: flex; flex-direction: column; overflow: auto;
    background: var(--c-bg); color: var(--c-text);
  }
  .sx-top { display: flex; justify-content: space-between; align-items: center; padding: var(--sp-3) var(--sp-4); border-bottom: 1px solid var(--c-border); }
  .sx-brand { display: inline-flex; align-items: center; gap: var(--sp-2); font-family: var(--font-display); font-weight: var(--weight-bold); }
  .sx-tag { color: var(--c-text-3); font-size: var(--text-xs); }
  .sx-body { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: var(--sp-4); padding: var(--sp-6) var(--sp-4); text-align: center; }
  .sx-mark :global(.sx-logo) { width: 32px; height: 32px; }
  h1 { margin: 0; font-family: var(--font-display); font-size: var(--text-3xl); font-weight: var(--weight-bold); }
  .sx-lead { margin: 0; max-width: 34em; color: var(--c-text-2); font-size: var(--text-md); }
  .sx-actions { display: flex; flex-wrap: wrap; justify-content: center; gap: var(--sp-3); }
  .sx-fine { margin: 0; color: var(--c-text-3); font-size: var(--text-xs); }
  .sx-link { appearance: none; border: 0; background: none; padding: 0; min-height: var(--touch-min); color: var(--c-accent); font: inherit; font-size: var(--text-xs); text-decoration: underline; cursor: pointer; }
  .sx-link:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; }
  .sx-acts { display: flex; flex-wrap: wrap; justify-content: center; gap: var(--sp-6); margin: var(--sp-4) 0 0; padding: 0; list-style: none; }
  .sx-acts li { display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--text-xs); color: var(--c-text-3); }
  .sx-acts strong { font-family: var(--font-display); font-size: var(--text-sm); color: var(--c-text); }
</style>
