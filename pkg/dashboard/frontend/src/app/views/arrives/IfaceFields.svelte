<script lang="ts">
  // The interface level's own view (audit r3 W22, RC26): what an offering's interface asks teams for, edited in place on the
  // offering's How it is built at level 3, with the breadcrumb back. Add a field plans the interface's next revision with
  // its core.properties.<field> edit path, with the default a team that sets nothing gets (the kernel's rule: a field
  // needs a default or a required entry) and whether it may differ per environment (x-pacto-tier), the same call pacto block
  // plan interface/<name> --set and pacto_block_plan make, through the one Review and publish (ChangeFlow). Who may not
  // change the interface proposes the field to its owning team, as every kernel change does (kit/propose.ts).
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { FieldCheck } from '../../kit/fieldCheck.svelte.ts';
  import { validation, required, form } from '../../kit/validation.ts';
  import { planChange } from '../../data/flows/reads.ts';
  import ChangeFlow, { type Sentence } from '../../kit/ChangeFlow.svelte';
  import { proposalOf } from '../../kit/propose.ts';
  import { PLATFORM } from '../../../lib/session.svelte.ts';

  let { name, owner = PLATFORM, asks = '' }: { name: string; owner?: string; asks?: string } = $props();
  const TYPES: [string, string][] = [['string', 'text'], ['integer', 'a whole number'], ['boolean', 'yes or no']];
  let f = $state(''), type = $state('string'), about = $state(''), def = $state(''), perEnv = $state(false);
  const key = $derived(f.trim());
  // a field name the kernel takes as a property: a letter, then letters, digits or dashes

  const prop = $derived(proposalOf(owner || PLATFORM, `the interface ${name}`));
  // the default as its type reads it; one that does not read as the type is said at the field, never planned
  // the default as typed, a number where the field holds one: the interface's own check judges both the name and whether
  // the default is what the field holds (R15-forms: edit.core.properties.<field>), never a rule here
  const dv = $derived(type === 'boolean' ? def === 'true' : def.trim() === '' ? null : type === 'integer' && !Number.isNaN(Number(def.trim())) ? Number(def.trim()) : def.trim());
  const draft = $derived<Record<string, unknown>>(!key || dv === null ? {} : { [`core.properties.${key}`]: { type, default: dv, 'x-pacto-tier': perEnv ? 'tunable' : 'contract', ...(about.trim() ? { description: about.trim() } : {}) } });
  const fc = new FieldCheck(() => { if (!Object.keys(draft).length) return null; const c = { kind: 'interface', name, edit: $state.snapshot(draft) }; return () => planChange(c as never).then((r) => r.refusals ?? []); }, (path) => (!path.startsWith('edit.core.properties.') ? '' : path.endsWith('.default') ? 'default' : path.endsWith('.type') ? 'type' : path.endsWith('.description') ? 'about' : 'name'));
  // a refusal of the default names its path (edit.core.properties.<field>.default): it shows at the default
  const bad = $derived(fc.of('name'));
  const badDefault = $derived(fc.of('default'));
  // what Review waits on: the field named and its default given (required(), the one client rule), then the interface's
  // own check of both, in its words (R15-forms, H3)
  const fv = $derived(validation([required('name', key, 'the field a name'), required('default', def, 'the default a team that sets nothing gets', type !== 'boolean'), ...fc.refused]));
  const why = $derived(fv.why);
  const edit = $derived<Record<string, unknown>>(why ? {} : draft);
  // R15-fields: an empty field is required()'s, shown by ChangeFlow blocked; the flow plans nothing then, never a refusal of its own
  const flow = createBlockFlow(() => (why ? [] : [{ kind: 'interface', name, edit: $state.snapshot(edit) }]), { propose: () => prop?.team ?? '' });
  const sentences = $derived<Sentence[]>(why ? [] : [{ text: `Add the field ${key} (${TYPES.find((t) => t[0] === type)?.[1]}), ${String(dv)} unless a team sets it${perEnv ? ', and it may differ per environment' : ''}${about.trim() ? `: ${about.trim()}` : ''}`, remove: () => { f = ''; flow.reset(); } }]);
  const changed = () => flow.reset();
</script>

<section class="card if-fields" aria-labelledby="iff-h" data-iface-fields={name}>
  <h2 class="h4" id="iff-h">What teams fill in {name}</h2>
  <p class="more">{asks ? `Teams fill ${asks} today.` : 'The fields every team fills when it asks for this offering, the same on every platform.'} A new field reaches every offering and adapter of {name} with its next revision.</p>
  {#if prop}<p class="callout" data-propose-why>{prop.why}</p>{/if}
  {#snippet fields()}<div class="form" use:form={fv}>
    <label class="fld"><span>Field name</span><input data-iff="name" bind:value={f} oninput={changed} placeholder="e.g. retentionDays" autocomplete="off" spellcheck="false" aria-invalid={fc.invalid('name')} aria-describedby={bad ? 'iff-bad' : undefined}></label>
    {#if bad}<p class="more err" id="iff-bad" role="alert">{bad}</p>{/if}
    <label class="fld"><span>What it contains</span><select data-iff="type" bind:value={type} onchange={changed} aria-invalid={fc.invalid('type')}>{#each TYPES as [v, w] (v)}<option value={v}>{w}</option>{/each}</select></label>
    <label class="fld"><span>What teams read beside it (optional)</span><input data-iff="about" bind:value={about} oninput={changed} placeholder="e.g. how many days backups are kept" autocomplete="off" aria-invalid={fc.invalid('about')}></label>
    {#if type === 'boolean'}<label class="fld"><span>Default</span><select data-iff="default" bind:value={def} onchange={changed} aria-invalid={fc.invalid('default')}><option value="false">no</option><option value="true">yes</option></select></label>
    {:else}<label class="fld"><span>Default, for a team that sets nothing</span><input data-iff="default" bind:value={def} oninput={changed} inputmode={type === 'integer' ? 'numeric' : undefined} autocomplete="off" aria-invalid={fc.invalid('default')} aria-describedby={badDefault ? 'iff-bad-d' : undefined}></label>{#if badDefault}<p class="more err" id="iff-bad-d" role="alert">{badDefault}</p>{/if}{/if}
    <label class="cb-f"><input type="checkbox" data-iff="tier" bind:checked={perEnv} onchange={changed}> It may differ per environment</label>
  </div>{/snippet}
  <ChangeFlow {flow} owner={owner || PLATFORM} kind="interface" {name} home="#/build/catalog?open=interface" {sentences} edit={fields} what="field" blocked={why} />
</section>
