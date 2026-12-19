<script lang="ts">
  // crumb(): Section > object > tab. A trail that starts at a section of the sidebar (Delivery, Offerings, Build, …)
  // starts there; any other starts at the section the sidebar marks for this page (navKey, cold test minor 3), Home for
  // services, teams and people. A part without a link is the current page.
  import { navKey, pathOf, nav, SECTION_LABEL } from '../ui.svelte.ts';
  import BuildLevel from './BuildLevel.svelte';
  const SECTIONS = new Set(Object.values(SECTION_LABEL));
  // level: a Build screen's level of abstraction (BuildLevel), drawn at the end of the trail's row
  let { parts, level }: { parts: [label: string, href?: string][]; level?: number | 'platform' } = $props();
  const sec = $derived((void nav.hash, navKey(pathOf())));
  const root = $derived(SECTIONS.has(parts[0]?.[0] ?? '') ? null : [SECTION_LABEL[sec] ?? 'Home', sec in SECTION_LABEL && sec !== 'home' ? `#/${sec}` : '#/'] as const);
</script>

<nav class="crumb" aria-label="Breadcrumbs">{#if root}<a href={root[1]}>{root[0]}</a>{/if}{#each parts as [l, h], i (i)}{#if root || i > 0}<span aria-hidden="true">›</span>{/if}{#if h}<a href={h}>{l}</a>{:else}<span aria-current="page">{l}</span>{/if}{/each}{#if level !== undefined}<BuildLevel n={level} />{/if}</nav>
