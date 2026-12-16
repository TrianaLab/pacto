<svelte:options namespace="svg" />
<script lang="ts">
  // shapes(): a model's primitives (geo.ts Shape records) as SVG, for the stage's model library and a model drawn alone
  import type { Shape } from './geo.ts';
  let { list }: { list: Shape[] } = $props();
</script>

{#each list as s, i (i)}{#if s.e === 'polygon'}<polygon class={s.c} points={s.p} />{:else if s.e === 'path'}<path class={s.c} d={s.d} />{:else if s.e === 'ellipse'}<ellipse class={s.c} cx={s.cx} cy={s.cy} rx={s.rx} ry={s.ry} />{:else}<circle class={s.c} cx={s.cx} cy={s.cy} r={s.r} />{/if}{/each}
