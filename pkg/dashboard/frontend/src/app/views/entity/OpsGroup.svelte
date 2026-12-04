<script module lang="ts">
  // The mockup's DAY2 operations, in its order. type is the delivery operation Pacto plans and proposes for it on the
  // service's Stage; an operation with no type has no delivery operation yet and its dialog says so (it never pretends to run).
  export const DAY2: [id: string, label: string, what: string, type?: string][] = [
    ['restart', 'Restart', 'rolls the pods one at a time; no config changes'],
    ['scale-override', 'Scale', 'a temporary replica override that reverts on its own'],
    ['rotate-secret', 'Rotate secret', 'a new value through the secrets store; consumers can restart'],
    ['pause', 'Pause delivery', 'promotions into this environment wait', 'delivery.pacto.trianalab.io/freeze'],
    ['resume', 'Resume delivery', 'promotions continue', 'delivery.pacto.trianalab.io/unfreeze'],
    ['rollback', 'Roll back', 'back to the version that ran before', 'delivery.pacto.trianalab.io/rollback'],
    ['restore', 'Restore', 'brings the data back from a snapshot; the current data becomes a snapshot first', 'delivery.pacto.trianalab.io/restore'],
    ['break-glass', 'Break-glass', "time-boxed elevated access with a reason, a person's approval and auto-revoke"],
  ];
  export const OVERRIDE = 'delivery.pacto.trianalab.io/override';
  export const opCmd = (type: string, stage = '<stage>', extra = '') => `pacto delivery propose --stage ${stage} --type ${type}${extra} --reason "<why>"`;
</script>

