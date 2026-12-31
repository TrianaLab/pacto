<script lang="ts">
  // Adopt, Change step and Release on a touched Application, Kustomization or HelmRelease (#600 M13c2). Adopt and Change
  // step plan one adoption step through POST /api/block/plan (kind adoption, values kind, namespace and step: the same
  // call pacto block plan and pacto_block_plan make): the declarations are the annotations a person commits in Git next
  // to the object, since Pacto publishes no adoption. Release hands off removing them: once they are gone the operator
  // raises the release Operation, which switches the source back and waits for a person in Delivery.
  import { FieldCheck } from '../../kit/fieldCheck.svelte.ts';
  import { validation, form } from '../../kit/validation.ts';
  import { planChange } from '../../data/flows/reads.ts';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import ChangeFlow from '../../kit/ChangeFlow.svelte';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  let { kind, name, namespace = '', adopted }: { kind: string; name: string; namespace?: string; adopted: boolean } = $props();
  // the steps an adoption plan asks for: '' is the next one after where the object stands
  const STEPS: [string, string][] = [['', 'the next step'], ['gate', 'gate: Pacto checks impact before each change'], ['oci', 'oci: switch the source to the signed bundle'], ['revert', 'revert: step back from the signed bundle to the gate']];
  let step = $state('');
  let mode = $state<'plan' | 'release'>('plan');
  const values = $derived({ kind, ...(namespace ? { namespace } : {}), ...(step ? { step } : {}) });
  // the one editing pattern (ChangeFlow): the step, then its review, which ends in Git and never publishes
  const flow = createBlockFlow(() => [{ kind: 'adoption', name, values: $state.snapshot(values) }]);
  // R15-forms (H4): the step states its invalidity from the plan of the same adoption, as it is picked
  const sc = new FieldCheck(() => { const v = $state.snapshot(values); return mode === 'plan' ? () => planChange({ kind: 'adoption', name, values: v } as never).then((r) => r.refusals ?? []) : null; }, () => 'step');
  const sentences = $derived([{ text: `Step: ${STEPS.find(([v]) => v === step)?.[1] ?? step}` }]);
  const cli = $derived(`pacto block plan adoption/${name} --values values.json`);
  function open(m: 'plan' | 'release') {
    mode = m; step = adopted ? '' : 'gate'; flow.reset();
    openDialog({ kind: 'custom', label: `${m === 'release' ? 'Release' : adopted ? 'Change the adoption step of' : 'Adopt'} ${kind}/${name}`, body: dlg });
  }
  const spec = $derived(promptOf({ kind: 'adoption', name: `${kind}/${name}`, goal: mode === 'release' ? `Hand ${kind} ${name} back to its Git source` : `Plan adopting ${kind} ${name}`, cmd: cli, mcp: 'pacto_block_plan', person: true, personAct: mode === 'release' ? 'remove the annotations in Git' : 'commit the annotations in Git',
    steps: mode === 'release' ? ['Open a pull request that removes the pacto.trianalab.io annotations from the object.', 'A person merges it; the operator raises the release Operation.', 'A person approves the release in Delivery.'] : ['Plan the step with pacto_block_plan (kind adoption).', 'Open a pull request that adds the declarations next to the object.', 'A person merges it; the operator follows the step.'] }));
</script>

{#snippet fields()}
  <div class="form" use:form={validation([...sc.rules])}><label class="fld"><span>Step</span><select data-adstep="1" bind:value={step} onchange={() => flow.reset()} aria-invalid={sc.invalid('step')}>{#each STEPS as [v, l] (v)}<option value={v}>{l}</option>{/each}</select></label>{#if sc.of('step')}<p class="ferr" data-adstep-err data-code={sc.at('step')[0]?.code}>{sc.of('step')}</p>{/if}</div>
{/snippet}
{#snippet dlg()}
  {#if mode === 'release'}
    <h2 tabindex="-1">Release <span class="more">{kind} {name}</span></h2>
    <p class="lede">You release it in Git: remove the annotations pacto.trianalab.io/gate and pacto.trianalab.io/delivery from {kind} {name}{namespace ? ` in ${namespace}` : ''} and merge the change.</p>
    <ol class="del-steps"><li>Remove the annotations in Git</li><li>The operator raises the release Operation</li><li>A person approves it in Delivery</li></ol>
    <p class="more">The release switches the source back to the one the adoption recorded. Pacto stops gating the object once the Operation completes.</p>
    <div class="actions"><a class="btn primary" data-adfollow="1" href="#/delivery">Follow the release in Delivery</a><AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
  {:else}
    <h2 tabindex="-1">{adopted ? 'Change the adoption step' : 'Adopt'} <span class="more">{kind}/{name}</span></h2>
    <ChangeFlow {flow} kind="adoption" owner={PLATFORM} {name} home="#/build/path/sources?lens=touched" {sentences} edit={fields} blocked={validation([...sc.refused]).why} commit="Pacto publishes no adoption: a person commits these annotations in Git next to the object and the operator follows them." />
    <details class="md"><summary>Code</summary><p class="more mono">{cli}</p></details>
    <div class="actions"><AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
  {/if}
{/snippet}

{#if adopted}<button type="button" class="btn sm" data-adedit="{kind}/{name}" onclick={() => open('plan')}>Change step</button><button type="button" class="btn sm" data-adrelease="{kind}/{name}" onclick={() => open('release')}>Release</button>
{:else}<button type="button" class="btn sm" data-adopt="{kind}/{name}" onclick={() => open('plan')}>Adopt</button>{/if}
