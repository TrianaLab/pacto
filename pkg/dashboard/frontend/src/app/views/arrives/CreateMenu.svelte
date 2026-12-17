<script lang="ts">
  // createMenu() and menuOpen()/menuClose(): one Create button whose menu is an overlay anchored under it, or above it
  // when there is more room above (fixed, so it shifts no layout; it scrolls inside when it is taller than the room), one item per thing Build builds. The keyboard:
  // the first item takes focus, arrows and Home/End move, Escape closes and returns focus, Tab and a hash change close.
  import { tick } from 'svelte';
  import { CF_GOALS, cfGoalHref } from '../../data/api/arrives.ts';
  // Create lists only what Build builds, under the names Build's own pages use (flow audit C2): agent access is Settings',
  // a data source and a producer Data sources', so none of them leaves Build from here
  const BUILDS: Record<string, string> = { service: 'Build a service', offer: 'Offer something to teams', 'golden-path': 'Add a golden path', environment: 'Add an environment', ladder: 'Add a ladder', gate: 'Add a gate', interface: 'Add an interface', adapter: 'Add an adapter', catalog: 'Import a catalog' };
  const GOALS = CF_GOALS.filter(([k]) => k in BUILDS).map(([k, , w]) => [k, BUILDS[k], w] as const);

  let { primary = true }: { primary?: boolean } = $props();
  let btn = $state<HTMLButtonElement>();
  let pop = $state<HTMLDivElement>();
  let at = $state<DOMRect | null>(null);
  const vw = () => document.documentElement.clientWidth;
  const items = () => [...(pop?.querySelectorAll<HTMLElement>('[role=menuitem]') ?? [])];
  async function open() { at = btn!.getBoundingClientRect(); await tick(); items()[0]?.focus(); }
  function close(refocus = false) { if (!at) return; at = null; if (refocus) btn?.focus(); }
  function key(e: KeyboardEvent) {
    if (!at) return;
    const I = items(); const i = I.indexOf(document.activeElement as HTMLElement);
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(true); }
    else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); I[(i + (e.key === 'ArrowDown' ? 1 : I.length - 1)) % I.length]?.focus(); }
    else if (e.key === 'Home' || e.key === 'End') { e.preventDefault(); I[e.key === 'Home' ? 0 : I.length - 1]?.focus(); }
    else if (e.key === 'Tab') close();
  }
</script>

<svelte:window onclick={(e) => { if (at && !(e.target as Element).closest?.('.menu-pop') && !btn?.contains(e.target as Node)) close(); }} onkeydowncapture={key} onhashchange={() => close()} onscrollcapture={() => { if (at && btn) at = btn.getBoundingClientRect(); }} />
<button type="button" class="btn{primary ? ' primary' : ''} create-btn" aria-haspopup="menu" aria-expanded={!!at} data-createm="1" bind:this={btn} onclick={() => (at ? close() : void open())}><span>Create</span><span class="chev" aria-hidden="true">▾</span></button>
{#if at}{@const w = Math.min(352, vw() - 16)}{@const vh = document.documentElement.clientHeight}{@const up = vh - at.bottom < at.top}<div class="menu-pop create-l" role="menu" aria-label="Create" bind:this={pop} style:position="fixed" style:top={up ? null : `${at.bottom + 4}px`} style:bottom={up ? `${vh - at.top + 4}px` : null} style:max-block-size="{Math.max(160, (up ? at.top : vh - at.bottom) - 12)}px" style:overflow-y="auto" style:left="{Math.max(8, Math.min(at.right - w, vw() - 8 - w))}px" style:inline-size="{w}px">{#each GOALS as [k, l, w2] (k)}<a class="create-i" role="menuitem" tabindex="-1" href={cfGoalHref(k)} onclick={() => close()}><b>{l}</b> <span class="more">{w2}</span></a>{/each}</div>{/if}
