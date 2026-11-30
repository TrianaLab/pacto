<script>
  import Person from '../components/Person.svelte';
  import AgentPrompt from '../components/AgentPrompt.svelte';
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { deliveryPublishUrl, fleetEntityUrl } from '../lib/router.ts';
  import { deliveryServiceUrl } from '../lib/deliveryLinks.svelte.ts';
  import { urlInt, limitParam } from '../lib/paging.ts';
  import { formatCount, countOf } from '../lib/format.ts';
  import Pager from '../components/Pager.svelte';
  import ListFilter from '../components/ListFilter.svelte';
  import { shortDigest, sentence, timeLabel, lifecycleWords, memberRefusalLine, refusalRows, isCommand } from '../lib/delivery.ts';
  import { publisherSourceLabel } from '../lib/publisherSource.ts';
  import ProvenanceMark from '../components/ProvenanceMark.svelte';
  import PageHeader from '../components/PageHeader.svelte';
  import DeliveryNav from '../components/DeliveryNav.svelte';
  import DeliveryProblem from '../components/DeliveryProblem.svelte';
  import ListingNote from '../components/ListingNote.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import Copyable from '../components/Copyable.svelte';
  import CappedList from '../components/CappedList.svelte';
  import DeliveryLead from '../components/DeliveryLead.svelte';
  import PublishFigure from '../components/figure/PublishFigure.svelte';
  import DeliveryServiceFilter from '../components/DeliveryServiceFilter.svelte';
  import DeliveryLifecycle from '../components/DeliveryLifecycle.svelte';
  import PublisherTrust from '../components/PublisherTrust.svelte';
  import ShowAll from '../components/ShowAll.svelte';
  import Button from '../lib/primitives/Button.svelte';
  import { cap } from '../lib/cap.svelte.ts';

  // Published versions per service, whether their signature was checked and
  // where each one runs or was verified, paged by service on the server.
  // signed narrows the list to the services whose every version is signed (yes),
  // that have an unsigned version (no) or a signature not known here (unknown):
  // the figure's three lanes. `service` and `domain` narrow it to one exact service,
  // from a service page's link; every link the page builds keeps them.
  let { offset = '', limit = '', q = '', signed = '', service = '', domain = '', refreshTick = 0 } = $props();
  const keep = $derived({ service: service || undefined, domain: (service && domain) || undefined });

  const loader = createProductLoader(() => api.deliveryPublished({
    offset: urlInt(offset) || undefined, limit: urlInt(limit) || undefined, q: q || undefined,
    // The router passes any string; the server refuses one it does not know.
    signed: /** @type {any} */ (signed || undefined),
    service: service || undefined, domain: keep.domain,
  }));
  const question = $derived(`${urlInt(offset)}@@${urlInt(limit)}@@${q}@@${signed}@@${keep.domain}/${service}`);
  // The same question without its page: turning a page keeps the rows on screen.
  const listQuestion = $derived(`${q}@@${signed}@@${keep.domain}/${service}`);
  $effect(() => { loader.sync(`${question}@@${refreshTick}`, question, listQuestion); });
  onDestroy(() => loader.destroy());

  const answer = $derived(loader.answer(question, listQuestion));
  const data = $derived(answer.data);
  const services = $derived(data?.services ?? []);
  const serviceTotal = $derived(data?.page?.total ?? services.length);
  const href = (off, lim) => deliveryPublishUrl({ q, signed, ...keep, offset: off, limit: limitParam(lim, limit, data?.page?.limit ?? lim) });
  // A version's lifecycle opens under its row (its version links its fleet revision
  // when one is known): the panel asks /api/delivery/lifecycle by artifact digest, in the domain the service's
  // Stages name (the server lists a service once per domain).
  let lifecycle = $state({});

  // Publishes and promotes Pacto refused, for whoever supervises: the check
  // that refused each, for the version rule the bump the change needs and,
  // for a refused promote, its Stage and operation record, and for a member's
  // refusal, the member (514-S6). Its own read,
  // so a cluster that keeps no record of them never hides the versions.
  const refusalsLoader = createProductLoader(() => api.deliveryRefusals());
  $effect(() => { refusalsLoader.sync(String(refreshTick)); });
  onDestroy(() => refusalsLoader.destroy());
  const refused = $derived(refusalsLoader.data);
  // A service shows its newest few versions and each version its first few
  // Stages, running and failed first, so one page stays one page. open holds
  // what the reader asked to see whole, keyed by service (and digest).
  const VERSIONS = 5;
  let open = $state({});
  // Running and failed first, so the list a count opens leads with what matters.
  const stagesFirst = (stages) => [...(stages ?? [])].sort((a, b) => (b.running || b.failed ? 1 : 0) - (a.running || a.failed ? 1 : 0));
  // The page's answer: how many publishes and promotes Pacto refused lately, when the
  // cluster keeps a record of them.
  // Refused provisions are rows of the same list, counted with it (provisionTotal is the count
  // before the server keeps the newest 20) and merged into it newest first.
  const provisionRefused = $derived(refused?.provision ?? []);
  const refusedTotal = $derived((refused?.total ?? refused?.refusals?.length ?? 0) + (refused?.provisionTotal ?? provisionRefused.length));
  const refusedRows = $derived(refusalRows(refused?.refusals ?? [], provisionRefused));
  const lead = $derived(!refused ? null
    : !refused.recorded ? { head: 'Refusals are not recorded here.', rest: '' }
    : refusedTotal ? { head: `${formatCount(refusedTotal)} refused lately.`, rest: refused.completeness === 'partial' ? 'There may be more.' : '' }
    : { head: 'Nothing refused lately.', rest: refused.completeness === 'partial' ? 'The list may be incomplete.' : '' });
  // Each version's signature, said once for the page: a version is marked only
  // where its state differs from the most common one (a tie leaves the
  // unsigned ones marked). Unknown is its own state,
  // never drawn as unsigned.
  const SIG = {
    signed: { tone: 'badge-ok', mark: lifecycleWords.signature.signed, line: 'Signature checked on every version shown' },
    unknown: { tone: 'badge-neutral', mark: lifecycleWords.signature.unknown, line: 'Signature not known here for the versions shown' },
    unsigned: { tone: 'badge-warn', mark: lifecycleWords.signature.unsigned, line: 'No signature verified on the versions shown' },
  };
  const shown = $derived(services.flatMap((svc) => svc.versions ?? []));
  const sigOf = (v) => (SIG[v.signature] ? v.signature : 'unknown');
  const sigCommon = $derived(Object.keys(SIG).reduce((best, k) => (shown.filter((v) => sigOf(v) === k).length > shown.filter((v) => sigOf(v) === best).length ? k : best), 'signed'));
  const sigMixed = $derived(new Set(shown.map(sigOf)).size > 1);
  const sigLine = $derived(!shown.length ? '' : `${SIG[sigCommon].line}${sigMixed ? ', except where marked' : ''}.`);
  // A service whose Stage watches the registry gets one publisher line: what
  // accepted its newest accepted version (else what the watch judges against),
  // the details in the mark and the last few checks folded.
  const CHECKS = 5;
  const accepted = (p) => (p.verdicts ?? []).find((v) => v.verdict === 'accepted');
  const publisherLine = (p) => {
    const acc = accepted(p), label = publisherSourceLabel(acc?.source ?? p.source);
    return label === 'no publisher check' ? 'No publisher check: only a pinned signer is accepted' : `${acc ? 'Accepted by' : 'Checked against'} ${label}`;
  };
  const publisherTip = (p) => {
    const acc = accepted(p);
    return [
      acc?.source === 'pin' && acc.identity && `Pinned signer ${acc.identity.subject}${p.pinAt ? `, pin signed ${timeLabel(p.pinAt)}` : ''}.`,
      p.rule && `Rule: issuer ${p.rule.issuer}, subject ${p.rule.subject}.`,
      p.policyRef && `Policy ${p.policyRef}${p.policyDigest ? ` at ${p.policyDigest}` : ''}${p.policyAt ? `, signed ${timeLabel(p.policyAt)}` : ''}.`,
      p.message,
    ].filter(Boolean).join(' ') || 'No rule or policy is read here.';
  };
  // The refusals page in place: the newest ten, then all the server sent.
  const refusedCap = cap(10);
  // The command that reads a refused promote's signed record, where the refusal names one.
  const nextCommand = (r) => (r.record && r.namespace && r.stage ? `pacto delivery record get ${r.record} --namespace ${r.namespace} --stage ${r.stage}` : '');
  const BUMPS = { major: 'a major version', minor: 'at least a minor version', patch: 'a patch version' };