<script lang="ts">
  // The mockup's opsGroup and opDialog: the governed day-2 operations of a service in one environment, with the mockup's
  // fields (replicas, revert time, snapshot, point in time, duration, reason). Pause, Resume and Restore are delivery
  // operations: the dialog asks the server for the plan on the service's Stage (delivery-plan), shows its verdicts, and
  // proposes it as you (delivery-propose) with the plan's intent digest; the Stage's gates and approvals decide. Roll back
  // undoes one change, so it opens from that change. Break-glass is an override a person raises on the command line.
  // Restart, Scale and Rotate secret have no delivery operation yet: their dialog says so. No shell, no exec.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { openDialog, closeDialog, toast, copyText } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { plural } from '../../kit/kit.ts';
  import { cached, forget } from '../../data/core.ts';
  import { api, ApiError, type DeliveryPlan } from '../../../lib/api.ts';
  let { svc, env = 'production', consumers }: { svc: string; env?: string; consumers?: number } = $props();

  type Op = (typeof DAY2)[number];
  let op = $state<Op | null>(null);
  let stage = $state<{ namespace: string; stage: string } | null>(null);
  let looked = $state(false);
  // the service's Stages in other environments, to pick from when it has none in env; at is the environment the dialog acts in
  let others = $state<{ namespace: string; stage: string; environment: string }[]>([]);
  let at = $state('');
  let plan = $state<DeliveryPlan | null>(null);
  let busy = $state(false);
  let err = $state<Record<string, string>>({});
  let fail = $state('');
  let f = $state({ replicas: '', expires: '4h', reason: '', restart: true, from: 'snapshot', snap: '', pitr: '', dur: '1 hour', config: '' });
  const prod = $derived((at || env) === 'production');
  const ACT: Record<string, string> = { pause: 'Pause', resume: 'Resume', restore: 'Restore' };
  const runs = (o: Op) => !!o[3] && o[0] !== 'rollback';

  // what happens to the consumers, named by how many the graph lists (D-08.2); with no count read, "its consumers"
  const cons = $derived(consumers == null ? 'its consumers' : plural(consumers, 'consumer'));
  const one = $derived(consumers === 1);
  const impact = (o: Op) => ({
    restart: `${svc} restarts pod by pod in ${at || env}; ${cons} ${one ? 'keeps' : 'keep'} being served.`,
    'scale-override': `${svc} runs ${f.replicas || 'more'} replicas in ${at || env} until the override reverts after ${f.expires}, then what the contract declares; ${cons} ${one ? 'keeps' : 'keep'} being served throughout.`,
    'rotate-secret': `the secrets store writes a new value${f.restart ? '; the consumers that read it restart to read it' : ''}.`,
    pause: `Promotions into ${at || env} wait; what runs keeps running.`,
    resume: `Promotions into ${at || env} continue from where they waited.`,
    rollback: `${svc} goes back to the previous digest in ${at || env}; the record cites both digests.`,
    restore: `${svc} reads the restored data in ${at || env}; ${cons} ${one ? 'sees' : 'see'} the older data; writes since then stay in the snapshot taken before the restore.`,
    'break-glass': `One identity gets elevated access to ${svc}'s namespace in ${at || env} until the window ends; ${cons} ${one ? 'keeps' : 'keep'} being served unless that identity changes ${svc}; every call is recorded.`,
  } as Record<string, string>)[o[0]];
  const extra = (o: Op) => o[0] === 'restore' ? ` --configuration ${f.config || '<configuration>'}${f.from === 'pitr' ? ` --point-in-time ${f.pitr ? new Date(f.pitr).toISOString() : '<time>'}` : f.snap ? ` --snapshot ${f.snap}` : ''}` : '';
  const cmdOf = (o: Op) => (o[0] === 'break-glass' ? opCmd(OVERRIDE, stage?.stage, ' --to <digest>') : o[3] ? opCmd(o[3], stage?.stage, extra(o)) : `pacto fleet get service:${svc}`);
  const spec = (o: Op) => promptOf({
    kind: 'operation', name: `${o[0]} ${svc} in ${env}`, goal: `${o[1]} ${svc} in ${env} through Pacto`, ev: [o[3] ? `delivery operation ${o[3]}` : o[0] === 'break-glass' ? 'an override, raised by a person on the command line' : 'no Pacto write path for this operation yet'], codes: [],
    cmd: cmdOf(o), mcp: o[3] ? 'pacto_delivery_operation_plan' : 'pacto_fleet_get',
    steps: o[3] ? ['Plan the operation with pacto_delivery_operation_plan and read its verdicts.', 'Propose it with pacto_delivery_operation_propose; a person decides when the Stage asks for one.', 'Report the operation record.'] : o[0] === 'break-glass' ? ['Read the Stage with pacto_delivery_environments and report what the override would move.', 'Stop: break-glass is an override a person raises with pacto delivery propose --type override.'] : [`Read ${svc} with pacto_fleet_get and report what the operation would touch.`, 'Stop: Pacto does not run this operation yet; a person runs it with the platform tooling.'],
  });

  // the service's Stage in this environment, from the delivery read; none means the dashboard cannot plan here
  async function findStage() {
    const e = await cached(`dlv:env:${svc}`, () => api.deliveryEnvironments({ service: svc })).catch(() => null);
    const mine = (e?.environments ?? []).filter((x) => x.service === svc);
    const r = mine.find((x) => x.environment === env);
    stage = r ? { namespace: r.namespace, stage: r.stage } : null;
    others = r ? [] : mine.map((x) => ({ namespace: x.namespace, stage: x.stage, environment: x.environment }));
    looked = true;
  }
  const open = (o: Op) => {
    op = o; plan = null; err = {}; fail = ''; looked = false; stage = null; others = []; at = env;
    f = { replicas: '', expires: '4h', reason: '', restart: true, from: 'snapshot', snap: '', pitr: '', dur: '1 hour', config: '' };
    openDialog({ kind: 'custom', label: `${o[1]} ${svc}`, body: dlg });
    if (runs(o) || o[0] === 'break-glass') void findStage();
  };

  // the mockup's field checks, before anything is asked of the server
  function check(o: Op): boolean {
    const e: Record<string, string> = {};
    const n = +f.replicas;
    if (o[0] === 'scale-override' && (!f.replicas || !Number.isInteger(n) || n < 1)) e.replicas = 'Replicas is a whole number of at least 1.';
    if (o[0] === 'restore' && f.from === 'pitr' && (!f.pitr || new Date(f.pitr) > new Date())) e.pitr = 'Pick a moment in the past, inside the retention window.';
    if (o[0] === 'restore' && !f.config) e.config = 'Name the configuration whose offering keeps the backup.';
    if ((o[0] === 'scale-override' || o[0] === 'break-glass' || o[0] === 'restore') && !f.reason.trim()) e.reason = o[0] === 'restore' ? 'A restore needs a reason for the record.' : 'A temporary override needs a reason.';
    err = e;
    return !Object.keys(e).length;
  }
  const req = (o: Op) => ({
    namespace: stage!.namespace, stage: stage!.stage, type: o[3], reason: f.reason.trim() || undefined,
    ...(o[0] === 'restore' ? { restore: { configuration: f.config, ...(f.from === 'pitr' ? { pointInTime: new Date(f.pitr).toISOString() } : f.snap ? { snapshot: f.snap } : {}) } } : {}),
  });
  const why = (e: unknown) => (e instanceof ApiError ? e.message : (e as Error)?.message || 'Pacto did not answer');
  async function doPlan(o: Op) {
    if (!stage || busy || !check(o)) return;
    busy = true; fail = '';
    try { plan = await api.deliveryPlan(req(o) as never); } catch (e) { plan = null; fail = why(e); } finally { busy = false; }
  }
  // break-glass: the person runs the override themselves; the dashboard only hands over the command
  const copyBg = (o: Op) => { if (check(o)) void copyText(`${cmdOf(o)} # ${f.dur}: ${f.reason.trim()}`, 'Copied the break-glass command: run it from your terminal as yourself'); };
  async function doPropose(o: Op) {
    if (!stage || !plan?.intentDigest || busy) return;
    busy = true; fail = '';
    try {
      await api.deliveryPropose({ ...req(o), intentDigest: plan.intentDigest } as never);
      forget(); closeDialog();
      toast(`${o[1]} of ${svc} in ${at} proposed on Stage ${stage.stage} · recorded in its signed record`);
    } catch (e) { fail = why(e); } finally { busy = false; }
  }
