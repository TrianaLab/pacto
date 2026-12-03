<script>
  import Person from '../components/Person.svelte';
  import { onDestroy, tick } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { deliveryInboxUrl, deliveryHistoryUrl, deliveryChangeUrl, fleetEntityUrl } from '../lib/router.ts';
  import { deliveryServiceUrl } from '../lib/deliveryLinks.svelte.ts';
  import { typeLabel, shortDigest, shortDigests, predictionLabel, decisionLabel, authTimeText, actorBadge,
    undoCause, versionLabel, levelLabel, levelHelp, timeLabel, AUTONOMY_TYPE, RAMP_TYPE, TRUST_TYPE, isProvision, reasonWords, reasonAfter, gateLabel, verdictBadge, andList, decisionAsked, classSourceLabel } from '../lib/delivery.ts';
  import { changeSummary } from '../lib/changeFigure.ts';
  import ApprovalAccess from '../components/ApprovalAccess.svelte';
  import DeliveryLead from '../components/DeliveryLead.svelte';
  import CappedList from '../components/CappedList.svelte';
  import { countOf, formatCount } from '../lib/format.ts';
  import Breadcrumbs from '../components/Breadcrumbs.svelte';
  import PageHeader from '../components/PageHeader.svelte';
  import DeliveryNav from '../components/DeliveryNav.svelte';
  import DeliveryProblem from '../components/DeliveryProblem.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import VerdictList from '../components/VerdictList.svelte';
  import DecisionPanel from '../components/DecisionPanel.svelte';
  import ProposePanel from '../components/ProposePanel.svelte';
  import ProvisionChanges from '../components/ProvisionChanges.svelte';
  import ObjectsFigure from '../components/ObjectsFigure.svelte';
  import RefusalNotice from '../components/RefusalNotice.svelte';
  import Fold from '../components/Fold.svelte';
  import HelpTip from '../components/HelpTip.svelte';
  import ChangeFigure from '../components/figure/ChangeFigure.svelte';
  import UndoPanel from '../components/UndoPanel.svelte';
  import BlamePanel from '../components/BlamePanel.svelte';
  import RecordPanel from '../components/RecordPanel.svelte';
  import Button from '../lib/primitives/Button.svelte';
  import AuditCard from '../components/AuditCard.svelte';

  // One change. It leads with where it stands and, while held, the decision;
  // the affected services, the checks with their proof and the details (facts,
  // decisions, timeline) fold below. A fold with a problem in it starts open.
  let { namespace, name, refreshTick = 0, miraURL = '' } = $props();

  const loader = createProductLoader(() => api.deliveryOperation(namespace, name));
  $effect(() => { loader.sync(String(refreshTick)); });
  onDestroy(() => loader.destroy());

  const data = $derived(loader.data);
  const e = $derived(data?.explanation);
  const op = $derived(data?.operation);
  const st = $derived(op?.status);
  const actions = $derived(data?.actions ?? []);
  const consumers = $derived(st?.plan?.floor?.consumers ?? []);
  const asker = $derived(actorBadge(e?.status?.actorClass));
  // What Pacto saw after the change only exists once it applied; before that
  // it is the plan's checks again, so it stays hidden.
  const happened = $derived(!!st?.applied || e?.status?.phase === 'Concluded');
  const after = $derived(st?.pointer?.after || '');
  const blocked = $derived(!!after && (e?.stage?.failedDigests ?? []).includes(after));
  const held = $derived(e?.status?.phase === 'Held');
  const checks = $derived([...(st?.plan?.verdicts ?? []), ...(happened ? e?.verdicts ?? [] : [])]);
  const concluded = $derived(e?.status?.phase === 'Concluded');
  // A concluded change says its failing check in its answer line, so the checks stay
  // folded; before then anything but a pass is a problem worth reading, so they open.
  const checksOpen = $derived(!concluded && checks.some((v) => v.result && v.result !== 'Pass'));
  const failing = $derived([...(happened ? e?.verdicts ?? [] : []), ...(st?.plan?.verdicts ?? [])].find((v) => v.result === 'Fail') ?? null);
  // The reason in words, without the code the summary already says ("AcceptedUnknown: ...").
  const reasonText = $derived.by(() => {
    const r = reasonAfter(e?.status?.reason, e?.status?.verification, e?.status?.outcome);
    const m = shortDigests(e?.status?.message);
    return [reasonWords(r), m].filter(Boolean).join(': ');
  });

  // While held, the page's title is the question, and one line says what breaks.
  const toD = $derived(e?.spec?.params?.to || st?.plan?.to || '');
  const toV = $derived(!toD ? '' : e?.spec?.type === AUTONOMY_TYPE ? levelLabel(toD) : versionLabel(toD, data?.versions));
  const env = $derived(`${namespace}/${e?.spec?.stage ?? ''}`);
  const heldTitle = $derived.by(() => {
    if (!e) return '';
    if (st?.applied) return `Keep ${toV || 'this change'} on ${env}?`;
    switch (e.spec.type) {
      case 'delivery.pacto.trianalab.io/promote': return `Ship ${toV || 'this version'} to ${env}?`;
      case 'delivery.pacto.trianalab.io/rollback': return `Roll ${env} back to ${toV || 'the version before'}?`;
      case AUTONOMY_TYPE: return `Move ${env} to ${toV || 'a new level'}?`;
      case TRUST_TYPE: return `May ${e.spec.params?.publisher?.subject || 'this signer'} publish what ${env} delivers?`;
      case RAMP_TYPE: return `Raise ${e.stage.service?.name || env} service-wide (${countOf(e.spec.params?.stages?.length ?? 0, 'Stage')})?`;
      default: return `${typeLabel(e.spec.type)} on ${env}?`;
    }
  });
  const heldLead = $derived.by(() => {
    if (!op) return null;
    if (decisionAsked(op) === 'approve' && consumers.length && !st?.applied) {
      return { head: `It breaks ${andList(consumers, 3)}.`, rest: `${consumers.length === 1 ? 'Its declared version range does' : 'Their declared version ranges do'} not accept ${toV || 'it'}.` };
    }
    const q = shortDigests(st?.question ?? '').split(/(?<=[.?])\s/)[0];
    return decisionAsked(op) === 'accept-unknown' ? { head: 'A check ended Unknown.', rest: q } : q ? { head: q, rest: '' } : null;
  });
  const checksMeta = $derived.by(() => {
    const n = {};
    for (const v of checks) n[v.result || 'Not run'] = (n[v.result || 'Not run'] ?? 0) + 1;
    return Object.entries(n).map(([r, c]) => `${formatCount(c)} ${r.toLowerCase()}`).join(' · ');
  });

  // The change that undid this one: the server reads it from the
  // environment's history, so the page never downloads the whole history.
  const undo = $derived(data?.undoneBy ?? null);

  const TIMES = [
    ['admitted', 'Admitted'], ['started', 'Started'], ['applied', 'Applied'], ['finished', 'Finished'],
    ['approvalDeadline', 'Decision due by'], ['executionDeadline', 'Must finish by'], ['verifyDeadline', 'Checks end by'],
  ];
  const timeline = $derived(TIMES.filter(([k]) => st?.times?.[k]).map(([k, label]) => ({ label, at: st.times[k], k }))
    .sort((a, b) => a.at.localeCompare(b.at)));

  // Said here, not in the decision panel: the change moves on once decided and
  // the panel goes with it, but the person should still read that it worked.
  let decided = $state('');
  let rollingBack = $state(false);
  let confirmCancel = $state(false);
  let cancelRefusal = $state(null);
  let cancelled = $state(false);
  // A cancelled change is deleted, so the next refresh answers 404: the page
  // keeps how it last looked, says it is gone and offers nothing to do.
  const gone = $derived(cancelled || (loader.error?.status === 404 && loader.error?.code !== 'DeliveryNotInstalled'));
  let pageEl = $state(null);
  const focusOn = (id) => pageEl?.querySelector(`[data-testid="${id}"]`)?.focus();
  async function askCancel(open) {
    confirmCancel = open;
    await tick();
    focusOn(open ? 'change-keep' : 'change-cancel');
  }
  // Undo and Blame are read views (G14): each fold reads its answer only once opened.
  let undoOpen = $state(false);
  let blameOpen = $state(false);
  // The change's own signed record, once the recorder wrote it: read only when opened.
  let recordOpen = $state(false);
  const recordID = $derived(st?.record?.digest ?? '');
  const closeFold = (id) => { const d = pageEl?.querySelector(`[data-testid="${id}"]`); if (d) d.open = false; };
  // What the decision rests on, before what it does: the prediction, the checks and the
  // services that made a person necessary, each from the plan the server recorded.
  // A promote toward production carries the readiness gate's verdict (511-S7): its line
  // says what the declared readiness scored against the minimum.
  const readinessVerdict = $derived((st?.plan?.verdicts ?? []).find((v) => v.gate === 'pacto.readiness') ?? null);
  const restsOn = $derived.by(() => {
    if (!held || !st?.plan) return [];
    return [
      `What Pacto predicted: ${predictionLabel(st.plan.predicted).replace(/\.$/, '')}.`,
      checksMeta && `Checks: ${checksMeta}.`,
      readinessVerdict && `${gateLabel(readinessVerdict.gate)}: ${verdictBadge(readinessVerdict).label || 'not decided'}${readinessVerdict.message ? `, ${readinessVerdict.message.replace(/\.$/, '')}` : ''}.`,
      consumers.length && `${consumers.length === 1 ? 'One service' : `${formatCount(consumers.length)} services`} made a person necessary: ${andList(consumers, 3)}.`,
    ].filter(Boolean);
  });
  // The button pressed goes away with what it did, so focus moves to the
  // message that says what happened, not to the top of the page.
  let doneMsg = $state(null);
  async function settleFocus() {
    await tick();
    doneMsg?.focus();
  }
  async function cancel() {
    cancelRefusal = null;
    try { await api.deliveryCancel(namespace, name); cancelled = true; loader.refresh(); }
    catch (err) { cancelRefusal = err; }
    confirmCancel = false;
    if (cancelled) await settleFocus();
  }
