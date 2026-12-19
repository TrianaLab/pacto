<script lang="ts">
  // buildLevel(): the one line every Build screen opens with, naming its level of abstraction and what the next one down
  // would let you change (maintainer, 2026-12-17: building is choosing how deep to go). 'platform' is the plane, apart
  // from the levels. A screen passes its level to its Crumb, which draws this on the breadcrumb's row, so it takes no
  // height of its own; the words come from BUILD_LEVELS alone.
  import { BUILD_LEVELS } from './vocab.ts';

  let { n }: { n: number | 'platform' } = $props();
  const here = $derived(typeof n === 'number' ? BUILD_LEVELS[n - 1] : null);
  const down = $derived(typeof n === 'number' ? BUILD_LEVELS[n] : null);
</script>

<span class="bk-level" data-bk-level={n}>{#if here}<b>Level {n} of {BUILD_LEVELS.length}: {here[0]}</b>, {here[1]}.{#if down} One level down, the {down[0]}: {down[1]}.{:else} The deepest level.{/if}{:else}<b>The platform</b>, where and under which rules every level runs.{/if}</span>