</script>

{#snippet ferr(k: string)}{#if err[k]}<p class="ferr"><b>{k === 'reason' || k === 'config' ? 'ParameterRequired' : 'ParameterOutOfRange'}</b> {err[k]}</p>{/if}{/snippet}
{#snippet dlg()}{#if op}
  <h2 tabindex="-1">{op[1]} <span class="more">{svc} in {at}</span></h2><p>{op[2]}.</p>
  <dl class="kv"><dt>impact</dt><dd>{impact(op)}</dd><dt>who may run it</dt><dd>{op[3] ? `the Stage's gates and approvals decide; agents may prepare${prod ? ', production waits for an approval where the Stage asks for one' : ''}` : op[0] === 'break-glass' ? 'a person in the break-glass group, on the command line; agents never raise it' : 'your platform tooling, until Pacto runs it'}</dd>
    <dt>how Pacto runs it</dt><dd>{#if runs(op)}Pacto plans it as the delivery operation <span class="mono">{op[3]}</span> on the Stage and proposes it as you.{:else if op[3]}It undoes one change: open that change from the Stages and roll it back there.{:else if op[0] === 'break-glass'}Break-glass is the override <span class="mono">{OVERRIDE}</span>: a person raises it with the command below; the dashboard never does.{:else}The dashboard does not run this operation yet. It arrives with governed day-2 operations; until then your platform tooling runs it.{/if}</dd>
    {#if runs(op) || op[0] === 'break-glass'}<dt>Stage</dt><dd>{#if stage}<span class="mono">{stage.namespace}/{stage.stage}</span>{:else if looked && others.length}<label>Pacto sees no Stage of {svc} in {env}; pick one of its Stages <select data-opf="stage" onchange={(e) => { const r = others[+e.currentTarget.value]; if (r) { stage = { namespace: r.namespace, stage: r.stage }; at = r.environment; plan = null; } }}><option value="" selected>choose a Stage</option>{#each others as r, i (r.namespace + '/' + r.stage)}<option value={i}>{r.environment}: {r.namespace}/{r.stage}</option>{/each}</select></label>{:else if looked}Pacto sees no Stage of {svc} in {env}: unknown, not absent. Nothing can be planned here.{:else}reading…{/if}</dd>{/if}
    <dt>recorded</dt><dd>{op[3] || op[0] === 'break-glass' ? 'the signed operation record of the Stage' : 'nothing yet: Pacto only records the change it observes'}</dd></dl>
  {#if op[0] === 'scale-override'}<div class="form"><label class="fld"><span>Replicas</span><input type="number" data-opf="replicas" bind:value={f.replicas} aria-invalid={err.replicas ? 'true' : undefined}><small>The contract's scaling range and the namespace quota bound it; the Stage refuses a value outside them</small></label>{@render ferr('replicas')}<label class="fld"><span>Reverts after</span><select data-opf="expires" bind:value={f.expires}><option>1h</option><option>4h</option><option>24h</option></select><small>mandatory: the override reverts after {f.expires}</small></label><label class="fld"><span>Reason</span><input data-opf="reason" placeholder="why" autocomplete="off" bind:value={f.reason} aria-invalid={err.reason ? 'true' : undefined}></label>{@render ferr('reason')}</div>
  {:else if op[0] === 'rotate-secret'}<label class="chk"><input type="checkbox" data-opf="restart" bind:checked={f.restart}> Restart the {consumers ? plural(consumers, 'consumer') : 'consumers'} that read it after the rotation</label>
  {:else if op[0] === 'restore'}<fieldset class="fld"><legend>Restore from</legend><label class="chk"><input type="radio" name="rsfrom" data-opf="from" value="snapshot" bind:group={f.from}> A snapshot</label><label class="chk"><input type="radio" name="rsfrom" data-opf="from" value="pitr" bind:group={f.from}> A point in time <span class="more">for an offering that keeps a continuous log</span></label></fieldset><div class="form"><label class="fld"><span>Configuration</span><input data-opf="config" placeholder="the configuration that keeps the backup" autocomplete="off" bind:value={f.config} aria-invalid={err.config ? 'true' : undefined}><small>Its offering keeps the backup (backup or postgresql)</small></label>{@render ferr('config')}<label class="fld"><span>Snapshot</span><select data-opf="snap" bind:value={f.snap} disabled={f.from === 'pitr'}><option value="">the newest backup</option></select><small>Pacto does not list the backups yet: the restore takes the newest unless you restore to a point in time</small></label><label class="fld"><span>Point in time</span><input type="datetime-local" data-opf="pitr" bind:value={f.pitr} disabled={f.from !== 'pitr'} aria-invalid={err.pitr ? 'true' : undefined}><small>The offering's retention window bounds it; the restore gate refuses a moment outside it</small></label>{@render ferr('pitr')}<label class="fld"><span>Reason</span><input data-opf="reason" placeholder="why" autocomplete="off" bind:value={f.reason} aria-invalid={err.reason ? 'true' : undefined}></label>{@render ferr('reason')}</div><p class="more">The current data is snapshotted before anything changes.</p>
  {:else if op[0] === 'break-glass'}<div class="form"><label class="fld"><span>For</span><select data-opf="dur" bind:value={f.dur}><option>15 min</option><option>1 hour</option><option>4 hours</option></select></label><label class="fld"><span>Reason</span><input data-opf="reason" placeholder="the incident and why Pacto operations are not enough" autocomplete="off" bind:value={f.reason} aria-invalid={err.reason ? 'true' : undefined}></label>{@render ferr('reason')}</div><p class="more">Needs breakGlass.enabled in <a href="#/settings#breakglass">Settings</a>; open grants are listed there.</p>{/if}
  {#if plan}<dl class="kv"><dt>predicted</dt><dd>{plan.predicted || 'unknown'}</dd>{#if plan.question}<dt>a person decides</dt><dd>{plan.question}</dd>{/if}{#each plan.verdicts ?? [] as v, i (i)}<dt>{v.gate} gate</dt><dd>{v.result}{v.message ? ': ' + v.message : ''}</dd>{/each}{#each plan.next ?? [] as n, i (i)}<dt>{i ? '' : 'next'}</dt><dd>{n}</dd>{/each}</dl>{/if}
  {#if fail}<p class="callout warn" role="alert">{fail}</p>{/if}
  <details class="md"><summary>Code</summary><pre class="code">{op[0] === 'break-glass' ? `${cmdOf(op)}\n# for ${f.dur}: ${f.reason || '<why>'}` : cmdOf(op)}</pre></details>
  <div class="actions">{#if runs(op)}{#if plan?.intentDigest}<button type="button" class="btn primary" disabled={busy} onclick={() => op && doPropose(op)}>{prod ? 'Request approval' : 'Confirm'}</button>{:else}<button type="button" class="btn primary" disabled={busy || !stage} title={stage ? undefined : `No Stage of ${svc} in ${at}`} onclick={() => op && doPlan(op)}>Plan {ACT[op[0]].toLowerCase()}</button>{/if}{:else if op[3]}<a class="btn primary" href="#/delivery/stages" data-dclose="1">Open the Stages</a>{:else if op[0] === 'break-glass'}<button type="button" class="btn primary" onclick={() => op && copyBg(op)}>Copy the command</button>{/if}<AgentPrompt spec={spec(op)} /><button type="button" class="btn" data-dclose="1">Cancel</button></div>
{/if}{/snippet}

<section class="card ops" aria-labelledby="ops-h-{env}"><h3 class="h4" id="ops-h-{env}">Operations <span class="more">{svc} in {env}</span></h3><p class="more">Pause, Resume and Restore are planned, show their verdicts, follow the Stage's gates and land in its signed record. Agents may prepare; a person decides where the Stage asks for one. No shell, no exec.</p>
  <div class="actions">{#each DAY2 as o (o[0])}<button type="button" class="btn sm" data-op="{o[0]}|{svc}|{env}" onclick={() => open(o)}>{o[1]}</button>{/each}<AgentPrompt spec={spec(DAY2[3])} /></div></section>
