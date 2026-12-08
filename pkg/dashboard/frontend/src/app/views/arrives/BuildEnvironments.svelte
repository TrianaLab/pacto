<script lang="ts">
  import { refusalOf } from '../../data/errors.ts';
  // #/build/environments, the mockup's viewLadderEditor() (#600, M10b): the combined graph of the draft (the same layered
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
  import EnvDialog from '../delivery/EnvDialog.svelte';
  import { ladderHrefOf } from '../../data/api/delivery.ts';
  import { plural, withQ, pathOf } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { openDialog } from '../../ui.svelte.ts';
  import { TG_KEY, tgPref } from '../delivery/delivery.ts';
  import { api, type BlockPlan, type DeliveryInbox } from '../../../lib/api.ts';
  import type { Gate, Rung, ClusterLabels } from '../../data/api/delivery.ts';
  import { readLabelKeys, CF_STEPS, edLoad, edNewLadder, edSave, edFrom, edTryPath, edErrors, edDiff, edGraph, mapYaml, ladderChange, readClusterNames, readClusterLabels, readEnvOfferings, selMatch, slugName, type EdDraft, type EdErr, type EdRule, type PlatformMap } from '../../data/api/arrives.ts';
  import type { Route } from '../../router.ts';

  let { route, map = null, ladder = null }: { route: Route; map?: PlatformMap; ladder?: DeliveryInbox['ladder'] | null } = $props();
  // the installation ladder's open proposal (the mockup's "perf: proposed"): its decision page confirms it
  const proposed = $derived(ladder && !ladder.unread && ladder.proposal?.length ? { names: ladder.proposal.map((r) => r.name).join(', '), href: ladderHrefOf(ladder) } : null);
  const NAME = 'platform-map';
  const step = $derived(Math.max(2, Math.min(4, Number(route.query.get('step')) || 2)));
  const code = $derived(route.query.get('code') === '1');
  const go = (q: Record<string, string>) => (location.hash = withQ(pathOf(), q));

  let d = $state<EdDraft>({ envs: [], ladders: [] });
  $effect.pre(() => { if (map) d = edLoad(map); });
  // field-level refusals from the last attempted edit, shown until the next edit
  let fieldErr = $state<Record<string, EdErr>>({});
  const nm = (id: string) => d.envs.find((e) => e.id === id)?.name ?? id;
  const G = $derived(map ? edGraph(map, d) : null);
  const errs = $derived(map ? edErrors(d, map) : []);
  const diff = $derived(map ? edDiff(map, d) : []);
  const yaml = $derived(G ? mapYaml(G, d) : '');
  let codeSrc = $state<string | null>(null);
  const src = $derived(codeSrc ?? yaml);

  function edit(fn: (x: EdDraft) => void, focus?: string) {
    const x = $state.snapshot(d) as EdDraft; fn(x); d = x; edSave(x); fieldErr = {}; codeSrc = null; plan = null; refused = null; published = '';
    if (focus) requestAnimationFrame(() => document.querySelector<HTMLElement>(focus)?.focus());
  }
  function path(lid: string, p: string[], focus?: string) {
    const bad = edTryPath(d, lid, p);
    if (bad) { fieldErr = { [lid]: bad }; return; }
    edit((x) => { x.ladders.find((l) => l.id === lid)!.path = p; }, focus);
  }
  const move = (lid: string, i: number, dir: number) => { const p = [...d.ladders.find((l) => l.id === lid)!.path]; [p[i], p[i + dir]] = [p[i + dir], p[i]]; path(lid, p, `[data-ld-mv="${lid}|${i + dir}|${dir}"]`); };
  const dropStep = (lid: string, i: number) => path(lid, d.ladders.find((l) => l.id === lid)!.path.filter((_, k) => k !== i), `[data-ld-add="${lid}"]`);
  // the step's select is drawn again once the path changes (the mockup draws the card again), focused for the next step
  const addStep = (lid: string, id: string) => { if (id) path(lid, [...d.ladders.find((l) => l.id === lid)!.path, id], `[data-ld-add="${lid}"]`); };
  const slug = (v: string) => v.trim().toLowerCase().replace(/[^a-z0-9-]/g, '-');
  // Runs on takes a cluster selector (region=eu) or an environment offering by reference (registry/path@sha256:…; one
  // not pinned by digest is refused at the field)
  const isRef = (v: string) => /^[a-z0-9.-]+(:\d+)?\/[^\s=]+$/i.test(v);
  // Delete ladder, the mockup's data-ld-del: a ladder services follow is refused at its card with the kernel's LadderInUse;
  // one nobody follows leaves the draft (Preview the impact plans the change)
  function delLadder(lid: string) {
    const n = map?.ladders.find((x) => x.id === lid)?.services ?? 0;
    if (n) { fieldErr = { [lid]: ['LadderInUse', `${plural(n, 'service')} follow it; give them another ladder first.`] }; requestAnimationFrame(() => document.querySelector<HTMLElement>(`[data-ld-del="${lid}"]`)?.focus()); return; }
    edit((x) => { x.ladders = x.ladders.filter((l) => l.id !== lid); }, '[data-ld-new]');
  }
  function newLadder() { let id = ''; edit((x) => { id = edNewLadder(x); }); requestAnimationFrame(() => document.querySelector<HTMLElement>(`[data-ld-name="${id}"]`)?.focus()); }
  function delEnv(id: string) {
    const used = d.ladders.filter((l) => l.path.includes(id)).map((l) => l.name);
    if (used.length) { fieldErr = { ['env:' + id]: ['EnvironmentInUse', `used by ${used.join(', ')}; remove it from ${used.length === 1 ? 'that ladder' : 'those ladders'} first.`] }; return; }
    edit((x) => { x.envs = x.envs.filter((e) => e.id !== id); }, '[data-led-add]');
  }
  function addEnv() {
    let n = 1; while (d.envs.some((e) => e.id === `new-${n}`)) n++;
    const id = `new-${n}`;
    edit((x) => { x.envs.push({ id, name: `env-${n}` }); }, `[data-led-name="${id}"]`);
  }
  // which services follow a ladder: an unset rule keeps the published one, which the read does not name
  const RULES: [EdRule['k'], string][] = [['default', 'everything else'], ['domain', 'domain ='], ['team', 'team ='], ['label', 'label =']];
  const setRule = (lid: string, k: string, v?: string) => edit((x) => { const l = x.ladders.find((y) => y.id === lid)!; l.rule = k ? { k: k as EdRule['k'], v: k === 'default' ? undefined : (v ?? l.rule?.v ?? '').trim().toLowerCase() } : undefined; });
  const discard = () => { if (map) { edSave(null); d = edFrom(map); fieldErr = {}; codeSrc = null; plan = null; refused = null; published = ''; } };
  // the combined graph's controls lead to the card that edits them
  // the combined graph's gates and environments open the same panels Delivery's map opens
  let open = $state<{ kind: 'gate'; g: Gate; r: Rung; from: string } | { kind: 'env'; id: string; why: boolean } | null>(null);
  const ongate = (g: Gate, r: Rung, from: string) => { open = { kind: 'gate', g, r, from }; openDialog({ kind: 'custom', label: `Gate ${g.label} into ${r.name}`, body: panel }); };
  const onenv = (id: string, why: boolean) => { open = { kind: 'env', id, why }; openDialog({ kind: 'custom', label: id, body: panel }); };
  const X = $derived(G ? { rungs: G.rungs, ladders: G.ladders, toks: [], flat: false } : null);

  // the plan of the draft, and its publish
  let plan = $state<BlockPlan | null>(null);
  let refused = $state<{ code: string; message: string } | null>(null);
  let busy = $state(false);
  let published = $state('');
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
  // a new environment offering plans the placement named after the environment again, with that target
  const placements = $derived(d.envs.flatMap((e) => [...(e.sel ? runsOn(e.sel).map((c) => ({ kind: 'placement', name: slug(`${e.name}-${c}`), values: { environment: slugName(e.name), target: { cluster: c } as Record<string, string> } })) : []),
    ...(e.off ? [{ kind: 'placement', name: slugName(e.name), values: { environment: slugName(e.name), target: { offering: e.off } as Record<string, string> } }] : [])]));
  let pPlans = $state<{ c: (typeof placements)[number]; plan: BlockPlan | null; refused: { code: string; message: string } | null }[]>([]);
  // An environment the draft deletes (#600 M13c2): the Stages into it retire with it, and where it runs goes once the ladders
  // publish (a placement is kept while the map lists its environment): each placement Pacto writes for it (its own name,
  // or <environment>-<cluster> per target) is planned as a delete then, and one never published is not there to remove.
  const gone = $derived((map?.rungs ?? []).filter((r) => !d.envs.some((e) => e.id === r.id)).map((r) => ({ r,
    stages: Math.max(0, ...(map?.ladders ?? []).flatMap((l) => l.path.flatMap((x, i) => (i && x === r.id ? (l.gates[`${l.path[i - 1]}>${x}`] ?? []).map((g) => g.stages) : [])))),
    places: [...new Set([slugName(r.name), ...r.envs.map((t) => slug(`${r.name}-${t.name}`))])], off: offOf(r.id) })));
  let removed = $state<string[]>([]);
  async function unplace() {
    for (const p of gone.flatMap((x) => x.places)) {
      const c = { kind: 'placement', name: p, action: 'delete' as const };
      const pl = await api.blockPlan(c).catch((e) => ({ refusals: [refusalOf(e)], intentDigest: '' }));
      const r = pl.refusals?.[0];
      if (r?.code === 'NotFound') continue;
      if (r) throw { code: r.code, message: `placement ${p}: ${r.message}` };
      await api.blockPublish({ ...c, intentDigest: pl.intentDigest ?? '' }); removed = [...removed, p];
    }
  }
  const change = () => { const c = G ? ladderChange(G, d, src) : { code: 'NotFound', message: 'Pacto could not read the platform map.' }; if ('code' in c) throw c; return c; };
  async function preview() {
    busy = true; refused = null; plan = null;
    const cs = $state.snapshot(placements) as typeof placements;
    try { [plan, pPlans] = await Promise.all([api.blockPlan(change()), Promise.all(cs.map(async (c) => { try { return { c, plan: await api.blockPlan(c), refused: null }; } catch (e) { return { c, plan: null, refused: refusalOf(e) }; } }))]); } catch (e) { refused = refusalOf(e); } finally { busy = false; }
  }
  async function publish() {
    if (!plan?.intentDigest) return;
    busy = true;
    try { published = (await api.blockPublish({ ...change(), intentDigest: plan.intentDigest })).ref; for (const p of pPlans) await api.blockPublish({ ...p.c, intentDigest: p.plan?.intentDigest ?? '' }); await unplace(); edSave(null); } catch (e) { refused = refusalOf(e); } finally { busy = false; }
  }
  $effect(() => { if (step > 2 && map && !errs.length && !plan && !refused && !busy && !published) void preview(); });
  const all = $derived([...errs.map(([code, message]) => ({ code, message })), ...(refused ? [refused] : []), ...(plan?.refusals ?? []).map((r) => ({ code: r.code, message: r.message })),
    ...pPlans.flatMap((p) => [...(p.refused ? [p.refused] : []), ...(p.plan?.refusals ?? [])].map((r) => ({ code: r.code, message: `placement ${p.c.name}: ${r.message}` })))]);

  let tg = $state(tgPref());
  // the cluster label keys to group by (the mockup's LKEYS), read from the clusters the hub matched; the chosen one stays listed
  let lkeys = $state<string[]>([]);
  readLabelKeys().then((k) => (lkeys = k));
  const keys = $derived(tg.startsWith('label:') && !lkeys.includes(tg.slice(6)) ? [...lkeys, tg.slice(6)] : lkeys);
  const setTg = (v: string) => { tg = v; try { localStorage.setItem(TG_KEY, v); } catch { /* storage off: the choice lives for this page */ } };

  const spec = promptOf({ kind: 'ladder', name: 'the ladders', goal: 'Propose a change to the ladders and the environments they pass through', cmd: `pacto block plan ladder/${NAME}`, mcp: 'pacto_block_plan',
    steps: ['Read the environments and ladders with pacto_delivery_environments.', 'Plan the change with pacto_block_plan {kind: ladder} and fix every refusal code.', 'A person publishes; a second person approves a sensitive change.'] });
