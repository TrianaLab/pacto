<script module lang="ts">
  // The mockup's DAY2 operations, in its order. type is the delivery operation Pacto plans and proposes for it on the
  // service's Stage (pkg/delivery day-2 types).
  export const DAY2: [id: string, label: string, what: string, type: string][] = [
    ['restart', 'Restart', 'rolls the pods one at a time; no config changes', 'delivery.pacto.trianalab.io/restart'],
    ['scale-override', 'Scale', 'a temporary replica override that reverts on its own', 'delivery.pacto.trianalab.io/scale-override'],
    ['rotate-secret', 'Rotate secret', 'a new value through the secrets store; consumers can restart', 'delivery.pacto.trianalab.io/rotate-secret'],
    ['pause', 'Pause delivery', 'promotions into this environment wait', 'delivery.pacto.trianalab.io/freeze'],
    ['resume', 'Resume delivery', 'promotions continue', 'delivery.pacto.trianalab.io/unfreeze'],
    ['rollback', 'Roll back', 'back to the version that ran before', 'delivery.pacto.trianalab.io/rollback'],
    ['restore', 'Restore', 'brings the data back from a snapshot; the current data becomes a snapshot first', 'delivery.pacto.trianalab.io/restore'],
    ['break-glass', 'Break-glass', "time-boxed elevated access with a reason, a person's approval and auto-revoke", 'delivery.pacto.trianalab.io/break-glass'],
  ];
  export const opCmd = (type: string, stage = '<stage>', extra = '') => `pacto delivery propose --stage ${stage} --type ${type}${extra} --reason "<why>"`;
  // the replica bounds the promoter admits a scale-override within (delivery.AdmitDay2): the contract declares no scaling
  // range, so these are what it allows; the namespace's ResourceQuota narrows the top (delivery.NamespaceQuota)
  export const REPLICAS = [0, 1000] as const;
  export type Quota = { name: string; namespace: string; pods: number; used: number; running?: number };
  export const room = (q: Quota) => Math.max(0, q.pods - q.used);
  // the most replicas the workload can run in the quota: what it runs plus the room left, else the quota's pod limit
  export const maxReplicas = (q: Quota | null | undefined) => (q ? Math.min(Math.max(q.running != null ? q.running + room(q) : q.pods, 0), REPLICAS[1]) : REPLICAS[1]);
  // the break-glass windows of the mockup, in minutes (a break-glass asks for minutes, at most the installation's window)
  export const BG_MIN: Record<string, number> = { '15 min': 15, '1 hour': 60, '4 hours': 240 };
  const HOURS: Record<string, number> = { '1h': 1, '4h': 4, '24h': 24 };
  const KIND: Record<string, string> = { VolumeSnapshot: 'VolumeSnapshot', 'Backup.velero.io': 'Velero backup', 'Backup.postgresql.cnpg.io': 'CNPG backup' };
  // the mockup's "today 06:00 (VolumeSnapshot invoices-data-0600)": the day relative to now, the time and what it is
  export const backupLabel = (b: { name: string; kind: string; taken?: string }, now = new Date()) => {
    const t = b.taken ? new Date(b.taken) : null;
    const days = t ? Math.round((new Date(now).setHours(0, 0, 0, 0) - new Date(t).setHours(0, 0, 0, 0)) / 864e5) : -1;
    const when = !t ? '' : `${days === 0 ? 'today' : days === 1 ? 'yesterday' : `${days} days ago`} ${String(t.getHours()).padStart(2, '0')}:${String(t.getMinutes()).padStart(2, '0')} `;
    return `${when}(${KIND[b.kind] ?? b.kind} ${b.name})`;
  };
  export const expiresAt = (e: string, now = Date.now()) => new Date(now + (HOURS[e] ?? 4) * 36e5).toISOString().replace(/\.\d{3}Z$/, 'Z');
</script>

