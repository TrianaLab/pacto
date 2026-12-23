<script lang="ts">
  import Cli from '../../kit/Cli.svelte';
  import { send } from '../../data/write.ts';
  import Act from '../../kit/Act.svelte';
  import { publishSigned } from '../../data/freshSignIn.ts';
  import { refusalOf, personLine } from '../../data/errors.ts';
  import Refusal from '../../kit/Refusal.svelte';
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
  // an OCI reference names its registry host and repository (ghcr.io/acme/adapters/x, a tag or digest after it): anything
  // else is said beside the field and never planned (the kernel would only refuse it)
  const OCI_REF = /^(oci:\/\/)?(localhost|[a-z0-9-]+(\.[a-z0-9-]+)+|[a-z0-9.-]+:\d+)(:\d+)?\/[a-z0-9._/-]+([:@][\w.:-]+)?$/i;
  const refErr = $derived(ref.trim() && !OCI_REF.test(ref.trim()) ? 'An OCI reference names its registry and repository, such as ghcr.io/acme/adapters/postgresql@sha256:…' : '');
  function open() { ref = ''; name = ''; reset(); openDialog({ kind: 'custom', label: `Import an ${kind}`, body: dlg }); }
  async function preview() {
    busy = true; reset();
    try { plan = await api.blockPlan($state.snapshot(change)); const r = plan.refusals?.[0]; if (r) { refused = { code: r.code, message: r.message }; plan = null; } }
    catch (e) { refused = refusalOf(e); } finally { busy = false; }
  }
  async function publish() {
    if (!plan?.intentDigest) return;
    busy = true;
    try { const p = plan; done = await publishSigned([p], () => send('blockPublish', { ...$state.snapshot(change), intentDigest: p.intentDigest! })); if (!done) return; forget(); toast(done.draft ? `Saved ${done.ref} as a draft: a person accepts it with their own signature.` : publishedSaid(done.ref)); }
    catch (e) { refused = refusalOf(e); plan = null; } finally { busy = false; }
  }
  const spec = $derived(promptOf({ kind, name: name.trim() || `a new ${kind}`, goal: `Import the ${kind} ${ref.trim() || '(reference)'} into this platform${iface ? `, an adapter of ${iface}` : ''}`, cmd: cli, mcp: 'pacto_block_plan {start: {import}}, then pacto_block_publish', person: true, personAct: `import the ${kind}`,
    steps: ['Pin the reference to its digest and check who signed it.', 'Plan the import with pacto_block_plan and read its refusals and suite.', 'Stop before publishing: a person publishes the import with their own signature.'] }));
</script>

{#snippet dlg()}
  <h2 tabindex="-1">Import an {kind}{#if iface} <span class="more">of {iface}</span>{/if}</h2>
  <p class="more">Pacto copies another installation's published {kind} into your registry exactly as published, after it checks who signed it and runs its checks here.</p>
  <div class="form"><label class="fld"><span>OCI reference</span><input data-icref="1" bind:value={ref} oninput={reset} aria-invalid={refErr ? 'true' : undefined} aria-describedby={refErr ? 'icref-e' : undefined} placeholder="ghcr.io/acme/{kind === 'interface' ? 'interfaces/postgresql' : 'adapters/postgresql/aws-rds'}@sha256:…" autocomplete="off" spellcheck="false"></label>{#if refErr}<p class="ferr" id="icref-e" data-icref-err>{refErr}</p>{/if}
    <label class="fld"><span>Name</span><input data-icname="1" bind:value={name} oninput={reset} placeholder="its repository name" autocomplete="off" spellcheck="false"></label></div>
  {#if refused}<Refusal r={refused} />{/if}
  {#if done}<p class="callout ok" role="status"><span class="g g-ok" aria-hidden="true">✓</span> {done.draft ? `Saved ${done.ref} as a draft: a person accepts it with their own signature.` : publishedSaid(done.ref)}</p>
  {:else if plan}<details class="md" open><summary>What is imported</summary><pre class="code">{plan.declarations}</pre></details><p class="more" role="status">Pacto planned it with no refusal.{personLine(plan) ? ` ${personLine(plan)}` : ''} Publishing writes it as you.</p>{/if}
  <Cli s={cli} mcp="pacto_block_plan" />
  <div class="actions">{#if plan?.intentDigest && !done}<button type="button" class="btn primary" data-icpub="1" disabled={busy} onclick={publish}>Import</button>{:else if !done}<Act action="local" class="btn primary" data-icplan="1" {busy} why={ref.trim() ? refErr : 'Paste the OCI reference above first.'} onclick={preview}>Plan the import</Act>{/if}<AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

<button type="button" class="btn" data-icopen={kind} onclick={open}>Import an {kind}</button>
