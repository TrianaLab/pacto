<script lang="ts">
  import { wordOf } from '../../data/states.ts';
  import Act from '../../kit/Act.svelte';
  import NotFound from '../../kit/NotFound.svelte';
  import Acts from '../../kit/Acts.svelte';
  import { objRef, teamRef, actMay, when } from '../../kit/acting.ts';
  import { DAY2 } from '../entity/OpsGroup.svelte';
  // viewDecision (#600 M16 phase 8): one decision. Why it waits in one sentence, Reject and Approve, the gates it rests
  // on (the same Checklist the confirm step draws), what runs now and who proposed it, where it is on its ladder, what
  // happens after Approve and the machine strings under Details. Approve, Reject and Withdraw go through the kit's
  // confirm and undo window; the apiserver decides, and a person-only refusal opens the prompt that prepares it.
  import Crumb from '../../kit/Crumb.svelte';
  import { localStamp, decisionHref, andList } from '../../kit/kit.ts';
  import { serviceParts } from '../../data/flows/reads.ts';
  import type { Stack } from '../../data/api/entity.ts';
  import { objectAuditHref } from '../../data/ax/events.ts';
  import PageHeader from '../../PageHeader.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Station from '../../kit/Station.svelte';
  import Checklist from '../../kit/Checklist.svelte';
  import Approvers from '../../kit/Approvers.svelte';
  import Cli from '../../kit/Cli.svelte';
  import SignsFor from '../../kit/SignsFor.svelte';
  import ChangeSum from '../../kit/ChangeSum.svelte';
  import { promptOf, decSpec } from '../../kit/prompts.ts';
  import type { CodeSpec } from '../../ui.svelte.ts';
  import { toYaml, type DecisionM } from '../../data/delivery.ts';
  import { recordedOutcome } from '../../data/flows/outcome.ts';
  import { hrefFor } from '../../router.ts';
  import { seg } from '../../data/urlParams.ts';
  let { D, id, team = '' }: { D: DecisionM | null; id: string; team?: string } = $props();
  // a decision is offered by the teams it is asked of (the served person.may answers for any of them), never the service's own
  const decider = $derived(D?.deciders?.length ? D.deciders.join(',') : team);
  const cmd = $derived(D ? D.cmd ?? `pacto delivery get ${D.name} -n ${D.ns}` : '');
  const spec = $derived(D && promptOf(decSpec({ title: D.title, ev: [...D.facts.map(([k, v]) => `${k}: ${v}`), ...(D.checks ?? []).map((c) => c.text)].join('; '), why: D.whyYou, act: D.acts[0]?.[0], outcome: D.acts[0]?.[1], cmd, mcp: D.op ? 'pacto_delivery_get' : 'pacto_delivery_inbox' })));
  // the Code view: the Operation as the server answered it. An Operation is a request, never desired state to compare
  // with what runs, so it claims no diff (W9 cold approver m3: a Held promote read "matches what runs: no diff")
  const code = $derived<CodeSpec | null>(D && (D.code ?? (D.op && { title: D.name, ref: `the Operation ${D.ns}/${D.name}`, ...(D.op.spec.intentDigest ? { digest: D.op.spec.intentDigest } : {}), cmd: `pacto delivery get ${D.name} -n ${D.ns}`, mcp: 'pacto_delivery_inbox', files: [{ name: `${D.name}.yaml`, kind: 'Operation', text: toYaml({ apiVersion: 'delivery.pacto.trianalab.io/v1', kind: 'Operation', metadata: { name: D.op.metadata.name, namespace: D.op.metadata.namespace }, spec: D.op.spec, status: { phase: D.op.status.phase, outcome: D.op.status.outcome, question: D.op.status.question } }).trimStart() }] })) || null);
  // Withdraw request in the delete-lifecycle dialog: plan, impact, the
  // change as Code, then the kit's confirm and undo window; the Operation is deleted (delivery-cancel) once the window ends.
  // cold test 16 C4: the gates' heading follows the decision's state, never the confirm step's words after it is decided
  // the gates' heading in the server's words for the decision's state (pkg/facts States decisionGates.state, RC06); the
  // step's summary line (step.* facts, the Stage's current evaluation) is drawn only while this change is what the Stage
  // waits on: once decided, the Stage judges another candidate, and a summary of that would contradict this list

  const GATES_SUB = (st: DecisionM['st']) => wordOf('decisionGates.state', st);
  const hhmm = $derived(D ? localStamp(D.asOf).slice(11) : '');
  // R10-09 (RC33): the exact object's records in this environment, the decision's own among them (never a free-text search)
  const audit = $derived(D ? objectAuditHref(D.svc, { env: D.env }) : '#/audit');
  // an operation is immutable once proposed (#600 M13c2): to change one, withdraw it and ask again; the service's day-2
  // dialog of the same type opens for the new request, on its Stage page (operations live there only, #600 M16 phase 7),
  // which supersedes the withdrawn one
  // W9 cold approver m9: every waiting decision's header carries More the same way: Withdraw when it applies to this
  // person, else the one line that says why it does not (the Act draws nothing for an action that does not apply)
  const withdrawable = $derived(!!D?.withdraw && !D.withdrawn && when(actMay(D.withdraw, objRef('service', D.svc), { phase: D.phase, by: D.by }), { loading: true, allowed: true, refused: (r) => !r.hidden }));
  const againOp = $derived(D?.op ? DAY2.find((o) => o[3] === D.op!.spec.type)?.[0] ?? '' : '');
  const again = $derived(againOp && D?.stageHref ? `${D.stageHref}?op=${againOp}` : '');
  // inside the Undo window the decision is said as made (flow audit C13): where it is now follows the verdict line, never
  // the read from before the click
  const approved = $derived(!!D && D.st === 'moving' && D.status.startsWith('Approved'));
  const rejected = $derived(!!D && D.status.startsWith('Rejected'));
  const now = $derived(!D ? '' : approved ? `${D.svc} ${D.ver} is approved: it moves into ${D.env} once the Undo window closes.` : rejected ? `${D.svc} ${D.ver} stays where it is: it does not go to ${D.env}.` : (D.next?.text ?? D.why));
  const where = $derived(!D ? [] : D.where.map((s) => (s.name === D.env && (approved || rejected) ? { ...s, sub: `${D.svc} ${D.ver}: ${approved ? 'approved, starting' : 'rejected'}` } : s)));
  // R7-07 (RC50): the decision as recorded (who, when and the reason typed in the confirm step), once it no longer waits
  const rec = $derived(D && D.st !== 'waiting' ? recordedOutcome(D.op?.status.approvals) : null);
  // #452 composable blocks: the provision's changes drawn under the heads the server folds the service into (fleet
  // ServiceParts), titled as it titles them; the parts two heads share apart, and a change of no part last. The page
  // looks each change up in the served parts and folds nothing itself. parts: undefined while reading, null for a
  // service nothing folds in, a string when the read failed (how the changes fold is then unknown)
  const changes = $derived(D?.op?.status.plan?.provision?.changes ?? []);
  let parts = $state<Stack | null | string | undefined>(undefined);
  $effect(() => { const svc = D?.svc; parts = undefined; if (svc && changes.length) void serviceParts(svc).then((p) => { if (svc === D?.svc) parts = p; }, (e: Error) => { if (svc === D?.svc) parts = e.message || 'the read failed'; }); });
  const stack = $derived(parts && typeof parts === 'object' ? parts : null);
  const byConf = $derived(new Map(changes.map((c) => [c.configuration, c])));
  const headOf = (h: NonNullable<Stack['heads']>[number]) => [h.configuration, ...(h.parts ?? []).map((p) => p.configuration)].flatMap((n) => byConf.get(n) ?? []);
  const sharedOf = $derived((stack?.shared ?? []).filter((x) => byConf.has(x.configuration)));
  const placed = $derived(new Set([...(stack?.heads ?? []).flatMap((h) => [h.configuration, ...(h.parts ?? []).map((p) => p.configuration)]), ...(stack?.shared ?? []).map((x) => x.configuration)]));
  const titleOf = (head: string) => stack?.heads?.find((h) => h.configuration === head)?.title ?? head;
  const composed = $derived(typeof parts === 'string' || !!(stack && (stack.heads?.length || stack.shared?.length || stack.unread)));
