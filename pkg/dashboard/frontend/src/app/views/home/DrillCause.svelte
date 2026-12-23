<script lang="ts">
  import { human, identity } from '../../kit/human.ts';
  // The cause of one finding, open on arrival (#600 M15o): what is wrong in words, the evidence, the next step with the
  // command and the action that fixes it, the Agent prompt and the services it affects. The code is secondary text.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import FixFlow from '../../kit/FixFlow.svelte';
  import { attention } from '../../data/attention.svelte.ts';
  import { keepsText } from '../../data/verdict.ts';
  import Focus from '../../kit/Focus.svelte';
  import { asOfText, plural, askedToFix } from '../../kit/kit.ts';
  import { pathOf } from '../../ui.svelte.ts';
  import { svcLink } from '../../kit/selection.ts';
  import { probSpec, promptOf } from '../../kit/prompts.ts';
  import { problemsOf, itemPk, type DrillFinding } from '../../data/api/home.ts';
  import { causeOf, sentenceOf, type AttItem } from './cause.ts';
  import { fixLineOf, nextStepOf } from '../../data/fix.ts';
  import type { ProductNeighborhood } from '../../../lib/api.ts';
  type Edge = NonNullable<ProductNeighborhood['edges']>[number];
  type Ref = { label: string };
  // kind: the entity kind of a drill on something that is no service; a source has no callers to name. owner: the team
  // asked to fix it (the finding's owner, else the service's)
  let { it, edges = [], callers = [], nbErr = false, find, asOf = '', partial = false, impactHref, drawEvidence = true, kind, owner = '' }: {
    it: AttItem; edges?: Edge[]; callers?: Ref[]; nbErr?: boolean; find?: DrillFinding; asOf?: string; partial?: boolean; impactHref: string; drawEvidence?: boolean; kind?: string; owner?: string;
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
  const who = $derived(owner || it.owner || it.entity?.owner);
  // the fix this drill offers in place, if any (W13 RC21): the editor on the field, an Accept range or the Fix flow. A next
  // step never points at a Fix the dialog does not draw; with none, it opens the service's editor (never this page again)
  const accept = $derived(c.verb === 'accept' && pk.startsWith('range'));
  const fixHere = $derived(!!c.fixTo || accept || (!kind && !!fixLineOf(it)));
  // the one next-step rule (data/fix.ts nextStepOf), which every finding code and category resolves to a control that exists
  const step = $derived(nextStepOf(it, '#' + pathOf()));
  const nextTo = $derived(c.fixTo || step.href);
  // a selected check names its own place and observer: the attention item's would describe another target
  const facts = $derived(f0 ? c.facts.filter(([k]) => k !== 'Where' && k !== 'Seen by') : c.facts);
  const why = $derived(f0?.message ? sentenceOf(f0.message) : c.sentence);
</script>

<section class="dcause sev-{it.severity}" aria-label="Cause: {it.summary || it.label}">
  <h3>{c.title}</h3>
  <p class="dc-why" title={why}>{why}</p>
  {#if !kind}<p class="dc-keeps" data-keeps>{todo?.keeps ?? keepsText(null)}{#if todo?.finding?.waits?.why}: <b>{todo.finding.waits.why}</b>{/if}</p>{/if}
  <p class="dc-owner">{askedToFix(who)}</p>
  <!-- V16: the next step opens the fix (the editor on the field, or the fix flow below), never a link back to this page -->
  {#if c.next}<p class="dc-next"><b>Next step:</b> <a href={nextTo} data-dc-next>{c.next}</a>{#if c.cli && !c.next.includes(c.cli)}{' '}<span class="more">(Ask an agent carries the command)</span>{/if}.</p>{:else}<p class="dc-next more">Pacto names no next step for this finding. {#if fixHere}Fix below changes it, or{:else}<a href={nextTo} data-dc-next>{step.label}</a>, or{/if} Ask an agent shows what can be done.</p>{/if}
  {#if drawEvidence && c.evidence}<Focus spec={c.evidence} fit />{/if}
  {#if f0}<dl class="kvg"><dt>Where</dt><dd>{f0.env || 'an unnamed environment'}</dd>{#if f0.path}<dt>Contract path</dt><dd class="mono">{f0.path}</dd>{/if}{#if f0.by || f0.at}<dt>Observed</dt><dd>{f0.by ? `by ${identity(f0.by)}` : 'by a check that does not name itself'}{#if f0.at}, as of {asOfText(f0.at)}{/if}</dd>{/if}<dt>Check</dt><dd class="dc-code">{human(f0.code)}</dd></dl>{/if}
  <div class="dc-acts">
    {#if c.fixTo}<a class="btn sm primary" href={c.fixTo} data-dc-fix="1">Fix</a>{/if}
    {#if accept}<button type="button" class="btn sm primary" data-act="accept:{pk}">Accept range</button>
    {:else if !kind}<FixFlow {it} />{/if}
    <AgentPrompt {spec} />
  </div>
  {#if !kind || kind === 'external'}<p class="more">Affects: {#if nbErr}unknown, Pacto could not read who calls {svc}{:else if callers.length}{plural(callers.length, 'caller')}{:else}no caller Pacto sees{/if}{#if c.provider}; the dependency on {c.provider}{/if}.</p>{/if}
  {#if callers.length}<ul class="dc-aff">{#each callers.slice(0, 6) as r (r.label)}<li><a href={svcLink({ name: r.label })}>{r.label}</a></li>{/each}{#if callers.length > 6}<li><a href={impactHref}>{callers.length - 6} more</a></li>{/if}</ul>{/if}
  {#if asOf}<p class="more">As of {asOfText(asOf)}{partial ? '; partial, so a missing item is unknown' : ''}.</p>{/if}
  <details class="dc-more"><summary>More details</summary><dl class="kvg">{#each facts as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}<dt>Code</dt><dd class="dc-code mono">{c.code || 'none'}</dd></dl></details>
</section>
