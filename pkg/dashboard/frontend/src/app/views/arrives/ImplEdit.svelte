<script lang="ts">
  import { publishSigned } from '../../data/freshSignIn.ts';
  import { refusalOf, personLine } from '../../data/errors.ts';
  import Impl from '../offerings/Impl.svelte';
  // Build's How it is built of one offering (#600 M16 phase 13b-2): the read-only drawing (offerings/Impl) with its editors.
  // Change adapter plans the binding of one environment through POST /api/block/plan with the offering edit paths
  // (adapters.<env>.ref, or adapter for the default), the same call pacto block plan --set and pacto_block_plan make, and
  // publishes it signed by the person. The interface and each adapter carry their own actions here (CanonEdit).
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { openDialog, toast } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { plural } from '../../kit/kit.ts';
  import { forget } from '../../data/core.ts';
  import { api, type BlockPlan } from '../../../lib/api.ts';
  import { untrack } from 'svelte';
  import CanonEdit from './CanonEdit.svelte';
  import { adapterChoices, bindingEdit, type AdapterChoice, type Binding, type Implementation } from '../../data/api/canonical.ts';
  import { publishedSaid } from '../../kit/vocab.ts';
  import PlanFields from '../../kit/PlanFields.svelte';
  import { planFields, filled, unfielded, refusalsOf } from '../../kit/planFields.ts';
  import type { Refusal } from '../../data/errors.ts';

  // bind: the environment a binding row elsewhere (an interface or adapter page) opened this editor on, 'default' for every
  // environment (#600 M15l D6): the one binding editor, whichever page the row is on
  let { impl, name, bind = '', asks = '' }: { impl: Implementation; name: string; bind?: string | null; asks?: string } = $props();
  // the interface's adapters to pick from, read when the editor opens; a reference can still be typed
  let choices = $state<AdapterChoice[]>([]);

  let env = $state(''), ref = $state('');
  let plan = $state<BlockPlan | null>(null);
  // every refusal of the last plan; a value it requires that this dialog draws no field for becomes a field (kit/planFields,
  // round 9 B6: changing to awsRds required adapterValues.region and the dialog had no region field)
  let refusals = $state<Refusal[]>([]);
  let extra = $state<Record<string, string>>({});
  const fields = $derived(planFields(refusals, [env ? `adapters.${env}.ref` : 'adapter'], extra));
  const shown = $derived(unfielded(refusals, fields));
  const refused = $derived(shown[0] ?? null);
  let busy = $state(false);
  let done = $state<{ ref: string; draft: boolean } | null>(null);
  const edit = $derived({ ...bindingEdit(env, ref), ...filled(extra) });
  const cli = $derived(`pacto block plan offering/${name}${Object.entries(edit).map(([k, v]) => ` --set '${k}=${JSON.stringify(v)}'`).join('')}`);
  function open(e: string, b?: Binding) {
    env = e; ref = b?.ref ?? ''; plan = null; refusals = []; extra = {}; done = null;
    void adapterChoices(impl.interface.name).then((c) => (choices = c));
    openDialog({ kind: 'custom', label: `Change the adapter of ${name} in ${e || 'every environment'}`, body: dlg });
  }
  $effect(() => { const e = bind; if (e) untrack(() => { const v = e === 'default' ? '' : e; open(v, impl.adapters.find((b) => (b.environment ?? '') === v)); }); });
  async function preview() {
    busy = true; plan = null; refusals = [];
    try { const p = await api.blockPlan({ kind: 'offering', name, edit: $state.snapshot(edit) }); refusals = refusalsOf(p, null); if (!refusals.length) plan = p; }
    catch (e) { refusals = refusalsOf(null, refusalOf(e)); } finally { busy = false; }
  }
  async function publish() {
    if (!plan?.intentDigest) return;
    busy = true;
    try { const p = plan; done = await publishSigned([p], () => api.blockPublish({ kind: 'offering', name, edit: $state.snapshot(edit), intentDigest: p.intentDigest! })); if (!done) return; forget(); toast(done.draft ? `Saved ${done.ref} as a draft: a person signs it.` : publishedSaid(done.ref)); }
    catch (e) { refusals = refusalsOf(null, refusalOf(e)); plan = null; } finally { busy = false; }
  }
  const spec = $derived(promptOf({ kind: 'adapter binding', name, goal: `Change the adapter ${name} binds in ${env || 'every environment'}`, person: true, personAct: `publish the adapter binding of ${name}`, cmd: cli, mcp: 'pacto_block_plan', steps: ['Plan the binding with pacto_block_plan and the offering edit paths.', 'Check each adapter conforms and the portability lines it reports.', 'Stop before publishing: a person signs the binding.'] }));
