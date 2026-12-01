<script lang="ts">
  // The arrives-with state (#600, M10): the mockup's .empty block where a control waits for the story that brings it,
  // named in product words; data-arrives carries the story's plan id for the suite and the waivers.
  import { ARRIVES, type ArrivalKey } from '../../data/api/arrives.ts';
  let { a }: { a: ArrivalKey } = $props();
  const x = $derived(ARRIVES[a]);
</script>

<div class="empty" data-arrives={x.story}><b>{x.text}</b>{x.hint}</div>
