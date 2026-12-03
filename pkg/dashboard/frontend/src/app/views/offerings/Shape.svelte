<script lang="ts">
  // The mockup's shape(): an offering's figure, parts its contract fixes beside the parameters a consumer may set, each
  // tunable one with its values or range. big writes the names in the cells.
  import type { Off } from '../../data/api/offerings.ts';
  let { o, big = false }: { o: Pick<Off, 'fixed' | 'tune'>; big?: boolean } = $props();
  const pct = (r: [number, number], d?: string) => ((Number(d) - r[0]) / (r[1] - r[0])) * 100;
  const label = $derived(o.fixed.length ? `${o.fixed.length} fixed by the platform, ${o.tune.length} a consumer may set` : `${o.tune.length} a consumer may set`);
</script>

<div class="shape"><div class="cells" role="group" aria-label={label}>{#each o.fixed as f, i (i)}<span class="cell fx" title="Fixed by the platform: {f}">🔒︎ {big ? f : ''}</span>{/each}{#each o.tune as t, i (i)}<span class="cell tu" title="Consumer may set {t.k}">{big ? t.k : ''}</span>{/each}</div><div class="tunes">{#each o.tune as t, i (i)}{#if t.kind === 'enum'}<div class="tn"><span class="tk" title="parameter {t.k}">{#each t.k.split('.') as part, j (j)}{j ? '.' : ''}<wbr>{part}{/each}</span><span class="chips">{#each t.vals ?? [] as x, j (j)}<span class="opt {x === t.def ? 'def' : ''}">{x}</span>{/each}</span></div>{:else if t.kind === 'range' && t.range}<div class="tn"><span class="tk" title="parameter {t.k}">{#each t.k.split('.') as part, j (j)}{j ? '.' : ''}<wbr>{part}{/each}</span>{#if t.def != null}<span class="track" title="{t.range[0]} to {t.range[1]}, default {t.def}"><i style="left:{pct(t.range, t.def)}%"></i></span><span class="more">{t.range[0]}–{t.range[1]}</span>{:else}<span class="more">{t.range[0]}–{t.range[1]}, no default</span><span></span>{/if}</div>{:else}<div class="tn"><span class="tk" title="parameter {t.k}">{#each t.k.split('.') as part, j (j)}{j ? '.' : ''}<wbr>{part}{/each}</span><span class="more">{t.type}</span></div>{/if}{/each}</div></div>
