<script>
  // The dependency panel of the contract page (#600 P18, audit G7): a provider chosen
  // in the figure or the Dependencies fold, with the range this revision accepts and
  // its status in words, required or optional, the ref and the locked version and
  // digest, each behavioural requirement against the provider's guarantees with ✓ or
  // ✕, and the provider interfaces it calls that are deprecated. It lives in the URL
  // (dep), so Back closes it; focus moves to its heading when it opens.
  import { tick } from 'svelte';
  import { dependencyPanelRows } from '../lib/contractPage.ts';
  import { hashForHref } from '../lib/router.ts';
  import { hashHref } from '../lib/hashQuery.svelte.ts';
  import { STATE_GLYPH } from '../lib/status.ts';

  let { edge, revisionKey } = $props();
  const rows = $derived(dependencyPanelRows(edge, revisionKey));
  const name = $derived(edge.to?.label || edge.to?.key || '');
  const WORD = { ok: 'met', err: 'refused', unknown: 'unknown' };
  /** @type {HTMLElement | undefined} */ let heading = $state();
  // Focus moves once per provider opened, never when a live refresh hands a new edge object.
  const openedKey = $derived(edge.to?.key ?? '');
  let focused = '';
  $effect(() => {
    if (openedKey === focused) return;
    focused = openedKey;
    tick().then(() => heading?.focus());
  });
</script>

<section class="dp" aria-labelledby="dp-h" data-testid="dependency-panel">
  <div class="dp-head">
    <h3 id="dp-h" class="t-subsection-title" tabindex="-1" bind:this={heading}>Dependency <bdi>{name}</bdi></h3>
    <a class="dp-close" href={hashHref({ dep: null })} data-testid="dependency-panel-close">Close</a>
  </div>
  <dl class="dp-facts">
    {#each rows.facts as r (r.label)}
      <div class="dp-row"><dt>{r.label}</dt><dd class:mono={r.mono} data-state={r.state || undefined}>{#if r.state}<span class="dp-g" aria-hidden="true">{STATE_GLYPH[r.state]}</span> {/if}<bdi>{r.value}</bdi></dd></div>
    {/each}
  </dl>
  <h4 class="dp-sub">Behavioural requirements against its guarantees</h4>
  {#if rows.requirements.length}
    <ul class="dp-list">
      {#each rows.requirements as r (r.label)}
        <li data-state={r.state}><span class="dp-g" aria-hidden="true">{STATE_GLYPH[r.state]}</span> <span class="dp-k">{r.label}</span> <span>{WORD[r.state]}: {r.value}</span></li>
      {/each}
    </ul>
  {:else}
    <p class="dp-note">This dependency declares no requirements.</p>
  {/if}
  <h4 class="dp-sub">Provider interfaces it calls</h4>
  {#if rows.deprecated.length}
    <ul class="dp-list">
      {#each rows.deprecated as r (r.label)}<li data-state="warn"><span class="dp-g" aria-hidden="true">▲</span> <span class="dp-k">{r.label}</span> <span>{r.value}</span></li>{/each}
    </ul>
  {:else}
    <p class="dp-note">None of them is deprecated.</p>
  {/if}
  {#if edge.to?.href}<p class="dp-open"><a href={hashForHref(edge.to.href)} data-testid="dependency-panel-open">Open <bdi>{name}</bdi></a></p>{/if}
</section>

<style>
  .dp { display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-3) var(--sp-4); border: 1px solid var(--c-border); border-left: 3px solid var(--c-accent); border-radius: var(--radius-md); background: var(--c-surface); min-inline-size: 0; }
  .dp-head { display: flex; gap: var(--sp-2); align-items: baseline; flex-wrap: wrap; }
  .dp-head h3 { margin: 0; overflow-wrap: anywhere; min-inline-size: 0; }
  .dp-close { margin-left: auto; }
  .dp-facts { margin: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .dp-row { display: flex; gap: var(--sp-2); flex-wrap: wrap; min-inline-size: 0; }
  .dp-row dt { color: var(--c-text-3); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); min-inline-size: 6rem; }
  .dp-row dd { margin: 0; overflow-wrap: anywhere; min-inline-size: 0; }
  .mono { font-family: var(--font-mono, monospace); font-size: var(--text-sm); }
  .dp-sub { margin: var(--sp-2) 0 0; font-size: var(--text-sm); color: var(--c-text-2); }
  .dp-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--text-sm); }
  .dp-list li { overflow-wrap: anywhere; min-inline-size: 0; }
  .dp-k { font-family: var(--font-mono, monospace); }
  [data-state="ok"] > .dp-g { color: var(--c-ok); }
  [data-state="err"] > .dp-g { color: var(--c-err); }
  [data-state="warn"] > .dp-g { color: var(--c-warn); }
  [data-state="unknown"] > .dp-g { color: var(--c-text-3); }
  .dp-note { margin: 0; font-size: var(--text-sm); color: var(--c-text-3); }
  .dp-open { margin: 0; }
</style>
