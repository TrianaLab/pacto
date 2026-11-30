<script lang="ts">
  // The one metro map (#600 amendments 26d, 26e, 26h): environments are stations that
  // appear once, each ladder is a line through them with its own colour and dash (the
  // dash is the cue that is not colour), and markers sit ON the line of their segment
  // (gateOnLine) and never on another marker (gateStacksDoNotOverlap, lib/metro.ts). The legend highlights one line and dims the rest. The
  // page owns the semantic zoom: a station's content is its snippet, so its name button
  // zooms. Columns follow the promotion order left to right, top to bottom when narrow.
  // ponytail: live mode only; Build's edit mode (P27a) adds its controls through the
  // same snippets once the block API is on this base. Deferred with it (P36e item 2):
  // the add-gate picker that disables a gate type already on the step (GateAlreadyOnStep).
  // No read serves a per-step gate list yet (a Stage's gates are one field per type, so a
  // duplicate cannot be written today); P37d serves the segment gates, P37e the picker.
  import type { Snippet } from 'svelte';
  import { metroColumns, metroTracks, metroMarkers, type Box, type MetroLine, type MetroStation, type MarkerAsk } from '../../lib/metro.ts';

  interface Marker extends MarkerAsk { text: string; label: string; href: string }
  interface Props {
    stations: MetroStation[];
    lines: MetroLine[];
    markers?: Marker[];
    label: string;
    station: Snippet<[string]>;
  }
  let { stations, lines, markers = [], label, station }: Props = $props();

  let host: HTMLDivElement | null = $state(null);
  let boxes: Record<string, Box> = $state.raw({});
  let size = $state.raw({ w: 0, h: 0 });
  let only = $state('');
  const cols = $derived(metroColumns(stations));
  const lineIndex = $derived(new Map(lines.map((l, i) => [l.id, i % 6])));
  const tracks = $derived(metroTracks(boxes, lines));
  // Each marker's drawn size, measured once it is on screen, so placement clears it whole.
  let sizes: Record<string, { w: number; h: number }> = $state.raw({});
  const marks = $derived(metroMarkers(tracks, markers, 24, Object.values(boxes), sizes));
  const markOf = (id: string) => markers.find((m) => m.id === id)!;

  function measure() {
    if (!host) return;
    const h = host.getBoundingClientRect();
    const next: Record<string, Box> = {};
    for (const el of host.querySelectorAll<HTMLElement>('[data-station]')) {
      const r = el.getBoundingClientRect();
      next[el.dataset.station!] = { x: r.left - h.left, y: r.top - h.top, w: r.width, h: r.height };
    }
    boxes = next;
    size = { w: h.width, h: h.height };
    measureMarks();
  }
  function measureMarks() {
    if (!host) return;
    const next: Record<string, { w: number; h: number }> = {};
    for (const el of host.querySelectorAll<HTMLElement>('[data-marker]')) next[el.dataset.marker!] = { w: el.offsetWidth, h: el.offsetHeight };
    // Equal sizes keep the object, so a live tick that changes nothing moves nothing (#600 P36d).
    const keys = Object.keys(next);
    if (keys.length !== Object.keys(sizes).length || keys.some((k) => sizes[k]?.w !== next[k].w || sizes[k]?.h !== next[k].h)) sizes = next;
  }
  // Markers drawn after the stations were measured (a live tick adds one) are measured once painted.
  $effect(() => { void marks; const id = requestAnimationFrame(measureMarks); return () => cancelAnimationFrame(id); });
  $effect(() => {
    void cols; void lines;
    if (!host) return;
    measure();
    const ro = new ResizeObserver(() => measure());
    ro.observe(host);
    for (const el of host.querySelectorAll('[data-station]')) ro.observe(el);
    return () => ro.disconnect();
  });
</script>

