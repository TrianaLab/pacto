<script lang="ts">
  // shape(): an offering's figure, parts its contract fixes beside the parameters a consumer may set, each
  // tunable one with its values or range, named in words (its key in the title). big draws the cells with their names;
  // a catalog card draws none, since empty squares tell a person nothing (cold test C6).
  import { listOf } from '../../data/facts.registry.ts';
  import type { Off } from '../../data/api/offerings.ts';
  import { labelOf, unitOf } from '../../kit/SchemaForm.svelte';
  let { o, big = false }: { o: Pick<Off, 'fixed' | 'tune'>; big?: boolean } = $props();
  const pct = (r: [number, number], d?: string) => ((Number(d) - r[0]) / (r[1] - r[0])) * 100;
  // what a free field takes, in words (cold test 2, M1): never its schema type
  const TYPE_WORDS: Record<string, string> = { string: 'text', integer: 'a whole number', number: 'a number', boolean: 'yes or no', array: 'a list', object: 'a group of settings' };
  const takes = (t: string | undefined) => TYPE_WORDS[t ?? ''] ?? 'any value';
  const name = (k: string) => { const u = unitOf(k); return labelOf(k) + (u ? ` (${u})` : ''); };
  const label = $derived(o.fixed.length ? `${listOf(o.fixed).total} fixed by the platform, ${listOf(o.tune).total} a consumer may set` : `${listOf(o.tune).total} a consumer may set`);
</script>

<div class="shape">{#if big}<div class="cells" role="group" aria-label={label}>{#each o.fixed as f, i (i)}<span class="cell fx" title="Fixed by the platform: {f}">🔒︎ {f}</span>{/each}{#each o.tune as t, i (i)}<span class="cell tu" title="Consumer may set {t.k}">{name(t.k)}</span>{/each}</div>{/if}<div class="tunes">{#each o.tune as t, i (i)}{#if t.kind === 'enum'}<div class="tn"><span class="tnk" title="{name(t.k)} · parameter {t.k}">{name(t.k)}</span><span class="chips">{#each t.vals ?? [] as x, j (j)}<span class="opt {x === t.def ? 'def' : ''}">{x}</span>{/each}</span></div>{:else if t.kind === 'range' && t.range}<div class="tn"><span class="tnk" title="{name(t.k)} · parameter {t.k}">{name(t.k)}</span>{#if t.def != null}<span class="track" title="{t.range[0]} to {t.range[1]}, default {t.def}"><i style="left:{pct(t.range, t.def)}%"></i></span><span class="more">{t.range[0]}–{t.range[1]}</span>{:else}<span class="more">{t.range[0]}–{t.range[1]}, no default</span><span></span>{/if}</div>{:else}<div class="tn"><span class="tnk" title="{name(t.k)} · parameter {t.k}">{name(t.k)}</span><span class="more">{takes(t.type)}</span></div>{/if}{/each}</div></div>
