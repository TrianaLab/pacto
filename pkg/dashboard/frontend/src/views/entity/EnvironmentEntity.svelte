<script>
  import { formatCount, countOf, shortDigest } from '../../lib/format.ts';
  import { formatDateTime } from '../../lib/dateFormat.ts';
  import { provenanceLabel } from '../../lib/entityLabels.ts';
  import { lifetimeBadge, ownerLabel } from '../../lib/behavior.ts';
  import { timeLabel } from '../../lib/delivery.ts';
  import { fleetEntityListUrl } from '../../lib/router.ts';
  import { GLYPH_PATH } from '../../lib/figure.ts';
  import { statusParts, worstReason, requestedBy, expiryLine, attention } from '../../lib/environments.ts';
  import { cap } from '../../lib/cap.svelte.ts';
  import EntityLink from '../../components/EntityLink.svelte';
  import IdentityBadge from '../../components/IdentityBadge.svelte';
  import ProvenanceMark from '../../components/ProvenanceMark.svelte';
  import PreviewSection from '../../components/PreviewSection.svelte';
  import ShowAll from '../../components/ShowAll.svelte';
  import EnvironmentFigure from '../../components/figure/EnvironmentFigure.svelte';

  // The environment page (515-S13): where an environment comes from, whether it is
  // ready and what runs there. Essentials first: the status strip, the origin figure,
  // the attention list and the services as cards; the declarations and a search and
  // table view stay collapsed. The drill opens in place: in, the provider's report the
  // status rests on; out, the services placed there.
  let { detail } = $props();
  const d = $derived(detail.environment ?? {});
  const asOf = $derived(detail.meta?.asOf ?? '');
  const parts = $derived(statusParts(d));
  const reason = $derived(worstReason(d));
  const by = $derived(requestedBy(d));
  const expiry = $derived(expiryLine(d));
  const rows = $derived(attention(d));
  const services = $derived(d.services ?? { items: [], total: 0 });
  const p = $derived(d.provisioning ?? null);

  /** @type {'' | 'in' | 'out'} */
  let drill = $state('');
  const toggle = (/** @type {'in' | 'out'} */ to) => { drill = drill === to ? '' : to; };

  // Cards filter by name; an inferred item is muted and can be hidden.
  let text = $state('');
  let showInferred = $state(true);
  const shown = $derived((services.items ?? []).filter((it) =>
    (showInferred || it.provenance !== 'inferred') && (!text || (it.entity?.label ?? '').toLowerCase().includes(text.toLowerCase()))));
  const hasInferred = $derived((services.items ?? []).some((it) => it.provenance === 'inferred'));
  const cards = cap(12);
  const provTip = (/** @type {string} */ pv) => ({
    declared: 'Declared: its contract names this environment.',
    observed: 'Observed: a target of it runs here; its contract does not name the environment.',
    'declared+observed': 'Declared and observed: its contract names this environment and a target of it runs here.',
    inferred: 'Inferred: Pacto infers it from a name, never from a contract or a report. It never clears a gate.',
  }[pv] ?? pv);
  const reportTip = $derived(p ? [p.producer ? `Reported by ${p.producer}` : 'No producer named', p.verified ? 'signed' : 'not signed', p.asOf ? `as of ${formatDateTime(p.asOf)}` : ''].filter(Boolean).join(', ') + '.' : '');
</script>

