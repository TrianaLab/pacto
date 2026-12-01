<script>
  import { hashForHref, metricsUrl } from '../../lib/router.ts';
  import { formatWhen } from '../../lib/dateFormat.ts';
  import { countOf } from '../../lib/format.ts';
  import { callerWord, planWord, planTone, badgeSnippet, BADGE_METRICS, CALLER_OLD_NEXT_STEP } from '../../lib/repositories.ts';
  import Fold from '../../components/Fold.svelte';
  import CopyableIdentifier from '../../components/CopyableIdentifier.svelte';
  import ProvenanceMark from '../../components/ProvenanceMark.svelte';
  import RepositoryFigure from '../../components/figure/RepositoryFigure.svelte';

  // The repository page (508-S9): what a repository publishes and whether its CI is
  // connected. The plan and the caller lead in words, an adoption gap says what to
  // run, the related figure names its owners and services, and the rest is folded:
  // publish history, recent CI runs, badges and the CI connection. Run records are
  // unsigned statistics, so an unknown plan is never shown as checked.
  let { detail } = $props();
  const r = $derived(detail.repository ?? {});
  const f = $derived(r.facts ?? {});
  const key = $derived(detail.entity?.key ?? '');
  const name = $derived(detail.entity?.label || key);
  const now = $derived(Date.parse(detail.meta?.asOf ?? '') || Date.now());
  const plan = $derived(f.plan ?? {});

  const RUNG = { given: 'given by hand', 'signed-provenance': 'signed provenance', gitops: 'a GitOps object', 'image-label': 'an image label', 'repository-map': 'the repository map' };
  const provTip = $derived(f.provenance === 'attested'
    ? 'Attested: a verified CI certificate names this repository as the source of a published version.'
    : `Inferred: only a pacto.inferred.yaml names it${f.rungs?.length ? `, from ${f.rungs.map((x) => RUNG[x] ?? x).join(' and ')}` : ''}. Inferred never clears a gate.`);

  // Publish history: visual cards, a page at a time; the table view is one disclosure away.
  const PAGE = 20;
  let page = $state(0);
  let query = $state('');
  const publishes = $derived(r.publishes ?? []);
  const pages = $derived(Math.max(1, Math.ceil(publishes.length / PAGE)));
  const shown = $derived(publishes.slice(page * PAGE, page * PAGE + PAGE));
  const matched = $derived(query ? publishes.filter((p) => `${p.revision?.label ?? ''} ${p.version ?? ''} ${p.ref ?? ''}`.toLowerCase().includes(query.toLowerCase())) : publishes);
  const SIG = { verified: 'signature verified', unverified: 'signature not verified', unsigned: 'unsigned', unknown: 'signature unknown', 'not-checked': 'signature not checked' };

  // The badges live on this dashboard: its address is the badge's base.
  const origin = $derived(typeof location === 'undefined' ? '' : `${location.origin}${location.pathname}`);
  const snippet = (/** @type {string} */ svc) => BADGE_METRICS.map((m) => badgeSnippet(origin, svc, m, key)).join(' ');
</script>

