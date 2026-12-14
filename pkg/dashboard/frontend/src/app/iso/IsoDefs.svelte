<script lang="ts">
  // The isometric models and conduit markers every drawing places with <use> (#600 M15e): drawn once inside an SVG's
  // <defs>, so the scene drawings (IsoStage) and the canvas of Build share one model library and one look.
  import { defs, EDGE_CLS, EDGE_COL, type Shape } from './geo.ts';
</script>

{#snippet shapes(list: Shape[])}{#each list as s, i (i)}{#if s.e === 'polygon'}<polygon class={s.c} points={s.p} />{:else if s.e === 'path'}<path class={s.c} d={s.d} />{:else if s.e === 'ellipse'}<ellipse class={s.c} cx={s.cx} cy={s.cy} rx={s.rx} ry={s.ry} />{:else}<circle class={s.c} cx={s.cx} cy={s.cy} r={s.r} />{/if}{/each}{/snippet}
<defs>{#each defs() as [kk, list] (kk)}<g id="iso-m-{kk}">{@render shapes(list)}</g>{/each}{#each EDGE_CLS as c (c)}<marker id="iso-a-{c}" class="iso-mk" viewBox="0 0 10 10" refX="7" refY="5" markerWidth="4" markerHeight="4" orient="auto-start-reverse" style="--ec:{EDGE_COL[c]}"><path d="M0,0L10,5L0,10z" /></marker>{/each}</defs>
