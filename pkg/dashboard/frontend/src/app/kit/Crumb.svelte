<script lang="ts">
  // crumb(): Section > object > tab. A trail that starts at a section of the sidebar (Delivery, Offerings, Build, …)
  // starts there; any other starts at the section the sidebar marks for this page (navKey, cold test minor 3), Home for
  // services, teams and people. A part without a link is the current page. Every link carries the scope and Home's
  // grouping (kit/scope.ts scoped, flow audit B2), so the way back is the page the reader left.
  import { navKey, pathOf, nav, SECTION_LABEL } from '../ui.svelte.ts';
  import { parentHref, hrefFor, keptHref, selfHref } from '../router.ts';
  import { scoped } from './scope.ts';
  import BuildLevel, { levelOfRoute, type LevelKind } from './BuildLevel.svelte';
  const SECTIONS = new Set(Object.values(SECTION_LABEL));
  // level: a Build screen's level of abstraction (BuildLevel), drawn at the end of the trail's row. RC26 (audit r3 W22): the
  // one route map (levelOfRoute) decides it for every address it knows; level is only the fallback of an address it does not
  let { parts, level }: { parts: [label: string, href?: string][]; level?: number | 'platform' | LevelKind } = $props();
  const lv = $derived(((r) => (r === undefined ? level : r ?? undefined))(levelOfRoute(nav.hash)));
  const sec = $derived((void nav.hash, navKey(pathOf())));
  const root = $derived(SECTIONS.has(parts[0]?.[0] ?? '') ? null : [SECTION_LABEL[sec] ?? 'Home', sec in SECTION_LABEL && sec !== 'home' ? hrefFor(`/${sec}` as `/${string}`) : '#/'] as const);
  // R10-13 (RC52): every part opens its resolved parent (router.ts parentHref), never a back= that redirects to this page
  // R14-27 (RC52): it keeps the query the page was left with (router.ts keptHref), and a part that opens this very page is
  // text, never a link to where the reader already is
  const at = (h: string | undefined) => { void nav.hash; const p = h ? keptHref(parentHref(h)) : ''; return p && !selfHref(p) ? p : ''; };
</script>

<nav class="crumb" aria-label="Breadcrumbs">{#if root}{#if at(root[1])}<a href={scoped(at(root[1]))}>{root[0]}</a>{:else}<span>{root[0]}</span>{/if}{/if}{#each parts as [l, h], i (i)}{#if root || i > 0}<span aria-hidden="true">›</span>{/if}{#if at(h)}<a href={scoped(at(h))}>{l}</a>{:else if h}<span>{l}</span>{:else}<span aria-current="page">{l}</span>{/if}{/each}{#if lv !== undefined}<BuildLevel n={lv} />{/if}</nav>