</script>

<Crumb parts={[['Your platform', '#/build'], ['Environments']]} />
<div class="ph"><h1>Environments</h1><span class="asof">{map ? `Ladders · ${plural(map.ladders.length, 'ladder')} · ${plural(map.rungs.length, 'environment')}` : 'Ladders unknown'}</span><span class="ph-actions"><AgentPrompt {spec} />{#if G}<button type="button" class="btn code-btn" data-code="1" aria-haspopup="dialog" onclick={() => openDialog({ kind: 'code', code: { title: 'the platform map', ref: `ladder/${NAME}`, cmd: `pacto block get ladder/${NAME}`, mcp: `pacto_block_get {ref: ladder/${NAME}}`, files: [{ name: 'ladder.yaml', kind: diff.length ? 'The platform map (environments, ladders, assignment rules): this draft, not published yet' : 'The platform map (environments, ladders, assignment rules)', text: src }, { name: 'display-preference.yaml', kind: 'dashboard preference', text: `# Your dashboard preference, not part of the ladder\ngroupTargetsBy: ${tg ? tg.replace(/^label:/, '') : 'none'}\n` }] } })}><span aria-hidden="true">{'{ }'}</span> Code</button>{/if}</span></div>
<ol class="pipe" aria-label="Build steps">{#each CF_STEPS as s, i (s)}<li class={i + 1 < step ? 'done' : i + 1 === step ? 'cur' : ''}><a href={i ? withQ(pathOf(), { step: i + 1 }) : '#/build/new?step=1'} aria-current={i + 1 === step ? 'step' : undefined}><span class="pn">{i + 1 < step ? '✓' : i + 1}</span>{s}</a></li>{/each}</ol>
{#snippet panel()}{#if X && open?.kind === 'gate'}<GateDialog {X} g={open.g} r={open.r} from={open.from} />{:else if X && open?.kind === 'env'}<EnvDialog {X} id={open.id} why={open.why} temp={[]} {ongate} />{/if}{/snippet}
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
    {@render nav(4, 'Review and publish')}<Cli s="pacto block plan ladder/{NAME}" mcp="pacto_block_plan {'{'}kind: ladder{'}'}" />
  {:else if step === 4 && published}
    <section class="peak"><h2><span class="g g-ok" aria-hidden="true">✓</span> {NAME} is published</h2><p>Signed to <span class="mono">{published}</span>; Delivery and every Stage now use it.{#if removed.length} Removed {plural(removed.length, 'placement')}: {removed.join(', ')}.{/if}</p>{#if refused}<div class="callout err" role="alert"><b class="mono">{refused.code}</b> {refused.message}</div>{/if}<div class="actions"><a class="btn primary" href="#/delivery">See it in Delivery</a><a class="btn" href={withQ(pathOf(), { step: 2 })}>Edit again</a></div></section><Cli s="pacto block publish ladder/{NAME}" mcp="pacto_block_publish" />
  {:else if step === 4}
    {@render errBox()}
    <section class="card"><h2>Publish the ladders</h2><ul class="rows">{#each diff as x (x)}<li><span class="t1">{x}</span></li>{:else}<li><span class="t1">No changes</span></li>{/each}</ul><p class="more">Sensitive: a second person approves.</p>{#if plan?.needsPerson?.length}<p class="more">{#each plan.needsPerson as c, i (c)}{#if i}, {/if}<span class="mono">{c}</span>{/each}: only a person clears {plan.needsPerson.length > 1 ? 'these' : 'this'}.</p>{/if}
      <div class="actions">{#if diff.length && !all.length && plan?.intentDigest}<button type="button" class="btn primary" disabled={busy} onclick={publish}>Publish the ladders</button><button type="button" class="btn" onclick={discard}>Discard</button>{:else}<button type="button" class="btn primary" disabled>Publish the ladders</button><span class="more">{all.length ? 'Fix the refusals first.' : busy ? 'Planning…' : 'No changes yet.'}</span>{/if}<AgentPrompt {spec} /></div></section>
    {@render nav(0, '')}<Cli s="pacto block publish ladder/{NAME}" mcp="pacto_block_publish" />
  {:else}
    <p class="purpose">Environments, the ladders through them and who follows each.</p>
    {@render errBox()}{@render graph()}
    <div class="fc-bar"><span class="seg fc-sw" role="group" aria-label="Edit as"><button type="button" data-fc="form" aria-pressed={!code} onclick={() => go({ code: '' })}>Form</button><button type="button" data-fc="code" aria-pressed={code} onclick={() => go({ code: '1' })}><span aria-hidden="true">{'{ }'}</span> Code</button></span><span class="more">{code ? 'the declarations Preview the impact plans' : 'the same draft as YAML'}</span></div>
    {#if code}
      <div class="fc-code"><div class="cv-ed fc-ed"><HlYaml text={src} /><textarea class="fc-src" {@attach fcSize} spellcheck="false" autocomplete="off" aria-label="Environments and ladders, YAML" value={src} oninput={(e) => { codeSrc = (e.currentTarget as HTMLTextAreaElement).value; fcSize(e.currentTarget as HTMLTextAreaElement); plan = null; refused = null; }}></textarea></div><p class="more">Pacto checks these declarations when you preview the impact.</p></div>
    {:else}
      <section class="sec" id="ed-ladders" aria-labelledby="edl-h"><h2 id="edl-h" class="h4">Ladders</h2><div class="ed-grid">{#each d.ladders as l (l.id)}{@const o = G.ladders.find((x) => x.id === l.id)}
        <section class="card ed-l" data-edl={l.id} aria-label="Ladder {l.name}"><h3 class="lm-nh" id="edl-{l.id}">{l.name}</h3>
          <label class="fld"><span>Name</span><input data-ld-name={l.id} value={l.name} autocomplete="off" spellcheck="false" onchange={(e) => edit((x) => { x.ladders.find((y) => y.id === l.id)!.name = slug(e.currentTarget.value); })}></label>
          <div class="fld"><span id="edp-{l.id}">Path</span><ol class="ed-path" aria-labelledby="edp-{l.id}">{#each l.path as id, i (id)}{#if i}<li class="ed-arr" aria-hidden="true">→</li>{/if}<li class="ed-chip" data-ld-step="{i ? l.path[i - 1] : ''}>{id}" tabindex="-1"><b>{nm(id)}</b><span class="ed-cb"><button type="button" class="icon-btn" data-ld-mv="{l.id}|{i}|-1" aria-label="Move {nm(id)} earlier" disabled={!i} onclick={() => move(l.id, i, -1)}>←</button><button type="button" class="icon-btn" data-ld-mv="{l.id}|{i}|1" aria-label="Move {nm(id)} later" disabled={i === l.path.length - 1} onclick={() => move(l.id, i, 1)}>→</button><button type="button" class="icon-btn" aria-label="Remove {nm(id)} from {l.name}" onclick={() => dropStep(l.id, i)}>✕</button></span></li>{/each}</ol>
            {#key l.path.join('|')}<label class="ed-add"><span class="visually-hidden">Add an environment to {l.name}</span><select data-ld-add={l.id} value="" onchange={(e) => addStep(l.id, e.currentTarget.value)}><option value="">+ add a step</option>{#each d.envs as e (e.id)}<option value={e.id}>{e.name}{l.path.includes(e.id) ? ' (already here)' : ''}</option>{/each}</select></label>{/key}
            {#if fieldErr[l.id]}<p class="ed-bad" role="alert"><span class="g g-err" aria-hidden="true">✕</span><span class="mono">{fieldErr[l.id][0]}</span> {fieldErr[l.id][1]}</p>{/if}</div>
          <div class="ed-rule"><label class="fld"><span>Services that follow it</span><select data-ld-rk={l.id} value={l.rule?.k ?? ''} onchange={(e) => setRule(l.id, e.currentTarget.value)}>{#if !l.rule}<option value="">as published</option>{/if}{#each RULES as [k, t] (k)}<option value={k}>{t}</option>{/each}</select></label>{#if l.rule && l.rule.k !== 'default'}<label class="fld"><span>Value</span><input data-ld-rv={l.id} value={l.rule.v ?? ''} placeholder={l.rule.k === 'label' ? 'tier=edge' : l.rule.k === 'team' ? 'web-team' : 'analytics'} autocomplete="off" spellcheck="false" onchange={(e) => setRule(l.id, l.rule!.k, e.currentTarget.value)}></label>{/if}</div>
          <p class="ed-pv"><b>{plural(o?.services ?? 0, 'service')}</b> <span class="more">follow it · {o?.provenance ?? 'new'}{o?.source ? ` from ${o.source}` : ''}</span></p>
          <p class="lm-nf"><button type="button" class="linkb" data-ld-del={l.id} onclick={() => delLadder(l.id)}>Delete ladder</button></p>
        </section>{/each}</div><div class="actions"><button type="button" class="btn" data-ld-new="1" onclick={newLadder}>+ New ladder</button></div></section>
      <section class="sec" id="ed-order" aria-labelledby="ede-h"><h2 id="ede-h" class="h4">Environments</h2><div class="ed-grid">{#each d.envs as e (e.id)}{@const r = G.rungs.find((x) => x.id === e.id)}{@const off = e.sel ? undefined : e.off ?? offOf(e.id)}
        <section class="card lm-n ed-n" data-edk={e.id} aria-label="Environment {e.name}"><h3 class="lm-nh" id="ed-{e.id}">{e.name}{#if !map.rungs.some((x) => x.id === e.id)} <span class="tag acc">new</span>{:else if r?.source === 'inferred'} <span class="tag dash">inferred</span>{/if}</h3>
          <label class="fld"><span>Name</span><input data-led-name={e.id} value={e.name} autocomplete="off" spellcheck="false" onchange={(ev) => edit((x) => { x.envs.find((y) => y.id === e.id)!.name = slug(ev.currentTarget.value); })}></label>
          <label class="fld"><span>Runs on</span><input data-led-sel={e.id} data-led-off={off ? e.id : undefined} value={e.sel ?? off ?? ''} placeholder={r?.envs.length ? 'unchanged, or region=eu' : 'region=eu'} autocomplete="off" spellcheck="false" onchange={(ev) => edit((x) => { const v = ev.currentTarget.value.trim(), y = x.envs.find((z) => z.id === e.id)!; if (isRef(v)) { y.sel = undefined; y.off = v !== offOf(e.id) ? v : undefined; } else { y.sel = v || undefined; y.off = undefined; } })}></label>
          {#if off}<p class="ed-pv">each cluster the environment offering creates, pinned by digest</p>{/if}
          {#if e.sel}{@const on = runsOn(e.sel)}<p class="ed-pv">{on.length ? `runs on ${plural(on.length, 'cluster')}: ${on.slice(0, 3).join(', ')}${on.length > 3 ? ` +${on.length - 3}` : ''}` : labels ? `no cluster matches ${e.sel}` : 'the cluster labels are unknown: Pacto could not read them'}</p>{/if}
          <p class="ed-pv">{#if r?.envs.length}<span class="lm-ds" aria-hidden="true">{#each r.envs as t (t.name)}<i class="lmd lmd-{t.st}"></i>{/each}</span><span class="ed-cnt">today: {plural(r.envs.length, 'target')}</span> <span class="more ed-names" title={r.envs.map((t) => t.name).join(', ')}>{r.envs.slice(0, 3).map((t) => t.name).join(', ')}{r.envs.length > 3 ? ` +${r.envs.length - 3}` : ''}</span>{:else}<span class="ed-cnt">no target yet</span>{/if}</p>
          <p class="more">{r?.ladders.length ? `On ${r.ladders.map((id) => d.ladders.find((l) => l.id === id)?.name ?? id).join(', ')}` : 'On no ladder'}</p>
          {#if fieldErr['env:' + e.id]}<p class="ed-bad" role="alert"><span class="g g-err" aria-hidden="true">✕</span><span class="mono">{fieldErr['env:' + e.id][0]}</span> {fieldErr['env:' + e.id][1]}</p>{/if}
          <p class="lm-nf"><button type="button" class="linkb" onclick={() => delEnv(e.id)}>Delete</button></p>
        </section>{/each}</div><div class="actions"><button type="button" class="btn" data-led-add="1" onclick={addEnv}>+ Add environment</button>{#if proposed}<a class="btn" href={proposed.href}>{proposed.names}: proposed</a>{/if}</div>
        {#if map.completeness !== 'complete'}<p class="more">Partial: an environment on a cluster Pacto did not read is unknown.</p>{/if}{#if !offs}<p class="more">Pacto could not read the placements: the environment offering each environment runs on is unknown.</p>{/if}</section>
    {/if}
    <section class="sec" id="ed-display" aria-labelledby="edd-h"><h2 id="edd-h" class="h4">Group targets on Delivery by</h2><div class="form ed-disp"><label class="fld"><span class="visually-hidden">Group targets by the cluster label</span><select onchange={(e) => setTg(e.currentTarget.value)}><option value="" selected={tg === ''}>not grouped</option><option value="place" selected={tg === 'place'}>cluster or namespace</option>{#each keys as k (k)}<option value="label:{k}" selected={tg === `label:${k}`}>{k}</option>{/each}</select><small>Only your view.{#if keys.length} Labels as your GitOps and cluster managers name them.{/if}</small></label></div></section>
    {@render nav(3, 'Preview the impact')}<Cli s="pacto block plan ladder/{NAME}" mcp="pacto_block_plan {'{'}kind: ladder{'}'}" />
  {/if}
  <KdHist kind="ladder" id={NAME} />
{/if}
