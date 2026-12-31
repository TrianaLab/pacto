<script lang="ts">
  // createMenu() and menuOpen()/menuClose(): one Create button whose menu is an overlay anchored under it, or above it
  // when there is more room above (fixed, so it shifts no layout; it scrolls inside when it is taller than the room), one item per door of Build (a service, the platform, the catalog: cold test 8 minor 16). The keyboard:
  // the first item takes focus, arrows and Home/End move, Escape closes and returns focus, Tab and a hash change close.
  import { tick } from 'svelte';
  // Create lists only what Build builds (flow audit C2), under the names Build's own pages use: its three doors, so
  // nothing here leaves Build (settings, agent access and data sources have their own pages)
  import { BUILD_DOORS, BUILD_LEVELS } from '../../kit/vocab.ts';
  import { DOOR_LINE } from '../../kit/doorLines.ts';
  import Act from '../../kit/Act.svelte';
  import { ownWant } from '../../kit/acting.ts';
  // audit r3 W03 (RC02): the one permission result (kit/acting may, through Act): a person who may not create reads why
  // and the ask beside a disabled Create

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
<Act action={ownWant('create', 'services and offerings')} class="btn{primary ? ' primary' : ''} create-btn" aria-haspopup="menu" aria-expanded={!!at} data-createm="1" whyId="createm-why" onclick={(e) => { btn = e.currentTarget as HTMLButtonElement; if (at) close(); else void open(); }}><span>Create</span><span class="chev" aria-hidden="true">▾</span></Act>
{#if at}{@const w = Math.min(352, vw() - 16)}{@const vh = document.documentElement.clientHeight}{@const up = vh - at.bottom < at.top}<div class="menu-pop create-l" role="menu" aria-label="Create" bind:this={pop} style:position="fixed" style:top={up ? null : `${at.bottom + 4}px`} style:bottom={up ? `${vh - at.top + 4}px` : null} style:max-block-size="{Math.max(160, (up ? at.top : vh - at.bottom) - 12)}px" style:overflow-y="auto" style:left="{Math.max(8, Math.min(at.right - w, vw() - 8 - w))}px" style:inline-size="{w}px">{#each BUILD_DOORS as d (d.id)}<a class="create-i" role="menuitem" tabindex="-1" href={d.h} data-create-door={d.id} onclick={() => close()}><b>{d.t}</b> <span class="more">{DOOR_LINE[d.id]}{#if d.lv && DOOR_LINE[d.id].endsWith(':')}<!-- V30: a door that ends on "Go as deep as you need:" lists the levels it opens, never a bare colon --> {BUILD_LEVELS.slice(d.lv[0] - 1, d.lv[1]).map(([n]) => n).join(', ')}.{/if}</span></a>{/each}</div>{/if}
