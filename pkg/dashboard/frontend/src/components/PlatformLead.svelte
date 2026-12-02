<script>
  // Home showing everything leads with the platform (#600 P37b, the mockup's ovgrid): what
  // the platform declares, the changes held for a decision and what Pacto did lately, one
  // row. Hick: four block counts and at most three decisions. Von Restorff: the decisions
  // card is the only accent. Approve follows the inbox: only where the server says your
  // decision would count, through ConfirmAction with ten seconds to undo.
  import { untrack } from 'svelte';
  import { api } from '../lib/api.ts';
  import { keepEqual } from '../lib/keepEqual.ts';
  import { formatCount, countOf } from '../lib/format.ts';
  import { scope } from '../lib/scope.svelte.ts';
  import { buildUrl, deliveryChangeUrl, deliveryEnvironmentsUrl, deliveryHistoryUrl, deliveryInboxUrl, fleetGoldenPathsUrl, fleetOfferingsUrl, fleetSourcesUrl } from '../lib/router.ts';
  import Button from '../lib/primitives/Button.svelte';
  import AgentPrompt from './AgentPrompt.svelte';
  import ConfirmAction from './ConfirmAction.svelte';
  import Copyable from './Copyable.svelte';
  import PactoDid from './PactoDid.svelte';

  /** goldenPaths and sources come from the overview the page already read. */
  let { delivery = false, stats = false, refreshTick = 0, goldenPaths = 0, sources = 0 } = $props();

  let offerings = $state(null);
  let environments = $state(null);
  let now = $state.raw(null);
  let ladder = $state.raw(null);
  let unread = $state(false);
  async function load() {
    // ponytail: Now live reads /api/delivery/inflight too; one read shared by both if it shows in the budgets.
    // Each read starts inside a promise, so one that throws at once is a rejection like any other.
    const [o, e, n, i] = await Promise.allSettled([
      () => api.fleetEntities({ kinds: ['offering'], limit: 1 }),
      () => (delivery ? api.deliveryEnvironments({ limit: 1 }) : null),
      () => (delivery ? api.deliveryInflight() : null),
      () => (delivery ? api.deliveryInbox({ limit: 1 }) : null),
    ].map((read) => Promise.resolve().then(read)));
    offerings = o.status === 'fulfilled' ? o.value.total : null;
    environments = e.status === 'fulfilled' && e.value ? e.value.environmentNames.length : null;
    now = keepEqual(now, n.status === 'fulfilled' ? n.value : null);
    ladder = keepEqual(ladder, i.status === 'fulfilled' ? (i.value?.ladder ?? null) : null);
    unread = delivery && (n.status === 'rejected' || i.status === 'rejected');
  }
  $effect(() => { void refreshTick; untrack(load); });

  const blocks = $derived([
    ['Offerings', offerings, 'declared', fleetOfferingsUrl()],
    ['Golden paths', goldenPaths, 'declared', fleetGoldenPathsUrl()],
    ['Environments', delivery ? environments : null, 'with a Stage', deliveryEnvironmentsUrl()],
    ['Data sources', sources, 'connected', fleetSourcesUrl()],
  ]);
  const decisions = $derived(now?.decisions ?? []);
  const proposal = $derived(ladder?.proposal?.length ? ladder : null);
  const decisionCount = $derived((now?.atGate ?? 0) + (proposal ? 1 : 0));
  const title = (d) => `${d.service || d.name}${d.toVersion ? ` ${d.toVersion}` : ''} to ${d.stage}`;

  let placing = $state(false);
  let deciding = $state(null);
  async function approve() {
    const out = await api.deliveryDecide(deciding.namespace, deciding.name, deciding.decision === 'accept-unknown' ? 'accept-unknown' : 'approve');
    return { identity: scope.me?.identity?.login || '', record: out.approval };
  }
</script>

