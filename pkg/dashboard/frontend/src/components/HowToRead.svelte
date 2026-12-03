<script>
  // HowToRead (#600 D9): the key of a figure, in its figcaption: what each glyph, colour
  // and line means. A real <details>, so the keyboard and a screen reader reach it like
  // any disclosure; every row says its meaning in words, so colour is never alone.
  // line takes the wire styles of SPEC 2.1 (observed solid, projected dashed, stale
  // dotted, missing broken).
  /** @type {{ items: { label: string, glyph?: string, tone?: 'ok' | 'warn' | 'err' | 'neutral' | 'accent' | 'info', line?: 'obs' | 'proj' | 'stale' | 'broken' }[], title?: string }} */
  let { items, title = 'How to read this' } = $props();
  const DASH = { obs: '', proj: '6 4', stale: '1.5 4', broken: '' };
</script>

{#if items.length}
  <details class="disclosure htr" data-testid="how-to-read">
    <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>{title}</summary>
    <ul class="htr-list">
      {#each items as it (it.label)}
        <li class="htr-row t-{it.tone ?? 'neutral'}">
          {#if it.line}
            <svg class="htr-line" viewBox="0 0 32 8" aria-hidden="true" focusable="false">
              <path d="M2 4 H30" stroke-dasharray={DASH[it.line] || undefined} />
              {#if it.line === 'broken'}<path d="M14 1 L18 7 M18 1 L14 7" />{/if}
            </svg>
          {:else if it.glyph}
            <span class="htr-glyph" aria-hidden="true">{it.glyph}</span>
          {:else}
            <span class="htr-swatch" aria-hidden="true"></span>
          {/if}
          <span>{it.label}</span>
        </li>
      {/each}
    </ul>
  </details>
{/if}

<style>
  .htr { font-size: var(--text-sm); }
  .htr-list { list-style: none; margin: 0; padding: var(--sp-1) 0 0 var(--sp-4); display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-4); }
  .htr-row { display: inline-flex; align-items: center; gap: var(--sp-2); color: var(--c-text-2); }
  .htr-glyph { inline-size: 1.25em; text-align: center; font-weight: 700; color: var(--tone-c, var(--c-text-3)); }
  .htr-swatch { inline-size: 0.75rem; block-size: 0.75rem; border-radius: var(--radius-xs); background: var(--tone-c, var(--c-text-3)); }
  .htr-line { inline-size: 2rem; block-size: 0.5rem; flex-shrink: 0; }
  .htr-line path { fill: none; stroke: var(--tone-c, var(--c-text-3)); stroke-width: 2; }
  .t-ok { --tone-c: var(--c-ok); }
  .t-warn { --tone-c: var(--c-warn); }
  .t-err { --tone-c: var(--c-err); }
  .t-accent { --tone-c: var(--c-accent); }
  .t-info { --tone-c: var(--c-info); }
</style>
