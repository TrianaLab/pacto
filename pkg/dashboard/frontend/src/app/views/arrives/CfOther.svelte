<script lang="ts">
  import * as drafts from '../../data/draftStore.ts';
  import Act from '../../kit/Act.svelte';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { proposalOf } from '../../kit/propose.ts';
  import { PLATFORM, actor } from '../../../lib/session.svelte.ts';
  import { api } from '../../../lib/api.ts';
  // cfStep1..cfStep4 for agent access (#600, M12d): let agents act. Each step draws the fields over what Pacto reads (the
  // environments of the platform map) and Review and publish plans the draft through POST /api/block/plan as its block
  // kind, agent-access. The kernel answers each plan; a refusal is shown with its code, never as a success. Environments
  // and gates are edited in Build > Path to production, never here (#600 M16 phase 9).
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { plural, localTime } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { CF_STEPS, cfHref, cfDraftFor, slugName, type PlatformMap } from '../../data/api/arrives.ts';
  import { AGENT_LEVELS, AGENT_TOOLS, type AgentLevel } from '../../kit/vocab.ts';
  import { toYaml } from '../../data/api/delivery.ts';
  import type { CodeSpec, PromptSpec } from '../../ui.svelte.ts';

  // What the page's rail and Code show for this draft: CfView draws them beside the steps.
  export type CfOtherRail = { code: CodeSpec; sum: string; sees: string; creates: string[]; createsHead: string; avail: string; checks: [string, boolean][]; errs: { step: number; f: string; msg: string }[]; spec: PromptSpec };
  type Props = { goal: 'agent'; kind: string; step: number; map?: PlatformMap; rail?: CfOtherRail | null };
  let { goal, kind, step, map = null, rail = $bindable(null) }: Props = $props();
  // the agent accesses already published, read once: an identity one of them names is flagged on step 3 (R4-34)
  let grants = $state<{ name: string; ids: string[]; tools: number }[]>([]);
  void api.blockList({ kind: 'agent-access', pageSize: 100 }).then((l) => { grants = (l.blocks ?? []).map((b) => { const v = (b.values ?? {}) as { identities?: string[]; tools?: string[] }; return { name: b.name, ids: v.identities ?? [], tools: v.tools?.length ?? 0 }; }); }, () => {});

  type Draft = { name: string; mode: string; envs: string[]; ids: string; edit: string };
  const DEF: Partial<Draft> = { mode: 'read', name: 'agents-read-only' };
  const fresh = (): Draft => ({ name: '', mode: 'read', envs: [], ids: '', edit: '', ...DEF });
  // An edit names its target and the page it came from in the address (?edit=<name>&back=#/...): a stored draft is used
  // only for the flow the address names, so a new flow never opens as an old edit (#600 M15l).
  const addrOf = () => new URLSearchParams(location.hash.split('?')[1] ?? '');
  const backOf = () => { const b = addrOf().get('back') ?? ''; return /^#\/[\w/?=&%.:-]*$/.test(b) ? b : '#/build'; };
  let back = $state(backOf());
  const backLabel = $derived(back.startsWith('#/settings') ? 'Back to Settings' : back.startsWith('#/delivery') ? 'Back to Delivery' : 'Back to your platform');
  // ?mode= (Welcome's "Propose changes") starts a new agent access at that level
  function load(g: string): Draft {
    let x: Draft; try { x = { ...fresh(), ...cfDraftFor(drafts.read<Partial<Draft>>('wizard', g)?.value ?? {}, addrOf().get('edit') ?? '') }; } catch { x = fresh(); }
    const m = addrOf().get('mode');
    if (!x.edit && m && m in AGENT_LEVELS && m !== x.mode) { x.mode = m; if (x.name === DEF.name) x.name = `agents-${m === 'propose' ? 'propose' : 'read-only'}`; }
    return x;
  }
  // svelte-ignore state_referenced_locally
  let d = $state(load(goal));
  // a link to this flow that names another edit (or none) starts that flow, never the one in memory
  const reroute = () => { if (location.hash.startsWith('#/build/new') && (addrOf().get('edit') ?? '') !== d.edit) { d = load(goal); back = backOf(); } };
  // each step's address keeps the edit and where it returns
  const href = (s: number) => cfHref(goal, s, d.edit ? { edit: d.edit, back: back === '#/build' ? '' : back } : {});

  const rungs = $derived(map?.rungs.map((r) => r.name) ?? []);

  // the mistakes a draft has, each with the step that fixes it
  type Err = { step: number; f: string; code: string; msg: string };
  const errs = $derived.by(() => {
    const out: Err[] = [];
    if (!/^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/.test(d.name)) out.push({ step: 1, f: 'name', code: 'NameInvalid', msg: 'A name is lower-case letters, digits and dashes, at most 63 characters.' });
    if (!d.ids.trim()) out.push({ step: 3, f: 'ids', code: 'ParameterRequired', msg: 'Name at least one agent identity.' });
    return out;
  });
  const kindWord = $derived(kind.replace(/-/g, ' '));
  const fe = (f: string) => errs.find((e) => e.f === f && (tried[e.step] || touched[f]));
  let tried = $state<Record<number, boolean>>({});
  let touched = $state<Record<string, boolean>>({});
  const next = () => { const bad = errs.filter((e) => e.step === step); if (bad.length) { tried[step] = true; return; } location.hash = href(step + 1); };

  // The block the draft plans: agent access is one agent-access document. Nothing Pacto invents beyond the draft's fields.
  type Change = { kind: string; name: string; values: Record<string, unknown> };
  const granted = $derived(d.ids.split(/[\s,]+/).filter(Boolean).flatMap((id) => grants.filter((g) => g.ids.includes(id) && g.name !== d.edit).map((g) => ({ id, grant: g.name, tools: g.tools ? plural(g.tools, 'tool') : '' }))));
  const changes = $derived<Change[]>([{ kind: 'agent-access', name: d.name, values: { identities: d.ids.split(/[\s,]+/).filter(Boolean), tools: AGENT_TOOLS[d.mode as AgentLevel] ?? AGENT_TOOLS.read, namespaces: ['*'], ...(d.envs.length ? { environments: d.envs.map(slugName) } : {}) } }]);
  // agent access is the platform team's: who signed in off it proposes it to them (kit/propose.ts); before the sign-in the flow plans
  // a publish, and blockFlow reads the proposal again once the sign-in says who they are
  const flow = createBlockFlow(() => changes, { named: true, propose: () => (actor().name ? proposalOf(PLATFORM)?.team ?? '' : '') });
  const plans = $derived(flow.plans);
  const busy = $derived(flow.busy);
  const published = $derived(flow.published.map((x) => x.ref).join(', '));
  // the draft lives in the one draft store (data/draftStore.ts) until it is published: then it is forgotten, so the next flow starts empty
  $effect(() => { const snap = $state.snapshot(d); if (published) drafts.clear('wizard', goal); else drafts.save('wizard', goal, snap); });
  // Plan again numbers each plan, so a plan that comes back the same still shows it ran again
  let plannedAt = $state(''), planN = $state(0);
  const preview = () => flow.preview().finally(() => { plannedAt = localTime(Date.now()); planN++; });
  const publish = () => flow.publish();
  const sig = $derived(JSON.stringify(changes));
  let planned = '';
  $effect(() => { if (step === 4 && !errs.length && sig !== planned) { planned = sig; void preview(); } });
  const pErrs = $derived(flow.errs);
  const decls = $derived(plans.filter((p) => p.plan?.declarations).map((p) => `# ${p.c.kind} ${p.c.name}\n${p.plan!.declarations}`).join('\n'));
  const canPublish = $derived(flow.ready);
  const what = $derived(`Agents with ${d.name || '<name>'} ${d.mode === 'read' ? 'read services, impact and status.' : 'draft and propose changes; a person approves each one. Publishing needs a second person to approve.'}`);
  // the rail: what teams see, what Pacto creates, where it is available and the checks, as cfRail words them
  const kw = 'agent access';
  const checks: [string, boolean][] = [['Scope chosen', true], ['Widening needs a second person', true]];
  const bad = $derived(checks.filter((c) => !c[1]).length);
  const draftYaml = $derived(changes.map((c) => `# ${c.kind} ${c.name}\n${toYaml({ kind: c.kind, name: c.name, values: c.values })}`).join('\n---\n'));
  const railSpec = $derived(promptOf({ kind: `${kw} (draft)`, name: d.name || '(unnamed)', goal: `Create the ${kw} ${d.name || '(unnamed)'} in Pacto exactly as drafted below`,
    ev: [`Context: step ${step} of 4 (${CF_STEPS[step - 1] ?? 'Done'})`, `Draft:\n${draftYaml.split('\n').map((l) => '  ' + l).join('\n')}`], cmd: `pacto block plan ${kind}/${d.name || '<name>'}`, mcp: 'pacto_block_plan, then pacto_block_publish',
    steps: ['Run pacto_block_plan with the draft and fix every refusal at its field.', 'Stop before pacto_block_publish: a person reviews.'] }));
  $effect(() => {
    rail = {
      code: { title: `${kw} ${d.name || 'draft'}`, ref: '', cmd: `pacto block plan ${kind}/${d.name || '<name>'}`, mcp: 'pacto_block_plan', files: [{ name: `${d.name || 'draft'}.yaml`, kind: decls ? 'declarations the plan publishes' : 'the change the plan sends', text: decls || draftYaml }] },
      sum: `${d.name || kw} · ${bad ? `${bad} to do` : `✓ ${plural(checks.length, 'check')}`}`,
      sees: `Agents can ${d.mode === 'read' ? 'read services, impact and status' : 'draft and propose changes; people approve each one'}.`,
      createsHead: 'Pacto creates',
      creates: [`Agent access ${d.name}`, `Acts in ${d.envs.join(', ') || 'no environment'}`, `${AGENT_LEVELS[d.mode as AgentLevel]?.[0] ?? d.mode}: ${AGENT_LEVELS[d.mode as AgentLevel]?.[1] ?? AGENT_LEVELS.read[1]}`],
      avail: d.envs.join(', ') || 'No environment yet',
      checks, errs: errs.filter((e) => tried[e.step] || touched[e.f]), spec: railSpec,
    };
  });
  const spec = $derived(promptOf({ kind, name: d.name || kind, goal: `Plan a new ${kind}`, cmd: `pacto block plan ${kind}/${d.name || '<name>'}`, mcp: 'pacto_block_plan',
    steps: [`Plan the ${kind} with pacto_block_plan: it writes nothing.`, 'Fix every refusal code the plan answers.', 'Stop before publishing: a person publishes it.'] }));
</script>

<svelte:window onhashchange={reroute} />
{#snippet ferr(f: string)}{@const e = fe(f)}<p class="ferr cf-err" id="cf-e-{f}" hidden={!e} data-code={e?.code}>{#if e}{e.msg}{/if}</p>{/snippet}

{#if d.edit && !published}<div class="callout" role="status"><b>Editing {kindWord} {d.edit}</b> Changes plan the published {kindWord} again. <button type="button" class="btn sm" data-cfstopedit="1" onclick={() => { d = fresh(); location.hash = cfHref(goal, 1); }}>Stop editing</button></div>{/if}
{#if published}
  <section class="peak" aria-labelledby="cf-h"><h2 id="cf-h" tabindex="-1"><span class="g g-ok" aria-hidden="true">✓</span> {d.name} is published</h2><p>Written to <code class="mono">{published}</code>.</p><div class="actions"><a class="btn primary" data-cfback="1" href={back}>{backLabel}</a></div></section>
{:else if step === 1}
    <h2 id="cf-h" tabindex="-1">What should agents be able to do?</h2>
    <fieldset class="fld"><legend>Agents may</legend><span class="cf-cards3">{#each Object.entries(AGENT_LEVELS) as [k, [t, s]] (k)}<label class="cf-card3" class:on={d.mode === k}><input type="radio" name="cfmode" data-cff="mode" value={k} bind:group={d.mode}><b>{t}</b><span class="more">{s}</span></label>{/each}</span></fieldset>
    <label class="fld"><span>Name</span><input data-cff="name" bind:value={d.name} readonly={!!d.edit} oninput={() => (touched.name = true)} autocomplete="off" spellcheck="false" aria-describedby="cf-e-name" aria-invalid={fe('name') ? 'true' : undefined}></label>{@render ferr('name')}
{:else if step === 2}
    <h2 id="cf-h" tabindex="-1">Limit it</h2>
    <fieldset class="fld"><legend>Environments it may act in</legend>{#each rungs as r (r)}<label class="chk"><input type="checkbox" data-cfagenv={r} checked={d.envs.includes(r)} onchange={(e) => (d.envs = e.currentTarget.checked ? [...d.envs, r] : d.envs.filter((x) => x !== r))}> {r}</label>{:else}<p class="more">{map ? 'No environment yet.' : 'Pacto could not read the environments: unknown, not none.'}</p>{/each}<small>From the platform map; production is off unless you turn it on</small></fieldset>
{:else if step === 3}
    <h2 id="cf-h" tabindex="-1">Who may connect</h2><label class="fld"><span>Agent identities</span><input data-cff="ids" bind:value={d.ids} oninput={() => (touched.ids = true)} placeholder="system:serviceaccount:agents:reviewer" autocomplete="off" spellcheck="false" aria-describedby="cf-e-ids"><small>Subjects from your sign-in issuers, separated by commas. An agent acting for a person still gets only these tools.</small></label>{@render ferr('ids')}
    <!-- R4-34 (RC58): an identity another agent access already names is flagged here, before Review -->
    {#each granted as g (g.id + g.grant)}<p class="callout warn" role="status" data-cf-granted={g.id}>{g.id} already has the agent access {g.grant}{g.tools ? ` (${g.tools})` : ''}. <a href="#/settings/agents">See it in Settings › Agents</a>: edit that one instead, or this grant adds to it.</p>{/each}
{:else}
  <h2 id="cf-h" tabindex="-1">Review and publish</h2>
  <section class="cf-rev"><h3 class="h4">What happens</h3><p>{what}</p></section>
  <section class="cf-rev"><h3 class="h4">Plan</h3>{#if busy && !plans.length}<p class="more" role="status">Pacto is planning {d.name}…</p>{:else if decls}<details class="cf-adv"><summary>Show the declarations the plan publishes</summary><!-- svelte-ignore a11y_no_noninteractive_tabindex --><pre class="code cf-code-pre" tabindex="0">{decls}</pre></details>{#if d.edit}{@const ch = plans.flatMap((p) => p.plan?.changed ?? [])}<p class="more" data-cfchanged="1">{plans.length ? ch.length ? `Changes ${ch.join(', ')}` : 'No change against the published gate' : ''}</p>{/if}{:else if !pErrs.length}<p class="more">{errs.length ? 'Fix the draft first: Pacto plans it once it is complete.' : 'Pacto plans the draft when you open this step.'}</p>{/if}<Act action="local" class="btn sm" data-cfplan="1" {busy} why={errs[0] ? `Fix this first: ${errs[0].msg}` : ""} onclick={preview}>Plan again</Act>{#if plannedAt && !busy}<span class="more" role="status" data-cfplanned> Plan {planN}, made at {plannedAt}.</span>{/if}</section>
  <section class="cf-rev"><h3 class="h4">Impact</h3><p>No running service changes.</p></section>
  {#if errs.length || pErrs.length}<div class="cf-block" id="cf-blk">{#each errs as e (e.f)}<p>{e.msg}<span class="cf-code" data-code={e.code}></span> <a href={href(e.step)}>Go to step {e.step}</a></p>{/each}{#each pErrs as e, i (i)}<p>{e.message}<span class="cf-code" data-code={e.code}></span></p>{/each}</div>{/if}
  <div class="cf-nav"><span class="cf-nav-l"><a class="btn" href={href(3)}>Back to where and who</a></span><span class="cf-nav-r"><AgentPrompt {spec} /><button type="button" class="btn primary" data-cfpublish="1" disabled={!canPublish} aria-describedby={errs.length || pErrs.length ? 'cf-blk' : undefined} onclick={publish}>{d.mode === 'propose' ? 'Request approval' : `Publish ${d.name || kind}`}</button></span></div>
{/if}
{#if step < 4 && !published}<div class="cf-nav"><span class="cf-nav-l">{#if step > 1}<a class="btn" href={href(step - 1)}>Back to {CF_STEPS[step - 2].toLowerCase()}</a>{/if}</span><span class="cf-nav-r"><Act action="local" class="btn primary" data-cfnext={step} why={errs.find((e) => e.step === step)?.msg ?? ''} onclick={next}>Continue to {CF_STEPS[step].toLowerCase()}</Act></span></div>{/if}
