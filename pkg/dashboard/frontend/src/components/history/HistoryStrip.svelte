<script>
  // HistoryStrip (#600 P21): a whole contract history on one line. Density bars per
  // time bin, the first revision of each major as a labelled tick, every breaking ✕ and
  // held ▲, unknown "?" at most once per 12px, and the versions each environment runs
  // pinned below. Drag across it, or use the window control's arrows (Shift+arrows
  // resize), to narrow the steps below to a span of time. The drawing is one image
  // with its sentence; the window is its own control.
  import { stripModel, stripSummary, classOf } from '../../lib/history.ts';
  import HowToRead from '../HowToRead.svelte';

  /** @type {{ window: import('../../lib/api.ts').HistoryWindow, brush: [number, number] | null, onbrush: (b: [number, number] | null) => void }} */
  let { window: w, brush, onbrush } = $props();

  let width = $state(0);
  const m = $derived(stripModel(w, width));
  const summary = $derived(stripSummary(w));
  const n = $derived(m.bars.length);
  const KEY = [
    { label: 'Revisions read in that span (bar height)', glyph: '▮' },
    { label: 'First revision of a major', glyph: '|' },
    { label: 'Breaking', glyph: '✕', tone: 'err' },
    { label: 'Held: breaks what runs and nothing runs it', glyph: '▲', tone: 'warn' },
    { label: 'Unknown or potentially breaking, at most one per 12 px', glyph: '?' },
    { label: 'Running in an environment', glyph: '▴', tone: 'accent' },
  ];

  // A drag draws a draft window and sends it on release.
  let plot = $state();
  let draft = $state(/** @type {[number, number] | null} */ (null));
  const shown = $derived(draft ?? brush);
  const binAt = (x) => {
    const r = plot.getBoundingClientRect();
    return Math.min(n - 1, Math.max(0, Math.floor(((x - r.left) / Math.max(1, r.width)) * n)));
  };
  function down(e) {
    if (!n || e.button !== 0) return;
    const b = binAt(e.clientX);
    draft = [b, b];
    plot.setPointerCapture?.(e.pointerId);
  }
  function move(e) { if (draft) draft = [draft[0], binAt(e.clientX)]; }
  function up() {
    if (!draft) return;
    const [a, b] = draft;
    draft = null;
    onbrush(a <= b ? [a, b] : [b, a]);
  }
  // Arrows move the window a bin; Shift+arrows move its right edge; Escape clears it.
  function key(e) {
    if (!n) return;
    const [a, b] = brush ?? [Math.max(0, n - Math.ceil(n / 10)), n - 1];
    const d = e.key === 'ArrowLeft' ? -1 : e.key === 'ArrowRight' ? 1 : 0;
    if (e.key === 'Escape' || e.key === 'Delete') { if (brush) { e.preventDefault(); onbrush(null); } return; }
    if (!d) return;
    e.preventDefault();
    if (e.shiftKey) onbrush([a, Math.min(n - 1, Math.max(a, b + d))]);
    else if (a + d >= 0 && b + d < n) onbrush([a + d, b + d]);
    else onbrush([a, b]);
  }
  const pct = (x) => `${x}%`;
  // The drawing in pixels of its measured width (a fallback before layout).
  const W = $derived(width || 800);
  const H = 72;
  const LANE1 = 22, LANE2 = 34, BAR_Y = 62, BAR_H = 22, PIN_Y = 68;
  const px = (x) => (x / 100) * W;
  const valueText = $derived(shown ? `from ${w.bins?.[shown[0]]?.start?.slice(0, 10)} to ${w.bins?.[shown[1]]?.end?.slice(0, 10)}` : 'the whole history');
</script>

