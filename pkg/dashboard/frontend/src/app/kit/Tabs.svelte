<script lang="ts">
  // tabs(): sections of one page as links; the current one carries aria-current. R13-20 (RC39): under 480 px the row would
  // wrap onto several lines (Settings at 390), and nothing may scroll sideways, so it collapses into one native picker of
  // the same sections, which opens each section's own address.
  let { items, cur }: { items: [label: string, href: string, count: string | number | null | undefined, key: string, fact?: string][]; cur: string } = $props();
  const go = (e: Event) => { const h = (e.currentTarget as HTMLSelectElement).value; if (h) location.hash = h.replace(/^#/, ''); };
</script>

<nav class="tabs" aria-label="Sections of this page">{#each items as [l, h, c, k, f], i (i)}<a href={h} aria-current={k === cur ? 'page' : undefined}>{l}{#if c != null}{' '}<span class="c" data-fact={f} data-fact-value={f ? c : undefined}>{c}</span>{/if}</a>{/each}</nav>
<label class="tabs-pick"><span class="visually-hidden">Section of this page</span><select onchange={go}>{#each items as [l, h, c, k] (k)}<option value={h} selected={k === cur}>{l}{c != null ? ` (${c})` : ''}</option>{/each}</select></label>
