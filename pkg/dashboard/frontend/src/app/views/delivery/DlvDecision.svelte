<script lang="ts">
  // The mockup's viewDecision (its decision-page wrapper): where the change sits on its ladder, the facts it rests on,
  // then the action, the facts right above the buttons. Approve, Hold and Withdraw go through the kit's confirm and
  // undo window; the apiserver decides, and a person-only refusal opens the prompt that prepares it for a person.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Station from '../../kit/Station.svelte';
  import Cli from '../../kit/Cli.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { promptOf, decSpec } from '../../kit/prompts.ts';
  import type { CodeSpec } from '../../ui.svelte.ts';
  import { toYaml, type DecisionM } from '../../data/api/delivery.ts';
  let { D, id }: { D: DecisionM | null; id: string } = $props();
  const spec = $derived(D && promptOf(decSpec({ title: D.title, ev: D.facts.map(([k, v]) => `${k}: ${v}`).join('; '), why: D.whyYou, act: D.acts[0]?.[0], outcome: D.acts[0]?.[1], cmd: `pacto delivery get ${D.name} -n ${D.ns}`, mcp: 'pacto_delivery_get' })));
  // the Code view: the Operation as the server answered it
  const code = $derived<CodeSpec | null>(D && { title: `Operation ${D.name}`, ref: `${D.ns}/${D.name}`, cmd: `pacto delivery get ${D.name} -n ${D.ns}`, mcp: 'pacto_delivery_inbox', files: [{ name: `${D.name}.yaml`, kind: 'Operation', text: toYaml({ apiVersion: 'delivery.pacto.trianalab.io/v1alpha1', kind: 'Operation', metadata: { name: D.op.metadata.name, namespace: D.op.metadata.namespace }, spec: D.op.spec, status: { phase: D.op.status.phase, outcome: D.op.status.outcome, question: D.op.status.question } }).trimStart(), nodiff: true }] });
  const G2: Record<string, [string, string]> = { waiting: ['acc', 'wait'], done: ['ok', 'ok'], failed: ['err', 'err'], moving: ['acc', 'run'] };
  const GL: Record<string, string> = { wait: '⧗', ok: '✓', err: '✕', run: '→' };
</script>

{#if !D}<div class="empty"><b>No decision {id}</b><a href="#/delivery">Back to Delivery</a></div>{:else}
<Crumb parts={[['Delivery', '#/delivery'], ['Needs you', '#/delivery'], [D.title]]} />
<PageHeader title={D.title} asOf={D.asOf} {code}>{#snippet actions()}{#if D.withdraw}<button type="button" class="btn ph-del" data-act={D.withdraw}>Withdraw request</button>{/if}{/snippet}</PageHeader>
<p class="purpose">One decision and what it does.</p>
<p class="headline hl-{G2[D.st][0]}"><span class="g g-{G2[D.st][1]}" aria-hidden="true">{GL[G2[D.st][1]]}</span> {D.status}</p>
<Fig question="Where is it now?" answer={D.why} key={false}><div class="flow">{#each D.where as s, k (s.name)}{#if k}<span class="arrow"></span>{/if}<Station name={s.name} sub={s.sub} state={s.state} />{/each}</div></Fig>
<section class="sec" aria-labelledby="df-h"><h2 id="df-h">What happens when you act</h2>{#if D.plan.length}<ul class="rows">{#each D.plan as x, i (i)}<li><span class="t1">{x}</span></li>{/each}</ul>{/if}<p><b>Impact.</b> {D.impact}</p><dl class="kvg dec-facts">{#each D.facts as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>{#if D.refusal}<div class="callout warn" role="note"><b class="mono">{D.refusal}</b> {D.whyYou}</div>{/if}<details class="md"><summary>Why you?</summary><p class="more">{D.whyYou}</p></details><div class="actions">{#each D.acts as [a, l], k (a)}<button type="button" class="btn{k === 0 ? ' primary' : ''}" data-act={a}>{l}</button>{/each}{#if D.breaks}<a class="btn" href={D.breaks}>Who breaks</a>{/if}{#if spec}<AgentPrompt {spec} />{/if}<a class="btn" href="#/delivery">Back to Delivery</a></div></section>
<Cli s="pacto delivery get {D.name} -n {D.ns}" mcp="pacto_delivery_get, pacto_delivery_approve" />
{/if}
