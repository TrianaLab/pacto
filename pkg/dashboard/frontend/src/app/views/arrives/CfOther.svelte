<script lang="ts">
  // The mockup's cfStep1..cfStep4 for the goals beyond offerings and golden paths (#600, M12d): add an environment,
  // control promotions with a gate and let agents act. Each step draws the mockup's fields over what Pacto reads (the
  // joined clusters, the ladders and their steps, the gate types the ladders use) and Review and publish plans the draft
  // through POST /api/block/plan as its block kind: environment-offering, policy or agent-access. The kernel answers
  // each plan; a refusal is shown with its code, never as a success.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { plural } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { api, type BlockPlan } from '../../../lib/api.ts';
  import { CF_STEPS, cfHref, refusalOf, type PlatformMap } from '../../data/api/arrives.ts';

  type Props = { goal: 'environment' | 'gate' | 'agent'; kind: string; step: number; map?: PlatformMap; clusters?: string[] | null };
  let { goal, kind, step, map = null, clusters = null }: Props = $props();

  type Rule = { t: string; n?: number };
  type Draft = { where: string; name: string; cluster: string; ns: string; cpu: number; mem: number; pods: number; defCpu: number; deny: boolean; ingress: string; temp: boolean; days: number;
    joins: Record<string, string>; seg: string; segLad: string; rules: Rule[]; mode: string; expDays: number; envs: string[]; ids: string };
  const DEF: Record<string, Partial<Draft>> = { environment: { where: 'namespace', name: '' }, gate: { name: 'production-gate' }, agent: { mode: 'read', name: 'agents-read-only' } };
  const KEY = (g: string) => 'pacto-cf-' + g;
  const fresh = (g: string): Draft => ({ where: 'namespace', name: '', cluster: '', ns: '', cpu: 16, mem: 64, pods: 200, defCpu: 1, deny: true, ingress: 'internal', temp: false, days: 7, joins: {}, seg: '', segLad: '',
    rules: [], mode: 'read', expDays: 90, envs: [], ids: '', ...DEF[g] });
  function load(g: string): Draft { try { return { ...fresh(g), ...JSON.parse(sessionStorage.getItem(KEY(g)) || '{}') }; } catch { return fresh(g); } }
  // svelte-ignore state_referenced_locally
  let d = $state(load(goal));
  $effect(() => { try { sessionStorage.setItem(KEY(goal), JSON.stringify($state.snapshot(d))); } catch { /* storage off: the draft lives for this page */ } });

  const ladders = $derived(map?.ladders ?? []);
  const rungs = $derived(map?.rungs.map((r) => r.name) ?? []);
  const gateTypes = $derived(map?.gates ?? []);
  $effect(() => { if (!d.cluster && clusters?.length) d.cluster = clusters[0]; });
  $effect(() => { if (goal === 'gate' && !d.seg && ladders[0]?.path.length > 1) { d.segLad = ladders[0].id; d.seg = ladders[0].path.at(-1)!; } });
  const segLadder = $derived(ladders.find((l) => l.id === d.segLad));
  const segFrom = $derived(segLadder ? segLadder.path[segLadder.path.indexOf(d.seg) - 1] ?? '' : '');

  // the mistakes a draft has, each with the step that fixes it
  type Err = { step: number; f: string; code: string; msg: string };
  const errs = $derived.by(() => {
    const out: Err[] = [];
    if (!/^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/.test(d.name)) out.push({ step: 1, f: 'name', code: 'NameInvalid', msg: 'A name is lower-case letters, digits and dashes, at most 63 characters.' });
    if (goal === 'environment' && d.where !== 'vcluster' && !d.cluster) out.push({ step: 1, f: 'cluster', code: 'ParameterRequired', msg: 'Pick a cluster Pacto reads.' });
    if (goal === 'gate' && !d.seg) out.push({ step: 1, f: 'seg', code: 'ParameterRequired', msg: 'Pick the promotion this gate controls.' });
    if (goal === 'gate' && !d.rules.length) out.push({ step: 2, f: 'rules', code: 'ParameterRequired', msg: 'Add at least one rule.' });
    if (goal === 'agent' && !d.ids.trim()) out.push({ step: 3, f: 'ids', code: 'ParameterRequired', msg: 'Name at least one agent identity.' });
    return out;
  });
  const fe = (f: string) => errs.find((e) => e.f === f && (tried[e.step] || touched[f]));
  let tried = $state<Record<number, boolean>>({});
  let touched = $state<Record<string, boolean>>({});
  const next = () => { const bad = errs.filter((e) => e.step === step); if (bad.length) { tried[step] = true; return; } location.hash = cfHref(goal, step + 1); };

  // the values the plan sends: the draft's own fields, nothing Pacto invents
  const values = $derived(goal === 'environment'
    ? { runsOn: d.where, ...(d.where !== 'vcluster' ? { cluster: d.cluster } : {}), ...(d.where === 'namespace' ? { namespace: d.ns || d.name, limits: { cpu: d.cpu, memoryGi: d.mem, pods: d.pods, defaultCpu: d.defCpu } } : {}),
      network: { denyOtherNamespaces: d.deny, ingress: d.ingress }, ...(d.temp ? { expiresAfterDays: d.days } : {}), ladders: Object.entries(d.joins).map(([ladder, after]) => ({ ladder, after })) }
    : goal === 'gate' ? { ladder: d.segLad, into: d.seg, rules: d.rules.map((r) => ({ type: r.t, ...(r.n ? { count: r.n } : {}) })) }
    : { mode: d.mode, environments: d.envs, identities: d.ids.split(/[\s,]+/).filter(Boolean), expiresAfterDays: d.expDays });
  let plan = $state<BlockPlan | null>(null);
  let refused = $state<{ code: string; message: string } | null>(null);
  let busy = $state(false);
  let published = $state('');
  // the block kind the kernel plans: an environment is the environment-offering kind
  const blockKind = $derived(kind === 'environment' ? 'environment-offering' : kind);
  const change = () => ({ kind: blockKind, name: d.name, values: $state.snapshot(values) as Record<string, unknown> });
  async function preview() { busy = true; plan = null; refused = null; try { plan = await api.blockPlan(change()); } catch (e) { refused = refusalOf(e); } finally { busy = false; } }
  async function publish() { if (!plan?.intentDigest) return; busy = true; try { published = (await api.blockPublish({ ...change(), intentDigest: plan.intentDigest })).ref; } catch (e) { refused = refusalOf(e); } finally { busy = false; } }
  const sig = $derived(JSON.stringify(values) + d.name);
  let planned = '';
  $effect(() => { if (step === 4 && !errs.length && sig !== planned) { planned = sig; void preview(); } });
  const pErrs = $derived([...(refused ? [refused] : []), ...(plan?.refusals ?? []).map((r) => ({ code: r.code, message: r.message }))]);
  const canPublish = $derived(!!plan?.intentDigest && !pErrs.length && !busy && !published);

  const what = $derived(goal === 'environment'
    ? `Pacto creates ${d.where === 'namespace' ? `namespace ${d.ns || d.name || '<name>'} on ${d.cluster || 'the cluster you pick'}` : d.where === 'cluster' ? `the environment on cluster ${d.cluster || 'the cluster you pick'}` : 'a virtual cluster per request'} with these limits. ${Object.keys(d.joins).length ? `It joins ${ladders.filter((l) => d.joins[l.id]).map((l) => `${l.name} after ${d.joins[l.id]}`).join('; ')}.` : 'It joins no ladder: a standalone environment.'}`
    : goal === 'gate' ? `Promotions into ${d.seg || '<environment>'} pass ${plural(d.rules.length, 'rule')}: ${d.rules.map((r) => ruleWords(r)).join('; ') || 'none yet'}. Publishing needs a second person to approve.`
    : `Agents with ${d.name || '<name>'} ${d.mode === 'read' ? 'read services, impact and status.' : 'draft and propose changes; a person approves each one. Publishing needs a second person to approve.'}`);
  function ruleWords(r: Rule) { const g = gateTypes.find((x) => x.type === r.t); return r.t === 'approval' ? `${plural(r.n ?? 1, 'approval')}, never the author` : g?.label || r.t; }
  const spec = $derived(promptOf({ kind, name: d.name || kind, goal: `Plan a new ${kind}`, cmd: `pacto block plan ${kind}/${d.name || '<name>'}`, mcp: 'pacto_block_plan',
    steps: [`Plan the ${kind} with pacto_block_plan: it writes nothing.`, 'Fix every refusal code the plan answers.', 'Stop before publishing: a person publishes it.'] }));
