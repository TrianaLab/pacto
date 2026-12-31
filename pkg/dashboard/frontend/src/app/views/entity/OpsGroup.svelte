<script module lang="ts">
  import { afterPress } from '../../../lib/afterPress.ts';
  import { send, opHeld } from '../../data/write.ts';
  // The Stage operation list lives in data/api/ops.ts (V13, RC11): every surface that offers a day-2 operation reads it
  import { DAY2, ON_BOX, stageOps, opApplies, type StageState } from '../../data/delivery.ts';
  import { validation, form, required, type Rule } from '../../kit/validation.ts';
  import { FieldCheck, type FieldRefusal } from '../../kit/fieldCheck.svelte.ts';
  export { DAY2, ON_BOX };
  // the event an operation this group wrote sends, with its record's name and type: the page that showed it follows it
  export const OP_WRITTEN = 'pacto:op-written';
  export const opCmd = (type: string, stage = '<stage>', extra = '') => `pacto delivery propose --stage ${stage} --type ${type}${extra} --reason "<why>"`;
  // a refused delivery plan's conflicts and failed gates at the dialog's fields (data/stageOps.ts conflictsAt)
  import { conflictsAt, looseConflicts } from '../../data/stageOps.ts';
  import { prodEnv } from '../../data/states.ts';
  export { conflictsAt, looseConflicts };
  // the break-glass windows, in minutes (a break-glass asks for minutes, at most the installation's window)
  export const BG_MIN: Record<string, number> = { '15 min': 15, '1 hour': 60, '4 hours': 240 };
  // the "today 06:00 (volume snapshot <service>-data-0600)": the day relative to now, the time and what it is, in words (backupKind)
  // cold test 17 M5: a backup reads as when it was taken and where, its kind; its full name is the option's title (hover),
  // so a long name never cuts the choice off. env: the environment it was taken in ('' unknown)
  export const backupLabel = (b: { name: string; kind: string; taken?: string }, now = new Date(), env = '') => {
    const t = b.taken ? new Date(b.taken) : null;
    const days = t ? Math.round((new Date(now).setHours(0, 0, 0, 0) - new Date(t).setHours(0, 0, 0, 0)) / 864e5) : -1;
    // R5-32 (RC34): the absolute time through the one 24 h formatter, as the runs list writes it, with how long ago beside it
    const when = !t ? '' : `${localStamp(b.taken)}, ${days === 0 ? "today" : days === 1 ? "yesterday" : `${days} days ago`}`;
    return [when, env ? `in ${env}` : '', `(${backupKind(b.kind)})`].filter(Boolean).join(' ') || b.name;
  };
  import { backupKind, runOk } from '../../data/delivery.ts';
  import { localStamp, tzLabel } from '../../kit/kit.ts';
  const HOURS: Record<string, number> = { '1h': 1, '4h': 4, '24h': 24 };
  export const expiresAt = (e: string, now = Date.now()) => new Date(now + (HOURS[e] ?? 4) * 36e5).toISOString().replace(/\.\d{3}Z$/, 'Z');
</script>

