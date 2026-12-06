<script lang="ts">
  // Adopt, Change step and Release on a touched Application, Kustomization or HelmRelease (#600 M13c2). Adopt and Change
  // step plan one adoption step through POST /api/block/plan (kind adoption, values kind, namespace and step: the same
  // call pacto block plan and pacto_block_plan make): the declarations are the annotations a person commits in Git next
  // to the object, since Pacto publishes no adoption. Release hands off removing them: once they are gone the operator
  // raises the release Operation, which switches the source back and waits for a person in Delivery.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { api, ApiError, type BlockPlan } from '../../../lib/api.ts';
  let { kind, name, namespace = '', adopted }: { kind: string; name: string; namespace?: string; adopted: boolean } = $props();
  // the steps an adoption plan asks for: '' is the next one after where the object stands
  const STEPS: [string, string][] = [['', 'the next step'], ['gate', 'gate: Pacto checks impact before each change'], ['oci', 'oci: switch the source to the signed bundle'], ['revert', 'revert: step back from the signed bundle to the gate']];
  let step = $state('');
  let mode = $state<'plan' | 'release'>('plan');
  let plan = $state<BlockPlan | null>(null);
  let refused = $state<{ code: string; message: string } | null>(null);
  let busy = $state(false);
  const values = $derived({ kind, ...(namespace ? { namespace } : {}), ...(step ? { step } : {}) });
  const cli = $derived(`pacto block plan adoption/${name} --values values.json`);
  function open(m: 'plan' | 'release') {
    mode = m; step = adopted ? '' : 'gate'; plan = null; refused = null;
    openDialog({ kind: 'custom', label: `${m === 'release' ? 'Release' : adopted ? 'Change the adoption step of' : 'Adopt'} ${kind}/${name}`, body: dlg });
  }
  async function preview() {
    busy = true; plan = null; refused = null;
    try { plan = await api.blockPlan({ kind: 'adoption', name, values: $state.snapshot(values) }); const r = plan.refusals?.[0]; if (r) refused = { code: r.code, message: r.message }; }
    catch (e) { refused = e instanceof ApiError ? { code: e.code || String(e.status), message: e.message } : { code: 'Unknown', message: 'Pacto did not answer' }; }
    finally { busy = false; }
  }
  const spec = $derived(promptOf({ kind: 'adoption', name: `${kind}/${name}`, goal: mode === 'release' ? `Hand ${kind} ${name} back to its Git source` : `Plan adopting ${kind} ${name}`, cmd: cli, mcp: 'pacto_block_plan', person: true, personAct: mode === 'release' ? 'remove the annotations in Git' : 'commit the annotations in Git',
    steps: mode === 'release' ? ['Open a pull request that removes the pacto.trianalab.io annotations from the object.', 'A person merges it; the operator raises the release Operation.', 'A person approves the release in Delivery.'] : ['Plan the step with pacto_block_plan (kind adoption).', 'Open a pull request that adds the declarations next to the object.', 'A person merges it; the operator follows the step.'] }));
</script>

{#snippet dlg()}
  {#if mode === 'release'}
    <h2 tabindex="-1">Release <span class="more">{kind}/{name}</span></h2>
    <p class="lede">You release it in Git: remove the annotations pacto.trianalab.io/gate and pacto.trianalab.io/delivery from {kind} {name}{namespace ? ` in ${namespace}` : ''} and merge the change.</p>
    <ol class="del-steps"><li>Remove the annotations in Git</li><li>The operator raises the release Operation</li><li>A person approves it in Delivery</li></ol>
    <p class="more">The release switches the source back to the one the adoption recorded. Pacto stops gating the object once the Operation completes.</p>
    <div class="actions"><a class="btn primary" data-adfollow="1" href="#/delivery">Follow the release in Delivery</a><AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
  {:else}
    <h2 tabindex="-1">{adopted ? 'Change the adoption step' : 'Adopt'} <span class="more">{kind}/{name}</span></h2>
    <div class="form"><label class="fld"><span>Step</span><select data-adstep="1" bind:value={step} onchange={() => (plan = null)}>{#each STEPS as [v, l] (v)}<option value={v}>{l}</option>{/each}</select></label></div>
    {#if refused}<div class="callout err" role="alert"><b class="mono">{refused.code}</b> {refused.message}</div>{:else if plan}<details class="md" open><summary>What to commit next to the object</summary><pre class="code">{plan.declarations}</pre></details><p class="more">Pacto publishes no adoption: a person commits these annotations in Git and the operator follows them.</p>{/if}
    <p class="more mono">{cli}</p>
    <div class="actions"><button type="button" class="btn primary" data-adplan="1" disabled={busy} onclick={preview}>Plan the step</button><AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
  {/if}
{/snippet}

{#if adopted}<button type="button" class="btn sm" data-adedit="{kind}/{name}" onclick={() => open('plan')}>Change step</button><button type="button" class="btn sm" data-adrelease="{kind}/{name}" onclick={() => open('release')}>Release</button>
{:else}<button type="button" class="btn sm" data-adopt="{kind}/{name}" onclick={() => open('plan')}>Adopt</button>{/if}
