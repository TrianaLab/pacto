<script lang="ts">
  // U28 (unified audit round 1), the one step-down gesture: a box of the builder and every level of an offering's How it
  // is built say, in plain words (cold test 17 C7: no level numbers), what this level changes, and offer "How is this
  // made?" one level down, in place, with what that level changes. The words come from BUILD_LEVELS alone, so every
  // screen says the same. n: the level shown; href: where one level down opens ('' when nothing below opens from here);
  // what: the thing shown (a box's offering, the offering, its interface or adapter); lead: what this screen sets, where
  // the level's own line would misname the thing shown (a block a service uses is not the service)
  import { BUILD_LEVELS } from './vocab.ts';
  let { n, href = '', what, lead = '' }: { n: number; href?: string; what: string; lead?: string } = $props();
  const here = $derived(BUILD_LEVELS[n - 1]), down = $derived(BUILD_LEVELS[n]);
</script>

<!-- R18-16: the sentences first, then the button, whose label says what it opens -->
<p class="cb-stepdown" data-cb-stepdown={n}><span class="more">{lead || `The ${here[0]}: ${here[1]}.`}</span>{#if down && href}{' '}<span class="more" id="cb-stepdown-{n}">One level down, the {down[0]}: {down[1]}.</span>{' '}<a class="btn sm" href={href} data-cb-stepdown-go={what} aria-describedby="cb-stepdown-{n}">Open the {down[0]}</a>{:else if down}{' '}<span class="more">Select a block {what} uses to see how it is made.</span>{:else}{' '}<span class="more">The deepest level.</span>{/if}</p>

<style>
  .cb-stepdown { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-1) var(--sp-2); margin: 0; }
</style>
