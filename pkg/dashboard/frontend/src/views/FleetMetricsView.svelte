<script>
  import SearchField from '../lib/primitives/SearchField.svelte';
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { metricsUrl, hashForHref, fleetSourcesUrl } from '../lib/router.ts';
  import { formatCount, countOf } from '../lib/format.ts';
  import { navCount } from '../lib/nav.ts';
  import { formatDateTime } from '../lib/dateFormat.ts';
  import { showingOf, showingQuery } from '../lib/scope.svelte.ts';
  import TimeRange from '../lib/primitives/TimeRange.svelte';
  import RangeSelector from '../lib/primitives/RangeSelector.svelte';
  import ShowingChip from '../components/ShowingChip.svelte';
  import SegFilter from '../components/SegFilter.svelte';
  import TableToggle from '../components/TableToggle.svelte';
  import Button from '../lib/primitives/Button.svelte';
  import { andList, placedByName } from '../lib/delivery.ts';
  import { fitIdents } from '../lib/elide.ts';
  import { durationText, HEAT } from '../lib/chart.ts';
  import {
    isDaily, hiddenLine, ratioText, noCI, protectedText, NO_CI, RATES, METRIC_LABEL, BINS, GROUP_WORD,
    GROUP_TOP, GROUP_PAGE, LEAD_TOP, LEAD_PAGE,
    buckets, series, unknownReasons, headline, coverageSeries, tableRows, caption, noteLimitations,
    environments, depthFilter, groupBy, groupOptions, attributionLine, healthGroups, pooledFoot, cell,
    smallMultipleDomain, healthMode, collapsedByDefault, leadRows, chainSummary, ladder, lastPage, bucketRuns, windowEdges,
  } from '../lib/metrics.ts';
  import { matchOfCoverage } from '../lib/fleetHeadline.ts';
  import { pageFilters } from '../lib/pageFilters.svelte.ts';
  import FleetFigures from '../components/FleetFigures.svelte';
  import PageHeader from '../components/PageHeader.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import Copyable from '../components/Copyable.svelte';
  import Select from '../components/Select.svelte';
  import Pager from '../components/Pager.svelte';
  import LimitationsList from '../components/LimitationsList.svelte';
  import StatsStrip from '../components/StatsStrip.svelte';
  import HorizontalBars from '../components/viz/HorizontalBars.svelte';
  import RateGrid from '../components/viz/RateGrid.svelte';
  import RangeDots from '../components/viz/RangeDots.svelte';
  import ColumnChart from '../components/viz/ColumnChart.svelte';
  import LineChart from '../components/viz/LineChart.svelte';
  import DistributionBar from '../components/viz/DistributionBar.svelte';
  import ChartCard from '../components/ChartCard.svelte';
  import ChartTip from '../components/ChartTip.svelte';

  // Metrics (D12): Pacto's outcomes over time, read from the stats repository the host
  // was started with. Every state says what it knows and nothing more: no repository is
  // the explainer, a failed read is an error, a window without records is a sentence.
  // Never a number the page does not have; every number leads to the records behind it.
  let {
    capabilities = null, servicesOffset = '', servicesLimit = '', depth = '', lens = '', showing = undefined, since = '', until = '', refreshTick = 0,
  } = $props();

  const GUIDE = 'https://pacto.run/latest/investigate-a-problem/#measure-what-pacto-does';
  const REPO = 'ghcr.io/acme/pacto-stats';
  const CI_LINE = `export PACTO_STATS_REGISTRY=${REPO}`;
  const DASHBOARD_LINE = `pacto dashboard --stats-registry ${REPO}`;
  const STATS_LINE = `pacto stats --registry ${REPO}`;
  const WINDOWS = ['7d', '30d', '90d'];
  const LENSES = [{ value: 'delivery', label: 'Delivery' }, { value: 'cost', label: 'Cost' }];
  // An empty repository and a missing one say the same thing to the reader: nothing is
  // recorded yet.
  const NO_RECORDS = ['NO_RUN_RECORDS', 'RUN_RECORDS_REPOSITORY_NOT_FOUND'];
  const COVERAGE_RESTRICTED = 'Coverage history counts every service, so it is shown to people who can read every service.';

  const enabled = $derived(capabilities?.stats === true);
  // The time window every figure on the page reads, from the page store.
  const w = $derived(WINDOWS.includes(pageFilters.window) ? pageFilters.window : '');
  // The Showing filter (amendment 26g): the server counts only the chosen teams' records.
  const shown = $derived(showingOf(showing));
  const sq = $derived(showingQuery(shown));
  const cost = $derived(lens === 'cost');
  // The range brushed on the window (URL since and until): the server narrows every
  // figure to it. The strip's edges are the window's buckets as of the window's choice.
  const at = $derived.by(() => { void w; return Date.now(); });
  const edges = $derived(windowEdges(w || '30d', at));
  const ms = (s) => { const t = Date.parse(s); return Number.isNaN(t) ? undefined : t; };
  const brushed = $derived(since || until ? { since: since || undefined, until: until || undefined } : {});
  const int = (v) => Number.parseInt(v, 10) || undefined;
  const message = (e, fallback) => e?.message || fallback;

  // Both reads keep what is on screen while the next one loads (stale while revalidate): a
  // poll or a page turn never collapses the page, and a failed poll keeps the numbers and
  // says the refresh failed instead of blanking them.
  const stats = createProductLoader(() => api.stats({ window: w || undefined, ...brushed, servicesOffset: int(servicesOffset), servicesLimit: int(servicesLimit), ...sq }));
  const statsQuestion = $derived(`${w}@@${since}@@${until}@@${int(servicesOffset)}@@${int(servicesLimit)}@@${sq.scope ?? ''}@@${sq.teams ?? ''}`);
  const statsFamily = $derived(`${w}@@${since}@@${until}@@${sq.scope ?? ''}@@${sq.teams ?? ''}`);
  $effect(() => { if (enabled && !cost) stats.sync(`${statsQuestion}@@${refreshTick}`, statsQuestion, statsFamily); });
  const statsAnswer = $derived(stats.answer(statsQuestion, statsFamily));
  const data = $derived(statsAnswer.data);
  const error = $derived(stats.error && !data ? message(stats.error, 'Reading the stats repository failed.') : '');
  const refreshError = $derived(stats.error && data ? message(stats.error, 'Reading the stats repository failed.') : '');
  function retry() { stats.refresh(); }

  onDestroy(() => stats.destroy());
  // Every bar opens the run records it counts: its metric in its bucket (#600 P31).
  const runsOf = (i, key) => (data ? bucketRuns(data, i, key, w || undefined, showing) : null);

  // The explainer only for a window that is truly empty: when records were skipped, cut
  // off or are outside the reader's view, the page says that instead of "recording is off".
  const noRecords = $derived(data?.completeness === 'empty' ? (data.limitations || []).find((l) => NO_RECORDS.includes(l.code)) ?? null : null);
  const limits = $derived(data ? noteLimitations(data) : { note: null, rest: [] });
  const daily = $derived(data ? isDaily(data) : false);
  const per = $derived(daily ? 'day' : 'week');
  const envs = $derived(data ? environments(data) : []);
  const byName = $derived(placedByName(envs));
  const hidden = $derived(data ? hiddenLine(data) : '');
  const now = $derived(data?.coverageNow ?? null);

  // The charts (#597): every drawing, tooltip and table cell reads lib/metrics.ts.
  const bl = $derived(data ? buckets(data) : []);
  const why = $derived(data ? unknownReasons(data) : []);
  // The promotion-depth filter (URL `depth`): a depth the answer has, or none.
  const depths = $derived(data ? depthFilter(data) : null);
  const d = $derived(depths?.depths.some((x) => String(x.depth) === depth) ? Number(depth) : null);
  const head = $derived(data ? headline(data, { window: w, since, until, depth: d }) : null);
  // Runs by who acted: each class by its word, human labelled person; unknown is said
  // apart, never folded into person. A sub-line of the gates tile, no block of its own.
  const ACTORS = [['human', 'person'], ['agent', 'agent'], ['controller', 'controller'], ['breakGlass', 'break-glass'], ['unknown', 'unknown']];
  const byActor = $derived(ACTORS.map(([key, word]) => ({ word, n: data?.totals?.byActor?.[key] ?? 0 })).filter((a) => a.n > 0));
  // The reports agents sent with pacto_feedback: counted apart from every run, a second
  // sub-line of the same tile. Absent when the window holds none.
  const feedback = $derived(data?.feedback ?? null);
  const breaking = $derived(data ? series(data, 'breaking') : { values: [], caps: [] });
  const runs = $derived(data ? series(data, 'runs') : { values: [], caps: [] });
  const protectedS = $derived(data ? series(data, 'protected') : { values: [], caps: [] });
  const GATES = [
    { key: 'clear', label: 'Clear', icon: '✓', color: 'var(--c-ok)', tone: 'ok' },
    { key: 'blocked', label: 'Blocked', icon: '✕', color: 'var(--c-err)', tone: 'err' },
    { key: 'unverified', label: 'Unverified', icon: '?', texture: 'dots' },
  ];
  const gateSeries = $derived(data ? GATES.map((g) => ({ key: g.key, label: g.label, ...(g.texture ? { texture: g.texture } : { color: g.color }), values: series(data, g.key).values })) : []);
  const coverage = $derived(data ? coverageSeries(data) : null);
  const opts = $derived({ window: w, since, until });

  const key = (g) => (g.texture ? { texture: g.texture } : { color: g.color });
  const stoppedTip = (i) => ({ title: bl[i].label, rows: [{ value: formatCount(breaking.values[i] ?? 0), label: 'Breaking changes caught', color: 'var(--chart-1)' }], foot: countOf(runs.values[i] ?? 0, 'run') });
  const protectedTip = (i) => ({ title: bl[i].label, rows: [{ value: protectedText(data.buckets[i].metrics).text, label: 'Consumers protected', color: 'var(--chart-1)' }], foot: protectedS.caps[i] ? 'A lower bound: some consumers are unknown' : '' });
  const gatesTip = (i) => {
    const vs = gateSeries.map((g) => g.values[i] ?? 0);
    return { title: bl[i].label, rows: GATES.map((g, k) => ({ value: formatCount(vs[k]), label: g.label, ...key(g) })), foot: `${countOf(vs.reduce((a, b) => a + b, 0), 'change')} gated` };
  };
  const leadTip = (i) => ({ title: bl[i].label, rows: [{ value: durationText(head.lead.spark[i]), label: `p50 ${head.lead.title.toLowerCase()}`, color: 'var(--chart-1)' }] });
  const coverageTip = (i) => ({
    title: bl[i].label,
    rows: [
      ...coverage.series.map((c) => ({ value: c.values[i] == null ? 'unknown' : formatCount(c.values[i]), label: c.label, color: c.color })),
      { value: coverage.unknown[i] == null ? 'unknown' : formatCount(coverage.unknown[i]), label: 'Pacto cannot judge', texture: 'hatch' },
    ],
    foot: [coverage.foot[i], coverage.series[0].partial[i] ? 'from a partial snapshot' : ''].filter(Boolean).join('; '),
  });

  // Delivery health and lead time (#597): small panels up to 8 environments, then the
  // heatmap with its controls; both read lib/metrics.ts and follow the depth filter.
  const mode = $derived(healthMode(envs.length));
  const scoped = $derived(d == null ? envs : envs.filter((e) => e.depth === d));
  const domain = $derived(smallMultipleDomain(scoped));
  const pct = (v) => `${Math.round(v * 100)}%`;
  const chains = $derived(data ? chainSummary(data) : null);
  const steps = $derived(data && mode === 'multiples' ? ladder(data) : []);
  const options = $derived(data ? groupOptions(data) : []);
  let groupSel = $state('depth');
  const gb = $derived(options.includes(groupSel) ? groupSel : (options[0] ?? 'depth'));
  let query = $state('');
  let sortSel = $state('');
  const collapsed = $derived(collapsedByDefault(scoped.length));
  const sort = $derived(sortSel || (collapsed ? 'worst' : 'order'));
  let toggled = $state({});
  let gpage = $state({});
  let leadAll = $state(false);
  let leadPage = $state(0);
  const COLUMNS = RATES.map((r) => ({ key: r.field, label: r.label }));
  const panelItems = (e) => RATES.map((r) => {
    const v = e[r.field];
    return v.of ? { label: r.label, value: v.count / v.of, valueText: ratioText(v) } : { label: r.label, value: 0, unknown: ratioText(v) };
  });
  const cellsOf = (e) => Object.fromEntries(RATES.map((r) => [r.field, cell(e[r.field])]));
  const grid = $derived.by(() => {
    if (!data || mode !== 'grid') return null;
    const hg = healthGroups(data, { by: gb, depth: d, q: query, sort, collapsed });
    const groups = hg.groups.map((g) => {
      const key = `${gb}:${g.key}`;
      // A filter opens every group; the toggle still closes one (toggled is cleared as the
      // filter changes).
      const open = query.trim() || !collapsed ? !toggled[key] : !!toggled[key];
      const n = g.envs.length;
      // A page kept while the filter or the depth shrinks the group never lands past its end.
      const page = collapsed ? Math.min(gpage[key] ?? -1, lastPage(n, GROUP_PAGE)) : -2;
      const list = page === -2 ? g.envs : page === -1 ? g.envs.slice(0, GROUP_TOP) : g.envs.slice(page * GROUP_PAGE, (page + 1) * GROUP_PAGE);
      const set = (p) => () => { gpage[key] = p; };
      let more;
      if (page === -1 && n > GROUP_TOP) more = { label: '', actions: [{ label: `Show all ${formatCount(n)}`, onclick: set(0) }] };
      else if (page >= 0) {
        more = { label: `${formatCount(page * GROUP_PAGE + 1)} to ${formatCount(Math.min((page + 1) * GROUP_PAGE, n))} of ${formatCount(n)}`, actions: [
          { label: 'Previous', disabled: page === 0, onclick: set(page - 1) },
          { label: 'Next', disabled: (page + 1) * GROUP_PAGE >= n, onclick: set(page + 1) },
          { label: `Show the ${GROUP_TOP} worst`, onclick: set(-1) },
        ] };
      }
      return {
        key, label: g.label, title: `${g.label}, ${countOf(n, 'environment')}`, count: n, open, more,
        summary: Object.fromEntries(RATES.map((r) => [r.field, cell(g.pooled[r.field], pooledFoot(g.pooled[r.field], g.worst[r.field], r.field))])),
        rows: list.map((e) => ({ name: e.environment, cells: cellsOf(e) })),
      };
    });
    return { groups, shown: hg.shown, total: hg.total };
  });
  const toggle = (key) => { toggled[key] = !toggled[key]; };
  // The strip's Stage names elide in the middle like every other name (lib/elide.ts), so a
  // fork that differs only at the end still reads; again once web fonts land.
  const fitLadder = (el) => {
    const fit = () => fitIdents(el);
    fit();
    document.fonts?.ready.then(() => { if (el.isConnected) fit(); });
    return { update: fit };
  };
  const lead = $derived.by(() => {
    if (!data) return { rows: [], total: 0, from: 0, to: 0 };
    const gs = mode === 'multiples' ? [{ key: 'all', label: '', unknown: false, envs: scoped }] : groupBy(data, gb, d);
    const out = leadRows(gs, { all: mode === 'multiples' || leadAll, page: mode === 'multiples' ? 0 : leadPage });
    return mode === 'multiples' ? { ...out, rows: out.rows.filter((r) => 'name' in r) } : out;
  });
  const depthMeta = $derived([
    chains ? `${countOf(chains.chains, 'independent Stage chain')}, depth ${chains.min === chains.max ? chains.min : `${chains.min} to ${chains.max}`}.` : '',
    depths?.unknown ? `${countOf(depths.unknown, 'environment')} with no known depth.` : '',
    'Scopes lead time and delivery health. Breaking changes and gates count changes, not environments.',
  ].filter(Boolean).join(' '));
  const setDepth = (v) => { leadPage = 0; go({ ...keep, depth: v == null ? '' : String(v) }); };

  const go = (q) => { location.hash = metricsUrl(q); };
  const keep = $derived({ window: w, since, until, servicesOffset, servicesLimit, depth: d == null ? '' : String(d), lens, showing });
  const servicesHref = (o, l) => metricsUrl({ ...keep, servicesOffset: o ? String(o) : '', servicesLimit: l && l !== 25 ? String(l) : '' });
  // The services figure: the page's rows by breaking changes caught, each opening its service.
  const serviceBars = $derived((data?.services ?? []).filter((s) => !noCI(s.metrics)).slice(0, 8)
    .map((s) => ({ label: s.label, value: s.metrics.breakingCaught.distinct, ...(s.href ? { href: hashForHref(s.href) } : {}) })));
