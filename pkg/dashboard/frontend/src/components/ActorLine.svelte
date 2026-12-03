<script>
  // Who did what, and for whom, in one sentence (#640): "Proposed by an agent for
  // alice@acme.io at 09:41." The verb is the event's action; an agent reads "an agent",
  // its name in the title, and "for" names the person it acted on behalf of.
  import { actorLabel, actionVerb, clockOf } from '../lib/audit.ts';
  import { formatDateTime } from '../lib/dateFormat.ts';

  /** @type {{ event: import('../lib/audit.ts').AuditEvent }} */
  let { event } = $props();
  const a = $derived(actorLabel(event.actor ?? ''));
  const at = $derived(clockOf(event.time));
</script>

<span class="actor-line" data-testid="actor-line">{actionVerb(event)} by <bdi title={a.title} data-format={a.title !== a.who ? 'described' : undefined}>{a.who}</bdi>{#if a.onBehalfOf}{' '}for <bdi>{a.onBehalfOf}</bdi>{/if}{#if at}{' '}at <time datetime={event.time} title={formatDateTime(event.time)}>{at}</time>{/if}.</span>

<style>
  .actor-line { overflow-wrap: anywhere; }
</style>
