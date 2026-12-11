<script lang="ts">
  import NotFound from '../../kit/NotFound.svelte';
  import { DAY2 } from '../entity/OpsGroup.svelte';
  // viewDecision (its decision-page wrapper): where the change sits on its ladder, the facts it rests on,
  // then the action, the facts right above the buttons. Approve, Hold and Withdraw go through the kit's confirm and
  // undo window; the apiserver decides, and a person-only refusal opens the prompt that prepares it for a person.
  import Crumb from '../../kit/Crumb.svelte';
  import { localStamp } from '../../kit/kit.ts';
  import PageHeader from '../../PageHeader.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Station from '../../kit/Station.svelte';
  import Checklist from '../../kit/Checklist.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { promptOf, decSpec } from '../../kit/prompts.ts';
  import type { CodeSpec } from '../../ui.svelte.ts';
  import { toYaml, type DecisionM } from '../../data/api/delivery.ts';
  let { D, id, team = '' }: { D: DecisionM | null; id: string; team?: string } = $props();
  const cmd = $derived(D ? D.cmd ?? `pacto delivery get ${D.name} -n ${D.ns}` : '');
  const spec = $derived(D && promptOf(decSpec({ title: D.title, ev: [...D.facts.map(([k, v]) => `${k}: ${v}`), ...(D.checks ?? []).map((c) => c.text)].join('; '), why: D.whyYou, act: D.acts[0]?.[0], outcome: D.acts[0]?.[1], cmd, mcp: D.op ? 'pacto_delivery_get' : 'pacto_delivery_inbox' })));
  // the Code view: the Operation as the server answered it
  const code = $derived<CodeSpec | null>(D && (D.code ?? (D.op && { title: D.name, ref: `the Operation ${D.ns}/${D.name}`, ...(D.op.spec.intentDigest ? { digest: D.op.spec.intentDigest } : {}), cmd: `pacto delivery get ${D.name} -n ${D.ns}`, mcp: 'pacto_delivery_inbox', files: [{ name: `${D.name}.yaml`, kind: 'Operation', text: toYaml({ apiVersion: 'delivery.pacto.trianalab.io/v1', kind: 'Operation', metadata: { name: D.op.metadata.name, namespace: D.op.metadata.namespace }, spec: D.op.spec, status: { phase: D.op.status.phase, outcome: D.op.status.outcome, question: D.op.status.question } }).trimStart(), nodiff: true }] })) || null);
  // Withdraw request in the delete-lifecycle dialog: plan, impact, the
  // change as Code, then the kit's confirm and undo window; the Operation is deleted (delivery-cancel) once the window ends.
  const hhmm = $derived(D ? localStamp(D.asOf).slice(11) : '');
  const G2: Record<string, [string, string]> = { waiting: ['acc', 'wait'], done: ['ok', 'ok'], failed: ['err', 'err'], moving: ['acc', 'run'] };
  const GL: Record<string, string> = { wait: '⧗', ok: '✓', err: '✕', run: '→' };
  // an operation is immutable once proposed (#600 M13c2): to change one, withdraw it and ask again; the service's day-2
  // dialog of the same type opens for the new request, on its Stage page (operations live there only, #600 M16 phase 7),
  // which supersedes the withdrawn one
  const again = $derived.by(() => { const id = D?.op ? DAY2.find((o) => o[3] === D.op!.spec.type)?.[0] : ''; return id && D?.stageHref ? `${D.stageHref}?op=${id}` : ''; });
</script>

{#if !D}<NotFound kind="Decision" name={id} back={['Delivery', '#/delivery']} />{:else}
<Crumb parts={[['Delivery', '#/delivery'], ['Needs you', '#/delivery'], [D.title]]} />
<PageHeader title={D.title} asOf={D.asOf} {code} owner={team || undefined} ask={spec}>{#snippet actions()}{#if D.withdraw && !D.withdrawn}<button type="button" class="btn ph-del" data-del={D.withdraw} data-act={D.withdraw}>Withdraw request</button>{/if}{/snippet}</PageHeader>
{#if D.withdrawn}<p class="headline hl-warn del-st"><span class="g g-wait" aria-hidden="true">⧗</span> Withdraw request: done · {hhmm}{#if again} <a class="btn sm" data-askagain="1" href={again}>Ask again with changes</a>{/if}</p>{/if}
<p class="purpose">One decision and what it does.</p>
<p class="headline hl-{G2[D.st][0]}"><span class="g g-{G2[D.st][1]}" aria-hidden="true">{GL[G2[D.st][1]]}</span> {D.status}</p>
{#if D.refused?.length}<div class="callout warn" role="note" data-refused={D.refused.length}><b>Refused on this change.</b><ul class="rows">{#each D.refused as x, i (i)}<li><span class="t1"><bdi>{x.who}</bdi> {x.code === 'AgentsMayNotApprove' ? 'tried to approve' : 'was refused'} · <time datetime={x.at}>{localStamp(x.at)}</time></span>{#if x.code}<span class="more mono">{x.code}</span>{/if}</li>{/each}</ul></div>{/if}
<Fig question="Where is it now?" answer={D.why} key={false}><div class="flow">{#each D.where as s, k (s.name)}{#if k}<span class="arrow"></span>{/if}<Station name={s.name} sub={s.sub} state={s.state} />{/each}</div>{#if D.stageHref}<p class="more"><a href={D.stageHref}>Open the Stage {D.svc} → {D.env}</a></p>{/if}</Fig>
<section class="sec" aria-labelledby="df-h"><h2 id="df-h">What happens when you act</h2>{#if D.plan.length}<ul class="rows">{#each D.plan as x, i (i)}<li><span class="t1">{x}</span></li>{/each}</ul>{/if}<p><b>Impact.</b> {D.impact}</p><dl class="kvg dec-facts">{#each D.facts as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>{#if D.checks?.length}<h3 class="h4">Gates</h3><Checklist checks={D.checks} />{/if}{#if D.refusal}<div class="callout warn" role="note"><b class="mono">{D.refusal}</b> {D.whyYou}</div>{/if}<details class="md"><summary>Why you?</summary><p class="more">{D.whyYou}</p></details><div class="actions">{#each D.acts as [a, l], k (a)}<button type="button" class="btn{k === 0 ? ' primary' : ''}" data-act={a}>{l}</button>{/each}{#if D.breaks}<a class="btn" href={D.breaks}>Who breaks</a>{/if}<a class="btn" href="#/delivery">Back to Delivery</a></div></section>
<Cli s={cmd} mcp={D.op ? 'pacto_delivery_get, pacto_delivery_explain' : 'pacto_delivery_inbox'} />
{/if}
