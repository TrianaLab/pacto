<script>
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { deliveryHistoryUrl, deliveryAutonomyUrl, deliveryInboxUrl } from '../lib/router.ts';
  import { deliveryServiceUrl } from '../lib/deliveryLinks.svelte.ts';
  import { urlInt, limitParam } from '../lib/paging.ts';
  import { formatCount, countOf } from '../lib/format.ts';
  import Pager from '../components/Pager.svelte';
  import ListFilter from '../components/ListFilter.svelte';
  import CappedList from '../components/CappedList.svelte';
  import { AUTONOMY_TYPE, levelLabel, levelHelp, proposalText, shadowLabel, blockerLabel, blockerService, blockerReason, sentence } from '../lib/delivery.ts';
  import PageHeader from '../components/PageHeader.svelte';
  import DeliveryNav from '../components/DeliveryNav.svelte';
  import DeliveryProblem from '../components/DeliveryProblem.svelte';
  import ListingNote from '../components/ListingNote.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ProposePanel from '../components/ProposePanel.svelte';
  import DeliveryLead from '../components/DeliveryLead.svelte';
  import HelpTip from '../components/HelpTip.svelte';
  import AutonomyFigure from '../components/figure/AutonomyFigure.svelte';
  import DeliveryServiceFilter from '../components/DeliveryServiceFilter.svelte';
  import Breadcrumbs from '../components/Breadcrumbs.svelte';
  import Button from '../lib/primitives/Button.svelte';

  // How far each Stage runs on its own, what Pacto proposes next and what
  // stands in the way. The page only reads: a level moves through a proposed
  // operation a second person approves, and a fix is something to copy and run.
  // Stages and blockers page on the server, each with its place in the URL.
  // `service` and `domain` narrow the Stages to one exact service, from a service
  // page's link; every link the page builds keeps them.
  let { offset = '', limit = '', q = '', blockers: blockersAt = '', level = '', service = '', domain = '', refreshTick = 0, miraURL = '' } = $props();
  const keep = $derived({ service: service || undefined, domain: (service && domain) || undefined });

  const query = $derived({ offset: urlInt(offset), limit: urlInt(limit), q, blockers: urlInt(blockersAt), level, ...keep });
  const loader = createProductLoader(() => api.deliveryAutonomy({
    offset: query.offset || undefined, limit: query.limit || undefined, q: q || undefined, blockers: query.blockers || undefined,
    // The router passes any string; the server refuses a level it does not know.
    level: /** @type {any} */ (level || undefined),
    service: service || undefined, domain: keep.domain,
  }));
  const question = $derived(JSON.stringify(query));
  // The same question without its page: turning a page keeps the rows on screen.
  const listQuestion = $derived(`${q}@@${level}@@${keep.domain}/${service}`);
  $effect(() => { loader.sync(`${question}@@${refreshTick}`, question, listQuestion); });
  onDestroy(() => loader.destroy());

  const answer = $derived(loader.answer(question, listQuestion));
  const data = $derived(answer.data);
  const hrefFor = (key, pageKey) => (off, lim) => deliveryAutonomyUrl({
    ...query, [key]: off, limit: limitParam(lim, limit, data?.[pageKey]?.limit ?? lim),
  });
  /** A share as a whole percent, and never 0% for something that is there. */
  const percent = (n, of) => (n > 0 && n / of < 0.01 ? '<1%' : `${Math.round((n / of) * 100)}%`);
  const stages = $derived(data?.stages ?? []);
  const blockers = $derived(data?.blockers ?? []);
  // The page's blockers in runs of one kind (the server sorts them so), each
  // with how many of that kind match over every page.
  const groups = $derived(blockers.reduce((gs, b) => {
    if (gs.at(-1)?.kind !== b.kind) gs.push({ kind: b.kind, items: [], total: data?.blockerKinds?.find((k) => k.kind === b.kind)?.count });
    gs.at(-1).items.push(b);
    return gs;
  }, []));
  const share = $derived(data?.contracted);
  const seen = $derived(share ? share.services + share.uncontractedCallers : 0);
  // Every blocker is on this page: a Stage's count can point below.
  const allBlockersHere = $derived((data?.blockersPage?.total ?? blockers.length) <= blockers.length);
  const kinds = $derived(data?.blockerKinds ?? []);
  const promotions = $derived(data?.promotionsWithoutPerson ?? { count: 0, of: 0, untyped: 0 });

  // The page's answer: what stands in the way, over every page, and which
  // Stages on this page can move up now.
  const lead = $derived.by(() => {
    if (!data) return null;
    const total = data.blockersPage?.total ?? blockers.length;
    // Over every page from the server; the page's own count, said so, without it.
    const ready = data.canMoveUp ?? stages.filter((s) => s.proposal?.level).length;
    const onPage = data.canMoveUp === undefined && (data.page?.total ?? 0) > stages.length ? ' on this page' : '';
    return {
      head: total ? `${countOf(total, 'blocker')} ${total === 1 ? 'stands' : 'stand'} in the way.` : 'Nothing Pacto can see blocks the next level.',
      rest: ready ? `${countOf(ready, 'Stage')} can move up now${onPage}.` : '',
    };
  });

  let proposing = $state(null);
  let proposingLabel = $state('');
  let opener = null;
  function propose(s, e) {
    opener = e.currentTarget;
    proposingLabel = levelLabel(s.proposal.level);
    proposing = { namespace: s.namespace, stage: s.stage, type: AUTONOMY_TYPE, from: s.level, to: s.proposal.level };
  }
  function closePlan() { proposing = null; opener?.focus(); }

  let copied = $state('');
  async function copy(key, text) {
    try {
      await navigator.clipboard.writeText(text);
      copied = key;
    } catch {
      // ponytail: no clipboard (an insecure context); the fix stays on the page to select.
      copied = '';
    }
  }