</script>

<div class="product-page">
  <PageHeader
    title="Published versions"
    count={data ? countOf(serviceTotal, 'service') : ''}
    asOf={data?.asOf}
    revalidating={!!data && loader.loading}
    paging={answer.paging}
  >
    {#if lead}<DeliveryLead head={lead.head} rest={lead.rest} tipLabel="Published versions"
      tip="The versions your environments know about, whether their signature was checked and where each one runs, and the publishes and promotes Pacto or a member refused." />{/if}
  </PageHeader>
  <DeliveryNav current="delivery-publish" />
  <DeliveryServiceFilter {service} {domain} clear={deliveryPublishUrl({ q, signed })} />
  {#if data?.counts?.services}<PublishFigure counts={data.counts} href={(s) => deliveryPublishUrl({ q, signed: s, ...keep })} serviceHref={deliveryServiceUrl} />{/if}

  <!-- The refused publishes and promotes are a count that opens: the versions are what the page lists. -->
  <section class="pv-refused" aria-labelledby="pv-refused" data-testid="refused-publishes">
    {#if !refused && refusalsLoader.loading}
      <h2 id="pv-refused" class="t-section-title">Refused publishes and promotes</h2>
      <p class="t-body-2" role="status">Reading refusals…</p>
    {:else if !refused && refusalsLoader.error}
      <h2 id="pv-refused" class="t-section-title">Refused publishes and promotes</h2>
      <p class="t-body-2 pv-err" role="alert">Could not read refusals: {refusalsLoader.error?.message || refusalsLoader.error}. <Button size="sm" onclick={() => refusalsLoader.refresh()}>Retry</Button></p>
    {:else if refused}
      {#if refused.recorded && refused.completeness === 'partial'}
        <p class="t-body-2 pv-partial" role="status" data-testid="refused-partial">This list may be incomplete{#if refused.note}: {refused.note}{/if}.{#if refused.unreadable?.length}{' '}Could not read: <CappedList items={refused.unreadable} max={3} inline={true} label="Repositories Pacto could not read">{#snippet item(u)}{u}{/snippet}</CappedList>.{/if}</p>
      {/if}
      <!-- Open when a refusal is the page's answer, so the answer is on screen. -->
      <details class="disclosure pv-fold" open={!!(refused.recorded && refusedTotal)}>
        <summary>
          <span class="disclosure-caret" data-motion aria-hidden="true"></span>
          <h2 id="pv-refused" class="t-section-title">{provisionRefused.length ? 'Refused publishes, promotes and provisions' : 'Refused publishes and promotes'}</h2>
          <span class="badge {refused.recorded && refusedTotal ? 'badge-err' : 'badge-neutral'}" data-testid="refused-chip">{refused.recorded ? formatCount(refusedTotal) : 'Not recorded'}</span>
        </summary>
        <div class="pv-fold-body">
          {#if !refused.recorded}
            <p class="t-body-2 pv-none" data-testid="refused-unrecorded">This cluster keeps no record of refused publishes or promotes, so none can be shown here. <code>pacto publish</code> shows a refusal and the version bump it needs to whoever ran it.</p>
          {:else}
            {#if refusedTotal > refusedRows.length}<p class="t-meta" data-testid="refused-count">(the latest {formatCount(refusedRows.length)} of {formatCount(refusedTotal)})</p>{/if}
            {#if refused.completeness !== 'partial' && refused.note}<p class="t-meta" data-testid="refused-note">{sentence(refused.note)}</p>{/if}
            {#if !refusedRows.length}
              <p class="t-body-2 pv-none">Nothing was refused{refused.completeness === 'partial' ? ' that Pacto could read' : ''}.</p>
            {:else}
              <ul class="pl-list">
                {#each refusedCap.slice(refusedRows) as row, i (row.kind + '#' + i)}
                  {#if row.kind === 'publish'}{@const r = row.r}
                  <li class="pl-row pl-row--stack pv-row">
                    <div class="pv-rhead" data-testid="refused-head">
                      <strong>{r.service} {r.version}</strong>
                      {#if r.check === 'member'}{@const where = [r.cluster, r.namespace && r.stage ? `${r.namespace}/${r.stage}` : r.stage].filter(Boolean).join(', ')}<span class="t-meta" title={where}>on <bdi class="pv-member">{r.cluster}</bdi></span>
                      {:else if r.stage}{@const where = r.namespace ? `${r.namespace}/${r.stage}` : r.stage}<span class="t-meta">on <bdi class="pv-stage" title={where}>{where}</bdi></span>{/if}
                      {#if r.check === 'member'}<span class="badge badge-err" title={[r.code, r.digest].filter(Boolean).join(', ') || undefined}>Refused on a member</span>{:else if r.requiredBump}<span class="badge badge-err">Needs {BUMPS[r.requiredBump] ?? r.requiredBump}</span>{:else if r.check === 'manifests'}<span class="badge badge-err" title={[r.code, r.digest].filter(Boolean).join(', ') || undefined}>Refused promote</span>{:else}<span class="badge badge-err">Refused: {r.check}</span>{/if}
                      {#if r.verified}<span class="badge badge-ok">Signed record</span>{/if}
                      {#if r.record}<Copyable value={r.record} label="operation record id" iconOnly={true} />{/if}
                    </div>
                    <p class="t-body-2">{r.check === 'member' ? memberRefusalLine(r) : sentence(r.reason)}{#if r.baseline}{' '}Compared with {r.baseline}.{/if}</p>
                    {#if r.code}<p class="t-meta pv-code" data-testid="refused-code">Code <code>{r.code}</code></p>{/if}
                    {#if r.cli || nextCommand(r)}{@const next = r.cli || nextCommand(r)}<p class="t-body-2 pv-next" data-testid="refused-next">Next: {#if isCommand(next)}<Copyable value={next} label="next command" />{:else}<bdi class="pv-wrap">{next}</bdi>{/if} <AgentPrompt goal={`Resolve the refused publish: ${sentence(r.reason)}`} cli={isCommand(next) ? next : ''} codes={r.code ? [r.code] : []} /></p>{/if}
                    <p class="t-meta">{#if r.actor}By <Person user={r.actor} />,{' '}{/if}<time datetime={r.at}>{timeLabel(r.at)}</time></p>
                  </li>
                  {:else}{@const r = row.r}{@const where = `${r.namespace}/${r.stage}`}
                  <li class="pl-row pl-row--stack pv-row" data-testid="refused-provision">
                    <div class="pv-rhead" data-testid="refused-head">
                      <strong><bdi title={r.service.name}>{r.service.name}</bdi></strong>
                      <span class="t-meta">on <bdi class="pv-stage" title={where}>{where}</bdi>{#if r.environment}, <bdi>{r.environment}</bdi>{/if}</span>
                      <span class="badge badge-err">Refused provision</span>
                      {#if r.verified}<span class="badge badge-ok">Signed record</span>{/if}
                      {#if r.record}<Copyable value={r.record} label="operation record id" iconOnly={true} />{/if}
                    </div>
                    <p class="t-body-2">{sentence(r.message)}{#each r.codes ?? [] as c (c)}{' '}<code class="pv-code">{c}</code>{/each}</p>
                    {#if r.next}<p class="t-body-2 pv-next" data-testid="refused-next">Next: <code title={r.next}>{r.next}</code></p>{/if}
                    <p class="t-meta"><time datetime={r.at}>{timeLabel(r.at)}</time></p>
                  </li>
                  {/if}
                {/each}
              </ul>
              <ShowAll cap={refusedCap} total={refusedRows.length} noun="refusals" testid="refused-more" />
            {/if}
          {/if}
        </div>
      </details>
    {/if}
  </section>

  <PublisherTrust query={{ offset: urlInt(offset) || undefined, limit: urlInt(limit) || undefined, q: q || undefined, service: service || undefined, domain: keep.domain }} {refreshTick} />

  <h2 class="t-section-title" data-view-total={data ? serviceTotal : undefined}>Versions by service</h2>
  {#if signed}<p class="t-meta">{signed === 'no' ? 'Services with a version that is not signed, and only those versions.' : signed === 'unknown' ? 'Services with a version whose signature is not known here, and only those versions.' : 'Services whose every version is signed.'} <a href={deliveryPublishUrl({ q, ...keep })}>Show every service</a></p>{/if}
  <ListFilter value={q} href={(v) => deliveryPublishUrl({ q: v, signed, ...keep })} label="Filter services by name" placeholder="Service" testid="published-filter" />
  {#if !data && loader.loading}
    <EmptyState loading={true} rows={4} />
  {:else if !data && loader.error}
    <DeliveryProblem error={loader.error} onRetry={() => loader.refresh()} />
  {:else if data}
    <ListingNote listing={data} error={loader.error} onRetry={() => loader.refresh()} />
    {#if sigLine}<p class="t-meta pv-sigline" data-testid="published-signatures">{sigLine}</p>{/if}
    {#if services.length === 0 && q}
      <div class="state-box"><h2>Nothing matches the filter</h2><p>No service you can see matches “{q}”.</p></div>
    {:else if services.length === 0}
      <div class="state-box"><h2>Nothing published yet</h2><p>No environment you can see knows a version. Publish one with <code>pacto publish</code>.</p></div>
    {:else}
      {#each services as svc (svc.service + '@' + (svc.domain ?? ''))}
        {@const id = svc.domain ? `${svc.service}@${svc.domain}` : svc.service}
        <section class="pv-svc" aria-labelledby={`pv-${id}`}>
          <h2 id={`pv-${id}`} class="t-section-title"><a href={deliveryServiceUrl(svc.service)}>{svc.service}</a>{#if svc.domain}{' '}<span class="t-meta"><bdi>{svc.domain}</bdi></span>{/if}</h2>
          {#if svc.publisher}
            {@const p = svc.publisher}
            <div class="pv-publisher t-meta">
              <p data-testid="published-publisher">{publisherLine(p)} <ProvenanceMark label={`What accepts versions of ${svc.service}`} text={publisherTip(p)} /></p>
              {#if p.verdicts?.length}
                <details class="pv-checks" data-testid="published-publisher-checks">
                  <summary>Recent publisher checks</summary>
                  <ul>
                    {#each p.verdicts.slice(0, CHECKS) as v, i (v.digest + '#' + i)}
                      {@const verdict = `${v.verdict.replace('-', ' ')}${v.verdict === 'accepted' ? ` by ${publisherSourceLabel(v.source)}` : ''}`}
                      <!-- The verdict leads, so a long version is what gets cut; the title keeps the whole line. -->
                      <li title={`${v.version || v.digest} ${verdict}: ${v.reason}`}><span class="pv-verdict">{verdict[0].toUpperCase() + verdict.slice(1)}</span> <bdi class="pv-mono">{v.version || shortDigest(v.digest)}</bdi>: {v.reason}</li>
                    {/each}
                  </ul>
                </details>
              {/if}
            </div>
          {/if}
          <ul class="pl-list">
            {#each open[id] ? (svc.versions ?? []) : (svc.versions ?? []).slice(0, VERSIONS) as v (v.digest)}
              {@const sk = `${id}@${v.digest}`}
              {@const stages = stagesFirst(v.stages)}
              <li class="pl-row pl-row--stack pv-row">
                <!-- The version, its signature where it differs and where it runs as a count that
                     opens the per-environment list; then its whole digest and contract, copyable. -->
                <div class="pv-head">
                  <strong class="pv-ver">{#if v.revision && v.version}<a href={fleetEntityUrl('revision', v.revision)}>{v.version}</a>{:else}{v.version ?? ''}{/if}</strong>
                  {#if sigMixed && sigOf(v) !== sigCommon}<span class="badge {SIG[sigOf(v)].tone}">{SIG[sigOf(v)].mark}</span>{/if}
                  <span class="pv-acts">
                    {#if stages.length}
                      {@const running = stages.filter((on) => on.running).length}
                      {@const failed = stages.filter((on) => on.failed).length}
                      <Button size="sm" class="pv-envs" aria-expanded={!!open[sk]} data-testid="published-envs" onclick={() => { open[sk] = !open[sk]; }}>{formatCount(stages.length)} environment{stages.length === 1 ? '' : 's'}{#if running}, {formatCount(running)} running{/if}{#if failed}, {formatCount(failed)} failed{/if}</Button>
                    {/if}
                    <Button size="sm" class="pv-envs" aria-expanded={!!lifecycle[sk]} aria-label={`Lifecycle of ${svc.service} ${v.version || shortDigest(v.digest)}`}
                      onclick={() => { lifecycle[sk] = !lifecycle[sk]; }}>Lifecycle</Button>
                  </span>
                </div>
                <p class="t-meta pv-ids"><Copyable value={v.digest} label="digest" />{#if v.contract}{' '}<span class="pv-contract">Contract <Copyable value={v.contract} label="contract reference" /></span>{/if}</p>
                {#if v.sourceRevision}<p class="t-meta pv-source" title={v.sourceRevision}>Source revision <bdi class="pv-mono">{v.sourceRevision}</bdi>, an annotation, not signed</p>{/if}
                {#if open[sk]}
                  <p class="t-body-2 pv-stages" data-testid="published-stages">
                    {#each stages as on (on.namespace + '/' + on.stage)}
                      <span class="pv-stage">{on.environment}: {on.running ? 'running' : 'known'}{#if on.verified}, verified{/if}{#if on.failed}, failed{/if}</span>{' '}
                    {/each}
                  </p>
                {/if}
                {#if lifecycle[sk]}<DeliveryLifecycle query={{ service: svc.service, domain: svc.domain ?? '', digest: v.digest }} />{/if}
              </li>
            {/each}
          </ul>
          {#if (svc.versions?.length ?? 0) > VERSIONS}<Button size="sm" class="pv-more" aria-expanded={!!open[id]} onclick={() => { open[id] = !open[id]; }}>{open[id] ? 'Show fewer' : `Show all ${formatCount(svc.versions.length)} versions`}</Button>{/if}
        </section>
      {/each}
      <Pager page={data.page} {href} label="Pages of services" noun="services" testid="published-pager" />
    {/if}
  {/if}
</div>

<style>
  .pv-svc { display: flex; flex-direction: column; gap: var(--sp-2); }
  .pv-svc h2 a { color: var(--c-accent); }
  .pv-row { gap: var(--sp-1); padding: var(--sp-1) var(--sp-3); min-width: 0; overflow-wrap: break-word; }
  .pv-stage, .pv-member, .pv-head > strong, .pv-rhead > strong { min-width: 0; overflow-wrap: anywhere; }
  .pv-rhead > .t-meta { min-width: 0; overflow-wrap: anywhere; }
  .pv-code, .pv-next code, .pv-wrap { overflow-wrap: anywhere; }
  /* "Next:" and its copyable command keep a clear gap, wrapped or not. */
  .pv-next { display: flex; flex-wrap: wrap; align-items: baseline; column-gap: var(--sp-2); min-inline-size: 0; }
  /* A refusal's head stays one wrapping line at every width: the versions grid
     below would stretch its badge across a column and push its record mark
     onto a second row. */
  .pv-head, .pv-rhead { display: flex; gap: var(--sp-2); align-items: center; flex-wrap: wrap; }
  .pv-sigline { margin: 0; }
  .pv-ver { min-inline-size: 0; overflow-wrap: anywhere; }
  .pv-acts :global(.pv-envs) { min-height: 26px; padding: 0 var(--sp-2); }
  .pv-ids { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-3); min-inline-size: 0; }
  .pv-contract, .pv-stages, .pv-row p, .pv-refused > p { margin: 0; }
  .pv-contract { display: inline-flex; align-items: center; gap: var(--sp-1); min-width: 0; max-width: 100%; }
  .pv-acts { display: inline-flex; flex-wrap: wrap; gap: var(--sp-1); justify-self: end; flex: 1 0 auto; justify-content: flex-end; }
  .pv-code { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1); overflow-wrap: anywhere; }
  .pv-source { overflow-wrap: anywhere; }
  .pv-mono { font-family: var(--font-mono); }
  .pv-refused { display: flex; flex-direction: column; gap: var(--sp-2); }
  .pv-fold > summary h2 { margin: 0; }
  .pv-fold-body { display: flex; flex-direction: column; gap: var(--sp-2); margin-top: var(--sp-2); }
  .pv-fold-body > p { margin: 0; }
  .pv-none { color: var(--c-text-3); }
  .pv-err { color: var(--c-err); }
  /* A possibly incomplete list is the unknown family: neutral, with the hatch as a band
     on its leading edge so the pattern never sits under the words. */
  .pv-partial { padding: var(--sp-2) var(--sp-3) var(--sp-2) var(--sp-5); border-radius: var(--radius-sm); background: var(--c-hatch) left / 6px 100% no-repeat, var(--c-neutral-bg); color: var(--c-text-2); border: 1px solid var(--c-neutral); }
  .pv-stages { display: flex; gap: var(--sp-3); flex-wrap: wrap; align-items: center; }
  .pv-svc :global(.pv-more) { align-self: flex-start; }
  .pv-publisher { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  .pv-publisher p { display: inline-flex; align-items: center; gap: var(--sp-1); margin: 0; }
  .pv-checks > summary { cursor: pointer; }
  .pv-checks ul { margin: var(--sp-1) 0 0; padding-left: var(--sp-5); }
  /* A check is cut to one line, whole on hover. */
  .pv-checks li { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  @media (pointer: coarse) { .pv-checks > summary { min-block-size: 44px; display: flex; align-items: center; } }
  .state-box { display: flex; flex-direction: column; align-items: center; gap: var(--sp-2); padding: var(--sp-8) var(--sp-4); text-align: center; color: var(--c-text-3); }
  .state-box h2 { color: var(--c-text-2); }
</style>
