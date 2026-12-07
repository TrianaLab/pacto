<script lang="ts">
  // Import a catalog (#600 M15b, the catalog kind's create and update): another installation's signed catalog of
  // offerings and golden paths, read beside the trust list's blocks.catalogs, planned as a catalog block through POST
  // /api/block/plan (the call pacto block plan catalog/<name> --values and pacto_block_plan make). The plan reads the
  // catalog and refuses one whose signature does not carry the identity named. Change opens an imported catalog's
  // document to plan its next declaration. A clean plan publishes by its intent digest, signed as you or saved as a draft
  // a person accepts.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { openDialog, toast } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { forget } from '../../data/core.ts';
  import { api, ApiError, type BlockPlan } from '../../../lib/api.ts';
  type Doc = { name: string; ref: string; identity: string; issuer: string };
  const EMPTY: Doc = { name: '', ref: '', identity: '', issuer: 'https://token.actions.githubusercontent.com' };
  let d = $state<Doc>({ ...EMPTY });
  let editing = $state('');
  let imported = $state<Doc[] | null>(null);
  let plan = $state<BlockPlan | null>(null);
  let refused = $state<{ code: string; message: string } | null>(null);
  let busy = $state(false);
  let done = $state<{ ref: string; draft: boolean } | null>(null);
  const values = $derived({ name: d.name.trim(), ref: d.ref.trim(), identity: d.identity.trim(), issuer: d.issuer.trim() });
  const change = $derived({ kind: 'catalog', name: values.name, values });
  const ready = $derived(!!(values.name && values.ref && values.identity && values.issuer));
  const cli = $derived(`pacto block plan catalog/${values.name || '<name>'} --values catalog.yaml`);
  const why = (e: unknown) => (e instanceof ApiError ? { code: e.code || String(e.status), message: e.message } : { code: 'Unknown', message: (e as Error)?.message || 'Pacto did not answer' });
  const reset = () => { plan = null; refused = null; done = null; };
  async function open() {
    d = { ...EMPTY }; editing = ''; reset(); imported = null;
    openDialog({ kind: 'custom', label: 'Import a catalog', body: dlg });
    // the catalogs imported as catalog blocks, newest declaration each; unread leaves Change out, never an empty list
    try { imported = ((await api.blockList({ kind: 'catalog' })).blocks ?? []).map((b) => ({ ...EMPTY, ...(b.values as Partial<Doc>), name: b.name })); } catch { imported = null; }
  }
  function edit(c: Doc) { d = { ...c }; editing = c.name; reset(); }
  async function preview() {
    busy = true; reset();
    try { plan = await api.blockPlan($state.snapshot(change)); const r = plan.refusals?.[0]; if (r) { refused = { code: r.code, message: r.message }; plan = null; } }
    catch (e) { refused = why(e); } finally { busy = false; }
  }
  async function publish() {
    if (!plan?.intentDigest) return;
    busy = true;
    try { done = await api.blockPublish({ ...$state.snapshot(change), intentDigest: plan.intentDigest }); forget(); toast(done.draft ? `Saved ${done.ref} as a draft: a person accepts it with their own signature.` : `Published ${done.ref}.`); }
    catch (e) { refused = why(e); plan = null; } finally { busy = false; }
  }
  const spec = $derived(promptOf({ kind: 'catalog', name: values.name || 'a new catalog', goal: `Import the catalog ${values.ref || '(reference)'} into this platform`, cmd: cli, mcp: 'pacto_block_plan {kind: "catalog", values}, then pacto_block_publish', person: true, personAct: 'import the catalog',
    steps: ['Name the catalog, its OCI reference and the identity and issuer its signature carries.', 'Plan the import with pacto_block_plan and read its refusals.', 'Stop before publishing: a person publishes the import with their own signature.'] }));
</script>

{#snippet dlg()}
  <h2 tabindex="-1">{editing ? `Change the catalog ${editing}` : 'Import a catalog'}</h2>
  <p class="more">Pacto reads another installation's signed catalog of offerings and golden paths beside the ones your trust list names, and still judges every entry by the publishers you trust.</p>
  {#if imported?.length}<ul class="rows" aria-label="Imported catalogs">{#each imported as c (c.name)}<li><span class="t1">{c.name}</span><span class="s mono">{c.ref}</span><button type="button" class="btn sm" data-catedit={c.name} onclick={() => edit(c)}>Change</button></li>{/each}</ul>{/if}
  <div class="form"><label class="fld"><span>Name</span><input data-catf="name" bind:value={d.name} oninput={reset} disabled={!!editing} placeholder="acme-platform" autocomplete="off" spellcheck="false"></label>
    <label class="fld"><span>OCI reference</span><input data-catf="ref" bind:value={d.ref} oninput={reset} placeholder="ghcr.io/acme/catalogs/platform:1.0.0" autocomplete="off" spellcheck="false"></label>
    <label class="fld"><span>Signer identity</span><input data-catf="identity" bind:value={d.identity} oninput={reset} placeholder="https://github.com/acme/catalog/.github/workflows/release.yml@refs/heads/main" autocomplete="off" spellcheck="false"></label>
    <label class="fld"><span>Issuer</span><input data-catf="issuer" bind:value={d.issuer} oninput={reset} autocomplete="off" spellcheck="false"></label></div>
  {#if refused}<div class="callout err" role="alert"><b class="mono">{refused.code}</b> {refused.message}</div>{/if}
  {#if done}<p class="callout ok" role="status"><span class="g g-ok" aria-hidden="true">✓</span> {done.draft ? `Saved ${done.ref} as a draft: a person accepts it with their own signature.` : `Published ${done.ref}.`}</p>
  {:else if plan}<details class="md" open><summary>The catalog it imports</summary><pre class="code">{plan.declarations}</pre></details><p class="more" role="status">Pacto planned it with no refusal{plan.needsPerson?.length ? `; a person clears ${plan.needsPerson.join(', ')}` : ''}.</p>{/if}
  <p class="more mono">{cli}</p>
  <div class="actions">{#if plan?.intentDigest && !done}<button type="button" class="btn primary" data-catpub="1" disabled={busy} onclick={publish}>{editing ? 'Publish the change' : 'Import'}</button>{:else if !done}<button type="button" class="btn primary" data-catplan="1" disabled={busy || !ready} onclick={preview}>{ready ? (editing ? 'Plan the change' : 'Plan the import') : 'Fill in every field first'}</button>{/if}<AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

<button type="button" class="btn" data-catopen="1" onclick={open}>Import a catalog</button>
