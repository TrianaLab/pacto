<script>
  // Home showing a team (D8, amendment 26g): what needs that team first, beside the fleet
  // map narrowed to it. The Showing filter (URL key `showing`) starts on your teams; it
  // may name another team, and then "Waiting for you" stays on top of the page. The one
  // most important item heads the page in one sentence with its asOf and sources; the
  // queue lists the rest in three groups: Fix (the attention items of the team's
  // services), Decide (the held changes the team may answer) and Review (what Pacto
  // cannot tell and what changed since your last visit).
  // Fix leads when something of yours is broken, otherwise the decisions others wait on
  // lead. j and k move through the list; the map follows the focused problem. When nothing
  // needs you the map dims and "All clear" is the only text. Unknown is never all clear: a
  // partial snapshot or an item Pacto cannot judge withholds it.
  // The page follows the approved mockup (#600 P37b): Now live and What Pacto did for you
  // on top, the queue left of the map, then the groups by attention and the folds. With
  // nobody named (no team), it shows what needs attention across the fleet under the
  // Waiting for you strip, which says why nothing is routed to you.
  import AgentPrompt from '../components/AgentPrompt.svelte';
  import { keepEqual } from '../lib/keepEqual.ts';
  import { untrack } from 'svelte';
  import Button from '../lib/primitives/Button.svelte';
  import { api } from '../lib/api.ts';
  import { scope, showingOf, showingQuery, showingKeys, teamNames, heldFor } from '../lib/scope.svelte.ts';
  import { isNew } from '../lib/lastVisit.ts';
  import { snapshotKnowledge, degradedSourceSummary } from '../lib/knowledgeState.ts';
  import { formatCount, countOf } from '../lib/format.ts';
  import { formatDateTime } from '../lib/dateFormat.ts';
  import { attentionCategoryLabel } from '../lib/entityLabels.ts';
  import { drillId } from '../lib/drill.ts';
  import { hashHref, replaceHashParams } from '../lib/hashQuery.svelte.ts';
  import { deliveryChangeUrl, deliveryInboxUrl, fleetAttentionUrl, fleetChangesUrl, fleetFeedUrl, fleetGraphDiscoveryUrl, fleetSourcesUrl, hashForHref } from '../lib/router.ts';
  import { hashWith } from '../lib/paging.ts';
  import { ROUTE_REGISTRY } from '../lib/routes.ts';
  import { loadFleetMap } from '../lib/lazyFigures.ts';
  import ListPage from '../components/ListPage.svelte';
  import LazyView from '../components/LazyView.svelte';
  import ProblemGlyph from '../components/ProblemGlyph.svelte';
  import ConfirmAction from '../components/ConfirmAction.svelte';
  import ShowingChip from '../components/ShowingChip.svelte';
  import WaitingStrip from '../components/WaitingStrip.svelte';
  import ProvenanceMark from '../components/ProvenanceMark.svelte';
  import { df } from '../lib/serviceCore.ts';
  import NowLive from '../components/NowLive.svelte';
  import PactoDid from '../components/PactoDid.svelte';
  import HomeFolds from '../components/HomeFolds.svelte';

  let { params = {}, refreshTick = 0, delivery = false, stats = false } = $props();

  // Miller: three rows a group; the rest sit behind "n more", which opens them all.
  const SHOWN = 3;
  const TONE = { error: 'err', warning: 'warn' };
  // A Fix row names the attention fields it renders (field-homes.yaml, page my-work).
  const AI = 'ProductAttentionItem';
  const FIX_FIELDS = df(AI, 'category', 'label', 'summary', 'reason', 'nextStep', 'nextAction.cli', 'nextAction.tool', 'nextAction.verb', 'service', 'severity', 'code', 'check', 'source');
  /** whereFrom says which check and source raised an item, for its mark. */
  const whereFrom = (it) => [it.check && `Check ${it.check}`, it.code && `code ${it.code}`, it.source && `from ${it.source}`].filter(Boolean).join(', ') || 'No source recorded.';

  const showing = $derived(showingOf(params.showing));
  const mine = $derived(showing === 'mine');
  const scoped = $derived(showingQuery(showing));
  // Through a string, so who-is-looking arriving with the same filter reads nothing again.
  const sqKey = $derived(JSON.stringify(scoped));
  let attn = $state.raw(null);
  let attnFor = ''; // the scope attn answers
  let held = $state.raw(null);
  let feed = $state.raw(null);
  let error = $state(null);
  let loaded = $state(false);
  let seq = 0;

  async function load(key) {
    const sq = JSON.parse(key);
    const at = ++seq;
    // Each read starts inside a promise, so one that throws at once is a rejection like any other.
    const [a, h, f] = await Promise.allSettled([
      () => api.fleetAttention({ ...sq, limit: 50 }),
      () => (delivery ? api.deliveryInbox({ limit: 50 }) : null),
      // The feed has no filter (amendment 26g), so the changes count what the feed page shows.
      () => api.fleetFeed({ window: '24h', pageSize: 200 }),
    ].map((read) => Promise.resolve().then(read)));
    if (at !== seq) return;
    // Equal answers keep their objects, so a live tick redraws nothing that did not move (#600 P36d).
    // A failed refresh keeps what is on screen and says so; nothing swaps for an error.
    // Another scope's answer never stands in for this one's.
    attn = a.status === 'fulfilled' ? keepEqual(attnFor === key ? attn : null, a.value) : attnFor === key ? attn : null;
    if (a.status === 'fulfilled') attnFor = key;
    error = a.status === 'rejected' ? a.reason : null;
    // A failed inbox or feed read costs only its group.
    held = keepEqual(held, h.status === 'fulfilled' ? (h.value?.held ?? null) : null);
    feed = keepEqual(feed, f.status === 'fulfilled' ? f.value : null);
    loaded = true;
  }
  $effect(() => { void refreshTick; const k = sqKey; untrack(() => load(k)); });

  /** serviceOf is the service an item is about: itself, or the service of its revision or target. */
  function serviceOf(it) {
    if (it.entity.kind === 'service') return it.entity.key;
    if (it.entity.kind === 'revision' || it.entity.kind === 'target') return it.service || it.entity.parentService || '';
    return '';
  }

  // The teams whose decisions show: yours (from contracts, the owner policy and session
  // groups) or the ones the filter names.
  const names = $derived(teamNames(showingKeys(showing)));
  const decisions = $derived(heldFor(held ?? [], names));

  const sev = $derived(attn?.severities ?? { errors: 0, warnings: 0, infos: 0, unknown: 0 });
  const fixTotal = $derived(sev.errors + sev.warnings);
  // Unknown is a judgement Pacto could not make: it needs you. Info is worth a look and needs nobody.
  const unknownTotal = $derived(sev.unknown);
  const infoTotal = $derived(sev.infos);
  const changed = $derived((feed?.events ?? []).filter((e) => isNew(e.at)).length);

  const fixRows = $derived((attn?.items ?? []).filter((it) => it.severity !== 'info').map((it) => ({
    key: `fix|${drillId(it)}`, tone: TONE[it.severity], subject: it.entity.label || it.entity.key, title: it.summary || it.reason || attentionCategoryLabel(it.category),
    why: [it.label || attentionCategoryLabel(it.category), it.nextStep].filter(Boolean).join(' · '), cmd: it.nextAction?.cli || '', item: it,
    tool: it.nextAction?.tool ? `${it.nextAction.verb ? `${it.nextAction.verb} with ` : ''}${it.nextAction.tool}` : '',
    href: hashForHref(it.entity.href), service: serviceOf(it), drill: hashHref({ drill: drillId(it), dp: null }), reason: it.reason || it.summary,
  })));
  const decideRows = $derived(decisions.map((d) => ({
    key: `decide|${d.namespace}/${d.name}`, tone: 'accent', subject: d.service || d.name, title: `${d.toVersion ? `${d.toVersion} ` : ''}to ${d.stage} waits for a decision`,
    why: (d.question || d.reason || '').split(/(?<=[.?])\s/)[0], cmd: `pacto delivery approve ${d.name} -n ${d.namespace}`, href: deliveryChangeUrl(d.namespace, d.name), held: d,
  })));
  const reviewRows = $derived([
    ...(unknownTotal ? [{ key: 'review|unknown', tone: 'unknown', subject: countOf(unknownTotal, 'item'), title: 'Pacto cannot judge', why: 'A missing source or evidence: unknown, never fine', cmd: '', href: fleetAttentionUrl({}) }] : []),
    ...(infoTotal ? [{ key: 'review|info', tone: 'info', subject: countOf(infoTotal, 'item'), title: 'worth a look', why: 'Gaps in what the contracts say', cmd: '', href: fleetAttentionUrl({ severity: 'info' }) }] : []),
    ...(changed ? [{ key: 'review|changed', tone: 'info', subject: countOf(changed, 'change'), title: 'since your last visit', why: 'Across the fleet, the last 24 hours', cmd: '', href: fleetFeedUrl() }] : []),
  ]);
  // Serial position: Fix leads when something you own is broken, else the decisions lead.
  const groups = $derived.by(() => {
    const all = {
      fix: ['fix', 'Fix', fixRows, fixTotal, fleetAttentionUrl({})],
      decide: ['decide', 'Decide', decideRows, decideRows.length, deliveryInboxUrl()],
      review: ['review', 'Review', reviewRows, reviewRows.length, ''],
    };
    return (sev.errors ? ['fix', 'decide', 'review'] : ['decide', 'fix', 'review']).map((k) => all[k]).filter((g) => g[2].length);
  });
  const flat = $derived(groups.flatMap((g) => g[2].slice(0, SHOWN)));
  // What needs you: problems, decisions and what Pacto cannot judge. Changes and info items need nobody.
  const pending = $derived(fixTotal + decideRows.length + unknownTotal);

  const knowledge = $derived(snapshotKnowledge(attn?.meta));
  const allClear = $derived(loaded && !!attn && pending === 0 && !knowledge.incomplete);
  const asOf = $derived(attn?.meta?.asOf ?? '');
  const counts = $derived(attn?.meta?.sourceCounts ?? null);

  // The row j and k reached; the map follows its service until the reader leaves focus.
  let cur = $state(0);
  let unfocused = $state(false);
  const top = $derived(flat[0] ?? null);
  const focusService = $derived(unfocused ? '' : (flat[cur]?.service || ''));
  const mapParams = $derived({ rail: 'closed', ...(focusService ? { focus: focusService } : {}), ...params });
  function onMapParams(patch) {
    if ('focus' in patch && !patch.focus) unfocused = true;
    replaceHashParams(patch);
  }

  let listEl = $state(null);
  function move(step) {
    const links = [...(listEl?.querySelectorAll('.mq-main') ?? [])];
    if (!links.length) return;
    const at = links.indexOf(document.activeElement);
    const next = at < 0 ? (step > 0 ? 0 : links.length - 1) : Math.max(0, Math.min(links.length - 1, at + step));
    links[next].focus();
  }
  function onKey(e) {
    if (e.key !== 'j' && e.key !== 'k') return;
    const t = e.target;
    if (e.metaKey || e.ctrlKey || e.altKey || e.defaultPrevented || document.querySelector('dialog[open]')
      || (t instanceof HTMLElement && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName)))) return;
    e.preventDefault();
    move(e.key === 'j' ? 1 : -1);
  }
  function onFocusIn(e) {
    const li = e.target instanceof Element ? e.target.closest('[data-mq]') : null;
    if (li) { cur = Number(li.getAttribute('data-mq')); unfocused = false; }
  }

  // Decide through ConfirmAction: the plan and impact from the inbox, ten seconds to undo.
  let deciding = $state(null);
  async function approve() {
    const d = deciding.held;
    const out = await api.deliveryDecide(d.namespace, d.name, d.decision === 'accept-unknown' ? 'accept-unknown' : 'approve');
    return { identity: scope.me?.identity?.login || '', record: out.approval };
  }
