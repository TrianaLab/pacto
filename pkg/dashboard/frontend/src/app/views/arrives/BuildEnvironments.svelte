<script lang="ts">
  import { untrack } from 'svelte';
  import { refusalOf, type Refusal } from '../../data/errors.ts';
  import PageHeader from '../../PageHeader.svelte';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  // #/build/environments, viewLadderEditor() (#600, M10b): the combined graph of the draft (the same layered
  // graph Delivery draws), one card per ladder with its path to reorder, extend or trim, one card per environment, how
  // Delivery groups targets, and the ladder's history. Step 3 plans the draft's declarations through POST /api/block/plan
  // and shows what changes and every refusal as it comes; step 4 publishes the reviewed plan through /api/block/publish.
  // A step that would break the graph is refused at the field with its code and never enters the draft.
  import HlYaml from './HlYaml.svelte';
  import { fcSize } from './arrives.ts';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Cli from '../../kit/Cli.svelte';
  import LgMap from '../delivery/LgMap.svelte';
  import KdHist from '../offerings/KdHist.svelte';
  import GateDialog from '../delivery/GateDialog.svelte';
  import EnvPanel from '../delivery/EnvPanel.svelte';
  import LadderPanel from '../delivery/LadderPanel.svelte';
  import { ladderHrefOf } from '../../data/api/delivery.ts';
  import { plural, withQ, pathOf } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { openDialog } from '../../ui.svelte.ts';
  import { TG_KEY, tgPref } from '../delivery/delivery.ts';
  import { api, type DeliveryInbox } from '../../../lib/api.ts';
  import type { Gate, Rung, ClusterLabels } from '../../data/api/delivery.ts';
  import { readLabelKeys, CF_STEPS, edLoad, edNewLadder, edSave, edAddEnv, edFrom, edErrors, edDiff, edGraph, edPlacements, edCode, edSaveCode, mapYaml, ladderChange, readClusterNames, readClusterLabels, readEnvOfferings, selMatch, slugName, type EdDraft, type PlatformMap } from '../../data/api/arrives.ts';
  import { MAP_WORDS } from '../../kit/vocab.ts';
  import type { Route } from '../../router.ts';

  let { route, map = null, ladder = null }: { route: Route; map?: PlatformMap; ladder?: DeliveryInbox['ladder'] | null } = $props();
  // the installation ladder's open proposal: its decision page confirms it
  const proposed = $derived(ladder && !ladder.unread && ladder.proposal?.length ? { names: ladder.proposal.map((r) => r.name).join(', '), href: ladderHrefOf(ladder) } : null);
  const NAME = 'platform-map';
  const step = $derived(Math.max(2, Math.min(4, Number(route.query.get('step')) || 2)));
  const code = $derived(route.query.get('code') === '1');
  const go = (q: Record<string, string>) => (location.hash = withQ(pathOf(), q));

  let d = $state<EdDraft>({ envs: [], ladders: [] });
  $effect.pre(() => { if (map) d = edLoad(map); });
  const nm = (id: string) => d.envs.find((e) => e.id === id)?.name ?? id;
  const G = $derived(map ? edGraph(map, d) : null);
  const errs = $derived(map ? edErrors(d, map) : []);
  const diff = $derived(map ? edDiff(map, d) : []);
  const yaml = $derived(G ? mapYaml(G, d) : '');
  let codeSrc = $state<string | null>(edCode());
  const src = $derived(codeSrc ?? yaml);

  function edit(fn: (x: EdDraft) => void, focus?: string) {
    const x = $state.snapshot(d) as EdDraft; fn(x); d = x; edSave(x); codeSrc = null; flow.reset(); unErr = null;
    if (focus) requestAnimationFrame(() => document.querySelector<HTMLElement>(focus)?.focus());
  }
  const slug = (v: string) => v.trim().toLowerCase().replace(/[^a-z0-9-]/g, '-');
  function newLadder() { let id = ''; edit((x) => { id = edNewLadder(x); }); requestAnimationFrame(() => document.querySelector<HTMLElement>(`[data-ld-name="${id}"]`)?.focus()); }
  // New ladder from anywhere (the Build map, the Create menu, the chooser, the palette) arrives as ?new=ladder: the one
  // action adds it to the draft once and opens its card here, the address replaced so Back or a reload adds no second one
  let added = false;
  $effect(() => { if (map && route.query.get('new') === 'ladder' && !added) { added = true; history.replaceState(null, '', withQ(pathOf(), { new: '' })); untrack(newLadder); } });
  // + Add environment: a new one in the draft, opened in the environment panel where it is named and placed
  function addEnv() { let id = ''; edit((x) => { id = edAddEnv(x); }); onenv(id, true); }
  const discard = () => { if (map) { edSave(null); d = edFrom(map); codeSrc = null; flow.reset(); unErr = null; } };
  // the combined graph's gates and every environment open the same panels Delivery's map opens; the environment panel
  // edits this page's draft, its definition open first
  let open = $state<{ kind: 'gate'; g: Gate; r: Rung; from: string } | { kind: 'env'; id: string; why: boolean } | null>(null);
  const ongate = (g: Gate, r: Rung, from: string) => { open = { kind: 'gate', g, r, from }; openDialog({ kind: 'custom', label: `Gate ${g.label} into ${r.name}`, body: panel }); };
  const onenv = (id: string, why: boolean) => { open = { kind: 'env', id, why }; openDialog({ kind: 'custom', label: `Environment ${nm(id)}`, body: panel }); };
  const onedit = (x: EdDraft) => { d = x; codeSrc = null; flow.reset(); unErr = null; };
  const X = $derived(G ? { rungs: G.rungs, ladders: G.ladders, toks: [], flat: false } : null);

  // the plan of the draft, and its publish
  // Runs on: the joined clusters and their labels, and the placement each environment's selector writes per matching cluster
  let clusters = $state<string[]>([]);
  let labels = $state<ClusterLabels>(null);
  readClusterNames().then((c) => (clusters = c ?? []));
  readClusterLabels().then((l) => (labels = l));
  const runsOn = (sel: string) => selMatch(sel, clusters, labels);
  // the environment offering each environment runs on (#600 M13c2), from its published placement; null: unknown, not none
  let offs = $state<Record<string, string> | null>({});
  readEnvOfferings().then((o) => (offs = o));
  const offOf = (id: string) => offs?.[map?.rungs.find((r) => r.id === id)?.name ?? id];
  // every placement the draft writes: Runs on, a new environment offering, and the placements added in a panel or by the
  // create form (edPlacements); the ones it removes are planned as deletes after the ladders publish
  const placements = $derived(edPlacements(d, runsOn));
  // An environment the draft deletes (#600 M13c2): the Stages into it retire with it, and where it runs goes once the ladders
  // publish (a placement is kept while the map lists its environment): each placement Pacto writes for it (its own name,
  // or <environment>-<cluster> per target) is planned as a delete then, and one never published is not there to remove.
  const gone = $derived((map?.rungs ?? []).filter((r) => !d.envs.some((e) => e.id === r.id)).map((r) => ({ r,
    stages: Math.max(0, ...(map?.ladders ?? []).flatMap((l) => l.path.flatMap((x, i) => (i && x === r.id ? (l.gates[`${l.path[i - 1]}>${x}`] ?? []).map((g) => g.stages) : [])))),
    places: [...new Set([slugName(r.name), ...r.envs.map((t) => slug(`${r.name}-${t.name}`))])], off: offOf(r.id) })));
  let removed = $state<string[]>([]);
  async function unplace() {
    for (const p of [...gone.flatMap((x) => x.places), ...d.envs.flatMap((e) => e.unplace ?? [])]) {
      const c = { kind: 'placement', name: p, action: 'delete' as const };
      const pl = await api.blockPlan(c).catch((e) => ({ refusals: [refusalOf(e)], intentDigest: '' }));
      const r = pl.refusals?.[0];
      if (r?.code === 'NotFound') continue;
      if (r) throw { code: r.code, message: `placement ${p}: ${r.message}` };
      await api.blockPublish({ ...c, intentDigest: pl.intentDigest ?? '' }); removed = [...removed, p];
    }
  }
  const change = () => { const c = G ? ladderChange(G, d, src) : { code: 'NotFound', message: 'Pacto could not read the platform map.' }; if ('code' in c) throw c; return c; };
  // the ladders and every placement are planned together, and the publish sends exactly what was planned; the
  // placements of a deleted environment go after it
  const flow = createBlockFlow(() => [change(), ...placements]);
  const plan = $derived(flow.plan);
  const busy = $derived(flow.busy);
  const published = $derived(flow.published[0]?.ref ?? '');
  let unErr = $state<Refusal | null>(null);
  // what stopped the publish part way: a refused publish, or a placement of a deleted environment it could not remove
  const refused = $derived(unErr ?? flow.refused);
  const preview = () => flow.preview();
  async function publish() {
    if (!(await flow.publish())) return;
    try { await unplace(); edSave(null); } catch (e) { unErr = refusalOf(e); }
  }
  $effect(() => { if (step > 2 && map && !errs.length && !flow.plans.length && !flow.refused && !busy && !published) void preview(); });
  const all = $derived([...errs.map(([code, message]) => ({ code, message })), ...(unErr ? [unErr] : []), ...flow.errs]);

  let tg = $state(tgPref());
  // the cluster label keys to group by, read from the clusters the hub matched; the chosen one stays listed
  let lkeys = $state<string[]>([]);
  readLabelKeys().then((k) => (lkeys = k));
  const keys = $derived(tg.startsWith('label:') && !lkeys.includes(tg.slice(6)) ? [...lkeys, tg.slice(6)] : lkeys);
  const setTg = (v: string) => { tg = v; try { localStorage.setItem(TG_KEY, v); } catch { /* storage off: the choice lives for this page */ } };

  const spec = promptOf({ kind: 'ladder', name: 'the platform map', goal: 'Propose a change to the ladders and the environments they pass through', cmd: `pacto block plan ladder/${NAME}`, mcp: 'pacto_block_plan',
    steps: ['Read the environments and ladders with pacto_delivery_environments.', 'Plan the change with pacto_block_plan {kind: ladder} and fix every refusal code.', 'A person publishes; a second person approves a sensitive change.'] });
