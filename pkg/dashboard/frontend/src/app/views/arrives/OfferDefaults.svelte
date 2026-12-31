<script lang="ts">
  // The offering's defaults and limits for teams (D2, #706 4.2, W3 P3), at its own level: read from the served overlay
  // (Fleet.OfferingImplementation overlay and envOverlays), one line per field it narrows, and Edit defaults, which draws
  // the Choices of Offer to teams (OverlayChoices) and plans the offering edit paths overlay and adapters.<env>.overlay
  // through the one Review and publish (ChangeFlow), the call pacto block plan offering/<name> --set overlay=… makes.
  // Clear defaults plans every narrowing dropped (null). Who may not change it proposes it to the owning team.
  import ChangeFlow, { type Sentence } from '../../kit/ChangeFlow.svelte';
  import OverlayChoices from './OverlayChoices.svelte';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { proposalOf } from '../../kit/propose.ts';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import { readBlock, type Implementation } from '../../data/builder/reads.ts';
  import { leaves, labelOf, type JsonSchema } from '../../kit/SchemaForm.svelte';
  import { overlayOf, overlayEdit, overlayDoc, type OverlaySet, type Narrow } from '../../data/builder/overlay.ts';
  import { stepDownHref } from '../../kit/kit.ts';
  import { FieldCheck } from '../../kit/fieldCheck.svelte.ts';
  import { validation, form } from '../../kit/validation.ts';
  import { planChange } from '../../data/flows/reads.ts';
  import { overlayAt } from '../../data/builder/overlay.ts';

  let { impl, name, owner = PLATFORM, envs = [] }: { impl: Implementation; name: string; owner?: string; envs?: string[] } = $props();
  const was = $derived(overlayOf(impl));
  let editing = $state(false);
  let value = $state<OverlaySet>({ all: {}, env: {} });
  let schema = $state<JsonSchema | null | undefined>(undefined);
  const prop = $derived(proposalOf(owner || PLATFORM, `the defaults of ${name}`));
  const edit = $derived(overlayEdit(value, was));
  const changed = $derived(JSON.stringify(edit) !== JSON.stringify(overlayEdit(was, was)));
  // the plan check of the edit as it is typed (R15-forms): each refusal at the field it names, Review waiting on it
  const fc = new FieldCheck(() => { if (!editing || !changed) return null; const c = { kind: 'offering', name, edit: $state.snapshot(edit) }; return () => planChange(c as never).then((r) => r.refusals ?? []); }, (path) => { const w = overlayAt(path); return w ? `${w.env}:${w.field}` : ''; });
  const fv = $derived(validation([...fc.refused]));
  const flow = createBlockFlow(() => (editing && changed ? [{ kind: 'offering', name, edit: $state.snapshot(edit) }] : []), { propose: () => prop?.team ?? '' });
  const said = (n: Narrow) => [n.default !== undefined ? `default ${JSON.stringify(n.default)}` : '', n.max !== undefined ? `at most ${n.max}` : '', n.min !== undefined ? `at least ${n.min}` : '', n.longest !== undefined ? `at most ${n.longest} characters` : '', n.values ? `one of ${n.values.join(', ')}` : '', n.hidden ? 'hidden from teams' : ''].filter(Boolean).join(', ');
  const lines = (s: OverlaySet) => [...Object.entries(s.all).map(([k, n]) => ({ k, env: '', t: said(n) })), ...Object.entries(s.env).flatMap(([e, m]) => Object.entries(m).map(([k, n]) => ({ k, env: e, t: said(n) })))];
  const sentences = $derived<Sentence[]>(!changed ? [] : lines(value).length ? lines(value).map((l) => ({ text: `${labelOf(l.k)}${l.env ? ` in ${l.env}` : ''}: ${l.t}` })) : [{ text: `Clear every default and limit of ${name}: teams get the interface's own` }]);
  function open() {
    editing = true; value = structuredClone($state.snapshot(was)); flow.reset();
    if (schema === undefined && impl.interface.read) void readBlock({ ref: impl.interface.ref, detail: 'input_schema' }).then((b) => (schema = (b.inputSchema ?? null) as JsonSchema | null), () => (schema = null));
  }
  const clear = () => { value = { all: {}, env: {} }; flow.reset(); };
  const set = $derived(!!overlayDoc(was.all) || Object.values(was.env).some((m) => !!overlayDoc(m)));
</script>

<section class="card off-defaults" aria-labelledby="od-h" data-offer-defaults={name}>
  <h2 class="h4" id="od-h">Defaults and limits for teams</h2>
  {#if !set}<p class="more" data-od-none>Teams get the defaults and limits of {impl.interface.name} as they are.</p>
  {:else}<ul class="rows" data-od-lines>{#each lines(was) as l (l.env + l.k)}<li data-od-line={l.k} data-od-env={l.env || undefined}><span class="t1">{labelOf(l.k)}</span><span class="s more">{l.t}</span>{#if l.env}<span class="chip">{l.env}</span>{/if}</li>{/each}</ul>{/if}
  {#if !editing}<p><button type="button" class="btn sm" data-od-edit onclick={open}>Edit defaults</button>{#if !impl.interface.read}{' '}<span class="more">Pacto does not hold {impl.interface.name}: <a href={stepDownHref(name, '', '', 3)}>open the interface</a></span>{/if}</p>
  {:else}
    {#if prop}<p class="callout" data-propose-why>{prop.why}</p>{/if}
    {#snippet fields()}{#if schema === undefined}<p class="more" role="status">Pacto is reading the fields of {impl.interface.name}…</p>{:else if schema === null}<p class="more">Pacto could not read the fields of {impl.interface.name}: unknown, not none.</p>{:else}<div use:form={fv}><OverlayChoices fields={leaves(schema)} {envs} bind:value check={fc} onchange={() => flow.reset()} /></div>{#if set}<p><button type="button" class="btn sm" data-od-clear onclick={clear}>Clear defaults</button></p>{/if}{/if}{/snippet}
    <ChangeFlow {flow} owner={owner || PLATFORM} kind="offering" {name} home={stepDownHref(name, '', '', 2)} {sentences} edit={fields} what="defaults" blocked={fv.why} />
    <p><button type="button" class="btn sm" data-od-cancel onclick={() => { editing = false; flow.reset(); }}>Close</button></p>
  {/if}
</section>
