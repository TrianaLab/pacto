<script>
  // The contract page's Readiness fold (#600 P19, audit G2): the score as a bar against
  // the minimum the contract declares, passing or below it in a glyph and a word, the
  // partial credit and when the assessment expires (days remaining, or ▲ expired); then
  // every claim, filtered by category and paged at fifty (rcf, rcp), grouped by category,
  // each with its status in a glyph and a word, the weight it earned of its weight, its
  // evidence and whether it is excluded; then the history the contract declares, newest
  // first. Probes are not readiness: they live in Observed runtime.
  import SegFilter from './SegFilter.svelte';
  import Pager from './Pager.svelte';
  import Copyable from './Copyable.svelte';
  import { readinessView, checkStatus } from '../lib/contractValues.ts';
  import { hashParam, hashHref } from '../lib/hashQuery.svelte.ts';
  import { urlInt } from '../lib/paging.ts';
  import { formatCount, countOf } from '../lib/format.ts';
  import { df } from '../lib/serviceCore.ts';

  let { readiness: r, history = [], historyTotal = 0 } = $props();
  const P = 'ProductRevisionDetail';
  const checks = $derived(r.checks?.items ?? []);
  const view = $derived(readinessView(checks, hashParam('rcf'), urlInt(hashParam('rcp'))));
  const newest = $derived([...history].reverse());
  const HEAD = 6;
  const isLink = (v) => /^https?:\/\//.test(v ?? '');
  const SCHEMA = ['readiness.minScore', 'readiness.expires', 'readiness.partialCredit', ...['id', 'type', 'category', 'status', 'evidence', 'weight', 'description'].map((f) => `readiness.claims[].${f}`)].join(' ');
  const API = df(P, ...['checks', 'daysRemaining', 'deferredCount', 'doneCount', 'earnedWeight', 'expired', 'expires', 'minScore', 'notDoneCount', 'partialCount', 'partialCredit', 'passing', 'score', 'totalWeight'].map((f) => `readiness.${f}`));
  const HIST = `readiness.history[].date readiness.history[].version readiness.history[].author readiness.history[].description ${df(P, 'readinessHistory', 'readinessHistory[].author', 'readinessHistory[].date', 'readinessHistory[].description', 'readinessHistory[].version', 'readinessHistoryTotal')}`;
</script>

