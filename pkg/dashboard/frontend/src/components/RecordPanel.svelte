<script>
  import Person from './Person.svelte';
  import { onMount } from 'svelte';
  import { api } from '../lib/api.ts';
  import { deliveryChangeUrl, fleetEntityUrl } from '../lib/router.ts';
  import { typeLabel, decisionLabel, authTimeText, versionLabel, sentence, timeLabel, actorBadge, shortDigest, causeText, classSourceLabel,
    verificationLabel, gateLabel, verdictBadge, OUTCOMES, PHASES } from '../lib/delivery.ts';
  import { df } from '../lib/serviceCore.ts';
  import Button from '../lib/primitives/Button.svelte';
  import ApprovalAccess from './ApprovalAccess.svelte';
  import VerdictList from './VerdictList.svelte';
  import RefusalNotice from './RefusalNotice.svelte';

  // One record of a Stage's stream, read by id: the change it records, who
  // asked and for whom, who approved, every verdict with its proof, and
  // whether its signature was checked. Only a record in the stream answers.
  let { namespace, stage, id, cluster = undefined, miraURL = '', onClose } = $props();

  let rec = $state(null);
  let error = $state(null);
  let headingEl = $state(null);
  const e = $derived(rec?.entry);
  const v = (d) => versionLabel(d, rec?.versions);
  // Every element names the record fields it renders (field-homes.yaml, page decision).
  const R = 'RecordOutputBody';
  const E = (...f) => df(R, ...f.map((x) => `entry.${x}`));

  onMount(async () => {
    headingEl?.focus();
    try { rec = await api.deliveryRecord(namespace, stage, id, cluster); } catch (err) { error = err; }
  });
</script>

