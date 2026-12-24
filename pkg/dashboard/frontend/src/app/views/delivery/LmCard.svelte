<script lang="ts">
  import { keepForm } from '../../kit/keep.ts'; // R11-14 (RC83): a filled card never closes silently
  // The zoomed environment or ladder, unscaled over the map: the one environment panel or the one ladder panel, its live
  // state open first.
  import EnvPanel from './EnvPanel.svelte';
  import LadderPanel from './LadderPanel.svelte';
  import { mFHref, mUp, type MapX, type MFocus } from './delivery.ts';
  import type { Gate, Rung, Tok } from '../../data/api/delivery.ts';
  let { X, F, ongate, ontok }: { X: MapX; F: NonNullable<MFocus>; ongate: (g: Gate, r: Rung, from: string) => void; ontok: (t: Tok) => void } = $props();
  const r = $derived(F.env ? X.rungs.find((x) => x.id === F.env) : undefined);
  const l = $derived(F.ladder ? X.ladders.find((x) => x.id === F.ladder) : undefined);
</script>

{#if r || l}<section class="mt-card" aria-labelledby="mtc-h" use:keepForm={{ within: '.metro', close: '[data-mup]' }}><a class="btn sm mt-close" href={mFHref(mUp(F))} data-mup="1" aria-label="Back to the map">← Map</a>{#if r}<EnvPanel {X} id={r.id} card {ongate} {ontok} ro />{:else if l}<LadderPanel {X} id={l.id} place="card" {ongate} {ontok} ro />{/if}</section>{/if}
