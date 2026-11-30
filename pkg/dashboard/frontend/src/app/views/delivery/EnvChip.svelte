<script lang="ts">
  // The mockup's envChip(): one target of an environment, its state glyph and name, linking to its cluster.
  import { ENV_G } from './delivery.ts';
  import type { Target } from '../../data/api/delivery.ts';
  let { e }: { e: Target } = $props();
</script>

<span class="envw"><a class="envc" href="#/clusters/{encodeURIComponent(e.name)}" title="{e.name}: {e.why || e.st}" data-envn={e.name}><span class="g g-{ENV_G[e.st][0]}" aria-hidden="true">{ENV_G[e.st][1]}</span>{e.name}<span class="visually-hidden">, {e.st}</span></a></span>
