<script module lang="ts">
  // viewStage (#600, phase M8): one service in one environment. Where its changes come from, where it is
  // placed and each target's own state, then its changes (promotions and rollbacks). Its Operations plan and propose a promotion, a
  // rollback or a day-2 operation on the Stage as you; its Agent prompt plans the same through pacto delivery plan. The page's data loads before it renders.
  import { readStage } from '../../data/api/delivery.ts';
  import { loadIso } from '../../data/api/entity.ts';
  import PageHeader from '../../PageHeader.svelte';
  import type { Route } from '../../router.ts';
  export async function load(r: Route): Promise<Record<string, unknown>> {
    const [S, svc] = await Promise.all([readStage(r.seg[1] ?? '', r.seg[2] || 'production'), loadIso(r.seg[1] ?? '')]);
    return { S, svc };
  }
</script>

<script lang="ts">
  import NotFound from '../../kit/NotFound.svelte';
  import Fold from '../../kit/Fold.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus, { type FocusSpec } from '../../kit/Focus.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table from '../../kit/Table.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { actorWord } from '../../../lib/format.ts';
  import Pager from '../../kit/Pager.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import OpsGroup from '../entity/OpsGroup.svelte';
  import SvcLadder from '../entity/SvcLadder.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  import { copyText } from '../../ui.svelte.ts';
  import { G, plural, detailHref, pageParam } from '../../kit/kit.ts';
  import { levelWords, outcomeTone } from '../../data/api/delivery.ts';
  import { advIds } from '../../kit/vocab.ts';
  import type { StageM, Promo } from '../../data/api/delivery.ts';
  import { stagesScene } from '../../iso/scenes.ts';
  import { envHref } from './delivery.ts';
  import { gateName } from '../../kit/vocab.ts';
  import type { ServiceModel } from '../../data/api/entity.ts';
  let { S, svc = null, route }: { S: StageM; svc?: ServiceModel | null; route: Route } = $props();
  const spec = $derived(promptOf({ kind: 'Stage', name: `${S.svc} · ${S.env}`, goal: `Plan and request the promotion of ${S.svc} to ${S.env}`, ev: [`Running ${S.running || 'a version Pacto cannot name'} in ${S.env}`], codes: [], cmd: `pacto delivery plan --stage ${S.targets[0]?.stage ?? S.svc} -n ${S.targets[0]?.ns ?? 'default'}`, mcp: 'pacto_delivery_operation_plan, pacto_impact', steps: ['Run the impact from what runs to the candidate and list affected consumers.', 'If nothing breaks, request the promotion; the Stage gate and its approvers decide.', 'Never approve your own request or skip a gate.'] }));
  const focus = $derived<FocusSpec>({ center: { label: `${S.svc} → ${S.env}`, sub: S.life || (S.running ? `${S.running} applied` : 'version unknown'), tone: S.tone }, lt: 'Comes from', rt: 'Placed in',
    left: S.from ? [{ label: S.from.label, sub: S.from.sub, tone: 'ok', href: S.from.href, edge: { label: 'promotes' } }] : [],
    right: S.targets.map((t) => ({ label: t.label, sub: t.sub, tone: t.tone, edge: { label: t.tone === 'unknown' ? 'unknown' : 'applied', style: t.tone === 'unknown' ? 'dash' : 'solid' } })) });
  const per = 20;
  const pg = $derived(pageParam('shp', Math.ceil(S.hist.length / per), route.query));
  // the advisories a vulnerability gate holds this Stage on (#600 M15l), named by its refusal; each opens its exceptions
  const held = $derived(advIds(S.targets.map((t) => t.sub).join(' ')));
  const notOk = $derived(S.hist.filter((h) => outcomeTone(h.outcome) === 'err').length);
</script>

