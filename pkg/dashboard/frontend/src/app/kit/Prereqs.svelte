<script lang="ts">
  // cold test 15 C1: the prerequisite findings (data/prereq.ts), drawn the same way by the service page and the approve
  // dialog: each with its state, what it needs, the team that owns the next step and the action that asks it (the request
  // copied, ready to send, and that team's page). The fix Pacto makes itself (use) is said in the fix and offered in the
  // builder's certificate panel, where the host is edited.
  import Sw from './Sw.svelte';
  import { copyText } from '../ui.svelte.ts';
  import { envParts, type Prereq } from '../data/prereq.ts';
  let { ps }: { ps: readonly Prereq[] } = $props();
</script>

<ul class="rows" data-prereqs={ps.length}>{#each ps as x (x.code + x.block)}<li data-code={x.code} data-prereq-state={x.state}>
  <span class="r"><Sw status={x.state === 'open' ? 'warn' : 'ok'} word={x.state === 'open' ? 'Open' : 'Resolved'} /></span>
  <span class="t1">{#each envParts(x.text) as p, i (i)}{#if i % 2}<code class="mono">{p}</code>{:else}{p}{/if}{/each}</span>
  <span class="s">{x.fix} Owner of the next step: <a href={x.href} data-prereq-team={x.team}>{x.team}</a>.</span>
  {#if x.state === 'open'}<span class="actions"><button type="button" class="btn sm" data-prereq-request={x.code} title="Copies the request, ready to send to {x.team}" onclick={() => copyText(x.request, `Request copied: send it to ${x.team}`)}>{x.action}</button></span>{/if}
</li>{/each}</ul>
