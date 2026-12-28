<script lang="ts">
  // pubChip(): how an offering reached the catalog. An inferred one is marked and never requestable; a declared one names
  // its owner team and, apart, who signed it (#600 M15l D14: one owner word for every kind, the signer as signed by).
  import { sameTeam } from '../../../lib/team.ts';
  import { type Off, fromStarter, STARTER_LABEL } from '../../data/flows/reads.ts';
  import { andList } from '../../kit/kit.ts';
  import { PUB_WORD, claimWords } from '../../kit/vocab.ts';
  let { o }: { o: Off } = $props();
  // a CI workflow identity reads as its repository and workflow, never the whole URL; the title keeps it
  const who = $derived(o.pub.replace(/^https:\/\/github\.com\/([^/]+\/[^/]+)\/\.github\/workflows\/([^@]+).*$/, 'the CI of $1'));
  // the signer is the publisher the consumable read names; without it (or when it is the owner) only the owner shows
  // two claimants stay short in the chip (the owner line names both); the tooltip names them
  const owner = $derived(o.owners?.length ? claimWords(o.owners.length) : o.owner ? `owner ${o.owner}` : '');
  const claim = $derived(o.owners?.length ? `Claimed by teams ${andList(o.owners)}. ` : '');
  // one the platform imported from the starter catalog names the catalog as its publisher (13b-2)
  const signer = $derived(fromStarter(o) ? `the ${STARTER_LABEL}` : o.requestable && o.pub && !sameTeam(o.pub, o.owner) ? who : '');
</script>

{#if o.prov === 'inferred'}<span class="tag dash">inferred</span>{:else}{@const t = signer ? `${PUB_WORD}${owner ? `, ${owner}` : ''} · signed by ${signer}` : `${PUB_WORD}${owner ? `, ${owner}` : o.pub ? `, owner ${o.pub}` : ''}`}<span class="tag" title="{claim}{signer ? `Signed by ${o.pub}` : 'Who signed it is not visible to you'}. {t}"><span class="tag-t">{t}</span></span>{/if}