<script lang="ts">
  import { wordOf } from '../../data/states.ts';
  import { figAttrs } from '../../data/figures.ts';
  import Act from '../../kit/Act.svelte';
  import { possessive } from '../../kit/words.ts';
  import { durText } from '../../kit/kit.ts';
  import { envName } from '../../data/envName.svelte.ts';
  import { whyText } from '../../data/errors.ts';
  import { readEnvironments, readSteps, stepOfStage, stepKey, stageStateOf, breakGlassOff } from '../../data/delivery.ts';
  // opsGroup and opDialog: the governed day-2 operations of a service in one environment, with its
  // fields (replicas, revert time, snapshot, point in time, duration, reason). Pause, Resume and Restore are delivery
  // operations: the dialog asks the server for the plan on the service's Stage (delivery-plan), shows its verdicts, and
  // proposes it as you (delivery-propose) with the plan's intent digest; the operation policy and the Stage's approvals
  // decide. Roll back undoes one change, so it opens from that change. A proposal waits out the acting kit's undo window
  // (kit/acting.ts windowed) before it is written, as every decision does. No shell, no exec.
  import { untrack } from 'svelte';
  import { flowSteps } from '../../data/changeFlow.ts';
  import { opPhaseSaid, opRunning, followOp } from '../../data/flows/outcome.ts';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Term from '../../kit/Term.svelte';
  import { openDialog, closeDialog, toast, ui } from '../../ui.svelte.ts';
  import { toastAct, windowed, objRef, when } from '../../kit/acting.ts';
  import { frame } from '../../data/frame.svelte.ts';
  import { teamHref } from '../../data/shell/identity.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { plural, withQ, decisionHref, andList } from '../../kit/kit.ts';
  import { REV_UNNAMED } from '../../kit/human.ts';
  import { objectAuditHref } from '../../data/ax/events.ts';
  import { refreshAttention } from '../../data/attention.svelte.ts';
  import { cached, forget } from '../../data/core.ts';
  import { readOnce, isServiceDetail, type DeliveryPlan, type Day2Facts } from '../../data/delivery.ts';
  import { resolve, detail } from '../../data/delivery.ts';
  import { canAct, teamsSaid, type May } from '../../data/facts.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { live } from '../../../lib/live.svelte.ts';
  import { readCaller } from '../../data/delivery.ts';
  import { approvalLine, teamsOf, approversOf } from '../../data/approvalRule.ts';
  import Approvers from '../../kit/Approvers.svelte';
  import { restoreChoices, restoreRuns, recoveryOf, pitDefault, restoreImpact, bucketHref, opBlocked, NO_PIT, type Recovery, type Backups } from '../../data/delivery.ts';
  import { opCheckLine } from '../../data/opCheck.ts';
  import { toneGlyph } from '../../kit/kit.ts';
  import Fold from '../../kit/Fold.svelte';
  import WhoCan from '../../kit/WhoCan.svelte';
  // claims: the offerings the service's claims request, for the day-2 facts line; ns: a namespace it
  // runs in, read alone (its backups and point-in-time window) when no Stage delivers the service
  // frozen: whether the Stage is frozen, so Freeze and Unfreeze are never both offered (Freeze when it is not, Unfreeze when it
  // is); bgMore: the page's More holds Emergency access (?op=break-glass), so the row does not (the Stage page)
  // box: a data box's page (#452 Lane M item 9) holds only that box's Restore and Back up now (backup: the backup
  // configuration attached to it), so no Operations section draws and a restore lists the backups the box's runs name
  // owner: the team that operates the service; who may not change what it owns reads one view-only sentence and no button
  let { svc, env = 'production', claims = [], ns = '', frozen = null, bgMore = false, box = '', backup = '', owner: ownerProp = '' }: { svc: string; env?: string; claims?: string[]; ns?: string; frozen?: boolean | null; bgMore?: boolean; box?: string; backup?: string; owner?: string } = $props();
  // The row renders from the Stage's state (flow audit B5): what the first read of the Stage found, kept apart from the
  // dialog's own re-read so the row never flickers while a dialog is open. null until read: the row claims nothing yet.
  let row = $state<{ stage: boolean; others: number; frozen: boolean | null; paused: boolean; undo: boolean; promote: boolean } | null>(null);
  // its consumers: the served service.callers (pkg/facts), the one figure the service page, the map and the CLI read
  const CF = $derived(fact('service.callers', { object: svc }));
  // the owner is read here too when the page names none, for the words that name the team asked (who may act is the
  // server's, by the object: permOf)
  $effect(() => { if (ownerProp) return; const s = svc; let on = true; resolve('service', s).then((r) => (r && !('candidates' in r) ? detail('service', r.key) : null)).then((d) => { if (on && d && isServiceDetail(d)) owner = d.entity.owner ?? ''; }, () => {}); return () => { on = false; }; });
  const consumers = $derived(CF?.state === 'known' ? CF.total : undefined);

  type Op = (typeof DAY2)[number];
  // the one rule for what the row offers (flow audit B5): only the operation that fits the Stage's state. Freeze when it is
  // not frozen, Unfreeze when it is (neither while that is unknown); Roll back only when the Stage offers an undo; Promote
  // only when it offers a candidate; Restore and Back up now only on a data box's page; Emergency access under the page's
  // More where it has one
  // the one rule is stageOps (data/api/ops.ts), read by the palette and every link into this dialog too (W21 RC11); a
  // service with no Stage here but Stages elsewhere offers the operations a Stage picker can plan (its freeze state unknown)
  const stateOf = (r: NonNullable<typeof row>): StageState => ({ stage: r.stage || r.others > 0, frozen: r.stage ? (frozen ?? r.frozen) : null, paused: r.paused, undo: r.undo, promote: r.promote });
  const shown = (r: NonNullable<typeof row>) => stageOps(stateOf(r), { bgMore });
  let op = $state<Op | null>(null);
  let stage = $state<{ namespace: string; stage: string } | null>(null);
  let looked = $state(false);
  // Roll back undoes the change the Stage runs: the Stage's undo offer names it (the board names it for one service)
  let undo = $state<{ op: string; ok: boolean; why: string } | null>(null);
  // Promote ships the candidate the Stage offers (its digest and version), when it offers one
  let cand = $state<{ to: string; version: string; ok: boolean; why: string } | null>(null);
  // an agent names the person who asked it before it may propose (delivery onBehalfOf)
  let agent = $state(false);
  // who is signed in, so the approvers listed are the others
  let me = $state('');
  let callerRead = $state(false);
  // the service's owner team, read with its consumers: whom a request is asked of until its plan names the teams
  let owner = $state('');
  // the owner the page names, else the one read with the consumers
  const opOwner = $derived(ownerProp || owner);
  // R6-01 (RC02): the one permission per person, object and operation (canAct), decided before any flow opens: the row,
  // a ?op= address, the page's buttons, the dialog's send and its toast all read it; while the owner is unread nothing opens
  // R13-01 (RC85): asked of the object itself (its data box when the group operates one, else the service): the server reads
  // its owner, so the permission never waits on, nor differs by, the owner this page read for its words
  const ref = $derived(box ? objRef('databox', `${svc}/${box}`) : objRef('service', svc));
  const permOf = (id: string): May => canAct(ref, id, svc);
  const sec = $derived(permOf('restart'));
  // RC85: operate, read-only (a refusal: who can and the ask) or reading (what Pacto reads, never read-only meanwhile)
  const ops = $derived(when(sec, { loading: 'reading', allowed: 'operate', refused: 'ro' }));
  const may = $derived(ops === 'operate');
  let opDenied = $state<May | null>(null);
  // the service's Stages in other environments, to pick from when it has none in env; at is the environment the dialog acts in
  let others = $state<{ namespace: string; stage: string; environment: string }[]>([]);
  let tiers = $state<Record<string, string>>({});
  let at = $state('');
  let plan = $state<DeliveryPlan | null>(null);
  let busy = $state(false);
  let fail = $state('');
  // what the Stage reads first (delivery-day2-facts): its replicas, the room its namespace's pod quota leaves and the
  // snapshots a restore can name
  let facts = $state<Day2Facts | null>(null);
  // the most replicas the plan admits here: the operation's bound lowered to the pod quota's room, as the server serves it
  // (delivery-day2-facts max, the bound delivery.ReplicaBound refuses past); unknown until read
  const top = $derived(facts?.max);
  const room = $derived(facts?.pods != null && facts.podsUsed != null ? facts.pods - facts.podsUsed : null);
  const quota = $derived(facts?.quota && room != null ? `ResourceQuota ${facts.quota} leaves room for ${plural(room, 'more pod')}${facts.replicas != null ? ` (${facts.replicas} run now)` : ''}` : facts?.why ? `Pacto could not read the pod quota: ${facts.why}` : facts ? `no ResourceQuota limits pods in ${facts.namespace}` : 'Pacto is reading the pod quota');
  // the box's succeeded backups, newest first, as a restore names them (null: not a box restore, or unread)
  let boxRuns = $state<{ name: string; kind: string; taken?: string; status?: string }[] | null>(null);
  // a data box's page lists that box's own runs only: the namespace's other backups belong to other databases (cold test 3, C3)
  const snaps = $derived(box ? boxRuns ?? [] : boxRuns?.length ? boxRuns : facts?.snapshots ?? []);
  const F0 = () => ({ replicas: '', expires: '4h', reason: '', restart: true, from: 'snapshot', snap: snaps[0]?.name ?? '', pitr: '', tns: '', dur: '1 hour', role: 'view', behalf: '' });
  let f = $state(F0());
  // production, or the Stage's environment whose tier the server infers from its name as prod
  const prod = $derived(prodEnv(at || env, tiers));
  const runs = (o: Op) => (o[0] !== 'rollback' || !!undo?.ok) && (o[0] !== 'promote' || !!cand?.ok);
  // the installation level: observe shows the command and the prompt and runs nothing
  const level = $derived(frame.level || 'govern');
  // the PITR: only a postgresql claim keeps a point-in-time window; its length is the retention policy of the
  // namespace's CloudNativePG cluster (delivery-day2-facts), unknown until read. A restore of one data box
  // (?configuration=) offers what that box's offering says it can restore (GET /api/fleet/backups), as its page does.
  let boxRestore = $state<string[] | null>(null);
  // why Pacto could not read the box's backups ('' read or reading): the Backup list says it instead of reading forever (r5 M5)
  let boxWhy = $state('');
  // the box's recovery record (cold test 11 B3): the moments a restore reaches, read with its runs; the gate judges the same
  let boxRange = $state<Recovery | null>(null);
  // the box as read in the environment the dialog acts in (null: not read): what the one availability check reads
  let boxRead = $state<Backups | null>(null);
  let boxSeq = 0;
  // cold test 12 B1: the one recovery record, read at now: its latest moment is now while the dialog stays open, so now
  // moves on while a restore is being chosen
  let now = $state(new Date());
  $effect(() => { if (op?.[0] !== 'restore') return; const t = setInterval(() => (now = new Date()), 15000); return () => clearInterval(t); });
  const rv = $derived(recoveryOf(boxRange, now));
  const pt = $derived(boxRestore ? rv.kind === 'moments' && !rv.empty : claims.includes('postgresql'));
  // a box's restore offers what its backup inventory and recovery record allow, as the restore gate judges them (cold test 10 B2)
  const choice = $derived(box && !boxWhy ? restoreChoices(box, boxRestore ? boxRuns : null, boxRange, now) : null);
  // the moments the point-in-time field accepts, from the record: the browser's picker refuses the rest too
  const pitMin = $derived(rv.min);
  const pitMax = $derived(rv.max);
  // the typed moment is judged as it is typed, by the rule the restore gate refuses by (cold test 12 B1)
  // a moment the field holds as UTC, '' while it holds none Pacto can read (a half-typed date never throws)
  const isoAt = (v: string) => { const t = Date.parse(v); return Number.isNaN(t) ? '' : new Date(t).toISOString(); };
  const ptDays = $derived(facts?.pointInTimeDays ?? null);
  // R8-35 (RC34): the zone named the one way every page names it
  const tz = tzLabel();
  // a prediction stands for the inputs it was planned with: any change clears it (cold test 3, M9)
  $effect(() => { void [f.from, f.snap, f.pitr, f.tns, f.replicas, f.expires, f.restart, f.dur, f.role, f.behalf]; untrack(() => (plan = null)); });
  // the button keeps the operation's name (cold test 12 C23): who approves it, where the plan asks one, is said above it
  // before anything is sent; break-glass is always a request for approval
  // cold test 13 C11: once the plan says someone else approves, the button says it asks (a restore reads "Ask for restore")
  const actLabel = (o: Op) => (o[0] === 'break-glass' ? 'Send for approval' : asks(o) ? wordOf('provision.ask', o[0], 'Send for approval') : o[1]);
  // cold test 13 C11: a data box's operation names the box first, then its service and environment
  // ("Restore postgresql (payments-webhooks, test)"), never the service as if it were the target
  const titleOf = (o: Op, where = at) => (box ? `${o[1]} ${o[0] === 'backup' ? box : cfgQ(o) || box} (${[svc, envName(where)].filter(Boolean).join(', ')})` : `${o[1]} ${svc}`);
  // cold test 14 M8: what was asked, as a noun the toasts read ("Backup of postgresql", "Restore of postgresql", "Scale of
  // payments"), never "Back up now of payments-webhooks"
  const what = (o: Op) => (box ? `${o[0] === 'backup' ? 'Backup' : o[1]} of ${o[0] === 'backup' ? box : cfgQ(o) || box}` : `${o[1]} of ${svc}`);
  // a refused verdict in full: what Pacto found, then the fix the gate names
  // what happens to the consumers, named by how many the graph lists (D-08.2); with no count read, "its consumers"
  const cons = $derived(consumers == null ? 'its consumers' : factSaid(CF));
  const one = $derived(consumers === 1);
  const impact = (o: Op) => ({
    restart: `${svc} restarts pod by pod in ${at || env}; ${cons} ${one ? 'keeps' : 'keep'} being served.`,
    'scale-override': `${svc} runs ${f.replicas || 'more'} replicas in ${at || env} until the override reverts after ${f.expires}, then what the contract declares; ${cons} ${one ? 'keeps' : 'keep'} being served throughout.`,
    'rotate-secret': `the secrets store writes a new value for every secret of ${svc}${f.restart ? `; ${cons} that read ${one ? 'it restarts' : 'them restart'} to read it` : ''}.`,
    pause: `Promotions of ${svc} into ${at || env} wait; what runs keeps running, and other services in ${at || env} are not frozen.`,
    resume: `Promotions of ${svc} into ${at || env} continue from where they waited.`,
    rollback: `${svc} goes back to ${op?.[0] === 'rollback' && plan?.toVersion ? plan.toVersion : 'the version that ran before'} in ${at || env}; the record cites both versions and their digests.`,
    promote: `${svc} ${cand?.version || 'its candidate'} replaces what runs in ${at || env} once its gates pass; a consumer the change breaks is asked first.`,
    restore: restoreImpact({ box: cfgQ(o), svc, consumers: consumers === 0 ? 'none' : cons, ns: stage?.namespace ?? '', where: at || env, tns: f.tns.trim(), snapshot: f.from === 'snapshot' ? f.snap : '', at: f.from === 'pitr' && !fc.of('pitr') ? isoAt(f.pitr) : '', pick: f.from === 'pitr' }),
    backup: `A backup of ${box || 'the database'} is taken now in ${at || env}, outside its schedule; ${svc} and ${cons} keep running as they are.`,
    'break-glass': `One identity gets elevated access to ${possessive(svc)} namespace in ${at || env} until the window ends; ${cons} ${one ? 'keeps' : 'keep'} being served unless that identity changes ${svc}; every call is recorded.`,
  } as Record<string, string>)[o[0]];
  const extra = (o: Op) => ({
    restore: (f.from === 'pitr' ? ` --point-in-time ${isoAt(f.pitr) || '<time>'}` : f.snap ? ` --snapshot ${f.snap}` : '') + (f.tns.trim() ? ` --target-namespace ${f.tns.trim()}` : ''),
    'scale-override': ` --replicas ${f.replicas || '<replicas>'} --expires-at ${expiresAt(f.expires)}`,
    'break-glass': ` -n ${stage?.namespace || '<namespace>'} --role ${f.role} --minutes ${BG_MIN[f.dur] ?? 60}`,
    rollback: ` --undoes ${undo?.op.split('/').pop() || '<operation>'}`,
    promote: ` --to ${cand?.to || '<digest>'}${f.behalf ? ` --on-behalf-of ${f.behalf}` : ''}`,
  } as Record<string, string>)[o[0]] ?? '';
  const cmdOf = (o: Op) => opCmd(o[3], stage?.stage, extra(o));
  // cold test 10 B5: who may run it, from the approval rule itself (data/approvalRule.ts): the plan's floor and the teams
  // it asks once planned; before that an agent's request and an emergency access always wait for a person, and a person's
  // own request runs at once unless its plan asks a person
  // cold test 12 C11: one approval evaluation for every source. Who must approve comes from the newest plan of this
  // dialog for the same Stage and target namespace, kept while an input is changed or a moment is still being typed, so
  // a backup and a point in time read the same approval line and the same button
  let approval = $state<{ key: string; floor?: DeliveryPlan['floor']; question?: string } | null>(null);
  const apKey = $derived(`${op?.[0]}|${stage?.namespace}/${stage?.stage}|${f.tns.trim()}`);
  $effect(() => { if (plan) { const k = untrack(() => apKey); approval = { key: k, floor: plan.floor, question: plan.question }; } });
  const ap = $derived(plan ?? (approval?.key === apKey ? approval : null));
  const teams = $derived(ap ? teamsOf(ap.floor?.owners) : opOwner ? [opOwner] : []);
  // cold test 14 C8: a check only a person can clear (a restore that replaces data) asks a person too, as the toast says
  // R9-05: an agent's request and an emergency access always wait for a person, before and after a plan (a sent one's plan
  // never weakens the approver line to "nobody else approves")
  const asks = (o: Op) => agent || o[0] === 'break-glass' || (ap ? !!(ap.floor?.human || ap.question || plan?.predicted === 'Held') : false);
  // R9-05 (RC02): Emergency access while the setting is off is off for everyone: its send carries why, so it is disabled up front
  let bgOff = $state('');
  $effect(() => { let on = true; void breakGlassOff().then((w) => { if (on) bgOff = w; }); return () => { on = false; }; });
  // why the approval could not be read yet, in words: never "checking" forever (cold test 14 C8)
  let apWhy = $state('');
  // R8-11 (RC02): a request nobody else may approve would wait for ever: the send is off, with the reason beside it, read
  // through the same approval rule the Approvers list draws (approversOf), so the list and the button never disagree
  let approvers = $state<unknown[] | null>(null);
  $effect(() => { const t = teams, m = me; approvers = null; if (!t.length) return; let live = true; void approversOf(t, m).then((p) => { if (live) approvers = p; }, () => {}); return () => { live = false; }; });
  const nobody = (o: Op) => asks(o) && level !== 'observe' && approvers !== null && approvers.length === 0 ? `Pacto reads no one else${teams.length ? ` in ${teamsSaid(teams, ' or ')}` : ''} who can approve it, so it would wait for ever.` : '';
  const policy = (o: Op) => (asks(o) ? approvalLine(teams, { agent }) : ap ? 'nobody else approves; it runs once sent' : apWhy || (level === 'observe' ? 'Pacto shows who approves once it plans the operation' : 'Pacto is reading who must approve'));
  const spec = (o: Op) => promptOf({
    kind: 'operation', name: `${o[0]} ${svc} in ${env}`, goal: `${o[1]} ${svc} in ${env} through Pacto`, ev: [`delivery operation ${o[3]}`, policy(o)], codes: [],
    cmd: cmdOf(o), mcp: 'pacto_delivery_operation_plan',
    steps: o[0] === 'rollback' ? ['Find the change to undo with pacto_delivery_environments.', 'Plan its rollback with pacto_delivery_operation_plan (undoes: the operation name) and read its verdicts.', 'Propose it with pacto_delivery_operation_propose; report the operation record.'] : ['Plan the operation with pacto_delivery_operation_plan and read its verdicts; never use kubectl.', 'Propose it with pacto_delivery_operation_propose; a person decides when the operation policy asks for one.', 'Report the operation record.'],
  });

  // the service's Stage in this environment, from the delivery read; none means the dashboard cannot plan here
  async function findStage() {
    const e = await readEnvironments({ service: svc }).catch(() => null);
    const mine = (e?.environments ?? []).filter((x) => x.service === svc);
    tiers = e?.environmentTiers ?? {};
    // env itself, else the one Stage it has, else (asked for production) its Stage in the prod tier; several left to choose from
    const r = mine.find((x) => x.environment === env) ?? (mine.length === 1 ? mine[0] : prodEnv(env, tiers) ? mine.find((x) => prodEnv(x.environment, tiers)) : undefined);
    stage = r ? { namespace: r.namespace, stage: r.stage } : null;
    if (r) { at = r.environment; void readFacts(r.namespace, r.stage); } else if (ns) void readFacts(ns, '');
    const u = r?.offers?.find((x) => x.action === 'undo');
    const pr = r?.offers?.find((x) => x.action === 'promote');
    cand = r && pr ? { to: r.candidate ?? '', version: r.candidateVersion ?? '', ok: pr.available && !!r.candidate, why: pr.reason } : null;
    undo = u ? { op: u.operation ?? '', ok: u.available && !!u.operation, why: u.reason } : null;
    others = r ? [] : mine.map((x) => ({ namespace: x.namespace, stage: x.stage, environment: x.environment }));
    // the freeze and the pause are the server's step's (stageStateOf): unknown while the steps read has not answered
    const st = r ? stageStateOf(r, stepOfStage(await readSteps(svc).catch(() => null), stepKey(r))) : null;
    row = { stage: !!r, others: others.length, frozen: st?.frozen ?? null, paused: !!st?.paused, undo: !!undo?.ok, promote: !!cand?.ok };
    // who is signed in is read before the dialog plans anything: an agent's request needs the person it acts for first
    void readCaller().then((c) => { agent = c?.class === 'agent'; me = c?.user ?? ''; callerRead = true; });
    looked = true;
  }
  async function readFacts(ns: string, st: string) {
    const x = await readOnce('deliveryDay2Facts', ns, st).catch(() => null);
    if (st ? stage?.namespace !== ns || stage?.stage !== st : !!stage) return;
    facts = x;
    if (snaps.length && !f.snap) f.snap = snaps[0].name;
  }
  // the panel names the replicas, the quota and the snapshots before any dialog opens
  // and again on each live tick (an operation just proposed moves the Stage), unless a dialog is reading it for itself.
  // stageRead: the Stage read in flight: an operation sent before it lands waits for it, never refused as no Stage (CI r7 B1)
  let stageRead: Promise<void> = Promise.resolve();
  $effect(() => { void svc; void env; void live.tick; if (!untrack(() => ui.dialog)) stageRead = findStage(); });
  // ?configuration=<name> names which configuration a restore brings back (the canvas's Restore on a backed-up block)
  const cfgQ = (o = op) => (box ? (o?.[0] === 'backup' ? backup : box) : new URLSearchParams(location.hash.split('?')[1] ?? '').get('configuration') ?? '');
  // ?op=<id> opens that operation's dialog once (Ask again with changes, after a request is withdrawn)
  // and leaves the address without it, so a later render or a reload never opens it again (cold test 2, B4)
  // it opens only when stageOps lists it for the Stage as read (W21 RC11): it waits for that read, and an operation that does
  // not apply now says so in place of a dialog that would plan it
  let opMiss = $state('');
  $effect(() => { const id = new URLSearchParams(location.hash.split('?')[1] ?? '').get('op'); const o = DAY2.find((x) => x[0] === id); const r = row; const verdict = o ? when(permOf(o[0]), { loading: null, allowed: 'go', refused: (x) => x }) : null; if (!o || (!box && !r) || !verdict) return; untrack(() => { if (verdict !== 'go') { opDenied = verdict; if (box) toast(verdict.why, 6000); } else if (box || (r && opApplies(o[0], stateOf(r), { bgMore }))) open(o); else opMiss = `${o[1]} does not apply to ${svc} in ${env} now.`; history.replaceState(history.state, '', location.pathname + location.search + withQ(location.hash, { op: null })); }); });
  const open = (o: Op) => {
    // RC85: a refusal names who can (opDenied); while the answer loads the dialog waits, said once, never a refusal
    const stop = when(permOf(o[0]), { loading: (l) => { toast(l.why, 6000); return true; }, allowed: false, refused: (x) => { opDenied = x; toast(x.why, 6000); return true; } });
    if (stop) return;
    op = o; plan = null; fail = ''; looked = false; stage = null; others = []; at = env; undo = null; cand = null;
    boxRestore = null; boxRuns = null; boxWhy = ''; boxRange = null; boxRead = null; f = F0(); pitFrom = '';
    // cold test 12 C9: with no environment chosen nothing is read for one: the dialog asks where first
    const cfg = box || (o[0] === 'restore' ? cfgQ(o) : '');
    if (cfg && (env || !box)) readBox(o, env, cfg);
    openDialog({ kind: 'custom', label: titleOf(o, env), body: dlg });
    stageRead = findStage();
  };
  // the box as read in environment e: what a restore can start from there, and whether the version there has it
  function readBox(o: Op, e: string, cfg = box) {
    const seq = ++boxSeq; // a dialog opened since drops this answer
    void readOnce('fleetBackups', svc, cfg, e).then((b) => {
      if (seq !== boxSeq) return;
      boxRead = b;
      if (o[0] !== 'restore') return;
      boxRestore = b.restore ?? [];
      boxRange = b.range ?? null;
      // one option per backup: a run reported twice (two reads of one namespace) is listed once (cold test 14 C8)
      boxRuns = restoreRuns([...new Map((b.runs ?? []).filter(runOk).map((r) => [r.name, { name: r.name, kind: r.kind, taken: r.at, status: r.status }] as const)).values()]);
      if (boxRuns.length) f.snap = boxRuns[0].name;
      // cold test 17 M5: nothing to restore from leaves no option picked, never a disabled one drawn as chosen
      f.from = restoreChoices(cfg, boxRuns, boxRange).from;
      if (f.from === 'pitr') pitLatest();
    }, (err: unknown) => { if (seq === boxSeq) boxWhy = `Pacto could not read the backups of ${cfg}: ${err instanceof Error ? err.message : String(err)}`; });
  }
  // cold test 13 C11: a point in time starts at the latest moment the record reaches (now), so the button never sends an
  // empty moment and who must approve is read as soon as the dialog opens; the person moves it back from there
  // cold test 15 C7: a point in time starts at the last backup inside the window, never at now (pitDefault)
  let pitFrom = $state('');
  function pitLatest() { const d = pitDefault(recoveryOf(boxRange, new Date()), boxRuns ?? []); if (box && !f.pitr && d.value) { f.pitr = d.value; pitFrom = d.backup; } }
  // the one availability check (databox.ts opBlocked), as the data page's buttons read it: where it runs, the environment
  // chosen and the box as read there
  const blocked = $derived(box && op && ON_BOX.includes(op[0]) ? opBlocked({ svc, box, where: stage ? [at || env] : others.map((x) => x.environment), env: stage ? at || env : '', backups: boxRead, op: op[0] as 'restore' | 'backup' }) : '');

  // the page's own buttons (the Stage page's Roll back and More > Emergency access) open an operation's dialog here
  export function openOp(id: string) { const o = DAY2.find((x) => x[0] === id); if (o) open(o); }

  // the words each field of the dialog is named by, in the line that says what the approval read waits for
  const FIELD_WORDS: Record<string, string> = { stage: 'the Stage', pitr: 'the point in time', behalf: 'who asked for it' };
  // R15-forms (RC05): what the dialog needs before anything is planned is only presence (required()): a Stage, the moment a
  // point-in-time restore returns to, the person an agent acts for. Everything else (a candidate to promote, a backup to
  // restore from, a moment the box can return to, the reason) is the plan's verdict (the field check below).
  const needs = (o: Op | null): Rule[] => [
    required('stage', stage?.stage, `the Stage of ${svc} Pacto plans it on`, !!o),
    required('pitr', f.pitr, 'the moment to restore to', o?.[0] === 'restore' && f.from === 'pitr'),
    required('behalf', f.behalf, 'the person who asked you for this', o?.[0] === 'promote' && agent),
  ];
  // R12-09, R15-forms (RC05): the reason a Freeze, Unfreeze, Restart or override needs is judged by the plan (pkg/delivery
  // reasonRefusal, the one reason rule) as it is typed: the send stays off with the reason beside it until it holds
  // R13-31 (RC05): the reason's message and red border show only once the person left the field or tried to send; the
  // disabled send says the same first validation message all along
  let reasonTouched = $state(false);
  // a send the dialog refused: the presence it lacks shows at its field from then on
  let tried = $state(false);
  const opKey = $derived(op?.[0] ?? '');
  $effect(() => { void opKey; reasonTouched = false; tried = false; });
  // cold test 11 B4: the dialog evaluates the approval rule before anything is sent. Once the Stage is read and the inputs
  // hold, Pacto plans the operation quietly, so who must approve (and who that is) shows before the button is pressed
  let preSeq = 0;
  $effect(() => {
    const o = op;
    if (!o || !looked || !callerRead || !stage || plan || level === 'observe') return;
    // R6-05 (RC10): a rollback reads its undo plan as the dialog opens, so who approves and the version it goes back to are
    // named before the button is pressed, never "reading who must approve" for ever
    if (o[0] === 'rollback') {
      if (!undo?.ok) { untrack(() => (apWhy = undo?.why ?? '')); return; }
      const [uns, name] = undo.op.includes('/') ? undo.op.split('/') : [stage.namespace, undo.op];
      void readOnce('deliveryUndo', uns, name, stage.stage).then((u) => { if (op !== o || plan) return; if (u.plan) plan = { ...u.plan, toVersion: (u.plan as { toVersion?: string }).toVersion || u.versions?.[u.plan.to ?? ''] || (/^sha256:/.test(u.plan.to ?? '') ? '' : u.plan.to) } as DeliveryPlan; else apWhy = u.note; }, (e: unknown) => { if (op === o) apWhy = `unknown: Pacto could not plan the rollback to read who approves (${whyText(e)})`; });
      return;
    }
    const errs = validation(needs(o)).reasons.map((r) => r.field);
    // with nothing valid to plan yet, the line says what it waits for, naming this operation's own fields (R6-05: a Freeze
    // named "restore fields" it does not have), instead of reading forever
    untrack(() => (apWhy = errs.length && !(errs.length === 1 && errs[0] === 'pitr') ? `Pacto says who approves once ${andList(errs.map((k) => FIELD_WORDS[k] ?? k))} ${errs.length > 1 ? 'are' : 'is'} filled in` : apWhy));
    // a point in time still being typed: the approval is read with the record's latest moment, so the line shows now
    if (errs.length === 1 && errs[0] === 'pitr' && o[0] === 'restore' && rv.max && !ap) {
      const probe = req(o) as { restore?: Record<string, unknown> }, key = apKey;
      probe.restore = { ...probe.restore, pointInTime: new Date(rv.max).toISOString() };
      void readOnce('deliveryPlan', probe as never).then((p) => { if (apKey === key && !plan) approval = { key, floor: p.floor, question: p.question }; }, () => {});
      return;
    }
    if (errs.length) return;
    const body = req(o), seq = ++preSeq;
    void readOnce('deliveryPlan', body as never).then((p) => { if (seq === preSeq && op === o && !plan && JSON.stringify(req(o)) === JSON.stringify(body)) { plan = p; apWhy = ''; } }, (e: unknown) => { if (seq === preSeq && op === o) apWhy = `unknown: Pacto could not plan it to read who approves (${whyText(e)}). It says who once you ask`; });
  });
  const params = (o: Op) => ({
    'scale-override': { ...(String(f.replicas).trim() === '' ? {} : { replicas: +f.replicas }), expiresAt: expiresAt(f.expires) },
    'break-glass': { namespace: stage!.namespace, role: f.role, minutes: BG_MIN[f.dur] ?? 60 },
  } as Record<string, object>)[o[0]];
  const req = (o: Op) => ({
    namespace: stage!.namespace, stage: stage!.stage, type: o[3], reason: f.reason.trim() || undefined,
    ...(o[0] === 'promote' ? { to: cand?.to, ...(f.behalf.trim() ? { onBehalfOf: f.behalf.trim() } : {}) } : {}),
    ...(o[0] === 'backup' ? { restore: { ...(cfgQ(o) ? { configuration: cfgQ(o) } : {}) } } : {}),
    ...(o[0] === 'restore' ? { restore: { ...(cfgQ(o) ? { configuration: cfgQ(o) } : {}), ...(f.from === 'pitr' ? (isoAt(f.pitr) ? { pointInTime: isoAt(f.pitr) } : {}) : f.snap ? { snapshot: f.snap } : {}), ...(f.tns.trim() ? { targetNamespace: f.tns.trim() } : {}) } } : {}),
    ...(params(o) ? { params: params(o) } : {}),
  });
  // R15-09 (RC05): the one field validator, the delivery plan of what the dialog holds, as it is typed: a conflict the plan
  // answers shows at its field and keeps the send off. The send plans again before it proposes (go), so a check still
  // running never sends anything unchecked.
  const fc = new FieldCheck(() => {
    const o = op; if (!o || !stage || !looked || level === 'observe') return null;
    // a rollback is the undo the Stage offers: the server's undo plan of that change (a Stage that offers none says why
    // beside its send, from the same offer)
    if (o[0] === 'rollback') { const u = undo, st = stage.stage, uns = stage.namespace; if (!u?.ok) return null; const [ns, name] = u.op.includes('/') ? u.op.split('/') : [uns, u.op]; return () => readOnce('deliveryUndo', ns, name, st).then((r) => (r.plan ? [] : [{ code: r.code ?? '', path: 'undoes', message: r.note }]) /* R15-fields: the served NothingToUndo and its note */); }
    if (!runs(o)) return null;
    const body = req(o); return () => readOnce('deliveryPlan', body as never).then(conflictsAt);
  });
  // the dialog's one validation result: what it needs before anything is planned (a Stage, a choice), then the plan's verdicts
  // (H2: every rule of the check, its CHECKING one too, so a value still being checked never reads ready)
  const v = $derived(validation([...needs(op), ...fc.rules]));
  // a check still running never sends anything unchecked: the send plans the values again before it proposes (go)
  const planOff = $derived(fc.refusals?.length || fc.failed ? fc.result.why : '');
  // The one confirm: Pacto plans the operation (a rollback is the undo the Stage offers for the change it runs),
  // and proposes it with the plan's intent digest unless the plan refuses it; a refused plan stays in the dialog with its
  // verdicts. The operation policy and the Stage's approvals decide what happens next.
  async function go(o: Op) {
    if (busy) return;
    // the send reads the same permission: a denied person sends nothing and sees no "being sent" toast
    const stop = when(permOf(o[0]), { loading: (l) => l.why, allowed: '', refused: (x) => x.why });
    if (stop) { fail = stop; return; }
    await stageRead;
    // a rollback names the change it undoes (undoes): with none on the Stage there is nothing to plan, said beside the Stage
    if (!validation(needs(o)).ok) { tried = true; return; }
    busy = true; fail = '';
    try {
      let body: Record<string, unknown>;
      if (o[0] === 'rollback') {
        if (!undo?.ok) throw new Error(undo?.why || `The Stage ${stage!.stage} runs no change Pacto can roll back: nothing to undo.`);
        const [ns, name] = undo.op.includes('/') ? undo.op.split('/') : [stage!.namespace, undo.op];
        const u = await readOnce('deliveryUndo', ns, name, stage!.stage);
        if (!u.plan) throw new Error(u.note);
        plan = u.plan as DeliveryPlan;
        body = { namespace: ns, stage: stage!.stage, type: u.plan.type, to: u.plan.to, undoes: name, reason: f.reason.trim() || `undo ${name}` };
      } else { body = req(o); plan = await readOnce('deliveryPlan', body as never); }
      // a refused plan stays in the dialog with its verdicts, and the toast names the refusal (the delivery line's fix)
      // the server's plan names the conflict and each failing verdict with its fix (delivery.PlanNext)
      if (plan.predicted === 'Rejected') { toast(`Not possible: ${(plan.next ?? []).slice(1).join(' ') || 'the plan refuses it; its verdicts are listed in the dialog'}`, 10000); return; }
      if (!plan.intentDigest) return;
      // the plan you reviewed is proposed after the acting kit's undo window, as every decision of the app is: Undo inside
      // it proposes nothing, Undo after it withdraws the request (delivery-cancel)
      const asked = { ...body, intentDigest: plan.intentDigest } as never, ns = stage!.namespace, st = stage!.stage, where = at;
      // what only a person can clear (a destructive restore) is said in words as it is proposed, never as its code
      // the server's prediction says whether a person is asked (a destructive restore, a floor that needs one)
      const held = plan.predicted === 'Held';
      closeDialog();
      // R17-10 (RC99): the operation is on its way from the moment it is sent (held for the Undo window): every section that
      // lists operations draws it now, from the one event it reads (OP_WRITTEN, name '' while held), and drops it on Undo
      window.dispatchEvent(new CustomEvent(OP_WRITTEN, { detail: { name: '', type: o[0] } }));
      toastAct(`${what(o)} in ${where}${held ? ', then someone else approves it' : ''}`, `op:${o[0]}:${svc}`, windowed(() => send('deliveryPropose', asked), {
        undoHeld: () => window.dispatchEvent(new CustomEvent(OP_WRITTEN, { detail: { name: '', type: o[0], undone: true } })),
        undoWritten: async (r) => { const n = r.operation?.metadata?.name; if (n) await send('deliveryCancel', ns, n); },
        // cold test 7 B1: the operation record is written first; the toast links to it, and To decide, the data page and
        // the Audit log read that same record. No record, no success toast.
        done: (r) => {
          forget();
          const n = r.operation?.metadata?.name;
          if (!n) { toast(`Not proposed: Pacto did not record the ${o[1].toLowerCase()}. Try again.`, { act: ['Dismiss', () => {}] }); return; }
          void refreshAttention(); window.dispatchEvent(new Event('pacto:refresh')); // the page reads the record now, not at the next poll
          // cold test 14 C7: the page that showed the action follows the operation it wrote until it is done
          window.dispatchEvent(new CustomEvent(OP_WRITTEN, { detail: { name: n, type: o[0] } }));
          // who asked never decides it (OwnChange): it waits in the To decide of someone else in the team asked
          const asked = teamsOf(r.operation?.status?.plan?.floor?.owners);
          // R11-26 (RC50): the toast says the phase the record holds (data/flows/outcome.ts opPhaseSaid), and a running one
          // follows the record, then says where it ended and refreshes the page, so it never says running once it is done
          const st = r.operation?.status, held = opHeld(st ?? {}), rec = objectAuditHref(svc, { env: at || env });
          toast(`${what(o)} in ${where} ${held ? `waits until ${approvalLine(asked, { agent })}` : opPhaseSaid(st)}. ${held ? 'Open its decision' : 'See its events in the Audit log'}.`, { href: held ? decisionHref(r.operation?.metadata?.namespace ?? ns, n) : rec, ms: 8000 }); // R10-09: an operation that runs is read in the Audit log, by its object and environment
          if (opRunning(st)) void followOp(r.operation?.metadata?.namespace ?? ns, n, (s) => { toast(`${what(o)} in ${where} ${opPhaseSaid(s)}. See its events in the Audit log.`, { href: rec, ms: 8000 }); window.dispatchEvent(new Event('pacto:refresh')); });
        },
        // R8-15 (RC51): a request the same as one still waiting links to it, never a dead end
        fail: (e) => { const href = (e as { href?: string }).href; toast(`Not proposed: ${whyText(e)}`, href ? { href, ms: 10_000 } : 6000); },
      }));
    } catch (e) { fail = whyText(e); } finally { busy = false; }
  }