</script>

<svelte:window onkeydown={onKey} />

<ListPage view="me" {asOf} backdrop={loaded} actions={[{ href: fleetChangesUrl(), label: 'Check a change', button: true }, { href: hashWith(fleetGraphDiscoveryUrl(), params), label: `${ROUTE_REGISTRY.fleet.title}, full screen` }]}>
  {#snippet chips()}<ShowingChip showing={params.showing} />{/snippet}
  {#snippet headline()}
    <NowLive {delivery} {refreshTick} />
    <PactoDid {stats} {refreshTick} />
    {#if !mine}<WaitingStrip {delivery} {refreshTick} />{/if}
    <div class="mw-answer" data-testid="mywork-answer">
      {#if !loaded}
        <p class="page-answer t-body" role="status">Reading what needs you…</p>
      {:else if error && !attn}
        <p class="page-answer t-body" role="alert">What needs you could not load: {error.message || error}</p>
      {:else if allClear}
        <p class="page-answer t-body mw-clear" role="status" data-testid="mywork-all-clear"><span aria-hidden="true">✓</span> <strong>All clear</strong> <span class="t-meta">· as of {formatDateTime(asOf)}</span></p>
      {:else if top}
        <p class="page-answer t-body">
          {#if top.drill}<ProblemGlyph state={top.tone} subject={top.subject} reason={top.reason} href={top.drill} />{/if}
          <a href={top.href}><bdi>{top.subject}</bdi></a> {mine ? 'needs you' : 'needs attention'}: {top.title}
          <span class="t-meta">· as of {formatDateTime(asOf)}{#if counts?.total} · <a href={fleetSourcesUrl()}>{formatCount(counts.available ?? 0)} of {formatCount(counts.total)} sources current</a>{/if}</span>
        </p>
      {:else}
        <p class="page-answer t-body">Nothing found that needs you, but Pacto cannot tell for sure: {degradedSourceSummary(knowledge) || 'the snapshot is incomplete'}.
          <span class="t-meta">· as of {formatDateTime(asOf)}{#if counts?.total} · <a href={fleetSourcesUrl()}>{formatCount(counts.available ?? 0)} of {formatCount(counts.total)} sources current</a>{/if}</span></p>
      {/if}
      {#if error && attn}<p class="t-meta" role="alert" data-testid="mywork-stale">The last refresh failed, so this may be out of date.</p>{/if}
    </div>
  {/snippet}

  {#snippet figure()}
    <div class="mw" class:mw-calm={allClear}>
      {#if loaded}
        <!-- svelte-ignore a11y_no_noninteractive_element_interactions (focusin only follows the focused row on the map) -->
        <section class="mq" aria-labelledby="mq-h" data-testid="mywork-queue" bind:this={listEl} onfocusin={onFocusIn}>
          <div class="mq-head">
            <!-- Waiting for you is the queue when Home shows your teams, else the strip above. -->
            {#if mine}<h2 id="mq-h" class="t-subsection-title" data-landmark="waiting">Waiting for you <span class="t-meta" data-nofilter>{formatCount(pending)}</span></h2>
            {:else}<h2 id="mq-h" class="t-subsection-title">{showing === 'all' ? 'What needs attention' : names.size > 1 ? 'What needs these teams' : 'What needs this team'} <span class="t-meta" data-nofilter>{formatCount(pending)}</span></h2>{/if}
            {#if flat.length}
              <AgentPrompt all goal={`Fix what is waiting for ${mine ? 'you' : showing === 'all' ? 'attention' : 'these teams'}, most impactful first, and stop where a person must approve`} />
              <p class="t-meta mq-pos" data-testid="mywork-pos">{formatCount(Math.min(cur, flat.length - 1) + 1)} of {formatCount(flat.length)} · j and k also move</p>
            {/if}
          </div>
          {#if !flat.length}<p class="t-meta" data-testid="mywork-queue-clear">{allClear ? '✓ All clear: nothing waits.' : 'Nothing found that waits, but Pacto cannot tell for sure.'}</p>{/if}
          {#each groups as [k, label, rows, total, more] (k)}
            {@const base = groups.slice(0, groups.findIndex((g) => g[0] === k)).reduce((n, g) => n + Math.min(SHOWN, g[2].length), 0)}
            <section class="mq-g" aria-labelledby="mq-{k}" data-testid="mywork-{k}">
              <h3 id="mq-{k}" class="t-label">{label} <span class="t-meta" data-nofilter>{formatCount(total)}</span></h3>
              <ol class="mq-l">
                {#each rows.slice(0, SHOWN) as r, i (r.key)}
                  <li class="mq-i mq-{r.tone}" class:mq-on={base + i === cur} data-mq={base + i} data-field={r.item ? FIX_FIELDS : undefined} data-field-ref={r.item ? `${AI}:entity` : undefined}>
                    {#if base + i === 0}<span class="mq-flag t-meta">Most important</span>{/if}
                    <div class="mq-row">
                      {#if r.drill}<ProblemGlyph state={r.tone} subject={r.subject} reason={r.reason} href={r.drill} />{:else}<span class="mq-g-ic" aria-hidden="true">{r.tone === 'accent' ? '◆' : r.tone === 'unknown' ? '?' : r.key === 'review|changed' ? '↻' : 'i'}</span>{/if}
                      <a class="mq-main" href={r.href} data-testid="mywork-item">
                        <span class="mq-t"><b><bdi>{r.subject}</bdi></b> {r.title}</span>
                        {#if r.why}<span class="mq-why t-meta">{r.why}</span>{/if}
                      </a>
                    </div>
                    {#if r.cmd || r.drill || r.held || r.item}
                      <div class="mq-acts">
                        {#if r.cmd}<code class="mq-cmd" title="Next command: {r.cmd}{r.tool ? `; agents: ${r.tool}` : ''}">{r.cmd}</code><AgentPrompt goal={r.held ? `Prepare the decision on ${r.subject}: ${r.title}` : `Fix ${r.subject}: ${r.title}`} cli={r.cmd} tool={r.item?.nextAction?.tool ?? ''} codes={r.item?.code ? [r.item.code] : []} person={!!r.held} />{/if}
                        {#if r.item}<span class="mq-from"><ProvenanceMark label="Where {r.subject} needs attention comes from" text={whereFrom(r.item)} /></span>{/if}
                        {#if r.item?.caller}<span class="t-meta" data-field-ref="{AI}:caller">called by <a href={hashForHref(r.item.caller.href)}><bdi>{r.item.caller.label || r.item.caller.key}</bdi></a></span>{/if}
                        {#if r.drill}<Button size="sm" onclick={() => { location.hash = r.drill; }}>Explain cause</Button>{/if}
                        {#if r.held}<button type="button" class="btn btn-sm btn-primary" data-testid="mywork-approve" onclick={() => { deciding = r; }}>Approve</button><a class="btn btn-sm" href={r.href}>Decline or review</a>{/if}
                      </div>
                    {/if}
                  </li>
                {/each}
              </ol>
              {#if more && total > SHOWN}<p class="t-meta mq-more"><a href={more}>{formatCount(total - SHOWN)} more to {label.toLowerCase()}</a></p>{/if}
            </section>
          {/each}
        </section>
      {/if}
      <div class="mw-map" data-testid="mywork-map">
        <LazyView load={loadFleetMap} variant="embedded" params={mapParams} onparams={onMapParams} {delivery} {scoped} />
      </div>
    </div>
    {#if deciding}
      <ConfirmAction open kind="approve" onClose={() => { deciding = null; load(sqKey); }} send={approve}
        title="Approve {deciding.subject} {deciding.title.replace(' waits for a decision', '')}"
        plan={[deciding.why, deciding.held.from && deciding.held.to ? `From ${deciding.held.from} to ${deciding.held.to}` : ''].filter(Boolean)}
        impact={(deciding.held.consumers ?? []).length ? `It reaches ${countOf(deciding.held.consumers.length, 'consumer')}: ${deciding.held.consumers.join(', ')}.` : ''}
        why={(deciding.held.owners ?? []).length ? `The teams that may answer: ${deciding.held.owners.join(', ')}.` : ''} />
    {/if}
  {/snippet}

  {#snippet folds()}
    <HomeFolds {params} {scoped} {refreshTick} />
  {/snippet}
</ListPage>

<style>
  .mw-answer .page-answer { margin: 0; overflow-wrap: anywhere; }
  .mw-clear > span[aria-hidden] { color: var(--c-ok); }
  /* The list beside the map where both fit, above it where they do not. */
  .mw { display: flex; flex-wrap: wrap; align-items: flex-start; gap: var(--sp-3); min-inline-size: 0; }
  .mw-map { flex: 999 1 30rem; min-inline-size: 0; }
  /* All clear: the map stays, quiet, as the context of the one sentence above it. */
  .mw-calm .mw-map :global(canvas) { filter: grayscale(.7); opacity: .55; }
  .mq { flex: 1 1 18rem; max-inline-size: 100%; display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; padding: var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-md); background: var(--c-surface); }
  .mq-head { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 0 var(--sp-2); }
  .mq-head h2, .mq-pos, .mq-g h3, .mq-more { margin: 0; }
  .mq-l { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .mq-i { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; padding: var(--sp-2); border: 1px solid transparent; border-inline-start: 3px solid var(--tone, var(--c-border)); border-radius: var(--radius-xs); }
  .mq-err { --tone: var(--c-err); }
  .mq-warn { --tone: var(--c-warn); }
  .mq-accent { --tone: var(--c-accent); }
  .mq-unknown, .mq-info { --tone: var(--c-neutral, var(--c-border)); }
  .mq-unknown .mq-t, .mq-info .mq-t { color: var(--c-text-2); }
  .mq-on { border-color: var(--c-border); background: var(--c-surface-hover); }
  .mq-flag { font-weight: 600; }
  .mq-row { display: flex; align-items: flex-start; gap: var(--sp-1); min-inline-size: 0; }
  .mq-g-ic { display: inline-grid; place-items: center; min-inline-size: 24px; min-block-size: 24px; color: var(--c-text-2); }
  .mq-main { display: flex; flex-direction: column; gap: 2px; flex: 1 1 0; min-inline-size: 0; color: var(--c-text); text-decoration: none; overflow-wrap: anywhere; }
  .mq-main:hover .mq-t, .mq-main:focus-visible .mq-t { text-decoration: underline; }
  .mq-acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1); min-inline-size: 0; }
  /* The mark keeps its 40px target clear of the buttons beside it (WCAG 2.5.8). */
  .mq-from { margin-inline: var(--sp-3); }
  .mq-cmd { flex: 1 1 12rem; min-inline-size: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--text-xs); }
  @media (pointer: coarse) { .mq-main, .mq-acts .btn { min-block-size: 44px; } }
</style>
