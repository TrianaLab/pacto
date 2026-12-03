<script>
  // CompareView (#600 P21, ?compare=A..B): "What changed from A to B?" over any two
  // revisions of one service. Each category is a card of its changes, each change with
  // the revision that introduced it (a change made and undone between them is no
  // change; one whose origin no compared step shows says unknown). The full table sits
  // behind Search / table view.
  import { api } from '../../lib/api.ts';
  import { compareSections, compareSummary, CHANGE_GLYPH, IMPACT } from '../../lib/history.ts';
  import { fleetEntityUrl } from '../../lib/router.ts';
  import { formatCount, countOf } from '../../lib/format.ts';
  import TableToggle from '../TableToggle.svelte';
  import DiffChangesTable from '../../DiffChangesTable.svelte';

  /** @type {{ service: string, a: string, b: string, onclose: () => void }} */
  let { service, a, b, onclose } = $props();

  /** @type {import('../../lib/api.ts').RevisionCompare | null} */
  let answer = $state(null);
  let error = $state('');
  $effect(() => {
    const ask = `${service}|${a}|${b}`;
    answer = null;
    error = '';
    Promise.resolve().then(() => api.fleetCompare({ service, a, b })).then((c) => { if (ask === `${service}|${a}|${b}`) answer = c; },
      (e) => { if (ask === `${service}|${a}|${b}`) error = e?.message || String(e); });
  });
  const model = $derived(answer ? compareSections(answer) : null);
  const name = (r) => r?.version || r?.key || '';
  const CAP = 12;
  const rows = $derived((answer?.changes ?? []).map((c) => ({ ...c, oldValue: c.from, newValue: c.to })));
</script>

<section class="cv" data-landmark="changed-from" aria-labelledby="cv-h" data-testid="compare-view">
  <div class="cv-head">
    <h2 id="cv-h" class="t-section-title">What changed from <bdi>{answer ? name(answer.a) : a}</bdi> to <bdi>{answer ? name(answer.b) : b}</bdi>?</h2>
    <button type="button" class="btn btn-sm" onclick={onclose} data-testid="compare-close">Close compare</button>
  </div>
  {#if error}
    <p class="cv-err" role="alert" data-testid="compare-error"><span aria-hidden="true">✕</span> Pacto could not compare them: {error}</p>
  {:else if !answer}
    <p class="t-meta" aria-busy="true">Comparing…</p>
  {:else}
    <p class="t-body-2 cv-sum" data-testid="compare-summary">{compareSummary(answer)} Each change names the revision that introduced it.</p>
    {#if answer.completeness === 'partial'}<p class="t-meta" data-testid="compare-partial">Partial: {answer.completenessReason || 'some revisions between them could not be read'}. A change missing here is unknown.</p>{/if}
    {#if model.sections.length}
      <ul class="cv-grid">
        {#each model.sections as s (s.id)}
          <li class="cv-cat" data-testid="compare-category" data-category={s.id}>
            <h3 class="t-subsection-title">{s.label} <span class="t-meta">{formatCount(s.changes.length)}</span></h3>
            <ul class="cv-changes">
              {#each s.changes.slice(0, CAP) as c, i (`${c.path}:${c.type}:${i}`)}
                {@const imp = IMPACT[c.classification] ?? IMPACT.NON_BREAKING}
                <li class="cv-change" data-testid="compare-change">
                  <span class="cv-path"><span aria-hidden="true">{CHANGE_GLYPH[c.type] ?? '~'}</span> {c.type} <bdi>{c.path}</bdi></span>
                  {#if c.from || c.to}<span class="t-meta cv-val" title={`${c.from ?? ''} → ${c.to ?? ''}`}><bdi>{c.from || '—'}</bdi> → <bdi>{c.to || '—'}</bdi></span>{/if}
                  <span class="cv-imp t-{imp.tone}"><span aria-hidden="true">{imp.glyph}</span> {imp.word}</span>
                  {#if c.introducedBy}
                    <a href={fleetEntityUrl('revision', c.introducedBy.key)} data-testid="compare-introduced">introduced in {name(c.introducedBy)}</a>
                  {:else}
                    <span class="t-meta" data-testid="compare-introduced-unknown">introduced by an unread revision: unknown</span>
                  {/if}
                </li>
              {/each}
            </ul>
            {#if s.changes.length > CAP}<p class="t-meta">and {countOf(s.changes.length - CAP, 'more change')} in Search / table view below.</p>{/if}
          </li>
        {/each}
      </ul>
    {:else}
      <p class="t-meta" data-testid="compare-none">No change from <bdi>{name(answer.a)}</bdi> to <bdi>{name(answer.b)}</bdi>.</p>
    {/if}
    {#if model.none.length && model.sections.length}<p class="t-meta">No change in {model.none.join(', ')}.</p>{/if}
    <TableToggle count={rows.length} testid="compare-table-toggle">
      <DiffChangesTable changes={rows} />
    </TableToggle>
  {/if}
</section>

<style>
  .cv { display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-md); min-inline-size: 0; }
  .cv-head { display: flex; flex-wrap: wrap; gap: var(--sp-2); align-items: baseline; justify-content: space-between; }
  .cv-head h2 { margin: 0; overflow-wrap: anywhere; min-inline-size: 0; }
  .cv-sum, .cv-err { margin: 0; }
  .cv-err { color: var(--c-err); overflow-wrap: anywhere; }
  .cv-grid { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 18rem), 1fr)); gap: var(--sp-3); }
  .cv-cat { min-inline-size: 0; }
  .cv-cat h3 { margin: 0 0 var(--sp-1); }
  .cv-changes { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .cv-change { display: flex; flex-direction: column; gap: 2px; padding: var(--sp-2); border: 1px solid var(--c-border); border-radius: var(--radius-sm); font-size: var(--text-sm); min-inline-size: 0; }
  .cv-path { font-family: var(--font-mono, monospace); overflow-wrap: anywhere; }
  .cv-val { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .t-err { color: var(--c-err); }
  .t-warn { color: var(--c-warn); }
  .t-ok { color: var(--c-ok); }
</style>
