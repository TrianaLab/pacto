<script module lang="ts">
  // viewStage (#600 M16 phase 8): one service in one environment. Its definition line, the real ladder strip, what the
  // next promotion would wait for, its to do rail beside the drawing, Who approves (three choices), the Rules the service
  // adds, the gates on the way in with their results (the list a decision draws; the platform's edited in Path to
  // production), the operations (their only home, each valid by state: Freeze and
  // Unfreeze never both), Emergency access under More and the Timeline. The page's data loads before it renders.
  import { readStage, histFigs } from '../../data/delivery.ts';
  import { loadIso } from '../../data/delivery.ts';
  import PageHeader from '../../PageHeader.svelte';
  import type { Route } from '../../router.ts';
  export async function load(r: Route): Promise<Record<string, unknown>> {
    const [S, svc] = await Promise.all([readStage(r.seg[1] ?? '', r.seg[2] || 'production'), loadIso(r.seg[1] ?? '')]);
    return { S, svc };
  }
</script>

<script lang="ts">
  import { figAttrs } from '../../data/figures.ts';
  import { heldFigure, fact, factSaid } from '../../data/facts.registry.ts';
  import { hrefFor } from '../../router.ts';
  import Empty from '../../kit/Empty.svelte';
  import { decLabel } from '../../kit/words.ts';
  import Sw from '../../kit/Sw.svelte';
  import NotFound from '../../kit/NotFound.svelte';
  import Fold from '../../kit/Fold.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import TodoRail from '../../kit/TodoRail.svelte';
  import Focus, { type FocusSpec } from '../../kit/Focus.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { actorWord } from '../../../lib/format.ts';
  import Pager from '../../kit/Pager.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import Metrics from '../../kit/Metrics.svelte';
  import OpsGroup from '../entity/OpsGroup.svelte';
  import SvcLadder from '../entity/SvcLadder.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  import { copyText } from '../../ui.svelte.ts';
  import { plural, detailHref, pageParam, withQ } from '../../kit/kit.ts';
  import { outcomeTone, runWord, holdWhy } from '../../data/delivery.ts';
  import { stageRelease } from '../../data/delivery.ts';
  import { statusSaid } from '../../data/status.ts';
  import { splitChecks, checkCount, nextPromotionSaid, whoApprovesSaid, type Check } from '../../data/verdict.ts';
  import { decisionChecklist, stageExists } from '../../data/delivery.ts';
  import { readOnce } from '../../data/delivery.ts';
  import Checklist from '../../kit/Checklist.svelte';
  import { advIds } from '../../kit/vocab.ts';
  import type { StageM } from '../../data/api/delivery.ts';
  import { stagesScene, ladderRows } from '../../iso/scenes.ts';
  import { envHref, PATH_HREF } from './delivery.ts';
  import { gateName } from '../../kit/vocab.ts';
  import { attention, att } from '../../data/attention.svelte.ts';
  import { stepChecks, waitOf, stepHold, holdSaid } from '../../data/ax/gates.ts';
  import { canAct } from '../../data/facts.ts';
  import WhoCan from '../../kit/WhoCan.svelte';
  import type { ServiceModel } from '../../data/api/entity.ts';
  let { S, svc = null, route }: { S: StageM; svc?: ServiceModel | null; route: Route } = $props();
  // what runs here, from the one resolved status every view reads (unified audit round 1, U06, RC06): the Stage's own rows,
  // else the service's ladder row for this environment, so the Stage never says version unknown beside a ladder naming it
  const running = $derived(S.running || [...new Set((svc?.dlv?.rows ?? []).filter((r) => r.env === S.env && r.ver).map((r) => r.ver))].join(', '));
  // the header and the ladder's box read one word for what runs here (runWord, U06): the box's rung, when the service's
  // ladder draws one, so the header never says verified beside a box that says unknown
  const rung = $derived(svc ? ladderRows(svc)?.rows.find((r) => r.env === S.env) ?? null : null);
  const headline = $derived(S.found && S.tone === 'ok' && rung ? `Running ${running || 'a version Pacto cannot name'}: ${runWord(rung)}` : S.headline);
  const spec = $derived(promptOf({ kind: 'Stage', name: `${S.svc} · ${S.env}`, goal: `Plan and request the promotion of ${S.svc} to ${S.env}`, ev: [`Running ${running || 'a version Pacto cannot name'} in ${S.env}`], codes: [], cmd: `pacto delivery plan --stage ${S.targets[0]?.stage ?? S.svc} -n ${S.targets[0]?.ns ?? 'default'}`, mcp: 'pacto_delivery_operation_plan, pacto_impact', steps: ['Run the impact from what runs to the candidate and list affected consumers.', 'If nothing breaks, request the promotion; the Stage gate and its approvers decide.', 'Never approve your own request or skip a gate.'] }));
  const focus = $derived<FocusSpec>({ center: { label: `${S.svc} → ${S.env}`, sub: S.life || (S.status ? statusSaid(S.status, running) : S.headline), tone: S.tone }, lt: 'Comes from', rt: 'Placed in',
    left: S.from ? [{ label: S.from.label, sub: S.from.sub, tone: 'ok', href: S.from.href, edge: { label: 'promotes' } }] : [],
    right: S.targets.map((t) => ({ label: t.label, sub: t.sub, tone: t.tone, edge: { label: t.tone === 'unknown' ? 'unknown' : 'applied', style: t.tone === 'unknown' ? 'dash' : 'solid' } })) });
  const per = 20;
  const pg = $derived(pageParam('shp', Math.ceil(S.hist.length / per), route.query));
  // the advisories a vulnerability gate holds this Stage on (#600 M15l), named by its refusal; each opens its exceptions
  const held = $derived(advIds(S.targets.map((t) => t.sub).join(' ')));
  // Who approves: three choices over the Stage's autonomy levels (observe reads as a person approving every change)
  let ops = $state<ReturnType<typeof OpsGroup> | undefined>();
  // the one permission check (flow audit C1): who may not change the service sees Who approves read-only
  // R6-01 (RC02): one permission per person, object and operation (canAct), read before any flow opens: the hold's Unfreeze,
  // More > Emergency access and Who approves all read it, so a view-only person is offered none of them
  const may = $derived(canAct(svc?.team ?? '', 'pause', S.svc).allowed);
  const unfreeze = $derived(canAct(svc?.team ?? '', 'resume', S.svc));
  // R4-11 (RC10): a person gate on the way in still asks whatever the choice; whoApprovesSaid says so beside them
  const WHO: [string, string][] = [['advise', 'A person approves every change'], ['auto-nonbreaking', 'Safe changes go on their own'], ['autonomous', 'Everything goes on its own']];
  // the gates on the way into this environment, the platform's (view only) and those the service adds (its Rules)
  // RC10: the gate blocks the published platform map sets on this step, the one evaluation (pkg/facts step.gates) the ladder,
  // the decision page and Delivery read; RC02: what you may ask for on this Stage and why not, the server's one permission
  // answer (pkg/facts person.actions, person.refused over the Stage's offers)
  const stepKey = $derived.by(() => { const l = svc?.dlv?.ladder; const i = l ? l.path.indexOf(S.env) : -1; return l && i > 0 ? `${l.name}/${l.path[i - 1]}>${S.env}` : ''; });
  const SG = $derived(stepKey ? fact('step.gates', { object: stepKey }, 50) : null);
  const PA = $derived(fact('person.actions', { object: `${S.svc}/${S.env}` }, 20)), PR = $derived(fact('person.refused', { object: `${S.svc}/${S.env}` }, 20));
  const into = $derived.by(() => { const l = svc?.dlv?.ladder; const i = l ? l.path.indexOf(S.env) : -1; return l && i > 0 ? l.gates[`${l.path[i - 1]}>${S.env}`] ?? [] : []; });
  // a promotion into this Stage waiting for a person: its one path is the decision, as on the service page and Delivery
  const dec = $derived(attention()?.decide.find((d) => d.svc === S.svc && d.env === S.env));
  // the gates that apply to a change into this environment, each with its result. One evaluator (flow audit B4): with a
  // change waiting here, they are that change's own checks, read exactly as its decision page and confirm step read them
  // (decisionChecklist); with none, the step's gates (changeGates, the list the service's ladder strip reads)
  let opChecks = $state<Check[] | null>(null);
  $effect(() => { const k = dec?.key ?? '', gs = into; opChecks = null; const i = k.indexOf('/'); if (i < 0) return; void readOnce('deliveryOperation', k.slice(0, i), k.slice(i + 1)).then((a) => { if (dec?.key === k) opChecks = decisionChecklist(a, gs); }, () => {}); });
  // R7-04 (RC10): with no decision here, the candidate a gate holds reads that gate as the Problem that holds it, from the
  // same wait the To do list draws (data/ax/gates.ts), never the running version's pass
  const gates = $derived(opChecks ?? stepChecks(into, waitOf(att.input?.waits, S.svc, S.env), `the Stage ${S.svc} → ${S.env}`));
  const services = $derived(splitChecks(into).services.filter((g) => (g.stages ?? 1) > 0));
  const after = $derived(splitChecks(into).after);
  // what the next promotion would stop at: every gate on the way in that does not pass now (a person's approval included)
  // a change waiting here for a person always waits for that person, whatever the gates say (flow audit B4)
  // a freeze holds every promotion until a person unfreezes the Stage (unified audit round 1, U11, RC10: holds count as
  // blocking), and a gate nothing runs yet holds nothing
  const H = $derived(stepHold(S));
  const rel = $derived(stageRelease({ stage: !!S.found, frozen: S.frozen, paused: !!S.paused }));
  const nextSaid = $derived(nextPromotionSaid(gates, { frozen: !!S.frozen, decision: !!dec, paused: S.paused }));
  const whoSaid = $derived(whoApprovesSaid(gates, S.env));
  const hf = $derived(histFigs(S.hist, outcomeTone));
  const notOk = $derived(hf.failed);
