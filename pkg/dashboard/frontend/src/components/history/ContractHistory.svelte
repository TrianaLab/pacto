<script>
  // ContractHistory (#600 P21): "How has this contract changed over time?" on the
  // contract page. One bounded read (GET /api/fleet/history) draws the whole history as
  // a strip, the anchors and one page of steps; filters, the window, the jump, the open
  // group and the compare live in the URL and re-read in place, so scroll and focus
  // stay where the reader is. Picking two revisions writes ?compare=A..B, which the
  // page answers above its figure.
  import { tick } from 'svelte';
  import { plainIds } from '../../lib/format.ts';
  import { api } from '../../lib/api.ts';
  import { hashParam, replaceHashParams } from '../../lib/hashQuery.svelte.ts';
  import { lastVisit } from '../../lib/lastVisit.ts';
  import { anchors, binsOf, spanOf, groupOf, flatSteps, orderPicks, parseCompare, runningSide, classOf } from '../../lib/history.ts';
  import { formatCount, countOf } from '../../lib/format.ts';
  import EntityLink from '../EntityLink.svelte';
  import TableToggle from '../TableToggle.svelte';
  import HistoryStrip from './HistoryStrip.svelte';
  import HistorySteps from './HistorySteps.svelte';
  import JumpTo from './JumpTo.svelte';

  /** @type {{ revision: any }} */
  let { revision: d } = $props();
  const P = 'ProductRevisionDetail';
  const service = $derived(d.service?.key ?? '');

  const breaking = $derived(hashParam('hbrk') === '1');
  const signer = $derived(hashParam('hsig'));
  const since = $derived(hashParam('hsince'));
  const until = $derived(hashParam('huntil'));
  const jump = $derived(hashParam('hjump'));
  const cursor = $derived(hashParam('hcur'));
  const open = $derived(hashParam('hopen'));
  const stepOffset = $derived(Number(hashParam('hso')) || 0);
  const compare = $derived(parseCompare(hashParam('compare')));

  /** @type {import('../../lib/api.ts').HistoryWindow | null} */
  let w = $state(null);
  let error = $state('');
  let jumpError = $state('');
  let seq = 0;
  $effect(() => {
    const q = { service, breaking: breaking || undefined, signer: signer || undefined, since: since || undefined, until: until || undefined,
      jump: jump || undefined, cursor: cursor || undefined, lastVisit: lastVisit || undefined };
    const n = ++seq;
    if (!service) return;
    error = '';
    jumpError = '';
    Promise.resolve().then(() => api.fleetHistory(q)).then(async (h) => {
      if (n !== seq) return;
      const t0 = performance.now();
      w = h;
      await tick();
      requestAnimationFrame(() => {
        const ms = Math.round(performance.now() - t0);
        try { performance.measure('history:strip', { start: t0, end: performance.now() }); } catch { /* an old engine */ }
        console.info(`history strip drawn in ${ms} ms after its read`);
      });
    }, (e) => {
      if (n !== seq) return;
      // A jump that finds nothing keeps the window it came from and says so.
      if (jump && w) jumpError = `No revision matches “${jump}”: ${e?.message || e}`;
      else error = e?.message || String(e);
    });
  });

  const set = (patch) => replaceHashParams(patch);
  const refilter = (patch) => set({ hcur: null, hjump: null, hso: null, ...patch });
  const brush = $derived(w ? binsOf(w, since, until) : null);
  function onbrush(b) {
    if (!b) return refilter({ hsince: null, huntil: null });
    const s = spanOf(w, b[0], b[1]);
    refilter({ hsince: s.since, huntil: s.until });
  }
  const openGroup = $derived(open || groupOf(w, w?.jumped?.key ?? ''));
  const dateOf = (t) => (t ? t.slice(0, 10) : '');

  // A and B: from the URL's compare, the step cards or the two fields.
  let picks = $state({ a: '', b: '' });
  $effect(() => { picks = { a: compare?.a ?? '', b: compare?.b ?? '' }; });
  function pick(name, side) {
    if (side) picks = { ...picks, [side]: name };
    else if (!picks.a || (picks.a && picks.b)) picks = { a: name, b: '' };
    else picks = { ...picks, b: name };
    if (picks.a && picks.b && picks.a !== picks.b) {
      const [a, b] = orderPicks(w, picks.a, picks.b);
      set({ compare: `${a}..${b}` });
    }
  }
  function compareNow(e) {
    e.preventDefault();
    if (picks.a.trim() && picks.b.trim()) set({ compare: `${picks.a.trim()}..${picks.b.trim()}` });
  }
  const prod = $derived(runningSide(w));
  const steps = $derived(flatSteps(w));
</script>

