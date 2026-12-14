<script lang="ts">
  // one model drawn small, outside a scene (the Models list, the canvas's palette): it uses the scene's shared <defs>
  // (IsoDefs), so a page shows it where an IsoStage is drawn
  import { U, type St } from './geo.ts';
  let { kind, st = 'ok', w = 64 }: { kind: string; st?: St; w?: number } = $props();
</script>
<svg class="iso-mini" width={w} height={Math.round((w * 54) / 64)} viewBox="{-1.45 * U} {-1.75 * U} {2.9 * U} {2.45 * U}" aria-hidden="true"><g class="iso-n s-{st}{kind === 'external' ? ' ext' : ''}"><use href="#iso-m-{kind}" /></g></svg>