</script>

{#snippet changeActions()}
  {#if !gone && (actions.includes('cancel') || actions.includes('rollback'))}
    <div class="cd-actions">
      {#if actions.includes('rollback')}
        <Button onclick={() => (rollingBack = true)} data-testid="change-rollback">Roll back this change</Button>
      {/if}
      {#if actions.includes('cancel')}
        {#if confirmCancel}
          <span class="t-body-2">Cancel this change? Nothing has moved yet, and nothing will.</span>
          <Button size="sm" onclick={cancel}>Yes, cancel it</Button>
          <Button size="sm" data-testid="change-keep" onclick={() => askCancel(false)}>Keep it</Button>
        {:else}
          <Button data-testid="change-cancel" onclick={() => askCancel(true)}>Cancel this change</Button>
        {/if}
      {/if}
    </div>
  {/if}
{/snippet}

<div class="product-page" bind:this={pageEl}>
  <Breadcrumbs trail={[{ label: 'Delivery', href: deliveryInboxUrl() }, { label: `${namespace}/${name}` }]} />
  <PageHeader
    eyebrow="Change"
    title={e ? (held ? heldTitle : `${typeLabel(e.spec.type)} on ${namespace}/${e.spec.stage}`) : `${namespace}/${name}`}
    subtitle={changeSummary(e, namespace, data?.versions)}
    revalidating={!!data && loader.loading}
  />
  <!-- The tab this change is listed under: the inbox while it waits for this person,
       history once it has moved on. A held change for another team is in neither. -->
  <DeliveryNav current={!e ? '' : !held ? 'delivery-history' : actions.some((a) => a === 'approve' || a === 'accept-unknown') ? 'delivery-inbox' : ''} />

  {#if !data && loader.loading}
    <EmptyState loading={true} />
  {:else if !data && loader.error}
    {#if loader.error.status === 404 && loader.error.code !== 'DeliveryNotInstalled'}
      <EmptyState error={true} title="No such change" message={`${namespace}/${name} does not exist, or it finished and was cleaned up. ${loader.error.message}`} />
    {:else}
      <DeliveryProblem error={loader.error} onRetry={() => loader.refresh()} />
    {/if}
  {:else if data}
    <!-- Where it stands is the subtitle's sentence; this line adds why, never the phase
         and outcome again as chips. While held, the line says what breaks. -->
    {#if held}
      {#if heldLead}<DeliveryLead head={heldLead.head} rest={heldLead.rest} testid="change-answer" />{/if}
    {:else if failing}
      <DeliveryLead head={`${gateLabel(failing.gate)} failed${failing.message ? `: ${shortDigests(failing.message)}` : ''}.`} rest={reasonText && !/^A check failed/.test(reasonText) ? reasonText : ''} testid="change-answer" />
    {:else if reasonText}
      <p class="cd-status t-body-2" data-testid="change-answer" title={e.status.reason}>{reasonText}</p>
    {/if}

    {#if e?.spec?.params?.publisher}
      <!-- The signer a trust change asks about; the decision panel below confirms it. -->
      {@const p = e.spec.params.publisher}
      <p class="cd-publisher t-body-2" data-testid="change-publisher">Signer <bdi title={p.subject}>{p.subject}</bdi>, issuer <bdi title={p.issuer}>{p.issuer}</bdi>{#if p.repository}, repository <bdi title={p.repository}>{p.repository}</bdi>{/if}</p>
    {/if}

    {#if undo || blocked}
      <div class="cd-undone t-body-2" data-testid="change-undone">
        {#if undo}<p>Undone by <a href={deliveryChangeUrl(namespace, undo.operation)}>{undo.operation}</a>{#if undo.actorClass === 'controller'}{@const cause = undoCause(e.status.reason, e.status.message)}{' '}(automatic{#if cause.by}: <Person user={cause.by} people={data?.people} /> rejected the unknown{:else if cause.text}: {cause.text}{/if}){:else if undo.actor}, by <Person user={undo.actor} people={data?.people} />{/if}.</p>{/if}
        {#if blocked}<p>{versionLabel(after, data?.versions)} is blocked on {namespace}/{e.spec.stage}: it failed its checks here, so Pacto never promotes it here again.</p>{/if}
      </div>
    {/if}

    <ChangeFigure {data} {namespace} />

    {#if cancelled}
      <p class="t-body-2" role="status" tabindex="-1" bind:this={doneMsg}>Cancelled. Nothing changed.</p>
    {:else if gone}
      <p class="cd-stale t-body-2" role="alert" data-testid="change-gone">This change is gone: it was cancelled or cleaned up. This is how it last looked.</p>
    {:else if loader.error}
      <p class="cd-stale t-body-2" role="alert" data-testid="change-stale">The last refresh failed, so this may be out of date. <Button size="sm" onclick={() => loader.refresh()}>Retry</Button></p>
    {/if}
    {#if !held}{@render changeActions()}{/if}
    {#if cancelRefusal}<RefusalNotice error={cancelRefusal} />{/if}
    {#if rollingBack && !gone}
      <ProposePanel request={{ namespace, stage: e.spec.stage, type: 'delivery.pacto.trianalab.io/rollback', undoes: name }} {miraURL}
        onClose={() => { rollingBack = false; focusOn('change-rollback'); }} />
    {/if}

    {#if decided}<p class="cd-decided" role="status" tabindex="-1" data-testid="decision-recorded" bind:this={doneMsg}>{decided}</p>{/if}
    {#if restsOn.length && !gone}
      <section class="cd-rests" aria-labelledby="cd-rests-h" data-testid="change-rests-on">
        <h2 id="cd-rests-h" class="t-section-title">What does this decision rest on?</h2>
        <ul class="t-body-2">{#each restsOn as line (line)}<li>{line}</li>{/each}</ul>
      </section>
    {/if}
    {#if e.status.phase === 'Held' && !gone}
      <DecisionPanel {op} {actions} decisionRefusal={data?.decisionRefusal ?? ''} stage={e.stage} freshness={data?.decisionFreshness ?? 0} versions={data?.versions} people={data?.people} onDecided={(msg) => { decided = msg; loader.refresh(); settleFocus(); }} />
    {/if}

    <ProvisionChanges plan={st?.plan} />
    <ObjectsFigure objects={e?.objects ?? st?.plan?.objects ?? null} source={e?.spec?.source ?? st?.plan?.source ?? null} />
    {#if e.stage.service?.name}<AuditCard object={e.stage.service.name} {refreshTick} />{/if}

    <div class="cd-folds">
      {#if consumers.length}
        <Fold title={`Affected services (${formatCount(consumers.length)})`} id="cd-affected" labelledby="cd-affected" meta="why a person is needed">
          <div class="cd-consumers">
            <CappedList items={consumers} max={12} inline={true} label="Affected services" testid="affected-services">{#snippet item(c)}<a href={deliveryServiceUrl(c)}>{c}</a>{/snippet}</CappedList>
          </div>
        </Fold>
      {/if}

      <Fold title="Checks" meta={checksMeta || 'none recorded'} open={checksOpen} testid="change-checks">
        <div class="cd-compare">
          <section aria-labelledby="cd-predicted">
            <h3 id="cd-predicted" class="t-subsection-title">What Pacto predicted</h3>
            {#if st?.plan}
              <p class="t-body-2">{predictionLabel(st.plan.predicted)}</p>
              <VerdictList verdicts={st.plan.verdicts ?? []} {miraURL} provision={isProvision(e.spec?.type)} testid="predicted-verdicts" />
            {:else}
              <p class="t-body-2">No plan was recorded for this change.</p>
            {/if}
          </section>
          {#if happened}
            <section aria-labelledby="cd-actual">
              <h3 id="cd-actual" class="t-subsection-title">What happened</h3>
              <VerdictList verdicts={e.verdicts ?? []} {miraURL} provision={isProvision(e.spec?.type)} testid="actual-verdicts" />
            </section>
          {/if}
        </div>
      </Fold>

      {#if happened && !held}
        <Fold title="How to undo it" meta="a plan nobody has proposed" testid="change-undo" ontoggle={(ev) => { undoOpen = ev.currentTarget.open; }}>
          {#if undoOpen}<UndoPanel {namespace} stage={e.spec.stage} {name} {miraURL} onClose={() => closeFold('change-undo')} />{/if}
        </Fold>
      {/if}
      <Fold title="Who put the running version here" meta="from the signed records" testid="change-blame" ontoggle={(ev) => { blameOpen = ev.currentTarget.open; }}>
        {#if blameOpen}<BlamePanel {namespace} stage={e.spec.stage} {miraURL} onClose={() => closeFold('change-blame')} />{/if}
      </Fold>
      {#if recordID}
        <Fold title="Signed record" meta="what the recorder signed" testid="change-record" ontoggle={(ev) => { recordOpen = ev.currentTarget.open; }}>
          {#if recordOpen}<RecordPanel {namespace} stage={e.spec.stage} id={recordID} {miraURL} onClose={() => closeFold('change-record')} />{/if}
        </Fold>
      {/if}
      <Fold title="Details" meta="environment, versions, decisions, timeline" testid="change-details">
        <dl class="cd-facts t-body-2">
          {#if st?.question}<dt>Question</dt><dd data-testid="change-question">{shortDigests(st.question)}</dd>{/if}
          {#if e.stage.service?.name}<dt>Service</dt><dd data-testid="change-service"><a href={deliveryServiceUrl(e.stage.service.name)}><bdi>{e.stage.service.name}</bdi></a></dd>{/if}
          <dt>Environment</dt><dd data-testid="change-environment">{#if data.environment}<bdi>{data.environment}</bdi>, the Stage{' '}{/if}<a href={deliveryHistoryUrl({ namespace, stage: e.spec.stage })}>{namespace}/{e.spec.stage}</a>{#if e.stage.frozen}{' '}(frozen{#if e.stage.frozenReason}: {shortDigests(e.stage.frozenReason)}{/if}){/if}</dd>
          {#if data.level}<dt>Level</dt><dd data-testid="change-level"><span class="badge badge-neutral">{levelLabel(data.level)}</span>{' '}<HelpTip label={levelLabel(data.level)} text={levelHelp(data.level)} /></dd>{/if}
          {#each [['From', e.spec.params?.from], ['To', e.spec.params?.to]] as [label, d] (label)}
            {#if d && e.spec.type === AUTONOMY_TYPE}<dt>{label}</dt><dd>{levelLabel(d)}</dd>
            {:else if d}<dt>{label}</dt><dd>{#if data.versions?.[d]}{data.versions[d]}{' '}{/if}<code class="cd-digest" title={d}>{shortDigest(d)}</code>{#if !data.versions?.[d]}{' '}<span class="cd-digest">(version unknown)</span>{/if}{#if data.revisions?.[d]}{' '}<a href={fleetEntityUrl('revision', data.revisions[d])} aria-label={`revision of ${data.versions?.[d] || shortDigest(d)}`} data-testid="change-revision">revision</a>{/if}</dd>{/if}
          {/each}
          {#if e.spec.type === RAMP_TYPE}<dt>Stages</dt><dd data-testid="change-ramp-stages"><details class="disclosure cd-ramp"><summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>{countOf(e.spec.params?.stages?.length ?? 0, 'Stage')} stop asking a person; production keeps asking</summary><ul>{#each e.spec.params?.stages ?? [] as k (k)}<li><bdi>{k}</bdi></li>{/each}</ul></details></dd>{/if}
          <dt>Asked by</dt><dd><Person user={e.spec.actor.user} people={data?.people} />{#if asker}{' '}<span class="badge {asker.tone}" data-testid="actor-badge">{asker.label}</span>{' '}<span class="t-meta" data-testid="actor-source">({classSourceLabel(e.status?.actorClassifiedBy)})</span>{/if}{#if e.spec.onBehalfOf?.user}, for <Person user={e.spec.onBehalfOf.user} people={data?.people} />{/if}</dd>
          {#if e.spec.reason}<dt>Why</dt><dd>{e.spec.reason}</dd>{/if}
        </dl>

        <section aria-labelledby="cd-decisions">
          <h3 id="cd-decisions" class="t-subsection-title">Decisions</h3>
          {#if st?.approvals?.length}
            <ul class="cd-approvals">
              {#each st.approvals as a (a.name)}
                <li class="t-body-2"><strong>{decisionLabel(a.decision)}</strong> by <Person user={a.by} people={data?.people} />{#if a.authTime}, signed in at {authTimeText(a.authTime)}{/if}{#if a.note}: “{a.note}”{/if}<ApprovalAccess {a} /></li>
              {/each}
            </ul>
          {:else}
            <p class="t-body-2">Nobody has decided yet.</p>
          {/if}
        </section>
        <section aria-labelledby="cd-timeline">
          <h3 id="cd-timeline" class="t-subsection-title">Timeline</h3>
          {#if timeline.length}
            <ol class="cd-timeline t-body-2">
              {#each timeline as t (t.k)}<li><time datetime={t.at} title={t.at}>{timeLabel(t.at)}</time> {t.label}</li>{/each}
            </ol>
          {:else}
            <p class="t-body-2">Nothing has happened yet.</p>
          {/if}
        </section>
        {#if held}{@render changeActions()}{/if}
      </Fold>
    </div>
  {/if}
</div>

<style>
  .cd-stale { color: var(--c-err); margin: 0; }
  .cd-undone p { margin: 0; }
  .cd-undone a { color: var(--c-accent); text-decoration: underline; }
  .cd-decided { color: var(--c-ok); font-weight: var(--weight-semibold); margin: 0; }
  .cd-status { margin: 0; }
  .cd-publisher { margin: 0; overflow-wrap: anywhere; }
  .cd-facts { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--sp-1) var(--sp-3); margin: 0; }
  .cd-facts dt { color: var(--c-text-3); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); }
  .cd-facts dd { margin: 0; min-width: 0; overflow-wrap: anywhere; }
  .cd-digest { color: var(--c-text-2); }
  .cd-ramp ul { margin: var(--sp-1) 0 0; padding-left: var(--sp-4); }
  .cd-ramp bdi { overflow-wrap: anywhere; }
  .cd-facts a, .cd-consumers a { color: var(--c-accent); text-decoration: underline; }
  .cd-actions { display: flex; gap: var(--sp-2); align-items: center; flex-wrap: wrap; }
  .cd-consumers { margin: var(--sp-2) 0 0; display: flex; flex-direction: column; gap: var(--sp-1); align-items: flex-start; }
  .cd-compare { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(320px, 100%), 1fr)); gap: var(--sp-4); }
  .cd-compare section { display: flex; flex-direction: column; gap: var(--sp-2); }
  .cd-approvals, .cd-timeline { margin: var(--sp-1) 0 0; padding-left: var(--sp-5); }
  .cd-folds section h3 { margin: 0; }
  .cd-folds { display: flex; flex-direction: column; }
  .cd-rests h2 { margin: 0; }
  .cd-rests ul { margin: var(--sp-1) 0 0; padding-inline-start: var(--sp-5); overflow-wrap: anywhere; }
</style>
