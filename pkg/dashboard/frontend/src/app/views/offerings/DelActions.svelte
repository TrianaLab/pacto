<script module lang="ts">
  // One thing a person can remove or retire from this page, and what uses it (the impact the dialog shows).
  export type DelItem = { key: string; label: string; verb: string; kind: string; name: string; uses: string[]; usesLabel: string; stateful?: boolean };
</script>

<script lang="ts">
  // The mockup's delMenu() and delDialog() on the catalog's pages: Retire and Delete sit beside the header actions, never
  // as the primary one; with an offering's Copy reference and Show in Audit log they fold into one "⋯" menu. The dialog
  // shows the steps and what uses the item, read from the fleet. Planning a deletion from the page arrives with the
  // platform builder (510-S10), so the dialog hands over the command and writes nothing.
  import { openDialog, copyText } from '../../ui.svelte.ts';
  // by and hint name what brings the write from this page and what to do until then (Settings: the declarative platform update)
  let { items, copyRef = '', auditHref = '', story = '510-S10', by = 'the platform builder (510-S10)', hint = 'Plan it from your terminal: the plan lists what uses it and refuses an unsafe change with its code.' }: { items: DelItem[]; copyRef?: string; auditHref?: string; story?: string; by?: string; hint?: string } = $props();
  const extra = $derived(!!(copyRef || auditHref));
  const n = $derived(items.length + (extra ? 2 : 0));
  let cur = $state<DelItem | null>(null);
  const cmd = (x: DelItem) => `pacto block plan --${/retire/i.test(x.verb) ? 'retire' : 'delete'} '${x.kind.replace(/ /g, '-')}/${x.name}'`;
  const open = (x: DelItem, e: Event) => { (e.currentTarget as Element).closest('details')?.removeAttribute('open'); cur = x; openDialog({ kind: 'custom', label: `${x.label} ${x.name}`, body: dlg }); };
  const copy = (e: Event) => { (e.currentTarget as Element).closest('details')?.removeAttribute('open'); copyText(copyRef, 'Reference copied'); };
</script>

{#snippet dlg()}{#if cur}{@const x = cur}<h2 tabindex="-1">{x.label} <span class="more">{x.name}</span></h2><ol class="del-steps">{#each ['Plan', 'Impact', 'Confirm', 'Publish'] as s, i (s)}<li aria-current={i === 0 ? 'step' : undefined}>{s}</li>{/each}</ol>
  <h3 class="h4">{x.usesLabel} <span class="more">{x.uses.length}</span></h3>{#if x.uses.length}<ul class="rows del-uses">{#each x.uses.slice(0, 8) as u (u)}<li><span class="t1">{u}</span></li>{/each}{#if x.uses.length > 8}<li class="more">and {x.uses.length - 8} more</li>{/if}</ul>{:else}<p class="more">Nothing uses it that you can see.</p>{/if}
  {#if x.stateful}<p class="more"><span class="g g-ok" aria-hidden="true">✓</span> deletionPolicy Orphan: the data stays.</p>{/if}
  <p class="more" data-arrives={story}><span class="g g-wait" aria-hidden="true">⧗</span> {x.verb} from this page arrives with {by}. {hint}</p>
  {#if story === '510-S10'}<details class="md"><summary>Code</summary><pre class="code">{cmd(x)}</pre></details>{/if}
  <div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>{/if}{/snippet}

{#if n < 3}{#each items as x (x.key)}<button type="button" class="btn ph-del" data-del={x.key} onclick={(e) => open(x, e)}>{x.label}</button>{/each}
{:else}<details class="ovm"><summary class="btn" aria-label="More actions">⋯</summary><div class="ovm-l">{#if copyRef}<button type="button" class="ovm-i" data-copyref={copyRef} onclick={copy}>Copy reference</button>{/if}{#if auditHref}<a class="ovm-i" href={auditHref}>Show in Audit log</a>{/if}{#each items as x (x.key)}<button type="button" class="ovm-i" data-del={x.key} onclick={(e) => open(x, e)}>{x.label}</button>{/each}</div></details>{/if}
