<script lang="ts">
  // Frame 0 (storyboard "Opening"): one sentence, one button. Story chrome over a
  // blank app; it renders before the engine has landed.
  import Button from '../lib/primitives/Button.svelte';
  import Logo from '../lib/primitives/Logo.svelte';

  interface Props {
    downloadBytes: number | null;
    // Seconds spent waiting for the engine after Start, or null while not waiting.
    waiting: number | null;
    onstart: (short: boolean) => void;
    onleave: () => void;
  }
  let { downloadBytes, waiting, onstart, onleave }: Props = $props();
  // Measured by the demo build (plan #640, Decision 17); no number when it is absent.
  const size = $derived(downloadBytes ? `Downloads about ${Math.round(downloadBytes / 1e6)} MB` : 'Downloads the engine');
  const ACTS = [
    ['See', 'who owns it and who calls it'],
    ['Gate', 'what breaks and what passes'],
    ['Deliver', 'infrastructure through an offering'],
  ];
</script>

<div class="opening" data-overlay data-testid="story-opening">
  <div class="top"><span class="brand"><Logo /> Pacto</span><span class="tag">Demo</span></div>
  <div class="body">
    <span class="mark"><Logo /></span>
    <h1>Let agents change your platform safely.</h1>
    <p class="lead">An agent changed this platform a minute ago. Follow its three changes in the dashboard and see what Pacto let through.</p>
    <div class="actions">
      <Button variant="primary" onclick={() => onstart(false)} aria-busy={waiting !== null} data-testid="story-start">
        {waiting === null ? 'Start the demo' : `Starting the engine, ${waiting} s`}
      </Button>
      <Button onclick={() => onstart(true)} disabled={waiting !== null} data-testid="story-short">Shorter story</Button>
    </div>
    <p class="fine">{size}, then runs in your browser. Nothing leaves this page.</p>
    <button type="button" class="link" onclick={onleave} data-testid="story-skip-all">Open the dashboard without the story</button>
    <ul class="acts">
      {#each ACTS as [name, line] (name)}
        <li data-testid="story-act-line"><strong>{name}</strong> <span>{line}</span></li>
      {/each}
    </ul>
  </div>
</div>

<style>
  .opening {
    position: fixed; inset: 0; z-index: var(--z-overlay);
    display: flex; flex-direction: column; overflow: auto;
    background: var(--c-bg); color: var(--c-text);
  }
  .top { display: flex; justify-content: space-between; align-items: center; padding: var(--sp-3) var(--sp-4); border-bottom: 1px solid var(--c-border-subtle); }
  .brand { display: inline-flex; align-items: center; gap: var(--sp-2); font-family: var(--font-display); font-weight: var(--weight-bold); }
  .tag { color: var(--c-text-3); font-size: var(--text-xs); }
  .body { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: var(--sp-4); padding: var(--sp-6) var(--sp-4); text-align: center; }
  .mark :global(.logo) { width: 32px; height: 32px; }
  h1 { margin: 0; font-family: var(--font-display); font-size: var(--text-3xl); font-weight: var(--weight-bold); line-height: var(--role-page-title-lh); }
  .lead { margin: 0; max-width: 34em; color: var(--c-text-2); font-size: var(--text-md); }
  .actions { display: flex; flex-wrap: wrap; justify-content: center; gap: var(--sp-3); }
  .fine { margin: 0; color: var(--c-text-3); font-size: var(--text-xs); }
  .link { appearance: none; border: 0; background: none; padding: 0; min-height: var(--touch-min); color: var(--c-accent); font: inherit; font-size: var(--text-xs); text-decoration: underline; cursor: pointer; }
  .link:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; }
  .acts { display: flex; flex-wrap: wrap; justify-content: center; gap: var(--sp-6); margin: var(--sp-4) 0 0; padding: 0; list-style: none; }
  .acts li { display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--text-xs); color: var(--c-text-3); }
  .acts strong { font-family: var(--font-display); font-size: var(--text-sm); color: var(--c-text); }
</style>