<div class="hs" data-testid="history-strip">
  {#if !n}
    <p class="t-meta hs-none" role="img" aria-label={summary} data-testid="history-strip-draw">No source says when it read these revisions, so the strip has nothing to place in time; the steps below list every one.</p>
  {:else}
  <div class="hs-plot" role="presentation" bind:this={plot} bind:clientWidth={width} onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={() => { draft = null; }}>
    <div class="hs-draw" role="img" aria-label={summary} data-testid="history-strip-draw">
      <div class="hs-ticks" aria-hidden="true">
        {#each m.ticks as t (t.key)}{#if t.label}<span class="hs-tick hs-{t.align}" style:left={pct(t.x)}>{t.label}</span>{/if}{/each}
      </div>
      <!-- Marks are shapes, never glyph text: breaking and held on the top lane, unknown
           on the second, so a ✕ and a ? at one time stay apart. -->
      <svg class="hs-svg" width={W} height={H} viewBox="0 0 {W} {H}" aria-hidden="true" focusable="false">
        {#each m.ticks as t (t.key)}<line class="hs-tl" x1={px(t.x)} x2={px(t.x)} y1="0" y2={BAR_Y} />{/each}
        {#each m.bars as b (b.i)}<rect class="hs-bar" class:hs-hot={b.breaking} x={px(b.x)} width={Math.max(1, px(b.w) - 1)} y={BAR_Y - Math.max(2, b.h * BAR_H)} height={Math.max(2, b.h * BAR_H)} />{/each}
        {#each m.marks as mk (mk.key)}
          {@const c = classOf(mk.cls)}
          <g class="hs-mk t-{c.tone}" transform="translate({px(mk.x)} {mk.cls === 'breaking' || mk.cls === 'held' ? LANE1 : LANE2})">
            <title>{`${mk.version} ${c.word}${mk.reason ? `: ${mk.reason}` : ''}`}</title>
            {#if mk.cls === 'breaking'}<path d="M-4 -4 L4 4 M4 -4 L-4 4" />{:else if mk.cls === 'held' || mk.cls === 'potential'}<path class="hs-fill" d="M0 -4.5 L4.5 3.5 L-4.5 3.5 Z" />{:else}<path d="M-2.6 -2.2 A2.6 2.6 0 1 1 0.6 0.4 Q0 0.8 0 2 M0 4.2 L0 4.6" />{/if}
          </g>
        {/each}
        {#each m.running as r (r.key + r.environment)}{#if !Number.isNaN(r.x)}<path class="hs-pin" d="M{px(r.x)} {PIN_Y - 4} l4 7 h-8 Z"><title>{`${r.environment || 'unnamed environment'} runs ${r.version}`}</title></path>{/if}{/each}
      </svg>
    </div>
    {#if shown}<span class="hs-brush" style:left={pct((shown[0] / n) * 100)} style:width={pct(((shown[1] - shown[0] + 1) / n) * 100)} aria-hidden="true"></span>{/if}
  </div>
  {/if}
  <div class="hs-under">
    {#if n}<div class="hs-window" tabindex="0" role="slider" aria-label="Window over the history" aria-valuemin={0} aria-valuemax={Math.max(0, n - 1)}
      aria-valuenow={shown?.[0] ?? 0} aria-valuetext={valueText} onkeydown={key} data-testid="history-window">
      {#if brush}Window {valueText}{:else}Whole history{/if} <span class="t-meta">· arrows move a window, Shift+arrows resize it</span>
    </div>{/if}
    {#if brush}<button type="button" class="btn btn-sm" onclick={() => onbrush(null)} data-testid="history-window-clear">Clear window</button>{/if}
    {#if m.running.length}
      <ul class="hs-running" aria-label="Running per environment" data-testid="history-running">
        {#each m.running as r (r.key + r.environment)}<li><bdi>{r.environment || 'unnamed environment'}</bdi> <b>{r.version || r.key}</b></li>{/each}
      </ul>
    {:else}
      <p class="t-meta hs-norun">No target this view holds runs a revision of this service.</p>
    {/if}
  </div>
  <HowToRead items={KEY} />
</div>

<style>
  .hs-running b { overflow-wrap: anywhere; }
  .hs { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .hs-plot { position: relative; touch-action: none; cursor: crosshair; user-select: none; padding-block-start: 1.1rem; }
  .hs-draw { position: relative; }
  .hs-ticks { position: absolute; inset-inline: 0; inset-block-start: -1.1rem; block-size: 1rem; }
  .hs-tick { position: absolute; transform: translateX(-50%); font-size: var(--text-xs); color: var(--c-text-2); white-space: nowrap; }
  .hs-tick.hs-start { transform: none; }
  .hs-tick.hs-end { transform: translateX(-100%); }
  .hs-svg { display: block; inline-size: 100%; overflow: visible; }
  .hs-tl { stroke: var(--c-text-3); stroke-width: 1; }
  .hs-bar { fill: var(--c-text-3); opacity: 0.55; }
  .hs-hot { opacity: 0.9; }
  .hs-mk path { fill: none; stroke: currentColor; stroke-width: 1.6; stroke-linecap: round; }
  .hs-mk path.hs-fill { fill: currentColor; stroke: none; }
  .hs-pin { fill: var(--c-accent); }
  .hs-brush { position: absolute; inset-block: 1.1rem 0; background: var(--c-accent-bg); opacity: 0.6; border: 1px solid var(--c-accent); border-radius: var(--radius-xs); pointer-events: none; }
  .hs-window { font-size: var(--text-sm); color: var(--c-text-2); padding: var(--sp-1) var(--sp-2); border: 1px solid var(--c-border); border-radius: var(--radius-sm); min-block-size: 1.5rem; overflow-wrap: anywhere; min-inline-size: 0; }
  .hs-under { display: flex; flex-wrap: wrap; gap: var(--sp-2) var(--sp-4); align-items: center; justify-content: space-between; }
  .hs-running { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); font-size: var(--text-sm); color: var(--c-text-2); }
  .hs-running li { overflow-wrap: anywhere; min-inline-size: 0; }
  .hs-norun, .hs-none { margin: 0; }
  .t-err { color: var(--c-err); }
  .t-warn { color: var(--c-warn); }
  .t-ok { color: var(--c-ok); }
  .t-unknown, .t-neutral { color: var(--c-text-2); }
</style>
