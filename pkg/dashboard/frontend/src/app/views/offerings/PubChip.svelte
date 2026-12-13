<script lang="ts">
  // pubChip(): how an offering reached the catalog. An inferred one is marked and never requestable; a declared one names
  // its owner team and, apart, who signed it (#600 M15l D14: one owner word for every kind, the signer as signed by).
  import type { Off } from '../../data/api/offerings.ts';
  import { andList } from '../../kit/kit.ts';
  import { fromStarter, STARTER_LABEL } from '../../data/api/arrives.ts';
  let { o }: { o: Off } = $props();
  // a CI workflow identity reads as its repository and workflow, never the whole URL; the title keeps it
  const who = $derived(o.pub.replace(/^https:\/\/github\.com\/([^/]+\/[^/]+)\/\.github\/workflows\/([^@]+).*$/, '$1 ($2)'));
  // the signer is the publisher the consumable read names; without it (or when it is the owner) only the owner shows
  const owner = $derived(o.owners?.length ? `owners ${andList(o.owners)}` : o.owner ? `owner ${o.owner}` : '');
  // one the platform imported from the starter catalog names the catalog as its publisher (13b-2)
  const signer = $derived(fromStarter(o) ? `the ${STARTER_LABEL}` : o.requestable && o.pub && o.pub !== o.owner ? who : '');
</script>

{#if o.prov === 'inferred'}<span class="tag dash">inferred</span>{:else if signer}<span class="tag" title="Signed by {o.pub}">declared{owner ? `, ${owner}` : ''} · signed by {signer}</span>{:else}<span class="tag" title="Who signed it is not visible to you">declared{owner ? `, ${owner}` : o.pub ? `, owner ${o.pub}` : ''}</span>{/if}
