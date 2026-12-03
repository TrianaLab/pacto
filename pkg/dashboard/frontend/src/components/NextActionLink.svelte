<script lang="ts">
  import { declareTarget } from '../lib/declare.ts';
  import { nextActionWords } from '../lib/entityLabels.ts';
  import { serviceDeclareUrl } from '../lib/router.ts';
  // @ts-expect-error — Svelte component has no declaration file
  import AgentPrompt from './AgentPrompt.svelte';

  // A next action, said once for every list that shows one. A declare action whose
  // subject is an inferred service opens that service's Declare panel; any other
  // action stays words, the CLI command a person runs. Either way its Agent prompt sits
  // beside it (#600 P37a: every element with a next command renders AgentPrompt).
  // prompt: false inside a control, where a button cannot nest; the caller renders the
  // AgentPrompt beside the control instead.
  type Props = { action?: { verb?: string; cli?: string; tool?: string } | null; subject?: { kind?: string; key?: string; declaration?: string } | null; cls?: string; prompt?: boolean };
  let { action = null, subject = null, cls = '', prompt = true }: Props = $props();
  const key = $derived(declareTarget(action, subject));
</script>

{#if key}
  <a class="nal {cls}" href={serviceDeclareUrl(key)} data-testid="next-action-link" title={action?.cli || undefined}>Declare this service</a>
{:else if action?.verb}
  <span class={cls || undefined}>{nextActionWords(action)}</span>
{/if}{#if prompt && (key || action?.verb)}{' '}<AgentPrompt goal={key ? 'Declare this service' : nextActionWords(action)} cli={action?.cli ?? ''} tool={action?.tool ?? ''} />{/if}

<style>
  .nal { overflow-wrap: anywhere; }
  @media (pointer: coarse) {
    .nal { display: inline-flex; align-items: center; min-block-size: 44px; }
  }
</style>
