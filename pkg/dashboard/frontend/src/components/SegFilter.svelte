<script>
  // SegFilter (#600 P11): a segmented filter bound to one URL key, so the choice
  // survives a reload and Back. As links (the default) the current segment carries
  // aria-current; as buttons (a choice that is no navigation) it carries aria-pressed.
  // Never aria-pressed on a link (axe aria-allowed-attr). The first option is the
  // default and leaves the key out of the URL. A count is the number of items the
  // segment shows, so it sits inside the link that opens them.
  import { hashHref, hashParam } from '../lib/hashQuery.svelte.ts';
  import { formatCount } from '../lib/format.ts';

  // A choice goes back to the first page: `page` names the key of the list's page.
  /** @type {{ key: string, options: { value: string, label: string, count?: number }[], label: string, mode?: 'link' | 'button', value?: string, onchange?: (v: string) => void, testid?: string, page?: string }} */
  let { key, options, label, mode = 'link', value = undefined, onchange = undefined, testid = 'seg-filter', page = 'offset' } = $props();
  const def = $derived(options[0]?.value ?? '');
  const current = $derived(value ?? (hashParam(key) || def));
</script>

<div class="seg" role="group" aria-label={label} data-testid={testid}>
  {#each options as o (o.value)}
    {@const on = o.value === current}
    {#if mode === 'link'}
      <a class="seg-o" class:on href={hashHref({ [key]: o.value === def ? null : o.value, [page]: null })} aria-current={on ? 'true' : undefined}>
        {o.label}{#if o.count != null}<span class="seg-n">{formatCount(o.count)}</span>{/if}
      </a>
    {:else}
      <button type="button" class="seg-o" class:on aria-pressed={on} onclick={() => onchange?.(o.value)}>
        {o.label}{#if o.count != null}<span class="seg-n">{formatCount(o.count)}</span>{/if}
      </button>
    {/if}
  {/each}
</div>

<style>
  /* The box hugs its segments: a flex or grid parent never stretches it, and a row too
     wide for the column scrolls sideways rather than wrapping under a full-width box. */
  .seg { display: inline-flex; gap: 2px; padding: 2px; border: 1px solid var(--c-border); border-radius: var(--radius-sm); background: var(--c-surface-inset); inline-size: fit-content; max-inline-size: 100%; overflow-x: auto; scrollbar-width: thin; }
  .seg-o {
    flex: none; white-space: nowrap;
    display: inline-flex; align-items: center; gap: var(--sp-2); min-block-size: 2rem; padding: 0 var(--sp-3);
    border: 0; border-radius: var(--radius-xs); background: none; color: var(--c-text-2); font: inherit; font-size: var(--text-sm);
    text-decoration: none; cursor: pointer;
  }
  .seg-o:hover { color: var(--c-text); }
  .seg-o.on { background: var(--c-surface); color: var(--c-text); font-weight: 600; box-shadow: 0 0 0 1px var(--c-border); }
  .seg-n { color: var(--c-text-3); font-variant-numeric: tabular-nums; }
  @media (pointer: coarse) { .seg-o { min-block-size: 44px; } }
</style>
