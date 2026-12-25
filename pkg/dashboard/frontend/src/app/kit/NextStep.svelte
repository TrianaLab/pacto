<script lang="ts">
  // The one "what happens next" line after a publish (data/attention.svelte.ts nextOf): its sentence and the link that
  // takes the step, the same on the service page and in Delivery as in the builder's publish result. here: the page it is
  // drawn on; a step that would only open that page again draws no link.
  import type { Next } from '../data/attention.svelte.ts';
  let { n, here = '' }: { n: Next; here?: string } = $props();
</script>

<p class="more" data-next-step>{n.text}{#if n.href !== here}{' '}<a href={n.href} data-next-act>{n.act}</a>{/if}</p>
