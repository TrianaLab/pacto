<script lang="ts">
  // #/build/offer/<name>/interface (W3 P3, #706 4.2): the interface level of an offering, its own screen: what every team
  // fills, each field with its default (the interface's input schema, read as pacto block get <ref> --detail input_schema
  // reads it), Add a field (IfaceFields) and the interface's own actions (CanonEdit).
  import LevelScreen from './LevelScreen.svelte';
  import IfaceFields from './IfaceFields.svelte';
  import CanonEdit from './CanonEdit.svelte';
  import { leaves, labelOf, limitsSaid, type JsonSchema } from '../../kit/SchemaForm.svelte';
  import { readBlock, offeringOwner, withFacts, providedBy, type OfferingPage } from '../../data/builder/reads.ts';
  import { stepDownHref } from '../../kit/kit.ts';
  import { readTone } from '../../data/flows/states.ts';
  import type { FocusSpec } from '../../kit/Focus.svelte';
  import type { Route } from '../../router.ts';

  let { page, name, route }: { page: OfferingPage | null; name: string; route: Route } = $props();
  const impl = $derived(page?.d?.entity.implementation);
  const o = $derived(page ? withFacts(page.o, page.facts) : undefined);
  const iface = $derived(impl?.interface.name ?? '');
  const back = $derived(route.query.get('back') ?? ''), from = $derived(route.query.get('from') ?? '');
  // the interface's fields: undefined while read, null when Pacto could not read them (unknown, never none)
  let schema = $state<JsonSchema | null | undefined>(undefined);
  $effect(() => { const r = impl?.interface.read ? impl.interface.ref : ''; schema = undefined; if (!r) { schema = null; return; } let on = true; void readBlock({ ref: r, detail: 'input_schema' }).then((b) => { if (on) schema = (b.inputSchema ?? null) as JsonSchema | null; }, () => { if (on) schema = null; }); return () => { on = false; }; });
  const fields = $derived(schema ? leaves(schema) : []);
  const adapters = $derived(impl ? [...new Set(providedBy(impl).map((a) => a.adapter).filter(Boolean))] : []);
  const spec = $derived<FocusSpec>({ center: { label: iface || 'interface', sub: `interface${impl?.interface.version ? ` ${impl.interface.version}` : ''}`, tone: readTone(impl?.interface.read) }, lt: 'Offering', rt: 'Adapters',
    left: [{ label: name, sub: 'offering', href: stepDownHref(name, back, from, 2), edge: { label: 'implements' } }],
    right: adapters.map((a) => ({ label: a, sub: 'adapter', href: stepDownHref(name, back, from, 4, a), edge: { label: 'built by' } })) });
</script>

<LevelScreen {name} {route} lv={3} title={iface} found={!!o && !!impl} question="What does every team fill?" answer="The same fields on every platform; an adapter builds them." {spec}>
  <section class="sec" aria-labelledby="lvi-h" data-lv-view="interface"><h2 class="h4" id="lvi-h">Fields</h2>
    {#if schema === undefined}<p class="more" role="status">Pacto is reading the fields of {iface}…</p>
    {:else if schema === null}<p class="more" data-lvi-unread>Pacto does not hold {iface}, so its fields are unknown, not none. <a href="#/build/catalog?import=interface">Add from a reference</a></p>
    {:else}<ul class="rows" data-lvi-fields>{#each fields as f (f.k)}<li data-lvi-field={f.k}><span class="t1">{labelOf(f.k)}</span><span class="s more">{f.s.default !== undefined ? `default ${JSON.stringify(f.s.default)}` : f.required ? 'required' : 'no default'}{limitsSaid(f.s) ? ` · ${limitsSaid(f.s)}` : ''}</span><span class="chip">{Array.isArray(f.s.type) ? f.s.type.join(' or ') : f.s.type ?? 'any'}</span></li>{:else}<li class="more">{iface} asks teams for nothing.</li>{/each}</ul>{/if}
  </section>
  {#if impl?.interface.read}<IfaceFields name={iface} owner={o ? offeringOwner(o) : undefined} />{/if}
  <p class="more"><CanonEdit kind="interface" name={iface} /></p>
</LevelScreen>