</script>

{#snippet ferr(k: string)}{@const at = fc.at(k)[0]}{@const m = k === 'reason' && !reasonTouched ? '' : at?.message || (tried ? v.of(k) : '')}{#if m}<p class="ferr" data-code={at?.code ?? 'ParameterRequired'} data-ferr={k}>{m}</p>{/if}{/snippet}
{#snippet dlg()}{#if op}
  <h2 tabindex="-1">{#if box}{titleOf(op).replace(/ \(.*$/, '')} <span class="more">({[svc, at].filter(Boolean).join(', ')})</span>{:else}{op[1]} <span class="more">{svc}{at ? ` in ${at}` : ''}</span>{/if}</h2><p>{op[2]}.</p>
  <!-- R11-26 (RC50): an operation draws the one stepper every change draws (data/changeFlow.ts flowSteps): Edit while its
       fields wait, Review and publish once its plan reads back; Result is its toast and record, which follow the record -->
  <ol class="del-steps cf-steps" aria-label="Change">{#each flowSteps() as s, i (s)}<li aria-current={i === (plan ? 1 : 0) ? 'step' : undefined}>{s}</li>{/each}</ol>
  <dl class="kv"><dt>impact</dt><dd>{impact(op)}</dd><dt>who approves</dt><dd data-op-approver>{policy(op)}{#if !ap && asks(op) && teams.length && level !== 'observe'}<Approvers {teams} {me} />{/if}</dd><dt>how it runs</dt><dd>{level === 'observe' ? 'Pacto shows the command and the prompt here; it runs nothing' : runs(op) ? op[0] === 'rollback' ? 'Pacto checks the undo of the change the Stage runs now, then sends it as you' : 'Pacto checks it on the Stage first, then sends it as you' : undo ? `no rollback here: ${undo.why}` : looked ? 'it undoes the change the Stage runs, and Pacto read no change to undo here' : 'reading…'}</dd>
    {#if runs(op) || op[0] === 'rollback'}<dt>Stage</dt><dd>{#if stage}<span class="mono">{stage.namespace}/{stage.stage}</span>{:else if looked && others.length}<label>{env ? `Pacto sees no Stage of ${svc} in ${env}; pick one of its Stages` : `Choose where it acts: Pacto never picks an environment for you`} <select data-opf="stage" aria-invalid={v.invalid('stage', tried)} onchange={(e) => { const r = others[+e.currentTarget.value]; if (r) { stage = { namespace: r.namespace, stage: r.stage }; at = r.environment; plan = null; if (box && op) readBox(op, r.environment); } }}><option value="" selected>choose a Stage</option>{#each others as r, i (r.namespace + '/' + r.stage)}<option value={i}>{r.environment}: {r.namespace}/{r.stage}</option>{/each}</select></label>{:else if looked}Pacto sees no Stage of {svc} in {env}: unknown, not absent. Nothing can be planned here.{:else}reading…{/if}{@render ferr('stage')}{@render ferr('undoes')}</dd>{/if}
    <dt>recorded</dt><dd>the signed operation record of the Stage, in the Audit log</dd></dl>
  {#if op[0] === 'scale-override'}<div class="form" use:form={v}><label class="fld"><span>Replicas</span><input type="number" data-opf="replicas" bind:value={f.replicas} aria-invalid={v.invalid('replicas')}><small>{top == null ? 'Pacto is reading how many replicas fit' : `From 0 to ${top}`}: {quota}</small></label>{@render ferr('replicas')}<label class="fld"><span>Reverts after</span><select data-opf="expires" data-field="expires" bind:value={f.expires}><option value="1h">1 hour</option><option value="4h">4 hours</option><option value="24h">24 hours</option></select><small>mandatory: the override reverts after {durText(f.expires)}</small></label><label class="fld"><span>Reason</span><input data-opf="reason" placeholder="why" autocomplete="off" bind:value={f.reason} aria-invalid={v.invalid('reason', reasonTouched)}></label>{@render ferr('reason')}</div>
  {:else if op[0] === 'promote'}<p class="promote-to">{#if cand?.ok}Promotes <b title={cand.to ? `Digest ${cand.to}` : undefined}>{cand.version || REV_UNNAMED}</b> into {at || env}.{:else if looked}{cand?.why || `The Stage of ${svc} offers no candidate to promote.`}{:else}reading…{/if}</p>{@render ferr('to')}{#if agent}<div class="form" use:form={v}><label class="fld"><span>Who asked you for this</span><input type="email" data-opf="behalf" placeholder="name@example.com" autocomplete="off" bind:value={f.behalf} aria-invalid={v.invalid('behalf')}><small>You sign in as an agent: Pacto records the person you act for beside you</small></label>{@render ferr('behalf')}</div>{/if}
  {:else if op[0] === 'pause'}<div class="form" use:form={v}><label class="fld"><span>Reason <b class="req" aria-hidden="true">*</b></span><input data-opf="reason" placeholder="e.g. the payments incident" autocomplete="off" bind:value={f.reason} aria-required="true" aria-invalid={v.invalid('reason', reasonTouched)} onblur={() => afterPress(() => (reasonTouched = true))}><small>Everyone who reads the Stage sees why it is frozen.</small></label>{@render ferr('reason')}</div>
  {:else if op[0] === 'resume' || op[0] === 'restart'}<div class="form" use:form={v}><label class="fld"><span>Reason <b class="req" aria-hidden="true">*</b></span><input data-opf="reason" placeholder="e.g. the fix shipped" autocomplete="off" bind:value={f.reason} aria-required="true" aria-invalid={v.invalid('reason', reasonTouched)} onblur={() => afterPress(() => (reasonTouched = true))}><small>{op[0] === 'resume' ? 'Everyone who reads the Stage sees why it moves again.' : 'The record of the restart keeps it.'}</small></label>{@render ferr('reason')}</div>
  {:else if op[0] === 'rotate-secret'}<label class="chk"><input type="checkbox" data-opf="restart" bind:checked={f.restart}> Restart the {consumers != null ? factSaid(CF) : 'consumers'} that read it after the rotation</label>
  {:else if op[0] === 'restore'}<fieldset class="fld"><legend>Restore from</legend><label class="chk"><input type="radio" name="rsfrom" data-opf="from" value="snapshot" bind:group={f.from} disabled={!!choice && !choice.backup}> A backup{#if choice && !choice.backup && boxRuns}{' '}<span class="more">no backup of {box} yet</span>{/if}</label><label class="chk"><input type="radio" name="rsfrom" data-opf="from" value="pitr" bind:group={f.from} onchange={pitLatest} disabled={!pt || (!!choice && !choice.pit)}> A point in time <span class="more" data-pit-option>{box ? (rv.kind === 'moments' ? (rv.empty ? rv.pitWhy : `from ${localStamp(rv.first!.toISOString())} to now`) : boxRestore ? NO_PIT : `reading what ${box} can return to…`) : !pt ? 'this database cannot return to a moment' : ptDays ? `any moment in the last ${ptDays === 1 ? 'day' : `${ptDays} days`}` : 'any moment the database still keeps'}</span></label>{#if box && boxRestore && rv.kind !== 'moments'}<a class="more" href={bucketHref(svc, box, at || env)} data-pit-fix>Set a backup bucket on {box} to return to any moment</a>{/if}</fieldset>{@render ferr('from')}{#if !choice || choice.from}<div class="form" use:form={v}>{#if f.from === 'snapshot'}<label class="fld wide"><span>Backup</span><select data-opf="snap" data-field="snap" bind:value={f.snap}>{#each snaps as x (x.name)}<option value={x.name} title={x.name}>{backupLabel(x, new Date(), at || env)}</option>{:else}<option value="">{boxWhy || (box && boxRestore === null ? 'reading its backups…' : box ? `no backup of ${box} yet` : 'the newest backup')}</option>{/each}</select><small>Times in your time zone, {tz}</small></label>{:else}<label class="fld wide"><span>Point in time ({tz})</span><input type="datetime-local" data-opf="pitr" bind:value={f.pitr} min={pitMin} max={pitMax} disabled={!pt} aria-invalid={v.invalid('pitr')}><small data-pit-window data-history>{box && boxRange ? `${rv.words}${pitFrom && f.pitr === pitFrom.replace(' ', 'T') ? ` It starts at the last backup, taken at ${pitFrom}.` : ''}` : !pt ? 'Not available: this database cannot return to a moment' : `${ptDays ? `Any moment in the last ${plural(ptDays, 'day')}` : 'Any moment the database still keeps'}, in your time zone.`}</small></label>{#if fc.of('pitr') || (tried && v.of('pitr'))}<p class="ferr" data-code={fc.at('pitr')[0]?.code ?? 'ParameterRequired'} data-pit-check aria-live="polite">{v.of('pitr')}</p>{/if}{/if}<details class="fld wide" data-op-tns open={!!f.tns.trim()}><summary>Restore a separate copy instead</summary><label class="fld"><span>Namespace the copy goes to</span><input data-opf="tns" data-field="tns" bind:value={f.tns} spellcheck="false" autocomplete="off" placeholder={stage?.namespace ?? 'where the backup came from'}><small>Leave it empty to restore into {stage?.namespace ?? 'the namespace the data came from'}. Another namespace must be new, and only a person may name one.</small></label></details></div>{/if}
  {:else if op[0] === 'break-glass'}<div class="form" use:form={v}><label class="fld"><span>For</span><select data-opf="dur" data-field="dur" bind:value={f.dur}><option>15 min</option><option>1 hour</option><option>4 hours</option></select></label><label class="fld"><span>Reason</span><input data-opf="reason" placeholder="the incident and why Pacto operations are not enough" autocomplete="off" bind:value={f.reason} aria-invalid={v.invalid('reason', reasonTouched)}></label>{@render ferr('reason')}</div><p class="more">Needs Emergency access turned on in <a href="#/settings#breakglass">Settings</a>; open grants are listed there.</p>{/if}
  <!-- cold test 14 C8: each check in one plain sentence (data/verdict.ts opCheckLine); what Pacto predicts and its next steps sit in Details -->
  {#if plan}{#if looseConflicts(plan).length}<div class="callout warn" role="note" data-op-refused>{looseConflicts(plan).join('; ')}</div>{/if}{#if plan.verdicts?.length}<h3 class="h4">Checks</h3><ul class="rows" data-op-checks>{#each plan.verdicts as v, i (i)}{@const c = opCheckLine(v as never)}<li data-op-check={c.tone} data-code={v.citation?.code || undefined}><span class="g g-{c.tone}" aria-hidden="true">{toneGlyph(c.tone)}</span> <span class="t1">{c.text}</span></li>{/each}</ul>{/if}<Fold title="Details" summary="what Pacto predicts and does next"><dl class="kv"><dt>predicted</dt><dd>{plan.predicted || 'unknown'}</dd>{#if plan.question}<dt>a person is asked</dt><dd>{plan.question}</dd>{/if}{#each plan.next ?? [] as n, i (i)}<dt>{i ? '' : 'next'}</dt><dd>{n}</dd>{/each}</dl></Fold>{/if}
  {#if fail}<p class="callout warn" role="alert">{fail}</p>{/if}
  {#if ap && asks(op) && level !== 'observe'}<div class="callout" data-must-approve><p>Before it runs, {approvalLine(teams, { agent })}. Sending it puts it in their To decide.</p><Approvers {teams} {me} /></div>{/if}
  <details class="md"><summary>Code</summary><pre class="code">{cmdOf(op)}</pre></details>
  <div class="actions dlg-foot">{#if level !== 'observe'}<Act action={{ op: op[0], ref, what: svc, off: (op[0] === 'break-glass' ? bgOff : '') || (op[0] === 'rollback' && undo && !undo.ok ? undo.why : '') || (looked && blocked ? blocked : nobody(op) || (!blocked && op[0] === 'restore' && choice && !choice.from ? choice.why || 'Pick a backup first.' : '') || v.of('pitr') || fc.of('reason') || planOff) }} class="btn primary" {busy} whyId="ops-why" whyShared onclick={() => op && go(op)}>{actLabel(op)}</Act>{#if !when(permOf(op[0]), { loading: false, allowed: true, refused: false })}<!-- the permission comes first: Act says who can act -->{:else if op[0] === 'break-glass' && bgOff}<span class="more" id="ops-why" data-why-disabled data-bg-off>{bgOff}</span>{:else if looked && blocked}<span class="more" id="ops-why" data-why-disabled>{blocked}</span>{:else if nobody(op)}<!-- R14-13 (RC60): the fixing action is a link to where a member is added, never a sentence with no way to it --><span class="more" id="ops-why" data-why-disabled data-nobody-approves>{nobody(op)}{#if teams[0]}{' '}<a href={teamHref(teams[0])} data-dclose="1" data-nobody-fix>Add a member to the owner policy of team {teams[0]}</a>{/if}</span>{:else if op[0] === 'restore' && choice && !choice.from}<span class="more" id="ops-why" data-why-disabled>{choice.why}</span>{:else if fc.of('reason')}<span class="more" id="ops-why" data-why-disabled data-why-reason>{fc.of('reason')}</span>{:else if planOff}<span class="more" id="ops-why" data-why-disabled data-why-plan>{planOff}</span>{/if}{/if}<AgentPrompt spec={spec(op)} /><button type="button" class="btn" data-dclose="1">Cancel</button></div>
{/if}{/snippet}

<!-- audit r3 W17: no card titled Operations with nothing to operate: a service Pacto sees no Stage of draws none -->
{#if !box && !(may && row && !row.stage && !row.others)}<section class="card ops" aria-labelledby="ops-h-{env}"><h3 class="h4" id="ops-h-{env}">Operations <span class="more">{svc} in {env}</span></h3>
  {#if ops === 'reading'}<p class="more" data-ops-reading>{sec.why}</p>
  {:else if ops === 'ro'}<p class="more" data-ops-ro>{sec.why} {#if sec.who}<WhoCan owner={sec.who} what="operate {svc}" />{/if}</p>
  {:else if !row}<p class="more" data-ops-reading>Reading the Stage of {svc} in {env}.</p>
  {:else}{#if opMiss}<p class="callout" role="status" data-op-miss>{opMiss}</p>{/if}{#if opDenied}<p class="callout" role="status" data-op-denied>{opDenied.why} {#if opDenied.who}<WhoCan owner={opDenied.who} what="operate {svc}" />{/if}</p>{/if}<p class="more visually-hidden">Each operation is planned first, follows the operation policy and lands in the Audit log.</p>
  <p class="more ops-facts">Scaling 0 to {top ?? '…'} replicas{#if facts?.replicas != null}, {facts.replicas} now{/if} · {#if facts?.quota && room != null}ResourceQuota {facts.quota}: pods {facts.podsUsed} of {facts.pods} used, room for {plural(room, 'more pod')}{:else if facts && !facts.why}no ResourceQuota limits pods in {facts.namespace}{:else}Pacto reads no ResourceQuota of {possessive(svc)} namespace{/if} · {#if claims.includes('postgresql')}postgresql <Term k="claim" text="claim" />{#if ptDays}: point-in-time window {plural(ptDays, 'day')} ({facts?.pointInTimeVia}){:else}: Pacto reads no point-in-time window in its namespace{/if}{:else}no <Term k="claim" text="claim" /> supports point-in-time recovery{/if}</p>
  <div class="actions">{#each shown(row) as o (o[0])}<button type="button" class="btn sm" data-op="{o[0]}|{svc}|{env}" onclick={() => open(o)}>{o[1]}</button>{/each}</div>{/if}</section>{/if}
