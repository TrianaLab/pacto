<script lang="ts" module>
  // A block parameter form drawn from its input_schema only (#600, M10b; the block system's SchemaForm), in the
  // create flow's markup (viewCreateInfra's ci-envv fieldset): an enum or a boolean is a select, a number an input within its
  // bounds, an object its fields by dotted name, a writeOnly field a locked control that never takes a literal, and in an
  // environment's form a field the schema does not mark tunable is set once in the contract. The form judges nothing
  // itself: every value goes to POST /api/block/check (debounced, 250 ms) and each refusal shows at its field, or above the
  // fields when it names none of them. A check that cannot run says so; the values are then not checked, never fine.
  // This is the one place the port reads a parameter's bounds for a control (architecture rule noHandWrittenBlockValidation).
  export type JsonSchema = {
    type?: string | string[]; properties?: Record<string, JsonSchema>; required?: string[]; enum?: unknown[]; default?: unknown;
    minimum?: number; maximum?: number; exclusiveMinimum?: number; exclusiveMaximum?: number; writeOnly?: boolean; additionalProperties?: unknown;
    'x-pacto-tier'?: string;
  };
  export type Refusal = { code: string; path: string; message: string };
  export type Leaf = { k: string; s: JsonSchema; required: boolean };

  // Every field a value is set on, by dotted name, in the schema's order.
  export function leaves(s: JsonSchema, at = ''): Leaf[] {
    return Object.entries(s.properties ?? {}).flatMap(([k, p]) => p.properties && !p.writeOnly ? leaves(p, at + k + '.') : [{ k: at + k, s: p, required: !!s.required?.includes(k) }]);
  }
  const typeOf = (s: JsonSchema) => (Array.isArray(s.type) ? s.type.find((t) => t !== 'null') : s.type) ?? '';
  // A typed value as the check takes it: a number the field types as one, a boolean likewise; anything else as typed, so
  // the check refuses it at its field instead of the form dropping it.
  function typed(s: JsonSchema | undefined, v: string): unknown {
    const t = s ? typeOf(s) : '';
    if ((t === 'integer' || t === 'number') && v.trim() !== '' && Number.isFinite(Number(v))) return Number(v);
    if (t === 'boolean' && (v === 'true' || v === 'false')) return v === 'true';
    return v;
  }
  // The values the form holds, nested as the check takes them; an empty field is no value.
  export function valuesOf(schema: JsonSchema, vals: Record<string, string>): Record<string, unknown> {
    const by = new Map(leaves(schema).map((l) => [l.k, l.s]));
    const out: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(vals)) {
      if (v == null || String(v).trim() === '') continue;
      const ks = k.split('.'); let m = out;
      for (const x of ks.slice(0, -1)) m = (m[x] && typeof m[x] === 'object' ? m[x] : (m[x] = {})) as Record<string, unknown>;
      m[ks.at(-1)!] = typed(by.get(k), String(v));
    }
    return out;
  }
  // A nested value as the form's flat fields, each a string.
  export function flat(v: Record<string, unknown> | undefined, at = ''): Record<string, string> {
    return Object.fromEntries(Object.entries(v ?? {}).flatMap(([k, x]) => x && typeof x === 'object' && !Array.isArray(x) ? Object.entries(flat(x as Record<string, unknown>, at + k + '.')) : [[at + k, String(x)]]));
  }
  export const CHECK_MS = 250;
</script>

