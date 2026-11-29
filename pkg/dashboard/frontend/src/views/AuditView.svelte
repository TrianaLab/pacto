<script>
  // The Audit log (#600 P31b, amendment 26i): every artifact and referrer Pacto stored in
  // the connected registries. Completeness per registry first (an unreachable one is
  // Unknown, never empty), then the volume strip with its range selector, the filters
  // (all in the URL), the export of exactly those filters, and Stream or Chain. A zoom on
  // one event keeps the reader's place and offers Verify again.
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { auditUrl, fleetSourcesUrl } from '../lib/router.ts';
  import { formatCount, countOf } from '../lib/format.ts';
  import { formatDateTime } from '../lib/dateFormat.ts';
  import { customRange, timeBounds } from '../lib/timeRange.ts';
  import { saveFile } from '../lib/saveFile.ts';
  import {
    AUDIT_FILTERS, FACET_OF, VERDICT, VERDICT_OPTION, listOf, auditQuery, kindLabel, versionOf, actorParts, isProblem,
    chains, exportName, auditCommand, stripDays, shortDigest, ACTION_GROUPS, neighbours, viewName, readSavedViews, saveView,
  } from '../lib/audit.ts';
  import PageHeader from '../components/PageHeader.svelte';
  import HowToRead from '../components/HowToRead.svelte';
  import Copyable from '../components/Copyable.svelte';
  import DigestText from '../components/DigestText.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import Listbox from '../lib/primitives/Listbox.svelte';
  import TimeRange from '../lib/primitives/TimeRange.svelte';
  import RangeSelector from '../lib/primitives/RangeSelector.svelte';
  import SearchField from '../lib/primitives/SearchField.svelte';
  import Button from '../lib/primitives/Button.svelte';
  import AuditStrip from '../components/figure/AuditStrip.svelte';

  let { capabilities = null, params = {}, refreshTick = 0 } = $props();

  const enabled = $derived(capabilities?.auditLog === true);
  const query = $derived(auditQuery(params));
  const question = $derived(`${JSON.stringify(query)}@@${params.show === 'chain'}`);
  // Chain draws whole histories, so it reads a longer page than Stream.
  const loader = createProductLoader(() => api.audit({ ...query, limit: params.show === 'chain' ? 500 : 50 }));
  $effect(() => { if (enabled) loader.sync(`${question}@@${refreshTick}`, question, question); });
  onDestroy(() => loader.destroy());
  const answer = $derived(loader.answer(question, question));
  const page = $derived(answer.data);
  const error = $derived(loader.error && !page ? loader.error.message || 'Reading the Audit log failed.' : '');

  // Every change goes through the URL: a filter or a new range starts at the first page.
  const go = (patch) => { location.hash = auditUrl({ ...params, cursor: '', ...patch }); };
  const chainView = $derived(params.show === 'chain');
  const unknownRegs = $derived((page?.registries ?? []).filter((r) => r.state === 'unknown'));
  const onlyUnknown = $derived(listOf(params.registry).length > 0 && listOf(params.registry).every((r) => unknownRegs.some((u) => u.registry === r)));

  const optionsOf = (f) => (page?.facets?.[FACET_OF[f.key]] ?? []).map((c) => ({
    value: c.value,
    label: `${f.key === 'verdict' ? VERDICT_OPTION[c.value] ?? c.value : f.key === 'kind' ? kindLabel(c.value) : c.value} (${f.key === 'registry' && unknownRegs.some((u) => u.registry === c.value) ? 'Unknown' : formatCount(c.count)})`,
  }));

  // The volume strip: one bar per day of the last 30, the range selector over it.
  const days = $derived(stripDays(page?.buckets ?? []));
  const edges = $derived(days.length ? [...days.map((d) => d.day), days[days.length - 1].day + 86_400_000] : []);
  const peak = $derived(Math.max(1, ...days.map((d) => d.count)));
  const bounds = $derived(timeBounds(params.range, Date.now(), '30d'));
  const inRange = $derived(days.filter((d) => (bounds.from === undefined || d.day + 86_400_000 > bounds.from) && (bounds.to === undefined || d.day < bounds.to)).reduce((n, d) => n + d.count, 0));

  // Chain pages older history on the reader's ask ("Load older", by cursor): the older
  // pages stay below the first one, which live ticks refresh in place.
  let older = $state.raw([]);
  let olderNext = $state('');
  let olderBusy = $state(false);
  let olderError = $state('');
  let olderFor = '';
  $effect(() => { if (question !== olderFor) { olderFor = question; older = []; olderNext = ''; olderError = ''; } });
  const events = $derived.by(() => {
    if (!page) return [];
    if (!older.length) return page.events;
    const head = new Set(page.events.map((e) => e.digest));
    return [...page.events, ...older.filter((e) => !head.has(e.digest))];
  });
  const nextOlder = $derived(older.length ? olderNext : page?.next ?? '');
  async function loadOlder() {
    const asked = question;
    olderBusy = true;
    olderError = '';
    try {
      const p = await api.audit({ ...query, limit: 500, cursor: nextOlder });
      if (asked !== question) return;
      older = [...older, ...p.events];
      olderNext = p.next ?? '';
    } catch (e) {
      if (asked === question) olderError = e?.message || 'Reading older events failed.';
    } finally {
      olderBusy = false;
    }
  }

  const lists = $derived(page ? chains(events, params.problems === '1') : []);
  const problems = $derived(events.filter(isProblem).length);
  const focused = $derived(params.focus ? events.find((e) => e.digest === params.focus) ?? null : null);
  const cmd = $derived(auditCommand(params));

  const href = (e) => (e.object ? `#/fleet/services/${encodeURIComponent(e.object)}` : fleetSourcesUrl());
  const verdictOf = (e) => (e.dangling ? VERDICT.dangling : VERDICT[e.verdict] ?? VERDICT.unknown);
  const KEY = [
    ...ACTION_GROUPS.map((g) => ({ label: g.label, tone: g.tone })),
    { label: 'Days outside the range are dimmed', glyph: '░' },
  ];

  // Save this view: the applied filters under a name, in this browser only.
  let saved = $state(readSavedViews());
  let savedNote = $state('');
  function saveThis() {
    const name = viewName(params);
    saved = saveView({ name, hash: auditUrl({ ...params, cursor: '', focus: '' }) });
    savedNote = `Saved the view "${name}".`;
  }
  const near = $derived(focused && chainView && page ? neighbours(events, focused) : {});

  let exporting = $state('');
  let exportError = $state('');
  async function download(format) {
    exporting = format; exportError = '';
    try {
      const { text } = await api.auditExport(query, format);
      saveFile(exportName(params, format), text, format === 'csv' ? 'text/csv' : 'application/x-ndjson');
    } catch (e) { exportError = e?.message || 'Exporting the Audit log failed.'; }
    exporting = '';
  }

  let verifying = $state(false);
  let verified = $state(null);
  async function verifyAgain(e) {
    verifying = true; verified = null;
    try { verified = await api.auditVerify({ registry: e.registry, repository: e.repository, digest: e.digest, verdict: e.verdict }); }
    catch (err) { verified = { held: false, why: err?.message || 'The registry could not be asked.' }; }
    verifying = false;
  }
  // The zoom opens where the reader is: once per zoomed digest the card comes into view
  // and takes focus, after it is laid out; a poll that redraws the page never moves it.
  function reveal(node) {
    verified = null;
    requestAnimationFrame(() => { node.scrollIntoView?.({ block: 'nearest' }); node.focus({ preventScroll: true }); });
  }
  // j and k step between the problems of the Chain view, like the buttons.
  function onKey(e) {
    if (!chainView || (e.key !== 'j' && e.key !== 'k')) return;
    const t = e.target;
    if (e.metaKey || e.ctrlKey || e.altKey || e.defaultPrevented || document.querySelector('dialog[open]')
      || (t instanceof HTMLElement && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName)))) return;
    e.preventDefault();
    stepProblem(e.key === 'j' ? 1 : -1);
  }
  function stepProblem(dir) {
    const all = [...document.querySelectorAll('[data-audit-problem]')];
    if (!all.length) return;
    const i = all.findIndex((x) => x === document.activeElement);
    const next = all[(i + dir + all.length) % all.length] ?? all[0];
    next.focus(); next.scrollIntoView?.({ block: 'center' });
  }
