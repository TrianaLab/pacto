<script lang="ts">
  // The mockup's pubChip(): how an offering reached the catalog. An inferred one is marked and never requestable; a
  // declared one names who accepted it, or its owner when the viewer cannot read its acceptance.
  import type { Off } from '../../data/api/offerings.ts';
  let { o }: { o: Off } = $props();
</script>

{#if o.prov === 'inferred'}<span class="tag dash">inferred</span>{:else if o.requestable}<span class="tag" title="Accepted from {o.pub}">declared, publisher {o.pub}</span>{:else}<span class="tag" title="Who accepted it is not visible to you">declared{o.pub ? `, owner ${o.pub}` : ''}</span>{/if}