<div class="lead">
  <section class="card lead-c" aria-labelledby="pb-h" data-landmark="platform-blocks-built" data-testid="platform-blocks">
    <h2 id="pb-h" class="t-subsection-title">Your platform</h2>
    <ul class="pb-l">
      {#each blocks as [label, n, word, href] (label)}
        <li><a {href}><b>{label}</b><span class="t-meta">{n == null ? 'unknown' : `${formatCount(n)} ${word}`}</span></a></li>
      {/each}
    </ul>
    <p><Button size="sm" variant="primary" href={buildUrl()}>Create</Button></p>
  </section>

  <section class="card lead-c lead-dec" aria-labelledby="nd-h" data-landmark="needs-decision" data-testid="needs-decision">
    <h2 id="nd-h" class="t-subsection-title">Needs a decision <span class="t-meta">{delivery && now ? formatCount(decisionCount) : ''}</span></h2>
    {#if !delivery}
      <p class="t-meta">Delivery is not connected here, so what waits for a decision is unknown.</p>
    {:else if unread && !now}
      <p class="t-meta" role="alert">Pacto could not read what waits for a decision; it is unknown.</p>
    {:else if now && !decisions.length && !proposal}
      <p class="t-meta"><span aria-hidden="true">✓</span> Nothing waits for a decision. <a href={deliveryHistoryUrl()}>See past decisions</a></p>
    {:else if now}
      <ul class="nd-l">
        {#each decisions as d (`${d.cluster}/${d.namespace}/${d.name}`)}
          <li>
            <a href={deliveryChangeUrl(d.namespace, d.name)}><bdi>{title(d)}</bdi></a>
            <span class="nd-a">
              <Button size="sm" variant="primary" disabled={!d.mayDecide} title={d.mayDecide ? '' : `Only a person in ${d.owners?.length ? d.owners.join(', ') : 'a team the question names'} may decide`}
                onclick={() => { deciding = d; }}>Approve</Button>
              <AgentPrompt goal={`Prepare the decision on ${title(d)}`} cli={`pacto delivery approve ${d.name} -n ${d.namespace}`} tool="pacto_delivery_get" person />
            </span>
          </li>
        {/each}
        {#if proposal}
          <li>
            <a href={deliveryInboxUrl()}>Place {proposal.proposal.map((r) => r.name).join(', ')} on the installation ladder</a>
            <span class="nd-a">
              <Button size="sm" disabled={!proposal.canConfirm} title={proposal.canConfirm ? '' : 'Only a person who may confirm the ladder can confirm it'}
                aria-expanded={placing} onclick={() => (placing = !placing)}>Confirm placement</Button>
              <AgentPrompt goal="Prepare confirming the installation ladder" cli={proposal.command} person />
            </span>
            {#if placing}<Copyable value={proposal.command} label="command" />{/if}
          </li>
        {/if}
      </ul>
      {#if (now?.atGate ?? 0) > decisions.length}<p class="t-meta"><a href={deliveryInboxUrl()}>{countOf(now.atGate - decisions.length, 'more change')} at a gate</a></p>{/if}
    {/if}
  </section>

  <PactoDid {stats} {refreshTick} max={3} />
</div>
{#if deciding}
  <ConfirmAction open kind="approve" onClose={() => { deciding = null; load(); }} send={approve}
    title="Approve {title(deciding)}" plan={[deciding.question || deciding.reason || ''].filter(Boolean)}
    impact={(deciding.consumers ?? []).length ? `It reaches ${countOf(deciding.consumers.length, 'consumer')}: ${deciding.consumers.join(', ')}.` : ''}
    why={(deciding.owners ?? []).length ? `The teams that may answer: ${deciding.owners.join(', ')}.` : ''} />
{/if}

<style>
  .lead { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 18rem), 1fr)); gap: var(--sp-3); align-items: start; }
  .lead-c { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-md); background: var(--c-surface); }
  .lead-c h2, .lead-c p { margin: 0; }
  .lead-dec { border-color: var(--c-accent-border, var(--c-accent)); }
  .pb-l { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 8rem), 1fr)); gap: var(--sp-1); }
  .pb-l a { display: flex; flex-direction: column; padding: var(--sp-1) var(--sp-2); border: 1px solid var(--c-border); border-radius: var(--radius-sm); color: var(--c-text); text-decoration: none; min-inline-size: 0; overflow-wrap: anywhere; }
  .pb-l a:hover { border-color: var(--c-accent); }
  .nd-l { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .nd-l li { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; overflow-wrap: anywhere; }
  .nd-a { display: flex; flex-wrap: wrap; gap: var(--sp-1); align-items: center; }
</style>
