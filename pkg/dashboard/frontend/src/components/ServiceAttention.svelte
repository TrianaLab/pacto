<script>
  // Needs attention on a service page (#600 P16): open whenever it has items, first
  // after the status strip. One row per attention item about this service, its
  // revisions or its targets: the problem glyph (it opens the problem drill, so one
  // finding type is one drill story), the code, the sentence, where it was seen and the
  // next action. The findings on its targets follow with their contract path. A list
  // that could not be read says so: unknown, never "nothing needs attention".
  import { keepEqual } from '../lib/keepEqual.ts';
  import { api } from '../lib/api.ts';
  import { stableKeys } from '../lib/stableKeys.ts';
  import { drillId } from '../lib/drill.ts';
  import { hashHref } from '../lib/hashQuery.svelte.ts';
  import { attentionCategoryLabel } from '../lib/entityLabels.ts';
  import { timeLabel } from '../lib/delivery.ts';
  import { countOf, formatCount, plainIds } from '../lib/format.ts';
  import { fleetAttentionUrl } from '../lib/router.ts';
  import { ownerContact, df, previewFields } from '../lib/serviceCore.ts';
  import ProblemGlyph from './ProblemGlyph.svelte';
  import NextActionLink from './NextActionLink.svelte';
  import AgentPrompt from './AgentPrompt.svelte';
  import FindingList from './FindingList.svelte';
  import Copyable from './Copyable.svelte';

  /** @type {{ service: string, findings?: { total?: number, count?: number, truncated?: boolean, items?: any[] | null }, nextAction?: { verb?: string, cli?: string } | null, contacts?: any[] | null, refreshTick?: number }} */
  let { service, findings = undefined, nextAction = null, contacts = null, refreshTick = 0 } = $props();

  const P = 'ProductServiceDetail';
  const LIMIT = 20;
  const GLYPH_STATE = { error: 'err', warning: 'warn' };
  let answer = $state.raw(/** @type {any} */ (null));
  let failed = $state(false);
  $effect(() => {
    void refreshTick;
    const key = service;
    let live = true;
    // A read that throws (an older host, a stub) is a failed read, never an empty list.
    Promise.resolve().then(() => api.fleetAttention({ service: key, limit: LIMIT }))
      .then((r) => { if (live) { answer = keepEqual(answer, r); failed = false; } }, () => { if (live) failed = true; });
    return () => { live = false; };
  });
  const items = $derived(answer?.items ?? []);
  const itemKeys = $derived(stableKeys(items, (it) => `${it.code}|${it.entity?.key}`));
  const total = $derived(answer?.total ?? items.length);
  const fs = $derived(findings?.items ?? []);
  const contact = $derived(ownerContact(contacts));
  const asOf = $derived(timeLabel(answer?.meta?.asOf));
  const empty = $derived(!!answer && !items.length && !fs.length);
</script>

<section class="sa" id="sec-attention" data-toc="Needs attention" aria-labelledby="sa-h" data-testid="service-attention"
  data-field={`${previewFields(P, 'findings')} ${df(P, 'nextAction.cli', 'nextAction.tool', 'nextAction.verb')}`}>
  <div class="sa-head">
    <h2 id="sa-h" class="t-section-title">Needs attention{answer ? ` (${formatCount(total + (findings?.total ?? 0))})` : ''}</h2>
    {#if items.length + fs.length > 1}<AgentPrompt all goal={`Fix what needs attention on ${service}, most impactful first, and stop where a person must approve`} codes={[...new Set(items.map((it) => it.code).filter(Boolean))]} />{/if}
    {#if contact && (items.length || fs.length)}
      {#if contact.href}<a class="sa-contact" href={contact.href} data-testid="message-owner" title={contact.value}>{contact.label}</a>
      {:else}<span class="sa-contact t-meta">{contact.label} <Copyable value={contact.value} /></span>{/if}
    {/if}
  </div>
  <!-- The service's next action is the headline's action (#600 P17): first, whatever the list holds. -->
  {#if nextAction?.cli}
    <p class="sa-next t-body-2" data-testid="service-next-action">Next: <NextActionLink action={nextAction} /> <Copyable value={nextAction.cli} label="command" /></p>
  {/if}
  {#if failed}
    <p class="t-body-2 sa-unknown" data-testid="service-attention-unknown">Pacto could not read what needs attention here, so it is unknown.</p>
  {:else if !answer}
    <p class="t-meta">Reading what needs attention…</p>
  {:else if empty}
    <p class="t-body-2" data-testid="service-attention-empty">Nothing needs attention{answer.meta?.completeness === 'partial' ? ' that Pacto can see: the snapshot is partial, so a problem may be unknown' : ''}.</p>
  {/if}
  {#if items.length}
    <ul class="sa-list">
      {#each items as it, i (itemKeys[i])}
        <li class="sa-row" data-testid="service-attention-item" data-code={it.code}>
          <ProblemGlyph state={GLYPH_STATE[it.severity] ?? 'unknown'} subject={it.entity?.label || it.entity?.key} reason={it.reason || it.summary} href={hashHref({ drill: drillId(it), dp: null })} />
          <div class="sa-body">
            <p class="sa-sum" title={it.summary}><bdi>{plainIds(it.summary)}</bdi></p>
            <p class="sa-meta t-meta">
              <code>{it.code}</code>
              <span>{attentionCategoryLabel(it.category)}</span>
              {#if it.entity?.kind !== 'service'}<span title={it.entity?.key}><bdi data-format>{plainIds(it.entity?.label || it.entity?.key)}</bdi></span>{/if}
              {#if it.source}<span>seen by {it.source}</span>{/if}
              {#if asOf}<span>as of {asOf}</span>{/if}
            </p>
            {#if it.reason && it.reason !== it.summary}<p class="sa-reason t-body-2" title={it.reason}>{plainIds(it.reason)}</p>{/if}
            {#if it.nextStep}<p class="sa-next t-body-2" title={it.nextStep}>Next: {plainIds(it.nextStep)}</p>{/if}
            {#if it.nextAction}<p class="sa-next t-body-2"><NextActionLink action={it.nextAction} subject={it.caller ?? it.entity} /></p>{/if}
          </div>
        </li>
      {/each}
    </ul>
    {#if total > items.length}<a class="sa-more" href={fleetAttentionUrl({ service })}>All {formatCount(total)} items for this service</a>{/if}
  {/if}
  {#if fs.length}
    <h3 class="t-subsection-title sa-sub">Findings on its targets ({formatCount(findings?.total ?? fs.length)})</h3>
    <FindingList items={fs} />
    {#if findings?.truncated}<p class="t-meta">{countOf((findings.total ?? 0) - fs.length, 'more finding')} on the target pages.</p>{/if}
  {/if}
</section>

<style>
  .sa { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .sa-head { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: var(--sp-2); }
  .sa-head h2, .sa-sub { margin: 0; }
  .sa-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .sa-row { display: flex; gap: var(--sp-2); align-items: flex-start; padding: var(--sp-2); border: 1px solid var(--c-border); border-radius: var(--radius-sm); min-inline-size: 0; }
  .sa-body { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; overflow-wrap: anywhere; }
  .sa-sum, .sa-reason, .sa-next { margin: 0; }
  .sa-sum { font-weight: 600; }
  .sa-meta { margin: 0; display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-2); }
  .sa-unknown { margin: 0; color: var(--c-text-2); }
  @media (pointer: coarse) { .sa-contact, .sa-more { display: inline-flex; align-items: center; min-block-size: 44px; } }
</style>
