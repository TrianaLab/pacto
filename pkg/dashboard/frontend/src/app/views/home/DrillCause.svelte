<script lang="ts">
  import { objRef } from '../../kit/acting.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import Act from '../../kit/Act.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import { fact, factSaid, factMore } from '../../data/facts.registry.ts';

  import { human, identity } from '../../kit/human.ts';
  // The cause of one finding, open on arrival (#600 M15o): what is wrong in words, the evidence, the next step with the
  // command and the action that fixes it, the Agent prompt and the services it affects. The code is secondary text.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import FixFlow from '../../kit/FixFlow.svelte';
  import { attention } from '../../data/attention.svelte.ts';
  import { keepsText } from '../../data/verdict.ts';
  import Focus from '../../kit/Focus.svelte';
  import { asOfText, askedToFix } from '../../kit/kit.ts';
  import { pathOf } from '../../ui.svelte.ts';
  import { probSpec, promptOf } from '../../kit/prompts.ts';
  import { problemsOf, itemPk, type DrillFinding } from '../../data/shell/home.ts';
  import { causeOf, sentenceOf, addsNumbers, type AttItem } from './cause.ts';
  import { nextStepOf, checkStepOf, fixActionOf, stepActs, stepFirst } from '../../data/fix.ts';
  import { svcOf, findingName, drillKey, dimOf } from '../../data/shell/home.ts';
  import { teamKey } from '../../data/shell/identity.ts';
  import { withQ, plural } from '../../kit/kit.ts';
  import type { ProductNeighborhood } from '../../data/shell/types.ts';
  type Edge = NonNullable<ProductNeighborhood['edges']>[number];
  type Ref = { label: string; href: string };
  // kind: the entity kind of a drill on something that is no service; a source has no callers to name. owner: the team
  // asked to fix it (the finding's owner, else the service's)
  // checks: the conformance checks a drift item is the parent of (R5-15), each listed with its own fix
  // ownerSaid: false where the cause before it in the same list already says who fixes it (R18-26: said once per page)
  let { it, edges = [], callers = [], nbErr = false, find, checks = [], asOf = '', partial = false, impactHref, drawEvidence = true, kind, owner = '', ownerSaid = true }: {
    it: AttItem; edges?: Edge[]; callers?: Ref[] | null; nbErr?: boolean; find?: DrillFinding; checks?: DrillFinding[]; asOf?: string; partial?: boolean; impactHref: string; drawEvidence?: boolean; kind?: string; owner?: string; ownerSaid?: boolean;
  } = $props();
  const c = $derived(causeOf(it, edges));
  const svc = $derived(it.service || it.entity?.label || it.label);
  // a runtime drill's selected check is the cause: its observation in words, the attention item's next step
  const f0 = $derived(find);
  // the prompt of the problem row this finding is (an info finding has no row: the generic one)
  const spec = $derived(promptOf(probSpec(problemsOf([{ ...it, severity: it.severity === 'info' ? 'warning' : it.severity }])[0])));
  const pk = $derived(itemPk(it));
  // the release it keeps waiting and the check that keeps it there, from the one attention answer Home's list draws
  const todo = $derived(attention()?.fix.find((x) => x.finding?.pk === pk));
  // the drill's own subject's owner first (the neighbourhood's focus service): a finding item's owner label can be another
  // entity's ('2 owners claim it' on a target), which made every check read one canned cause (W13)
  // R6-40 (RC38): the team said by its one identity name (commerce, never 'the commerce-team team')
  const who = $derived(teamKey(owner || it.owner || it.entity?.owner || '') || undefined);
  // the fix this drill offers in place, if any (W13 RC21): the editor on the field, an Accept range or the Fix flow. A next
  // step never points at a Fix the dialog does not draw; with none, it opens the service's editor (never this page again)
  // R10-05 (RC21): one fix action per finding (data/fix.ts fixActionOf), never two Fix controls side by side
  const act = $derived(fixActionOf(it, { verb: c.verb, pk, fixTo: c.fixTo, onEntity: !!kind }));
  const accept = $derived(act === 'accept');
  const fixHere = $derived(act !== '');
  // the one next-step rule (data/fix.ts nextStepOf), which every finding code and category resolves to a control that exists
  // R5-15: a selected conformance check opens its own fix (checkStepOf), a drift item its checks; never the generic step
  const step = $derived(f0 ? checkStepOf(f0, svcOf(it)) : nextStepOf(it, location.hash || '#' + pathOf()));
  const own = $derived(!!f0 || it.category === 'non-compliant');
  const nextTo = $derived(own ? step.href : c.fixTo || step.href);
  const nextSay = $derived(own || !c.next ? step.label : c.next);
  // the step asks an operation of its reader: the served next action names one (its verb), else the step's own flow opens one
  const nextActs = $derived(own || !c.next ? stepActs(step) : !!c.verb || stepActs(step));
  const kids = $derived(f0 ? [] : checks.filter((x) => !it.entity?.key || x.target === it.entity.key));
  const kidHref = (x: DrillFinding) => withQ(pathOf(), { drill: drillKey(svcOf(it), dimOf('non-compliant')), dp: 'fleet,svc', df: String(checks.indexOf(x)), dk: '' });
  // a selected check names its own place and observer: the attention item's would describe another target
  const facts = $derived(f0 ? c.facts.filter(([k]) => k !== 'Where' && k !== 'Seen by') : c.facts);
  const why = $derived(f0?.message ? sentenceOf(f0.message) : c.sentence);
  // the check that keeps the release waiting, unless it only repeats the figures the cause just gave (R6-15)
  const keepsWhy = $derived(todo?.finding?.waits?.why && addsNumbers(why, todo.finding.waits.why) ? todo.finding.waits.why : '');
