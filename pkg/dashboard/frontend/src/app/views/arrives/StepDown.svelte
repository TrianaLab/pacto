<script lang="ts">
  // U28 (unified audit round 1), the one step-down gesture: every box of the builder names its level and offers "How is
  // this made?" in place, one level down (the offering's How it is built, with a breadcrumb back here), saying what that
  // level changes. The words come from BUILD_LEVELS alone, so every screen says the same.
  import { BUILD_LEVELS } from '../../kit/vocab.ts';
  // n: the box's level; href: where one level down opens ('' when nothing below can be opened from here); what: the box
  let { n, href = '', what }: { n: number; href?: string; what: string } = $props();
  const here = $derived(BUILD_LEVELS[n - 1]), down = $derived(BUILD_LEVELS[n]);
</script>

<p class="more cb-stepdown" data-cb-stepdown={n}><b>Level {n}: {here[0]}.</b>{#if down && href}{' '}<a href={href} data-cb-stepdown-go={what}>How is {what} made?</a> One level down, the {down[0]}: {down[1]}.{:else if down}{' '}Select a block {what} uses to see how it is made.{/if}</p>