</script>

<div class="product-page">
  {#snippet recordingLines()}
    <dl class="mx-lines">
      <dt class="t-meta">In CI, before pacto diff, impact and publish</dt>
      <dd><Copyable value={CI_LINE} label="CI line" /></dd>
      <dt class="t-meta">Then start the dashboard</dt>
      <dd><Copyable value={DASHBOARD_LINE} label="dashboard command" /></dd>
      <dt class="t-meta">The same numbers in a terminal</dt>
      <dd><Copyable value={STATS_LINE} label="stats command" /></dd>
    </dl>
  {/snippet}

  {#snippet unknownText(text = 'unknown')}
    <span class="mx-unk"><span class="mx-hatch hatch" aria-hidden="true"></span>{text}</span>
  {/snippet}

  {#snippet tileValue(text, unknown, href, n)}
    {#if href}<a {href} data-lists={n}>{#if unknown}{@render unknownText(text)}{:else}{text}{/if}</a>{:else if unknown}{@render unknownText(text)}{:else}{text}{/if}
  {/snippet}

  <PageHeader title="Metrics" subtitle="What has Pacto done for us lately?" />
  {#if enabled}<div class="mx-bar" data-testid="metrics-bar">
    <SegFilter key="lens" label="Lens" options={LENSES} testid="metrics-lens" page="servicesOffset" />
    <TimeRange label="Window" value={w || '30d'} fallback="30d" presets={WINDOWS} onchange={(v) => go({ ...keep, window: v, since: '', until: '', servicesOffset: '' })} testid="metrics-window" />
    <ShowingChip {showing} />
  </div>
  {#if !cost}<div class="mx-range" data-testid="metrics-range">
    <RangeSelector {edges} from={ms(since)} to={ms(until)} label="Range of the window"
      onchange={(r) => go({ ...keep, since: r ? new Date(r.from).toISOString() : '', until: r ? new Date(r.to).toISOString() : '', servicesOffset: '' })}>
      <div class="mx-strip" aria-hidden="true"></div>
    </RangeSelector>
    {#if since || until}<p class="t-meta">{formatDateTime(since || new Date(edges[0]).toISOString())} to {formatDateTime(until || new Date(at).toISOString())} <a href={metricsUrl({ ...keep, since: '', until: '' })} data-testid="metrics-range-reset">Whole window</a></p>{/if}
  </div>{/if}{/if}

  {#if enabled && cost}
    <!-- The Cost lens (amendment 2026-11-27l): cost comes from an OpenCost data source; until
         one is connected every figure is Unknown, never an estimate. -->
    <section class="mx-explainer" data-testid="metrics-cost" aria-labelledby="mx-cost-title">
      <h2 id="mx-cost-title" class="t-section-title">Who spends what?</h2>
      <p class="t-body"><span class="mx-unk"><span class="mx-hatch hatch" aria-hidden="true"></span>Unknown</span>: no cost data source is connected.</p>
      <p class="t-body">Pacto reads allocation by team, service, offering and environment from OpenCost. Connect it in <a href={fleetSourcesUrl()}>Data sources</a> and this lens shows its figures, each with its source and as of time.</p>
    </section>
  {:else if capabilities === null}
    <EmptyState loading={true} />
  {:else if !enabled}
    <section class="mx-explainer" data-testid="metrics-off" aria-labelledby="mx-off-title">
      <h2 id="mx-off-title" class="t-section-title">Metrics are off</h2>
      <p class="t-body">Pacto records run statistics in your own registry.</p>
      <p class="t-body">Start the dashboard with <code>--stats-registry &lt;repo&gt;</code>.</p>
      {@render recordingLines()}
      <p class="t-body"><a href={GUIDE} target="_blank" rel="noopener noreferrer">How recording works</a></p>
    </section>
  {:else if error}
    <div role="alert" data-testid="metrics-error">
      <EmptyState error={true} title="Can’t read the stats repository" message={error} onRetry={retry} />
    </div>
  {:else if !data}
    <EmptyState loading={true} />
  {:else if noRecords}
    <section class="mx-explainer" data-testid="metrics-none" aria-labelledby="mx-none-title">
      <h2 id="mx-none-title" class="t-section-title">No run records in this window</h2>
      <p class="t-body mx-reason">{noRecords.message}</p>
      {@render recordingLines()}
      <p class="t-body"><a href={GUIDE} target="_blank" rel="noopener noreferrer">How recording works</a></p>
    </section>
  {:else}
    <section class="mx-content" data-testid="metrics-content" aria-label="Pacto outcomes">
      <div class="mx-prov-wrap" data-testid="metrics-prov">
        <div class="mx-prov">
          <StatsStrip st={data} />
        </div>
        {#if limits.note}<p class="mx-note t-body-2" data-testid="metrics-note"><span class="mx-hatch hatch" aria-hidden="true"></span><span>{limits.note.message}</span></p>{/if}
        {#if limits.rest.length}
          <details class="disclosure mx-lims" data-testid="metrics-limitations">
            <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>{limits.note ? `${countOf(limits.rest.length, 'more limitation')}` : countOf(limits.rest.length, 'limitation')}</summary>
            <LimitationsList items={limits.rest} />
          </details>
        {/if}
      </div>
      {#if refreshError}<p role="alert" class="t-body-2" data-testid="metrics-refresh-error">Refreshing failed, so these numbers are from {formatDateTime(data.asOf)}: {refreshError}</p>{/if}
      {#if hidden}<p class="t-body-2 mx-hidden" data-testid="metrics-hidden">{hidden}</p>{/if}

      {#if depths}
        <div class="mx-chips" role="group" aria-label="Filter by promotion depth" data-testid="metrics-depths">
          <span class="mx-chips-in">Promotion depth</span>
          <button type="button" class="mx-chip" aria-pressed={d == null} aria-label={`All ${depths.total} environments`} onclick={() => setDepth(null)}>All <b>{formatCount(depths.total)}</b></button>
          {#each depths.depths as x, i (x.depth)}
            {#if i}<span class="mx-arrow" aria-hidden="true">→</span>{/if}
            <button type="button" class="mx-chip" aria-pressed={d === x.depth} aria-label={`${x.label}, ${countOf(x.count, 'environment')}`} onclick={() => setDepth(x.depth)}>{x.label} <b>{formatCount(x.count)}</b></button>
          {/each}
          <span class="t-meta">{depthMeta}</span>
        </div>
      {/if}

      {#if head}
        <section class="mx-tiles" data-fig data-testid="metrics-tiles" aria-label="Headline numbers">
          <div class="mx-tile">
            <span class="mx-tile-label">Breaking changes caught</span>
            <span class="mx-tile-value">{@render tileValue(head.breaking.value, head.breaking.unknown, head.breaking.href, head.breaking.lists)}</span>
            <span class="mx-tile-sub">{head.breaking.protectedQualified ? `Consumers protected: ${head.breaking.protected}` : `${head.breaking.protected} consumers protected`}</span>
            <div class="mx-tile-fig">
              <ColumnChart compact buckets={bl} unknown={why} series={[{ key: 'breaking', label: 'Breaking changes caught', values: breaking.values }]} tipOf={stoppedTip} label={`Breaking changes caught per ${per}`} />
            </div>
          </div>
          <div class="mx-tile">
            <span class="mx-tile-label">Release gates</span>
            <span class="mx-tile-value">{@render tileValue(head.gates.value, head.gates.unknown, head.gates.href, head.gates.lists)}{#if !head.gates.unknown}<small>blocked of {formatCount(head.gates.total)}</small>{/if}</span>
            {#if !head.gates.unknown && head.gates.total}
              <div class="mx-tile-fig wide">
                <DistributionBar label="Release gates by newest verdict" total={head.gates.total}
                  segments={GATES.map((g) => ({ label: g.label, icon: g.icon, value: head.gates[g.key], ...(g.texture ? { texture: g.texture } : { tone: g.tone }) }))} />
              </div>
            {/if}
            {#if byActor.length}
              <small class="mx-tile-sub mx-actors" data-testid="metrics-by-actor">By person or agent: {#each byActor as a, i (a.word)}{i ? ' · ' : ''}<span title={formatCount(a.n)}>{a.word} {navCount(a.n)}</span>{/each}</small>
            {/if}
            {#if feedback}
              <small class="mx-tile-sub mx-actors" data-testid="metrics-feedback">Agent feedback: <span title={formatCount(feedback.reports)}>{navCount(feedback.reports)} {feedback.reports === 1 ? 'report' : 'reports'}</span></small>
            {/if}
          </div>
          <div class="mx-tile">
            <span class="mx-tile-label">{head.lead.title}</span>
            <span class="mx-tile-value">{@render tileValue(head.lead.value, head.lead.unknown, head.lead.href, undefined)}</span>
            <span class="mx-tile-sub">{head.lead.sub}</span>
            {#if head.lead.spark.length}
              <div class="mx-tile-fig">
                <LineChart compact buckets={bl} unknown={head.lead.why} series={[{ key: 'lead', label: 'p50', color: 'var(--chart-1)', values: head.lead.spark }]} tipOf={leadTip} label={`${head.lead.title} per ${per}`} />
              </div>
            {/if}
          </div>
          <!-- The fleet's two figures (509-S12): the window's newest coverage record and its trend. -->
          <FleetFigures level={0} match={matchOfCoverage(now?.match)} contracts={now?.contracts ?? null} stats={data} />
        </section>
      {/if}

      <div class="mx-grid2">
        <ChartCard title="What Pacto stopped" question={`Per ${per}, before the change shipped`} tables={tableRows(data, 'stopped', opts)} testid="metrics-stopped">
          {#snippet chart()}
            <div class="mx-multiples">
              <div>
                <p class="mx-mult-title">Breaking changes caught</p>
                <ColumnChart buckets={bl} unknown={why} series={[{ key: 'breaking', label: 'Breaking changes caught', values: breaking.values }]} tipOf={stoppedTip} hrefOf={runsOf} label={`Breaking changes caught per ${per}`} />
              </div>
              <div>
                <p class="mx-mult-title">Consumers protected</p>
                <ColumnChart buckets={bl} unknown={why} caps={protectedS.caps} series={[{ key: 'protected', label: 'Consumers protected', values: protectedS.values }]} tipOf={protectedTip} hrefOf={runsOf} label={`Consumers protected per ${per}`} />
              </div>
            </div>
          {/snippet}
          {#snippet foot()}
            <div class="mx-keys"><span class="mx-key"><span class="mx-hatch hatch" aria-hidden="true"></span><span>no records in that {per}, never 0</span></span></div>
            <p class="t-meta">{caption(data, 'stopped')}</p>
          {/snippet}
        </ChartCard>

        <ChartCard title={`Gate outcomes per ${per}`} question="Each change by its newest gate verdict" tables={tableRows(data, 'gates', opts)} testid="metrics-gates">
          {#snippet chart()}
            <div class="mx-keys">
              {#each GATES as g (g.key)}
                <span class="mx-key"><i class:dots={g.texture} style:--k={g.color} aria-hidden="true"></i><span aria-hidden="true">{g.icon}</span><span>{g.label}</span>{#if head && !head.gates.unknown}<b>{formatCount(head.gates[g.key])}</b>{/if}</span>
              {/each}
            </div>
            <ColumnChart buckets={bl} unknown={why} series={gateSeries} tipOf={gatesTip} hrefOf={runsOf} label={`Gate outcomes per ${per}`} />
          {/snippet}
          {#snippet foot()}
            <div class="mx-keys"><span class="mx-key"><span class="mx-hatch hatch" aria-hidden="true"></span><span>pale band: no records in that {per}</span></span></div>
            <p class="t-meta">{caption(data, 'gates')}</p>
          {/snippet}
        </ChartCard>
      </div>

      <ChartCard title="Delivery health by environment" question="Share of promotions in the window, in promotion order"
        tables={envs.length ? tableRows(data, 'health', { window: w, since, until, depth: d, by: gb }) : []} testid="metrics-health">
        {#snippet chart()}
          {#if envs.length === 0}
            <p class="t-body-2">No delivery operation is recorded in this window.</p>
          {:else if mode === 'multiples'}
            {#if steps.length > 1}
              <ol class="mx-ladder" aria-label="Promotion order from the Stages" use:fitLadder={steps}>
                {#each steps as level, i (i)}
                  <li>{#if i}<span class="mx-arrow" aria-hidden="true">→</span>{/if}<span class="mx-fork">{#each level as n (n)}<bdi class="mx-st fit" title={n}>{n}</bdi>{/each}</span></li>
                {/each}
              </ol>
            {/if}
            <div class="mx-envs">
              {#each scoped as e (e.environment)}
                <div class="mx-env" data-testid="metrics-env-panel">
                  <HorizontalBars title={e.environment} items={panelItems(e)} domainMax={domain} scaleText="" stacked
                    scopeNote={[e.parents.length ? `fed by ${andList(e.parents)}` : '', e.cycle ? 'on a cycle of upstream links, placed by name' : '', e.unordered ? 'ordered both ways, placed by name' : ''].filter(Boolean).join('; ')} />
                </div>
              {/each}
            </div>
          {:else if grid}
            <div class="mx-ctl">
              <SearchField placeholder="Filter environments" label="Filter environments" bind:value={query} oninput={() => { toggled = {}; }} />
              {#if options.length > 1}
                <Select label="Group by" value={gb} options={options.map((o) => ({ value: o, label: GROUP_WORD[o] }))} onchange={(e) => { groupSel = e.currentTarget.value; leadPage = 0; }} />
              {/if}
              <!-- Collapsed depth groups always show their worst rows first, so promotion order would change nothing. -->
              {#if !(collapsed && gb === 'depth')}<Select label="Sort" value={sort} options={[{ value: 'order', label: gb === 'depth' ? 'Promotion order' : 'Group order' }, { value: 'worst', label: 'Worst rate first' }]} onchange={(e) => { sortSel = e.currentTarget.value; }} />{/if}
              <span class="t-meta" data-testid="metrics-env-count">{formatCount(grid.shown)} of {countOf(grid.total, 'environment')}</span>
            </div>
            {#if gb !== 'depth'}<p class="t-meta">{attributionLine(data, gb)}</p>{/if}
            <RateGrid columns={COLUMNS} groups={grid.groups} ontoggle={toggle} emptyText="No environment matches this filter." />
          {/if}
        {/snippet}
        {#snippet foot()}
          {#if envs.length}
            <div class="mx-keys">
              {#if mode === 'multiples'}
                <span class="mx-key"><i style:--k="var(--c-info)" aria-hidden="true"></i><span>share of promotions</span></span>
                <span class="mx-key">Every panel shares one scale: a full bar is {pct(domain)}</span>
              {:else}
                <span class="mx-key"><i class="zero" aria-hidden="true"></i><span>0%</span></span>
                {#each BINS as b, i (b.label)}<span class="mx-key"><i style:--k={`var(${HEAT[i]})`} aria-hidden="true"></i><span>{b.label}</span></span>{/each}
              {/if}
              <span class="mx-key"><span class="mx-hatch hatch" aria-hidden="true"></span><span>unknown, nothing to count</span></span>
              {#if mode === 'grid' && collapsed}<span class="mx-key">Group rows show the pooled rate of the group</span>{/if}
            </div>
            {#if byName}<p class="t-meta">{byName}</p>{/if}
          {/if}
        {/snippet}
      </ChartCard>

      <div class="mx-grid2">
        <ChartCard title="Lead time by environment" question="Publish to promotion, dot at p50, line to p90"
          tables={envs.length ? tableRows(data, 'lead', { window: w, since, until, depth: d, by: mode === 'grid' ? gb : 'depth' }) : []} testid="metrics-lead">
          {#snippet chart()}
            {#if envs.length === 0}
              <p class="t-body-2">No delivery operation is recorded in this window.</p>
            {:else}
              {#if mode === 'grid' && gb !== 'depth'}<p class="t-meta">{attributionLine(data, gb)}</p>{/if}
              <RangeDots rows={lead.rows} label="Lead time by environment, p50 and p90" />
              {#if mode === 'grid'}
                <div class="mx-pager" data-testid="metrics-lead-pager">
                  {#if !leadAll}
                    <span>The {formatCount(Math.min(LEAD_TOP, lead.total))} slowest p50 of {formatCount(lead.total)}{lead.total !== lead.envs ? ` rows across ${countOf(lead.envs, 'environment')}` : ''}, grouped by {GROUP_WORD[gb].toLowerCase()}</span>
                    {#if lead.total > LEAD_TOP}<Button size="sm" onclick={() => { leadAll = true; leadPage = 0; }}>Show all {formatCount(lead.total)}</Button>{/if}
                  {:else}
                    <Button size="sm" disabled={leadPage === 0} onclick={() => { leadPage -= 1; }}>Previous</Button>
                    <span>{formatCount(lead.from)} to {formatCount(lead.to)} of {formatCount(lead.total)}</span>
                    <Button size="sm" disabled={lead.to >= lead.total} onclick={() => { leadPage += 1; }}>Next</Button>
                    <Button size="sm" onclick={() => { leadAll = false; leadPage = 0; }}>Show the {LEAD_TOP} slowest</Button>
                  {/if}
                </div>
              {/if}
            {/if}
          {/snippet}
          {#snippet foot()}
            {#if envs.length}<div class="mx-keys"><span class="mx-key"><span class="mx-hatch hatch" aria-hidden="true"></span><span>unknown: no promotion joined its publish record</span></span></div>{/if}
          {/snippet}
        </ChartCard>

        <ChartCard title="Coverage over time" question={`Newest coverage snapshot of each ${per}`} tables={tableRows(data, 'coverage', opts)} testid="metrics-coverage">
          {#snippet chart()}
            {#if coverage}
              <div class="mx-keys">
                {#each coverage.series as c (c.key)}<span class="mx-key"><i class="line" style:--k={c.color} aria-hidden="true"></i><span>{c.label}</span></span>{/each}
                <span class="mx-key"><span class="mx-hatch hatch" aria-hidden="true"></span><span>Pacto cannot judge, or no records</span></span>
              </div>
              <div data-testid="metrics-coverage-trend">
                <LineChart buckets={bl} unknown={coverage.why} series={coverage.series} tipOf={coverageTip} label={`Coverage per ${per}`} />
              </div>
              {#if now}<p class="t-meta">Now: links {formatCount(now.links.exact)} exact, {formatCount(now.links.inferred)} inferred, {formatCount(now.links.ambiguous)} ambiguous and {formatCount(now.links.unresolved)} unresolved; {countOf(now.uncontracted, 'caller')} with no contract, from the snapshot of {formatDateTime(now.snapshotAsOf)}, {now.completeness}.</p>{/if}
            {:else}
              {#if now}
                <div data-testid="metrics-coverage-now">
                  {#if now.knowledge}
                    {@const k = now.knowledge}
                    <HorizontalBars title="Now" items={[
                      { label: 'Services', value: now.services },
                      { label: 'Described', value: k.described, tone: 'ok' },
                      { label: 'With gaps', value: k.withGaps, tone: 'warn' },
                      { label: 'Deployed', value: k.services - k.unknown - k.notDeployed, tone: 'info' },
                      { label: 'Unknown', value: k.unknown, tone: 'neutral', hatch: true },
                      { label: 'Not deployed', value: k.notDeployed, tone: 'neutral' },
                    ]} />
                  {:else}
                    <h3 class="t-subsection-title">Now</h3>
                    <p class="t-body-2">Services: {formatCount(now.services)}; what is known about them is {@render unknownText()}</p>
                  {/if}
                  <p class="t-meta">From the snapshot of {formatDateTime(now.snapshotAsOf)}, {now.completeness}.</p>
                </div>
              {/if}
              <p class="t-body-2" data-testid="metrics-coverage-restricted">{COVERAGE_RESTRICTED}</p>
            {/if}
          {/snippet}
        </ChartCard>
      </div>

      <!-- A plain section, not a card: its URL pager needs the full column on a phone. -->
      <section aria-labelledby="mx-svc-title" data-testid="metrics-services">
        <h2 id="mx-svc-title" class="mx-card-title">Which services had the most breaking changes caught?</h2>
        {#if (data.services ?? []).length === 0}
          <p class="t-body-2">No service has a counted change in this window.</p>
        {:else}
          {#if serviceBars.length}<HorizontalBars title="Breaking changes caught" items={serviceBars} />{/if}
          <TableToggle count={data.servicesTotal} open={!!(servicesOffset || servicesLimit)} testid="metrics-services-table">
          <div class="data-scroll">
            <table class="data-table mx-table">
              <caption class="visually-hidden">Numbers per service</caption>
              <colgroup><col style="width: 30%" />{#each Array(5) as _, i (i)}<col style="width: 14%" />{/each}</colgroup>
              <thead><tr><th scope="col">Service</th><th scope="col">Breaking caught</th><th scope="col">Blocked</th><th scope="col">Clear</th><th scope="col">Unverified</th><th scope="col">Consumers protected</th></tr></thead>
              <tbody>
                {#each data.services ?? [] as s, i (s.label + '#' + i)}
                  {@const m = s.metrics}
                  <tr data-testid="metrics-service-row">
                    <th scope="row">
                      <div class="cell-stack">
                        {#if s.href}<a class="cell-clip" href={hashForHref(s.href)} title={s.label}><bdi>{s.label}</bdi></a>
                        {:else}<bdi class="cell-clip" title={s.label}>{s.label}</bdi>{/if}
                        {#if s.note}<span class="t-meta">{s.note}</span>{/if}
                      </div>
                    </th>
                    {#if noCI(m)}
                      {#each ['Breaking caught', 'Blocked', 'Clear', 'Unverified', 'Consumers protected'] as l (l)}<td data-label={l}>{@render unknownText(NO_CI)}</td>{/each}
                    {:else}
                      {@const p = protectedText(m)}
                      <td data-label="Breaking caught">{formatCount(m.breakingCaught.distinct)}</td>
                      <td data-label="Blocked">{formatCount(m.gates.blocked)}</td>
                      <td data-label="Clear">{formatCount(m.gates.clear)}</td>
                      <td data-label="Unverified">{formatCount(m.gates.unverified)}</td>
                      <td data-label="Consumers protected">{#if p.qualified}{@render unknownText(p.text)}{:else}{p.text}{/if}</td>
                    {/if}
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        <Pager page={{ total: data.servicesTotal, offset: int(servicesOffset) ?? 0, limit: int(servicesLimit) ?? 25 }} href={servicesHref}
          count={(data.services ?? []).length} label="Pages of services" noun="services" testid="metrics-services-pager" />
          </TableToggle>
        {/if}
      </section>
      <ChartTip />
    </section>
  {/if}
</div>

<style>
  .mx-explainer { display: flex; flex-direction: column; gap: var(--sp-2); max-width: 72ch; }
  .mx-explainer :is(h2, p) { margin: 0; }
  .mx-reason::first-letter { text-transform: uppercase; }
  .mx-lines { display: flex; flex-direction: column; gap: var(--sp-1); margin: var(--sp-2) 0 0; min-width: 0; }
  .mx-lines dd { margin: 0 0 var(--sp-2); min-width: 0; overflow-wrap: anywhere; }
  .mx-content { display: flex; flex-direction: column; gap: var(--sp-5); min-width: 0; }
  .mx-content :is(h2, p) { margin: 0; }
  .mx-content > section:not(.mx-tiles) { display: flex; flex-direction: column; gap: var(--sp-3); min-width: 0; }
  .mx-prov-wrap { display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .mx-prov { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2) var(--sp-4); min-width: 0; }
  .mx-note { display: flex; align-items: baseline; gap: var(--sp-2); }
  .mx-lims summary { min-height: var(--touch-min); }
  .mx-lims :global(.lim-list) { margin-top: var(--sp-2); }
  .mx-hidden { padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-neutral); border-radius: var(--radius-sm); background: var(--c-neutral-bg); }
  .mx-range { display: grid; gap: var(--sp-1); max-inline-size: 40rem; }
  .mx-strip { block-size: var(--touch-min); border-radius: var(--radius-sm); background: var(--c-surface); border: 1px solid var(--c-border); }
  .mx-bar { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2) var(--sp-4); min-width: 0; }
  /* Headline tiles (#597): the number and its line on the left, the sparkline on the right. */
  .mx-tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(30ch, 100%), 1fr)); gap: var(--sp-4); }
  .mx-tile {
    display: grid; grid-template-columns: minmax(0, 1fr) minmax(8ch, 16ch); grid-template-rows: auto auto 1fr; column-gap: var(--sp-4);
    min-width: 0; padding: var(--sp-4); border: 1px solid var(--c-border); border-radius: var(--radius-sm); background: var(--c-surface);
  }
  .mx-tile-label {
    grid-column: 1 / -1; min-width: 0; overflow-wrap: anywhere;
    font: var(--weight-semibold) var(--text-base)/1.4 var(--font-display); font-variant-caps: all-small-caps; letter-spacing: var(--role-label-tracking); color: var(--c-text-2);
  }
  /* A value wraps at its spaces in a narrow tile; its link is a full touch target. */
  .mx-tile-value { grid-column: 1; min-width: 0; margin-top: var(--sp-1); overflow-wrap: anywhere; font: var(--weight-bold) 2.4rem/1.1 var(--font-display); color: var(--c-text); }
  .mx-tile-value small { margin-inline-start: var(--sp-1); font-size: var(--text-md); font-weight: var(--weight-semibold); color: var(--c-text-2); }
  /* The number reads as the number (text colour); a quiet underline says it opens its records. */
  .mx-tile-value a {
    display: inline-block; max-width: 100%; min-height: var(--touch-min); color: inherit;
    text-decoration: underline; text-decoration-color: var(--c-border); text-decoration-thickness: 2px; text-underline-offset: 6px;
  }
  .mx-tile-value a:hover, .mx-tile-value a:focus-visible { text-decoration-color: currentColor; }
  .mx-tile-value :global(.mx-unk) { font-size: var(--text-lg); }
  .mx-tile-sub { grid-column: 1; align-self: end; min-width: 0; margin-top: var(--sp-1); overflow-wrap: anywhere; font-size: var(--text-xs); color: var(--c-text-3); }
  .mx-actors { grid-column: 1 / -1; }
  .mx-tile-fig { grid-column: 2; grid-row: 2 / 4; align-self: end; min-width: 0; }
  .mx-tile-fig.wide { grid-column: 1 / -1; grid-row: auto; margin-top: var(--sp-3); }
  .mx-grid2 { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(46ch, 100%), 1fr)); gap: var(--sp-4); }
  .mx-multiples { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(24ch, 100%), 1fr)); gap: var(--sp-4) var(--sp-5); }
  .mx-mult-title { margin: 0 0 var(--sp-1); font-size: var(--text-sm); font-weight: var(--weight-semibold); color: var(--c-text); }
  .mx-keys { display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); font-size: var(--text-xs); color: var(--c-text-2); }
  .mx-key { display: inline-flex; align-items: center; gap: var(--sp-2); min-width: 0; }
  .mx-key i { flex: none; inline-size: 10px; block-size: 10px; border-radius: var(--radius-xs); background-color: var(--k); }
  .mx-key i.dots { outline: 1px solid var(--c-neutral); outline-offset: -1px; }
  .mx-key i.line { inline-size: 14px; block-size: 2px; border-radius: var(--radius-xs); }
  .mx-key b { color: var(--c-text); font-weight: var(--weight-semibold); }
  .mx-card-title { font: italic var(--weight-semibold) var(--text-md)/1.35 var(--font-display); }
  .mx-key i.zero { background: var(--c-surface-raised); outline: 1px solid var(--c-border); outline-offset: -1px; }
  /* Promotion depth (#597): a row of chips, arrows between depths. */
  .mx-chips { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); min-width: 0; }
  .mx-chips-in { margin-inline-end: var(--sp-1); font-size: var(--text-sm); color: var(--c-text-2); }
  .mx-chip {
    display: inline-flex; align-items: center; gap: var(--sp-2); min-height: 34px; padding: 0 var(--sp-3); border: 1px solid var(--c-border);
    border-radius: var(--radius-pill); background: var(--c-surface); color: var(--c-text-2); font-size: var(--text-sm); cursor: pointer;
  }
  .mx-chip b { font-weight: var(--weight-semibold); font-size: var(--text-xs); color: var(--c-text-3); }
  .mx-chip[aria-pressed='true'] { color: var(--c-accent); border-color: var(--c-accent-border); background: var(--c-accent-bg); }
  .mx-arrow { color: var(--c-text-3); }
  .mx-ctl { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2) var(--sp-3); min-width: 0; font-size: var(--text-sm); color: var(--c-text-2); }
  .mx-ctl :global(.sf) { flex: 1 1 22ch; min-width: 0; max-width: 36ch; }
  .mx-pager { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); font-size: var(--text-xs); color: var(--c-text-3); }
  @media (pointer: coarse) { .mx-chip, .mx-pager :global(button) { min-height: 44px; } }
  /* The promotion strip of a small fleet: depths left to right, forks stacked. */
  .mx-ladder { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-2); margin: 0; padding: 0; list-style: none; font-size: var(--text-xs); color: var(--c-text-3); }
  .mx-ladder li { display: inline-flex; align-items: center; gap: var(--sp-2); min-width: 0; }
  .mx-fork { display: inline-flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  .mx-st { max-width: 24ch; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; padding: 0 var(--sp-2); border: 1px solid var(--c-border); border-radius: var(--radius-pill); color: var(--c-text-2); background: var(--c-surface-raised); }
  .mx-envs { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(28ch, 100%), 1fr)); gap: var(--sp-4) var(--sp-5); }
  .mx-env { min-width: 0; }
  .mx-env :global(.hb-title) { min-width: 0; overflow-wrap: anywhere; }
  .mx-unk { font-style: italic; color: var(--c-text-2); }
  .mx-hatch { display: inline-block; inline-size: 0.75em; block-size: 0.75em; margin-inline-end: var(--sp-1); border-radius: var(--radius-xs); vertical-align: middle; }
</style>
