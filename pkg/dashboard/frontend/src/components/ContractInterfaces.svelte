<script>
  // The contract page's Interfaces and operations fold (#600 P18, audit G9 and G10):
  // each interface a card with its schema type, visibility, port, compatibility epoch,
  // lifecycle and guarantees; then the operations, filtered by interface and method and
  // paged at fifty, grouped by method. The filter and the page live in the URL (iface,
  // opm, opp), so a link from the figure opens the operations of one interface. An
  // interface whose document Pacto could not read shows "?" and never "no operations".
  // Tools exposed to agents, Skills and Docs follow. An operation is selected by its
  // link (op), so a link opens it; read against another contract reference (against,
  // a proposal no fleet source names yet), an operation the impact diff removes says
  // "removed in <version>".
  import IdentityBadge from './IdentityBadge.svelte';
  import LifecycleBadge from './LifecycleBadge.svelte';
  import GuaranteeTerms from './GuaranteeTerms.svelte';
  import Copyable from './Copyable.svelte';
  import SegFilter from './SegFilter.svelte';
  import Pager from './Pager.svelte';
  import RevisionDocs from './RevisionDocs.svelte';
  import { lifecycleText } from '../lib/behavior.ts';
  import { formatCount, countOf } from '../lib/format.ts';
  import { contractUrl } from '../lib/router.ts';
  import { hashParam, hashHref } from '../lib/hashQuery.svelte.ts';
  import { urlInt } from '../lib/paging.ts';
  import { operationsView, pastSunset, removedOperations, isRemoved } from '../lib/contractPage.ts';
  import { api } from '../lib/api.ts';
  import { df, previewFields } from '../lib/serviceCore.ts';

  let { revisionKey, revision, asOf = '' } = $props();
  const P = 'ProductRevisionDetail';
  const ifaces = $derived(revision.interfaces?.items ?? []);
  const iface = $derived(hashParam('iface'));
  const chosen = $derived(ifaces.find((i) => i.name === iface) ?? null);
  // The operations of the chosen interface, else of every interface the preview holds.
  const ops = $derived((chosen ? [chosen] : ifaces).flatMap((i) => (i.operations?.items ?? []).map((o) => ({ ...o, interface: o.interface || i.name }))));
  const opsTotal = $derived((chosen ? [chosen] : ifaces).reduce((n, i) => n + (i.operations?.total ?? 0), 0));
  const view = $derived(operationsView(ops, hashParam('opm'), urlInt(hashParam('opp'))));
  const selected = $derived(hashParam('op'));
  const against = $derived(hashParam('against'));
  const ownRef = $derived(revision.identity?.resolvedRef ?? '');
  let diffOf = $state(/** @type {{ key: string, removed: Set<string>, version: string, failed: boolean } | null} */ (null));
  $effect(() => {
    const key = `${ownRef} ${against}`;
    if (!against || !ownRef || diffOf?.key === key) return;
    api.fleetImpactRefs(ownRef, against).then(
      (r) => { diffOf = { key, removed: removedOperations(/** @type {any[]} */ ([...(r.breakingChanges ?? []), ...(r.potentiallyBreakingChanges ?? []), ...(r.nonBreakingChanges ?? [])])), version: r.newVersion ?? '', failed: false }; },
      () => { diffOf = { key, removed: new Set(), version: '', failed: true }; },
    );
  });
  const removed = $derived(against && diffOf?.key === `${ownRef} ${against}` ? diffOf : null);
  const opKey = (t) => `${t.method.toUpperCase()} ${t.path}`;
  const S = 'interfaces[]';
  const IFACE_FIELDS = [`${S}.name`, `${S}.type`, `${S}.ref`, `${S}.port`, `${S}.visibility`, `${S}.compatibilityEpoch`, `${S}.lifecycle.deprecated`, `${S}.lifecycle.sunset`, `${S}.lifecycle.successor`,
    ...['profile', 'delivery', 'ordering', 'dedupeWindow', 'retention', 'idempotent', 'timeout'].map((g) => `${S}.guarantees.${g}`)].join(' ');
</script>

