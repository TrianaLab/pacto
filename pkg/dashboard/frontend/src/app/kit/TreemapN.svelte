<script lang="ts">
  // treemapN(): groups frame their items; one level of drill shown at once. A tile too small for its name
  // keeps only its strip and is reached from the ranked list.
  import { squarify, tileSize, fmt } from './kit.ts';
  import Strip from './Strip.svelte';
  import Pills from './Pills.svelte';
  import type { Tile } from './Treemap.svelte';
  type Group = { name: string; sub?: string; href: string; ent?: string; items: Tile[] };
  let { groups, label, H = 620 }: { groups: Group[]; label: string; H?: number } = $props();
  const frames = $derived(squarify(groups.map((g) => ({ v: g.items.reduce((a, b) => a + b.v, 0), g })), 0, 0, 1000, H).map((f) => {
    const pad = 3, head = f.h > 60 && f.w > 60 ? 22 : 0;
    return { f, head, tiles: squarify(f.g.items, f.x + pad, f.y + head + pad, f.w - 2 * pad, f.h - head - 2 * pad) };
  }));
  const flat = $derived(groups.flatMap((g) => g.items).sort((a, b) => b.v - a.v));
  // the ranked list shows twelve; +N more opens the rest in place, never a table
  let all = $state(false);
  const pos = (t: { x: number; y: number; w: number; h: number }) => `left:${t.x / 10}%;top:${(t.y / H) * 100}%;width:${t.w / 10}%;height:${(t.h / H) * 100}%`;
</script>

<div class="tm" role="list" aria-label={label} style="aspect-ratio:1000/{H}">{#each frames as { f, head, tiles }, i (i)}<div role="listitem" class="tmf" style={pos(f)} data-ent={f.g.ent}>{#if head}<a class="tmfh" href={f.g.href}><bdi>{f.g.name}</bdi> <span>{f.g.sub || ''}</span></a>{/if}</div>{#each tiles as t, j (j)}<div role="listitem" class="tmt {t.cls || ''} {tileSize(t)}" data-ent={t.ent} style={pos(t)}>{#if t.w < 48 || t.h < 48}<span class="in" data-href={t.href} title={t.tip ?? ''} aria-hidden="true">{#if t.c}<Strip c={t.c} />{/if}</span>{:else}<a class="in" href={t.href} title={t.tip ?? ''}><b><bdi>{t.name}</bdi></b><span class="n">{t.sub || ''}</span>{#if t.c}<Strip c={t.c} />{/if}<span class="pp"><Pills err={t.err} warn={t.warn} /></span></a>{/if}</div>{/each}{/each}</div><ol class="tm-list" aria-label={label}>{#each flat.slice(0, all ? undefined : 12) as t, i (i)}<li data-ent={t.ent}><a href={t.href}><bdi>{t.name}</bdi></a><span class="bar"><i style="inline-size:{(t.v / flat[0].v) * 100}%"></i></span><span class="v">{fmt(t.v)}</span><span class="pp"><Pills err={t.err} warn={t.warn} /></span></li>{/each}{#if flat.length > 12}<li class="more"><button type="button" class="linkb" aria-expanded={all} onclick={() => (all = !all)}>{all ? 'Show fewer' : `+${flat.length - 12} more`}</button></li>{/if}</ol>
