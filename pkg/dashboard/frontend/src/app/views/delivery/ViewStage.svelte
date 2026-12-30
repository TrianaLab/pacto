<script module lang="ts">
  // viewStage (#600 M16 phase 8): one service in one environment. Its definition line, the real ladder strip, what the
  // next promotion would wait for, its to do rail beside the drawing, Who approves (three choices), the Rules the service
  // adds, the gates on the way in with their results (the list a decision draws; the platform's edited in Path to
  // production), the operations (their only home, each valid by state: Freeze and
  // Unfreeze never both), Emergency access under More and the Timeline. The page's data loads before it renders.
  import { rowText } from '../../data/factRows.ts';
  import { readStage, readSteps } from '../../data/delivery.ts';
  import { loadIso } from '../../data/delivery.ts';
  import PageHeader from '../../PageHeader.svelte';
  import type { Route } from '../../router.ts';
  export async function load(r: Route): Promise<Record<string, unknown>> {
    const [S, svc, steps] = await Promise.all([readStage(r.seg[1] ?? '', r.seg[2] || 'production'), loadIso(r.seg[1] ?? ''), readSteps(r.seg[1] ?? '').catch(() => null)]);
    return { S, svc, steps };
  }
</script>

<script lang="ts">
  import FactList from '../../kit/FactList.svelte';
  import FactFig from '../../kit/FactFig.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import Act from '../../kit/Act.svelte';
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

  import AuditSection from '../../kit/AuditSection.svelte';
  import Metrics from '../../kit/Metrics.svelte';
  import OpsGroup from '../entity/OpsGroup.svelte';
  import SvcLadder from '../entity/SvcLadder.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  import { copyText } from '../../ui.svelte.ts';
  import { plural, detailHref, withQ, decisionHref } from '../../kit/kit.ts';
  import { outcomeTone, runWord } from '../../data/delivery.ts';
  import { stageRelease } from '../../data/delivery.ts';
  import { statusSaid } from '../../data/status.ts';
  import { whoApprovesSaid } from '../../data/verdict.ts';
  import { stageExists, checksOf, stepInto, stepSaid, type StepEvaluation } from '../../data/delivery.ts';
  import Checklist from '../../kit/Checklist.svelte';
  import { advIds } from '../../kit/vocab.ts';
  import type { StageM } from '../../data/api/delivery.ts';
  import { stagesScene, ladderRows } from '../../iso/scenes.ts';
  import { envHref, PATH_HREF } from './delivery.ts';
  import { gateName } from '../../kit/vocab.ts';
  import { attention } from '../../data/attention.svelte.ts';
  import { canAct } from '../../data/facts.ts';
  import { objRef, door, when } from '../../kit/acting.ts';
  import WhoCan from '../../kit/WhoCan.svelte';
  import type { ServiceModel } from '../../data/api/entity.ts';
  let { S, svc = null, steps = null, route }: { S: StageM; svc?: ServiceModel | null; steps?: StepEvaluation[] | null; route: Route } = $props();
  // R18-08 (RC21): ?focus=who lands on Who approves (Settings' agent rows link there), focused, never the top of the Stage
  $effect(() => { if (route.query.get('focus') !== 'who') return; requestAnimationFrame(() => { const el = document.getElementById('st-auto'); el?.scrollIntoView?.({ block: 'start' }); (el?.querySelector<HTMLElement>('h3') ?? el)?.focus({ preventScroll: true }); }); });
  // RC10: the step into this environment as the server evaluated it (GET /api/delivery/steps): its gates and results, its
  // hold, its state, the next-promotion sentence and whether Approve is offered. The decision page reads the same answer.
  const step = $derived(stepInto(steps, S.env));
  const said = $derived(stepSaid(step));
  // what runs here, from the one resolved status every view reads (RC06, R17-02 rule 7): the step's versions, else the served
  // status record's (stageOf), so the Stage never says version unknown beside a ladder naming it
  const running = $derived(S.running);
  // the header and the ladder's box read one word for what runs here (runWord, U06): the box's rung, when the service's
  // ladder draws one, so the header never says verified beside a box that says unknown
  const rung = $derived(svc ? ladderRows(svc)?.rows.find((r) => r.env === S.env) ?? null : null);
  const headline = $derived(S.found && S.tone === 'ok' && rung ? `Running ${running || 'a version Pacto cannot name'}: ${runWord(rung)}` : S.headline);
  const spec = $derived(promptOf({ kind: 'Stage', name: `${S.svc} · ${S.env}`, goal: `Plan and request the promotion of ${S.svc} to ${S.env}`, ev: [`Running ${running || 'a version Pacto cannot name'} in ${S.env}`], codes: [], cmd: `pacto delivery plan --stage ${S.targets?.[0]?.stage ?? S.svc} -n ${S.targets?.[0]?.ns ?? 'default'}`, mcp: 'pacto_delivery_operation_plan, pacto_impact', steps: ['Run the impact from what runs to the candidate and list affected consumers.', 'If nothing breaks, request the promotion; the Stage gate and its approvers decide.', 'Never approve your own request or skip a gate.'] }));
  const focus = $derived<FocusSpec>({ center: { label: `${S.svc} → ${S.env}`, sub: S.life || (S.status ? statusSaid(S.status, running ?? '') : S.headline), tone: S.tone }, lt: 'Comes from', rt: 'Placed in',
    left: S.from ? [{ label: S.from.label, sub: S.from.sub, tone: 'ok', href: S.from.href, edge: { label: 'promotes' } }] : [],
    // targets Pacto cannot tell stand as one unknown node, never as a Stage placed nowhere
    right: S.targets?.map((t) => ({ label: t.label, sub: t.sub, tone: t.tone, edge: { label: t.tone === 'unknown' ? 'unknown' : 'applied', style: t.tone === 'unknown' ? 'dash' : 'solid' } })) ?? [{ label: 'Targets unknown', sub: 'Pacto cannot tell where this Stage is placed', tone: 'unknown', edge: { label: 'unknown', style: 'dash' } }] });
  const per = 20;
  // the advisories a vulnerability gate holds this Stage on (#600 M15l), named by its refusal; each opens its exceptions
  const held = $derived(advIds((S.targets?.map((t) => t.sub) ?? []).join(' ')));
  // Who approves: three choices over the Stage's autonomy levels (observe reads as a person approving every change)
  let ops = $state<ReturnType<typeof OpsGroup> | undefined>();
  // the one permission check (flow audit C1): who may not change the service sees Who approves read-only
  // R6-01 (RC02): one permission per person, object and operation (canAct), read before any flow opens: the hold's Unfreeze,
  // More > Emergency access and Who approves all read it, so a view-only person is offered none of them
  // R13-01: the Stage itself is what every operation here is asked of (the server reads its service's owner)
  const stageRef = $derived(objRef('stage', `${S.svc}/${S.env}`));
  // whether the header promises drafts: only once the answer lets the person change the Stage (RC85: never while it loads)
  const may = $derived(when(canAct(stageRef, 'pause', S.svc), { loading: false, allowed: true, refused: false }));
  const unfreeze = $derived(canAct(stageRef, 'resume', S.svc));
  // R4-11 (RC10): a person gate on the way in still asks whatever the choice; whoApprovesSaid says so beside them
  const WHO: [string, string][] = [['advise', 'A person approves every change'], ['auto-nonbreaking', 'Safe changes go on their own'], ['autonomous', 'Everything goes on its own']];
  // the gates on the way into this environment, the platform's (view only) and those the service adds (its Rules)
  // RC10: the platform's gates on this Stage's step, from the step's one evaluation (pkg/facts step.checksPlatform over the
  // step.evaluation record's step), never the ladder's union of every Stage's gates; RC02: what you may ask for on this Stage and why not, the server's one permission
  // answer (pkg/facts person.actions, person.refused over the Stage's offers)
  const SG = $derived(fact('step.checksPlatform', { object: `${S.svc}/${S.env}` }));
  const PA = $derived(fact('person.actions', { object: `${S.svc}/${S.env}` })), PR = $derived(fact('person.refused', { object: `${S.svc}/${S.env}` }));
  // a promotion into this Stage waiting for a person: its one path is the decision, as on the service page and Delivery
  const dec = $derived(attention()?.decide.find((d) => d.svc === S.svc && d.env === S.env));
  // the gates on the way in, each with its result now, the platform's and those the service adds (its Rules)
  const gates = $derived(checksOf(step));
  // a step runs several gates of one type (pacto.diff and pacto.impact are both impact): each row is keyed by type, name and block
  const services = $derived((step?.gates ?? []).filter((g) => !g.platform && !g.after));
  const after = $derived((step?.gates ?? []).filter((g) => g.after));
  // a freeze or a pause holds every promotion: said once, in the server's sentence, and its release offered
  const H = $derived(step?.hold ?? null);
  const rel = $derived(stageRelease({ stage: !!S.found, frozen: said.frozen, paused: said.paused }));
  const whoSaid = $derived(whoApprovesSaid(gates, S.env));
  // the Stage's promotions and those refused, served (pkg/facts stage.promotions, .promotionsRefused, over the history read)
  const PM = $derived(fact('stage.promotions', { object: `${S.svc}/${S.env}` })), PX = $derived(fact('stage.promotionsRefused', { object: `${S.svc}/${S.env}` }));