<div class="mm" data-testid="metro-map">
  {#if lines.length > 1 || lines.some((l) => l.inferred)}
    <ul class="mm-legend" aria-label="Ladders">
      {#each lines as l (l.id)}
        <li><button type="button" class="mm-lg" aria-pressed={only === l.id} onclick={() => { only = only === l.id ? '' : l.id; }}>
          <svg class="mm-sw" viewBox="0 0 28 8" aria-hidden="true"><line x1="0" y1="4" x2="28" y2="4" class="mm-t mm-l{lineIndex.get(l.id)}" class:mm-inf={l.inferred} /></svg>
          <bdi>{l.name}</bdi></button></li>
      {/each}
    </ul>
  {/if}
  <div class="mm-host" bind:this={host} role="group" aria-label={label}>
    <svg class="mm-lines" width={size.w} height={size.h} aria-hidden="true">
      {#each tracks as t (`${t.line}|${t.from}>${t.to}`)}
        <line x1={t.a[0]} y1={t.a[1]} x2={t.b[0]} y2={t.b[1]} class="mm-t mm-l{lineIndex.get(t.line)}"
          class:mm-inf={lines.find((l) => l.id === t.line)?.inferred} class:mm-dim={only && only !== t.line} data-track="{t.line}|{t.from}>{t.to}" />
      {/each}
    </svg>
    <div class="mm-cols">
      {#each cols as col, i (i)}
        <div class="mm-col">
          {#each col as id (id)}<div class="mm-st" data-station={id}>{@render station(id)}</div>{/each}
        </div>
      {/each}
    </div>
    {#each marks as m (m.id)}
      {@const k = markOf(m.id)}
      <a class="mm-mk" class:mm-dim={only && only !== k.line} href={k.href} style:left="{m.x}px" style:top="{m.y}px"
        aria-label={k.label} title={k.label} data-marker={m.id} data-line={k.line} data-edge="{k.from}>{k.to}">{k.text}</a>
    {/each}
  </div>
</div>

<style>
  .mm { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .mm-legend { display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); margin: 0; padding: 0; list-style: none; }
  .mm-lg { display: inline-flex; align-items: center; gap: var(--sp-1); min-block-size: var(--touch-min); padding: 0 var(--sp-1);
    border: 1px solid transparent; border-radius: var(--radius-sm); background: none; color: var(--c-text-2); font: inherit; font-size: var(--text-sm); cursor: pointer; }
  .mm-lg[aria-pressed='true'] { border-color: var(--c-accent-border); color: var(--c-text); }
  .mm-sw { inline-size: 28px; block-size: 8px; }
  .mm-host { position: relative; container-type: inline-size; min-inline-size: 0; }
  .mm-lines { position: absolute; inset: 0; pointer-events: none; overflow: visible; }
  .mm-t { stroke-width: 3; stroke-linecap: round; }
  .mm-l0 { stroke: var(--c-accent); }
  .mm-l1 { stroke: var(--chart-2); stroke-dasharray: 10 4; }
  .mm-l2 { stroke: var(--c-info); stroke-dasharray: 2 4; }
  .mm-l3 { stroke: var(--chart-1); stroke-dasharray: 12 3 2 3; }
  .mm-l4 { stroke: var(--c-text-2); stroke-dasharray: 6 6; }
  .mm-l5 { stroke: var(--c-neutral); stroke-dasharray: 1 3; }
  /* Inferred is muted and dashed, whatever line it is (UI density rule). */
  .mm-inf { stroke: var(--c-text-3); stroke-dasharray: 4 4; }
  .mm-dim { opacity: 0.25; }
  /* A column per step of the promotion order, as many as fit side by side; a longer order
     wraps to the next row in reading order and the lines follow it, so no station is ever
     squeezed below a readable width. Narrow, the steps stack and the lines run down. */
  .mm-cols { position: relative; display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 12rem), 1fr)); gap: var(--sp-8); align-items: center; }
  .mm-col { display: flex; flex-direction: column; gap: var(--sp-5); min-inline-size: 0; }
  @container (max-width: 40rem) {
    .mm-cols { grid-template-columns: minmax(0, 1fr); gap: var(--sp-8); }
    .mm-col { flex-direction: row; flex-wrap: wrap; justify-content: center; gap: var(--sp-3); }
    .mm-col > .mm-st { flex: 1 1 10rem; }
  }
  .mm-st { min-inline-size: 0; }
  .mm-mk {
    position: absolute; transform: translate(-50%, -50%); display: inline-flex; align-items: center; justify-content: center;
    min-inline-size: 24px; min-block-size: 24px; padding: 0 var(--sp-1); border: 1px solid var(--c-warn-border); border-radius: var(--radius-pill);
    background: var(--c-surface); color: var(--c-text); font-size: var(--text-xs); font-weight: var(--weight-semibold); text-decoration: none; white-space: nowrap;
  }
  .mm-mk:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; }
  @media (pointer: coarse) { .mm-mk, .mm-lg { min-block-size: 44px; min-inline-size: 44px; } }
</style>
