<script lang="ts">
  // The mockup's ladLine(): which ladder a service follows and why, linking to that ladder on the map. The read names why a
  // service is on a ladder (its Stages' upstream links or the installation ladder); provenance stays in the tooltip.
  import { ladderHref, ladSrc } from './delivery.ts';
  import type { Ladder } from '../../data/api/delivery.ts';
  let { lad }: { lad: Pick<Ladder, 'id' | 'name' | 'provenance' | 'source'> } = $props();
</script>

<p class="lad-line">Follows the <a href={ladderHref(lad.id)}>{lad.name}</a> ladder <span class="more" title="{lad.provenance}: {lad.source}">({ladSrc(lad.source)})</span></p>
