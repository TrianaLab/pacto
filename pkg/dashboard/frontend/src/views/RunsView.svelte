<script>
  // Run records (#600 P31): "Which runs make up this figure?". The records one Metrics
  // number counts, newest first, one card each: what ran on which service and change,
  // its outcome and gate verdict, the consumers it judged, the images it shipped and its
  // CI run. A bar of a Metrics chart opens its bucket (since, until); the page and the
  // filters live in the URL. The full table is the fine search behind Search / table view.
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { metricsUrl, metricsRunsUrl, hashForHref, deliveryEnvironmentsUrl, deliveryHistoryUrl } from '../lib/router.ts';
  import { formatDateTime } from '../lib/dateFormat.ts';
  import { countOf, formatCount, plainIds } from '../lib/format.ts';
  import { METRIC_LABEL } from '../lib/metrics.ts';
  import { andList } from '../lib/delivery.ts';
  import { showingOf, showingQuery } from '../lib/scope.svelte.ts';
  import PageHeader from '../components/PageHeader.svelte';
  import Breadcrumbs from '../components/Breadcrumbs.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import CardList from '../components/CardList.svelte';
  import TableToggle from '../components/TableToggle.svelte';
  import Pager from '../components/Pager.svelte';
  import Copyable from '../components/Copyable.svelte';
  import StatsStrip from '../components/StatsStrip.svelte';
  import ActiveFilterChips from '../components/ActiveFilterChips.svelte';
  import Listbox from '../lib/primitives/Listbox.svelte';
  import LimitationsList from '../components/LimitationsList.svelte';
  import { df } from '../lib/serviceCore.ts';

  let { capabilities = null, params = {}, refreshTick = 0 } = $props();

  const PAGE = 25;
  const P = 'StatsRecordsAnswer';
  const p = $derived({ window: '', metric: '', environment: '', since: '', until: '', offset: '', limit: '', showing: undefined, ...params });
  const metric = $derived(p.metric in METRIC_LABEL ? p.metric : 'breaking');
  const int = (v) => Number.parseInt(v, 10) || undefined;
  const sq = $derived(showingQuery(showingOf(p.showing)));
  const enabled = $derived(capabilities?.stats === true);

  const records = createProductLoader(() => api.statsRecords({
    window: p.window || undefined, metric, environment: p.environment || undefined, since: p.since || undefined, until: p.until || undefined,
    offset: int(p.offset), limit: int(p.limit), ...sq,
  }));
  const family = $derived(`${p.window}@@${metric}@@${p.environment}@@${p.since}@@${p.until}@@${sq.scope ?? ''}@@${sq.teams ?? ''}`);
  const question = $derived(`${family}@@${int(p.offset)}@@${int(p.limit)}`);
  $effect(() => { if (enabled) records.sync(`${question}@@${refreshTick}`, question, family); });
  onDestroy(() => records.destroy());
  const rec = $derived(records.answer(question, family).data);
  const error = $derived(records.error && !rec ? records.error.message || 'Reading the records failed.' : '');

  const keep = $derived({ window: p.window, metric, environment: p.environment, since: p.since, until: p.until, showing: p.showing });
  const go = (patch) => { location.hash = metricsRunsUrl({ ...keep, ...patch, offset: '', limit: p.limit }); };
  const pageHref = (o, l) => metricsRunsUrl({ ...keep, offset: o ? String(o) : '', limit: l && l !== PAGE ? String(l) : '' });
  const bucket = $derived(p.since || p.until ? [p.since && formatDateTime(p.since), p.until && formatDateTime(p.until)].filter(Boolean).join(' to ') : '');
  const chips = $derived([
    bucket ? { key: 'bucket', label: 'Time', value: bucket } : null,
    p.environment ? { key: 'environment', label: 'Environment', value: p.environment } : null,
  ].filter(Boolean));
  const removeChip = (k) => go(k === 'bucket' ? { since: '', until: '' } : { [k]: '' });

  function kindText(r) {
    if (r.kind === 'operation') return [r.type || 'operation', r.outcome].filter(Boolean).join(', ');
    return [r.kind, r.classification?.toLowerCase()].filter(Boolean).join(', ');
  }
  const VERDICT = { clear: ['ok', '✓'], blocked: ['err', '✕'], refused: ['err', '✕'], unverified: ['unknown', '?'] };
  const consumers = (c) => (c ? [c.incompatible && `${formatCount(c.incompatible)} incompatible`, c.blocking && `${formatCount(c.blocking)} holding the gate`, c.unknown && `${formatCount(c.unknown)} unknown`, c.compatible && `${formatCount(c.compatible)} compatible`].filter(Boolean).join(' · ') : '');
