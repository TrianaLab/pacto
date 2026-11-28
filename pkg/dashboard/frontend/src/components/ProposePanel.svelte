<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.ts';
  import { session } from '../lib/session.svelte.ts';
  import { deliveryChangeUrl } from '../lib/router.ts';
  import { typeLabel, predictionLabel, shortDigest, sentence, timeLabel, outcomeTone, isProvision } from '../lib/delivery.ts';
  import VerdictList from './VerdictList.svelte';
  import DigestText from './DigestText.svelte';
  import RefusalNotice from './RefusalNotice.svelte';
  import Button from '../lib/primitives/Button.svelte';
  import { hold, UNDO_MS } from '../lib/actions.ts';
  import ProvisionChanges from './ProvisionChanges.svelte';

  // Plan first, then propose. The plan says what the promoter would do; the
  // proposal carries the plan's intent digest, so anything that moved since is
  // refused with a fresh plan instead of acting on a stale one.
  // `preview` is a plan already made (the Why card's): shown, never proposed from here.
  // `correlation` prefills the ticket or incident id, sent on propose only.
  // Propose is the confirm under the plan just read; the request then waits in the
  // browser for the undo window (#600 Decision 14) and nothing leaves before it ends.
  let { request, toVersion = '', miraURL = '', onClose = undefined, preview = null, correlation = '', holdMs = UNDO_MS } = $props();

  // The bound fields a person types after the plan: when the server proves
  // one of them alone explains a PlanStale, nothing else moved.
  const TYPED = ['reason', 'on-behalf-of person', 'reason and on-behalf-of person'];

  // svelte-ignore state_referenced_locally
  let plan = $state(preview);
  let planError = $state(null);
  let reason = $state('');
  // svelte-ignore state_referenced_locally
  let correlationId = $state(correlation);
  let behalf = $state('');
  const agent = $derived(session.caller?.class === 'agent');
  let busy = $state(false);
  let refusal = $state(null);
  let moved = $state(false);
  let headingEl = $state(null);

  async function loadPlan() {
    planError = null;
    try { plan = await api.deliveryPlan(request); } catch (e) { planError = e; }
  }

  onMount(() => { if (!preview) { headingEl?.focus(); loadPlan(); } });

  function send(intentDigest) {
    return api.deliveryPropose({
      ...request, reason: reason || undefined, onBehalfOf: (agent && behalf.trim()) || undefined,
      correlationID: correlationId.trim() || undefined, intentDigest,
    });
  }

  let holding = $state(0);
  let timer = null;
  let panelEl = $state(null);
  const focusOn = (id) => queueMicrotask(() => panelEl?.querySelector(`[data-testid="${id}"]`)?.focus());
  $effect(() => () => timer?.cancel());
  function confirm(e) {
    e.preventDefault();
    timer = hold(() => { timer = null; holding = 0; propose(); }, (left) => { holding = left; }, holdMs);
    focusOn('propose-undo');
  }
  function undo() {
    timer?.cancel();
    timer = null;
    holding = 0;
    focusOn('propose-go');
  }

  async function propose() {
    busy = true;
    refusal = null;
    moved = false;
    let retried = false;
    try {
      let out;
      let digest = plan.intentDigest;
      for (;;) {
        try { out = await send(digest); break; } catch (err) {
          // The plan is made with no reason and no on-behalf-of person, and the
          // digest binds both. When the server says one of them alone explains
          // the difference, the digest without them equals the one the person
          // read, so nothing else moved: propose once more with the fresh
          // plan's digest. Any other difference, or a second one, is a move.
          if (retried || err?.code !== 'PlanStale' || !err.plan || !TYPED.includes(err.differs)) throw err;
          retried = true;
          plan = err.plan;
          digest = err.plan.intentDigest;
        }
      }
      location.hash = deliveryChangeUrl(out.operation.metadata.namespace || request.namespace, out.operation.metadata.name);
    } catch (err) {
      if (err?.code === 'PlanStale' && err.plan) { plan = err.plan; moved = true; } else { refusal = err; }
    } finally {
      busy = false;
    }
  }

  function onKeydown(e) {
    if (e.key === 'Escape') { e.preventDefault(); if (holding) undo(); else onClose?.(); }
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<section class="pp" bind:this={panelEl} aria-labelledby={preview ? undefined : 'pp-title'} onkeydown={onKeydown} data-testid="propose-panel" aria-label={preview ? `The planned ${typeLabel(request.type).toLowerCase()}` : undefined}>
  <h3 id={preview ? undefined : 'pp-title'} class="t-subsection-title" tabindex="-1" bind:this={headingEl}>
    {typeLabel(request.type)} <bdi title={request.namespace}>{request.namespace}</bdi>/<bdi title={request.stage}>{request.stage}</bdi>{#if request.to}: <bdi title={toVersion || request.to}>{toVersion || shortDigest(request.to)}</bdi>{/if}
  </h3>
  {#if planError}
    <RefusalNotice error={planError} />
  {:else if !plan}
    <p class="t-body-2" role="status">Asking the cluster what would happen…</p>
  {:else}
    {#if moved}<p class="pp-moved t-body-2" role="alert">Something changed since the plan. This is the fresh plan; propose again if it still holds.</p>{/if}
    <p class="t-body" data-testid="plan-prediction"><strong>{predictionLabel(plan.predicted)}</strong></p>
    {#if plan.question}<p class="t-body-2">The question a person would be asked: {plan.question}</p>{/if}
    {#if plan.floor?.owners?.length}<p class="t-body-2">Only {plan.floor.owners.join(' or ')} may answer it.</p>{/if}
    <ProvisionChanges {plan} />
    {#if plan.conflicts?.length}<p class="t-body-2">In the way: {plan.conflicts.join(', ')}</p>{/if}
    {#if plan.next?.length}
      <div data-testid="plan-next"><p class="t-body-2"><strong>What happens next</strong></p>
        <ol class="pp-list t-body-2">{#each plan.next as line, i (i)}<li>{line}</li>{/each}</ol></div>
    {/if}
    {#if plan.order?.moveFirst?.length || plan.order?.unknown?.length}
      <div data-testid="plan-order"><p class="t-body-2"><strong>What must move first</strong></p>
        <ul class="pp-list t-body-2">
          {#each plan.order.moveFirst ?? [] as m, i (i)}<li><bdi><DigestText text={m.message} /></bdi></li>{/each}
          {#each plan.order.unknown ?? [] as u, i (i)}<li class="pp-unknown">Not known: <bdi>{u}</bdi></li>{/each}
        </ul></div>
    {/if}
    {#if plan.precedent}
      <div data-testid="plan-precedent"><p class="t-body-2"><strong>Earlier changes to this version</strong>{#if plan.precedent.completeness === 'partial'} <span class="t-meta">(partial: some records could not be read)</span>{/if}</p>
        {#if plan.precedent.entries?.length}
          <ul class="pp-list t-body-2">
            {#each plan.precedent.entries as e (e.stream + e.seq)}
              <li><span class="badge {outcomeTone(e.outcome)}">{e.outcome}</span> {typeLabel(e.type)}{#if e.finished}, {timeLabel(e.finished)}{/if}{#if e.reason}: <bdi>{e.reason}</bdi>{/if}</li>
            {/each}
          </ul>
        {:else}<p class="t-body-2">None recorded.</p>{/if}
        {#if plan.precedent.note}<p class="t-meta">{sentence(plan.precedent.note)}</p>{/if}
      </div>
    {/if}
    <VerdictList verdicts={plan.verdicts ?? []} {miraURL} provision={isProvision(request.type)} testid="plan-verdicts" />
    {#if !preview}
    <form class="pp-form" onsubmit={confirm}>
      <label class="pp-field">
        <span>Why (kept with the change)</span>
        <input class="input" type="text" bind:value={reason} maxlength="500" />
      </label>
      {#if agent}
        <label class="pp-field">
          <span>Who asked you for this (on behalf of)</span>
          <input class="input" type="text" bind:value={behalf} required autocomplete="off" data-testid="pp-on-behalf-of" />
        </label>
      {/if}
      <label class="pp-field">
        <span>Ticket or incident id (optional)</span>
        <input class="input" type="text" bind:value={correlationId} maxlength="128" pattern="[ -~]*" autocomplete="off" data-testid="pp-correlation" />
      </label>
      {#if holding}
        <div class="pp-btns" role="status" data-testid="propose-hold">
          <span>Sending in {holding} s</span>
          <Button variant="primary" onclick={undo} data-testid="propose-undo">Undo</Button>
        </div>
      {:else}
        <div class="pp-btns">
          <Button type="submit" variant="primary" disabled={busy} data-testid="propose-go">{busy ? 'Proposing…' : `Propose ${typeLabel(request.type).toLowerCase()}`}</Button>
          <Button onclick={() => onClose?.()}>Cancel</Button>
        </div>
      {/if}
    </form>
    {/if}
  {/if}
  {#if refusal}<RefusalNotice error={refusal} />{/if}
  {#if planError}<Button size="sm" onclick={() => onClose?.()}>Close</Button>{/if}
</section>

<style>
  .pp { border: 1px solid var(--c-accent-border); border-radius: var(--radius-md); padding: var(--sp-4); display: flex; flex-direction: column; gap: var(--sp-2); background: var(--c-surface); }
  .pp h3 { overflow-wrap: anywhere; }
  .pp h3:focus { outline: none; }
  .pp p { margin: 0; }
  .pp-moved { color: var(--c-warn); }
  .pp-list { margin: var(--sp-1) 0 0; padding-inline-start: var(--sp-4); overflow-wrap: anywhere; }
  .pp-unknown { color: var(--c-text-2); }
  .pp-form { display: flex; flex-direction: column; gap: var(--sp-2); }
  .pp-field { display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--text-sm); color: var(--c-text-2); }
  .pp-btns { display: flex; flex-wrap: wrap; gap: var(--sp-2); }
  @media (pointer: coarse) { .pp-form .input, .pp-btns :global(.btn) { min-block-size: 44px; } }
</style>