<script lang="ts">
  // The mockup's opsGroup and opDialog: the governed day-2 operations of a service in one environment, with the mockup's
  // fields (replicas, revert time, snapshot, point in time, duration, reason). Pause, Resume and Restore are delivery
  // operations: the dialog asks the server for the plan on the service's Stage (delivery-plan), shows its verdicts, and
  // proposes it as you (delivery-propose) with the plan's intent digest; the operation policy and the Stage's approvals
  // decide. Roll back undoes one change, so it opens from that change. No shell, no exec.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Term from '../../kit/Term.svelte';
  import { openDialog, closeDialog, toast } from '../../ui.svelte.ts';
  import { frame } from '../../data/frame.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { plural } from '../../kit/kit.ts';
  import { cached, forget } from '../../data/core.ts';
  import { api, ApiError, isServiceDetail, type DeliveryPlan } from '../../../lib/api.ts';
  import { resolve, detail } from '../../data/api/entity.ts';
  // claims: the offerings the service's claims request (the mockup's offUse), for the day-2 facts line
  let { svc, env = 'production', consumers: given, claims = [] }: { svc: string; env?: string; consumers?: number; claims?: string[] } = $props();
  // a page that has not read the service (Delivery's environment card) reads its consumers here, as the service page does
  let read = $state<number | undefined>(undefined);
  $effect(() => { if (given != null) return; const s = svc; read = undefined; resolve('service', s).then((r) => (r && !('candidates' in r) ? detail('service', r.key) : null)).then((d) => { if (s === svc && d && isServiceDetail(d)) read = d.service.dependents?.total; }, () => {}); });
  const consumers = $derived(given ?? read);

  type Op = (typeof DAY2)[number];
  let op = $state<Op | null>(null);
  let stage = $state<{ namespace: string; stage: string } | null>(null);
  let looked = $state(false);
  // Roll back undoes the change the Stage runs: the Stage's undo offer names it (the board names it for one service)
  let undo = $state<{ op: string; ok: boolean; why: string } | null>(null);
  // the service's Stages in other environments, to pick from when it has none in env; at is the environment the dialog acts in
  let others = $state<{ namespace: string; stage: string; environment: string }[]>([]);
  let tiers = $state<Record<string, string>>({});
  let at = $state('');
  // the pod quota of the Stage's namespace (the board's read with the service), or why it could not be read
  let quota = $state<Quota | null>(null);
  let quotaWhy = $state('');
  // the backups a restore here can name (the board's read with the service), newest first, or why they could not be listed
  type Backup = { name: string; kind: string; taken?: string };
  let backups = $state<Backup[]>([]);
  let backupsWhy = $state('');
  let plan = $state<DeliveryPlan | null>(null);
  let busy = $state(false);
  let err = $state<Record<string, string>>({});
  let fail = $state('');
  const F0 = () => ({ replicas: '', expires: '4h', reason: '', restart: true, from: 'snapshot', snap: '', pitr: '', dur: '1 hour', config: '', claim: '', key: '', role: 'view' });
  let f = $state(F0());
  // production, or the Stage's environment whose tier the server infers from its name as prod
  const prod = $derived((at || env) === 'production' || tiers[at || env] === 'prod');
  const runs = (o: Op) => o[0] !== 'rollback' || !!undo?.ok;
  // the installation level (the mockup's LEVEL): observe shows the command and the prompt and runs nothing
  const level = $derived(frame.level || 'govern');
  // the mockup's PITR: only a postgresql claim keeps a point-in-time window
  const pt = $derived(claims.includes('postgresql'));
  const hi = $derived(maxReplicas(quota));

  // what happens to the consumers, named by how many the graph lists (D-08.2); with no count read, "its consumers"
  const cons = $derived(consumers == null ? 'its consumers' : plural(consumers, 'consumer'));
  const one = $derived(consumers === 1);
  const impact = (o: Op) => ({
    restart: `${svc} restarts pod by pod in ${at || env}; ${cons} ${one ? 'keeps' : 'keep'} being served.`,
    'scale-override': `${svc} runs ${f.replicas || 'more'} replicas in ${at || env} until the override reverts after ${f.expires}, then what the contract declares; ${cons} ${one ? 'keeps' : 'keep'} being served throughout.`,
    'rotate-secret': `the secrets store writes a new value${f.restart ? `; ${cons} ${one ? 'restarts' : 'restart'} to read it` : ''}.`,
    pause: `Promotions into ${at || env} wait; what runs keeps running.`,
    resume: `Promotions into ${at || env} continue from where they waited.`,
    rollback: `${svc} goes back to the previous digest in ${at || env}; the record cites both digests.`,
    restore: `${svc} reads the restored data in ${at || env}; ${cons} ${one ? 'sees' : 'see'} the older data; writes since then stay in the snapshot taken before the restore.`,
    'break-glass': `One identity gets elevated access to ${svc}'s namespace in ${at || env} until the window ends; ${cons} ${one ? 'keeps' : 'keep'} being served unless that identity changes ${svc}; every call is recorded.`,
  } as Record<string, string>)[o[0]];
  const extra = (o: Op) => ({
    restore: ` --configuration ${f.config || '<configuration>'}${f.from === 'pitr' ? ` --point-in-time ${f.pitr ? new Date(f.pitr).toISOString() : '<time>'}` : f.snap ? ` --snapshot ${f.snap}` : ''}`,
    'scale-override': ` --replicas ${f.replicas || '<replicas>'} --expires-at ${expiresAt(f.expires)}`,
    'rotate-secret': ` --claim ${f.claim || '<claim>'} --key ${f.key || '<key>'}`,
    'break-glass': ` -n ${stage?.namespace || '<namespace>'} --role ${f.role} --minutes ${BG_MIN[f.dur] ?? 60}`,
    rollback: ` --undoes ${undo?.op.split('/').pop() || '<operation>'}`,
  } as Record<string, string>)[o[0]] ?? '';
  const cmdOf = (o: Op) => opCmd(o[3], stage?.stage, extra(o));
  // who may run it, from the type's approval floor (delivery day2Floor and break-glass's)
  const policy = (o: Op) => o[0] === 'break-glass' ? 'operation policy: a person asks; always a person other than the requester approves' : o[0] === 'resume' ? 'operation policy: only a person resumes; agents may prepare' : `operation policy: agents may prepare; a person other than the agent approves${prod ? ', and production waits for an approval where the Stage asks for one' : ''}`;
  const spec = (o: Op) => promptOf({
    kind: 'operation', name: `${o[0]} ${svc} in ${env}`, goal: `${o[1]} ${svc} in ${env} through Pacto`, ev: [`delivery operation ${o[3]}`, policy(o)], codes: [],
    cmd: cmdOf(o), mcp: 'pacto_delivery_operation_plan',
    steps: o[0] === 'rollback' ? ['Find the change to undo with pacto_delivery_environments.', 'Plan its rollback with pacto_delivery_operation_plan (undoes: the operation name) and read its verdicts.', 'Propose it with pacto_delivery_operation_propose; report the operation record.'] : ['Plan the operation with pacto_delivery_operation_plan and read its verdicts; never use kubectl.', 'Propose it with pacto_delivery_operation_propose; a person decides when the operation policy asks for one.', 'Report the operation record.'],
  });

  // the service's Stage in this environment, from the delivery read; none means the dashboard cannot plan here
  const readEnvs = () => cached(`dlv:env:${svc}`, () => api.deliveryEnvironments({ service: svc })).catch(() => null);
  // env itself, else the one Stage it has, else (asked for production) its Stage in the prod tier; several left to choose from
  const pick = (e: Awaited<ReturnType<typeof readEnvs>>) => {
    const mine = (e?.environments ?? []).filter((x) => x.service === svc), t = e?.environmentTiers ?? {};
    return { mine, t, r: mine.find((x) => x.environment === env) ?? (mine.length === 1 ? mine[0] : env === 'production' ? mine.find((x) => t[x.environment] === 'prod') : undefined) };
  };
  // the panel's facts line names the namespace quota as the dialog does (the mockup's opsFacts)
  let facts = $state<{ quota: Quota | null; ns: string; why: string } | null | undefined>(undefined);
  $effect(() => { const s = svc, en = env; facts = undefined; void readEnvs().then((e) => { if (s !== svc || en !== env) return; const { r } = pick(e); facts = r ? { quota: r.quota ?? null, ns: r.namespace, why: r.quotaUnread ?? '' } : null; }); });
  async function findStage() {
    const e = await readEnvs();
    const { mine, t, r } = pick(e);
    tiers = t;
    stage = r ? { namespace: r.namespace, stage: r.stage } : null;
    if (r) at = r.environment;
    quota = r?.quota ?? null; quotaWhy = r?.quotaUnread ?? '';
    backups = r?.backups ?? []; backupsWhy = r?.backupsUnread ?? '';
    if (!f.snap && backups[0]) f.snap = backups[0].name;
    const u = r?.offers?.find((x) => x.action === 'undo');
    undo = u ? { op: u.operation ?? '', ok: u.available && !!u.operation, why: u.reason } : null;
    others = r ? [] : mine.map((x) => ({ namespace: x.namespace, stage: x.stage, environment: x.environment }));
    looked = true;
  }
  const open = (o: Op) => {
    op = o; plan = null; err = {}; fail = ''; looked = false; stage = null; others = []; at = env; undo = null; quota = null; quotaWhy = ''; backups = []; backupsWhy = '';
    f = F0();
    openDialog({ kind: 'custom', label: `${o[1]} ${svc}`, body: dlg });
    void findStage();
  };

  // the mockup's field checks, before anything is asked of the server
  function check(o: Op): boolean {
    const e: Record<string, string> = {};
    if (o[0] === 'scale-override' && (f.replicas === '' || +f.replicas < REPLICAS[0] || +f.replicas > hi)) e.replicas = `Replicas go from ${REPLICAS[0]} to ${hi}: the contract range and the namespace quota.`;
    if (o[0] === 'rotate-secret' && !f.claim.trim()) e.claim = 'Name the secrets-store claim that keeps the secret.';
    if (o[0] === 'rotate-secret' && !f.key.trim()) e.key = 'Name the key to rotate.';
    if (!stage) e.stage = others.length ? `Pick one of the Stages of ${svc}: Pacto plans the operation on one.` : `Pacto plans the operation on a Stage, and it sees none of ${svc}.`;
    if (o[0] === 'restore' && f.from === 'pitr' && (!f.pitr || new Date(f.pitr) > new Date())) e.pitr = 'Pick a moment in the past, inside the retention window.';
    if (o[0] === 'restore' && !f.config) e.config = 'Name the configuration whose offering keeps the backup.';
    if ((o[0] === 'scale-override' || o[0] === 'break-glass') && !f.reason.trim()) e.reason = 'A temporary override needs a reason.';
    err = e;
    return !Object.keys(e).length;
  }
  const params = (o: Op) => ({
    'scale-override': { replicas: +f.replicas, expiresAt: expiresAt(f.expires) },
    'rotate-secret': { claim: f.claim.trim(), key: f.key.trim() },
    'break-glass': { namespace: stage!.namespace, role: f.role, minutes: BG_MIN[f.dur] ?? 60 },
  } as Record<string, object>)[o[0]];
  const req = (o: Op) => ({
    namespace: stage!.namespace, stage: stage!.stage, type: o[3], reason: f.reason.trim() || undefined,
    ...(o[0] === 'restore' ? { restore: { configuration: f.config, ...(f.from === 'pitr' ? { pointInTime: new Date(f.pitr).toISOString() } : f.snap ? { snapshot: f.snap } : {}) } } : {}),
    ...(params(o) ? { params: params(o) } : {}),
  });
  const why = (e: unknown) => (e instanceof ApiError ? e.message : (e as Error)?.message || 'Pacto did not answer');
  // The mockup's one confirm: Pacto plans the operation (a rollback is the undo the Stage offers for the change it runs),
  // and proposes it with the plan's intent digest unless the plan refuses it; a refused plan stays in the dialog with its
  // verdicts. The operation policy and the Stage's approvals decide what happens next.
  async function go(o: Op) {
    if (busy) return;
    if (o[0] === 'rollback') { err = stage ? {} : { stage: `Pacto plans a rollback on a Stage, and it sees none of ${svc}.` }; if (!stage) return; }
    else if (!check(o)) return;
    busy = true; fail = '';
    try {
      let body: Record<string, unknown>;
      if (o[0] === 'rollback') {
        if (!undo?.ok) throw new Error(undo?.why || `The Stage ${stage!.stage} runs no change Pacto can roll back: nothing to undo.`);
        const [ns, name] = undo.op.includes('/') ? undo.op.split('/') : [stage!.namespace, undo.op];
        const u = await api.deliveryUndo(ns, name, stage!.stage);
        if (!u.plan) throw new Error(u.note || 'There is nothing to undo: the Stage no longer runs this change.');
        plan = u.plan as DeliveryPlan;
        body = { namespace: ns, stage: stage!.stage, type: u.plan.type, to: u.plan.to, undoes: name, reason: f.reason.trim() || `undo ${name}` };
      } else { body = req(o); plan = await api.deliveryPlan(body as never); }
      // a refused plan stays in the dialog with its verdicts, and the toast names the refusal (the delivery line's fix)
      if (plan.predicted === 'Rejected') { toast(`Rejected: ${plan.conflicts?.join('; ') || (plan.verdicts ?? []).filter((v) => v.result === 'Fail').map((v) => v.message).join('; ') || 'the plan refuses it; its verdicts are listed in the dialog'}`, 6000); return; }
      if (!plan.intentDigest) return;
      const r = await api.deliveryPropose({ ...body, intentDigest: plan.intentDigest } as never);
      forget(); closeDialog();
      // what the operation became: held for a person's approval, or admitted and running (the promoter's phase)
      const ph = r.operation?.status?.phase;
      toast(`${o[1]} of ${svc} in ${at} ${ph === 'Held' ? 'waits for an approval' : ph === 'Concluded' || ph === 'Running' || ph === 'Verifying' ? 'confirmed' : 'requested'} on Stage ${stage!.stage} · recorded in its signed record`);
    } catch (e) { fail = why(e); } finally { busy = false; }
  }