<script lang="ts">
  import { untrack, type Snippet } from 'svelte';

  type Props = {
    schema: JsonSchema;
    // the values by dotted name, as typed
    vals: Record<string, string>;
    // an environment's form; none is the values set once
    env?: string;
    // checks the values this form holds (POST /api/block/check), the refusals for the whole request; null when no check runs
    check: ((values: Record<string, unknown>) => Promise<Refusal[]>) | null;
    // the name a field posts with
    name?: (k: string) => string;
    // a value the person set, on change
    onset?: (k: string, v: string) => void;
    unchecked?: string;
    // what follows each field (Request's 'Different value in prod?')
    after?: Snippet<[string, JsonSchema]>;
    // the values it arrives with are the page's proposals (an offering's snippet), never the person's
    proposed?: boolean;
  };
  let { schema, vals = $bindable(), env = '', check, name = (k) => 'p.' + k, onset, unchecked = 'Pacto cannot check these values here, so they are not checked.', after, proposed = false }: Props = $props();
  const fields = $derived(leaves(schema));
  // a required field the person has not reached yet is marked, not refused: ParameterRequired shows once they set a value
  // or the form arrived with values (a shared link, Back from Review), never on a fresh form or one the page proposed (catalog-02)
  let touched = $state(untrack(() => !proposed && Object.values(vals).some((v) => v != null && v !== '')));
  const shown = (r: Refusal) => touched || r.code !== 'ParameterRequired';
  // a field with no value starts at its schema default
  $effect(() => { for (const l of fields) if (vals[l.k] == null && l.s.default != null) untrack(() => (vals[l.k] = String(l.s.default))); });

  const prefix = $derived(env ? `environments[${env}].values.` : 'values.');
  let refusals = $state<Refusal[] | null>(null);
  let failed = $state('');
  let seq = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const sig = $derived(JSON.stringify(valuesOf(schema, vals)));
  $effect(() => {
    void sig;
    clearTimeout(timer);
    if (!check) return;
    const run = check, values = untrack(() => valuesOf(schema, vals)), my = ++seq;
    timer = setTimeout(() => run(values).then((r) => { if (my === seq) { refusals = r; failed = ''; } }, (e: unknown) => { if (my === seq) { refusals = null; failed = e instanceof Error ? e.message : String(e); } }), CHECK_MS);
    return () => clearTimeout(timer);
  });
  // a refusal at one of this form's fields shows there; one at none of them shows above the fields, in the form of the values
  // set once (an environment's form shows only its own)
  const at = (k: string) => (refusals ?? []).filter((r) => r.path === prefix + k && shown(r));
  const keys = $derived(new Set(fields.map((l) => prefix + l.k)));
  const loose = $derived((refusals ?? []).filter((r) => shown(r) && !keys.has(r.path) && (env ? r.path.startsWith(prefix) : !r.path.startsWith('environments['))));
  const eid = (k: string) => 'sf-e-' + (env ? env + '-' : '') + k.replace(/\W+/g, '-');
  const tunable = (s: JsonSchema) => s['x-pacto-tier'] === 'tunable';
  const lo = (s: JsonSchema) => s.minimum ?? s.exclusiveMinimum;
  const hi = (s: JsonSchema) => s.maximum ?? s.exclusiveMaximum;
  const set = (k: string, v: string) => { touched = true; vals[k] = v; onset?.(k, v); };
</script>

<fieldset class="fld ci-envv" data-cienv={env || undefined} data-schemaform="1"><legend>{env ? `Values in ${env}` : 'Values'}</legend>
  {#if !check}<p class="more" role="status" data-sfstate="unchecked">{unchecked}</p>{:else if failed}<p class="more" role="status" data-sfstate="failed">Pacto could not check these values ({failed}), so they are not checked.</p>{/if}
  {#each loose as r, i (i)}<p class="ferr" role="alert" data-err=""><b>{r.code}</b> {r.message}</p>{/each}
  {#each fields as l (l.k)}{@const s = l.s}{@const t = typeOf(s)}{@const er = at(l.k)}{@const once = !!env && !tunable(s)}{@const tier = once ? 'set once in the contract' : !env && !tunable(s) ? 'set once, the same in every environment' : ''}
    {#if s.writeOnly}<label class="fld"><span>🔒︎ {l.k}</span><input name={name(l.k)} value="" placeholder="set by the platform" disabled aria-describedby={eid(l.k)}><small id={eid(l.k)}>Locked: sensitive: its value comes from a secret the platform supplies, never from the request</small></label>
    {:else if s.enum?.length || t === 'boolean'}{@const opts = s.enum?.length ? [...new Set(s.enum.map(String))] : ['true', 'false']}{@const v = vals[l.k] ?? ''}
      <label class="fld" title={once ? 'set once in the contract' : undefined}><span>{l.k}{l.required && s.default === undefined ? ' *' : ''}</span><select name={name(l.k)} aria-required={l.required ? 'true' : undefined} value={v} disabled={once} aria-invalid={er.length ? 'true' : undefined} aria-describedby={eid(l.k)} onchange={(e) => set(l.k, (e.target as HTMLSelectElement).value)}>{#if !l.required || !v}<option value=""></option>{/if}{#if v && !opts.includes(v)}<option value={v}>{v}</option>{/if}{#each opts as x (x)}<option value={x}>{x}</option>{/each}</select><small id={eid(l.k)}>{tier}</small></label>
    {:else}{@const num = t === 'integer' || t === 'number'}
      <label class="fld" title={once ? 'set once in the contract' : undefined}><span>{l.k}{l.required && s.default === undefined ? ' *' : ''}</span><input name={name(l.k)} aria-required={l.required ? 'true' : undefined} type={num ? 'number' : 'text'} min={num ? lo(s) : undefined} max={num ? hi(s) : undefined} step={t === 'integer' ? 1 : undefined} value={vals[l.k] ?? ''} disabled={once} placeholder={!num && !t ? 'any value' : undefined} autocomplete="off" spellcheck="false" aria-invalid={er.length ? 'true' : undefined} aria-describedby={eid(l.k)} oninput={(e) => { touched = true; vals[l.k] = (e.target as HTMLInputElement).value; }} onchange={(e) => set(l.k, (e.target as HTMLInputElement).value)}><small id={eid(l.k)}>{#if num && lo(s) != null && hi(s) != null}{lo(s)} to {hi(s)}{tier ? '; ' : ''}{/if}{tier}</small></label>
    {/if}
    {#each er as r, i (i)}<p class="ferr" role="alert" data-err={l.k}><b>{r.code}</b> {r.message}</p>{/each}{@render after?.(l.k, s)}
  {/each}
</fieldset>
