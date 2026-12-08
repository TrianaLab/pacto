<script lang="ts">
  // The mockup's renderRail(): what needs attention beside the map, worst first, by severity; infos fold until asked for
  // and each severity shows 30 at a time. The items are the server's attention list for the address's scope.
  import { fmt } from '../kit/kit.ts';
  import { attentionCategoryLabel } from '../../lib/entityLabels';
  import { appHref } from '../router.ts';
  import type { ProductAttentionList } from '../../lib/api.ts';
  import { focus, focusService, exitFocus } from './focus.svelte.ts';
  type Item = NonNullable<ProductAttentionList['items']>[number];
  let { items, by, open = $bindable(true) }: { items: Item[]; by: Record<string, Item[]>; open?: boolean } = $props();
  const SEV = [['error', 'err', '✕', 'Error'], ['warning', 'warn', '▲', 'Warning'], ['info', 'info', 'i', 'Info']] as const;
  // the mockup's blastItem: an item focuses its service with the item named; the current item again leaves the focus
  const cur = (it: Item) => !!focus.item && focus.item.code === it.code && focus.item.entity?.key === it.entity?.key;
  async function pick(it: Item) {
    if (cur(it)) { exitFocus(); return; }
    const svc = it.service || it.entity?.key;
    if (svc && (await focusService(svc, { item: it }))) return;
    const h = appHref(it.entity?.href, { parentService: it.entity?.parentService }); if (h) location.hash = h;
  }
  let shown = $state<Record<string, number>>({ error: 30, warning: 30, info: 0 });
</script>

<aside class="rail" id="rail" aria-labelledby="rail-h" hidden={!open}>
  <div class="rail-head"><h2 id="rail-h">Needs attention</h2><span class="more" id="rail-n">{fmt(by.error.length + by.warning.length)} errors and warnings</span><button type="button" class="icon-btn close" id="rail-close" aria-label="Hide the attention list" onclick={() => { open = false; queueMicrotask(() => document.getElementById('rail-open')?.focus()); }}>✕</button></div>
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div class="rail-body" id="rail-body" tabindex="0" aria-label="Attention items, worst first">{#each SEV as [s, cls, g, word] (s)}{@const list = by[s]}{#if list.length}<section class="rgroup"><h3><span class={cls} style="--fg:var(--c-{cls})" aria-hidden="true">{g}</span>{word}s ({fmt(list.length)}){#if !shown[s]}<button type="button" data-show={s} onclick={() => (shown[s] = 30)}>Show {word.toLowerCase()}s</button>{/if}</h3><ul>{#each list.slice(0, shown[s]) as it, i (i)}<li><button type="button" class="ritem" data-item={it.entity?.key} aria-current={cur(it) ? 'true' : 'false'} onclick={() => pick(it)}><span class="g {cls}" aria-hidden="true">{g}</span><span class="t"><bdi>{it.entity?.label || it.service || it.label}</bdi>{#if it.entity?.environment} <span>in {it.entity.environment} ·</span>{/if} <span>{attentionCategoryLabel(it.category)}</span></span><span class="s">{it.summary}</span></button></li>{/each}</ul>{#if shown[s] && list.length > shown[s]}<button type="button" class="btn rmore" data-more={s} onclick={() => (shown[s] += 30)}>Show {Math.min(30, list.length - shown[s])} more of {fmt(list.length - shown[s])}</button>{/if}</section>{/if}{/each}{#if !items.length}<p class="more" style="padding:12px">Nothing needs attention.</p>{/if}</div>
</aside>
