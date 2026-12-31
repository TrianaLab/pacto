<script lang="ts">
  // spark(): one series as a small line with a quiet area under it, the shape of a figure over its window. A bucket with
  // no figure is a gap in the line, never a 0; fewer than two figures draw nothing, since one point has no shape. The
  // tone is a token (requests --c-flow-1, errors --c-err, latency --c-warn, storage --c-flow-2); the line keeps its
  // width whatever the drawn size (non-scaling stroke). Decorative: the figure beside it says the value in words.
  let { pts, tone = 'var(--c-accent)' }: { pts: (number | null)[]; tone?: string } = $props();
  const W = 100, H = 28;
  const known = $derived(pts.flatMap((v, i) => (v == null ? [] : [[i, v] as const])));
  const lo = $derived(Math.min(...known.map(([, v]) => v)));
  const hi = $derived(Math.max(...known.map(([, v]) => v)));
  const x = (i: number) => (i * W) / Math.max(1, pts.length - 1);
  // a flat series sits in the middle, so a steady figure reads as steady rather than as zero
  const y = (v: number) => (hi === lo ? H / 2 : H - 2 - ((v - lo) / (hi - lo)) * (H - 4));
  // one run per stretch of known figures, so a gap stays a gap in the line and in the area
  const runs = $derived(known.reduce<(readonly [number, number])[][]>((a, p, k) => { if (k && p[0] === known[k - 1][0] + 1) a[a.length - 1].push(p); else a.push([p]); return a; }, []));
  const line = (r: (readonly [number, number])[]) => r.map(([i, v]) => `${x(i)},${y(v)}`).join(' ');
</script>

{#if known.length > 1}<svg class="spark" viewBox="0 0 {W} {H}" preserveAspectRatio="none" aria-hidden="true" style:--tone={tone}>{#each runs as r, k (k)}{#if r.length > 1}<polygon class="spark-a" points="{x(r[0][0])},{H} {line(r)} {x(r[r.length - 1][0])},{H}" /><polyline class="spark-l" points={line(r)} />{/if}{/each}</svg>{/if}
