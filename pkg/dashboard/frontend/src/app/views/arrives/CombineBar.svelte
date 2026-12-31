<script lang="ts">
  // Combine mode on the service builder (#706 W3 P4, decision D3): a banner the address holds (?combine=1), so it survives
  // arrival and reload. Select blocks ticks blocks with checkboxes, the keyboard path beside a plain click on a box, and
  // Combine N blocks hands the ticked blocks to the result page as one composed offering.
  import { toggle } from '../../data/builder/combine.ts';

  type Block = { id: string; name: string; offering?: string };
  let { blocks, sel = $bindable([]), picking = $bindable(false), onCombine, onCancel }: { blocks: readonly Block[]; sel?: string[]; picking?: boolean; onCombine: () => void; onCancel: () => void } = $props();
  const n = $derived(sel.filter((id) => blocks.some((b) => b.id === id)).length);
</script>

<div class="cb-combine" role="region" aria-label="Combine" data-cb-combine-box>
  <p class="t1" data-cb-combine-banner>Combine: select the blocks to make one offering</p>
  <div class="actions">
    <button type="button" class="btn sm cb-tg" aria-pressed={picking} data-cb-select="1" onclick={() => (picking = !picking)}>Select blocks</button>
    <button type="button" class="btn primary sm" data-cb-combine="1" disabled={n < 2} onclick={onCombine}>Combine {n} blocks</button>
    <button type="button" class="linkb more" data-cb-combine-cancel="1" onclick={onCancel}>Cancel</button>
  </div>
  {#if picking}
    {#if blocks.length}<ul class="cb-items" aria-label="Blocks to combine">{#each blocks as b (b.id)}<li><label class="chk"><input type="checkbox" checked={sel.includes(b.id)} data-cb-pick={b.name} onchange={() => (sel = toggle(sel, b.id))}> {b.name}{#if b.offering && b.offering !== b.name}{' '}<span class="chip">{b.offering}</span>{/if}</label></li>{/each}</ul>
    {:else}<p class="more" data-cb-combine-none>This service uses no block yet: add two or more, then select them.</p>{/if}
  {/if}
</div>

<style>
  .cb-combine { padding: .5rem .75rem; }
  .cb-items { max-height: 12rem; overflow: auto; }
  .cb-items label { overflow-wrap: anywhere; }
</style>
