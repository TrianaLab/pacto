<script lang="ts">
  // The mockup's tokChip(): one change on the map, its state glyph, service, version, the short reason it is held and how
  // far its verify gates got. Selecting it opens the change. A filter on another ladder dims it.
  import Gico from './Gico.svelte';
  import { shortWhy, TKG } from './delivery.ts';
  import type { Tok } from '../../data/api/delivery.ts';
  let { t, ladder = '', from = false, onopen }: { t: Tok; ladder?: string; from?: boolean; onopen?: (t: Tok) => void } = $props();
  const g = $derived(t.st === 'held' ? (t.g === 'err' ? ['err', '✕'] : ['warn', '▲']) : TKG[t.st] || ['ok', '·']);
  const dim = $derived(!!ladder && !!t.lad && t.lad !== ladder);
  // on its own past this step (the mockup's autoReach): drawn only from the Stages' levels, never guessed
  const auto = $derived(t.st !== 'held' && t.reach >= t.pi + (t.at === 'c' ? 0 : 1));
  const pct = $derived(t.prog ? Math.round((100 * t.prog.done) / Math.max(1, t.prog.total)) : 0);
</script>

<button type="button" data-from={from ? t.from || '' : undefined} class="tk tk-{t.st}{dim ? ' dim' : ''}{t.you ? ' you' : ''}" data-tok={t.id} data-k={t.k} onclick={() => onopen?.(t)}><span class="g g-{g[0]}" aria-hidden="true">{g[1]}</span><b>{t.svc}</b>{#if t.ver}<span class="v">{t.ver}</span>{/if}{#if auto}<span class="tk-a"><Gico k="auto" /></span>{/if}{#if t.st === 'held'}<span class="tk-r">{shortWhy(t)}</span>{/if}<span class="visually-hidden">{t.why}</span>{#if t.prog}<span class="tk-p" aria-hidden="true"><i style="inline-size:{pct}%"></i></span>{/if}</button>
