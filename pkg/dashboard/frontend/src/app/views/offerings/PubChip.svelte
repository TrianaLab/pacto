<script lang="ts">
  // The mockup's pubChip(): how an offering reached the catalog. An inferred one is marked and never requestable; a
  // declared one names who accepted it, or its owner when the viewer cannot read its acceptance.
  import type { Off } from '../../data/api/offerings.ts';
  let { o }: { o: Off } = $props();
  // a CI workflow identity reads as its repository and workflow, never the whole URL; the title keeps it
  const who = $derived(o.pub.replace(/^https:\/\/github\.com\/([^/]+\/[^/]+)\/\.github\/workflows\/([^@]+).*$/, '$1 ($2)'));
</script>

{#if o.prov === 'inferred'}<span class="tag dash">inferred</span>{:else if o.requestable}<span class="tag" data-tour="offering-pub" title="Accepted from {o.pub}">declared, publisher {who}</span>{:else}<span class="tag" title="Who accepted it is not visible to you">declared{o.pub ? `, owner ${o.pub}` : ''}</span>{/if}
