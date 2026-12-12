<script lang="ts">
  import { refusalOf } from '../../data/errors.ts';
  import Fold from '../../kit/Fold.svelte';
  // The offering page's How it is built tab (#600 M15a, CI11; M16 phase 10): what teams ask for (the canonical interface),
  // one node per adapter its producers file binds with the environments it serves and what it writes, and each consumer
  // configuration with a portability mark (portable, or tied to the offering or an adapter, and why). Change adapter plans the binding of
  // one environment through POST /api/block/plan with the offering edit paths (adapters.<env>.ref, or adapter for the
  // default), the same call pacto block plan --set and pacto_block_plan make, and publishes it signed by the person. The
  // interface and each adapter carry their own actions here (CanonEdit, #600 M16 phase 9): their old pages are gone.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { openDialog, toast } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { detailHref, plural } from '../../kit/kit.ts';
  import { forget } from '../../data/core.ts';
  import { api, type BlockPlan } from '../../../lib/api.ts';
  import { untrack } from 'svelte';
  import CanonEdit from './CanonEdit.svelte';
  import { adapterChoices, bindingEdit, confOf, providedBy, type AdapterChoice, type Binding, type Implementation } from '../../data/api/canonical.ts';
  import Station from '../../kit/Station.svelte';

  // bind: the environment a binding row elsewhere (an interface or adapter page) opened this editor on, 'default' for every
  // environment (#600 M15l D6): the one binding editor, whichever page the row is on
  let { impl, name, bind = '', asks = '' }: { impl: Implementation; name: string; bind?: string | null; asks?: string } = $props();
  const nodes = $derived(providedBy(impl));
  // the interface's adapters to pick from, read when the editor opens; a reference can still be typed
  let choices = $state<AdapterChoice[]>([]);
  const P = $derived(impl.portability);
  // one row per environment: the default binding first, then each environment that overrides it

  let env = $state(''), ref = $state('');
  let plan = $state<BlockPlan | null>(null);
  let refused = $state<{ code: string; message: string } | null>(null);
  let busy = $state(false);
  let done = $state<{ ref: string; draft: boolean } | null>(null);
  const edit = $derived(bindingEdit(env, ref));
  const cli = $derived(`pacto block plan offering/${name}${Object.entries(edit).map(([k, v]) => ` --set '${k}=${JSON.stringify(v)}'`).join('')}`);
  function open(e: string, b?: Binding) {
    env = e; ref = b?.ref ?? ''; plan = null; refused = null; done = null;
    void adapterChoices(impl.interface.name).then((c) => (choices = c));
    openDialog({ kind: 'custom', label: `Change the adapter of ${name} in ${e || 'every environment'}`, body: dlg });
  }
  $effect(() => { const e = bind; if (e) untrack(() => { const v = e === 'default' ? '' : e; open(v, impl.adapters.find((b) => (b.environment ?? '') === v)); }); });
  async function preview() {
    busy = true; plan = null; refused = null;
    try { const p = await api.blockPlan({ kind: 'offering', name, edit: $state.snapshot(edit) }); const r = p.refusals?.[0]; if (r) refused = { code: r.code, message: r.message }; else plan = p; }
    catch (e) { refused = refusalOf(e); } finally { busy = false; }
  }
  async function publish() {
    if (!plan?.intentDigest) return;
    busy = true;
    try { done = await api.blockPublish({ kind: 'offering', name, edit: $state.snapshot(edit), intentDigest: plan.intentDigest }); forget(); toast(done.draft ? `Saved ${done.ref} as a draft: a person signs it.` : `Published ${done.ref}.`); }
    catch (e) { refused = refusalOf(e); plan = null; } finally { busy = false; }
  }
  const spec = $derived(promptOf({ kind: 'adapter binding', name, goal: `Change the adapter ${name} binds in ${env || 'every environment'}`, person: true, personAct: `publish the adapter binding of ${name}`, cmd: cli, mcp: 'pacto_block_plan', steps: ['Plan the binding with pacto_block_plan and the offering edit paths.', 'Check each adapter conforms and the portability lines it reports.', 'Stop before publishing: a person signs the binding.'] }));
</script>