</script>

{#snippet ferr(f: string)}{@const e = fe(f)}<p class="ferr cf-err" id="cf-e-{f}" hidden={!e}>{#if e}{e.msg} <span class="mono cf-code">{e.code}</span>{/if}</p>{/snippet}

{#if published}
  <section class="peak" aria-labelledby="cf-h"><h2 id="cf-h" tabindex="-1"><span class="g g-ok" aria-hidden="true">✓</span> {d.name} is published</h2><p>Written to <code class="mono">{published}</code>.</p><div class="actions"><a class="btn primary" href="#/build">Back to your platform</a></div></section>
{:else if step === 1}
  {#if goal === 'environment'}
    <h2 id="cf-h" tabindex="-1">Where does it run?</h2>
    <fieldset class="fld"><legend>It runs on</legend><span class="cf-cards3">{#each [['namespace', 'A namespace on a cluster', 'services share the cluster; quotas keep them apart'], ['cluster', 'A whole cluster', 'the cluster is the environment'], ['vcluster', 'A new cluster per request', 'a virtual cluster for each team or pull request']] as [k, t, s] (k)}<label class="cf-card3" class:on={d.where === k}><input type="radio" name="cfwhere" data-cff="where" value={k} bind:group={d.where}><b>{t}</b><span class="more">{s}</span></label>{/each}</span></fieldset>
    <label class="fld"><span>Name</span><input data-cff="name" bind:value={d.name} oninput={() => (touched.name = true)} placeholder="staging" autocomplete="off" spellcheck="false" aria-describedby="cf-e-name" aria-invalid={fe('name') ? 'true' : undefined}></label>{@render ferr('name')}
    {#if d.where !== 'vcluster'}<label class="fld"><span>Cluster</span><select data-cff="cluster" bind:value={d.cluster} aria-describedby="cf-e-cluster">{#each clusters ?? [] as c (c)}<option value={c}>{c}</option>{/each}</select><small>{clusters ? 'Joined members only.' : 'Pacto could not read the joined clusters: unknown, not none.'} Not listed? <a href="#/sources/add-cluster">Add a cluster</a></small></label>{@render ferr('cluster')}{/if}
    {#if d.where === 'namespace'}<label class="fld"><span>Namespace</span><input data-cff="ns" bind:value={d.ns} placeholder="the name" autocomplete="off" spellcheck="false"><small>Pacto creates it if it does not exist</small></label>{/if}
  {:else if goal === 'gate'}
    <h2 id="cf-h" tabindex="-1">Which promotions should this control?</h2><p class="more">A change waits at this gate on its way into the environment you pick, on one ladder.</p>
    {#each ladders as l (l.id)}<fieldset class="fld cf-segl"><legend>{l.name} <span class="more">{l.path.join(' → ')}</span></legend><span class="cf-segs">{#each l.path.slice(1) as to, i (to)}<label class="cf-card3" class:on={d.seg === to && d.segLad === l.id}><input type="radio" name="cfseg" data-cff="seg" data-seglad={l.id} value={to} checked={d.seg === to && d.segLad === l.id} onchange={() => { d.seg = to; d.segLad = l.id; }}><b>into {to}</b><span class="more">from {l.path[i]}</span><span class="tag">{l.name}</span></label>{/each}</span></fieldset>
    {:else}<p class="more">{map ? 'No ladder has two environments yet: add an environment first.' : 'Pacto could not read the ladders: unknown, not none.'}</p>{/each}{@render ferr('seg')}
    <label class="fld"><span>Name</span><input data-cff="name" bind:value={d.name} oninput={() => (touched.name = true)} autocomplete="off" spellcheck="false" aria-describedby="cf-e-name" aria-invalid={fe('name') ? 'true' : undefined}></label>{@render ferr('name')}
  {:else}
    <h2 id="cf-h" tabindex="-1">What should agents be able to do?</h2>
    <fieldset class="fld"><legend>Agents may</legend><span class="cf-cards3">{#each [['read', 'Read only', 'look up services, impact and status'], ['propose', 'Draft and propose', 'people approve every change']] as [k, t, s] (k)}<label class="cf-card3" class:on={d.mode === k}><input type="radio" name="cfmode" data-cff="mode" value={k} bind:group={d.mode}><b>{t}</b><span class="more">{s}</span></label>{/each}</span></fieldset>
    <label class="fld"><span>Name</span><input data-cff="name" bind:value={d.name} oninput={() => (touched.name = true)} autocomplete="off" spellcheck="false" aria-describedby="cf-e-name" aria-invalid={fe('name') ? 'true' : undefined}></label>{@render ferr('name')}
  {/if}
{:else if step === 2}
  {#if goal === 'environment'}
    <h2 id="cf-h" tabindex="-1">What can run there?</h2>
    {#if d.where === 'namespace'}<p class="more">Limits for all services in {d.ns || d.name || 'it'} together.</p><div class="cf-qgrid">{#each [['cpu', 'CPU for all services together', 'cores'], ['mem', 'Memory for all services together', 'GiB'], ['pods', 'Pods', 'pods'], ['defCpu', 'Default CPU per container', 'cores']] as const as [k, lab, u] (k)}<div class="cf-q"><label class="fld"><span>{lab}</span><span class="set-num"><input type="number" data-cff={k} bind:value={d[k]}><span aria-hidden="true">{u}</span></span><small>The plan checks it against the cluster's range</small></label></div>{/each}</div>
    {:else}<p class="more">{d.where === 'cluster' ? 'The whole cluster is the environment: no quotas between services.' : 'Each request gets its own virtual cluster, deleted when it expires.'}</p>{/if}
    <div class="form"><label class="chk"><input type="checkbox" data-cff="deny" bind:checked={d.deny}> Stop traffic from other namespaces</label><label class="fld"><span>Ingress</span><select data-cff="ingress" bind:value={d.ingress}><option value="internal">Internal</option><option value="public">Public</option></select></label></div>
    <details class="cf-adv" open={d.temp}><summary>Advanced</summary><label class="chk"><input type="checkbox" data-cff="temp" bind:checked={d.temp}> Temporary: delete it after a while</label>{#if d.temp}<label class="fld"><span>Delete it after</span><span class="set-num"><input type="number" data-cff="days" bind:value={d.days}><span aria-hidden="true">days</span></span></label>{/if}</details>
  {:else if goal === 'gate'}
    <h2 id="cf-h" tabindex="-1">What must a change pass?</h2><p class="more cf-total" role="status">{d.rules.length ? plural(d.rules.length, 'rule') : `Add the rules a change into ${d.seg} must pass.`}</p>
    <ol class="cf-rules">{#each d.rules as r, i (r.t)}<li class="cf-rule"><div class="cf-rule-f">{#if r.t === 'approval'}<input type="number" bind:value={r.n} aria-label="How many approvals"> approvals, never the author{:else}{ruleWords(r)}{/if}</div><button type="button" class="btn sm" data-cfrulerm={i} onclick={() => d.rules.splice(i, 1)}>Remove this rule</button></li>{/each}</ol>{@render ferr('rules')}
    <div class="cf-addrule" role="group" aria-label="Add a rule"><span class="more">Add a rule:</span> {#each [{ type: 'approval', label: 'Approvals' }, ...gateTypes.filter((g) => g.type !== 'approval')] as g (g.type)}<button type="button" class="btn sm" data-cfaddrule={g.type} disabled={d.rules.some((r) => r.t === g.type)} title={d.rules.some((r) => r.t === g.type) ? `${g.label} is already a rule of this gate; edit that rule instead.` : undefined} onclick={() => d.rules.push(g.type === 'approval' ? { t: 'approval', n: 1 } : { t: g.type })}>Add {g.label.toLowerCase()}</button> {/each}</div>
  {:else}
    <h2 id="cf-h" tabindex="-1">Limit it</h2>
    <fieldset class="fld"><legend>Environments it may act in</legend>{#each rungs as r (r)}<label class="chk"><input type="checkbox" data-cfagenv={r} checked={d.envs.includes(r)} onchange={(e) => (d.envs = e.currentTarget.checked ? [...d.envs, r] : d.envs.filter((x) => x !== r))}> {r}</label>{:else}<p class="more">{map ? 'No environment yet.' : 'Pacto could not read the environments: unknown, not none.'}</p>{/each}<small>From the platform map; production is off unless you turn it on</small></fieldset>
    <label class="fld"><span>Access expires after</span><select data-cff="expDays" bind:value={d.expDays}>{#each [30, 90, 180, 365] as n (n)}<option value={n}>{n} days</option>{/each}</select><small>A time-boxed grant; renew it before it expires</small></label>
  {/if}
{:else if step === 3}
  {#if goal === 'gate'}
    <h2 id="cf-h" tabindex="-1">Where and who</h2><div class="cf-empty cf-skip"><span class="g g-ok" aria-hidden="true">✓</span><div><b>✓ nothing to choose</b><p class="more">This gate controls promotions {segFrom} → {d.seg} on the {segLadder?.name ?? ''} ladder. Its scope is that segment; change it in step 1.</p></div></div>
  {:else if goal === 'environment'}
    <h2 id="cf-h" tabindex="-1">Which ladders does it join, and where in each?</h2><p class="more">Pick none for a standalone environment, for example a temporary one.</p>
    {#each ladders as l (l.id)}<fieldset class="fld cf-ladj"><legend>Ladder {l.name}</legend><label class="chk"><input type="checkbox" data-cfjoin={l.id} checked={!!d.joins[l.id]} onchange={(e) => { if (e.currentTarget.checked) d.joins[l.id] = l.path[0]; else delete d.joins[l.id]; }}> Join {l.name}</label><label class="fld"><span>Position in {l.name}</span><select data-cfladpos={l.id} disabled={!d.joins[l.id]} bind:value={d.joins[l.id]}>{#each l.path as x, i (x)}<option value={x}>After {x}{l.path[i + 1] ? `, before ${l.path[i + 1]}` : ''}</option>{/each}</select></label></fieldset>
    {:else}<p class="more">{map ? 'No ladder yet: the environment stands alone.' : 'Pacto could not read the ladders: unknown, not none.'}</p>{/each}
  {:else}
    <h2 id="cf-h" tabindex="-1">Who may connect</h2><label class="fld"><span>Agent identities</span><input data-cff="ids" bind:value={d.ids} oninput={() => (touched.ids = true)} placeholder="system:serviceaccount:agents:reviewer" autocomplete="off" spellcheck="false" aria-describedby="cf-e-ids"><small>Subjects from your sign-in issuers, separated by commas. An agent acting for a person still gets only these tools.</small></label>{@render ferr('ids')}
  {/if}
{:else}
  <h2 id="cf-h" tabindex="-1">Review and publish</h2>
  <section class="cf-rev"><h3 class="h4">What happens</h3><p>{what}</p></section>
  <section class="cf-rev"><h3 class="h4">Plan</h3>{#if busy && !plan}<p class="more" role="status">Pacto is planning {d.name}…</p>{:else if plan?.declarations}<details class="cf-adv"><summary>Show the declarations the plan publishes</summary><!-- svelte-ignore a11y_no_noninteractive_tabindex --><pre class="code cf-code-pre" tabindex="0">{plan.declarations}</pre></details>{:else if !pErrs.length}<p class="more">{errs.length ? 'Fix the draft first: Pacto plans it once it is complete.' : 'Pacto plans the draft when you open this step.'}</p>{/if}<button type="button" class="btn sm" data-cfplan="1" disabled={busy || !!errs.length} onclick={preview}>Plan again</button></section>
  <section class="cf-rev"><h3 class="h4">Impact</h3><p>{goal === 'gate' ? 'Changes already on their way keep their place; the gate holds the next ones.' : 'No running service changes.'}</p></section>
  {#if errs.length || pErrs.length}<div class="cf-block" id="cf-blk">{#each errs as e (e.f)}<p>{e.msg} <span class="mono cf-code">{e.code}</span> <a href={cfHref(goal, e.step)}>Go to step {e.step}</a></p>{/each}{#each pErrs as e, i (i)}<p>{e.message} <span class="mono cf-code">{e.code}</span></p>{/each}</div>{/if}
  <div class="cf-nav"><span class="cf-nav-l"><a class="btn" href={cfHref(goal, 3)}>Back to where and who</a></span><span class="cf-nav-r"><AgentPrompt {spec} /><button type="button" class="btn primary" data-cfpublish="1" disabled={!canPublish} aria-describedby={errs.length || pErrs.length ? 'cf-blk' : undefined} onclick={publish}>{goal === 'gate' || (goal === 'agent' && d.mode === 'propose') ? 'Request approval' : `Publish ${d.name || kind}`}</button></span></div>
{/if}
{#if step < 4 && !published}<div class="cf-nav"><span class="cf-nav-l">{#if step > 1}<a class="btn" href={cfHref(goal, step - 1)}>Back to {CF_STEPS[step - 2].toLowerCase()}</a>{/if}</span><span class="cf-nav-r"><button type="button" class="btn primary" data-cfnext={step} onclick={next}>Continue to {CF_STEPS[step].toLowerCase()}</button></span></div>{/if}