</script>

<section class="dcause sev-{it.severity}" aria-label="Cause: {findingName(it)}">
  <h3>{c.title}</h3>
  <p class="dc-why" title={why}>{why}</p>
  {#if !kind}<p class="dc-keeps" data-keeps>{todo?.keeps ?? keepsText(null)}{#if keepsWhy}: <b>{keepsWhy}</b>{/if}</p>{/if}
  {#if ownerSaid}<p class="dc-owner">{askedToFix(who)}</p>{/if}
  <!-- V16: the next step opens the fix (the editor on the field, or the fix flow below), never a link back to this page -->
  {#if nextSay}<p class="dc-next"><b>Next step:</b> <a href={nextTo} data-dc-next data-flow={step.flow} data-next-role={nextActs ? 'act' : 'look'}>{nextSay}</a>{#if c.cli && !c.next.includes(c.cli)}{' '}<span class="more">(Ask an agent carries the command)</span>{/if}.</p>{:else}<p class="dc-next more">Pacto names no next step for this finding. {#if fixHere}Fix below changes it, or{:else}<a href={nextTo} data-dc-next data-next-role={stepActs(step) ? 'act' : 'look'}>{step.label}</a>, or{/if} Ask an agent shows what can be done.</p>{/if}
  {#if kids.length}<ul class="dc-kids" aria-label="Failing conformance checks">{#each kids as x, i (i)}{@const l = checkStepOf(x, svcOf(it)).label}<li><a href={kidHref(x)} data-dc-check={x.code}>{sentenceOf(x.message || human(x.code))}</a> <span title={stepFirst(l) === l ? undefined : l}>{stepFirst(l)}.</span></li>{/each}</ul>{/if}
  {#if drawEvidence && c.evidence}<Focus spec={c.evidence} fit />{/if}
  {#if f0}<dl class="kvg"><dt>Where</dt><dd>{f0.env || 'an unnamed environment'}</dd>{#if f0.path}<dt>Contract path</dt><dd class="mono">{f0.path}</dd>{/if}{#if f0.by || f0.at}<dt>Observed</dt><dd>{f0.by ? `by ${identity(f0.by)}` : 'by a check that does not name itself'}{#if f0.at}, as of {asOfText(f0.at)}{/if}</dd>{/if}<dt>Check</dt><dd class="dc-code">{human(f0.code)}</dd></dl>{/if}
  <div class="dc-acts">
    {#if act === 'accept'}<Act action={{ act: `accept:${pk}`, ref: objRef('service', svc) }} class="btn sm primary">Accept range</Act>
    {:else if act === 'line'}<FixFlow {it} />
    <!-- R17-09 (RC21): one action per landing: the Fix button only where it opens something the next step does not -->
    {:else if act === 'editor' && !(nextSay && c.fixTo === nextTo)}<a class="btn sm primary" href={c.fixTo} data-dc-fix="1">Fix it in the contract editor</a>{/if}
    <AgentPrompt {spec} />
  </div>
  {#if !kind || kind === 'external'}<p class="more">Affects: {#if nbErr}unknown, Pacto could not read who calls {svc}{:else if !callers}<span {...figAttrs('service.callers', svc)}><FactFig f={fact('service.callers', { object: svc })} /></span>{:else if callers.length}<span {...figAttrs('service.callers', svc)}><FactFig f={fact('service.callers', { object: svc })} /></span>{:else}no caller Pacto sees{/if}{#if c.provider}; the dependency on {c.provider}{/if}.</p>{/if}
  {#if callers?.length}<ul class="dc-aff">{#each callers.slice(0, 6) as r (r.label)}<li><a href={r.href}>{r.label}</a></li>{/each}{#if callers.length > 6}{@const FC = fact('service.callers', { object: svc })}<li><a href={impactHref}>{FC.state === 'known' ? plural(factMore(FC, 6), 'more caller') : `More callers: ${factSaid(FC)}`}</a></li>{/if}</ul>{/if}
  {#if asOf}<p class="more">As of {asOfText(asOf)}{partial ? '; partial, so a missing item is unknown' : ''}.</p>{/if}
  <details class="dc-more"><summary>More details</summary><dl class="kvg">{#each facts as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}<dt>Check</dt><dd class="dc-code">{c.code ? human(c.code) : 'not named'}</dd></dl></details>
</section>
