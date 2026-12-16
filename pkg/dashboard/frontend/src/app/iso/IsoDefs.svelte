<script lang="ts">
  // The isometric models and conduit markers every drawing places with <use> (#600 M15e): drawn once inside an SVG's
  // <defs>, so the scene drawings (IsoStage) and the canvas of Build share one model library and one look.
  import { defs, EDGE_CLS, EDGE_COL } from './geo.ts';
  import Shapes from './Shapes.svelte';
</script>

<defs>{#each defs() as [kk, list] (kk)}<g id="iso-m-{kk}"><Shapes {list} /></g>{/each}{#each EDGE_CLS as c (c)}<marker id="iso-a-{c}" class="iso-mk" viewBox="0 0 10 10" refX="7" refY="5" markerWidth="4" markerHeight="4" orient="auto-start-reverse" style="--ec:{EDGE_COL[c]}"><path d="M0,0L10,5L0,10z" /></marker>{/each}</defs>