{#snippet rev(d)}{#if rec.revisions?.[d]}{' '}(<a href={fleetEntityUrl('revision', rec.revisions[d])}>revision</a>){/if}{/snippet}

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<section class="hp" aria-labelledby="rp-{namespace}-{stage}-{id}" data-testid="record-panel"
  onkeydown={(ev) => { if (ev.key === 'Escape') { ev.preventDefault(); onClose?.(); } }}>
  <h3 id="rp-{namespace}-{stage}-{id}" class="t-subsection-title" tabindex="-1" bind:this={headingEl} title={id} data-field={df(R, 'record')}>Record {shortDigest(id)}</h3>
  {#if error}
    <RefusalNotice {error} />
  {:else if !rec}
    <p class="t-body-2" role="status">Reading the record…</p>
  {:else}
    <p class="t-body" data-testid="record-change" data-field="{E('operation', 'type', 'actor', 'actorClass', 'actorClassifiedBy', 'from', 'to', 'finished')} {df(R, 'onBehalfOf', 'intentReason', 'people', 'versions', 'revisions')}">
      {#if e.operation}<svelte:element this={cluster ? 'span' : 'a'} href={cluster ? undefined : deliveryChangeUrl(namespace, e.operation)} title={cluster ? 'A change in another cluster: open it there' : undefined}>{typeLabel(e.type)}</svelte:element>{:else}{typeLabel(e.type)}{/if}
      by <strong><Person user={e.actor} people={rec.people} link /></strong>{#if actorBadge(e.actorClass)}{@const ab = actorBadge(e.actorClass)}{' '}<span class="badge {ab.tone}">{ab.label}</span>{' '}<span class="t-meta" data-testid="actor-source">({classSourceLabel(e.actorClassifiedBy)})</span>{/if}{#if rec.onBehalfOf}, for <strong><Person user={rec.onBehalfOf} people={rec.people} /></strong>{/if}{#if e.from}, from {v(e.from)}{@render rev(e.from)}{/if}{#if e.to}{' '}to {v(e.to)}{@render rev(e.to)}{/if}{#if e.finished}, finished <time datetime={e.finished}>{timeLabel(e.finished)}</time>{/if}.
      {#if rec.intentReason}Why: “{rec.intentReason}”.{/if}
    </p>
    {#if e.applied || e.cause || e.correlationID}
      <p class="t-body-2 rp-facts" data-field={E('applied', 'cause', 'correlationID')}>
        {#if e.applied}<span>Applied <time datetime={e.applied}>{timeLabel(e.applied)}</time></span>{/if}
        {#if causeText(e.cause)}<span>Cause <bdi>{causeText(e.cause)}</bdi></span>{/if}
        {#if e.correlationID}<span>Correlation <bdi class="rp-mono">{e.correlationID}</bdi></span>{/if}
      </p>
    {/if}
    {#if e.approvals?.length}
      <ul class="hp-list t-body-2" data-field={E('approvals')}>
        {#each e.approvals as a, i (i)}
          <li><strong>{decisionLabel(a.decision)}</strong> by <Person user={a.by} people={rec.people} link />{#if a.authTime}, signed in at {authTimeText(a.authTime)}{/if}{#if a.note}: “{a.note}”{/if}<ApprovalAccess {a} /></li>
        {/each}
      </ul>
    {:else}
      <p class="t-body-2" data-field={E('approvals')}>No person approved it.</p>
    {/if}
    <div data-field={df(R, ...['citation', 'gate', 'message', 'phase', 'rerun', 'result'].map((f) => `verdicts[].${f}`))}>
      <VerdictList verdicts={rec.verdicts ?? []} {miraURL} testid="record-verdicts" />
    </div>
    <p class="t-body-2" data-testid="record-note" data-field={df(R, 'note', 'verified', 'trust')}>{sentence(rec.note)}</p>
    <!-- The rest of the record, for an auditor: folded so the change and its approvals lead. -->
    <details class="disclosure rp-more" data-testid="record-more">
      <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>More details</summary>
      <dl class="rp-dl t-body-2">
        <dt>Stage</dt><dd data-field={df(R, 'namespace', 'stage')}><bdi>{rec.namespace}/{rec.stage}</bdi></dd>
        <dt>Record</dt><dd data-field={E('record', 'kind', 'seq')}><code class="rp-mono" title={e.record || rec.record}>{shortDigest(e.record || rec.record)}</code>{#if e.kind}, {e.kind}{/if}{#if e.seq}, number {e.seq} in the stream{/if}</dd>
        {#if e.unverifiedRecord}<dt>Unverified record</dt><dd data-field={E('unverifiedRecord')}><code class="rp-mono" title={e.unverifiedRecord}>{shortDigest(e.unverifiedRecord)}</code>: the recorder wrote it, but nothing vouches for it</dd>{/if}
        <dt>How it ended</dt><dd data-field={E('phase', 'outcome', 'verification', 'reason')}>{[e.phase && (e.phase === 'Concluded' ? 'Concluded' : `It ${PHASES[e.phase] ?? e.phase}`), e.outcome && `it ${OUTCOMES[e.outcome] ?? e.outcome}`, verificationLabel(e.verification)].filter(Boolean).join(', ') || 'Not recorded'}{#if e.reason}: <bdi>{e.reason}</bdi>{/if}</dd>
        {#if e.pointer}<dt>Moved</dt><dd data-field={E('pointer')}>{v(e.pointer.before) || 'nothing'} to {v(e.pointer.after) || 'nothing'}</dd>{/if}
        {#if e.impact}{@const ib = verdictBadge(e.impact)}<dt>Consumer impact</dt><dd data-field={E('impact')}><span class="badge {ib.tone}">{ib.label}</span>{#if e.impact.message}{' '}{e.impact.message}{/if}{#if gateLabel(e.impact.gate) !== 'Consumer impact'}{' '}({gateLabel(e.impact.gate)}){/if}</dd>{/if}
        {#if e.since}<dt>Waiting since</dt><dd data-field={E('since')}><time datetime={e.since}>{timeLabel(e.since)}</time></dd>{/if}
        {#if e.operationUID}<dt>Operation uid</dt><dd data-field={E('operationUID')}><code class="rp-mono">{e.operationUID}</code></dd>{/if}
        <dt>Read</dt><dd data-field={df(R, 'asOf')}><time datetime={rec.asOf}>{timeLabel(rec.asOf)}</time></dd>
      </dl>
    </details>
  {/if}
  <div><Button size="sm" onclick={() => onClose?.()}>Close</Button></div>
</section>

<style>
  .hp { border: 1px solid var(--c-border); border-radius: var(--radius-md); padding: var(--sp-4); display: flex; flex-direction: column; gap: var(--sp-2); background: var(--c-surface); overflow-wrap: anywhere; }
  .hp h3:focus { outline: none; }
  .hp p { margin: 0; }
  .hp a { color: var(--c-accent); text-decoration: underline; }
  .hp-list { margin: 0; padding-left: var(--sp-5); }
  .rp-facts { display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); color: var(--c-text-2); }
  .rp-mono { font-family: var(--font-mono); }
  .rp-dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--sp-1) var(--sp-3); margin: var(--sp-2) 0 0; }
  .rp-dl dt { color: var(--c-text-3); }
  .rp-dl dd { margin: 0; min-width: 0; }
</style>
