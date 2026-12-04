<script>
  import Person from './Person.svelte';
  import { onMount } from 'svelte';
  import { api } from '../lib/api.ts';
  import { deliveryChangeUrl } from '../lib/router.ts';
  import { typeLabel, decisionLabel, authTimeText, versionLabel, sentence, timeLabel, actorBadge, classSourceLabel, causeText, shortDigest } from '../lib/delivery.ts';
  import { fleetEntityUrl } from '../lib/router.ts';
  import { df } from '../lib/serviceCore.ts';
  import ApprovalAccess from './ApprovalAccess.svelte';
  import EntryFacts from './EntryFacts.svelte';
  import VerdictList from './VerdictList.svelte';
  import RefusalNotice from './RefusalNotice.svelte';
  import Button from '../lib/primitives/Button.svelte';

  // Who put the version an environment runs in place: the change that moved
  // it there, who asked and for whom, who approved and what every check said.
  // No change on a partial history means unknown, never nobody.
  let { namespace, stage, cluster = undefined, miraURL = '', onClose } = $props();

  let blame = $state(null);
  let error = $state(null);
  let headingEl = $state(null);
  const c = $derived(blame?.change);
  // Every element names the blame fields it renders (field-homes.yaml, page stage).
  const B = 'BlameOutputBody';
  const E = (...f) => df(B, ...f.map((x) => `change.${x}`));
  const A = (...f) => df(B, ...f.map((x) => `approvals[].${x}`));
  const st = $derived(blame?.stage);

  onMount(async () => {
    headingEl?.focus();
    try { blame = await api.deliveryBlame(namespace, stage, '', cluster); } catch (e) { error = e; }
  });
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<section class="hp" aria-labelledby="bp-{namespace}-{stage}" data-testid="blame-panel"
  onkeydown={(e) => { if (e.key === 'Escape') { e.preventDefault(); onClose?.(); } }}>
  <h3 id="bp-{namespace}-{stage}" class="t-subsection-title" tabindex="-1" bind:this={headingEl} data-field={blame ? df(B, 'digest', 'versions') : undefined} title={blame?.digest}>
    Who put {blame ? versionLabel(blame.digest, blame.versions) || 'this version' : 'this version'} here
  </h3>
  {#if blame?.revisions?.[blame.digest]}<p class="t-body-2"><a href={fleetEntityUrl('revision', blame.revisions[blame.digest])}>Open its contract revision</a></p>{/if}
  {#if error}
    <RefusalNotice {error} />
  {:else if !blame}
    <p class="t-body-2" role="status">Reading the records…</p>
  {:else}
    {#if c}
      <p class="t-body" data-testid="blame-change" data-field="{E('operation', 'type', 'actor', 'actorClass', 'actorClassifiedBy', 'from', 'to', 'finished')} {df(B, 'onBehalfOf', 'intentReason', 'people', 'revisions')}">
        <!-- A change of another cluster only reads here: text, never this cluster's change page. -->
        <svelte:element this={cluster ? 'span' : 'a'} href={cluster ? undefined : deliveryChangeUrl(namespace, c.operation)} title={cluster ? 'A change in another cluster: open it there' : undefined}>{typeLabel(c.type)}</svelte:element>
        by <strong><Person user={c.actor} people={blame?.people} /></strong>{#if actorBadge(c.actorClass)}{@const ab = actorBadge(c.actorClass)}{' '}<span class="badge {ab.tone}" data-testid="actor-badge">{ab.label}</span>{' '}<span class="t-meta" data-testid="actor-source">({classSourceLabel(c.actorClassifiedBy)})</span>{/if}{#if blame.onBehalfOf}, for <strong><Person user={blame.onBehalfOf} people={blame?.people} /></strong>{/if}{#if c.from}, from {versionLabel(c.from, blame.versions)}{/if}{#if c.finished}, finished <time datetime={c.finished}>{timeLabel(c.finished)}</time>{/if}.
        {#if blame.intentReason}Why: “{blame.intentReason}”.{/if}
      </p>
      {#if blame.approvals?.length}
        <ul class="hp-list t-body-2" data-field={A('by', 'decision', 'authTime', 'note', 'access', 'accessAt', 'accessSource', 'classifiedBy', 'signer', 'record')}>
          {#each blame.approvals as a, i (i)}
            <li><strong>{decisionLabel(a.decision)}</strong> by <Person user={a.by} people={blame?.people} />{#if a.authTime}, signed in at {authTimeText(a.authTime)}{/if}{#if a.note}: “{a.note}”{/if}<ApprovalAccess {a} /></li>
          {/each}
        </ul>
      {:else}
        <p class="t-body-2">No person approved it: no decision was needed.</p>
      {/if}
      <div data-field={df(B, ...['citation', 'gate', 'message', 'phase', 'result'].map((f) => `verdicts[].${f}`))}>
        <VerdictList verdicts={blame.verdicts ?? []} {miraURL} testid="blame-verdicts" />
      </div>
    {/if}
    <p class="t-body-2" data-testid="blame-source" data-field={df(B, 'unsigned', 'note', 'completeness', 'source')}>
      {#if c && !blame.unsigned?.length}Read from its signed record.{:else if c}No signed record vouches for this: {blame.unsigned.join(', ')} come from the change's own status.{/if}
      {sentence(blame.note)}{#if blame.completeness !== 'complete'}{' '}The history is partial, so this may not be the whole story.{/if}
    </p>
    {#if blame.unreadable?.length}<p class="t-body-2" data-field={df(B, 'unreadable')}>Pacto could not read <bdi>{blame.unreadable.join(', ')}</bdi>.</p>{/if}
    <!-- The rest, for an auditor: folded so who and why lead. -->
    <details class="disclosure" data-testid="blame-more">
      <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>More details</summary>
      <dl class="bp-dl t-body-2">
        {#if c}
          {#if c.applied || c.cause || c.correlationID}<dt>Applied</dt><dd data-field={E('applied', 'cause', 'correlationID')}>{#if c.applied}<time datetime={c.applied}>{timeLabel(c.applied)}</time>{:else}not recorded{/if}{#if causeText(c.cause)}, cause <bdi>{causeText(c.cause)}</bdi>{/if}{#if c.correlationID}, correlation <bdi class="bp-mono">{c.correlationID}</bdi>{/if}</dd>{/if}
          <EntryFacts e={c} versions={blame.versions} {E} />
          {#if c.approvals?.length}<dt>Approvals on record</dt><dd data-field={E('approvals')}>{c.approvals.length}</dd>{/if}
          {#each blame.approvals ?? [] as a, i (i)}
            <dt>Approval {i + 1}</dt><dd data-field={A('operation', 'intentDigest')}>for <bdi>{a.operation}</bdi>{#if a.intentDigest}, intent <code class="bp-mono" title={a.intentDigest}>{shortDigest(a.intentDigest)}</code>{/if}</dd>
          {/each}
        {/if}
        {#if st}
          <dt>Stage</dt><dd data-field={df(B, 'stage.name', 'stage.environment', 'stage.service', 'stage.serviceFrom', 'stage.pointer')}><bdi>{namespace}/{st.name}</bdi>{#if st.environment}, environment <bdi>{st.environment}</bdi>{/if}{#if st.service?.name}, service <bdi>{st.service.name}</bdi>{#if st.serviceFrom}{' '}(from {st.serviceFrom}){/if}{/if}, points at {versionLabel(st.pointer, blame.versions) || 'nothing'}</dd>
          <dt>Checks</dt><dd data-field={df(B, 'stage.verified', 'stage.failedDigests', 'stage.lastCheck', 'stage.frozen', 'stage.frozenReason', 'stage.autoHold', 'stage.unplannedChange')}>{st.verified?.length ?? 0} verified, {st.failedDigests?.length ?? 0} failed{#if st.lastCheck?.at}; last checked <time datetime={st.lastCheck.at}>{timeLabel(st.lastCheck.at)}</time>{/if}{#if st.frozen}; frozen{#if st.frozenReason}: <bdi>{st.frozenReason}</bdi>{/if}{:else if st.autoHold}; holds every change for a person{/if}{#if st.unplannedChange}; changed without a plan by <bdi>{st.unplannedChange.manager}</bdi>{/if}</dd>
        {/if}
        <dt>Read</dt><dd data-field={df(B, 'asOf')}><time datetime={blame.asOf}>{timeLabel(blame.asOf)}</time></dd>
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
  .bp-mono { font-family: var(--font-mono); }
  .bp-dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--sp-1) var(--sp-3); margin: var(--sp-2) 0 0; }
  .bp-dl dt { color: var(--c-text-3); }
  .bp-dl dd { margin: 0; min-inline-size: 0; }
</style>