</script>

<div class="product-page">
  <Breadcrumbs trail={[{ label: 'Delivery', href: deliveryInboxUrl() }, { label: 'Path to autonomy' }]} />
  <PageHeader
    title="Path to autonomy"
    asOf={data?.asOf}
    revalidating={!!data && loader.loading}
    paging={answer.paging}
  >
    {#if lead}<DeliveryLead head={lead.head} rest={lead.rest} tipLabel="the path to autonomy"
      tip="How far each Stage runs on its own, what Pacto proposes next and what stands in the way. A person confirms every step up; this page only reads." />{/if}
  </PageHeader>
  <DeliveryNav />
  <DeliveryServiceFilter {service} {domain} clear={deliveryAutonomyUrl({ q, level })} />
  <ListFilter value={q} href={(v) => deliveryAutonomyUrl({ q: v, ...keep })} label="Filter Stages and blockers by service, environment or kind"
    placeholder="Service, environment or blocker" testid="autonomy-filter" />

  {#if !data && loader.loading}
    <EmptyState loading={true} />
  {:else if !data && loader.error}
    <DeliveryProblem error={loader.error} onRetry={() => loader.refresh()} />
  {:else if data}
    <ListingNote listing={data} error={loader.error} onRetry={() => loader.refresh()} />
    {#if data.byLevel?.some((l) => l.stages)}<AutonomyFigure byLevel={data.byLevel} {promotions} href={(l) => deliveryAutonomyUrl({ q, level: l, ...keep })} />{/if}

    <dl class="au-metrics">
      <div class="au-metric" data-testid="autonomy-contracted">
        <dt>Services with a contract</dt>
        {#if share && seen}
          <dd class="au-value">{percent(share.services, seen)}</dd>
          <dd class="t-body-2">{formatCount(share.services)} of the {formatCount(seen)} services Pacto has seen</dd>
          {#if share.uncontractedCallers}<dd class="t-meta au-callers">{countOf(share.uncontractedCallers, 'uncontracted caller')} <HelpTip label="uncontracted callers" text="A workload that calls a contracted service with no contract of its own." /></dd>{/if}
        {:else}
          <dd class="t-body-2">Pacto has seen no service here yet, so it cannot say.</dd>
        {/if}
      </div>
      <!-- With the figure drawn, its aside is the one carrier of who approved the promotions. -->
      {#if !data.byLevel?.some((l) => l.stages)}
      <div class="au-metric" data-testid="autonomy-promotions">
        <dt>Promotions without a person <HelpTip label="this count" text="Counted over the last 20 operations per environment." /></dt>
        {#if promotions.of}
          <dd class="au-value">{formatCount(promotions.count)} of {formatCount(promotions.of)}</dd>
          {#if promotions.untyped}
            <dd class="t-body-2">Pacto cannot tell what {formatCount(promotions.untyped)} more {promotions.untyped === 1 ? 'operation was' : 'operations were'}.</dd>
          {/if}
        {:else if promotions.untyped}
          <dd class="t-body-2">Pacto cannot tell yet which operations were promotions.</dd>
        {:else}
          <dd class="t-body-2">No promotion succeeded in the last 20 operations per environment.</dd>
        {/if}
      </div>
      {/if}
    </dl>

    <section aria-labelledby="au-blockers">
      <div class="au-head">
        <h2 id="au-blockers" class="t-section-title">What stands in the way</h2>
        {#if blockers.length}<HelpTip label="fixes" text="Copying a fix changes nothing in the cluster: you review it and run it yourself." />{/if}
      </div>
      {#if blockers.length === 0}
        <p class="t-body-2" data-testid="autonomy-no-blockers">{q ? `No blocker matches “${q}”.` : 'Nothing Pacto can see blocks the next level.'}</p>
      {:else}
        {#if kinds.length > 1}
          <!-- Every kind with its count over every page: the list below shows one page. -->
          <ul class="au-kinds" data-testid="autonomy-blocker-kinds" aria-label="Blockers by kind">
            {#each kinds as k (k.kind)}<li><span class="au-kind-n">{formatCount(k.count)}</span> {blockerLabel(k.kind)}</li>{/each}
          </ul>
        {/if}
        <div class="au-groups" data-testid="autonomy-blockers">
          {#each groups as g, gi (g.kind + gi)}
            <section class="au-group" aria-label={blockerLabel(g.kind)}>
              <h3 class="au-group-title">{blockerLabel(g.kind)} <span class="t-meta" data-testid="blocker-kind-count">{formatCount(g.total ?? g.items.length)}{g.total > g.items.length ? ` in all, ${formatCount(g.items.length)} on this page` : ''}</span></h3>
              <ul class="au-blockers">
                {#each g.items as b, i (b.subject + ' ' + i)}
                  {@const key = b.kind + ' ' + b.subject}
                  {@const fix = b.fix?.command || b.fix?.snippet || ''}
                  {@const svc = blockerService(b)}
                  <li class="au-blocker">
                    <details class="disclosure">
                      <summary class="au-row">
                        <span class="disclosure-caret" data-motion aria-hidden="true"></span>
                        <!-- Plain text, not a link: a link inside a summary is a control inside a control. The link is in the detail. -->
                        {#if b.subject}<code class="au-subject cell-clip" title={b.subject}>{b.subject}</code>{:else}{@const every = b.stages?.length ? countOf(b.stages.length, 'Stage') : 'Every Stage'}<span class="au-subject cell-clip" title={every}>{every}</span>{/if}
                        <span class="t-meta au-count">{#if !b.subject}{:else if b.stages?.length}{countOf(b.stages.length, 'Stage')}{:else}No Stage{/if}</span>
                        <!-- The subject is printed just before, so the reason drops it rather than repeating it. -->
                        <span class="t-meta au-msg cell-clip" title={b.message ? sentence(b.message) : undefined}>{b.message ? sentence(blockerReason(b.message, b.subject)) : ''}</span>
                        {#if fix}<span class="badge badge-neutral au-hasfix">Copy fix</span>{/if}
                      </summary>
                      <div class="au-detail">
                        <!-- The row clips a long name; here it is whole. -->
                        {#if b.subject}<p class="au-full"><code>{b.subject}</code>{#if svc}{' '}<a href={deliveryServiceUrl(svc)}>Open {svc}</a>{/if}</p>{/if}
                        {#if b.stages?.length}<p class="t-meta au-stages">On {countOf(b.stages.length, 'Stage')}: <CappedList items={b.stages} max={3} inline={true} label={`Stages ${b.subject} blocks`}>{#snippet item(st)}{st}{/snippet}</CappedList></p>{/if}
                        {#if b.message}<p class="t-body-2">{sentence(b.message)}</p>{/if}
                        {#if fix}
                          <pre class="au-fix"><code>{fix}</code></pre>
                          <Button size="sm" onclick={() => copy(key, fix)} aria-label={`Copy fix for ${b.subject}`}>Copy fix</Button>
                          <span class="t-meta" role="status">{copied === key ? 'Copied.' : ''}</span>
                        {/if}
                      </div>
                    </details>
                  </li>
                {/each}
              </ul>
            </section>
          {/each}
        </div>
        <Pager page={data.blockersPage} href={hrefFor('blockers', 'blockersPage')} label="Pages of blockers" noun="blockers" testid="autonomy-blockers-pager" />
      {/if}
    </section>
    <section aria-labelledby="au-stages">
      <div class="au-head">
        <h2 id="au-stages" class="t-section-title">Each Stage</h2>
        <HelpTip label="the levels" text="Observe: Pacto plans and moves nothing. Advise: a person proposes or approves every promote. Auto non-breaking: Pacto ships non-breaking changes on its own. Autonomous: Pacto ships any change the contract graph clears; Unknown still waits for a person." />
        {#if stages.some((s) => s.lastShadow)}<HelpTip label="would-have lines" text="On an observing Stage, what Pacto would have done with the newest candidate on Autonomous. Advisory and unsigned." />{/if}
      </div>
      {#if level}<p class="t-meta" data-testid="autonomy-level">Only the Stages {level === 'none' ? 'that report no level' : `on ${levelLabel(level)}`}. <a href={deliveryAutonomyUrl({ q, ...keep })}>Show every Stage</a></p>{/if}
      {#if stages.length === 0}
        <p class="t-body-2" data-testid="autonomy-empty">{q ? `No Stage you can see matches “${q}”${level ? ' on this level' : ''}.` : level ? 'No Stage you can see is on this level.' : `No Stage exists ${data.completeness === 'partial' ? 'that you can see' : 'in this cluster'}.`}</p>
      {:else}
        <!-- One card per Stage (#600 D1, no table): its service, its level, then what comes next. -->
        <ul class="au-stages" data-testid="autonomy-stages" aria-label="The level of each Stage and what Pacto proposes next">
          {#each stages as s (s.namespace + '/' + s.stage)}
            <li class="au-stage" data-stage={`${s.namespace}/${s.stage}`}>
              <span class="au-stage-name"><a href={deliveryHistoryUrl({ namespace: s.namespace, stage: s.stage })}>{s.service}</a> <span class="t-meta">in {s.environment}</span></span>
              <span class="badge badge-neutral" data-testid="level" title={levelHelp(s.level)}>{levelLabel(s.level)}</span>
              <span class="au-next">
                {#if s.proposal?.level}<span>{proposalText(s.level, s.proposal)}</span>{:else if !s.proposal?.blockers?.length && !s.lastShadow}<span class="au-none">Nothing to propose yet</span>{/if}
                {#if s.proposal?.level}
                  <Button size="sm" onclick={(e) => propose(s, e)} aria-label={`Propose ${levelLabel(s.proposal.level)} for ${s.service} in ${s.environment}`}>Propose</Button>
                {:else if s.proposal?.blockers?.length}
                  {#if allBlockersHere}
                    <span class="t-meta">{countOf(s.proposal.blockers.length, 'blocker')} above.</span>
                  {:else}
                    <!-- The blockers are paged: the link narrows the page to this service. -->
                    <a class="t-meta" href={deliveryAutonomyUrl({ q: s.service, ...keep })} data-testid="stage-blockers">{countOf(s.proposal.blockers.length, 'blocker')}</a>
                  {/if}
                {/if}
                {#if s.raisedWith}<span class="t-meta au-help au-raised" data-testid="raised-with">Raised together with {s.service}{s.service.endsWith('s') ? '\'' : '\'s'} service-wide raise, <bdi>{s.raisedWith}</bdi>.</span>{/if}
                {#if s.lastShadow}<span class="t-meta au-help" data-testid="would-have">Pacto would have chosen to {shadowLabel(s.lastShadow)}.</span>{/if}
              </span>
              {#if proposing && proposing.namespace === s.namespace && proposing.stage === s.stage}
                <div class="au-plan">
                  {#key proposing}
                    <ProposePanel request={proposing} toVersion={proposingLabel} {miraURL} onClose={closePlan} />
                  {/key}
                </div>
              {/if}
            </li>
          {/each}
        </ul>
        <Pager page={data.page} href={hrefFor('offset', 'page')} label="Pages of Stages" noun="Stages" testid="autonomy-pager" />
      {/if}
    </section>

  {/if}
</div>

<style>
  .au-metrics { display: grid; grid-template-columns: repeat(auto-fit, minmax(16rem, 1fr)); gap: var(--sp-3); margin: 0; }
  .au-metric { background: var(--c-surface); border: 1px solid var(--c-border); border-radius: var(--radius-sm); padding: var(--sp-3) var(--sp-4); }
  .au-metric dt { color: var(--c-text-3); font-size: var(--text-sm); font-weight: var(--weight-semibold); }
  .au-metric dd { margin: var(--sp-1) 0 0; }
  .au-value { font-size: var(--text-2xl, 1.75rem); font-weight: var(--weight-bold); color: var(--c-text); }
  /* One card per Stage, wrapping on a narrow page: name, level, then the next step. */
  .au-stages { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 20rem), 1fr)); gap: var(--sp-2); }
  .au-stage { display: flex; flex-direction: column; align-items: flex-start; gap: var(--sp-1); padding: var(--sp-2) var(--sp-3); background: var(--c-surface); border: 1px solid var(--c-border); border-radius: var(--radius-sm); min-inline-size: 0; overflow-wrap: anywhere; font-size: var(--text-sm); }
  /* The service link sits in words ("checkout in prod"), so it is underlined (axe link-in-text-block). */
  .au-stage-name a { color: var(--c-accent); text-decoration: underline; font-weight: var(--weight-semibold); }
  .au-next { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-2); }
  .au-next a.t-meta { text-decoration: underline; }
  .au-plan { align-self: stretch; padding: var(--sp-2); background: var(--c-surface-inset); border-radius: var(--radius-xs); }
  .au-head { display: flex; align-items: center; gap: var(--sp-2); }
  .au-head h2 { margin: 0; }
  .au-callers { display: flex; align-items: center; gap: var(--sp-1); }
  .au-none { color: var(--c-text-3); }
  .au-help { flex-basis: 100%; }
  .au-raised bdi { overflow-wrap: anywhere; }
  .au-kinds { display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-4); list-style: none; margin: var(--sp-1) 0 var(--sp-2); padding: 0; font-size: var(--text-sm); color: var(--c-text-2); }
  .au-kind-n { font-weight: var(--weight-semibold); font-variant-numeric: tabular-nums; color: var(--c-text); }
  .au-groups { display: flex; flex-direction: column; gap: var(--sp-3); }
  .au-group-title { margin: var(--sp-2) 0 var(--sp-1); font-size: var(--text-sm); font-weight: var(--weight-semibold); font-style: normal; color: var(--c-text); }
  /* One line per blocker; the detail opens under it. */
  .au-blockers { list-style: none; margin: 0; padding: 0; background: var(--c-surface); border: 1px solid var(--c-border); border-radius: var(--radius-sm); }
  .au-blocker + .au-blocker { border-top: 1px solid var(--c-border-subtle, var(--c-border)); }
  .au-row { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-1) var(--sp-3); padding: var(--sp-2) var(--sp-3); cursor: pointer; list-style: none; }
  .au-row::-webkit-details-marker { display: none; }
  .au-row:hover { background: var(--c-surface-hover); }
  .au-subject { flex: 0 1 16rem; min-inline-size: 0; }
  .au-msg { flex: 1 1 12rem; min-inline-size: 0; }
  .au-count { white-space: nowrap; }
  /* The clipped name opens up whole on hover and whenever the row or its link has
     keyboard focus, where a title tooltip never shows. */
  .au-row:hover .au-subject, .au-row:focus-visible .au-subject { white-space: normal; overflow-wrap: anywhere; }
  .au-detail { padding: 0 var(--sp-3) var(--sp-3) var(--sp-8); }
  .au-detail p { margin: 0 0 var(--sp-1); }
  @media (max-width: 40rem) {
    .au-msg, .au-hasfix { display: none; }
  }
  .au-fix { background: var(--c-surface-inset); padding: var(--sp-2); border-radius: var(--radius-xs); overflow: auto; max-height: 16rem; font-size: var(--text-xs); margin: var(--sp-1) 0; }
  .au-blocker { overflow-wrap: break-word; }
</style>
