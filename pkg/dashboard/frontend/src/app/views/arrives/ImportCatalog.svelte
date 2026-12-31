<script lang="ts">
  import Identifier from '../../kit/Identifier.svelte';
  // Import a catalog (#600 M15b, the catalog kind's create and update): another installation's signed catalog of
  // offerings and golden paths, read beside the trust list's blocks.catalogs, planned as a catalog block through POST
  // /api/block/plan (the call pacto block plan catalog/<name> --values and pacto_block_plan make). The plan reads the
  // catalog and refuses one whose signature does not carry the identity named. Change opens an imported catalog's
  // document to plan its next declaration. Both end in the ChangeFlow (#600 M16 phase 10): Review and publish, then the
  // result, signed as you or saved as a draft a person accepts.
  import Cli from '../../kit/Cli.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import ChangeFlow, { type Sentence } from '../../kit/ChangeFlow.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { listBlocks } from '../../data/builder/reads.ts';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import { proposalOf } from '../../kit/propose.ts';
  import { FieldCheck } from '../../kit/fieldCheck.svelte.ts';
  import { validation, required, form } from '../../kit/validation.ts';
  import { planChange } from '../../data/flows/reads.ts';
  type Doc = { name: string; ref: string; identity: string; issuer: string };
  const EMPTY: Doc = { name: '', ref: '', identity: '', issuer: 'https://token.actions.githubusercontent.com' };
  let d = $state<Doc>({ ...EMPTY });
  let editing = $state('');
  let imported = $state<Doc[] | null>(null);
  const values = $derived({ name: d.name.trim(), ref: d.ref.trim(), identity: d.identity.trim(), issuer: d.issuer.trim() });
  const ready = $derived(!!(values.name && values.ref && values.identity && values.issuer));
  // a catalog is the platform team's: who is not on it sends the import to them as a draft they review (kit/propose.ts)
  const prop = $derived(proposalOf(PLATFORM, 'the catalogs this platform imports'));
  const flow = createBlockFlow(() => (ready ? [{ kind: 'catalog', name: values.name, values: $state.snapshot(values) }] : []), { propose: () => prop?.team ?? '' });
  // R15-forms (H4): each field is judged by the plan of this import as it is typed (the catalog read, the signature checked
  // against the identity named), its refusal at the field its path names; each is present (required(), the one client rule)
  const catField = (p: string) => (p.includes('identity') ? 'identity' : p.includes('issuer') ? 'issuer' : p.includes('ref') ? 'ref' : p.includes('name') ? 'name' : '');
  const pc = new FieldCheck(() => { const v = $state.snapshot(values); return ready ? () => planChange({ kind: 'catalog', name: v.name, values: v } as never).then((r) => r.refusals ?? []) : null; }, catField);
  const cv = $derived(validation([required('name', d.name, 'the catalog a name'), required('ref', d.ref, 'its OCI reference'), required('identity', d.identity, 'the identity its signature carries'), required('issuer', d.issuer, 'the issuer of that identity'), ...pc.refused]));
  const was = $derived(imported?.find((c) => c.name === editing));
  const sentences = $derived<Sentence[]>(!ready ? [] : editing && was ? [{ text: was.ref !== values.ref ? `${editing}: reference ${was.ref} → ${values.ref}` : `${editing}: signer ${values.identity}` }] : [{ text: `Import the catalog ${values.name} from ${values.ref}, signed by ${values.identity}` }]);
  const cli = $derived(`pacto block plan catalog/${values.name || '<name>'} --values catalog.yaml`);
  // bare: no button of its own (Add from a reference opens it, its reference read already, through open)
  let { bare = false }: { bare?: boolean } = $props();
  export async function open(ref = '') {
    d = { ...EMPTY, ref }; editing = ''; flow.reset(); imported = null;
    openDialog({ kind: 'custom', label: 'Import a catalog', body: dlg });
    // the catalogs imported as catalog blocks, newest declaration each; unread leaves Change out, never an empty list
    try { imported = ((await listBlocks({ kind: 'catalog' })).blocks ?? []).map((b) => ({ ...EMPTY, ...(b.values as Partial<Doc>), name: b.name })); } catch { imported = null; }
  }
  function edit(c: Doc) { d = { ...c }; editing = c.name; flow.reset(); }
  const spec = $derived(promptOf({ kind: 'catalog', name: values.name || 'a new catalog', goal: `Import the catalog ${values.ref || '(reference)'} into this platform`, cmd: cli, mcp: 'pacto_block_plan {kind: "catalog", values}, then pacto_block_publish', person: true, personAct: 'import the catalog',
    steps: ['Name the catalog, its OCI reference and the identity and issuer its signature carries.', 'Plan the import with pacto_block_plan and read its refusals.', 'Stop before publishing: a person publishes the import with their own signature.'] }));
</script>

{#snippet fields()}<div class="form" use:form={cv}><label class="fld"><span>Name</span><input data-catf="name" bind:value={d.name} oninput={() => flow.reset()} disabled={!!editing} placeholder="acme-platform" autocomplete="off" spellcheck="false" aria-invalid={pc.invalid('name')}></label>{@render cerr('name')}
    <label class="fld"><span>OCI reference</span><input data-catf="ref" bind:value={d.ref} oninput={() => flow.reset()} placeholder="ghcr.io/acme/catalogs/platform:1.0.0" autocomplete="off" spellcheck="false" aria-invalid={pc.invalid('ref')}></label>{@render cerr('ref')}
    <label class="fld"><span>Signer identity</span><input data-catf="identity" bind:value={d.identity} oninput={() => flow.reset()} placeholder="https://github.com/acme/catalog/.github/workflows/release.yml@refs/heads/main" autocomplete="off" spellcheck="false" aria-invalid={pc.invalid('identity')}></label>{@render cerr('identity')}
    <label class="fld"><span>Issuer</span><input data-catf="issuer" bind:value={d.issuer} oninput={() => flow.reset()} autocomplete="off" spellcheck="false" aria-invalid={pc.invalid('issuer')}></label>{@render cerr('issuer')}{@render cerr('')}</div>{/snippet}
{#snippet cerr(f: string)}{#if pc.of(f)}<p class="ferr" data-catf-err={f} data-code={pc.at(f)[0]?.code}>{pc.of(f)}</p>{/if}{/snippet}
{#snippet dlg()}
  <h2 tabindex="-1">{editing ? `Change the catalog ${editing}` : 'Import a catalog'}</h2>
  <p class="more">Pacto reads another installation's signed catalog of offerings and golden paths beside the ones your trust list names, and still judges every entry by the publishers you trust.</p>
  {#if imported?.length}<ul class="rows" aria-label="Imported catalogs">{#each imported as c (c.name)}<li><span class="t1">{c.name}</span><span class="s"><Identifier full={c.ref} /></span><button type="button" class="btn sm" data-catedit={c.name} onclick={() => edit(c)}>Change</button></li>{/each}</ul>{/if}
  <ChangeFlow {flow} owner={PLATFORM} kind="catalog" name={values.name || 'the catalog'} home="#/build/catalog" {sentences} edit={fields} blocked={cv.why} />
  <Cli s={cli} mcp="pacto_block_plan" />
  <div class="actions"><AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

{#if !bare}<button type="button" class="btn" data-catopen="1" onclick={() => open()}>Import a catalog</button>{/if}
