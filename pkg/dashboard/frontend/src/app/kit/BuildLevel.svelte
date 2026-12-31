<script lang="ts" module>
  // RC26 (audit r3 W22), the one level record: every screen declares its level by what it shows, and the tag, the step
  // down and the tests read it from here. A golden path sits at the offering's level (what teams can start from) and is
  // named a golden path, never "the offering".
  export const LEVEL_OF = { service: [1, 'service'], offering: [2, 'offering'], 'golden-path': [2, 'golden path'], interface: [3, 'interface'], adapter: [4, 'adapter'], producer: [5, 'producer and scope'] } as const satisfies Record<string, readonly [number, string]>;
  export type LevelKind = keyof typeof LEVEL_OF;
  // RC26 (audit r3 W22, B4), the route map: the level every screen shows, read from its address alone, so the trail of
  // every page (Crumb) names it the same way and no view passes its own. null: a screen at no level (Build's home lists
  // the doors, the registry and Advanced list every level); 'platform': the plane apart from the levels. A Build address
  // this map does not know fails levels.test.ts.
  export type RouteLevel = LevelKind | 'platform' | null;
  const GOAL_LEVEL: Record<string, RouteLevel> = { service: 'service', offer: 'offering', 'golden-path': 'golden-path', interface: 'interface', adapter: 'adapter', producer: 'producer', catalog: 'offering', environment: 'platform', ladder: 'platform', gate: 'platform', source: 'platform', cluster: 'platform', agent: 'platform' };
  export const ROUTE_LEVELS: [RegExp, (q: URLSearchParams) => RouteLevel | undefined][] = [
    [/^\/build\/?$/, () => null],
    [/^\/build\/(advanced|registry)\/?$/, () => null],
    [/^\/build\/service\/?$/, () => 'service'],
    [/^\/build\/path\/?$/, () => 'platform'],
    // R6-24: the catalog lists every offering, golden path and import, so it sits at no level; an import names its own
    [/^\/build\/catalog\/?$/, (q) => (q.get('import') === 'producer' ? 'producer' : q.get('import') === 'interface' ? 'interface' : q.get('import') === 'adapter' ? 'adapter' : null)],
    [/^\/build\/new\/?$/, (q) => GOAL_LEVEL[q.get('goal') ?? '']],
    // W3 P3 (#706 4.2): each level below the offering is its own screen, its address naming it
    [/^\/build\/offer\/[^/]+\/?$/, () => 'offering'],
    [/^\/build\/offer\/[^/]+\/interface\/?$/, () => 'interface'],
    [/^\/build\/offer\/[^/]+\/adapter(\/[^/]+)?\/?$/, () => 'adapter'],
    [/^\/build\/offer\/[^/]+\/producer\/?$/, () => 'producer'],
    [/^\/build\/golden-paths\/[^/]+\/?$/, () => 'golden-path'],
    [/^\/services\/[^/]+\/?$/, (q) => (q.get('edit') === '1' ? 'service' : undefined)],
    // R5-27: Your requests (#/offerings/requests) is a list of the person's requests, at no level, never 'the offering'
    [/^\/offerings\/requests\/?$/, () => undefined],
    [/^\/offerings\/[^/]+\/?$/, () => 'offering'],
    [/^\/golden-paths\/[^/]+\/?$/, () => 'golden-path'],
    [/^\/interfaces\/[^/]+\/?$/, () => 'interface'],
    [/^\/adapters\/[^/]+\/?$/, () => 'adapter'],
  ];
  // levelOfRoute: the level the address shows; undefined for a page outside the levels' map (a team, Delivery)
  export function levelOfRoute(hash: string): RouteLevel | undefined {
    const i = hash.indexOf('?'), path = (i < 0 ? hash : hash.slice(0, i)).replace(/^#/, '') || '/', q = new URLSearchParams(i < 0 ? '' : hash.slice(i + 1));
    for (const [re, f] of ROUTE_LEVELS) if (re.test(path)) return f(q);
    return undefined;
  }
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