</script>

<svelte:window onkeydown={onKey} />

<div class="page audit" data-testid="audit-page">
  <PageHeader glyph="audit" title="Audit log" subtitle="Every artifact and referrer Pacto stored, with who did it and its signature."
    count={page ? countOf(page.total, 'event') : ''} asOf={page?.asOf}>
    {#if enabled}
      <div class="aud-save">
        <Button size="sm" onclick={saveThis} data-testid="audit-save">Save this view</Button>
        <span class="more" role="status">{savedNote}</span>
      </div>
      {#if saved.length}
        <nav class="aud-saved" aria-label="Saved views" data-testid="audit-saved">
          {#each saved as v (v.name)}<a class="chip" href={v.hash}><bdi>{v.name}</bdi></a>{/each}
        </nav>
      {/if}
    {/if}
  </PageHeader>

  {#if !enabled}
    <EmptyState title="This dashboard serves no Audit log" message="Start pacto dashboard with the repositories to read (oci:// sources or --audit-repositories; the chart value dashboard.audit.repositories); the Audit log indexes them. From a terminal, run pacto fleet audit --oci oci://<registry>/<repository>." />
  {:else if error}
    <p class="callout err" role="alert" data-testid="audit-error">{error} <Button size="sm" onclick={() => loader.refresh()}>Try again</Button></p>
  {:else if page}
    <ul class="aud-comp" aria-label="Completeness by registry" data-testid="audit-registries">
      {#each page.registries as r (r.registry)}
        <li class="t-{r.state === 'read' ? 'ok' : 'neutral'}" data-testid="audit-registry">
          <span class="g" aria-hidden="true">{r.state === 'read' ? '✓' : '?'}</span>
          <bdi title={r.registry}>{r.registry}</bdi>
          {#if r.state === 'read'}
            <span class="more">as of {formatDateTime(r.asOf)} · {countOf(r.events, 'event')}</span>
          {:else}
            <span class="more" title={(r.reasons ?? []).join('; ')}>Unknown: not read{r.asOf ? ` since ${formatDateTime(r.asOf)}` : ''}; missing here means unknown, not none</span>
          {/if}
        </li>
      {/each}
    </ul>
    {#if page.hidden}<p class="more" data-testid="audit-hidden">{countOf(page.hidden, 'event')} about services you cannot see are not shown.</p>{/if}

    <figure class="aud-fig" data-testid="audit-strip">
      <figcaption>
        <h2 class="t-subsection-title">When did things happen?</h2>
        <p class="more">{countOf(inRange, 'event')} in the range. Drag the handles or the window to choose a range; double-click resets.</p>
      </figcaption>
      <RangeSelector {edges} from={bounds.from} to={bounds.to} label="Audit log time range"
        onchange={(r) => go({ range: r ? customRange(r.from, r.to) : '' })}>
        <AuditStrip {days} {peak} />
      </RangeSelector>
      <HowToRead items={KEY} />
      <p class="sr-only">{days.filter((d) => d.count).map((d) => `${new Date(d.day).toISOString().slice(0, 10)}: ${d.count}`).join('; ')}</p>
    </figure>

    <div class="aud-f" role="search" aria-label="Filter the audit log">
      {#each AUDIT_FILTERS as f (f.key)}
        <Listbox multiple label={f.label} everything={f.everything} testid="audit-filter-{f.key}"
          options={optionsOf(f)} values={listOf(params[f.key])} onchangeValues={(v) => go({ [f.key]: v.join(',') })} />
      {/each}
      <TimeRange value={params.range || '30d'} fallback="30d" testid="audit-time" onchange={(v) => go({ range: v === '30d' ? '' : v })} />
      <SearchField label="Digest or name@version" value={params.match || ''} placeholder="sha256:…" testid="audit-match" onchange={(e) => go({ match: e.currentTarget.value.trim() })} />
    </div>

    <div class="aud-x" data-testid="audit-export">
      <b>Export {onlyUnknown ? 'Unknown' : countOf(page.total, 'row')}</b>
      <Button size="sm" disabled={!!exporting || onlyUnknown} onclick={() => download('ndjson')} data-testid="audit-export-ndjson">{exporting === 'ndjson' ? 'Exporting…' : 'NDJSON'}</Button>
      <Button size="sm" disabled={!!exporting || onlyUnknown} onclick={() => download('csv')} data-testid="audit-export-csv">{exporting === 'csv' ? 'Exporting…' : 'CSV'}</Button>
      <span class="more">Exactly the filters above. Each row carries its digest and signature verdict; <code>pacto fleet audit verify &lt;file&gt;</code> re-checks it against the registries.</span>
      {#if exportError}<p class="callout err" role="alert">{exportError}</p>{/if}
    </div>

    <nav class="tabs aud-v" aria-label="Show the events as">
      <a href={auditUrl({ ...params, show: '', focus: '' })} aria-current={chainView ? undefined : 'page'} data-testid="audit-stream-tab">Stream</a>
      <a href={auditUrl({ ...params, show: 'chain', focus: '' })} aria-current={chainView ? 'page' : undefined} data-testid="audit-chain-tab">Chain</a>
    </nav>

    {#if focused}
      {#key focused.digest}
      <section class="aud-card" use:reveal tabindex="-1" aria-labelledby="aud-card-h" data-testid="audit-zoom">
        <Button size="sm" href={auditUrl({ ...params, focus: '' })}>← {chainView ? 'Chain' : 'Log'}</Button>
        {#if near.prev || near.up || near.next}
          <nav class="aud-nb" aria-label="Neighbouring revisions" data-testid="audit-neighbours">
            {#if near.prev}<Button size="sm" href={auditUrl({ ...params, focus: near.prev.digest })} aria-label="Earlier revision {near.prev.object || near.prev.repository}@{versionOf(near.prev)}">← {versionOf(near.prev)}</Button>{/if}
            {#if near.up}<Button size="sm" href={auditUrl({ ...params, focus: near.up.digest })} aria-label="The revision it refers to, {near.up.object || near.up.repository}@{versionOf(near.up)}">↑ {versionOf(near.up)}</Button>{/if}
            {#if near.next}<Button size="sm" href={auditUrl({ ...params, focus: near.next.digest })} aria-label="Later revision {near.next.object || near.next.repository}@{versionOf(near.next)}">{versionOf(near.next)} →</Button>{/if}
          </nav>
        {/if}
        <h2 id="aud-card-h" class="t-subsection-title"><bdi>{focused.object || focused.repository}@{versionOf(focused)}</bdi> <span class="more">{focused.action || kindLabel(focused.kind)} · {formatDateTime(focused.time)}</span></h2>
        <p class="t-{verdictOf(focused).tone}" role="status"><span aria-hidden="true">{verdictOf(focused).glyph}</span> {verdictOf(focused).label}</p>
        <dl class="kv">
          <dt>digest</dt><dd><Copyable value={focused.digest} label="digest" /></dd>
          {#if focused.subject}<dt>refers to</dt><dd><Copyable value={focused.subject} label="subject digest" />{#if focused.dangling} <span class="t-err">missing: not in this repository</span>{/if}</dd>{/if}
          <dt>type</dt><dd><code>{focused.kind}</code></dd>
          <dt>actor</dt><dd>{focused.actor || 'unknown actor'}</dd>
          <dt>repository</dt><dd><bdi>{focused.registry}/{focused.repository}</bdi></dd>
        </dl>
        {#if !focused.subject}
          {@const refs = events.filter((x) => x.subject === focused.digest)}
          {#if refs.length}
            <h3 class="t-label">Referrers on this page <span class="more">{refs.length}</span></h3>
            <ul class="aud-refs">{#each refs as r (r.digest)}<li><a href={auditUrl({ ...params, focus: r.digest })}>{r.action || kindLabel(r.kind)}</a> <span class="more">{actorParts(r.actor).who} · {shortDigest(r.digest)}</span></li>{/each}</ul>
          {/if}
        {/if}
        <div class="actions">
          <Button variant="primary" disabled={verifying} onclick={() => verifyAgain(focused)} data-testid="audit-verify">{verifying ? 'Verifying…' : 'Verify again'}</Button>
          {#if focused.object}<Button href={href(focused)}>Open {focused.object}</Button>{/if}
        </div>
        {#if verified}
          <p class="t-{verified.held ? 'ok' : 'err'}" role="status" data-testid="audit-verified">{verified.held ? `Still holds: present and ${verified.verdict}, read ${formatDateTime(verified.asOf)}.` : `Does not hold: ${verified.why}`}</p>
        {/if}
      </section>
      {/key}
    {/if}

    {#if onlyUnknown}
      <p class="callout warn" role="status" data-testid="audit-unknown"><b>Unknown</b> {listOf(params.registry).join(', ')} could not be read; its events cannot be listed. Missing here means unknown, not none.</p>
    {:else if !page.events.length}
      <p class="empty" data-testid="audit-empty">No event matches these filters.</p>
    {:else if chainView}
      <section class="ch" aria-labelledby="ch-h" data-testid="audit-chain">
        <h2 id="ch-h" class="t-subsection-title">{countOf(lists.length, 'chain')} <span class="more">{older.length ? 'loaded so far' : 'on this page'}</span></h2>
        <p class="more">Each block is addressed by its digest; referrers hang below the digest they refer to, and a break says why.</p>
        <p class="ch-keys">
          <Button size="sm" role="button" aria-pressed={params.problems === '1'} href={auditUrl({ ...params, problems: params.problems === '1' ? '' : '1' })}>Only problems</Button>
          <Button size="sm" onclick={() => stepProblem(1)} aria-keyshortcuts="j">Next problem (j)</Button>
          <Button size="sm" onclick={() => stepProblem(-1)} aria-keyshortcuts="k">Previous problem (k)</Button>
          <span class="more">{countOf(problems, 'problem')}: dangling referrers, invalid or untrusted signatures, unsigned artifacts</span>
        </p>
        {#each lists as c (c.key)}
          <section class="ch-o" aria-label="{c.object}, {c.kind} in {c.registry}" data-testid="audit-chain-object">
            <h3 class="t-label"><bdi>{c.object}</bdi> <span class="more">{c.kind} · {c.registry} · {countOf(c.blocks.length, 'revision')}</span></h3>
            <ol class="ch-row">
              {#each c.blocks as b, i (b.event.digest)}
                <li class="ch-b">
                  {#if i}<span class="ch-link more" title="refers to {c.blocks[i - 1].event.digest}">↦ {shortDigest(c.blocks[i - 1].event.digest)}</span>{/if}
                  <a class="ch-blk t-{verdictOf(b.event).tone}" href={auditUrl({ ...params, focus: b.event.digest })} data-audit-problem={isProblem(b.event) ? '' : undefined}>
                    <b><bdi>{versionOf(b.event)}</bdi></b>
                    <span class="more">{b.event.action || kindLabel(b.event.kind)} · {formatDateTime(b.event.time)}</span>
                    <span class="mono more" title={b.event.digest}>{shortDigest(b.event.digest)}</span>
                    {#if isProblem(b.event)}<span><span aria-hidden="true">{verdictOf(b.event).glyph}</span> {verdictOf(b.event).label}</span>{/if}
                  </a>
                  {#if b.referrers.length}
                    <ul class="ch-refs" aria-label="Referrers of {versionOf(b.event)}">
                      {#each b.referrers as r (r.digest)}
                        <li><a href={auditUrl({ ...params, focus: r.digest })} data-audit-problem={isProblem(r) ? '' : undefined}>{r.action || kindLabel(r.kind)}</a> <span class="more">{actorParts(r.actor).who}{isProblem(r) ? ` · ${verdictOf(r).label}` : ''}</span></li>
                      {/each}
                    </ul>
                  {/if}
                </li>
              {/each}
            </ol>
            {#if c.loose.length}
              <ul class="ch-dangling" aria-label="Referrers without their subject here">
                {#each c.loose as r (r.digest)}
                  <li class="t-{r.dangling ? 'err' : 'neutral'}">
                    <span aria-hidden="true">┄</span>
                    <a href={auditUrl({ ...params, focus: r.digest })} data-audit-problem={isProblem(r) ? '' : undefined}>{r.dangling ? 'missing subject' : 'subject outside these filters'}</a>
                    <span class="more">{r.action || kindLabel(r.kind)} by {actorParts(r.actor).who} · refers to {shortDigest(r.subject ?? '')}{r.dangling ? ': deleted or never pushed' : '; clear a filter or widen the range to see it'}</span>
                  </li>
                {/each}
              </ul>
            {/if}
          </section>
        {/each}
        {#if nextOlder}
          <p class="aud-pages">
            <Button size="sm" onclick={loadOlder} disabled={olderBusy} data-testid="audit-chain-older">{olderBusy ? 'Loading older…' : 'Load older'}</Button>
            {#if olderError}<span class="more" role="alert">{olderError}</span>{/if}
          </p>
        {/if}
      </section>
    {:else}
      <section aria-labelledby="aud-h" data-testid="audit-stream">
        <h2 id="aud-h" class="t-subsection-title">{countOf(page.total, 'event')} <span class="more">newest first{unknownRegs.length ? ` · ${unknownRegs.map((r) => r.registry).join(', ')} Unknown` : ''}</span></h2>
        <ul class="aud-list">
          {#each page.events as e (e.digest)}
            {@const a = actorParts(e.actor)}
            {@const v = verdictOf(e)}
            <li class="aud-e" data-testid="audit-event">
              <span class="mono more">{formatDateTime(e.time)}</span>
              <span><b>{a.who}</b>{#if a.onBehalfOf} <span class="more">on behalf of {a.onBehalfOf}</span>{/if}
                <span class="tag">{e.action || kindLabel(e.kind)}</span>
                <a href={href(e)}><bdi>{e.object || e.repository}@{versionOf(e)}</bdi></a>
                <span class="more">{kindLabel(e.kind)} · <bdi>{e.registry}</bdi></span></span>
              <span class="aud-dig"><DigestText text={e.digest} /></span>
              <span class="t-{v.tone}"><span aria-hidden="true">{v.glyph}</span> {v.label}</span>
              <Button size="sm" href={auditUrl({ ...params, focus: e.digest })} aria-label="Details and referrers of {e.object || e.repository}@{versionOf(e)}">Details</Button>
            </li>
          {/each}
        </ul>
        {#if page.next || params.cursor}
          <p class="aud-pages">
            {#if params.cursor}<Button size="sm" href={auditUrl({ ...params, cursor: '', focus: '' })}>First page</Button>{/if}
            {#if page.next}<Button size="sm" href={auditUrl({ ...params, cursor: page.next, focus: '' })} data-testid="audit-next">Next page</Button>{/if}
          </p>
        {/if}
      </section>
    {/if}

    <details class="disclosure aud-code">
      <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>The same read from a terminal or an agent</summary>
      <p><Copyable value={cmd} label="command" /></p>
      <p class="more">Agents read it with <code>pacto_fleet_audit</code>, paged, with asOf and completeness per registry.</p>
    </details>
  {:else}
    <p class="more" aria-busy="true">Reading the Audit log…</p>
  {/if}
</div>

<style>
  .aud-comp { list-style: none; padding: 0; display: flex; flex-wrap: wrap; gap: var(--sp-2, 8px) var(--sp-4, 16px); }
  .aud-comp li { display: flex; flex-wrap: wrap; gap: 0 var(--sp-2); align-items: baseline; min-width: 0; }
  .aud-f { display: flex; flex-wrap: wrap; gap: var(--sp-2, 8px); align-items: end; margin-block: var(--sp-3, 12px); }
  .aud-x { display: flex; flex-wrap: wrap; gap: var(--sp-2, 8px); align-items: center; margin-block: var(--sp-3, 12px); }
  .aud-list, .aud-refs, .ch-refs, .ch-dangling { list-style: none; padding: 0; }
  .aud-e { display: grid; grid-template-columns: minmax(0, 9rem) minmax(0, 1fr); gap: var(--sp-1) var(--sp-3); padding-block: var(--sp-2, 8px); border-bottom: 1px solid var(--c-border); }
  .aud-e > :nth-child(n + 3) { grid-column: 2; }
  .aud-dig { overflow-wrap: anywhere; min-width: 0; }
  .aud-e > *, .aud-e bdi, .aud-e b, .aud-comp li > *, .ch-refs li, .ch-dangling li, .ch-blk > *, .aud-card dd, .aud-card dd bdi, .aud-refs li, .aud-refs li > * { overflow-wrap: anywhere; min-width: 0; }
  .aud-card { border: 1px solid var(--c-border); border-radius: var(--radius); padding: var(--sp-3, 12px); margin-block: var(--sp-3, 12px); }
  .ch-row { list-style: none; padding: 0; display: flex; flex-wrap: wrap; gap: var(--sp-2, 8px); }
  .ch-b { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; max-width: 100%; }
  .ch-blk { display: flex; flex-direction: column; border: 1px solid var(--c-border); border-radius: var(--radius); padding: var(--sp-2, 8px); min-height: 44px; }
  .aud-v { display: flex; gap: var(--sp-3); }
  .ch-refs a, .aud-refs a, .ch-dangling a { text-decoration: underline; }
  .aud-pages, .aud-nb, .aud-save, .aud-saved { display: flex; flex-wrap: wrap; gap: var(--sp-2, 8px); align-items: center; }
  .aud-saved a { overflow-wrap: anywhere; min-width: 0; }
</style>
