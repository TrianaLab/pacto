<script lang="ts">
  // The one "what happens next" line after a publish (data/attention.svelte.ts nextOf): its sentence and the link that
  // takes the step, the same on the service page and in Delivery as in the builder's publish result. here: the page it is
  // drawn on; a step that would only open that page again draws no link.
  import type { Next } from '../data/attention.svelte.ts';
  let { n, here = '' }: { n: Next; here?: string } = $props();
  // R8-36: a sentence and its action start with a capital, whichever surface worded them
  const cap = (t: string) => (t ? t[0].toUpperCase() + t.slice(1) : t);
</script>

<p class="more" data-next-step>{cap(n.text)}{#if n.href !== here}{' '}<a href={n.href} data-next-act>{cap(n.act)}</a>{/if}</p>
