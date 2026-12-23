<script lang="ts">
  // crumb(): Section > object > tab. A trail that starts at a section of the sidebar (Delivery, Offerings, Build, …)
  // starts there; any other starts at the section the sidebar marks for this page (navKey, cold test minor 3), Home for
  // services, teams and people. A part without a link is the current page. Every link carries the scope and Home's
  // grouping (kit/scope.ts scoped, flow audit B2), so the way back is the page the reader left.
  import { navKey, pathOf, nav, SECTION_LABEL } from '../ui.svelte.ts';
  import { scoped } from './scope.ts';
  import BuildLevel, { levelOfRoute, type LevelKind } from './BuildLevel.svelte';
  const SECTIONS = new Set(Object.values(SECTION_LABEL));
  // level: a Build screen's level of abstraction (BuildLevel), drawn at the end of the trail's row. RC26 (audit r3 W22): the
  // one route map (levelOfRoute) decides it for every address it knows; level is only the fallback of an address it does not
  let { parts, level }: { parts: [label: string, href?: string][]; level?: number | 'platform' | LevelKind } = $props();
  const lv = $derived(((r) => (r === undefined ? level : r ?? undefined))(levelOfRoute(nav.hash)));
  const sec = $derived((void nav.hash, navKey(pathOf())));
  const root = $derived(SECTIONS.has(parts[0]?.[0] ?? '') ? null : [SECTION_LABEL[sec] ?? 'Home', sec in SECTION_LABEL && sec !== 'home' ? `#/${sec}` : '#/'] as const);
</script>

<nav class="crumb" aria-label="Breadcrumbs">{#if root}<a href={scoped(root[1])}>{root[0]}</a>{/if}{#each parts as [l, h], i (i)}{#if root || i > 0}<span aria-hidden="true">›</span>{/if}{#if h}<a href={scoped(h)}>{l}</a>{:else}<span aria-current="page">{l}</span>{/if}{/each}{#if lv !== undefined}<BuildLevel n={lv} />{/if}</nav>