<div class="ci" data-field="{IFACE_FIELDS} {previewFields(P, 'interfaces')} {df(P, 'interfaces.deprecated', 'interfaces.pastSunset')}">
  <ul class="re-ifaces" aria-label="Interfaces">
    {#each ifaces as i, ii (`${i.name}:${ii}`)}
      <li class="inset-card ci-card" class:ci-on={i.name === iface} data-testid="contract-interface">
        <div class="ri-head">
          <a class="ri-name" href={contractUrl(revisionKey, { iface: i.name === iface ? '' : i.name, section: 'interfaces' })} aria-current={i.name === iface ? 'true' : undefined} title={i.name}><bdi>{i.name}</bdi></a>
          {#if i.type}<IdentityBadge label={i.type} tone="info" />{/if}
          {#if i.port}<span class="ri-port">:{i.port}</span>{/if}
          {#if i.visibility}<IdentityBadge label={i.visibility} tone="neutral" />{/if}
          <LifecycleBadge lifecycle={i.lifecycle} detail={false} today={asOf ? asOf.slice(0, 10) : undefined} />
          {#if i.compatibilityEpoch}<IdentityBadge label={`Epoch ${i.compatibilityEpoch}`} tone="neutral" title="Raised each time this interface's behavior changes incompatibly while its spec stays the same." describe />{/if}
        </div>
        {#if i.lifecycle}<p class="ri-note ri-lifecycle">{#if pastSunset(i.lifecycle, asOf)}<span aria-hidden="true">✕ </span>{:else}<span aria-hidden="true">▲ </span>{/if}{lifecycleText(i.lifecycle)}</p>{/if}
        {#if i.guarantees}<div class="ri-ref"><span class="re-k">Guarantees</span><GuaranteeTerms guarantees={i.guarantees} label={`Guarantees of ${i.name}`} /></div>{/if}
        {#if i.ref}<div class="ri-ref"><span class="re-k">Document</span><Copyable value={i.ref} /></div>{/if}
        {#if i.operationsKnown}
          <p class="ri-note">{#if (i.operations?.total ?? 0) > 0}<a href={contractUrl(revisionKey, { iface: i.name, section: 'interfaces' })}>{countOf(i.operations.total, 'operation')}</a>{:else}The document was read and declares no operations.{/if}</p>
        {:else}
          <!-- Absence of evidence is not evidence of absence: an unread document never
               reads as "this interface has no operations". -->
          <p class="ri-note" data-testid="operations-unknown"><span class="ci-q" aria-hidden="true">?</span> Operations unknown: document unreadable when this revision was indexed.</p>
        {/if}
      </li>
    {/each}
  </ul>

  {#if ops.length}
    <section class="ci-ops" aria-labelledby="ci-ops-h" data-testid="contract-operations">
      <h3 id="ci-ops-h" class="t-subsection-title">{chosen ? `Operations of ${chosen.name}` : 'Operations'}
        {#if chosen}<a class="ci-clear t-meta" href={hashHref({ iface: null, opp: null })}>all interfaces</a>{/if}
      </h3>
      <SegFilter key="opm" label="Operations by method" options={view.methods} testid="operations-method" />
      {#each view.groups as g (g.method)}
        <h4 class="ci-m">{g.method} <span class="t-meta">{formatCount(g.items.length)}</span></h4>
        <ul class="re-tools">
          {#each g.items as t, ti (`${t.interface}${t.name}${t.path}:${ti}`)}
            {@const k = opKey(t)}
            <li data-testid="contract-operation" class:ci-sel={k === selected}>
              <a class="rt-path" href={hashHref({ op: k === selected ? null : k })} aria-current={k === selected ? 'true' : undefined} title={t.path}>{t.path}</a>
              {#if removed && isRemoved(removed.removed, t.method, t.path)}<span class="ci-removed" data-testid="operation-removed" title={`The proposed contract ${against} no longer offers ${k}.`}>removed in {removed.version || 'the proposal'}</span>{/if}
              <span class="rt-name">{t.name}</span>
              {#if t.summary}<span class="rt-summary">{t.summary}</span>{/if}
              <span class="rt-mut" class:rt-w={t.mutating}><span aria-hidden="true">{t.mutating ? '✎ ' : ''}</span>{t.mutating ? 'mutating' : 'read only'}</span>
              {#if !chosen}<span class="rc-cat" title={t.interface}>{t.interface}</span>{/if}
            </li>
          {/each}
        </ul>
      {/each}
      {#if removed?.failed}<p class="ri-note" data-testid="operations-against-unknown">Pacto could not compare these operations with <bdi>{against}</bdi>, so what it removes is unknown.</p>{/if}
      <Pager page={view.page} href={(o) => hashHref({ opp: o })} noun="operations" label="Operation pages" testid="operations-pager" count={view.shown} />
      {#if opsTotal > ops.length}<p class="ri-note">The dashboard holds {formatCount(ops.length)} of {formatCount(opsTotal)} operations; the rest are in the interface's document.</p>{/if}
    </section>
  {/if}

  {#if (revision.tools?.count ?? 0) > 0}
    <section class="ci-sub" data-field={previewFields(P, 'tools')}>
      <h3 class="t-subsection-title">Tools exposed to agents <span class="t-meta">{formatCount(revision.tools.total)}</span></h3>
      <ul class="re-tools">
        {#each revision.tools.items as t, ti (`${t.name}${t.method}${t.path}:${ti}`)}
          <li>
            <span class="rt-method">{t.method}</span>
            <span class="rt-path">{t.path}</span>
            <span class="rt-name">{t.name}</span>
            {#if t.summary}<span class="rt-summary">{t.summary}</span>{/if}
            <span class="rt-mut" class:rt-w={t.mutating}><span aria-hidden="true">{t.mutating ? '✎ ' : ''}</span>{t.mutating ? 'mutating' : 'read only'}</span>
          </li>
        {/each}
      </ul>
      {#if revision.tools.truncated}<p class="ri-note">Showing {formatCount(revision.tools.count)} of {formatCount(revision.tools.total)} tools.</p>{/if}
    </section>
  {/if}
  {#if (revision.skills?.count ?? 0) > 0}
    <section class="ci-sub" data-field={previewFields(P, 'skills')}>
      <h3 class="t-subsection-title">Skills <span class="t-meta">{formatCount(revision.skills.total)}</span></h3>
      <ul class="re-chips">{#each revision.skills.items as s, si (`${s}:${si}`)}<li>{s}</li>{/each}</ul>
    </section>
  {/if}
  {#if (revision.docs?.count ?? 0) > 0}
    <div data-field={previewFields(P, 'docs')}><RevisionDocs {revisionKey} docs={revision.docs} /></div>
  {/if}
</div>

<style>
  .ci { display: flex; flex-direction: column; gap: var(--sp-3); min-inline-size: 0; }
  .re-ifaces { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 18rem), 1fr)); gap: var(--sp-3); }
  .ci-card { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .ci-on { outline: 2px solid var(--c-accent); outline-offset: -2px; }
  .ri-head { display: flex; gap: var(--sp-2); align-items: center; flex-wrap: wrap; min-inline-size: 0; }
  /* A short name ("api") still makes a 24px target (WCAG 2.5.8). */
  .ri-name { display: inline-flex; align-items: center; justify-content: center; min-block-size: 24px; min-inline-size: 24px; font-weight: 600; overflow-wrap: anywhere; }
  .ri-ref { display: flex; gap: var(--sp-2); align-items: center; flex-wrap: wrap; min-inline-size: 0; }
  .ri-note { margin: 0; font-size: var(--text-sm); color: var(--c-text-3); overflow-wrap: anywhere; }
  .ri-lifecycle { color: var(--c-text-2); }
  .ri-port { font-family: var(--font-mono, monospace); font-size: var(--text-sm); color: var(--c-text-2); }
  .ci-q { font-weight: 600; }
  .re-k { color: var(--c-text-3); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); }
  .ci-ops, .ci-sub { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .ci-ops h3, .ci-sub h3 { margin: 0; display: flex; gap: var(--sp-2); align-items: baseline; flex-wrap: wrap; }
  .ci-clear { font-weight: 400; }
  .ci-m { margin: var(--sp-2) 0 0; font-family: var(--font-mono, monospace); font-size: var(--text-sm); color: var(--c-text-2); }
  .re-tools { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .re-tools li { display: flex; gap: var(--sp-2); align-items: baseline; flex-wrap: wrap; font-size: var(--text-sm); min-inline-size: 0; }
  .rt-name { color: var(--c-text); }
  .rc-cat, .rt-summary, .rt-mut { color: var(--c-text-3); overflow-wrap: anywhere; }
  .rt-w { color: var(--c-warn); }
  .ci-sel { outline: 2px solid var(--c-accent); outline-offset: 2px; border-radius: var(--radius-xs); }
  .ci-removed { color: var(--c-err); font-weight: var(--weight-semibold); }
  .rt-method { font-family: var(--font-mono, monospace); text-transform: uppercase; color: var(--c-text-2); }
  .rt-path { font-family: var(--font-mono, monospace); color: var(--c-text); overflow-wrap: anywhere; min-inline-size: 0; }
  .re-chips { list-style: none; margin: 0; padding: 0; display: flex; gap: var(--sp-2); flex-wrap: wrap; }
  .re-chips li { font-size: var(--text-sm); color: var(--c-text-2); background: var(--c-surface-inset); border: 1px solid var(--c-border); padding: 2px 10px; border-radius: var(--radius-xs); }
</style>
