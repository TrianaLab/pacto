<script lang="ts">
  import { refusalOf } from '../../data/errors.ts';
  import Fold from '../../kit/Fold.svelte';
  // The offering page's Implements fold (#600 M15a, CI11): the canonical interface the offering implements, every adapter
  // its producers file binds per environment and class with that adapter's conformance, and each consumer configuration
  // with a portability mark (portable, or tied to the offering or an adapter, and why). Change adapter plans the binding of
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
  import { adapterChoices, bindingEdit, confOf, type AdapterChoice, type Binding, type Implementation } from '../../data/api/canonical.ts';

  // bind: the environment a binding row elsewhere (an interface or adapter page) opened this editor on, 'default' for every
  // environment (#600 M15l D6): the one binding editor, whichever page the row is on
  let { impl, name, bind = '' }: { impl: Implementation; name: string; bind?: string | null } = $props();
  // the interface's adapters to pick from, read when the editor opens; a reference can still be typed
  let choices = $state<AdapterChoice[]>([]);
  const P = $derived(impl.portability);
  // one row per environment: the default binding first, then each environment that overrides it
  const envs = $derived([...new Set(['', ...impl.adapters.map((b) => b.environment ?? '')])]);
  const adapters = $derived([...new Set(impl.adapters.map((b) => b.adapter ?? '').filter(Boolean))]);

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

<div class="folds"><Fold id="off-impl" open title={`Implements ${impl.interface.name}`}>{#snippet summary()}{plural(impl.adapters.length, 'adapter')} · {P.portable} portable, {P.nonPortable} not portable{/snippet}
  <p class="more">Services that ask for <b>{impl.interface.name}</b>{impl.interface.version ? ` ${impl.interface.version}` : ''} get the same thing on every platform; an adapter implements it here.{impl.interface.read ? '' : ' Pacto does not hold the interface, so its version is unknown.'} <CanonEdit kind="interface" name={impl.interface.name} /></p>
  {#if impl.unread}<p class="callout warn" role="note">Pacto could not read the producers file ({impl.unread}), so the adapters are unknown.</p>{/if}
  <h3 class="h5">Adapters by environment</h3>
  <ul class="rows" data-impl-bindings="1">{#each envs as e (e)}{@const bs = impl.adapters.filter((b) => (b.environment ?? '') === e)}
    <li><span class="t1">{e || 'every environment'}</span><span class="r">{#each bs as b (b.at + (b.class ?? ''))}{@const c = confOf(b.conformance.state)}<span class="stw" title={b.conformance.reason || c[2]}><span class="g g-{c[0]}" aria-hidden="true">{c[1]}</span>{#if b.adapter}{b.adapter}{:else}<span class="mono">{b.ref}</span>{/if}{b.class ? ` (${b.class})` : ''}</span>{' '}{:else}<span class="more">{impl.unread ? 'unknown' : 'none: the default applies'}</span>{/each}</span>
      <span class="s"><button type="button" class="linkb" data-bind-edit={e || 'default'} onclick={() => open(e, bs[0])}>Change adapter</button>{#if bs.some((b) => b.conformance.reason)} · <span title="Why Pacto cannot show this adapter conforms: the conformance kit's own words">{bs.map((b) => b.conformance.reason).filter(Boolean).join('; ')}</span>{/if}</span></li>{/each}</ul>
  {#if adapters.length}<h3 class="h5">Adapters</h3><ul class="rows" data-impl-adapters="1">{#each adapters as a (a)}<li><span class="t1">{a}</span><span class="r"><CanonEdit kind="adapter" name={a} /></span></li>{/each}</ul>{/if}
  <h3 class="h5">Consumers <span class="more">{P.portable} portable, {P.nonPortable} not portable{P.truncated ? `, first ${P.items.length}` : ''}</span></h3>
  {#if P.items.length}<ul class="rows" data-portability="1">{#each P.items as c (c.consumer.key + c.configuration)}<li><a class="t1" href={detailHref('svc', c.consumer.label)}>{c.consumer.label}</a><span class="r">{#if c.keysUnread}<span class="stw" title={c.keysUnread}><span class="g g-unknown" aria-hidden="true">?</span>portability unknown</span>{:else if c.portable}<span class="stw"><span class="g g-ok" aria-hidden="true">✓</span>portable</span>{:else}<span class="stw" title={(c.reasons ?? []).map((r) => `${r.code}: ${r.message}`).join('\n')}><span class="g g-warn" aria-hidden="true">▲</span>tied to {c.adapters?.length ? c.adapters.join(', ') : name}</span>{/if}</span><span class="s">{c.configuration} · asks for {c.via === 'interface' ? `the interface${c.environments?.length ? ` in ${c.environments.join(', ')}` : ''}` : 'the offering'}</span></li>{/each}</ul>
  {:else}<p class="more">No service consumes it yet.</p>{/if}
</Fold></div>