</script>

<Crumb parts={[['Your platform', '#/build'], ['Environments']]} />
<PageHeader title="Environments">{#snippet sub()}{map ? `Ladders · ${plural(map.ladders.length, 'ladder')} · ${plural(map.rungs.length, 'environment')}` : 'Ladders unknown'}{/snippet}{#snippet actions()}<AgentPrompt {spec} />{#if G}<button type="button" class="btn code-btn" data-code="1" aria-haspopup="dialog" onclick={() => openDialog({ kind: 'code', code: { title: 'the platform map', ref: `ladder/${NAME}`, cmd: `pacto block get ladder/${NAME}`, mcp: `pacto_block_get {ref: ladder/${NAME}}`, files: [{ name: 'ladder.yaml', kind: diff.length ? 'The platform map (environments, ladders, assignment rules): this draft, not published yet' : 'The platform map (environments, ladders, assignment rules)', text: src }, { name: 'display-preference.yaml', kind: 'dashboard preference', text: `# Your dashboard preference, not part of the ladder\ngroupTargetsBy: ${tg ? tg.replace(/^label:/, '') : 'none'}\n` }] } })}><span aria-hidden="true">{'{ }'}</span> Code</button>{/if}{/snippet}</PageHeader>
<ol class="pipe" aria-label="Build steps">{#each CF_STEPS as s, i (s)}<li class={i + 1 < step ? 'done' : i + 1 === step ? 'cur' : ''}><a href={i ? withQ(pathOf(), { step: i + 1 }) : '#/build/new?step=1'} aria-current={i + 1 === step ? 'step' : undefined}><span class="pn">{i + 1 < step ? '✓' : i + 1}</span>{s}</a></li>{/each}</ol>
{#snippet panel()}{#if X && open?.kind === 'gate'}<GateDialog {X} g={open.g} r={open.r} from={open.from} draft={d} {onedit} />{:else if X && open?.kind === 'env'}<EnvPanel {X} id={open.id} {map} draft={d} {onedit} first="definition" {ongate} />{/if}{/snippet}
{#if !map || !G}<div class="empty"><b>Pacto could not read the environments</b>The ladders and environments are unknown, not none.</div>
{:else}
  {#snippet errBox()}{#if all.length}<div class="callout err" role="alert"><b>Fix {plural(all.length, 'refusal')} to publish</b><ul class="rows">{#each all as e (e.code + e.message)}<li><span class="t1 mono">{e.code}</span><span class="s">{e.message}</span></li>{/each}</ul></div>{/if}{/snippet}
  {#snippet graph()}{#if G.ladders.length}<section class="card lm-card" id="ed-graph" aria-labelledby="edg-h"><div class="lm-top"><h2 id="edg-h" class="h4">Combined graph <span class="more">{plural(G.ladders.length, 'ladder')} · {plural(G.rungs.length, 'environment')}</span></h2></div><div class="lm"><LgMap X={X!} lad={null} ladder="" {ongate} ontok={() => {}} {onenv} /></div></section>{/if}{/snippet}
  {#snippet nav(next: number, label: string)}<div class="actions flow-nav"><a class="btn" href={step === 2 ? '#/build' : withQ(pathOf(), { step: step - 1 })}>Back</a>{#if next}<a class="btn primary" href={withQ(pathOf(), { step: next })}>{label}</a>{/if}<AgentPrompt {spec} /></div>{/snippet}
  {#if step === 3}
    {@render errBox()}{@render graph()}
    <section class="sec" aria-labelledby="edi-h"><h2 id="edi-h" class="h4">What changes</h2>{#if diff.length}<ul class="rows">{#each diff as x (x)}<li><span class="t1">{x}</span></li>{/each}{#each gone as x (x.r.id)}<li data-edgone={x.r.id}><span class="t1">{x.stages ? `Retires ${plural(x.stages, 'Stage')} into ${x.r.name}` : `Retires the Stages into ${x.r.name}, if any`}</span><span class="s">where it runs goes once the ladders publish: placement {x.places.join(', ')}{#if x.off}, releasing the environment offering <span class="mono">{x.off}</span>{/if}</span></li>{/each}</ul>{:else}<p class="more">Nothing yet.</p>{/if}
      {#if busy}<p class="more">Planning the ladders…</p>{:else if plan && !all.length}<dl class="kv"><dt>declarations</dt><dd><pre class="code cv-snip">{plan.declarations}</pre></dd>{#if plan.needsPerson?.length}<dt>a person clears</dt><dd>{plan.needsPerson.join(', ')}</dd>{/if}</dl>{/if}
      <h3 class="h4">Services per ladder</h3><ul class="rows ed-cnts">{#each G.ladders as l (l.id)}<li><span class="t1">{l.name}</span><span class="r">{l.services}</span></li>{/each}</ul></section>
    {@render nav(4, MAP_WORDS.review)}<Cli s="pacto block plan ladder/{NAME}" mcp="pacto_block_plan {'{'}kind: ladder{'}'}" />
  {:else if step === 4 && published}
    <section class="peak"><h2><span class="g g-ok" aria-hidden="true">✓</span> {NAME} is published</h2><p>Signed to <span class="mono">{published}</span>; Delivery and every Stage now use it.{#if removed.length} Removed {plural(removed.length, 'placement')}: {removed.join(', ')}.{/if}</p>{#if refused}<div class="callout err" role="alert"><b class="mono">{refused.code}</b> {refused.message}</div>{/if}<div class="actions"><a class="btn primary" href="#/delivery">See it in Delivery</a><a class="btn" href={withQ(pathOf(), { step: 2 })}>Edit again</a></div></section><Cli s="pacto block publish ladder/{NAME}" mcp="pacto_block_publish" />
  {:else if step === 4}
    {@render errBox()}
    <section class="card"><h2>{MAP_WORDS.publish}</h2><ul class="rows">{#each diff as x (x)}<li><span class="t1">{x}</span></li>{:else}<li><span class="t1">No changes</span></li>{/each}</ul><p class="more">Sensitive: a second person approves.</p>{#if plan?.needsPerson?.length}<p class="more">{#each plan.needsPerson as c, i (c)}{#if i}, {/if}<span class="mono">{c}</span>{/each}: only a person clears {plan.needsPerson.length > 1 ? 'these' : 'this'}.</p>{/if}
      <div class="actions">{#if diff.length && !all.length && plan?.intentDigest}<button type="button" class="btn primary" disabled={busy} onclick={publish}>{MAP_WORDS.publish}</button><button type="button" class="btn" onclick={discard}>Discard</button>{:else}<button type="button" class="btn primary" disabled>{MAP_WORDS.publish}</button><span class="more">{all.length ? 'Fix the refusals first.' : busy ? 'Planning…' : 'No changes yet.'}</span>{/if}<AgentPrompt {spec} /></div></section>
    {@render nav(0, '')}<Cli s="pacto block publish ladder/{NAME}" mcp="pacto_block_publish" />
  {:else}
    <p class="purpose">Environments, the ladders through them and who follows each.</p>
    {@render errBox()}{@render graph()}
    <div class="fc-bar"><span class="seg fc-sw" role="group" aria-label="Edit as"><button type="button" data-fc="form" aria-pressed={!code} onclick={() => go({ code: '' })}>Form</button><button type="button" data-fc="code" aria-pressed={code} onclick={() => go({ code: '1' })}><span aria-hidden="true">{'{ }'}</span> Code</button></span><span class="more">{code ? 'the declarations Preview the impact plans' : 'the same draft as YAML'}</span></div>
    {#if code}
      <div class="fc-code"><div class="cv-ed fc-ed"><HlYaml text={src} /><textarea class="fc-src" {@attach fcSize} spellcheck="false" autocomplete="off" aria-label="Environments and ladders, YAML" value={src} oninput={(e) => { codeSrc = (e.currentTarget as HTMLTextAreaElement).value; edSaveCode(codeSrc); fcSize(e.currentTarget as HTMLTextAreaElement); flow.reset(); unErr = null; }}></textarea></div><p class="more">Pacto checks these declarations when you preview the impact.</p></div>
    {:else}
      <section class="sec" id="ed-ladders" aria-labelledby="edl-h"><h2 id="edl-h" class="h4">Ladders</h2><div class="ed-grid">{#each d.ladders as l (l.id)}
        <section class="card ed-l" data-edl={l.id} aria-label="Ladder {l.name}"><LadderPanel id={l.id} place="inline" {map} draft={d} {onedit} first="definition" /></section>{/each}</div><div class="actions"><button type="button" class="btn" data-ld-new="1" onclick={newLadder}>+ New ladder</button></div></section>
      <section class="sec" id="ed-order" aria-labelledby="ede-h"><h2 id="ede-h" class="h4">Environments</h2><ul class="rows ed-envs">{#each d.envs as e (e.id)}{@const r = G.rungs.find((x) => x.id === e.id)}{@const off = e.sel ? undefined : e.off ?? offOf(e.id)}
        <li data-edk={e.id}><span class="t1"><button type="button" class="linkb" data-env-open={e.id} aria-haspopup="dialog" onclick={() => onenv(e.id, true)}>{e.name}</button>{#if !map.rungs.some((x) => x.id === e.id)} <span class="tag acc">new</span>{:else if r?.source === 'inferred'} <span class="tag dash">inferred</span>{/if}</span><span class="s">{e.sel ? `runs on ${e.sel}` : off ? 'runs on an environment offering' : r?.envs.length ? `today: ${plural(r.envs.length, 'target')}` : 'no target yet'} · {r?.ladders.length ? `on ${r.ladders.map((id) => d.ladders.find((l) => l.id === id)?.name ?? id).join(', ')}` : 'on no ladder'}</span></li>{/each}</ul><div class="actions"><button type="button" class="btn" data-led-add="1" onclick={addEnv}>+ Add environment</button>{#if proposed}<a class="btn" href={proposed.href}>{proposed.names}: proposed</a>{/if}</div>
        {#if map.completeness !== 'complete'}<p class="more">Partial: an environment on a cluster Pacto did not read is unknown.</p>{/if}{#if !offs}<p class="more">Pacto could not read the placements: the environment offering each environment runs on is unknown.</p>{/if}</section>
    {/if}
    <section class="sec" id="ed-display" aria-labelledby="edd-h"><h2 id="edd-h" class="h4">Group targets on Delivery by</h2><div class="form ed-disp"><label class="fld"><span class="visually-hidden">Group targets by the cluster label</span><select onchange={(e) => setTg(e.currentTarget.value)}><option value="" selected={tg === ''}>not grouped</option><option value="place" selected={tg === 'place'}>cluster or namespace</option>{#each keys as k (k)}<option value="label:{k}" selected={tg === `label:${k}`}>{k}</option>{/each}</select><small>Only your view.{#if keys.length} Labels as your GitOps and cluster managers name them.{/if}</small></label></div></section>
    {@render nav(3, 'Preview the impact')}<Cli s="pacto block plan ladder/{NAME}" mcp="pacto_block_plan {'{'}kind: ladder{'}'}" />
  {/if}
  <KdHist kind="ladder" id={NAME} />
{/if}
