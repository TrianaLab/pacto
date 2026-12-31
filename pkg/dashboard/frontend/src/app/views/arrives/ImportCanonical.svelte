<script lang="ts">
  import Cli from '../../kit/Cli.svelte';
  import ChangeFlow from '../../kit/ChangeFlow.svelte';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  // Import an interface or an adapter (#600 M15b, the create cell of each): another installation's published block,
  // copied into your registry by digest (POST /api/block/plan with start import, the same call pacto_block_plan makes).
  // The kernel pins the reference, judges its signer against the publishers you trust for the kind and runs its suite
  // here; a refusal shows its code. A clean plan publishes through the one Review and publish (ChangeFlow, R5-04) by its
  // intent digest after a fresh sign-in, signed as you or saved as a draft a person accepts.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { forget } from '../../data/core.ts';
  import { FieldCheck, ruleCheck } from '../../kit/fieldCheck.svelte.ts';
  import { validation, required, form } from '../../kit/validation.ts';
  // iface: on an interface's page, the interface the imported adapter implements (the dialog says so)
  // bare: no button of its own (Add from a reference opens it, its reference read already, through open)
  let { kind, iface = '', bare = false }: { kind: 'interface' | 'adapter'; iface?: string; bare?: boolean } = $props();
  let ref = $state(''), name = $state('');
  const change = $derived({ kind, ...(name.trim() ? { name: name.trim() } : {}), start: { import: ref.trim() } });
  const cli = $derived(`pacto block plan ${kind}/${name.trim() || '<name>'} --start import:${ref.trim() || '<oci reference>@sha256:<digest>'}`);
  // R15-forms (RC05): an OCI reference names its registry host and repository (ghcr.io/acme/adapters/x, a tag or digest
  // after it), judged by the server's ociRef rule (POST /api/field-check), the rule the import plan applies, as it is typed
  const ic = new FieldCheck(() => (ref.trim() ? ruleCheck('ociRef', `the ${kind}`, ref, 'ref') : null));
  const refErr = $derived(ic.of('ref'));
  // a name typed (empty: its repository's) is judged by the server's name rule, as it is typed
  const nc = new FieldCheck(() => (name.trim() ? ruleCheck('name', kind, name, 'name') : null));
  // the reference is present (required(), the one client rule) and the server's rules hold it and the name: what Review waits on
  const iv = $derived(validation([required('ref', ref, 'the OCI reference: paste it above'), ...ic.refused, ...nc.refused]));
  const flow = createBlockFlow(() => [$state.snapshot(change) as never]);
  const reset = () => flow.reset();
  // the planned change in one sentence (R5-03): what is copied, under which name, for which interface
  const sentences = $derived(ref.trim() && !refErr ? [{ text: `Import the ${kind} ${ref.trim()}${name.trim() ? ` as ${name.trim()}` : ''}${iface ? `, an adapter of ${iface}` : ''}: copied into your registry exactly as published, after Pacto checks who signed it and runs its checks here` }] : []);
  const shown = $derived(name.trim() || ref.trim().split(/[/@:]/).filter(Boolean).at(-2) || kind);
  $effect(() => { if (flow.published.length) forget(); });
  export function open(from = '') { ref = from; name = ''; reset(); openDialog({ kind: 'custom', label: `Import an ${kind}`, body: dlg }); }
  const spec = $derived(promptOf({ kind, name: name.trim() || `a new ${kind}`, goal: `Import the ${kind} ${ref.trim() || '(reference)'} into this platform${iface ? `, an adapter of ${iface}` : ''}`, cmd: cli, mcp: 'pacto_block_plan {start: {import}}, then pacto_block_publish', person: true, personAct: `import the ${kind}`,
    steps: ['Pin the reference to its digest and check who signed it.', 'Plan the import with pacto_block_plan and read its refusals and suite.', 'Stop before publishing: a person publishes the import with their own signature.'] }));
</script>

{#snippet dlg()}
  <h2 tabindex="-1">Import an {kind}{#if iface}{' '}<span class="more">of {iface}</span>{/if}</h2>
  <p class="more">Pacto copies another installation's published {kind} into your registry exactly as published, after it checks who signed it and runs its checks here.</p>
  {#snippet edit()}<div class="form" use:form={iv}><label class="fld"><span>OCI reference</span><input data-icref="1" bind:value={ref} oninput={reset} aria-invalid={ic.invalid('ref')} aria-describedby={refErr ? 'icref-e' : undefined} placeholder="ghcr.io/acme/{kind === 'interface' ? 'interfaces/postgresql' : 'adapters/postgresql/aws-rds'}@sha256:…" autocomplete="off" spellcheck="false"></label>{#if refErr}<p class="ferr" id="icref-e" data-icref-err data-code={ic.at('ref')[0]?.code}>{refErr}</p>{/if}
    <label class="fld"><span>Name</span><input data-icname="1" bind:value={name} oninput={reset} placeholder="its repository name" autocomplete="off" spellcheck="false" aria-invalid={nc.invalid('name')} aria-describedby={nc.of('name') ? 'icname-e' : undefined}></label>{#if nc.of('name')}<p class="ferr" id="icname-e" data-code={nc.at('name')[0]?.code}>{nc.of('name')}</p>{/if}</div>
  {/snippet}
  <ChangeFlow {flow} owner={PLATFORM} {kind} name={shown} home="#/{kind === 'interface' ? 'interfaces' : 'adapters'}/{encodeURIComponent(shown)}" {sentences} {edit} blocked={iv.why} what="{kind} {shown}" done="{shown} is imported into your registry." />
  <Cli s={cli} mcp="pacto_block_plan" />
  <div class="actions"><AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

{#if !bare}<button type="button" class="btn" data-icopen={kind} onclick={() => open()}>Import an {kind}</button>{/if}
