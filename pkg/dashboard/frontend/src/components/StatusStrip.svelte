<script>
  // StatusStrip (#600 D7, Decision 2): one entity's truth in five named parts (contract
  // valid, runtime conforms, dependencies fit, health, ready for production), each a
  // glyph and a word, each a link to its section or drill, and under them the worst
  // part's reason in words. It reads the server's entityStatus only; lib/status.ts maps
  // states to glyphs and words. Only the worst part takes colour (Von Restorff).
  import { statusCells, statusHeadline } from '../lib/status.ts';
  import { fleetEntityUrl } from '../lib/router.ts';

  /** @type {{ status: import('../lib/status.ts').EntityStatus | null | undefined, testid?: string }} */
  let { status, testid = 'status-strip' } = $props();

  const cells = $derived(statusCells(status, (p) => (p.drill ? fleetEntityUrl(p.drill.kind, p.drill.key) : '')));
  const headline = $derived(statusHeadline(status));
</script>

<section class="ss" aria-label="Status" data-testid={testid}>
  <ul class="ss-cells">
    {#each cells as c (c.name)}
      <li class="ss-cell" class:ss-worst={c.worst} data-part={c.name} data-state={c.state}>
        <a href={c.href} title={c.reason}>
          <span class="ss-glyph" aria-hidden="true">{c.glyph}</span>
          <span class="ss-label">{c.label}</span>
          <span class="ss-word">{c.word}</span>
        </a>
      </li>
    {/each}
  </ul>
  {#if headline}<p class="ss-head" data-testid="{testid}-headline">{headline}</p>{/if}
</section>

<style>
  .ss { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .ss-cells { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 9rem), 1fr)); gap: var(--sp-1); }
  .ss-cell a {
    display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 var(--sp-1); min-block-size: var(--touch-min);
    padding: var(--sp-1) var(--sp-2); border: 1px solid var(--c-border); border-radius: var(--radius-sm);
    color: var(--c-text-2); text-decoration: none; overflow-wrap: anywhere;
  }
  .ss-cell a:hover, .ss-cell a:focus-visible { background: var(--c-surface-hover); }
  .ss-label { font-weight: 600; color: var(--c-text); }
  .ss-word { font-size: var(--text-xs); }
  .ss-worst[data-state='err'] a { border-color: var(--c-err); color: var(--c-err); }
  .ss-worst[data-state='warn'] a { border-color: var(--c-warn); color: var(--c-warn); }
  .ss-worst[data-state='unknown'] a { border-style: dashed; }
  .ss-head { margin: 0; font-weight: 600; overflow-wrap: anywhere; }
  @media (pointer: coarse) { .ss-cell a { min-block-size: 44px; } }
</style>
