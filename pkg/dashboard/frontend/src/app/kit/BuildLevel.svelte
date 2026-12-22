<script lang="ts">
  // buildLevel(): the short tag every Build screen's breadcrumb ends with, naming its level of abstraction in plain words
  // (maintainer, 2026-12-17: building is choosing how deep to go). 'platform' is the plane, apart from the levels. Cold
  // test 17 C7: never a level number or "What is a level?"; what the level changes and what the one below would change
  // sit on the screen's step down (StepDown). The words come from BUILD_LEVELS alone.
  import { BUILD_LEVELS } from './vocab.ts';

  let { n }: { n: number | 'platform' } = $props();
  const here = $derived(typeof n === 'number' ? BUILD_LEVELS[n - 1] : null);
</script>

<span class="bk-level more" data-bk-level={n}>Here: <b>the {here ? here[0] : 'platform'}</b></span>
