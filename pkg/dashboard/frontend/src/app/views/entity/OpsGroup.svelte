<script module lang="ts">
  // The mockup's DAY2 operations, in its order. type is the delivery operation Pacto proposes for it; an operation with no
  // type has no write path yet and its dialog says so (it never pretends to run).
  export const DAY2: [id: string, label: string, what: string, type?: string][] = [
    ['restart', 'Restart', 'rolls the pods one at a time; no config changes'],
    ['scale-override', 'Scale', 'a temporary replica override that reverts on its own'],
    ['rotate-secret', 'Rotate secret', 'a new value through the secrets store; consumers can restart'],
    ['pause', 'Pause delivery', 'promotions into this environment wait', 'delivery.pacto.trianalab.io/freeze'],
    ['resume', 'Resume delivery', 'promotions continue', 'delivery.pacto.trianalab.io/unfreeze'],
    ['rollback', 'Roll back', 'back to the version that ran before', 'delivery.pacto.trianalab.io/rollback'],
    ['restore', 'Restore', 'brings the data back from a snapshot; the current data becomes a snapshot first'],
    ['break-glass', 'Break-glass', "time-boxed elevated access with a reason, a person's approval and auto-revoke"],
  ];
  export const opCmd = (type: string) => `pacto delivery propose --stage <stage> --type ${type} --reason "<why>"`;
</script>

<script lang="ts">
  // The mockup's opsGroup and opDialog: the governed day-2 operations of a service in one environment. Pause, Resume and
  // Roll back are delivery changes Pacto plans and proposes on the Stage; the others have no write path yet, so their
  // dialog explains the operation and says when it arrives. No shell, no exec.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  let { svc, env = 'production' }: { svc: string; env?: string } = $props();

  let op = $state<(typeof DAY2)[number] | null>(null);
  const spec = (o: (typeof DAY2)[number]) => promptOf({
    kind: 'operation', name: `${o[0]} ${svc} in ${env}`, goal: `${o[1]} ${svc} in ${env} through Pacto`, ev: [o[3] ? `delivery operation ${o[3]}` : 'no Pacto write path for this operation yet'], codes: [],
    cmd: o[3] ? opCmd(o[3]) : `pacto fleet get service:${svc}`, mcp: o[3] ? 'pacto_delivery_operation_plan' : 'pacto_fleet_get',
    steps: o[3] ? ['Plan the operation with pacto_delivery_operation_plan and read its verdicts.', 'Propose it with pacto_delivery_operation_propose; a person decides when the Stage asks for one.', 'Report the operation record.'] : [`Read ${svc} with pacto_fleet_get and report what the operation would touch.`, 'Stop: Pacto does not run this operation yet; a person runs it with the platform tooling.'],
  });
  const open = (o: (typeof DAY2)[number]) => { op = o; openDialog({ kind: 'custom', label: `${o[1]} ${svc}`, body: dlg }); };
</script>

{#snippet dlg()}{#if op}
  <h2 tabindex="-1">{op[1]} <span class="more">{svc} in {env}</span></h2><p>{op[2]}.</p>
  <dl class="kv"><dt>how Pacto runs it</dt><dd>{#if op[3]}Pacto plans it as the delivery operation <span class="mono">{op[3]}</span> on the Stage and proposes it as you; the Stage's gates and approvals decide.{:else}The dashboard does not run this operation yet. It arrives with governed day-2 operations; until then your platform tooling runs it.{/if}</dd><dt>recorded</dt><dd>{op[3] ? 'the signed operation record of the Stage' : 'nothing yet: Pacto only records the change it observes'}</dd></dl>
  {#if op[3]}<details class="md"><summary>Code</summary><pre class="code">{opCmd(op[3])}</pre></details>{/if}
  <div class="actions">{#if op[3]}<a class="btn primary" href="#/delivery/stages" data-dclose="1">Open the Stages</a>{/if}<AgentPrompt spec={spec(op)} /><button type="button" class="btn" data-dclose="1">Cancel</button></div>
{/if}{/snippet}

<section class="card ops" aria-labelledby="ops-h-{env}"><h3 class="h4" id="ops-h-{env}">Operations <span class="more">{svc} in {env}</span></h3><p class="more">Pause, Resume and Roll back are planned, show their verdicts, follow the Stage's gates and land in its signed record. Agents may prepare; a person decides where the Stage asks for one. No shell, no exec.</p>
  <div class="actions">{#each DAY2 as o (o[0])}<button type="button" class="btn sm" data-op="{o[0]}|{svc}|{env}" onclick={() => open(o)}>{o[1]}</button>{/each}<AgentPrompt spec={spec(DAY2[3])} /></div></section>
