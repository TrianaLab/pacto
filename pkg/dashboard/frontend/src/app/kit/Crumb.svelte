<script lang="ts">
  // crumb(): Section > object > tab. A trail that starts at a section of the sidebar (Delivery, Offerings, Build, …)
  // starts there; any other starts at Home, the section of services, teams and people. A part without a link is the
  // current page.
  const SECTIONS = new Set(['Delivery', 'Offerings', 'Build', 'Metrics', 'Data sources', 'Audit log', 'Settings']);
  let { parts }: { parts: [label: string, href?: string][] } = $props();
  const home = $derived(!SECTIONS.has(parts[0]?.[0] ?? ''));
</script>

<nav class="crumb" aria-label="Breadcrumbs">{#if home}<a href="#/">Home</a>{/if}{#each parts as [l, h], i (i)}{#if home || i > 0}<span aria-hidden="true">›</span>{/if}{#if h}<a href={h}>{l}</a>{:else}<span aria-current="page">{l}</span>{/if}{/each}</nav>