<div class="env-entity">
  <section class="ee-strip" data-testid="environment-status" aria-label="Environment status">
    <ul class="ee-parts">
      {#each parts as s (s.key)}
        <li class="ee-part" data-testid="environment-status-part" data-part={s.key}>
          <svg class="qglyph t-{s.tone}" class:unk={s.hatch} width="16" height="16" viewBox="-8 -8 16 16" aria-hidden="true" focusable="false"><circle r="7" /><path d={GLYPH_PATH[s.glyph]} /></svg>
          <span class="ee-k">{s.label}</span> <span>{s.word}</span>
        </li>
      {/each}
    </ul>
    {#if reason}<p class="ee-reason" data-testid="environment-reason"><bdi>{reason}</bdi></p>{/if}
    {#if by}<p class="ee-by" data-testid="environment-requested-by">Requested by <bdi>{by}</bdi> <ProvenanceMark label="Who asked for this environment" text="The publisher of the declaring revision: the person or agent who asks for the environment. Declared, from its signature." /></p>{/if}
    {#if expiry}<p class="ee-expiry" data-testid="environment-expiry">{expiry}</p>{/if}
  </section>

  <EnvironmentFigure environment={d} onreport={() => toggle('in')} reportOpen={drill === 'in'} />

  {#if drill}
    <section class="inset-card ee-drill" data-testid="environment-drill" data-drill={drill} aria-label={drill === 'in' ? 'The report this status rests on' : 'The services placed here'}>
      {#if drill === 'in'}
        <h3 class="t-subsection-title">The report this status rests on</h3>
        {#if p}
          <dl class="facts">
            <dt>Phase</dt><dd>{p.phase}{p.verified ? '' : ' (unsigned)'} <ProvenanceMark label="Where Pacto read the phase" text={reportTip} /></dd>
            {#if p.reason}<dt>Reason</dt><dd><bdi>{p.reason}</bdi></dd>{/if}
            {#if p.externalRef}<dt>Composite</dt><dd><bdi>{p.externalRef}</bdi></dd>{/if}
            {#if p.revision}<dt>Requested by revision</dt><dd><EntityLink ref={p.revision} showStatus={false} showKind={false} /></dd>{/if}
            {#if p.suggestion}<dt>Next</dt><dd><bdi>{p.suggestion}</bdi></dd>{/if}
          </dl>
        {:else}
          <p class="ee-note">No offering produces this environment, so nothing provisions it and no provider reports on it.</p>
        {/if}
      {:else}
        <h3 class="t-subsection-title">Placed here</h3>
        <p class="ee-note">{countOf(d.running ?? 0, 'target')} you can see run here{#if d.hidden}; {formatCount(d.hidden)} more your permissions hide{/if}.</p>
        <ul class="ee-mini">{#each services.items ?? [] as it (it.entity?.key)}<li><EntityLink ref={it.entity} showKind={false} /></li>{/each}</ul>
      {/if}
      <button type="button" class="btn btn-sm" onclick={() => (drill = '')}>Close</button>
    </section>
  {/if}

  {#if rows.length}
    <section class="ee-attention" aria-labelledby="ee-att" data-testid="environment-attention">
      <h2 id="ee-att" class="t-section-title">Needs attention</h2>
      <ul class="ee-rows">
        {#each rows as r (r.key)}
          <li class="ee-row" data-testid="environment-attention-row">
            <button type="button" class="ee-glyph" aria-label={`Open the report: ${r.text}`} aria-pressed={drill === 'in'} onclick={() => toggle('in')}>
              <svg class="qglyph t-{r.tone}" class:unk={r.glyph === 'unknown'} width="16" height="16" viewBox="-8 -8 16 16" aria-hidden="true" focusable="false"><circle r="7" /><path d={GLYPH_PATH[r.glyph]} /></svg>
            </button>
            <span class="ee-text"><bdi>{r.text}</bdi></span>
            <button type="button" class="ee-out" aria-pressed={drill === 'out'} onclick={() => toggle('out')}>{countOf(services.total ?? 0, 'service')} placed here</button>
          </li>
        {/each}
      </ul>
    </section>
  {/if}

  <section class="ee-services" aria-labelledby="ee-svc" data-testid="environment-services">
    <h2 id="ee-svc" class="t-section-title">What runs here?</h2>
    {#if (services.items ?? []).length > 6 || hasInferred}
      <div class="ee-filter">
        <label class="ee-search"><span class="visually-hidden">Filter services by name</span><input type="search" placeholder="Filter by name" bind:value={text} /></label>
        {#if hasInferred}<label class="ee-check"><input type="checkbox" bind:checked={showInferred} data-testid="environment-show-inferred" /> Show inferred</label>{/if}
      </div>
    {/if}
    {#if shown.length}
      <ul class="ee-cards">
        {#each cards.slice(shown) as it (it.entity?.key)}
          <li class="inset-card ee-card" class:ee-inferred={it.provenance === 'inferred'} data-testid="environment-service" data-provenance={it.provenance}>
            <EntityLink ref={it.entity} showKind={false} />
            <ProvenanceMark label={`${provenanceLabel(it.provenance)}: ${it.entity?.label ?? ''}`} text={provTip(it.provenance)} />
          </li>
        {/each}
      </ul>
      <ShowAll cap={cards} total={shown.length} noun="services" />
    {:else}
      <p class="ee-note">{text ? `No service here matches “${text}”.` : 'No service you can see declares this environment or runs here.'}</p>
    {/if}
    {#if services.hidden}<p class="ee-note" data-testid="environment-hidden">{countOf(services.hidden, 'service')} your permissions hide, counted and never named</p>{/if}
    {#if (services.total ?? 0) > (services.items ?? []).length}<p class="ee-note">Showing {formatCount((services.items ?? []).length)} of {formatCount(services.total)}.</p>{/if}
    <p class="ee-note"><a href={fleetEntityListUrl('target', { environment: d.name })}>Every target in {d.name}</a></p>
  </section>

  <PreviewSection title="More details" collapsible open={false} total={d.declarations?.length ?? 0} count={d.declarations?.length ?? 0}
    empty="No contract declares this environment; Pacto only observes targets running in it." help="Each declaration of this environment, from the newest readable revision of its service.">
    <ul class="ee-decls" data-testid="environment-declarations">
      {#each d.declarations ?? [] as x, i (`${x.service?.key}:${i}`)}
        {@const life = lifetimeBadge(x.lifetime)}
        <li class="inset-card ee-decl">
          <div class="ee-row2"><EntityLink ref={x.revision} showStatus={false} showKind={false} /><IdentityBadge label={life.label} tone={life.tone} title={life.title} /><ProvenanceMark label="Declared" text="Declared: the revision's contract names this environment." /></div>
          <div class="ee-row2 ee-note">
            {#if x.expires}<span class:ee-expired={x.expired}>{x.expired ? 'Expired' : 'Expires'} {timeLabel(x.expires)}</span>{/if}
            <span>{ownerLabel(x.owner)}</span>
            {#if x.offering}<span title={x.offering}>offering <bdi>{x.offering}</bdi>{#if x.offeringDigest} ({shortDigest(x.offeringDigest, 12)}){/if}</span>{/if}
          </div>
        </li>
      {/each}
    </ul>
  </PreviewSection>

  <details class="disclosure ee-table" data-testid="environment-table">
    <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>Search / table view</summary>
    <label class="ee-search"><span class="visually-hidden">Search services</span><input type="search" placeholder="Search services" bind:value={text} /></label>
    <div class="table-scroll">
      <table class="table">
        <thead><tr><th scope="col">Service</th><th scope="col">Provenance</th></tr></thead>
        <tbody>
          {#each shown as it (it.entity?.key)}<tr><td><EntityLink ref={it.entity} showKind={false} /></td><td>{provenanceLabel(it.provenance)}</td></tr>{/each}
        </tbody>
      </table>
    </div>
  </details>
  {#if asOf}<p class="ee-note">As of {formatDateTime(asOf)}; evidence {detail.meta?.completeness ?? 'unknown'}.</p>{/if}
</div>

<style>
  .env-entity { display: flex; flex-direction: column; gap: var(--sp-4); min-width: 0; }
  .ee-strip { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  .ee-parts { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: var(--sp-2) var(--sp-4); }
  .ee-part { display: inline-flex; align-items: center; gap: var(--sp-1); min-width: 0; font-size: var(--text-sm); }
  .ee-k { color: var(--c-text-3); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); }
  .ee-reason, .ee-by, .ee-expiry, .ee-note { margin: 0; font-size: var(--text-sm); color: var(--c-text-2); overflow-wrap: anywhere; min-width: 0; }
  .ee-note { color: var(--c-text-3); }
  .ee-by { display: flex; align-items: center; gap: var(--sp-1); flex-wrap: wrap; }
  .ee-drill { display: flex; flex-direction: column; gap: var(--sp-2); align-items: flex-start; min-width: 0; }
  .ee-drill .facts { margin: 0; }
  .ee-rows, .ee-cards, .ee-mini, .ee-decls { list-style: none; margin: 0; padding: 0; }
  .ee-rows, .ee-decls { display: flex; flex-direction: column; gap: var(--sp-2); }
  .ee-row { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; min-width: 0; }
  .ee-text { flex: 1 1 20ch; min-width: 0; overflow-wrap: anywhere; font-size: var(--text-sm); }
  .ee-glyph, .ee-out { min-block-size: 44px; min-inline-size: 44px; display: inline-flex; align-items: center; justify-content: center; padding: 0 var(--sp-1); border: 0; background: none; cursor: pointer; font: inherit; }
  .ee-out { color: var(--c-accent); font-size: var(--text-sm); text-decoration: underline; text-underline-offset: 2px; }
  .ee-filter { display: flex; flex-wrap: wrap; gap: var(--sp-2) var(--sp-4); align-items: center; }
  .ee-search input { min-block-size: 44px; max-width: 100%; }
  .ee-check { display: inline-flex; align-items: center; gap: var(--sp-1); min-block-size: 44px; font-size: var(--text-sm); }
  .ee-cards { display: grid; gap: var(--sp-2); grid-template-columns: repeat(auto-fill, minmax(min(24ch, 100%), 1fr)); }
  .ee-card { display: flex; align-items: center; gap: var(--sp-1); min-width: 0; }
  /* Inferred items are muted: a name Pacto infers, never a contract or a report. */
  .ee-inferred { color: var(--c-text-3); border-style: dashed; }
  .ee-decl { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  .ee-row2 { display: flex; align-items: center; gap: var(--sp-1) var(--sp-2); flex-wrap: wrap; min-width: 0; }
  .ee-expired { color: var(--c-warn); }
  .ee-table .table-scroll { overflow-x: auto; max-width: 100%; }
</style>
