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
    'x-pacto-tier'?: string; description?: string; examples?: unknown[]; format?: string; pattern?: string; minLength?: number; maxLength?: number;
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

  // What a person needs to fill a free field (#452 Lane M item 10): its label in plain words, the unit its name carries,
  // one line of help, a placeholder with a real example, what it allows in plain words and its default.
  const UNITS: [RegExp, string][] = [[/Gi$/, 'GiB'], [/GiB$/, 'GiB'], [/Mi$/, 'MiB'], [/MiB$/, 'MiB'], [/KiB$/, 'KiB'], [/Millis$/, 'thousandths of a CPU'], [/Minutes$/, 'minutes'], [/Hours$/, 'hours'], [/Days$/, 'days'], [/Seconds$/, 'seconds'], [/Percent$/, '%'], [/Ratio$/, 'from 0 to 1'], [/GB$/, 'GB'], [/Size$/, '']];
  export function unitOf(k: string): string { const leaf = k.split('.').pop() ?? k; return UNITS.find(([re]) => re.test(leaf))?.[1] ?? ''; }
  export function labelOf(k: string): string {
    const leaf = (k.split('.').pop() ?? k).replace(/(Gi|GiB|Mi|MiB|KiB|Millis|Minutes|Hours|Days|Seconds|Percent|Ratio|GB)$/, '');
    const w = leaf.replace(/([a-z0-9])([A-Z])/g, '$1 $2').replace(/[-_]/g, ' ').toLowerCase().trim();
    return w ? w[0].toUpperCase() + w.slice(1) : k;
  }
  const BY_FORMAT: Record<string, string> = { duration: '15m', hostname: 'api.example.com', 'idn-hostname': 'api.example.com', uri: 'https://api.example.com', email: 'team@example.com', 'date-time': '2026-12-31T10:00:00Z', ipv4: '10.0.0.1', cidr: '10.0.0.0/16', cron: '0 3 * * *', size: '10Gi' };
  const BY_NAME: [RegExp, string][] = [[/cidr/i, '10.0.0.0/16'], [/schedule|cron/i, '0 3 * * *'], [/host|domain/i, 'api.example.com'], [/url|endpoint/i, 'https://collector.example.com:4317'], [/duration|ttl|timeout|interval/i, '15m'], [/version/i, '16'], [/name$/i, 'orders'], [/email/i, 'team@example.com'], [/size|storage|memory/i, '10Gi'], [/issuer/i, 'letsencrypt-prod'], [/class/i, 'small']];
  // the placeholder: the schema's example, its default, else an example for its format or its name
  export function exampleOf(k: string, s: JsonSchema): string {
    const x = s.examples?.[0] ?? s.default;
    if (x != null && x !== '') return typeof x === 'string' ? x : JSON.stringify(x);
    const t = Array.isArray(s.type) ? s.type.find((y) => y !== 'null') : s.type;
    if (t === 'integer' || t === 'number') { const lo = s.minimum ?? s.exclusiveMinimum, hi = s.maximum ?? s.exclusiveMaximum; return String(lo != null && hi != null ? Math.round((lo + hi) / 2) : lo ?? hi ?? 1); }
    return BY_FORMAT[s.format ?? ''] ?? BY_NAME.find(([re]) => re.test(k.split('.').pop() ?? k))?.[1] ?? 'a value';
  }
  // what the field allows, in plain words: its range or length, its form and its default
  export function allowsOf(s: JsonSchema): string {
    const lo = s.minimum ?? s.exclusiveMinimum, hi = s.maximum ?? s.exclusiveMaximum;
    const parts = [lo != null && hi != null ? `${lo} to ${hi}` : lo != null ? `at least ${lo}` : hi != null ? `at most ${hi}` : '',
      s.minLength != null && s.maxLength != null ? `${s.minLength} to ${s.maxLength} characters` : s.maxLength != null ? `at most ${s.maxLength} characters` : '',
      s.pattern ? `in the form ${s.pattern}` : '', s.default != null && s.default !== '' ? `default ${typeof s.default === 'string' ? s.default : JSON.stringify(s.default)}` : ''];
    return parts.filter(Boolean).join('; ');
  }
  // the inline check as the person types, in plain words; '' when the value reads fine here (the plan judges the rest)
  export function inlineError(s: JsonSchema, v: string): string {
    if (v === '') return '';
    const t = Array.isArray(s.type) ? s.type.find((y) => y !== 'null') : s.type;
    if (t === 'integer' || t === 'number') {
      const n = Number(v), lo = s.minimum ?? s.exclusiveMinimum, hi = s.maximum ?? s.exclusiveMaximum;
      if (!Number.isFinite(n) || (t === 'integer' && !Number.isInteger(n))) return `Use ${t === 'integer' ? 'a whole number' : 'a number'}.`;
      if ((lo != null && n < lo) || (hi != null && n > hi)) return `Use a number ${lo != null && hi != null ? `from ${lo} to ${hi}` : lo != null ? `of at least ${lo}` : `of at most ${hi}`}.`;
      return '';
    }
    if (s.maxLength != null && v.length > s.maxLength) return `Use at most ${s.maxLength} characters.`;
    if (s.minLength != null && v.length < s.minLength) return `Use at least ${s.minLength} characters.`;
    try { if (s.pattern && !new RegExp(s.pattern, 'u').test(v)) return `Use the form ${s.pattern}, such as ${exampleOf('', s)}.`; } catch { /* a pattern this browser does not read is the plan's to judge */ }
    return '';
  }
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
  };
  let { schema, vals = $bindable(), env = '', check, name = (k) => 'p.' + k, onset, unchecked = 'Pacto cannot check these values here, so they are not checked.', after }: Props = $props();
  const fields = $derived(leaves(schema));
  // a required field the person has not reached yet is marked, not refused: ParameterRequired shows once they set a value
  // or the form arrived with values (a shared link, Back from Review), never on a fresh form (catalog-02)
  let touched = $state(untrack(() => Object.values(vals).some((v) => v != null && v !== '')));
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
      <label class="fld" title={once ? 'set once in the contract' : undefined}><span>{labelOf(l.k)}{l.required && s.default === undefined ? ' *' : ''} <span class="more mono sf-key">{l.k}</span></span><select name={name(l.k)} aria-required={l.required ? 'true' : undefined} value={v} disabled={once} aria-invalid={er.length ? 'true' : undefined} aria-describedby={eid(l.k)} onchange={(e) => set(l.k, (e.target as HTMLSelectElement).value)}>{#if !l.required || !v}<option value=""></option>{/if}{#if v && !opts.includes(v)}<option value={v}>{v}</option>{/if}{#each opts as x (x)}<option value={x}>{x}</option>{/each}</select><small id={eid(l.k)} data-sf-help={l.k}>{s.description ? `${s.description} ` : ''}{tier ? `${tier[0].toUpperCase()}${tier.slice(1)}.` : ''}</small></label>
    {:else}{@const num = t === 'integer' || t === 'number'}{@const unit = unitOf(l.k)}{@const allows = allowsOf(s)}{@const live = inlineError(s, vals[l.k] ?? '')}
      <label class="fld" title={once ? 'set once in the contract' : undefined}><span>{labelOf(l.k)}{unit ? ` (${unit})` : ''}{l.required && s.default === undefined ? ' *' : ''} <span class="more mono sf-key">{l.k}</span></span><input name={name(l.k)} aria-required={l.required ? 'true' : undefined} type={num ? 'number' : 'text'} min={num ? lo(s) : undefined} max={num ? hi(s) : undefined} step={t === 'integer' ? 1 : undefined} value={vals[l.k] ?? ''} disabled={once} placeholder={exampleOf(l.k, s)} autocomplete="off" spellcheck="false" aria-invalid={er.length || live ? 'true' : undefined} aria-describedby={eid(l.k)} oninput={(e) => { touched = true; vals[l.k] = (e.target as HTMLInputElement).value; }} onchange={(e) => set(l.k, (e.target as HTMLInputElement).value)}><small id={eid(l.k)} data-sf-help={l.k}>{s.description || `${labelOf(l.k)}${unit ? `, in ${unit}` : ''}.`}{allows ? ` Allows ${allows}.` : ''}{tier ? ` ${tier[0].toUpperCase()}${tier.slice(1)}.` : ''}</small></label>
      {#if live}<p class="ferr" role="alert" data-sf-live={l.k}>{live}</p>{/if}
    {/if}
    {#each er as r, i (i)}<p class="ferr" role="alert" data-err={l.k}><b>{r.code}</b> {r.message}</p>{/each}{@render after?.(l.k, s)}
  {/each}
</fieldset>
