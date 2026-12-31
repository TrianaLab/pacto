<script lang="ts">
  import FactFig from '../../kit/FactFig.svelte';
  import { untrack } from 'svelte';
  import { docsAt } from '../../kit/docs.ts';
  import { figAttrs } from '../../data/figures.ts';
  import { agentProposes, agentReadsOnly } from '../../data/flows/states.ts';
  import { EMPTY_LINE } from '../../data/flows/words.ts';
  import { idKey, idSaid } from '../../data/flows/states.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import * as drafts from '../../data/draftStore.ts';
  import Act from '../../kit/Act.svelte';
  import ChangeFlow from '../../kit/ChangeFlow.svelte';
  import { valueOr, required, validation, form } from '../../kit/validation.ts';
  import { FieldCheck, ruleCheck } from '../../kit/fieldCheck.svelte.ts';
  import type { Snippet } from 'svelte';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { proposalOf } from '../../kit/propose.ts';
  import { PLATFORM, actor } from '../../../lib/session.svelte.ts';
  import { listBlocks, CF_STEPS, cfHref, cfDraftFor, slugName, type PlatformMap, toYaml } from '../../data/flows/reads.ts';
  // cfStep1..cfStep4 for agent access (#600, M12d): let agents act. Each step draws the fields over what Pacto reads (the
  // environments of the platform map) and Review and publish plans the draft through POST /api/block/plan as its block
  // kind, agent-access. The kernel answers each plan; a refusal is shown with its code, never as a success. Environments
  // and gates are edited in Build > Path to production, never here (#600 M16 phase 9).
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { plural, localTime } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { AGENT_LEVELS, AGENT_TOOLS, agentLevelOf, type AgentLevel } from '../../kit/vocab.ts';
  import { toast, type CodeSpec, type PromptSpec } from '../../ui.svelte.ts';

  // What the page's rail and Code show for this draft: CfView draws them beside the steps.
  // R15-forms (H3): the checks and the summary line are snippets drawn here from the steps' one result, so no verdict is
  // bound out to the page; checks takes the page's jump to a step's field
  export type CfOtherRail = { code: CodeSpec; sum: Snippet; sees: string; creates: string[]; createsHead: string; avail: string; checks: Snippet<[(st: number, f: string) => void]>; spec: PromptSpec };
  type Props = { goal: 'agent'; kind: string; step: number; map?: PlatformMap; rail?: CfOtherRail | null };
  let { goal, kind, step, map = null, rail = $bindable(null) }: Props = $props();
  // the agent accesses already published, read once: an identity one of them names is flagged on step 3 (R4-34), and a grant
  // of the name this flow makes is added to, never replaced by a second document (R5-30, RC58)
  // ponytail: one page of 100 grants; page through them when an installation holds more
  let grants = $state<{ name: string; ids: string[]; tools: number; values: Record<string, unknown> }[]>([]);
  void listBlocks({ kind: 'agent-access', pageSize: 100 }).then((l) => { grants = (l.blocks ?? []).map((b) => { const v = (b.values ?? {}) as { identities?: string[]; tools?: string[] }; return { name: b.name, ids: v.identities ?? [], tools: v.tools?.length ?? 0, values: (b.values ?? {}) as Record<string, unknown> }; }); }, () => {});

  type Draft = { name: string; mode: string; envs: string[]; ids: string; edit: string };
  // the name starts as a suggestion that follows the level (agents-read-only, agents-propose), shown as the field's
  // placeholder and used while the field is empty (kit/validation.ts valueOr), so it is never typed over or lost (R5-12)
  const DEF: Partial<Draft> = { mode: 'read' };
  const fresh = (): Draft => ({ name: '', mode: 'read', envs: [], ids: '', edit: '', ...DEF });
  // An edit names its target and the page it came from in the address (?edit=<name>&back=#/...): a stored draft is used
  // only for the flow the address names, so a new flow never opens as an old edit (#600 M15l).
  const addrOf = () => new URLSearchParams(location.hash.split('?')[1] ?? '');
  const backOf = () => { const b = addrOf().get('back') ?? ''; return /^#\/[\w/?=&%.:-]*$/.test(b) ? b : '#/build'; };
  let back = $state(backOf());
  const backLabel = $derived(back.startsWith('#/settings') ? 'Back to Settings' : back.startsWith('#/build/path/agents') ? 'Back to agent access' : back.startsWith('#/delivery') ? 'Back to Delivery' : 'Back to your platform');
  // ?mode= (Welcome's "Propose changes") starts a new agent access at that level
  function load(g: string): Draft {
    let x: Draft; try { x = { ...fresh(), ...cfDraftFor(drafts.read<Partial<Draft>>('wizard', g)?.value ?? {}, addrOf().get('edit') ?? '') }; } catch { x = fresh(); }
    const m = addrOf().get('mode');
    if (!x.edit && m && m in AGENT_LEVELS && m !== x.mode) { x.mode = m; if (/^agents-(read-only|propose)$/.test(x.name)) x.name = ''; }
    return x;
  }
  // svelte-ignore state_referenced_locally
  let d = $state(load(goal));
  // a link to this flow that names another edit (or none) starts that flow, never the one in memory
  const reroute = () => { if (/^#\/build\/new(\?|$)/.test(location.hash) && (addrOf().get('edit') ?? '') !== d.edit) { d = load(goal); back = backOf(); } };
  // each step's address keeps the edit and where it returns
  const href = (s: number) => cfHref(goal, s, d.edit ? { edit: d.edit, back: back === '#/build' ? '' : back } : {});

  const rungs = $derived(map?.rungs.map((r) => r.name) ?? []);
  // R6-13 (RC64): one meaning for no environment chosen, said alike by the review, the side card and step 2: the grant
  // leaves environments out, so it acts wherever its tools reach
  const envSaid = $derived(d.envs.join(', ') || 'every environment, not limited to any');
  const suggested = $derived(`agents-${agentProposes(d) ? 'propose' : 'read-only'}`);
  const nm = $derived(valueOr(d.name, suggested));

  // R15-forms (RC05): the name is judged by the server's name rule (POST /api/field-check) as it is typed, and the
  // identities are present (required(), the one client rule): the steps' one result, each reason at the step that sets it
  const nfc = new FieldCheck(() => ruleCheck('name', 'agent access', nm, 'name'));
  const stepOf = (f: string) => (f === 'ids' ? 3 : 1);
  const kindWord = $derived(kind.replace(/-/g, ' '));
  let tried = $state<Record<number, boolean>>({});
  let touched = $state<Record<string, boolean>>({});
  const shows = (f: string) => !!(tried[stepOf(f)] || touched[f]);
  const stepWhy = (n: number) => wv.reasons.find((r) => stepOf(r.field) === n)?.why ?? '';
  const next = () => { if (stepWhy(step)) { tried[step] = true; return; } location.hash = href(step + 1); };

  // The block the draft plans: agent access is one agent-access document. Nothing Pacto invents beyond the draft's fields.
  type Change = { kind: string; name: string; values: Record<string, unknown> };
  let idTyped = $state('');
  // the chips, and a name typed but not added yet (it counts, as the field it replaced did)
  const chips = $derived(d.ids.split(/[\s,]+/).filter(Boolean));
  const ids = $derived([...new Set([...chips, ...idTyped.split(/[\s,]+/).filter(Boolean)])]);
  const idsSaid = $derived(ids.join(', '));
  // R17-07: the identities every grant already names, to pick from; one typed by name is added as a chip
  const knownIds = $derived([...new Set(grants.flatMap((g) => g.ids))]);
  const addTyped = () => { if (!idTyped.trim()) { toast('Type an agent identity first, then add it.'); return; } d.ids = ids.join(', '); idTyped = ''; touched.ids = true; };
  const wv = $derived(validation([...nfc.rules, required('ids', idsSaid, 'at least one agent identity')]));
  // R5-30 (RC58): a grant of this name exists already: the change adds to it (its identities kept, the new ones added),
  // and the review says so, so one agent level is one document in Build › The platform › Agent access
  const same = $derived(d.edit ? null : grants.find((g) => g.name === nm) ?? null);
  const granted = $derived(ids.flatMap((id) => grants.filter((g) => g.ids.some((x) => idKey(x) === idKey(id)) && g.name !== d.edit && g.name !== nm).map((g) => ({ id: idSaid(id), grant: g.name, tools: g.tools ? plural(g.tools, 'tool') : '' }))));
  const changes = $derived<Change[]>([{ kind: 'agent-access', name: nm, values: { ...(same?.values ?? {}), identities: [...([...(same?.ids ?? []), ...ids].reduce((m, x) => (m.has(idKey(x)) ? m : m.set(idKey(x), x)), new Map<string, string>())).values()], tools: AGENT_TOOLS[d.mode as AgentLevel] ?? AGENT_TOOLS.read, namespaces: ['*'], ...(d.envs.length ? { environments: d.envs.map(slugName) } : {}) } }]);
  const added = $derived((same ? ids.filter((x) => !same.ids.some((y) => idKey(y) === idKey(x))) : ids).map(idSaid));
  // agent access is the platform team's: who signed in off it proposes it to them (kit/propose.ts); before the sign-in the flow plans
  // a publish, and blockFlow reads the proposal again once the sign-in says who they are
  const flow = createBlockFlow(() => changes, { named: true, propose: () => (actor().name ? proposalOf(PLATFORM)?.team ?? '' : '') });
  const plans = $derived(flow.plans);
  const busy = $derived(flow.busy);
  const published = $derived(flow.published.map((x) => x.ref).join(', '));
  // the draft lives in the one draft store (data/draftStore.ts) until it is published: then it is forgotten, so the next flow starts empty
  // RC46 (R11-07): the draft is kept from the person's first input, never on a visit: opening the flow, a step's address or
  // an edit prefilled with the grant as published writes nothing
  // svelte-ignore state_referenced_locally
  let typed = $state(!!drafts.read('wizard', goal));
  const input = () => { typed = true; };
  $effect(() => { const snap = $state.snapshot(d); if (published) drafts.clear('wizard', goal); else if (typed) drafts.save('wizard', goal, snap, { base: { rev: '' }, source: snap.edit ? `edit:${snap.edit}` : 'new', blank: fresh() }); });
  // an edit with no draft of its own opens on the grant as published (Settings' Edit and Let it propose name it in the
  // address, ?edit=<name>&mode=<level>), read here once the grants are read
  // svelte-ignore state_referenced_locally
  let prefilled = !!drafts.read('wizard', goal);
  $effect(() => { if (prefilled || !d.edit) return; const g = grants.find((x) => x.name === d.edit); if (!g) return; prefilled = true; const m = addrOf().get('mode'); untrack(() => { d = { ...d, mode: m && m in AGENT_LEVELS ? m : agentLevelOf(g.values.tools), ids: g.ids.join(', '), envs: Array.isArray(g.values.environments) ? (g.values.environments as unknown[]).map(String) : [] }; }); });
  // Plan again numbers each plan, so a plan that comes back the same still shows it ran again
  let plannedAt = $state(''), planN = $state(0);
  const preview = () => flow.preview().finally(() => { plannedAt = localTime(Date.now()); planN++; });
  const sig = $derived(JSON.stringify(changes));
  let planned = '';
  $effect(() => { if (step === 4 && wv.ok && sig !== planned) { planned = sig; void preview(); } });
  const decls = $derived(plans.filter((p) => p.plan?.declarations).map((p) => `# ${p.c.kind} ${p.c.name}\n${p.plan!.declarations}`).join('\n'));
  const what = $derived(`Agents with ${nm} ${agentReadsOnly(d) ? 'read services, impact and status.' : 'draft and propose changes; a person approves each one. Publishing needs a second person to approve.'}`);
  // the one planned change in sentences (R5-03, RC64): every value the steps collected, each once
  const sentences = $derived(([
    { text: same ? `Add ${added.join(', ') || 'no new identity'} to the agent access ${nm}, which already names ${factSaid(fact('agent.identities', { object: same.name }), 'identities')}` : d.edit ? `Change the agent access ${nm}` : `Create the agent access ${nm}` },
    { text: `Level: ${AGENT_LEVELS[d.mode as AgentLevel]?.[0] ?? d.mode} (${AGENT_LEVELS[d.mode as AgentLevel]?.[1] ?? ''})` },
    { text: `Environments: ${envSaid}` },
    { text: `Identities: ${ids.map(idSaid).join(', ') || 'none yet'}` },
  ] as { text: string }[]).map((x) => ({ ...x, of: `agent-access/${nm}` })));
  // the rail: what teams see, what Pacto creates, where it is available and the checks, as cfRail words them
  const kw = 'agent access';
  // R5-12 (RC05): the rail's checks are the same validation result Continue reads, never a count that passes while
  // Continue is off
  const railAny = $derived(wv.reasons.some((r) => shows(r.field)));
  const draftYaml = $derived(changes.map((c) => `# ${c.kind} ${c.name}\n${toYaml({ kind: c.kind, name: c.name, values: c.values })}`).join('\n---\n'));
  const railSpec = $derived(promptOf({ kind: `${kw} (draft)`, name: d.name || '(unnamed)', goal: `Create the ${kw} ${d.name || '(unnamed)'} in Pacto exactly as drafted below`,
    ev: [`Context: step ${step} of 4 (${CF_STEPS[step - 1] ?? 'Done'})`, `Draft:\n${draftYaml.split('\n').map((l) => '  ' + l).join('\n')}`], cmd: `pacto block plan ${kind}/${d.name || '<name>'}`, mcp: 'pacto_block_plan, then pacto_block_publish',
    steps: ['Run pacto_block_plan with the draft and fix every refusal at its field.', 'Stop before pacto_block_publish: a person reviews.'] }));
  $effect(() => {
    rail = {
      code: { title: `${kw} ${nm}`, ref: '', cmd: `pacto block plan ${kind}/${d.name || '<name>'}`, mcp: 'pacto_block_plan', files: [{ name: `${nm}.yaml`, kind: decls ? 'declarations the plan publishes' : 'the change the plan sends', text: decls || draftYaml }] },
      sum: railSum,
      sees: `Agents can ${agentReadsOnly(d) ? 'read services, impact and status' : 'draft and propose changes; people approve each one'}.`,
      createsHead: 'Pacto creates',
      creates: [same ? `Adds to the agent access ${nm}` : `Agent access ${nm}`, `Acts in ${envSaid}`, `${AGENT_LEVELS[d.mode as AgentLevel]?.[0] ?? d.mode}: ${AGENT_LEVELS[d.mode as AgentLevel]?.[1] ?? AGENT_LEVELS.read[1]}`],
      avail: envSaid,
      checks: railChecks, spec: railSpec,
    };
  });
  const spec = $derived(promptOf({ kind, name: d.name || kind, goal: `Plan a new ${kind}`, cmd: `pacto block plan ${kind}/${d.name || '<name>'}`, mcp: 'pacto_block_plan',
    steps: [`Plan the ${kind} with pacto_block_plan: it writes nothing.`, 'Fix every refusal code the plan answers.', 'Stop before publishing: a person publishes it.'] }));
</script>

<svelte:window onhashchange={reroute} />
<!-- R5-04 (RC50): step 4 is the one Review and publish (ChangeFlow), its result named from the planned change -->
{#snippet review()}
  {#if !published && !wv.ok}<div class="cf-block" id="cf-blk">{#each wv.reasons as e (e.field)}<p><span data-ferr="">{e.why}</span><span class="cf-code" data-code={nfc.at(e.field)[0]?.code ?? (e.field ? 'ParameterRequired' : '')}></span> <a href={href(stepOf(e.field))}>Go to step {stepOf(e.field)}</a></p>{/each}</div>{/if}
  <ChangeFlow {flow} owner={PLATFORM} kind="agent-access" name={nm} what={nm} home="#/build/path/agents" {sentences} steps={false} notes={[what]} blocked={wv.why} done={same ? `${added.join(', ') || 'Nothing new'} can use the agent access ${nm}.` : `The agent access ${nm} is published.`} after={{ text: 'Every agent access is listed in Agent access.', href: back, act: backLabel }}>
    {#snippet edit()}{#if plannedAt && !busy}<p class="more" role="status" data-cfplanned>Plan {planN}, made at {plannedAt}.</p>{/if}<div class="cf-nav"><span class="cf-nav-l"><a class="btn" href={href(3)}>Back to where and who</a></span><span class="cf-nav-r"><AgentPrompt {spec} /></span></div>{/snippet}
  </ChangeFlow>
{/snippet}
{#snippet ferr(f: string)}{@const m = shows(f) ? wv.of(f) : ''}<p class="ferr cf-err" id="cf-e-{f}" hidden={!m} data-code={m ? nfc.at(f)[0]?.code ?? 'ParameterRequired' : undefined}>{m}</p>{/snippet}
{#snippet railSum()}{nm} · {wv.ok ? '✓ every check passes' : 'to do'}{/snippet}
{#snippet railChecks(jump: (st: number, f: string) => void)}<section class="cf-p cf-checks"><h2 class="h4">Checks</h2><p class={railAny ? 'bad' : 'ok'}>{#if railAny}<span class="g g-err" aria-hidden="true">✕</span> Things to fix{:else}<span class="g g-ok" aria-hidden="true">✓</span> {wv.ok ? 'Every check passes' : 'The other checks pass; some wait for your choices'}{/if}</p>{#if railAny}<ul class="cf-res">{#each wv.reasons as e (e.field)}{#if shows(e.field)}<li><button type="button" class="linkish" data-cfjump="{stepOf(e.field)}|{e.field}" onclick={() => jump(stepOf(e.field), e.field)}><span data-ferr="">{e.why}</span></button></li>{/if}{/each}</ul>{/if}</section>{/snippet}

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="cf-other" style="display: contents" use:form={wv} oninput={input} onchange={input} onclick={(e) => { if ((e.target as Element).closest('button')) input(); }}>
{#if d.edit && !published}<div class="callout" role="status"><b>Editing {kindWord} {d.edit}</b> Changes plan the published {kindWord} again. <button type="button" class="btn sm" data-cfstopedit="1" onclick={() => { d = fresh(); location.hash = cfHref(goal, 1); }}>Stop editing</button></div>{/if}
{#if published}{@render review()}
{:else if step === 1}
    <h2 id="cf-h" tabindex="-1">What should agents be able to do?</h2>
    <fieldset class="fld"><legend>Agents may</legend><span class="cf-cards3">{#each Object.entries(AGENT_LEVELS) as [k, [t, s]] (k)}<label class="cf-card3" class:on={d.mode === k}><input type="radio" name="cfmode" data-cff="mode" value={k} bind:group={d.mode}><b>{t}</b><span class="more">{s}</span></label>{/each}</span></fieldset>
    <label class="fld"><span>Name</span><input data-cff="name" bind:value={d.name} placeholder={suggested} readonly={!!d.edit} oninput={() => (touched.name = true)} autocomplete="off" spellcheck="false" aria-describedby="cf-e-name cf-h-name" aria-invalid={nfc.invalid('name', !!(tried[1] || touched.name))}><small id="cf-h-name">How the grant reads in Agent access. Left empty it is {suggested}{grants.some((g) => g.name === suggested) ? `, which exists already: this adds to it` : ''}.</small></label>{@render ferr('name')}
{:else if step === 2}
    <h2 id="cf-h" tabindex="-1">Limit it</h2>
    <fieldset class="fld"><legend>Environments it may act in</legend>{#each rungs as r (r)}<label class="chk"><input type="checkbox" data-cfagenv={r} checked={d.envs.includes(r)} onchange={(e) => (d.envs = e.currentTarget.checked ? [...d.envs, r] : d.envs.filter((x) => x !== r))}> {r}</label>{:else}<p class="more">{map ? EMPTY_LINE.envs : 'Pacto could not read the environments: unknown, not none.'}</p>{/each}<small>From the platform map. With none chosen it acts in every environment its tools reach; choose some to limit it</small></fieldset>
{:else if step === 3}
    <h2 id="cf-h" tabindex="-1">Who may connect</h2><fieldset class="fld" data-cf-ids><legend>Who may connect as this agent</legend><ul class="pe-chips" aria-label="Agent identities">{#each chips as x (x)}<li class="pe-chip">{x}<button type="button" aria-label="Remove {x}" data-cf-id-rm={x} onclick={() => { d.ids = chips.filter((y) => y !== x).join(', '); touched.ids = !!d.ids; }}>×</button></li>{:else}<li class="more">None yet.</li>{/each}</ul><!-- R17-07 (RC05): identities are picked from the ones Pacto knows (every grant's), or one is added by name; never a comma-separated field -->{#if knownIds.length}<label class="fld"><span>Pick one Pacto knows</span><select data-cf-id-pick value="" aria-invalid={wv.invalid('ids', shows('ids'))} onchange={(e) => { const v = e.currentTarget.value; if (v) { d.ids = [...chips, v].join(', '); touched.ids = true; } e.currentTarget.value = ''; }}><option value="">Pick an identity</option>{#each knownIds.filter((x) => !chips.includes(x)) as x (x)}<option value={x}>{x}</option>{/each}</select></label>{/if}<label class="fld"><span>Agent identities: add one by name</span><input data-cff="ids" bind:value={idTyped} aria-invalid={wv.invalid('ids', shows('ids'))} placeholder="system:serviceaccount:agents:reviewer" autocomplete="off" spellcheck="false" aria-describedby="cf-e-ids" onkeydown={(e) => { if (e.key === 'Enter' && idTyped.trim()) { e.preventDefault(); addTyped(); } }}><button type="button" class="btn sm" data-cf-id-add disabled={!idTyped.trim()} onclick={addTyped}>Add</button></label><small>The name an agent signs in as, exactly as your sign-in provider (the OIDC issuer Pacto trusts) writes it in the token's subject: a Kubernetes service account reads system:serviceaccount:&lt;namespace&gt;:&lt;name&gt;. An agent acting for a person still gets only these tools. <a href={docsAt('mcp-integration.md', 'agents-propose-people-decide')} target="_blank" rel="noopener" data-cf-agent-docs>How agent access works</a></small></fieldset>{@render ferr('ids')}
    <!-- R4-34 (RC58): an identity another agent access already names is flagged here, before Review -->
    {#each granted as g (g.id + g.grant)}<p class="callout warn" role="status" data-cf-granted={g.id}>{g.id} already has the agent access {g.grant}{g.tools ? ` (${g.tools})` : ''}. <a href="#/build/path/agents">See it in agent access</a>: edit that one instead, or this grant adds to it.</p>{/each}
    {#if same}<p class="callout info" role="status" data-cf-adds={same.name} {...figAttrs('agent.identities', same.name)}>The agent access {same.name} exists already: publishing adds these identities to it, and keeps the <FactFig f={fact('agent.identities', { object: same.name })} many={'identities'} /> it names.</p>{/if}
{:else}
  <h2 id="cf-h" tabindex="-1">Review and publish</h2>
  {@render review()}
{/if}
{#if step < 4 && !published}<div class="cf-nav"><span class="cf-nav-l">{#if step > 1}<a class="btn" href={href(step - 1)}>Back to {CF_STEPS[step - 2].toLowerCase()}</a>{/if}</span><span class="cf-nav-r"><Act action="local" class="btn primary" data-cfnext={step} why={stepWhy(step)} onclick={next}>Continue to {CF_STEPS[step].toLowerCase()}</Act></span></div>{/if}
</div>
