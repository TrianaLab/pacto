<script lang="ts" module>
  // RC26 (audit r3 W22), the one level record: every screen declares its level by what it shows, and the tag, the step
  // down and the tests read it from here. A golden path sits at the offering's level (what teams can start from) and is
  // named a golden path, never "the offering".
  export const LEVEL_OF = { service: [1, 'service'], offering: [2, 'offering'], 'golden-path': [2, 'golden path'], interface: [3, 'interface'], adapter: [4, 'adapter'], producer: [5, 'producer and scope'] } as const satisfies Record<string, readonly [number, string]>;
  export type LevelKind = keyof typeof LEVEL_OF;
</script>

<script lang="ts">
  // buildLevel(): the short tag every Build screen's breadcrumb ends with, naming its level of abstraction in plain words
  // (maintainer, 2026-12-17: building is choosing how deep to go). 'platform' is the plane, apart from the levels. Cold
  // test 17 C7: never a level number or "What is a level?"; what the level changes and what the one below would change
  // sit on the screen's step down (StepDown). The words come from BUILD_LEVELS and LEVEL_OF alone.
  import { BUILD_LEVELS } from './vocab.ts';

  let { n }: { n: number | 'platform' | LevelKind } = $props();
  const lv = $derived(typeof n === 'number' ? n : n === 'platform' ? 0 : LEVEL_OF[n][0]);
  const word = $derived(n === 'platform' ? 'platform' : typeof n === 'number' ? BUILD_LEVELS[n - 1]?.[0] ?? 'platform' : LEVEL_OF[n][1]);
</script>

<span class="bk-level more" data-bk-level={lv || 'platform'}>Here: <b>the {word}</b></span>
