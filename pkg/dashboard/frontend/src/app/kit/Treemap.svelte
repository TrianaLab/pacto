<script module lang="ts">
  import type { Counts } from './kit.ts';
  export type Tile = { name: string; v: number; href: string; tip?: string; sub?: string; c?: Counts; err?: number; warn?: number; cls?: string; ent?: string };
</script>

<script lang="ts">
  // treemap(): tiles are links, keyboard reachable, name and counts in words; colour only repeats what the
  // glyphs say. The ranked list under it is the same set as text.
  import { squarify, tileSize, fmt } from './kit.ts';
  import { moreSaid } from '../data/facts.registry.ts';
  import Strip from './Strip.svelte';
  import Pills from './Pills.svelte';
  // (R11-24, RC40) unit: what one tile is, so the rest reads "Show 192 more teams", never a bare "+192 more"
  let { items, label, H = 560, unit = ['team', 'teams'] }: { items: Tile[]; label: string; H?: number; unit?: [string, string] } = $props();
  const tiles = $derived(squarify(items, 0, 0, 1000, H));
  const max = $derived(Math.max(...items.map((i) => i.v)));
  // the ranked list shows twelve; +N more opens the rest in place, never a table
  let all = $state(false);
</script>

<div class="tm" role="list" aria-label={label} style="aspect-ratio:1000/{H}">{#each tiles as t, i (i)}<div role="listitem" class="tmt {t.cls || ''} {tileSize(t)}" data-ent={t.ent} style="left:{t.x / 10}%;top:{(t.y / H) * 100}%;width:{t.w / 10}%;height:{(t.h / H) * 100}%"><a class="in" href={t.href} title={t.tip ?? ''}><b><bdi>{t.name}</bdi></b><span class="n">{t.sub || ''}</span>{#if t.c}<Strip c={t.c} />{/if}<span class="pp"><Pills err={t.err} warn={t.warn} /></span></a></div>{/each}</div>
<ol class="tm-list" aria-label={label}>{#each items.slice().sort((a, b) => b.v - a.v).slice(0, all ? undefined : 12) as t, i (i)}<li data-ent={t.ent}><a href={t.href}><bdi>{t.name}</bdi></a><span class="bar"><i style="inline-size:{(t.v / max) * 100}%"></i></span><span class="v">{fmt(t.v)}</span><span class="pp"><Pills err={t.err} warn={t.warn} /></span></li>{/each}{#if items.length > 12}<li class="more"><button type="button" class="linkb" aria-expanded={all} onclick={() => (all = !all)}>{all ? 'Show fewer' : `Show ${moreSaid(items, 12, `more ${unit[0]}`, `more ${unit[1]}`)}`}</button></li>{/if}</ol>