<div class="repository-entity">
  <p class="re-purpose t-body-2">A repository: what it publishes and whether its CI is connected.</p>

  <div class="re-strip" data-testid="repository-status">
    <span class="badge badge-{planTone(plan.state)}" data-testid="repository-plan"><span class="badge-dot"></span>Last plan {planWord(plan.state)}</span>
    {#if plan.ref || plan.at}<span class="t-meta">{#if plan.ref}on <bdi title={plan.ref}>{plan.ref}</bdi>{/if}{#if plan.at} {formatWhen(plan.at, now)}{/if}</span>{/if}
    <span class="re-caller" data-testid="repository-caller">{callerWord(f.caller)}</span>
    <span class="re-prov" class:re-muted={f.provenance !== 'attested'}>{f.provenance === 'attested' ? 'attested' : 'inferred'} <ProvenanceMark label="Where Pacto knows this repository from" text={provTip} /></span>
    <CopyableIdentifier value={`https://${key}`} label="repository URL" />
  </div>

  {#if f.caller === 'none'}
    <div class="re-gap" role="note" data-testid="repository-gap">
      <p><strong>No CI run.</strong> No CI publish from this repository was verified{f.gap ? ', and a declared service names it as its source' : ''}. Add the CI step in the repository:</p>
      <CopyableIdentifier value="pacto ci init" label="command" />
    </div>
  {:else if f.caller === 'old'}
    <div class="re-gap" role="note" data-testid="repository-old">
      <p><strong>CI on an old version.</strong> Its newest verified publish was signed by the retired pacto-actions. {CALLER_OLD_NEXT_STEP}: run this in the repository to rewrite the CI step:</p>
      <CopyableIdentifier value="pacto ci init" label="command" />
    </div>
  {/if}

  <RepositoryFigure {name} facts={f} owners={r.owners ?? []} services={r.services ?? []} servicesTotal={r.servicesTotal ?? 0} />

  <div class="re-folds">
    <Fold title="Publish history" meta={countOf(r.publishesTotal ?? publishes.length, 'publish', 'publishes')} testid="repository-publishes">
      {#if publishes.length}
        <ul class="re-cards">
          {#each shown as p (p.revision?.key)}
            <li class="re-card">
              <a href={hashForHref(p.revision?.href ?? '')} title={p.revision?.label || p.version}><bdi>{p.revision?.label || p.version}</bdi></a>
              <span class="t-meta">{SIG[p.signature] ?? p.signature}{#if p.ref} · <bdi title={p.ref}>{p.ref}</bdi>{/if}{#if p.at} · {formatWhen(p.at, now)}{/if}</span>
            </li>
          {/each}
        </ul>
        {#if pages > 1}
          <div class="re-pager">
            <button type="button" class="btn btn-sm" aria-disabled={page === 0} onclick={() => { if (page > 0) page--; }}>Previous page</button>
            <span class="t-meta" data-nofilter>Page {page + 1} of {pages}</span>
            <button type="button" class="btn btn-sm" aria-disabled={page >= pages - 1} onclick={() => { if (page < pages - 1) page++; }}>Next page</button>
          </div>
        {/if}
        {#if (r.publishesTotal ?? 0) > publishes.length}<p class="t-meta">The newest {publishes.length} of {r.publishesTotal} publishes.</p>{/if}
        <details class="disclosure re-table" data-testid="repository-table">
          <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>Search / table view</summary>
          <input class="input" type="search" bind:value={query} placeholder="Search publishes" aria-label="Search publishes" />
          <div class="re-grid" role="table" aria-label="Publishes">
            <div class="re-row re-head" role="row"><span role="columnheader">Version</span><span role="columnheader">Signature</span><span role="columnheader">Ref</span><span role="columnheader">When</span></div>
            {#each matched as p (p.revision?.key)}
              <div class="re-row" role="row">
                <span role="cell"><a href={hashForHref(p.revision?.href ?? '')} title={p.revision?.label || p.version}><bdi>{p.revision?.label || p.version}</bdi></a></span>
                <span role="cell">{SIG[p.signature] ?? p.signature}</span>
                <span role="cell"><bdi title={p.ref ?? ''}>{p.ref || '-'}</bdi></span>
                <span role="cell">{p.at ? formatWhen(p.at, now) : '-'}</span>
              </div>
            {/each}
          </div>
        </details>
      {:else}
        <p class="t-meta">No version you may see was published from this repository.</p>
      {/if}
    </Fold>

    {#if (r.runs ?? []).length}
      <Fold title="Recent CI runs" meta={countOf(r.runs.length, 'run')} testid="repository-runs">
        <ul class="re-cards">
          {#each r.runs as run, i (i)}
            <li class="re-card">
              <span><span class="badge badge-{planTone(run.state)}"><span class="badge-dot"></span>{planWord(run.state)}</span> {run.kind ?? 'run'}{run.service ? ` of ${run.service}` : ''}</span>
              <span class="t-meta">{#if run.ref}<bdi title={run.ref}>{run.ref}</bdi>{/if}{#if run.at} · {formatWhen(run.at, now)}{/if}{#if run.runUrl} · <a href={run.runUrl} rel="noopener noreferrer" target="_blank">CI run</a>{/if}</span>
            </li>
          {/each}
        </ul>
        <p class="t-meta">From unsigned CI run records: anyone who can write to the stats repository can change them.</p>
      </Fold>
    {:else if plan.state === 'unknown' || plan.state === 'none'}
      <Fold title="Recent CI runs" meta={plan.state === 'none' ? 'none' : 'unknown'} testid="repository-runs">
        {#if plan.state === 'none'}
          <p>Pacto read every run record and none names this repository.</p>
        {:else}
          <p>Pacto read no CI run records for this repository, so its last plan is unknown. To record them, the plan job runs <code>pacto ci --stats-file runs.json --stats-context repository,run-url,ref</code> and a job with push rights runs <code>pacto stats publish runs.json</code>.</p>
        {/if}
        <p><a href={metricsUrl()}>Open Metrics</a></p>
      </Fold>
    {/if}

    <Fold title="Badges" meta={(detail.repository?.badges ?? []).length ? countOf(detail.repository.badges.length, 'service') : 'off'} testid="repository-badges">
      {#each detail.repository?.badges ?? [] as svc (svc)}
        <div class="re-badge" data-testid="repository-badge">
          <span class="t-meta"><bdi>{svc}</bdi></span>
          <CopyableIdentifier value={snippet(svc)} label={`badge Markdown for ${svc}`} />
        </div>
      {:else}
        <p>Badges are off for its services. A platform admin turns them on by adding the owner to <code>dashboard.badges</code>.</p>
      {/each}
      {#if (detail.repository?.badges ?? []).length}<p class="t-meta">Badges read the same answers as this page; unknown is never green.</p>{/if}
    </Fold>

    <Fold title="CI connection" meta={callerWord(f.caller)} testid="repository-ci">
      <p>{callerWord(f.caller)}{f.callerReason ? `: ${f.callerReason}` : ''}.</p>
      {#if f.caller === 'old'}
        <p data-testid="repository-next-step">{CALLER_OLD_NEXT_STEP}: run this in the repository to rewrite the CI step:</p>
      {:else}
        <p>Run this in the repository to write the CI step:</p>
      {/if}
      <CopyableIdentifier value="pacto ci init" label="command" />
    </Fold>
  </div>
</div>

<style>
  .repository-entity { display: flex; flex-direction: column; gap: var(--sp-4); min-width: 0; }
  .re-purpose { margin: 0; color: var(--c-text-2); }
  .re-strip { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2) var(--sp-3); min-width: 0; }
  .re-strip bdi { overflow-wrap: anywhere; }
  .re-caller { font-size: var(--text-sm); }
  .re-prov { display: inline-flex; align-items: center; gap: var(--sp-1); font-size: var(--text-sm); }
  /* Inferred is muted, like every inferred item. */
  .re-muted { color: var(--c-text-3); }
  .re-gap { border: 1px solid var(--c-warn-border); background: var(--c-warn-bg); border-radius: var(--radius-md); padding: var(--sp-3); display: flex; flex-direction: column; gap: var(--sp-2); }
  .re-gap p { margin: 0; }
  .re-folds { display: flex; flex-direction: column; }
  .re-cards { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 18rem), 1fr)); gap: var(--sp-2); }
  .re-card { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; border: 1px solid var(--c-border); border-radius: var(--radius-sm); padding: var(--sp-2) var(--sp-3); background: var(--c-surface); overflow-wrap: anywhere; }
  /* Links inside running text are underlined, not told apart by colour alone. */
  .re-card a, .re-grid a { text-decoration: underline; }
  .re-pager { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; }
  .re-pager .btn { min-height: 44px; }
  .re-badge { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  .re-table .input { margin: var(--sp-2) 0; max-width: 24rem; width: 100%; }
  .re-grid { display: grid; min-width: 0; font-size: var(--text-sm); }
  .re-row { display: grid; grid-template-columns: minmax(12ch, 2fr) minmax(10ch, 1fr) minmax(12ch, 2fr) minmax(8ch, 1fr); gap: var(--sp-2); padding: var(--sp-1) 0; border-bottom: 1px solid var(--c-border); min-width: 0; }
  .re-row > span { min-width: 0; overflow-wrap: anywhere; }
  .re-head { color: var(--c-text-3); font-weight: 500; }
  /* The narrow form stacks each row's cells. */
  @media (max-width: 40rem) {
    .re-row { grid-template-columns: minmax(0, 1fr); }
    .re-head { display: none; }
  }
</style>