</script>

{#snippet dlg()}
  <h2 tabindex="-1">Change the adapter <span class="more">{name} · {env || 'every environment'}</span></h2>
  <div class="form">{#if choices.length}<label class="fld"><span>Adapter</span><select data-bind-pick={env || 'default'} value={choices.some((c) => c.ref === ref) ? ref : ''} data-path={env ? `adapters.${env}.ref` : 'adapter'} onchange={(e) => { ref = e.currentTarget.value; plan = null; refusals = []; }}><option value="">{env ? 'the default adapter' : 'pick an adapter'}</option>{#each choices as c (c.ref)}<option value={c.ref}>{c.label}</option>{/each}</select></label>{/if}<label class="fld"><span>{choices.length ? 'Or a reference' : 'Adapter reference'}</span><input data-bind-ref={env || 'default'} bind:value={ref} oninput={() => { plan = null; refusals = []; }} placeholder="oci://registry/adapter:1.0.0@sha256:…" autocomplete="off" spellcheck="false"></label></div>
  <PlanFields {fields} bind:values={extra} onchange={() => { plan = null; }} />
  {#if env}<p class="more">Leave it empty to drop this environment's override: it then uses the default adapter.</p>{/if}
  {#if refused}<div class="callout err" role="alert"><b class="mono">{refused.code}</b> {refused.message}</div>
  {:else if done}<p class="callout ok" role="status"><span class="g g-ok" aria-hidden="true">✓</span> {done.draft ? `Saved ${done.ref} as a draft: a person signs it.` : publishedSaid(done.ref)}</p>
  {:else if plan}<p class="more" role="status">Pacto planned it with no refusal.{personLine(plan) ? ` ${personLine(plan)}` : ''}{plan.impact?.length ? ` It reaches ${plural(plan.impact.length, 'consumer')}.` : ''} Publishing signs it as you.</p>
    {#if plan.impact?.length}<ul class="rows">{#each plan.impact as a (a.service)}<li><span class="t1">{a.service}</span><span class="s">{a.why}</span></li>{/each}</ul>{/if}
    <details class="md"><summary>The adapter binding</summary><pre class="code">{plan.files?.['producers.yaml'] ?? plan.declarations}</pre></details>{/if}
  <p class="more mono">{cli}</p>
  <div class="actions">{#if plan?.intentDigest && !done}<button type="button" class="btn primary" data-bind-pub="1" disabled={busy} onclick={publish}>Publish the adapter binding</button>{:else if !done}<button type="button" class="btn primary" data-bind-plan="1" disabled={busy || (!env && !ref.trim())} onclick={preview}>Plan the change</button>{/if}<AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

<Impl {impl} {name} {asks}>
  {#snippet act(a)}{#each a.envs as e (e)}<button type="button" class="linkb" data-bind-edit={e || 'default'} onclick={() => open(e, impl.adapters.find((b) => (b.environment ?? '') === e))}>Change adapter{a.envs.length > 1 ? ` (${e || 'every environment'})` : ''}</button>{' '}{/each}{#if a.adapter}<CanonEdit kind="adapter" name={a.adapter} />{/if}{/snippet}
  {#snippet none()}<button type="button" class="linkb" data-bind-edit="default" onclick={() => open('')}>Change adapter</button>{/snippet}
  {#snippet foot()}<CanonEdit kind="interface" name={impl.interface.name} />{/snippet}
</Impl>