</script>

{#snippet ferr(k: string)}{#if err[k]}<p class="ferr"><b>{k === 'pitr' || (k === 'replicas' && f.replicas !== '') ? 'ParameterOutOfRange' : 'ParameterRequired'}</b> {err[k]}</p>{/if}{/snippet}
{#snippet dlg()}{#if op}
  <h2 tabindex="-1">{op[1]} <span class="more">{svc} in {at}</span></h2><p>{op[2]}.</p>
  <dl class="kv"><dt>impact</dt><dd>{impact(op)}</dd><dt>who may run it</dt><dd>{policy(op)}</dd><dt>level</dt><dd>{level}: {level === 'observe' ? 'Pacto shows the command and the prompt; it does not run' : runs(op) ? op[0] === 'rollback' ? 'Pacto plans the undo of the change the Stage runs now and proposes it as you' : `Pacto plans it as the delivery operation ${op[3]} on the Stage and proposes it as you` : undo ? `no rollback here: ${undo.why}` : looked ? 'it undoes the change the Stage runs, and Pacto read no change to undo here' : 'reading…'}</dd>
    {#if runs(op)}<dt>Stage</dt><dd>{#if stage}<span class="mono">{stage.namespace}/{stage.stage}</span>{:else if looked && others.length}<label>Pacto sees no Stage of {svc} in {env}; pick one of its Stages <select data-opf="stage" onchange={(e) => { const r = others[+e.currentTarget.value]; if (r) { stage = { namespace: r.namespace, stage: r.stage }; at = r.environment; plan = null; delete err.stage; } }}><option value="" selected>choose a Stage</option>{#each others as r, i (r.namespace + '/' + r.stage)}<option value={i}>{r.environment}: {r.namespace}/{r.stage}</option>{/each}</select></label>{:else if looked}Pacto sees no Stage of {svc} in {env}: unknown, not absent. Nothing can be planned here.{:else}reading…{/if}{@render ferr('stage')}</dd>{/if}
    <dt>recorded</dt><dd>the signed operation record of the Stage, in the Audit log</dd></dl>
  {#if op[0] === 'scale-override'}<div class="form"><label class="fld"><span>Replicas</span><input type="number" min={REPLICAS[0]} max={hi} data-opf="replicas" bind:value={f.replicas} aria-invalid={err.replicas ? 'true' : undefined}><small>From {REPLICAS[0]} to {hi}: the contract allows {REPLICAS[0]} to {REPLICAS[1]}; {#if quota}ResourceQuota {quota.name} leaves room for {plural(room(quota), 'more pod')}{#if quota.running != null} ({quota.running} run now){/if}{:else if quotaWhy}Pacto cannot read the ResourceQuota of {stage?.namespace}: {quotaWhy}{:else if looked && stage}no ResourceQuota bounds pods in {stage.namespace}{:else if looked}Pacto reads the namespace quota on a Stage of {svc}, and sees none here{:else}reading the namespace quota…{/if}. The contract declares no scaling range, so the promoter's bounds apply</small></label>{@render ferr('replicas')}<label class="fld"><span>Reverts after</span><select data-opf="expires" bind:value={f.expires}><option>1h</option><option>4h</option><option>24h</option></select><small>mandatory: the override reverts after {f.expires}</small></label><label class="fld"><span>Reason</span><input data-opf="reason" placeholder="why" autocomplete="off" bind:value={f.reason} aria-invalid={err.reason ? 'true' : undefined}></label>{@render ferr('reason')}</div>
  {:else if op[0] === 'rotate-secret'}<div class="form"><label class="fld"><span>Claim</span><input data-opf="claim" placeholder="the secrets-store claim" autocomplete="off" bind:value={f.claim} aria-invalid={err.claim ? 'true' : undefined}></label>{@render ferr('claim')}<label class="fld"><span>Key</span><input data-opf="key" placeholder="the key to rotate; never a value" autocomplete="off" bind:value={f.key} aria-invalid={err.key ? 'true' : undefined}></label>{@render ferr('key')}</div><label class="chk"><input type="checkbox" data-opf="restart" bind:checked={f.restart}> Restart the {consumers != null ? plural(consumers, 'consumer') : 'consumers'} that read it after the rotation</label>
  {:else if op[0] === 'restore'}<fieldset class="fld"><legend>Restore from</legend><label class="chk"><input type="radio" name="rsfrom" data-opf="from" value="snapshot" bind:group={f.from}> A snapshot</label><label class="chk"><input type="radio" name="rsfrom" data-opf="from" value="pitr" bind:group={f.from} disabled={!pt}> A point in time <span class="more">{pt ? 'the postgresql claim keeps a continuous log' : 'no claim of this service supports it'}</span></label></fieldset><div class="form"><label class="fld"><span>Configuration</span><input data-opf="config" placeholder="the configuration that keeps the backup" autocomplete="off" bind:value={f.config} aria-invalid={err.config ? 'true' : undefined}><small>Its offering keeps the backup (backup or postgresql)</small></label>{@render ferr('config')}<label class="fld"><span>Snapshot</span><select data-opf="snap" bind:value={f.snap}>{#each backups as b (b.kind + '/' + b.name)}<option value={b.name}>{backupLabel(b)}</option>{:else}<option value="">the newest backup</option>{/each}</select>{#if !backups.length}<small>{backupsWhy ? `Pacto cannot list the backups of ${stage?.namespace}: ${backupsWhy}; the restore takes the newest` : looked ? `Pacto lists no backup in ${stage?.namespace ?? 'the namespace'}; the restore takes the newest the offering keeps` : 'reading the backups…'}</small>{/if}</label><label class="fld"><span>Point in time</span><input type="datetime-local" data-opf="pitr" bind:value={f.pitr} disabled={!pt || f.from !== 'pitr'} aria-invalid={err.pitr ? 'true' : undefined}><small>{pt ? "The offering's retention window bounds it; the restore gate refuses a moment outside it" : 'Not available: no claim of this service keeps a point-in-time window'}</small></label>{@render ferr('pitr')}</div><p class="more">The current data is snapshotted before anything changes.</p>
  {:else if op[0] === 'break-glass'}<div class="form"><label class="fld"><span>For</span><select data-opf="dur" bind:value={f.dur}><option>15 min</option><option>1 hour</option><option>4 hours</option></select></label><label class="fld"><span>Reason</span><input data-opf="reason" placeholder="the incident and why Pacto operations are not enough" autocomplete="off" bind:value={f.reason} aria-invalid={err.reason ? 'true' : undefined}></label>{@render ferr('reason')}</div><p class="more">Needs breakGlass.enabled in <a href="#/settings#breakglass">Settings</a>; open grants are listed there.</p>{/if}
  {#if plan}<dl class="kv"><dt>predicted</dt><dd>{plan.predicted || 'unknown'}</dd>{#if plan.question}<dt>a person decides</dt><dd>{plan.question}</dd>{/if}{#each plan.conflicts ?? [] as c, i (i)}<dt>{i ? '' : 'refused'}</dt><dd>{c}</dd>{/each}{#each plan.verdicts ?? [] as v, i (i)}<dt>{v.gate} gate</dt><dd>{v.result}{v.message ? ': ' + v.message : ''}</dd>{/each}{#each plan.next ?? [] as n, i (i)}<dt>{i ? '' : 'next'}</dt><dd>{n}</dd>{/each}</dl>{/if}
  {#if fail}<p class="callout warn" role="alert">{fail}</p>{/if}
  <details class="md"><summary>Code</summary><pre class="code">{cmdOf(op)}</pre></details>
  <div class="actions">{#if level !== 'observe'}{#if runs(op)}<button type="button" class="btn primary" disabled={busy} onclick={() => op && go(op)}>{prod ? 'Request approval' : 'Confirm'}</button>{:else}<a class="btn primary" href="#/delivery/stages" data-dclose="1">Open the Stages</a>{/if}{/if}<AgentPrompt spec={spec(op)} /><button type="button" class="btn" data-dclose="1">Cancel</button></div>
{/if}{/snippet}

<section class="card ops" aria-labelledby="ops-h-{env}"><h3 class="h4" id="ops-h-{env}">Operations <span class="more">{svc} in {env} · level {level}</span></h3><p class="more">Every operation is planned, shows its impact, follows the operation policy and lands in the Audit log. Agents may prepare; {env === 'production' ? 'production waits for an approval where the Stage asks for one' : 'a person confirms'}. No shell, no exec.</p>
  <p class="more ops-facts">Contract scaling {REPLICAS[0]} to {REPLICAS[1]} replicas (it declares no range){#if facts?.quota?.running != null}, {facts.quota.running} now{/if} · {#if facts?.quota}ResourceQuota {facts.quota.name}: pods {facts.quota.used} of {facts.quota.pods} used, room for {room(facts.quota)} more{:else if facts?.why}Pacto cannot read the ResourceQuota of {facts.ns}{:else if facts}no ResourceQuota bounds pods in {facts.ns}{:else if facts === undefined}reading the namespace quota…{:else}no Stage of {svc} in {env} names a namespace quota{/if} · {#if claims.includes('postgresql')}postgresql <Term k="claim" text="claim" />: the point-in-time window is the offering's backup retention, which Pacto does not read yet{:else}no <Term k="claim" text="claim" /> supports point-in-time recovery{/if}</p>
  <div class="actions">{#each DAY2 as o (o[0])}<button type="button" class="btn sm" data-op="{o[0]}|{svc}|{env}" onclick={() => open(o)}>{o[1]}</button>{/each}<AgentPrompt spec={spec(DAY2[3])} /></div></section>
