<script lang="ts">
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  // cfStep1..cfStep4 for the goals beyond offerings and golden paths (#600, M12d): add an environment,
  // control promotions with a gate and let agents act. Each step draws the fields over what Pacto reads (the
  // joined clusters, the ladders and their steps, the gate types the ladders use) and Review and publish plans the draft
  // through POST /api/block/plan as its block kind: policy or agent-access. The kernel answers each plan; a refusal is shown
  // with its code, never as a success. An environment and a gate's place on its step are part of the platform map, so
  // they go into the shared ladder draft (#600 M15l): Add an environment is the guided form of that draft and ends at its
  // one Review and publish; Control promotions publishes the gate blocks, then puts them on the step in the draft.
  // Editing a gate (#600 M13c2): the gate panel's Edit gate writes this form's draft with edit set to the gate block's
  // name and its rule; the form then plans that one block again (a diff against the published gate, its changed keys
  // listed) and leaves the platform map as it is.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { plural } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { CF_STEPS, cfHref, cfDraftFor, slugName, PINNED, edLoad, edSave, edGraph, edAddGate, edAddEnvFrom, limitWords, type EnvNew, type EdErr, type PlatformMap } from '../../data/api/arrives.ts';
  import { gateName, DRAWN_AS, MAP_WORDS, AGENT_LEVELS, AGENT_TOOLS, type AgentLevel } from '../../kit/vocab.ts';
  import { toYaml } from '../../data/api/delivery.ts';
  import type { CodeSpec, PromptSpec } from '../../ui.svelte.ts';

  // What the page's rail and Code show for this draft: CfView draws them beside the steps.
  export type CfOtherRail = { code: CodeSpec; sum: string; sees: string; creates: string[]; createsHead: string; avail: string; checks: [string, boolean][]; errs: { step: number; f: string; msg: string }[]; spec: PromptSpec };
  type Props = { goal: 'environment' | 'gate' | 'agent'; kind: string; step: number; map?: PlatformMap; clusters?: string[] | null; rail?: CfOtherRail | null };
  let { goal, kind, step, map = null, clusters = null, rail = $bindable(null) }: Props = $props();

  type Rule = { t: string; n?: number; min?: number; who?: string; days?: string[]; hours?: string; bundle?: string; waves?: string; wait?: string; budget?: number | null; prov?: string };
  type Draft = { where: string; name: string; cluster: string; ns: string; cpu: number; mem: number; pods: number; defCpu: number; deny: boolean; ingress: string;
    joins: Record<string, string>; seg: string; segLad: string; rules: Rule[]; mode: string; envs: string[]; ids: string; edit: string; envOff: string; lift?: boolean };
  const DEF: Record<string, Partial<Draft>> = { environment: { where: 'namespace', name: '' }, gate: { name: 'production-gate' }, agent: { mode: 'read', name: 'agents-read-only' } };
  const KEY = (g: string) => 'pacto-cf-' + g;
  const fresh = (g: string): Draft => ({ where: 'namespace', name: '', cluster: '', ns: '', cpu: 16, mem: 64, pods: 200, defCpu: 1, deny: true, ingress: 'internal', joins: {}, seg: '', segLad: '',
    rules: [], mode: 'read', envs: [], ids: '', edit: '', envOff: '', ...DEF[g] });
  // An edit names its target and the page it came from in the address (?edit=<name>&back=#/...): a stored draft is used
  // only for the flow the address names, so a new flow never opens as an old edit (#600 M15l).
  const addrOf = () => new URLSearchParams(location.hash.split('?')[1] ?? '');
  const backOf = () => { const b = addrOf().get('back') ?? ''; return /^#\/[\w/?=&%.:-]*$/.test(b) ? b : '#/build'; };
  let back = $state(backOf());
  const backLabel = $derived(back.startsWith('#/settings') ? 'Back to Settings' : back.startsWith('#/delivery') ? 'Back to Delivery' : 'Back to your platform');
  // ?mode= (Welcome's "Propose changes") starts a new agent access at that level
  function load(g: string): Draft {
    let x: Draft; try { x = { ...fresh(g), ...cfDraftFor(JSON.parse(sessionStorage.getItem(KEY(g)) || '{}'), addrOf().get('edit') ?? '') }; } catch { x = fresh(g); }
    const m = addrOf().get('mode');
    if (g === 'agent' && !x.edit && m && m in AGENT_LEVELS && m !== x.mode) { x.mode = m; if (x.name === DEF.agent.name) x.name = `agents-${m === 'propose' ? 'propose' : 'read-only'}`; }
    return x;
  }
  // svelte-ignore state_referenced_locally
  let d = $state(load(goal));
  // a link to this flow that names another edit (or none) starts that flow, never the one in memory
  const reroute = () => { if (location.hash.startsWith('#/build/new') && (addrOf().get('edit') ?? '') !== d.edit) { d = load(goal); back = backOf(); } };
  // each step's address keeps the edit and where it returns
  const href = (s: number) => cfHref(goal, s, d.edit ? { edit: d.edit, back: back === '#/build' ? '' : back } : {});

  const ladders = $derived(map?.ladders ?? []);
  const rungs = $derived(map?.rungs.map((r) => r.name) ?? []);
  $effect(() => { if (!d.cluster && clusters?.length) d.cluster = clusters[0]; });
  // the default promotion, into production: the last step of the longest ladder (the deepest promotion)
  $effect(() => { const l = ladders.reduce<typeof ladders[number] | undefined>((a, x) => (!a || x.path.length > a.path.length ? x : a), undefined); if (goal === 'gate' && !d.seg && l && l.path.length > 1) { d.segLad = l.id; d.seg = l.path.at(-1)!; } });
  const segLadder = $derived(ladders.find((l) => l.id === d.segLad));
  const segFrom = $derived(segLadder ? segLadder.path[segLadder.path.indexOf(d.seg) - 1] ?? '' : '');
  // one gate per type on each step: the gate types the chosen step already holds, by this form's type, so the picker
  // disables a type already there and names the gate that holds it (the kernel refuses a second one GateAlreadyOnStep)
  const MAP_TYPE: Record<string, string> = { person: 'approval', vuln: 'vulnerability', vulnerabilities: 'vulnerability', waves: 'progressive' };
  const onStep = $derived(new Map((segLadder?.gates[`${segFrom}>${d.seg}`] ?? []).map((g) => [MAP_TYPE[g.type] ?? g.type, g.label || g.type])));

  // the gate types a gate block takes (policy.schema.json, one type per block), in the vocabulary's words; a vulnerability
  // gate is each Stage's own (spec.gates.vulnerabilities), so no gate block sets it
  const GATE_TYPES: [string, string][] = ['policy', 'impact', 'readiness', 'approval', 'runtime', 'window', 'progressive', 'external'].map((t) => [t, gateName(t)]);
  const NEW_RULE: Record<string, Rule> = { approval: { t: 'approval', n: 1, who: '' }, readiness: { t: 'readiness', min: 70 }, window: { t: 'window', days: [], hours: '' }, policy: { t: 'policy', bundle: '' }, progressive: { t: 'progressive', waves: '10,50,100', wait: '', budget: null }, external: { t: 'external', prov: '' } };
  const DAYS = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'];

  // the mistakes a draft has, each with the step that fixes it
  type Err = { step: number; f: string; code: string; msg: string };
  // what a rule needs before it can be planned; its values are judged by the plan's document check, never here
  const ruleErr = (r: Rule): string => r.t === 'approval' && !(r.who ?? '').trim() ? 'Name who approves.'
    : r.t === 'policy' && !(r.bundle ?? '').trim() ? 'Name the policy bundle.'
    : r.t === 'external' && !(r.prov ?? '').trim() ? 'Name the provider that signs the verdict.'
    : r.t === 'progressive' && !wavesOk(r) ? 'Waves are rising percentages separated by commas that end at 100, such as 10,50,100: at most 20 waves.' : '';
  const waves = (r: Rule) => (r.waves ?? '').split(/[\s,]+/).filter((x) => /^\d+$/.test(x)).map(Number);
  // the cumulative percentages the person typed: rising, each 1 to 99 but the last, which is 100 (the whole step)
  const wavesOk = (r: Rule) => { const w = waves(r); return w.length > 0 && w.length <= 20 && w[w.length - 1] === 100 && w.every((x, i) => x >= 1 && (i === 0 || x > w[i - 1])); };
  const errs = $derived.by(() => {
    const out: Err[] = [];
    if (!/^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/.test(d.name)) out.push({ step: 1, f: 'name', code: 'NameInvalid', msg: 'A name is lower-case letters, digits and dashes, at most 63 characters.' });
    if (goal === 'environment' && d.where !== 'vcluster' && !d.cluster) out.push({ step: 1, f: 'cluster', code: 'ParameterRequired', msg: 'Pick a cluster Pacto reads.' });
    if (goal === 'environment' && d.where === 'vcluster' && !PINNED.test(d.envOff.trim())) out.push({ step: 1, f: 'envOff', code: 'BlockRefNotPinned', msg: 'Name the environment offering by digest, such as registry.example.com/offerings/vcluster@sha256:…' });
    if (goal === 'gate' && !d.seg) out.push({ step: 1, f: 'seg', code: 'ParameterRequired', msg: 'Pick the promotion this gate controls.' });
    if (goal === 'gate' && !d.rules.length) out.push({ step: 2, f: 'rules', code: 'ParameterRequired', msg: 'Add at least one rule.' });
    if (goal === 'gate' && d.edit && d.rules.length > 1) out.push({ step: 2, f: 'rules', code: 'ParameterOutOfRange', msg: `The gate ${d.edit} holds one rule: remove the others, or create a gate for each.` });
    if (goal === 'gate') d.rules.forEach((r, i) => { const m = ruleErr(r); if (m) out.push({ step: 2, f: 'r' + i, code: 'ParameterRequired', msg: m }); });
    if (goal === 'agent' && !d.ids.trim()) out.push({ step: 3, f: 'ids', code: 'ParameterRequired', msg: 'Name at least one agent identity.' });
    return out;
  });
  const kindWord = $derived(kind === 'policy' ? 'gate' : kind.replace(/-/g, ' '));
  const fe = (f: string) => errs.find((e) => e.f === f && (tried[e.step] || touched[f]));
  let tried = $state<Record<number, boolean>>({});
  let touched = $state<Record<string, boolean>>({});
  const next = () => { const bad = errs.filter((e) => e.step === step); if (bad.length) { tried[step] = true; return; } location.hash = href(step + 1); };

  // A gate rule as the gate block it plans (policy.schema.json): one type with its own parameters.
  function ruleDoc(r: Rule): Record<string, unknown> {
    switch (r.t) {
      case 'approval': return { type: 'approval', approvers: (r.who ?? '').split(/[\s,]+/).filter(Boolean), count: r.n ?? 1 };
      case 'readiness': return { type: 'readiness', minScore: r.min };
      case 'impact': return { type: 'impact', unknown: 'hold' };
      case 'window': return { type: 'window', timezone: Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC', ...(r.days?.length ? { days: r.days } : {}), ...(r.hours ? { hours: r.hours } : {}) };
      case 'policy': return { type: 'policy', bundle: r.bundle };
      // the percentages typed, as the waves and the cumulative sizes of each but the last (the last covers every Stage)
      case 'progressive': return { type: 'progressive', waves: waves(r).length, ...(waves(r).length > 1 ? { sizes: waves(r).slice(0, -1).map((x) => `${x}%`) } : {}), ...(r.wait ? { wait: r.wait } : {}), ...(r.budget != null ? { budget: r.budget } : {}) };
      case 'external': return { type: 'external', provider: r.prov };
      default: return { type: r.t };
    }
  }
  const blockName = (r: Rule) => (d.rules.length === 1 ? d.name : `${d.name}-${r.t}`).slice(0, 63);
  // The new environment as one entry of the shared ladder draft: its limits, the ladders it joins (the gates into the step
  // after it then guard the step from it) and where it runs, a cluster (and namespace) or an environment offering pinned
  // by digest. edAddEnvFrom writes it; the one Review and publish plans it with the placement.
  const ns = $derived(d.where === 'namespace');
  const limits = $derived(d.where === 'vcluster' ? undefined : { ...(ns ? { resourceQuota: { hard: { 'requests.cpu': String(d.cpu), 'requests.memory': `${d.mem}Gi`, pods: String(d.pods) } }, limitRange: [{ type: 'Container', defaultRequest: { cpu: String(d.defCpu) } }] } : {}), defaultDeny: d.deny, ingressClassName: d.ingress });
  const envNew = $derived<EnvNew>({ name: d.name, ...(limits ? { limits } : {}), joins: { ...d.joins }, ...(d.where === 'vcluster' ? { off: d.envOff.trim() } : { cluster: d.cluster, ...(ns ? { ns: d.ns || d.name } : {}) }) });
  let envErr = $state<EdErr | null>(null);
  function toDraft() {
    if (!map) return;
    const x = edLoad(map); const bad = edAddEnvFrom(x, $state.snapshot(envNew) as EnvNew);
    if (bad) { envErr = bad; return; }
    edSave(x); d = fresh(goal); location.hash = REVIEW;
  }
  const REVIEW = '#/build/environments?step=3';
  // The blocks the draft plans: a gate is one gate block per rule, agent access is one agent-access document. Nothing Pacto
  // invents beyond the draft's own fields.
  type Change = { kind: string; name: string; values: Record<string, unknown> };
  const changes = $derived.by((): Change[] => {
    if (goal === 'agent') return [{ kind: 'agent-access', name: d.name, values: { identities: d.ids.split(/[\s,]+/).filter(Boolean), tools: AGENT_TOOLS[d.mode as AgentLevel] ?? AGENT_TOOLS.read, namespaces: ['*'], ...(d.envs.length ? { environments: d.envs.map(slugName) } : {}) } }];
    if (goal === 'gate' && d.edit) return d.rules.map((r) => ({ kind: 'policy', name: d.edit, values: ruleDoc(r) }));
    if (goal === 'gate') return d.rules.map((r) => ({ kind: 'policy', name: blockName(r), values: ruleDoc(r) }));
    return [];
  });
  const flow = createBlockFlow(() => changes, { named: true });
  const plans = $derived(flow.plans);
  const busy = $derived(flow.busy);
  const published = $derived(flow.published.map((x) => x.ref).join(', '));
  // the draft lives in the session until it is published: then it is forgotten, so the next flow starts empty
  $effect(() => { const snap = $state.snapshot(d); try { if (published) sessionStorage.removeItem(KEY(goal)); else sessionStorage.setItem(KEY(goal), JSON.stringify(snap)); } catch { /* storage off: the draft lives for this page */ } });
  const preview = () => flow.preview();
  // a new gate's blocks publish, then each goes onto the chosen step in the shared ladder draft
  let onDraft = $state<EdErr | null | 'ok'>(null);
  async function publish() {
    if (!(await flow.publish()) || goal !== 'gate' || d.edit || !map) return;
    const x = edLoad(map); const seg = `${segFrom}>${d.seg}`;
    for (const r of d.rules) { const bad = edAddGate(x, edGraph(map, x).ladders.find((l) => l.id === d.segLad)?.gates[seg] ?? [], d.segLad, seg, DRAWN_AS[r.t] ?? r.t, blockName(r), !!d.lift); if (bad) { onDraft = bad; return; } }
    edSave(x); onDraft = 'ok';
  }
  const sig = $derived(JSON.stringify(changes));
  let planned = '';
  $effect(() => { if (step === 4 && goal !== 'environment' && !errs.length && sig !== planned) { planned = sig; void preview(); } });
  const pErrs = $derived(flow.errs);
  const decls = $derived(plans.filter((p) => p.plan?.declarations).map((p) => `# ${p.c.kind} ${p.c.name}\n${p.plan!.declarations}`).join('\n'));
  const canPublish = $derived(flow.ready);

  const what = $derived(goal === 'environment'
    ? `Pacto adds it to the ${MAP_WORDS.doc} draft: ${d.where === 'namespace' ? `namespace ${d.ns || d.name || '<name>'} on ${d.cluster || 'the cluster you pick'}` : d.where === 'cluster' ? `the environment on cluster ${d.cluster || 'the cluster you pick'}` : 'a virtual cluster per request'}, limits ${limitWords(limits)}. ${Object.keys(d.joins).length ? `It joins ${ladders.filter((l) => d.joins[l.id]).map((l) => `${l.name} after ${d.joins[l.id]}`).join('; ')}.` : 'It joins no ladder: a standalone environment.'} ${MAP_WORDS.review} publishes it with the rest of the draft.`
    : goal === 'gate' && d.edit ? `Pacto plans gate ${d.edit} again with ${d.rules.map((r) => ruleWords(r)).join('; ') || 'no rule yet'}; the steps that name it keep it. Publishing needs a second person to approve.`
    : goal === 'gate' ? `Promotions into ${d.seg || '<environment>'} pass ${plural(d.rules.length, 'rule')}: ${d.rules.map((r) => ruleWords(r)).join('; ') || 'none yet'}. Publishing the gate blocks needs a second person to approve; each then waits on its step in the ${MAP_WORDS.doc} draft, which its ${MAP_WORDS.review} publishes.`
    : `Agents with ${d.name || '<name>'} ${d.mode === 'read' ? 'read services, impact and status.' : 'draft and propose changes; a person approves each one. Publishing needs a second person to approve.'}`);
  function ruleWords(r: Rule) { return r.t === 'approval' ? `${plural(r.n ?? 1, 'approval')}, never the author` : r.t === 'readiness' ? `Readiness ${r.min} or more` : r.t === 'progressive' ? `Waves of ${waves(r).join(', ')}%${r.wait ? `, ${r.wait} apart` : ''}${r.budget != null ? `, ${r.budget}% error budget` : ''}` : GATE_TYPES.find((x) => x[0] === r.t)?.[1] ?? r.t; }
  // the rail: what teams see, what Pacto creates, where it is available and the checks, as cfRail words them
  const kw = $derived(goal === 'agent' ? 'agent access' : goal);
  const checks = $derived<[string, boolean][]>(goal === 'gate' ? [['At least one rule', d.rules.length > 0], ['Every rule is complete', !errs.some((e) => /^r\d/.test(e.f))], ['Targets a promotion segment', !!d.seg], ['A second person approves publishing', true]]
    : goal === 'environment' ? [['Name is free', !errs.some((e) => e.f === 'name')], ['Cluster is one Pacto reads', !errs.some((e) => e.f === 'cluster')], ["Limits inside the cluster's range", true], ['Ladders it joins come from the platform map', true]]
    : [['Scope chosen', true], ['Widening needs a second person', true]]);
  const bad = $derived(checks.filter((c) => !c[1]).length);
  const draftYaml = $derived(goal === 'environment' ? `# into the ${MAP_WORDS.doc} draft: environments[] and its placement\n${toYaml($state.snapshot(envNew))}`
    : (goal === 'gate' && !d.edit ? `# one gate per type on each step: a type already on the way into ${d.seg || '<environment>'} is refused GateAlreadyOnStep\n` : '') + (changes.map((c) => `# ${c.kind} ${c.name}\n${toYaml({ kind: c.kind, name: c.name, values: c.values })}`).join('\n---\n') || `# the ${kw} draft: nothing planned yet`));
  const railSpec = $derived(promptOf({ kind: `${kw} (draft)`, name: d.name || '(unnamed)', goal: `Create the ${kw} ${d.name || '(unnamed)'} in Pacto exactly as drafted below`,
    ev: [`Context: step ${step} of 4 (${CF_STEPS[step - 1] ?? 'Done'})`, `Draft:\n${draftYaml.split('\n').map((l) => '  ' + l).join('\n')}`], cmd: `pacto block plan ${kind}/${d.name || '<name>'}`, mcp: 'pacto_block_plan, then pacto_block_publish',
    steps: ['Run pacto_block_plan with the draft and fix every refusal at its field.', 'Stop before pacto_block_publish: a person reviews.'] }));
  $effect(() => {
    rail = {
      code: { title: `${kw} ${d.name || 'draft'}`, ref: `pacto block plan ${kind}`, cmd: `pacto block plan ${kind}/${d.name || '<name>'}`, mcp: 'pacto_block_plan', files: [{ name: `${d.name || 'draft'}.yaml`, kind: decls ? 'declarations the plan publishes' : 'the change the plan sends', text: decls || draftYaml }] },
      sum: `${d.name || kw} · ${bad ? `${bad} to do` : `✓ ${plural(checks.length, 'check')}`}`,
      sees: goal === 'gate' ? `A change into ${d.seg || '<environment>'} waits for: ${d.rules.length ? d.rules.map(ruleWords).join('; ') : 'no rule yet'}.`
        : goal === 'environment' ? `${Object.keys(d.joins).length ? ladders.filter((l) => d.joins[l.id]).map((l) => l.name).join(' · ') : 'On no ladder'}${d.where === 'namespace' ? ` · namespace ${d.ns || d.name || 'named after it'} on ${d.cluster || 'a cluster'}` : d.where === 'cluster' ? ` · cluster ${d.cluster || 'to pick'}` : ' · a virtual cluster per request'}`
        : `Agents can ${d.mode === 'read' ? 'read services, impact and status' : 'draft and propose changes; people approve each one'}.`,
      createsHead: goal === 'gate' ? 'Right now' : 'Pacto creates',
      creates: goal === 'gate' ? ['Changes already on their way keep their place; the gate holds the next ones.']
        : goal === 'environment' ? (d.where === 'vcluster' ? ['vcluster per request', 'NetworkPolicy default-deny'] : d.where === 'cluster' ? ['Cluster registration', 'IngressClass default'] : [`Namespace ${d.ns || d.name || '(named after it)'}`, 'ResourceQuota', 'LimitRange', ...(d.deny ? ['NetworkPolicy default-deny'] : [])])
        : [`Agent access ${d.name}`, `Acts in ${d.envs.join(', ') || 'no environment'}`, `${AGENT_LEVELS[d.mode as AgentLevel]?.[0] ?? d.mode}: ${(AGENT_TOOLS[d.mode as AgentLevel] ?? AGENT_TOOLS.read).join(', ')}`],
      avail: goal === 'gate' ? `Promotions ${segFrom || '<environment>'} → ${d.seg || '<environment>'}` : goal === 'environment' ? (d.where === 'vcluster' ? 'An environment offering' : d.cluster || 'No cluster yet') : (d.envs.join(', ') || 'No environment yet'),
      checks, errs: errs.filter((e) => tried[e.step] || touched[e.f]), spec: railSpec,
    };
  });
  const spec = $derived(promptOf({ kind, name: d.name || kind, goal: `Plan a new ${kind}`, cmd: `pacto block plan ${kind}/${d.name || '<name>'}`, mcp: 'pacto_block_plan',
    steps: [`Plan the ${kind} with pacto_block_plan: it writes nothing.`, 'Fix every refusal code the plan answers.', 'Stop before publishing: a person publishes it.'] }));
</script>

<svelte:window onhashchange={reroute} />
{#snippet ferr(f: string)}{@const e = fe(f)}<p class="ferr cf-err" id="cf-e-{f}" hidden={!e}>{#if e}{e.msg} <span class="mono cf-code">{e.code}</span>{/if}</p>{/snippet}

{#if d.edit && !published}<div class="callout" role="status"><b>Editing {kindWord} {d.edit}</b> Changes plan the published {kindWord} again. <button type="button" class="btn sm" data-cfstopedit="1" onclick={() => { d = fresh(goal); location.hash = cfHref(goal, 1); }}>Stop editing</button></div>{/if}
{#if published}
  <section class="peak" aria-labelledby="cf-h"><h2 id="cf-h" tabindex="-1"><span class="g g-ok" aria-hidden="true">✓</span> {d.name} is published</h2><p>Written to <code class="mono">{published}</code>.</p>{#if onDraft === 'ok'}<p data-cfondraft="1">It waits on the way into {d.seg} in the {MAP_WORDS.doc} draft until its {MAP_WORDS.review}.</p>{:else if onDraft}<p class="callout err" role="alert"><b class="mono">{onDraft[0]}</b> {onDraft[1]}</p>{/if}<div class="actions">{#if onDraft === 'ok'}<a class="btn primary" href={REVIEW}>{MAP_WORDS.review}</a>{/if}<a class="btn{onDraft === 'ok' ? '' : ' primary'}" data-cfback="1" href={back}>{backLabel}</a></div></section>
{:else if step === 1}
  {#if goal === 'environment'}
    <h2 id="cf-h" tabindex="-1">Where does it run?</h2>
    <fieldset class="fld"><legend>It runs on</legend><span class="cf-cards3">{#each [['namespace', 'A namespace on a cluster', 'services share the cluster; quotas keep them apart'], ['cluster', 'A whole cluster', 'the cluster is the environment'], ['vcluster', 'A new cluster per request', 'a virtual cluster for each team or pull request']] as [k, t, s] (k)}<label class="cf-card3" class:on={d.where === k}><input type="radio" name="cfwhere" data-cff="where" value={k} bind:group={d.where}><b>{t}</b><span class="more">{s}</span></label>{/each}</span></fieldset>
    <label class="fld"><span>Name</span><input data-cff="name" bind:value={d.name} oninput={() => (touched.name = true)} placeholder="staging" autocomplete="off" spellcheck="false" aria-describedby="cf-e-name" aria-invalid={fe('name') ? 'true' : undefined}></label>{@render ferr('name')}
    {#if d.where !== 'vcluster'}<label class="fld"><span>Cluster</span><select data-cff="cluster" bind:value={d.cluster} aria-describedby="cf-e-cluster">{#each clusters ?? [] as c (c)}<option value={c}>{c}</option>{/each}</select><small>{clusters ? 'Joined members only.' : 'Pacto could not read the joined clusters: unknown, not none.'} Not listed? <a href="#/sources/add-cluster">Add a cluster</a></small></label>{@render ferr('cluster')}{/if}
    {#if d.where === 'vcluster'}<label class="fld"><span>Environment offering</span><input data-cff="envOff" bind:value={d.envOff} oninput={() => (touched.envOff = true)} placeholder="registry.example.com/offerings/vcluster@sha256:…" autocomplete="off" spellcheck="false" aria-describedby="cf-e-envOff" aria-invalid={fe('envOff') ? 'true' : undefined}><small>The offering that creates each cluster, pinned by digest.</small></label>{@render ferr('envOff')}{/if}
    {#if d.where === 'namespace'}<label class="fld"><span>Namespace</span><input data-cff="ns" bind:value={d.ns} placeholder="the name" autocomplete="off" spellcheck="false"><small>Pacto creates it if it does not exist</small></label>{/if}
  {:else if goal === 'gate'}
    <h2 id="cf-h" tabindex="-1">Which promotions should this control?</h2><p class="more">A change waits at this gate on its way into the environment you pick, on one ladder.</p>
    {#each ladders as l (l.id)}<fieldset class="fld cf-segl"><legend>{l.name} <span class="more">{l.path.join(' → ')}</span></legend><span class="cf-segs">{#each l.path.slice(1) as to, i (to)}<label class="cf-card3" class:on={d.seg === to && d.segLad === l.id}><input type="radio" name="cfseg" data-cff="seg" data-seglad={l.id} value={to} checked={d.seg === to && d.segLad === l.id} onchange={() => { d.seg = to; d.segLad = l.id; }}><b>into {to}</b><span class="more">from {l.path[i]}</span><span class="tag">{l.name}</span></label>{/each}</span></fieldset>
    {:else}<p class="more">{map ? 'No ladder has two environments yet: add an environment first.' : 'Pacto could not read the ladders: unknown, not none.'}</p>{/each}{@render ferr('seg')}
    <label class="fld"><span>Name</span><input data-cff="name" bind:value={d.name} readonly={!!d.edit} oninput={() => (touched.name = true)} autocomplete="off" spellcheck="false" aria-describedby="cf-e-name" aria-invalid={fe('name') ? 'true' : undefined}></label>{@render ferr('name')}
  {:else}
    <h2 id="cf-h" tabindex="-1">What should agents be able to do?</h2>
    <fieldset class="fld"><legend>Agents may</legend><span class="cf-cards3">{#each Object.entries(AGENT_LEVELS) as [k, [t, s]] (k)}<label class="cf-card3" class:on={d.mode === k}><input type="radio" name="cfmode" data-cff="mode" value={k} bind:group={d.mode}><b>{t}</b><span class="more">{s}</span></label>{/each}</span></fieldset>
    <label class="fld"><span>Name</span><input data-cff="name" bind:value={d.name} readonly={!!d.edit} oninput={() => (touched.name = true)} autocomplete="off" spellcheck="false" aria-describedby="cf-e-name" aria-invalid={fe('name') ? 'true' : undefined}></label>{@render ferr('name')}
  {/if}
{:else if step === 2}
  {#if goal === 'environment'}
    <h2 id="cf-h" tabindex="-1">What can run there?</h2>
    {#if d.where === 'namespace'}<p class="more">Limits for all services in {d.ns || d.name || 'it'} together.</p><div class="cf-qgrid">{#each [['cpu', 'CPU for all services together', 'cores'], ['mem', 'Memory for all services together', 'GiB'], ['pods', 'Pods', 'pods'], ['defCpu', 'Default CPU per container', 'cores']] as const as [k, lab, u] (k)}<div class="cf-q"><label class="fld"><span>{lab}</span><span class="set-num"><input type="number" data-cff={k} bind:value={d[k]}><span aria-hidden="true">{u}</span></span><small>The plan checks it against the cluster's range</small></label></div>{/each}</div>
    {:else}<p class="more">{d.where === 'cluster' ? 'The whole cluster is the environment: no quotas between services.' : 'Each request gets its own virtual cluster, deleted when it expires.'}</p>{/if}
    <div class="form"><label class="chk"><input type="checkbox" data-cff="deny" bind:checked={d.deny}> Stop traffic from other namespaces</label><label class="fld"><span>Ingress</span><select data-cff="ingress" bind:value={d.ingress}><option value="internal">Internal</option><option value="public">Public</option></select></label></div>
    <p class="more">A temporary environment is declared by the service that needs it, in its contract. <a href="#/delivery?focus=env:temporary">Temporary environments</a> lists them and sets how long one may run.</p>
  {:else if goal === 'gate'}
    <h2 id="cf-h" tabindex="-1">What must a change pass?</h2><p class="more cf-total" role="status">{d.rules.length ? plural(d.rules.length, 'rule') : `Add the rules a change into ${d.seg} must pass.`}</p>
    <ol class="cf-rules">{#each d.rules as r, i (r.t)}<li class="cf-rule"><div class="cf-rule-f">{#if r.t === 'approval'}<input type="number" bind:value={r.n} aria-label="How many approvals"> approvals from <input bind:value={r.who} oninput={() => (touched['r' + i] = true)} placeholder="team:<name>, role:<name>" aria-label="Who approves" autocomplete="off" spellcheck="false"> never the author{:else if r.t === 'window'}Not on <span class="chips" role="group" aria-label="Days">{#each DAYS as x (x)}<label class="chk"><input type="checkbox" checked={r.days?.includes(x)} onchange={(e) => (r.days = e.currentTarget.checked ? [...(r.days ?? []), x] : (r.days ?? []).filter((y) => y !== x))}> {x}</label>{/each}</span> <input bind:value={r.hours} placeholder="hours, e.g. 09:00-17:00 (optional)" aria-label="Hours (optional)" autocomplete="off">{:else if r.t === 'readiness'}Readiness at least <input type="number" bind:value={r.min} aria-label="Minimum readiness">{:else if r.t === 'policy'}Satisfies <input bind:value={r.bundle} oninput={() => (touched['r' + i] = true)} placeholder="oci://registry/policies/pci@sha256:…" aria-label="Policy" autocomplete="off" spellcheck="false">{:else if r.t === 'progressive'}Waves of <input bind:value={r.waves} oninput={() => (touched['r' + i] = true)} aria-label="Waves in percent" autocomplete="off">% of the Stages, waiting <input bind:value={r.wait} data-cfwait={i} placeholder="10m (optional)" aria-label="Wait between waves" autocomplete="off" spellcheck="false"> between waves; hold while less than <input type="number" bind:value={r.budget} data-cfbudget={i} placeholder="none" aria-label="Error budget that must remain, in percent">% of the error budget remains{:else if r.t === 'external'}A signed verdict from <input bind:value={r.prov} oninput={() => (touched['r' + i] = true)} placeholder="security-scan" aria-label="Who signs the verdict" autocomplete="off" spellcheck="false">{:else}{ruleWords(r)}{/if}</div><span class="more">{ruleWords(r)}</span>{@render ferr('r' + i)}<button type="button" class="btn sm" data-cfrulerm={i} onclick={() => d.rules.splice(i, 1)}>Remove this rule</button></li>{/each}</ol>{@render ferr('rules')}
    <div class="cf-addrule" role="group" aria-label="Add a rule"><span class="more">Add a rule:</span> {#each GATE_TYPES as [t, l] (t)}<button type="button" class="btn sm" data-cfaddrule={t} disabled={d.rules.some((r) => r.t === t) || (!d.edit && onStep.has(t))} title={d.rules.some((r) => r.t === t) ? `${l} is already a rule of this gate; edit that rule instead.` : !d.edit && onStep.has(t) ? `${l} is already on the way into ${d.seg} (gate ${onStep.get(t)}): one gate per type on each step, so change that gate instead. GateAlreadyOnStep` : undefined} onclick={() => d.rules.push({ ...(NEW_RULE[t] ?? { t }) })}>Add {(l === 'Approval' ? 'Approvals' : l).toLowerCase()}</button> {/each}</div>
  {:else}
    <h2 id="cf-h" tabindex="-1">Limit it</h2>
    <fieldset class="fld"><legend>Environments it may act in</legend>{#each rungs as r (r)}<label class="chk"><input type="checkbox" data-cfagenv={r} checked={d.envs.includes(r)} onchange={(e) => (d.envs = e.currentTarget.checked ? [...d.envs, r] : d.envs.filter((x) => x !== r))}> {r}</label>{:else}<p class="more">{map ? 'No environment yet.' : 'Pacto could not read the environments: unknown, not none.'}</p>{/each}<small>From the platform map; production is off unless you turn it on</small></fieldset>
  {/if}
{:else if step === 3}
  {#if goal === 'gate'}
    <h2 id="cf-h" tabindex="-1">Where and who</h2><div class="cf-empty cf-skip"><span class="g g-ok" aria-hidden="true">✓</span><div><b>✓ nothing to choose</b><p class="more">This gate controls promotions {segFrom} → {d.seg} on the {segLadder?.name ?? ''} ladder. Its scope is that segment; change it in step 1.</p></div></div>
  {:else if goal === 'environment'}
    <h2 id="cf-h" tabindex="-1">Which ladders does it join, and where in each?</h2><p class="more">Pick none for a standalone environment.</p>
    {#each ladders as l (l.id)}<fieldset class="fld cf-ladj"><legend>Ladder {l.name}</legend><label class="chk"><input type="checkbox" data-cfjoin={l.id} checked={!!d.joins[l.id]} onchange={(e) => { if (e.currentTarget.checked) d.joins[l.id] = l.path[0]; else delete d.joins[l.id]; }}> Join {l.name}</label><label class="fld"><span>Position in {l.name}</span><select data-cfladpos={l.id} disabled={!d.joins[l.id]} bind:value={d.joins[l.id]}>{#each l.path as x, i (x)}<option value={x}>After {x}{l.path[i + 1] ? `, before ${l.path[i + 1]}` : ''}</option>{/each}</select></label></fieldset>
    {:else}<p class="more">{map ? 'No ladder yet: the environment stands alone.' : 'Pacto could not read the ladders: unknown, not none.'}</p>{/each}
  {:else}
    <h2 id="cf-h" tabindex="-1">Who may connect</h2><label class="fld"><span>Agent identities</span><input data-cff="ids" bind:value={d.ids} oninput={() => (touched.ids = true)} placeholder="system:serviceaccount:agents:reviewer" autocomplete="off" spellcheck="false" aria-describedby="cf-e-ids"><small>Subjects from your sign-in issuers, separated by commas. An agent acting for a person still gets only these tools.</small></label>{@render ferr('ids')}
  {/if}
{:else}
  <h2 id="cf-h" tabindex="-1">Review and publish</h2>
  <section class="cf-rev"><h3 class="h4">What happens</h3><p>{what}</p></section>
  {#if goal === 'environment'}
  {#if errs.length || envErr}<div class="cf-block" id="cf-blk">{#each errs as e (e.f)}<p>{e.msg} <span class="mono cf-code">{e.code}</span> <a href={href(e.step)}>Go to step {e.step}</a></p>{/each}{#if envErr}<p>{envErr[1]} <span class="mono cf-code">{envErr[0]}</span></p>{/if}</div>{/if}
  <div class="cf-nav"><span class="cf-nav-l"><a class="btn" href={cfHref(goal, 3)}>Back to where and who</a></span><span class="cf-nav-r"><AgentPrompt {spec} /><button type="button" class="btn primary" data-cfdraft="1" disabled={!!errs.length || !map} aria-describedby={errs.length || envErr ? 'cf-blk' : undefined} onclick={toDraft}>Add to the {MAP_WORDS.doc} draft</button></span></div>
  {:else}
  <section class="cf-rev"><h3 class="h4">Plan</h3>{#if busy && !plans.length}<p class="more" role="status">Pacto is planning {d.name}…</p>{:else if decls}<details class="cf-adv"><summary>Show the declarations the plan publishes</summary><!-- svelte-ignore a11y_no_noninteractive_tabindex --><pre class="code cf-code-pre" tabindex="0">{decls}</pre></details>{#if d.edit}{@const ch = plans.flatMap((p) => p.plan?.changed ?? [])}<p class="more" data-cfchanged="1">{plans.length ? ch.length ? `Changes ${ch.join(', ')}` : 'No change against the published gate' : ''}</p>{/if}{:else if !pErrs.length}<p class="more">{errs.length ? 'Fix the draft first: Pacto plans it once it is complete.' : 'Pacto plans the draft when you open this step.'}</p>{/if}<button type="button" class="btn sm" data-cfplan="1" disabled={busy || !!errs.length} onclick={preview}>Plan again</button></section>
  <section class="cf-rev"><h3 class="h4">Impact</h3><p>{goal === 'gate' ? 'Changes already on their way keep their place; the gate holds the next ones.' : 'No running service changes.'}</p></section>
  {#if errs.length || pErrs.length}<div class="cf-block" id="cf-blk">{#each errs as e (e.f)}<p>{e.msg} <span class="mono cf-code">{e.code}</span> <a href={href(e.step)}>Go to step {e.step}</a></p>{/each}{#each pErrs as e, i (i)}<p>{e.message} <span class="mono cf-code">{e.code}</span></p>{/each}</div>{/if}
  <div class="cf-nav"><span class="cf-nav-l"><a class="btn" href={href(3)}>Back to where and who</a></span><span class="cf-nav-r"><AgentPrompt {spec} /><button type="button" class="btn primary" data-cfpublish="1" disabled={!canPublish} aria-describedby={errs.length || pErrs.length ? 'cf-blk' : undefined} onclick={publish}>{goal === 'gate' || (goal === 'agent' && d.mode === 'propose') ? 'Request approval' : `Publish ${d.name || kind}`}</button></span></div>
  {/if}
{/if}
{#if step < 4 && !published}<div class="cf-nav"><span class="cf-nav-l">{#if step > 1}<a class="btn" href={href(step - 1)}>Back to {CF_STEPS[step - 2].toLowerCase()}</a>{/if}</span><span class="cf-nav-r"><button type="button" class="btn primary" data-cfnext={step} onclick={next}>Continue to {CF_STEPS[step].toLowerCase()}</button></span></div>{/if}