{#snippet dlg()}
  <h2 tabindex="-1">Change the adapter <span class="more">{name} · {env || 'every environment'}</span></h2>
  <div class="form">{#if choices.length}<label class="fld"><span>Adapter</span><select data-bind-pick={env || 'default'} value={choices.some((c) => c.ref === ref) ? ref : ''} onchange={(e) => { ref = e.currentTarget.value; plan = null; refused = null; }}><option value="">{env ? 'the default adapter' : 'pick an adapter'}</option>{#each choices as c (c.ref)}<option value={c.ref}>{c.label}</option>{/each}</select></label>{/if}<label class="fld"><span>{choices.length ? 'Or a reference' : 'Adapter reference'}</span><input data-bind-ref={env || 'default'} bind:value={ref} oninput={() => { plan = null; refused = null; }} placeholder="oci://registry/adapter:1.0.0@sha256:…" autocomplete="off" spellcheck="false"></label></div>
  {#if env}<p class="more">Leave it empty to drop this environment's override: it then uses the default adapter.</p>{/if}
  {#if refused}<div class="callout err" role="alert"><b class="mono">{refused.code}</b> {refused.message}</div>
  {:else if done}<p class="callout ok" role="status"><span class="g g-ok" aria-hidden="true">✓</span> {done.draft ? `Saved ${done.ref} as a draft: a person signs it.` : `Published ${done.ref}.`}</p>
  {:else if plan}<p class="more" role="status">Pacto planned it with no refusal{plan.needsPerson?.length ? `; a person clears ${plan.needsPerson.join(', ')}` : ''}.{plan.impact?.length ? ` It reaches ${plural(plan.impact.length, 'consumer')}.` : ''} Publishing signs it as you.</p>
    {#if plan.impact?.length}<ul class="rows">{#each plan.impact as a (a.service)}<li><span class="t1">{a.service}</span><span class="s">{a.why}</span></li>{/each}</ul>{/if}
    <details class="md"><summary>The adapter binding</summary><pre class="code">{plan.files?.['producers.yaml'] ?? plan.declarations}</pre></details>{/if}
  <p class="more mono">{cli}</p>
  <div class="actions">{#if plan?.intentDigest && !done}<button type="button" class="btn primary" data-bind-pub="1" disabled={busy} onclick={publish}>Publish the adapter binding</button>{:else if !done}<button type="button" class="btn primary" data-bind-plan="1" disabled={busy || (!env && !ref.trim())} onclick={preview}>Plan the change</button>{/if}<AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

<section class="sec" id="off-impl" data-impl="1" aria-labelledby="impl-h"><h2 class="h4" id="impl-h">How it is built <span class="more">1 interface · {plural(nodes.length, 'adapter')} · everyone reads this; only the owner edits it</span></h2>
  {#if impl.unread}<p class="callout warn" role="note">Pacto could not read the producers file ({impl.unread}), so the adapters are unknown.</p>{/if}
  <ul class="rows" data-impl-adapters="1">{#each nodes as a (a.key)}{@const c = confOf(a.conf.state)}<li><div class="flow"><Station name="{impl.interface.name}{impl.interface.version ? ` ${impl.interface.version}` : ''}" sub="What teams ask for{asks ? `: ${asks}` : ''}" state={impl.interface.read ? 'ok' : 'unknown'} /><span class="arrow"></span><Station name={a.adapter || a.ref} sub="How it is provided: {a.where}" state={c[0]} /><span class="arrow"></span><Station name={a.target || 'unknown'} sub="Writes" state={a.target ? 'ok' : 'unknown'} /></div>
    <span class="s" data-bind-at={a.key}>{#if a.conf.reason}<span title="The conformance kit's own words">{a.conf.reason}</span> · {/if}{#each a.envs as e (e)}<button type="button" class="linkb" data-bind-edit={e || 'default'} onclick={() => open(e, impl.adapters.find((b) => (b.environment ?? '') === e))}>Change adapter{a.envs.length > 1 ? ` (${e || 'every environment'})` : ''}</button>{' '}{/each}{#if a.adapter}<CanonEdit kind="adapter" name={a.adapter} />{/if}</span></li>{:else}<li class="more">{impl.unread ? 'The adapters are unknown.' : 'No adapter is bound yet.'} <button type="button" class="linkb" data-bind-edit="default" onclick={() => open('')}>Change adapter</button></li>{/each}</ul>
  <p class="more">Services that ask for <b>{impl.interface.name}</b> get the same thing on every platform; an adapter provides it here.{impl.interface.read ? '' : ' Pacto does not hold the interface, so its version is unknown.'} <CanonEdit kind="interface" name={impl.interface.name} /></p>
  <div class="folds"><Fold title="Which users could move to another adapter">{#snippet summary()}{P.portable} portable, {P.nonPortable} not portable{/snippet}
  {#if P.items.length}<ul class="rows" data-portability="1">{#each P.items as c (c.consumer.key + c.configuration)}<li><a class="t1" href={detailHref('svc', c.consumer.label)}>{c.consumer.label}</a><span class="r">{#if c.keysUnread}<span class="stw" title={c.keysUnread}><span class="g g-unknown" aria-hidden="true">?</span>portability unknown</span>{:else if c.portable}<span class="stw"><span class="g g-ok" aria-hidden="true">✓</span>portable</span>{:else}<span class="stw" title={(c.reasons ?? []).map((r) => `${r.code}: ${r.message}`).join('\n')}><span class="g g-warn" aria-hidden="true">▲</span>tied to {c.adapters?.length ? c.adapters.join(', ') : name}</span>{/if}</span><span class="s">{c.configuration} · asks for {c.via === 'interface' ? `the interface${c.environments?.length ? ` in ${c.environments.join(', ')}` : ''}` : 'the offering'}</span></li>{/each}</ul>
  {:else}<p class="more">No service uses it yet.</p>{/if}</Fold></div>
</section>