</script>

{#if !stageExists(S, svc)}<NotFound kind="Stage" name="{S.svc} / {S.env}" back={['Delivery', '#/delivery']} />{:else}
<Crumb parts={[['Delivery', '#/delivery'], [S.env, envHref(S.env)], [`${S.svc} in ${S.env}`]]} />
<!-- V03 lane s hand-off: a view-only Stage sends no draft, so its owner line promises none -->
<PageHeader title="{S.svc} in {S.env}" asOf={S.asOf} code={S.code} verdict={headline} owner={svc?.team || undefined} ask={spec} drafts={may}>
  <!-- R10-03 (RC10): Approve only when the one evaluation offers it (the server leaves a paused step's change out of every
       decision list, so its acts are empty); else the decision opens to say why it waits -->
  {#snippet primary()}{#if dec && step?.approve}<a class="btn primary" href={dec.href} data-st-decide>{decLabel(dec)}</a>{:else if step && said.open}<a class="btn" href={decisionHref(step.namespace, step.operation ?? '')} data-st-decision>Why {step.candidate || 'the change'} waits</a>{/if}{/snippet}
  {#snippet more()}{#if S.found && door(canAct(stageRef, 'break-glass', S.svc))}<button type="button" class="btn" data-op-open="break-glass" onclick={() => ops?.openOp('break-glass')}>Emergency access</button>{/if}{/snippet}
</PageHeader>
<p class="purpose">A Stage is one service in one environment.</p>
{#if held.length}<p class="more" data-stexc>Waiting on {#each held as id, i (id)}{i ? ', ' : ''}<a href="#/vulnerabilities/{encodeURIComponent(id)}?do=exception">{id}</a>{/each}: open the advisory to add an exception or plan the upgrade.</p>{/if}
<!-- round 3 W14/W21 (RC10, RC11): a hold names what holds the Stage and its release from stageRelease, the rule the
     dialog's operation row reads (stageOps), never "waits for a person" -->
{#if rel && H}<p class="callout warn" role="status" data-st-hold={H.kind}>{step?.next} {#if rel.op && when(unfreeze, { loading: false, allowed: true, refused: false })}<button type="button" class="linkb" data-st-unfreeze onclick={() => ops?.openOp(rel.op!)}>{rel.label}</button>{:else if rel.href && !rel.op}<a href={rel.href} data-st-release>{rel.label}</a>{/if}</p>
<!-- R6-01 (RC02): who may not unfreeze reads who can, once, outside the hold's sentence, with a working ask -->
{#if rel.op}{@const reading = when(unfreeze, { loading: (l) => l.why, allowed: '', refused: '' })}{@const denied = when(unfreeze, { loading: null, allowed: null, refused: (x) => x })}{#if reading}<p class="more" data-st-unfreeze-reading>{reading}</p>{:else if denied}<p class="more" data-st-unfreeze-denied>{denied.why} {#if denied.who}<WhoCan owner={denied.who} what="unfreeze {S.svc}" />{/if}</p>{/if}{/if}{/if}

{#if said.waits}<p class="more" data-st-waits>{said.waits}{dec?.why ? `: ${dec.why}` : ''}</p>{/if}
{#if svc}<SvcLadder m={svc} here={S.env} />{/if}
{#if step && !H}<p class="more" data-next data-step-state={step.state}>{step.next}</p>{/if}
{#if S.completeness && S.completeness !== 'complete'}<p class="callout warn" role="note">This answer is {S.completeness}. A target missing here is unknown, not absent.</p>{/if}
<TodoRail of={{ name: `${S.svc} in ${S.env}`, scope: { service: S.svc, env: S.env }, keep: (x) => x.svc === S.svc && (!x.env || x.env === S.env) }}>{#snippet acts()}
<!-- operations live here only (#600 M16 phase 7), in the rail beside the model: the service's consumers and the offerings it claims feed their facts -->
<OpsGroup bind:this={ops} svc={S.svc} env={S.env} frozen={S.frozen} owner={svc?.team || ''} bgMore claims={[...new Set((svc?.claims ?? []).map((c) => c.offering))]} />
{#if !S.targets}<p class="more" data-st-targets-unknown>Pacto cannot tell where this Stage is placed, so it cannot say who approves it.</p>{:else if S.targets.length}<section id="st-auto" aria-labelledby="st-auto-h"><h3 id="st-auto-h" class="h4" tabindex="-1">Who approves</h3>{#if whoSaid}<p class="more" data-who-gate>{whoSaid}</p>{/if}{#each S.targets as t (t.ns + t.stage)}<div class="actions wa-seg" role="group" aria-label="Who approves {t.stage}{S.targets.length > 1 ? ` (${t.label})` : ''}" data-wa={t.stage}>{#each WHO as [lv, l], i (lv)}{@const cur = t.level === lv || (lv === 'advise' && t.level === 'observe')}{#if cur}<!-- R9-05: the current choice is pressed, never a disabled control with no reason --><button type="button" class="btn sm segb primary" aria-pressed="true" data-wa-cur>{l}</button>{:else}<!-- R11-16 (RC02): each choice is the one action component, so a person who may not change it reads why, who can and the ask beside the group, once --><Act action={{ act: `raise:${t.ns}/${t.stage}:${lv}`, ref: stageRef, off: t.level ? '' : `Pacto could not read who approves ${t.stage}, so it offers no change.` }} class="btn sm segb" aria-pressed="false" whyId="wa-why-{t.ns}-{t.stage}" whyShared={i !== WHO.findIndex(([x]) => !(t.level === x || (x === 'advise' && t.level === 'observe')))}>{l}</Act>{/if}{/each}</div>{/each}</section>{/if}
{/snippet}{#snippet drawing()}<Fig iso={svc ? { label: `${svc.name} along its Stages`, build: () => stagesScene(svc) } : null} question="What flows into {S.env}, and where does it go?" answer={`${S.running ? `Running ${S.running}; each placed target shows its own state.` : 'Each placed target shows its own state.'}${S.progress ? ' ' + S.progress : ''}`}><Focus spec={focus} /></Fig>{/snippet}</TodoRail>
<div class="folds"><Fold id="st-rules" title="Rules for this Stage">{#snippet summary()}{[S.budget ? `error budget ${S.budget}` : '', services.length ? 'extra gates added by the service' : 'no extra gate added by the service'].filter(Boolean).join(' · ')}{/snippet}<ul class="rows">{#each services as g (`${g.type}|${g.name ?? ""}|${g.block ?? ""}`)}<li><span class="t1">{gateName(g.type)}</span><span class="s">{g.rule}</span></li>{/each}{#each after as g (`${g.type}|${g.name ?? ""}|${g.block ?? ""}`)}<li><span class="t1">{gateName(g.type)}</span><span class="s">After release: {g.rule}</span></li>{/each}{#if S.values}<li><span class="t1">Values</span><span class="s"><span class="cp"><span class="mono" title="{S.values} {S.pointer}">{S.values}</span><button type="button" class="cpb" data-copy="{S.values} {S.pointer}" aria-label="Copy {S.values} {S.pointer}" onclick={() => copyText(`${S.values} ${S.pointer}`, 'Copied')}>⧉</button></span></span></li>{/if}</ul></Fold></div>
{#if gates.length}<section class="sec" aria-labelledby="st-pg-h"><h2 id="st-pg-h" class="h4">Gates on the way into {S.env} <span class="more">each with its result now, as a change's decision lists them</span></h2><Checklist checks={gates} step="{S.svc}/{S.env}" />{#if SG.state === 'known'}<p class="more" {...figAttrs('step.checksPlatform', `${S.svc}/${S.env}`)}>The platform map sets <FactFig f={SG} /> on this step{SG.total ? `: ${SG.rows.join(', ')}` : ''}.</p>{/if}<p class="more"><a href={PATH_HREF}>Edit the platform's gates in Path to production</a></p></section>{/if}
{#if PA.state === 'known'}<p class="more" data-stage-may {...figAttrs('person.actions', `${S.svc}/${S.env}`)}>You may ask for {PA.rows.length ? PA.rows.join(', ') : 'nothing here'}{PR.state === 'loading' ? '; …' : PR.state !== 'known' ? '; what you may not ask for is unknown' : PR.rows.length ? `; not ${PR.rows.join('; ')}` : ''}.</p>{/if}
<div class="folds"><Fold id="st-hist" title="Promotions">{#snippet summary()}<FactFig f={PM} /> the cluster still lists{S.running ? `, up to ${S.running}` : ''} · <FactFig f={PX} bare /> failed or refused{/snippet}<FactList k="stage.promotions" at={{ object: `${S.svc}/${S.env}` }} {per} page="shp" label="promotions" cls="plist">{#snippet row(r)}{@const op = rowText(r)}{@const h = S.hist.find((x) => x.op === op)}{#if h}<li><span class="k">{h.rollback ? 'rolled back to ' : ''}<a href="{detailHref('svc', S.svc)}">{h.ver}</a></span><span><Sw status={outcomeTone(h.outcome)} word={h.outcome || 'in progress'} /></span><span>{h.by === 'automatic' ? 'automatic' : `by ${actorWord(h.by)}`}</span><span class="more">{h.date}</span></li>{:else}<li><span class="k">{op}</span></li>{/if}{/snippet}{#snippet none()}<Empty title="No promotion recorded here yet" why="This Stage has moved no version into {S.env} since the cluster started listing them." act={{ label: 'Open the Audit log', href: hrefFor('/audit', { obj: S.svc, env: S.env, show: 'all' }) }} />{/snippet}</FactList></Fold></div>
<Metrics service={S.svc} env={S.env} label="{S.svc} in {S.env}" />
<AuditSection read objs={[S.svc]} ref="stage/{S.svc}/{S.env}" label="{S.svc} in {S.env}" env={S.env} />
<Cli s="pacto delivery status --service {S.svc}" mcp="pacto_delivery_status, pacto_delivery_history" />
{/if}