</script>

{#if !stageExists(S, svc)}<NotFound kind="Stage" name="{S.svc} / {S.env}" back={['Delivery', '#/delivery']} />{:else}
<Crumb parts={[['Delivery', '#/delivery'], [S.env, envHref(S.env)], [`${S.svc} in ${S.env}`]]} />
<!-- V03 lane s hand-off: a view-only Stage sends no draft, so its owner line promises none -->
<PageHeader title="{S.svc} in {S.env}" asOf={S.asOf} code={S.code} verdict={headline} owner={svc?.team || undefined} ask={spec} drafts={may}>
  <!-- R10-03 (RC10): Approve only when the one evaluation offers it (the server leaves a paused step's change out of every
       decision list, so its acts are empty); else the decision opens to say why it waits -->
  {#snippet primary()}{#if dec && dec.acts.length && !H.kind}<a class="btn primary" href={dec.href} data-st-decide>{decLabel(dec)}</a>{:else if dec}<a class="btn" href={dec.href} data-st-decision>Why {dec.ver || 'the change'} waits</a>{/if}{/snippet}
  {#snippet more()}{#if S.found && canAct(svc?.team ?? '', 'break-glass', S.svc).allowed}<button type="button" class="btn" data-op-open="break-glass" onclick={() => ops?.openOp('break-glass')}>Emergency access</button>{/if}{/snippet}
</PageHeader>
<p class="purpose">A Stage is one service in one environment.</p>
{#if held.length}<p class="more" data-stexc>Waiting on {#each held as id, i (id)}{i ? ', ' : ''}<a href="#/vulnerabilities/{encodeURIComponent(id)}?do=exception">{id}</a>{/each}: open the advisory to add an exception or plan the upgrade.</p>{/if}
<!-- round 3 W14/W21 (RC10, RC11): a hold names what holds the Stage and its release from stageRelease, the rule the
     dialog's operation row reads (stageOps), never "waits for a person" -->
{#if rel}<p class="callout warn" role="status" data-st-hold={H.kind}>{holdSaid(H, S.env, holdWhy)} {#if rel.op && unfreeze.allowed}<button type="button" class="linkb" data-st-unfreeze onclick={() => ops?.openOp(rel.op!)}>{rel.label}</button>{:else if rel.href && !rel.op}<a href={rel.href} data-st-release>{rel.label}</a>{/if}</p>
<!-- R6-01 (RC02): who may not unfreeze reads who can, once, outside the hold's sentence, with a working ask -->
{#if rel.op && !unfreeze.allowed}<p class="more" data-st-unfreeze-denied>{unfreeze.why} {#if unfreeze.who}<WhoCan owner={unfreeze.who} what="unfreeze {S.svc}" />{/if}</p>{/if}{/if}

{#if dec && !H.kind}<p class="more" data-st-waits>{dec.ver} waits here for a person{dec.why ? `: ${dec.why}` : ''}</p>{/if}
{#if svc}<SvcLadder m={svc} here={S.env} />{/if}
<p class="more" data-next>{nextSaid}</p>
{#if S.completeness && S.completeness !== 'complete'}<p class="callout warn" role="note">This answer is {S.completeness}. A target missing here is unknown, not absent.</p>{/if}
<TodoRail of={{ name: `${S.svc} in ${S.env}`, scope: { service: S.svc, env: S.env }, keep: (x) => x.svc === S.svc && (!x.env || x.env === S.env) }}>{#snippet acts()}
<!-- operations live here only (#600 M16 phase 7), in the rail beside the model: the service's consumers and the offerings it claims feed their facts -->
<OpsGroup bind:this={ops} svc={S.svc} env={S.env} frozen={S.frozen} owner={svc?.team || ''} bgMore consumers={svc?.consumers.length} claims={[...new Set((svc?.claims ?? []).map((c) => c.offering))]} />
{#if S.targets.length}<section id="st-auto" aria-labelledby="st-auto-h"><h3 id="st-auto-h" class="h4">Who approves</h3>{#if whoSaid}<p class="more" data-who-gate>{whoSaid}</p>{/if}{#each S.targets as t (t.ns + t.stage)}<div class="actions wa-seg" role="group" aria-label="Who approves {t.stage}{S.targets.length > 1 ? ` (${t.label})` : ''}" data-wa={t.stage}>{#each WHO as [lv, l] (lv)}{@const cur = t.level === lv || (lv === 'advise' && t.level === 'observe')}<button type="button" class="btn sm segb{cur ? ' primary' : ''}" aria-pressed={cur} disabled={!t.level || cur || !may} data-act={t.level && !cur && may ? `raise:${t.ns}/${t.stage}:${lv}` : undefined}>{l}</button>{/each}</div>{#if !t.level}<p class="more">Pacto could not read who approves {t.stage}, so it offers no change.</p>{/if}{/each}</section>{/if}
{/snippet}{#snippet drawing()}<Fig iso={svc ? { label: `${svc.name} along its Stages`, build: () => stagesScene(svc) } : null} question="What flows into {S.env}, and where does it go?" answer={`${S.running ? `Running ${S.running}; each placed target shows its own state.` : 'Each placed target shows its own state.'}${S.progress ? ' ' + S.progress : ''}`}><Focus spec={focus} /></Fig>{/snippet}</TodoRail>
<div class="folds"><Fold id="st-rules" title="Rules for this Stage">{#snippet summary()}{[S.budget ? `error budget ${S.budget}` : '', services.length ? `${plural(heldFigure('stage.extraGates', services).total, 'extra gate')} added by the service` : 'no extra gate added by the service'].filter(Boolean).join(' · ')}{/snippet}<ul class="rows">{#each services as g (g.type)}<li><span class="t1">{gateName(g.type)}</span><span class="s">{g.rule}</span></li>{/each}{#each after as g (g.type)}<li><span class="t1">{gateName(g.type)}</span><span class="s">After release: {g.rule}</span></li>{/each}{#if S.values}<li><span class="t1">Values</span><span class="s"><span class="cp"><span class="mono" title="{S.values} {S.pointer}">{S.values}</span><button type="button" class="cpb" data-copy="{S.values} {S.pointer}" aria-label="Copy {S.values} {S.pointer}" onclick={() => copyText(`${S.values} ${S.pointer}`, 'Copied')}>⧉</button></span></span></li>{/if}</ul></Fold></div>
{#if gates.length}<section class="sec" aria-labelledby="st-pg-h"><h2 id="st-pg-h" class="h4">Gates on the way into {S.env} <span class="more">each with its result now, as a change's decision lists them</span></h2><Checklist checks={gates} count={checkCount(into)} />{#if SG?.known}<p class="more" {...figAttrs('step.gates', stepKey)}>The platform map sets {factSaid(SG)} on this step{SG.total ? `: ${(SG.rows ?? []).join(', ')}` : ''}.</p>{/if}<p class="more"><a href={PATH_HREF}>Edit the platform's gates in Path to production</a></p></section>{/if}
{#if PA?.known}<p class="more" data-stage-may {...figAttrs('person.actions', `${S.svc}/${S.env}`)}>You may ask for {PA.total ? (PA.rows ?? []).join(', ') : 'nothing here'}{PR?.known && PR.total ? `; not ${(PR.rows ?? []).join('; ')}` : ''}.</p>{/if}
<div class="folds"><Fold id="st-hist" title="Promotions">{#snippet summary()}{plural(hf.total, 'change')} the cluster still lists{S.running ? `, up to ${S.running}` : ''} · {notOk} failed or refused{/snippet}{#if S.hist.length}<ul class="plist" aria-label="promotions">{#each S.hist.slice((pg - 1) * per, pg * per) as h, i (i)}<li><span class="k">{h.rollback ? 'rolled back to ' : ''}<a href="{detailHref('svc', S.svc)}">{h.ver}</a></span><span><Sw status={outcomeTone(h.outcome)} word={h.outcome || 'in progress'} /></span><span>{h.by === 'automatic' ? 'automatic' : `by ${actorWord(h.by)}`}</span><span class="more">{h.date}</span></li>{/each}</ul><Pager k="shp" n={S.hist.length} {per} p={pg} label="promotions" />{:else}<Empty title="No promotion recorded here yet" why="This Stage has moved no version into {S.env} since the cluster started listing them." act={{ label: 'Open the Audit log', href: hrefFor('/audit', { obj: S.svc, env: S.env, show: 'all' }) }} />{/if}</Fold></div>
<Metrics service={S.svc} env={S.env} label="{S.svc} in {S.env}" />
<AuditSection read objs={[S.svc]} ref="stage/{S.svc}/{S.env}" label="{S.svc} in {S.env}" env={S.env} />
<Cli s="pacto delivery status --service {S.svc}" mcp="pacto_delivery_status, pacto_delivery_history" />
{/if}
