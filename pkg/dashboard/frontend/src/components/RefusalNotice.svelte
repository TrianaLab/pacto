<script>
  // A refused action, said plainly: the dashboard's own words for the refusals
  // it knows, then the reason exactly as the server or the apiserver gave it.
  // A refusal the dashboard can name keeps the server's words one click away;
  // one it cannot name shows them, since they are all the reader has. Its catalog
  // code (512-S7) sits beside the headline, so a reader can look it up. The next
  // step comes first, copyable when it is a pacto command and plain words otherwise; path: message, the closest valid value and the MCP tool sit
  // under Details. onScreen is a command the host already shows, so the notice
  // does not repeat it.
  import Copyable from './Copyable.svelte';
  import AgentPrompt from './AgentPrompt.svelte';
  import { isCommand } from '../lib/delivery.ts';

  let { error, onScreen = '' } = $props();

  const HEADLINES = {
    NotYourTeam: 'Only the team the question names may answer it.',
    NoOwnerTeam: 'No team is declared, so only break-glass can override.',
    OwnChange: 'Someone else must decide on a change you asked for.',
    AgentsMayNotApprove: 'Agents cannot approve.',
    CannotUpdateWorkload: 'Only people who may update this workload decide its changes.',
    ApproverUnverified: 'Pacto could not check whether you may update this workload.',
    AuthTimeUnavailable: 'Pacto does not know when you signed in, so you cannot approve here.',
    ApproveFromCLI: 'Decide from the command line on your own machine.',
    LoginNotConfigured: 'This dashboard has no sign-in, so it takes no decisions.',
    LoginRequired: 'Sign in first.',
    FreshLoginRequired: 'Deciding needs a fresh sign-in.',
    OverrideFromCLI: 'An override is break-glass and stays on the command line.',
    DeliveryNotInstalled: 'Delivery is not installed on this cluster.',
    ClusterUnreachable: 'The dashboard cannot reach the cluster right now.',
    PlanStale: 'Something changed since the plan.',
    OfferingSchemaOpen: 'Its parameters are not a closed space yet.',
    OwnerRequired: 'Name the team that owns it first.',
    OfferingSourceUnverified: 'Pacto could not verify who produced this offering.',
  };

  const code = $derived(error?.code || '');
  const known = $derived(!!HEADLINES[code]);
  const headline = $derived(HEADLINES[code] || (error?.status === 403 ? 'The cluster refused.' : 'That did not work.'));
  const message = $derived(error?.message || error?.detail || String(error));
  const path = $derived(error?.path || '');
  const next = $derived(error?.cli || error?.command || '');
  const closest = $derived(error?.closest == null || error.closest === '' ? '' : String(error.closest));
  const mcp = $derived(error?.mcp || '');
</script>

{#snippet where()}
  <p class="rn-detail t-body-2" data-testid="refusal-path">{#if path}<bdi class="rn-wrap" title={path}>{path}</bdi>{': '}{/if}{message}</p>
{/snippet}

<div class="rn" role="alert" data-testid="refusal" data-code={code}>
  <p class="rn-head"><strong>{headline}</strong>{#if code}{' '}<code class="rn-code" data-testid="refusal-code" title="The refusal's code in the catalog">{code}</code>{/if}</p>
  {#if next && next !== onScreen}
    <p class="rn-next t-body-2" data-testid="refusal-next">Next: {#if isCommand(next)}<Copyable value={next} label="next command" />{:else}<bdi class="rn-wrap">{next}</bdi>{/if} <AgentPrompt goal={`${headline} Resolve ${code || 'this refusal'}`} cli={isCommand(next) ? next : ''} tool={mcp} codes={code ? [code] : []} /></p>
  {/if}
  {#if !known}{@render where()}{/if}
  {#if known || closest || mcp}
    <details class="disclosure rn-more">
      <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>Details</summary>
      {#if known}{@render where()}{/if}
      {#if closest}<p class="rn-detail t-body-2" data-testid="refusal-closest">valid: <bdi class="rn-wrap" title={closest}>{closest}</bdi></p>{/if}
      {#if mcp}<p class="rn-detail t-body-2" data-testid="refusal-mcp">Over MCP: <code><bdi class="rn-wrap" title={mcp}>{mcp}</bdi></code></p>{/if}
    </details>
  {/if}
</div>

<style>
  .rn { border: 1px solid var(--c-err-border); background: var(--c-err-bg); color: var(--c-err); border-radius: var(--radius-sm); padding: var(--sp-2) var(--sp-3); display: flex; flex-direction: column; gap: var(--sp-1); }
  .rn p { margin: 0; }
  .rn-detail, .rn-wrap { overflow-wrap: anywhere; }
  .rn-next { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1); min-width: 0; }
  .rn-more > summary { min-height: 0; color: inherit; }
  .rn-code { font-size: var(--text-xs); overflow-wrap: anywhere; }
</style>
