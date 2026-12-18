<script lang="ts">
  import { publishSigned } from '../../data/freshSignIn.ts';
  import { refusalOf, personLine } from '../../data/errors.ts';
  import { plainRefusal, labelOf } from '../../kit/SchemaForm.svelte';
  // Import an interface or an adapter (#600 M15b, the create cell of each): another installation's published block,
  // copied into your registry by digest (POST /api/block/plan with start import, the same call pacto_block_plan makes).
  // The kernel pins the reference, judges its signer against the publishers you trust for the kind and runs its suite
  // here; a refusal shows its code. A clean plan publishes by its intent digest, signed as you or saved as a draft a
  // person accepts.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { openDialog, toast } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { forget } from '../../data/core.ts';
  import { api, type BlockPlan } from '../../../lib/api.ts';
  import { publishedSaid } from '../../kit/vocab.ts';
  // iface: on an interface's page, the interface the imported adapter implements (the dialog says so)
  let { kind, iface = '' }: { kind: 'interface' | 'adapter'; iface?: string } = $props();
  let ref = $state(''), name = $state('');
  let plan = $state<BlockPlan | null>(null);
  let refused = $state<{ code: string; message: string } | null>(null);
  let busy = $state(false);
  let done = $state<{ ref: string; draft: boolean } | null>(null);
  const change = $derived({ kind, ...(name.trim() ? { name: name.trim() } : {}), start: { import: ref.trim() } });
  const cli = $derived(`pacto block plan ${kind}/${name.trim() || '<name>'} --start import:${ref.trim() || '<oci reference>@sha256:<digest>'}`);
  const reset = () => { plan = null; refused = null; done = null; };
  function open() { ref = ''; name = ''; reset(); openDialog({ kind: 'custom', label: `Import an ${kind}`, body: dlg }); }
  async function preview() {
    busy = true; reset();
    try { plan = await api.blockPlan($state.snapshot(change)); const r = plan.refusals?.[0]; if (r) { refused = { code: r.code, message: r.message }; plan = null; } }
    catch (e) { refused = refusalOf(e); } finally { busy = false; }
  }
  async function publish() {
    if (!plan?.intentDigest) return;
    busy = true;
    try { const p = plan; done = await publishSigned([p], () => api.blockPublish({ ...$state.snapshot(change), intentDigest: p.intentDigest! })); if (!done) return; forget(); toast(done.draft ? `Saved ${done.ref} as a draft: a person accepts it with their own signature.` : publishedSaid(done.ref)); }
    catch (e) { refused = refusalOf(e); plan = null; } finally { busy = false; }
  }
  const spec = $derived(promptOf({ kind, name: name.trim() || `a new ${kind}`, goal: `Import the ${kind} ${ref.trim() || '(reference)'} into this platform${iface ? `, an adapter of ${iface}` : ''}`, cmd: cli, mcp: 'pacto_block_plan {start: {import}}, then pacto_block_publish', person: true, personAct: `import the ${kind}`,
    steps: ['Pin the reference to its digest and check who signed it.', 'Plan the import with pacto_block_plan and read its refusals and suite.', 'Stop before publishing: a person publishes the import with their own signature.'] }));
</script>

{#snippet dlg()}
  <h2 tabindex="-1">Import an {kind}{#if iface} <span class="more">of {iface}</span>{/if}</h2>
  <p class="more">Pacto copies another installation's published {kind} into your registry exactly as published, after it checks who signed it and runs its checks here.</p>
  <div class="form"><label class="fld"><span>OCI reference</span><input data-icref="1" bind:value={ref} oninput={reset} placeholder="ghcr.io/acme/{kind === 'interface' ? 'interfaces/postgresql' : 'adapters/postgresql/aws-rds'}@sha256:…" autocomplete="off" spellcheck="false"></label>
    <label class="fld"><span>Name</span><input data-icname="1" bind:value={name} oninput={reset} placeholder="its repository name" autocomplete="off" spellcheck="false"></label></div>
  {#if refused}<div class="callout err" role="alert" data-code={refused.code}>{plainRefusal({ code: refused.code, path: refused.path ?? '', message: refused.message }, labelOf)}</div>{/if}
  {#if done}<p class="callout ok" role="status"><span class="g g-ok" aria-hidden="true">✓</span> {done.draft ? `Saved ${done.ref} as a draft: a person accepts it with their own signature.` : publishedSaid(done.ref)}</p>
  {:else if plan}<details class="md" open><summary>What is imported</summary><pre class="code">{plan.declarations}</pre></details><p class="more" role="status">Pacto planned it with no refusal.{personLine(plan) ? ` ${personLine(plan)}` : ''} Publishing writes it as you.</p>{/if}
  <p class="more mono">{cli}</p>
  <div class="actions">{#if plan?.intentDigest && !done}<button type="button" class="btn primary" data-icpub="1" disabled={busy} onclick={publish}>Import</button>{:else if !done}<button type="button" class="btn primary" data-icplan="1" disabled={busy || !ref.trim()} onclick={preview}>{ref.trim() ? 'Plan the import' : 'Name a reference first'}</button>{/if}<AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

<button type="button" class="btn" data-icopen={kind} onclick={open}>Import an {kind}</button>
