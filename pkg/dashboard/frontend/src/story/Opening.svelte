<script lang="ts">
  // Frame 0 (storyboard "Opening"): one sentence and the "Show me how" menu, one demo per user story (#600 M16
  // phase 12b); the first is the long tour and keeps the Start button. Story chrome over a blank app; it renders before
  // the engine has landed.
  import Logo from './Logo.svelte';
  import POSITIONING from '../lib/generated/positioning.json' with { type: 'json' };
  import type { Story } from './frames.types.ts';

  interface Props {
    stories: Pick<Story, 'id' | 'title' | 'line'>[];
    downloadBytes: number | null;
    // Seconds the engine has been starting, or null once it is ready.
    waiting: number | null;
    // the engine is ready: until then every demo is disabled, so a click always starts the demo it names
    up?: boolean;
    // the demo that is starting ('' for none)
    starting?: string;
    // starts the demo of that id
    onstart: (id: string) => void;
    onleave: () => void;
  }
  let { stories, downloadBytes, waiting, up = true, starting = '', onstart, onleave }: Props = $props();
  // Measured by the demo build (plan #640, Decision 17); no number when it is absent.
  // the engine's gzip size (version.json gzipBytes): what a compressing host sends, said as such, so it never reads against
  // the file's own size on disk (cold test W8: 11 MB said, 44 MB on disk)
  const size = $derived(downloadBytes ? `Downloads about ${Math.round(downloadBytes / 1e6)} MB compressed` : 'Downloads the engine');
</script>

<div class="sx-opening" data-overlay data-testid="story-opening">
  <div class="sx-top"><span class="sx-brand"><Logo /> Pacto</span><span class="sx-tag">Demo</span></div>
  <div class="sx-body">
    <span class="sx-mark"><Logo /></span>
    <h1>{POSITIONING.tagline}</h1>
    <p class="sx-lead">Pick what you want to see. Each demo walks the real dashboard a few steps, one step at a time, and you decide when to go on.</p>
    <h2 class="sx-menu-h" id="sx-menu-h">Show me how</h2>
    <ul class="sx-menu" aria-labelledby="sx-menu-h">
      {#each stories as st, i (st.id)}
        <li><button type="button" class="sx-pick" class:primary={i === 0} data-story-pick={st.id} data-testid={i === 0 ? 'story-start' : undefined} aria-busy={starting === st.id} disabled={!up || !!starting} onclick={() => onstart(st.id)}><strong>{st.title}</strong> <span>{st.line}</span></button></li>
      {/each}
    </ul>
    <p class="sx-fine" role="status">{up || !waiting ? `${size}, then runs in your browser. Nothing leaves this page.` : `Starting the engine, ${waiting} s: the demos open when it is ready.`}</p>
    <button type="button" class="sx-link" onclick={onleave} data-testid="story-skip-all">Open the dashboard without the story</button>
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
  .sx-fine { margin: 0; color: var(--c-text-3); font-size: var(--text-xs); }
  .sx-link { appearance: none; border: 0; background: none; padding: 0; min-height: var(--touch-min); color: var(--c-accent); font: inherit; font-size: var(--text-xs); text-decoration: underline; cursor: pointer; }
  .sx-link:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; }
  .sx-menu-h { margin: var(--sp-2) 0 0; font-family: var(--font-display); font-size: var(--text-md); font-weight: var(--weight-bold); }
  .sx-menu { display: grid; grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr)); gap: var(--sp-3); width: min(100%, 60rem); margin: 0; padding: 0; list-style: none; }
  .sx-pick { appearance: none; display: flex; flex-direction: column; gap: var(--sp-1); width: 100%; height: 100%; min-height: var(--touch-min); padding: var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-md); background: var(--c-surface); color: var(--c-text-3); font: inherit; font-size: var(--text-xs); text-align: left; cursor: pointer; }
  .sx-pick:hover { background: var(--c-surface-hover); }
  .sx-pick.primary { border-color: var(--c-accent); }
  /* the demo that is starting is the one marked, not the first */
  .sx-pick.primary:disabled:not([aria-busy='true']) { border-color: var(--c-border); }
  .sx-pick[aria-busy='true'] { border-color: var(--c-accent); }
  .sx-pick:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; }
  .sx-pick strong { font-family: var(--font-display); font-size: var(--text-sm); color: var(--c-text); }
</style>