<section class="ch" data-landmark="version-history" id="sec-history" data-toc="History" aria-labelledby="ch-h" data-testid="contract-history">
  <h2 id="ch-h" class="t-section-title">How has this contract changed over time?</h2>
  <p class="ch-pos t-meta" data-field="{P}:position {P}:revisions" data-testid="history-position">
    {#if d.position}Revision {formatCount(d.position)} of {formatCount(d.revisions ?? 0)}, newest first.{:else}{countOf(d.revisions ?? 0, 'revision')} of this service.{/if}
    {#if d.previous}<span class="ch-adj" data-field-ref="{P}:previous">Previous: <EntityLink ref={d.previous} showStatus={false} showKind={false} /></span>{/if}
    {#if d.next}<span class="ch-adj" data-field-ref="{P}:next">Next: <EntityLink ref={d.next} showStatus={false} showKind={false} /></span>{/if}
  </p>

  {#if error}
    <p class="ch-err" role="alert" data-testid="history-error"><span aria-hidden="true">✕</span> The history could not be read: {error}</p>
  {:else if !w}
    {#if service}<p class="t-meta" aria-busy="true">Reading the history…</p>{/if}
  {:else}
    <HistoryStrip window={w} {brush} {onbrush} />
    <JumpTo anchors={anchors(w)} value={jump} onjump={(q) => set({ hjump: q, hcur: null, hopen: null, hso: null })} />
    {#if jumpError}<p class="ch-err" role="alert" data-testid="history-jump-error">{jumpError}</p>{/if}
    <div class="ch-filters" role="group" aria-label="Filter the steps">
      <label class="ch-f"><input type="checkbox" checked={breaking} onchange={(e) => refilter({ hbrk: e.currentTarget.checked ? '1' : null })} data-testid="history-breaking" /> Only breaking and unknown</label>
      <label class="ch-f">Signed by <input class="input ch-in" type="text" value={signer} placeholder="anyone" onchange={(e) => refilter({ hsig: e.currentTarget.value.trim() || null })} data-testid="history-signer" /></label>
      <label class="ch-f">From <input class="input ch-in" type="date" value={dateOf(since)} onchange={(e) => refilter({ hsince: e.currentTarget.value ? `${e.currentTarget.value}T00:00:00Z` : null })} data-testid="history-since" /></label>
      <label class="ch-f">to <input class="input ch-in" type="date" value={dateOf(until)} onchange={(e) => refilter({ huntil: e.currentTarget.value ? `${e.currentTarget.value}T23:59:59Z` : null })} data-testid="history-until" /></label>
      <span class="t-meta" data-testid="history-matching">{formatCount(w.matching)} of {countOf(w.revisions, 'revision')}</span>
    </div>
    {#if w.completeness === 'partial'}<p class="t-meta" data-testid="history-partial">Partial: {w.completenessReason || 'some revisions could not be read'}. A revision missing here is unknown.</p>{/if}
    <HistorySteps window={w} open={openGroup} offset={stepOffset} {picks} onopen={(l) => set({ hopen: l || null, hso: null })} onoffset={(n) => set({ hso: n || null })} onpick={pick} />
    {#if cursor || w.nextCursor}
      <div class="ch-page">
        <button type="button" class="btn btn-sm" disabled={!cursor} onclick={() => set({ hcur: null, hjump: null, hopen: null, hso: null })}>Newest</button>
        <button type="button" class="btn btn-sm" disabled={!w.nextCursor} onclick={() => set({ hcur: w.nextCursor, hjump: null, hopen: null, hso: null })} data-testid="history-older">Older revisions</button>
      </div>
    {/if}
    <TableToggle count={steps.length} testid="history-table-toggle">
      <table class="kv-table">
        <caption>Revisions on this page</caption>
        <thead><tr><th scope="col" class="ch-n">Version and read</th><th scope="col">Class</th><th scope="col">Digest and signers</th></tr></thead>
        <tbody>{#each steps as s (s.key)}<tr><td class="ch-n"><bdi>{s.version || plainIds(s.key)}{#if s.folded} – {s.through?.version}{/if}</bdi>{#if s.at}<br />{dateOf(s.at)}{/if}</td><td>{classOf(s.class).word}{#if s.folded} ({formatCount(s.folded)}){/if}</td><td class="ch-w"><bdi title={s.digest}>{plainIds(s.digest)}</bdi>{#if s.signers?.length}<br /><bdi>{s.signers.join(', ')}</bdi>{/if}</td></tr>{/each}</tbody>
      </table>
    </TableToggle>
  {/if}

  {#if service}
    <form class="ch-compare" data-landmark="compare" onsubmit={compareNow} data-testid="history-compare-form">
      <h2 class="t-subsection-title">Compare two revisions</h2>
      <p class="t-meta">Pick A and B with the A/B buttons, Shift+click or Shift+arrows, or name them: a version, a digest, latest, first, last-breaking or running:&lt;environment&gt;.</p>
      <div class="ch-ab">
        <label class="ch-f">A <input class="input ch-in" type="text" bind:value={picks.a} data-testid="history-compare-a" /></label>
        <label class="ch-f">B <input class="input ch-in" type="text" bind:value={picks.b} data-testid="history-compare-b" /></label>
        <button type="submit" class="btn btn-sm btn-primary" disabled={!picks.a.trim() || !picks.b.trim()}>Compare</button>
        <button type="button" class="btn btn-sm" disabled={!prod.spec} title={prod.spec ? `Compare what ${prod.environment} runs with the latest revision` : 'No target this view holds runs a revision of this service'}
          onclick={() => set({ compare: `${prod.spec}..latest` })} data-testid="history-prod-vs-latest">Running in production vs latest</button>
      </div>
    </form>
  {/if}
</section>

<style>
  .ch { display: flex; flex-direction: column; gap: var(--sp-3); min-inline-size: 0; }
  .ch h2 { margin: 0; }
  .ch-pos { margin: 0; display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); align-items: center; }
  .ch-adj { display: inline-flex; gap: var(--sp-2); align-items: center; min-inline-size: 0; }
  .ch-err { margin: 0; color: var(--c-err); overflow-wrap: anywhere; }
  .ch-filters, .ch-ab, .ch-page { display: flex; flex-wrap: wrap; gap: var(--sp-2) var(--sp-3); align-items: center; }
  .ch-f { display: inline-flex; gap: var(--sp-1); align-items: center; font-size: var(--text-sm); color: var(--c-text-2); min-inline-size: 0; }
  .ch-in { min-inline-size: 0; max-inline-size: 14rem; }
  /* The columns share the width as their words ask: the digest is short, a long
     version or signer wraps. */
  .ch-n, .ch-w { overflow-wrap: anywhere; }
  .ch-compare { display: flex; flex-direction: column; gap: var(--sp-2); }
  .ch-compare h2, .ch-compare p { margin: 0; }
</style>
