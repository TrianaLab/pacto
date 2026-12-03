<script>
  // TableToggle (#600 Decision 15): the one home of a table. Every view leads with its
  // figure; the table is the fine search behind one deliberate "Search / table view"
  // choice, collapsed until opened, with its row count beside it. The table is not in
  // the page until it opens, so a collapsed toggle costs nothing at real volume. The
  // opened table is the accessible alternative to the figure above it.
  // architecture.test.ts (tableOnlyInsideToggle) keeps every product table in here.
  import { formatCount } from '../lib/format.ts';

  /** @type {{ count: number, label?: string, open?: boolean, testid?: string, children: import('svelte').Snippet }} */
  let { count, label = 'Search / table view', open = $bindable(false), testid = 'table-toggle', children } = $props();
  const id = $props.id();
</script>

<section class="tt" data-table-toggle data-open={open || undefined} data-testid={testid}>
  <button type="button" class="tt-btn" aria-expanded={open} aria-controls={id} onclick={() => (open = !open)}>
    <span class="disclosure-caret" data-motion aria-hidden="true"></span>
    <span class="tt-ic" aria-hidden="true">⌕</span>{label}
    <span class="t-meta tt-n" data-nofilter>{formatCount(count)} {count === 1 ? 'row' : 'rows'}</span>
  </button>
  <div class="tt-body" {id} hidden={!open}>{#if open}{@render children()}{/if}</div>
</section>

<style>
  .tt { border-top: 1px solid var(--c-border); min-width: 0; }
  .tt-btn {
    display: flex; align-items: center; gap: var(--sp-2); inline-size: 100%; min-block-size: 2.5rem;
    background: none; border: 0; padding: var(--sp-2) 0; color: var(--c-text-2); font: inherit; cursor: pointer; text-align: start;
  }
  .tt-btn:hover { color: var(--c-text); }
  .tt-btn[aria-expanded='true'] .disclosure-caret { transform: rotate(90deg); }
  .tt-n { margin-inline-start: auto; }
  .tt-body { min-width: 0; padding-block-end: var(--sp-3); }
</style>