<div class="cr" data-field="{SCHEMA} {API}">
  <div class="cr-bar">
    <div class="cr-meter" role="img" aria-label={`Score ${r.score} of 100, minimum ${r.minScore}`} style:--score="{Math.max(0, Math.min(100, r.score))}%" style:--min="{Math.max(0, Math.min(100, r.minScore))}%" data-passing={r.passing || undefined}>
      <span class="cr-fill"></span><span class="cr-min" title={`Minimum ${r.minScore}`}></span>
    </div>
    <p class="cr-line" data-testid="readiness-line">
      <span class="cr-verdict" data-state={r.passing ? 'ok' : 'err'}><span aria-hidden="true">{r.passing ? '✓' : '✕'} </span>{r.passing ? 'Passing' : 'Below the minimum'}</span>
      · score {r.score} of 100 · minimum {r.minScore}{#if r.totalWeight != null} · {r.earnedWeight ?? 0} of {r.totalWeight} weight earned{/if}{#if r.partialCredit != null} · partial credit {r.partialCredit}{/if}
      · {#if r.expired}<span class="cr-exp"><span aria-hidden="true">▲ </span>expired {r.expires}</span>{:else if r.expires}expires {r.expires}{#if r.daysRemaining != null} ({countOf(r.daysRemaining, 'day')} left){/if}{:else}no expiry declared{/if}
    </p>
    <p class="cr-note">{formatCount(r.doneCount)} done · {formatCount(r.partialCount)} partial · {formatCount(r.notDoneCount)} not done{r.deferredCount ? ` · ${formatCount(r.deferredCount)} deferred` : ''}</p>
  </div>

  {#if checks.length}
    <SegFilter key="rcf" label="Claims by category" options={view.categories} testid="readiness-category" />
    {#each view.groups as g (g.category)}
      <h3 class="cr-cat t-label"><bdi>{g.category}</bdi> <span class="t-meta">{formatCount(g.items.length)}</span></h3>
      <ul class="cr-claims">
        {#each g.items as c, ci (`${c.id}:${ci}`)}
          {@const s = checkStatus(c.status)}
          <li class="inset-card cr-claim" data-testid="readiness-claim">
            <span class="cr-st" data-state={s.tone}><span aria-hidden="true">{s.glyph} </span>{s.word}</span>
            <span class="cr-id"><bdi>{c.id}</bdi></span>
            {#if c.type}<span class="cr-note">{c.type}</span>{/if}
            {#if c.weight != null}<span class="cr-note">weight {c.earnedWeight ?? 0} of {c.weight}</span>{/if}
            {#if c.excluded}<span class="cr-note" data-testid="readiness-excluded">Excluded from the score</span>{/if}
            {#if c.evidence}<span class="cr-ev">{#if isLink(c.evidence)}<a href={c.evidence} target="_blank" rel="noopener noreferrer">Evidence</a>{:else}<span class="re-k">Evidence</span>{/if}<Copyable value={c.evidence} label="evidence" /></span>{/if}
            {#if c.description}<span class="cr-desc">{c.description}</span>{/if}
          </li>
        {/each}
      </ul>
    {/each}
    <Pager page={view.page} href={(o) => hashHref({ rcp: o || null })} noun="claims" label="Claim pages" testid="readiness-pager" count={view.shown} />
    {#if r.checks?.truncated}<p class="cr-note">The dashboard holds {formatCount(r.checks.count)} of {formatCount(r.checks.total)} claims.</p>{/if}
  {/if}

  <section class="cr-hist" data-field={HIST} data-testid="readiness-history">
    <h3 class="t-subsection-title">History</h3>
    {#if newest.length}
      <ol class="cr-trace">
        {#each newest.slice(0, HEAD) as h, hi (`${h.date}:${hi}`)}<li><span class="cr-id">{h.version}</span> · {h.date} · <bdi>{h.author}</bdi> <span class="cr-note">{h.description}</span></li>{/each}
      </ol>
      {#if newest.length > HEAD}
        <details class="disclosure">
          <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>{countOf(newest.length - HEAD, 'earlier entry', 'earlier entries')}</summary>
          <ol class="cr-trace">{#each newest.slice(HEAD) as h, hi (`${h.date}:${hi}`)}<li><span class="cr-id">{h.version}</span> · {h.date} · <bdi>{h.author}</bdi> <span class="cr-note">{h.description}</span></li>{/each}</ol>
        </details>
      {/if}
      {#if historyTotal}<p class="cr-note">The dashboard holds {formatCount(history.length)} of {formatCount(historyTotal)} entries.</p>{/if}
    {:else}
      <p class="cr-note">The contract declares no readiness history.</p>
    {/if}
  </section>
</div>

<style>
  .cr, .cr-bar, .cr-hist { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .cr-meter { position: relative; block-size: 0.75rem; border-radius: var(--radius-xs); background: var(--c-surface-inset); border: 1px solid var(--c-border); }
  .cr-fill { position: absolute; inset-block: 0; inset-inline-start: 0; inline-size: var(--score); background: var(--c-err); border-radius: inherit; }
  .cr-meter[data-passing] .cr-fill { background: var(--c-ok); }
  .cr-min { position: absolute; inset-block: -0.25rem; inset-inline-start: var(--min); inline-size: 2px; background: var(--c-text); }
  .cr-line, .cr-note { margin: 0; font-size: var(--text-sm); color: var(--c-text-2); overflow-wrap: anywhere; }
  .cr-note { color: var(--c-text-3); }
  .cr-verdict, .cr-st { font-weight: 600; }
  .cr-verdict[data-state="ok"], .cr-st[data-state="ok"] { color: var(--c-ok); }
  .cr-verdict[data-state="err"], .cr-st[data-state="err"] { color: var(--c-err); }
  .cr-st[data-state="warn"], .cr-exp { color: var(--c-warn); }
  .cr-cat { margin: var(--sp-2) 0 0; display: flex; gap: var(--sp-2); align-items: baseline; }
  .cr-claims { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 18rem), 1fr)); gap: var(--sp-2); }
  .cr-claim { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; font-size: var(--text-sm); }
  .cr-id { color: var(--c-text); font-weight: 600; overflow-wrap: anywhere; }
  .cr-ev { display: flex; gap: var(--sp-2); align-items: center; flex-wrap: wrap; min-inline-size: 0; }
  .cr-desc { color: var(--c-text-2); overflow-wrap: anywhere; }
  .cr-hist h3 { margin: 0; }
  .cr-trace { margin: 0; padding-inline-start: var(--sp-4); display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--text-sm); overflow-wrap: anywhere; }
  .re-k { color: var(--c-text-3); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); }
</style>