{#if !svc && !S.found && !S.hist.length}<NotFound kind="Stage" name="{S.svc} / {S.env}" back={['Delivery', '#/delivery']} />{:else}
<Crumb parts={[['Delivery', '#/delivery'], [S.env, envHref(S.env)], [`${S.svc} / ${S.env}`]]} />
<PageHeader title="{S.svc} → {S.env}" asOf={S.asOf} code={S.code} verdict={S.headline} owner={svc?.team || undefined} ask={spec}>{#snippet sub()}{S.running ? `running ${S.running}` : ''}{/snippet}</PageHeader>
{#if held.length}<p class="more" data-stexc>Held by {#each held as id, i (id)}{i ? ', ' : ''}<a href="#/vulnerabilities/{encodeURIComponent(id)}?do=exception">{id}</a>{/each}: open the advisory to add an exception or plan the upgrade.</p>{/if}
{#if S.budget}<p class="more" data-budget>{gateName('waves')}: error budget {S.budget} · <a href="#/delivery?focus=env:{encodeURIComponent(S.env)}" data-stgates>Change the gates into {S.env}</a></p>{/if}
{#if svc}<SvcLadder m={svc} here={S.env} />{/if}
{#if S.completeness && S.completeness !== 'complete'}<p class="callout warn" role="note">This answer is {S.completeness}. A target missing here is unknown, not absent.</p>{/if}
{#if S.targets.length}<section class="sec" id="st-auto" aria-labelledby="st-auto-h"><h2 id="st-auto-h" class="h4">Autonomy <span class="more">how far each Stage goes with no person</span></h2><ul class="rows">{#each S.targets as t (t.ns + t.stage)}<li><span class="t1">{t.stage}</span><span class="s">{t.level ? levelWords(t.level) : 'unknown: Pacto could not read its level'}</span><span class="actions">{#if t.up}<button type="button" class="btn sm" data-act={t.up}>Raise to {levelWords(t.up.slice(t.up.lastIndexOf(':') + 1))}</button>{/if}{#if t.down}<button type="button" class="btn sm" data-act={t.down}>Lower to {levelWords(t.down.slice(t.down.lastIndexOf(':') + 1))}</button>{/if}</span></li>{/each}</ul></section>{/if}
<Fig iso={svc ? { label: `${svc.name} along its Stages`, build: () => stagesScene(svc) } : null} question="What flows into {S.env}, and where does it go?" answer={`${S.running ? `Running ${S.running}; each placed target shows its own state.` : 'Each placed target shows its own state.'}${S.progress ? ' ' + S.progress : ''}`}><Focus spec={focus} /></Fig>
<!-- operations live here only (#600 M16 phase 7): the service's consumers and the offerings it claims feed their facts -->
<OpsGroup svc={S.svc} env={S.env} consumers={svc?.consumers.length} claims={[...new Set((svc?.claims ?? []).map((c) => c.offering))]} />
<div class="folds"><Fold id="st-hist" open title="History">{#snippet summary()}{plural(S.hist.length, 'change')}{S.running ? ` up to ${S.running}` : ''} · {notOk} failed or refused{/snippet}{#if S.hist.length}<ul class="plist" aria-label="promotions">{#each S.hist.slice((pg - 1) * per, pg * per) as h, i (i)}<li><span class="k">{h.rollback ? 'rolled back to ' : ''}<a href="{detailHref('svc', S.svc)}">{h.ver}</a></span><span><span class="stw"><span class="g g-{outcomeTone(h.outcome)}" aria-hidden="true">{G[outcomeTone(h.outcome)]}</span>{h.outcome || 'in progress'}</span></span><span>{h.by === 'automatic' ? 'automatic' : `by ${actorWord(h.by)}`}</span><span class="more">{h.date}</span></li>{/each}</ul><Pager k="shp" n={S.hist.length} {per} p={pg} label="promotions" />{:else}<p class="more">No promotion recorded here yet.</p>{/if}</Fold><Fold id="st-val" title="Values">{#snippet summary()}{S.values ? `${S.values}, ${S.from?.href ? `same artifact ${S.from.label} verified` : 'the artifact this Stage runs'}` : 'no values file read'}{/snippet}{#if S.values}<span class="cp"><span class="mono" title="{S.values} {S.pointer}">{S.values}</span><button type="button" class="cpb" data-copy="{S.values} {S.pointer}" aria-label="Copy {S.values} {S.pointer}" onclick={() => copyText(`${S.values} ${S.pointer}`, 'Copied')}>⧉</button></span>{:else}<p class="more">The applier of {S.svc} in {S.env} reports no values file Pacto can read, so which values it applies is unknown.</p>{/if}</Fold></div>
<Tv n={S.hist.length}><Table cols={[{ l: 'Version', w: '20%', v: (h: Promo) => (h.rollback ? 'rolled back to ' : '') + h.ver }, { l: 'Outcome', w: '20%', v: (h: Promo) => h.outcome || 'in progress' }, { l: 'Decided by', w: '35%', v: (h: Promo) => h.by }, { l: 'Date', w: '25%', v: (h: Promo) => h.date }]} rows={S.hist} label="Promotions" page={+(route.query.get('page') || 1)} /></Tv>
<AuditSection read objs={[S.svc]} ref="stage/{S.svc}/{S.env}" label="{S.svc} in {S.env}" env={S.env} />
<Cli s="pacto delivery status --service {S.svc}" mcp="pacto_delivery_status, pacto_delivery_history" />
{/if}