</script>

<div class="product-page">
  <Breadcrumbs trail={[{ label: 'Metrics', href: metricsUrl({ window: p.window, showing: p.showing }) }, { label: 'Run records' }]} />
  <PageHeader title="Run records" count={rec ? countOf(rec.total, 'record') : ''} subtitle="The signed runs behind each Metrics number." asOf={rec?.asOf} />

  {#if capabilities === null}
    <EmptyState loading={true} />
  {:else if !enabled}
    <EmptyState title="Metrics are off" message="Start the dashboard with --stats-registry <repo> to record runs." />
  {:else}
    <div class="rv-bar">
      <Listbox label="Records behind" value={metric} options={Object.entries(METRIC_LABEL).map(([value, label]) => ({ value, label }))} onchange={(v) => go({ metric: v })} />
    </div>
    <ActiveFilterChips {chips} onRemove={removeChip} onClear={() => go({ since: '', until: '', environment: '' })} />
    {#if error}
      <div role="alert"><EmptyState error={true} title="Can’t read the run records" message={error} onRetry={() => records.refresh()} /></div>
    {:else if !rec}
      <EmptyState loading={true} />
    {:else}
      <section class="rv-fig" aria-labelledby="rv-q" data-testid="runs">
        <h2 id="rv-q" class="t-section-title">Which runs make up this figure?</h2>
        <p class="t-body-2" data-field={df(P, 'total')}>{countOf(rec.total, 'record')} behind the {METRIC_LABEL[metric]}{bucket ? ` from ${bucket}` : ''}{p.environment ? ` in ${p.environment}` : ''}, newest first. Run records are unsigned statistics, never evidence.</p>
        <div data-field={df(P, 'asOf', 'completeness', 'provenance', 'recordsRead', 'registry', 'skipped.malformed', 'skipped.oversized', 'skipped.unreadable', 'truncated', 'window.since', 'window.until', 'hidden.present', 'hidden.otherClusters')}><StatsStrip st={rec} /></div>
        {#if rec.scope}
          <p class="t-meta" data-testid="runs-scope" data-field={df(P, 'scope.scope', 'scope.ownerKeys', 'scope.chosen')}>
            Showing {rec.scope.scope === 'fleet' ? 'every team' : rec.scope.ownerKeys?.length ? andList(rec.scope.ownerKeys) : rec.scope.scope === 'me' ? 'your services' : 'your teams'}{rec.scope.chosen ? ', chosen by you' : ''}.
          </p>
        {/if}
        {#if (rec.limitations ?? []).length}<div data-field={df(P, 'limitations[].code', 'limitations[].message', 'limitations[].source')}><LimitationsList items={rec.limitations} /></div>{/if}
        <CardList items={rec.items ?? []} key={(row) => row.record.id + row.record.recordedAt} label="Run records" noun="records" testid="runs-cards"
          empty="No record you can see is behind this number in this window."
          page={{ total: rec.total, offset: int(p.offset) ?? 0, limit: int(p.limit) ?? PAGE }} href={pageHref}>
          {#snippet card(row)}
            {@const r = row.record}
            {@const v = VERDICT[r.gate?.verdict] ?? null}
            <article class="rv-card" data-testid="run-card" data-field={df(P, 'items[].record', 'items[].service', 'items[].oldRevision', 'items[].newRevision', 'items[].change', 'items[].stage', 'items[].note')}>
              <p class="rv-head"><b>{kindText(r)}</b>
                {#if row.service}<a href={hashForHref(row.service.href)} title={row.service.label}><bdi>{row.service.label}</bdi></a>{:else}<bdi title={r.service}>{r.service}</bdi>{/if}
                {#if v}<span class="rv-v tone-{v[0]}"><span aria-hidden="true">{v[1]}</span> gate {r.gate.verdict}</span>{/if}
              </p>
              {#if r.oldRevision || r.newRevision}
                <p class="rv-line rv-revs t-meta">
                  {#each [[row.oldRevision, r.oldRevision], [row.newRevision, r.newRevision]] as [ln, digest], i (i)}
                    {#if i === 1}<span aria-hidden="true"> → </span><span class="visually-hidden">to</span>{/if}
                    {#if !digest}none{:else if ln}<a class="rv-clip" href={hashForHref(ln.href)} title={digest}>{plainIds(digest)}</a>{:else}<span class="rv-clip" title={digest}>{plainIds(digest)}</span>{/if}
                  {/each}
                  {#if row.change}<a href={hashForHref(row.change.href)}>Change analysis</a>{/if}
                </p>
              {/if}
              <p class="rv-line t-meta">
                <time datetime={r.recordedAt}>{formatDateTime(r.recordedAt)}</time>{#if r.outcome} · {r.outcome}{/if}{#if consumers(r.consumers)} · {consumers(r.consumers)}{/if}
                {#if row.stage} · <a href={deliveryHistoryUrl({ namespace: row.stage.namespace, stage: row.stage.name })} title={row.stage.name}><bdi>{row.stage.name}</bdi></a>{#if row.stage.environment} in <a href={deliveryEnvironmentsUrl({ environment: row.stage.environment })}><bdi>{row.stage.environment}</bdi></a>{/if}{/if}
              </p>
              {#if row.note}<p class="rv-line t-meta">{row.note}</p>{/if}
              {#if (r.images ?? []).length || r.ciRunUrl}
                <div class="rv-copy">
                  {#each r.images ?? [] as img (img)}<Copyable value={img} label="image" />{/each}
                  {#if r.ciRunUrl}<Copyable value={r.ciRunUrl} label="CI run" />{/if}
                </div>
              {/if}
            </article>
          {/snippet}
        </CardList>
      </section>

      <TableToggle count={rec.total} testid="runs-table">
        <div class="data-scroll cq-cards">
          <table class="data-table">
            <caption class="visually-hidden">The run records behind the {METRIC_LABEL[metric]}, newest first</caption>
            <thead><tr><th scope="col">Recorded</th><th scope="col">Kind</th><th scope="col">Service</th><th scope="col">Outcome</th><th scope="col">Gate</th></tr></thead>
            <tbody>
              {#each rec.items ?? [] as row (row.record.id + row.record.recordedAt)}
                {@const r = row.record}
                <tr data-testid="metrics-record">
                  <td data-label="Recorded"><time datetime={r.recordedAt}>{formatDateTime(r.recordedAt)}</time></td>
                  <td data-label="Kind">{kindText(r)}</td>
                  <td data-label="Service">{#if row.service}<a class="cell-clip" href={hashForHref(row.service.href)} title={row.service.label}><bdi>{row.service.label}</bdi></a>{:else}<bdi class="cell-clip" title={r.service}>{r.service}</bdi>{/if}</td>
                  <td data-label="Outcome">{r.outcome || ''}</td>
                  <td data-label="Gate">{r.gate?.verdict || ''}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        <Pager page={{ total: rec.total, offset: int(p.offset) ?? 0, limit: int(p.limit) ?? PAGE }} href={pageHref} count={(rec.items ?? []).length}
          label="Pages of records" noun="records" testid="metrics-records-pager" />
      </TableToggle>
    {/if}
  {/if}
</div>

<style>
  .rv-bar { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); min-width: 0; }
  .rv-fig { display: flex; flex-direction: column; gap: var(--sp-3); min-width: 0; }
  .rv-fig :is(h2, p) { margin: 0; }
  .rv-card { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  .rv-head { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-1) var(--sp-2); margin: 0; min-width: 0; overflow-wrap: anywhere; }
  .rv-line { margin: 0; min-width: 0; overflow-wrap: anywhere; }
  .rv-clip { display: inline-block; max-inline-size: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; vertical-align: bottom; }
  .rv-v { color: var(--tone-c); }
  .rv-copy { display: flex; flex-wrap: wrap; gap: var(--sp-2); min-width: 0; }
  .tone-ok { --tone-c: var(--c-ok); }
  .tone-err { --tone-c: var(--c-err); }
  .tone-unknown { --tone-c: var(--c-text-2); }
</style>