</script>

{#snippet stageLink()}{#if D?.stageHref}<p class="more" data-stage-link><a href={D.stageHref}>Open the Stage {D.svc} in {D.env}</a>: a Stage is one service in one environment, with its version, its gates and its history.</p>{/if}{/snippet}
{#if !D}<NotFound kind="Decision" name={id} back={['Delivery', '#/delivery']} />{:else}
<!-- cold test 16 C3: while it moves, what runs is not settled: the headline says it moves, and this line keeps to who proposed it -->
{@const line = D.facts.filter(([k]) => (k === 'Running now' && D.st !== 'moving') || k === 'Proposed by')}
<Crumb parts={[['Delivery', '#/delivery'], [D.title]]} />
<PageHeader title={D.title} asOf={D.asOf} {code} owner={team || undefined} verdict={D.waits || D.status} ask={spec}>
  {#snippet actions()}<Acts acts={D.acts.filter(([a]) => !a.startsWith('approve:'))} primary={false} ref={teamRef(decider)} phase={D.phase} by={D.by} />{/snippet}
  {#snippet primary()}<Acts acts={D.acts.filter(([a]) => a.startsWith('approve:'))} ref={teamRef(decider)} phase={D.phase} by={D.by} />{/snippet}
  {#snippet more()}{#if D.withdraw && !D.withdrawn}<Act action={{ act: D.withdraw, ref: objRef('service', D.svc), phase: D.phase, by: D.by }} class="ovm-i" data-del={D.withdraw}>Withdraw request</Act>{/if}{#if D.st === 'waiting' && !withdrawable}<p class="ovm-i more" data-withdraw-na>{D.by === 'pacto' ? 'Pacto proposed this change, so there is no request of yours to withdraw: Reject is what stops it.' : 'Withdraw is not offered to you on this change: Reject is what stops it.'}</p>{/if}{/snippet}
</PageHeader>
<!-- W9 (D9): the served warnings first, whatever the gates say; an advisory links the CVE page of its most severe id -->
{#if D.warnings?.length}<div class="callout warn" role="note" data-dec-warnings={D.warnings.length}><ul class="rows">{#each D.warnings as w, i (i)}<li data-dec-warning={w.kind} data-severity={w.severity}><span class="t1">{w.text}.{#if w.ids?.length}{' '}<a href={hrefFor(`/vulnerabilities/${seg(w.ids[0])}`)}>Open {w.ids[0]}</a>{/if}</span></li>{/each}</ul></div>{/if}
{#if D.signAs}<p class="more" data-sign-as>Will sign as {D.signAs}.</p>{/if}
{#if D.withdrawn}<p class="headline hl-warn del-st"><span class="g g-wait" aria-hidden="true">⧗</span> Withdrawn · {hhmm}{#if again}{' '}<Act action={{ op: againOp, ref: objRef('service', D.svc), what: D.svc }} class="btn sm" data-askagain="1" href={again}>Ask again with changes</Act>{/if}</p>{/if}
{#if D.asked}<section class="sec" aria-labelledby="dw-h" data-asked><h2 id="dw-h" class="h4">Who approves</h2><p class="more" data-rule>{D.asked.line[0].toUpperCase()}{D.asked.line.slice(1)}.</p><Approvers teams={D.asked.teams} me={D.asked.me} href={decisionHref(D.ns, D.name)} until={D.op?.status.times?.approvalDeadline ?? ''} waitKey="{D.ns}/{D.name}" /></section>{/if}
{#if rec && rec.text !== D.status}<p class="more" data-recorded={rec.decision}>{rec.text}</p>{/if}
{#if D.refused?.length}<div class="callout warn" role="note" data-refused={D.refused.length}><b>Refused on this change.</b><ul class="rows">{#each D.refused as x, i (i)}<li><span class="t1"><bdi>{x.who}</bdi> {x.code === 'AgentsMayNotApprove' ? 'tried to approve' : 'was refused'} · <time datetime={x.at}>{localStamp(x.at)}</time></span></li>{/each}</ul></div>{/if}
<!-- W9 cold approver M5: what the change itself is, in the promoter's diff words, and the change page that compares the versions and reads who breaks -->
{#if D.change}<section class="sec" aria-labelledby="dc-h" data-dec-change><h2 id="dc-h" class="h4">What changes</h2><p class="more">{D.change.said}.{#if D.change.href}{' '}<a href={D.change.href} data-dec-compare>Compare the versions and see who breaks</a>{/if}</p></section>{/if}
{#if D.move}<ChangeSum at={D.move} head="What it brings to {D.env}" />{/if}
{#if composed}<section class="sec" aria-labelledby="dp-h" data-provision><h2 id="dp-h" class="h4">What it provisions</h2>
  {#snippet one(c: (typeof changes)[number], tail = '')}<li data-prov={c.configuration}><span class="t1">{c.action[0].toUpperCase()}{c.action.slice(1)} <bdi>{c.configuration}</bdi></span><span class="s">{c.offering}{tail}</span></li>{/snippet}
  {#if typeof parts === 'string'}<p class="more" data-prov-unknown>Pacto could not read how {D.svc} folds its configurations, so these changes are listed apart: {parts}.</p>
  {:else if stack?.unread}<p class="more" data-prov-unknown>These groups are partial: {stack.unread}.</p>{/if}
  {#each stack?.heads ?? [] as h (h.configuration)}{@const cs = headOf(h)}{#if cs.length}<h3 class="h4 dp-head" data-prov-head={h.configuration}><bdi>{h.title}</bdi></h3><ul class="rows">{#each cs as c (c.configuration)}{@render one(c, c.configuration === h.configuration ? ' · the head' : '')}{/each}</ul>{/if}{/each}
  {#if sharedOf.length}<h3 class="h4 dp-head" data-prov-shared>Shared parts</h3><ul class="rows">{#each sharedOf as x (x.configuration)}{@render one(byConf.get(x.configuration)!, ` · shared by ${andList((x.heads ?? []).map(titleOf))}`)}{/each}</ul>{/if}
  {#if changes.some((c) => !placed.has(c.configuration))}<h3 class="h4 dp-head" data-prov-alone>Other changes</h3><ul class="rows">{#each changes.filter((c) => !placed.has(c.configuration)) as c (c.configuration)}{@render one(c)}{/each}</ul>{/if}
</section>{/if}
{#if D.checks?.length}<section class="sec" aria-labelledby="dg-h"><h2 id="dg-h" class="h4">Gates for this change <span class="more" data-gates-sub>{GATES_SUB(D.st)}</span></h2><Checklist checks={D.checks} step={D.st === 'waiting' ? `${D.svc}/${D.env}` : undefined} />{#if D.after}<p class="more" data-dec-after>{D.after}.</p>{/if}</section>{/if}
<!-- W9 cold approver m1: whom it affects is its own section, never folded into what happens after Approve -->
{#if D.impact}<section class="sec" aria-labelledby="di-h" data-dec-impact><h2 id="di-h" class="h4">Who it affects</h2><p class="more">{D.impact}</p></section>{/if}
{#if line.length}<p class="more" data-dec-line>{line.map(([k, v]) => (k === 'Running now' ? `Now running in ${D.env}: ${v}` : `Proposed by ${v}`)).join(' · ')}</p>{/if}
{#if where.length}<Fig question="Where is it now?" answer={now} key={false}><div class="flow">{#each where as s, k (s.name)}{#if k}<span class="arrow"></span>{/if}<Station name={s.name} sub={s.sub} state={s.state} />{/each}</div>{#if D.next?.href}<p class="actions"><a class="btn primary" href={D.next.href} data-dec-next="1">{D.next.label ?? 'Open the next decision'}</a></p>{/if}{@render stageLink()}</Fig>{:else}{@render stageLink()}{/if}
{#if D.acts.some(([a]) => a.startsWith('approve:'))}<section class="sec" aria-labelledby="da-h"><h2 id="da-h" class="h4">After Approve</h2><p class="more">Approve sends in 10 s, even if you leave, with Undo until then. <a href={audit}>See in Audit log</a></p></section>{:else if D.svc}<p class="more"><a href={audit}>See in Audit log</a></p>{/if}
<details class="md dec-det"><summary>Details</summary>{#if D.plan.length}<ul class="rows">{#each D.plan as x, i (i)}<li><span class="t1">{x}</span></li>{/each}</ul>{/if}<dl class="kvg dec-facts">{#each D.facts as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}{#if D.signsFor}<dt>Signs for</dt><dd><SignsFor s={D.signsFor} /></dd>{/if}</dl><p class="more" data-code={D.refusal || undefined}>{D.whyYou}</p>{#if code}<p class="more" data-dec-record>The whole request, as the cluster holds it, is under Code at the top of this page.</p>{/if}<Cli s={cmd} mcp={D.op ? 'pacto_delivery_get, pacto_delivery_explain' : 'pacto_delivery_inbox'} /></details>
{/if}
