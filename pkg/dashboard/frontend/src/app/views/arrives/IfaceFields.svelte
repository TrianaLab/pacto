<script lang="ts">
  // The interface level's own view (audit r3 W22, RC26): what an offering's interface asks teams for, edited in place on the
  // offering's How it is built at level 3, with the breadcrumb back. Add a field plans the interface's next revision with
  // its core.properties.<field> edit path, with the default a team that sets nothing gets (the kernel's rule: a field
  // needs a default or a required entry) and whether it may differ per environment (x-pacto-tier), the same call pacto block
  // plan interface/<name> --set and pacto_block_plan make, through the one Review and publish (ChangeFlow). Who may not
  // change the interface proposes the field to its owning team, as every kernel change does (kit/propose.ts).
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import ChangeFlow, { type Sentence } from '../../kit/ChangeFlow.svelte';
  import { proposalOf } from '../../kit/propose.ts';
  import { PLATFORM } from '../../../lib/session.svelte.ts';

  let { name, owner = PLATFORM, asks = '' }: { name: string; owner?: string; asks?: string } = $props();
  const TYPES: [string, string][] = [['string', 'text'], ['integer', 'a whole number'], ['boolean', 'yes or no']];
  let f = $state(''), type = $state('string'), about = $state(''), def = $state(''), perEnv = $state(false);
  const key = $derived(f.trim());
  // a field name the kernel takes as a property: a letter, then letters, digits or dashes
  const bad = $derived(key && !/^[a-zA-Z][a-zA-Z0-9-]*$/.test(key) ? 'A field name starts with a letter and holds only letters, digits and dashes.' : '');
  const prop = $derived(proposalOf(owner || PLATFORM, `the interface ${name}`));
  // the default as its type reads it; one that does not read as the type is said at the field, never planned
  const dv = $derived(type === 'boolean' ? def === 'true' : type === 'integer' ? (/^-?\d+$/.test(def.trim()) ? Number(def.trim()) : null) : def.trim() || null);
  const why = $derived(!key ? 'Name the field first.' : bad || (dv === null ? (type === 'integer' ? 'Give the default as a whole number.' : 'Give the default a team that sets nothing gets.') : ''));
  const edit = $derived<Record<string, unknown>>(why ? {} : { [`core.properties.${key}`]: { type, default: dv, 'x-pacto-tier': perEnv ? 'tunable' : 'contract', ...(about.trim() ? { description: about.trim() } : {}) } });
  const flow = createBlockFlow(() => (why ? { code: 'ParameterRequired', message: why } : [{ kind: 'interface', name, edit: $state.snapshot(edit) }]), { propose: () => prop?.team ?? '' });
  const sentences = $derived<Sentence[]>(why ? [] : [{ text: `Add the field ${key} (${TYPES.find((t) => t[0] === type)?.[1]}), ${String(dv)} unless a team sets it${perEnv ? ', and it may differ per environment' : ''}${about.trim() ? `: ${about.trim()}` : ''}`, remove: () => { f = ''; flow.reset(); } }]);
  const changed = () => flow.reset();
</script>

<section class="card if-fields" aria-labelledby="iff-h" data-iface-fields={name}>
  <h2 class="h4" id="iff-h">What teams fill in {name}</h2>
  <p class="more">{asks ? `Teams fill ${asks} today.` : 'The fields every team fills when it asks for this offering, the same on every platform.'} A new field reaches every offering and adapter of {name} with its next revision.</p>
  {#if prop}<p class="callout" data-propose-why>{prop.why}</p>{/if}
  {#snippet form()}<div class="form">
    <label class="fld"><span>Field name</span><input data-iff="name" bind:value={f} oninput={changed} placeholder="e.g. retentionDays" autocomplete="off" spellcheck="false" aria-invalid={bad ? 'true' : undefined} aria-describedby={bad ? 'iff-bad' : undefined}></label>
    {#if bad}<p class="more err" id="iff-bad" role="alert">{bad}</p>{/if}
    <label class="fld"><span>What it holds</span><select data-iff="type" bind:value={type} onchange={changed}>{#each TYPES as [v, w] (v)}<option value={v}>{w}</option>{/each}</select></label>
    <label class="fld"><span>What teams read beside it (optional)</span><input data-iff="about" bind:value={about} oninput={changed} placeholder="e.g. how many days backups are kept" autocomplete="off"></label>
    {#if type === 'boolean'}<label class="fld"><span>Default</span><select data-iff="default" bind:value={def} onchange={changed}><option value="false">no</option><option value="true">yes</option></select></label>
    {:else}<label class="fld"><span>Default, for a team that sets nothing</span><input data-iff="default" bind:value={def} oninput={changed} inputmode={type === 'integer' ? 'numeric' : undefined} autocomplete="off"></label>{/if}
    <label class="cb-f"><input type="checkbox" data-iff="tier" bind:checked={perEnv} onchange={changed}> It may differ per environment</label>
  </div>{/snippet}
  <ChangeFlow {flow} owner={owner || PLATFORM} kind="interface" {name} home="#/build/catalog?open=interface" {sentences} edit={form} what="field" blocked={why} />
</section>
