<script lang="ts" module>
  import { cronPhrase } from './cron.ts';
  // A block parameter form drawn from its input_schema only (#600, M10b; the block system's SchemaForm), in the
  // create flow's markup (viewCreateInfra's ci-envv fieldset): an enum or a boolean is a select, a number an input within its
  // bounds, an object its fields by dotted name, a writeOnly field a locked control that never takes a literal, and in an
  // environment's form a field the schema does not mark tunable is set once in the contract. The form judges nothing
  // itself: every value goes to POST /api/block/check (debounced, 250 ms) and each refusal shows at its field, or above the
  // fields when it names none of them. A check that cannot run says so; the values are then not checked, never fine.
  // This is the one place the port reads a parameter's bounds for a control (architecture rule noHandWrittenBlockValidation).
  export type JsonSchema = {
    title?: string; type?: string | string[]; properties?: Record<string, JsonSchema>; required?: string[]; enum?: unknown[]; default?: unknown;
    minimum?: number; maximum?: number; exclusiveMinimum?: number; exclusiveMaximum?: number; writeOnly?: boolean; additionalProperties?: unknown;
    items?: JsonSchema; minItems?: number; maxItems?: number; 'x-pacto-owner'?: string; 'x-pacto-tier'?: string; 'x-pacto-allowed'?: string; 'x-pacto-domains'?: string[]; 'x-pacto-recommended'?: string; description?: string; examples?: unknown[]; format?: string; pattern?: string; minLength?: number; maxLength?: number; deprecated?: boolean;
  };
  // next: the change that clears it, when the refusal names one (a UseNotAllowed's draft on the named service)
  export type Refusal = { code: string; path: string; message: string; next?: { draft?: string; set?: string; service?: string; entry?: string; edit?: string } };
  // A field that names another block, as the server serves it beside the schema (schemax.Slots: a block's inputSlots, an
  // offering parameter's dependency or service): a need names a configuration of the offering it gives, a use a service
  // by what it serves. The form reads these, never a schema keyword, so a block a person makes draws like a starter one.
  export type FormSlot = { path: string; kind: 'need' | 'use'; offering?: string; serves?: string };
  export type Leaf = { k: string; s: JsonSchema; required: boolean; slot?: FormSlot };
  // the offering a need field names; '' for any other field
  export const needOf = (slot: FormSlot | undefined) => (slot?.kind === 'need' ? slot.offering ?? '' : '');
  // the name a use field's service serves; '' for any other field
  export const servesOf = (slot: FormSlot | undefined) => (slot?.kind === 'use' ? slot.serves ?? '' : '');

  // Every field a value is set on, by dotted name, in the schema's order; a field the schema deprecates is left out, as
  // the offering keeps it only for older values (cold test 2, C10)
  export function leaves(s: JsonSchema, at = ''): Leaf[] {
    return Object.entries(s.properties ?? {}).filter(([, p]) => !p.deprecated).flatMap(([k, p]) => p.properties && !p.writeOnly ? leaves(p, at + k + '.') : [{ k: at + k, s: p, required: !!s.required?.includes(k) }]);
  }
  const typeOf = (s: JsonSchema) => (Array.isArray(s.type) ? s.type.find((t) => t !== 'null') : s.type) ?? '';
  // a list field holds its items as a JSON array string (builder round 10 B6: an array was one text box that refused every
  // way to type it); an older value typed with commas or spaces reads as its items
  export function itemsOf(v: string | undefined): string[] {
    if (!v) return [];
    try { const x: unknown = JSON.parse(v); if (Array.isArray(x)) return x.map((i) => (typeof i === 'string' ? i : JSON.stringify(i))); } catch { /* typed by hand */ }
    return v.split(/[\s,]+/).filter(Boolean);
  }
  // A typed value as the check takes it: a number the field types as one, a boolean likewise, a list its non-empty items
  // typed by the items' schema; anything else as typed, so the check refuses it at its field instead of the form dropping it.
  function typed(s: JsonSchema | undefined, v: string): unknown {
    const t = s ? typeOf(s) : '';
    if (t === 'array') return itemsOf(v).map((x) => x.trim()).filter(Boolean).map((x) => typed(s?.items, x));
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
      const x = typed(by.get(k), String(v));
      if (Array.isArray(x) && !x.length) continue;
      m[ks.at(-1)!] = x;
    }
    return out;
  }
  // A nested value as the form's flat fields, each a string.
  export function flat(v: Record<string, unknown> | undefined, at = ''): Record<string, string> {
    return Object.fromEntries(Object.entries(v ?? {}).flatMap(([k, x]) => x && typeof x === 'object' && !Array.isArray(x) ? Object.entries(flat(x as Record<string, unknown>, at + k + '.')) : [[at + k, Array.isArray(x) ? JSON.stringify(x) : String(x)]]));
  }
  export { CHECK_MS } from './fieldCheck.svelte.ts';
  // limitsSaid: a field's limits in words (one of a, b; at least n; at most m), for a page that lists the fields a schema
  // asks for without drawing their controls (the create flow's choices step, R5-37)
  export const limitsSaid = (x: JsonSchema) => [x.enum ? `one of ${x.enum.map(String).join(', ')}` : '', x.minimum != null ? `at least ${x.minimum}` : '', x.maximum != null ? `at most ${x.maximum}` : ''].filter(Boolean).join(', ');

  // What a person needs to fill a free field (#452 Lane M item 10): its label in plain words, the unit its name carries,
  // one line of help, a placeholder with a real example, what it allows in plain words and its default.
  const UNITS: [RegExp, string][] = [[/Gi$/, 'GiB'], [/GiB$/, 'GiB'], [/Mi$/, 'MiB'], [/MiB$/, 'MiB'], [/KiB$/, 'KiB'], [/Millis$/, '1000 = one CPU'], [/Minutes$/, 'minutes'], [/Hours$/, 'hours'], [/Days$/, 'days'], [/Seconds$/, 'seconds'], [/Percent$/, '%'], [/Ratio$/, 'from 0 to 1'], [/GB$/, 'GB'], [/Size$/, '']];
  export function unitOf(k: string): string { const leaf = k.split('.').pop() ?? k; return UNITS.find(([re]) => re.test(leaf))?.[1] ?? ''; }
  // a field's label in plain words, kept in labels.ts so a data module reads it without this component (first-load budget)
  import { labelOf, inSentence } from './labels.ts';
  import { FIELD_HELP } from './vocab.ts';
  export { labelOf, inSentence };
  // a value in words where its name is a code (cold test 3 M15): a cache's eviction policies, and on or off for a switch
  const WORDS: Record<string, string> = { 'allkeys-lru': 'least recently used keys first', 'allkeys-lfu': 'least often used keys first', 'volatile-lru': 'least recently used keys with an expiry first', 'volatile-ttl': 'keys closest to their expiry first', noeviction: 'nothing: writes fail when it is full' };
  // a switch's true and false read on and off
  export const valueWords = (v: string) => (v === 'true' ? 'on' : v === 'false' ? 'off' : WORDS[v] ?? v);
  const BY_FORMAT: Record<string, string> = { duration: '15m', hostname: 'api.example.com', 'idn-hostname': 'api.example.com', uri: 'https://api.example.com', email: 'team@example.com', 'date-time': '2026-12-31T10:00:00Z', ipv4: '10.0.0.1', cidr: '10.0.0.0/16', cron: '0 3 * * *', size: '10Gi' };
  const BY_NAME: [RegExp, string][] = [[/cidr/i, '10.0.0.0/16'], [/schedule|cron/i, '0 3 * * *'], [/host|domain/i, 'api.example.com'], [/url|endpoint/i, 'https://collector.example.com:4317'], [/duration|ttl|timeout|interval/i, '15m'], [/version/i, '16'], [/name$/i, 'orders'], [/email/i, 'team@example.com'], [/size|storage|memory/i, '10Gi'], [/issuer/i, 'letsencrypt-prod'], [/class/i, 'small']];
  // the placeholder: the schema's example, its default, else an example for its format or its name
  // R12-09 (RC05): a placeholder reads as an example, never as a value already filled in (sg-0123abcd looked set)
  export const exampleSaid = (x: string) => (x ? `e.g. ${x}` : '');
  export function exampleOf(k: string, s: JsonSchema, need = ''): string {
    const x = s.examples?.[0] ?? s.default;
    if (x != null && x !== '') return typeof x === 'string' ? x : JSON.stringify(x);
    const t = Array.isArray(s.type) ? s.type.find((y) => y !== 'null') : s.type;
    if (t === 'integer' || t === 'number') { const lo = s.minimum ?? s.exclusiveMinimum, hi = s.maximum ?? s.exclusiveMaximum; return String(lo != null && hi != null ? Math.round((lo + hi) / 2) : lo ?? hi ?? 1); }
    // a field naming another block reads with that block's kind as its example (a backup, a bucket); an object field
    // shows the empty one; never the words "a value" (cold test 5 C16)
    if (need) return need;
    if (t === 'object') return '{}';
    if (t === 'array') return '[]';
    const leaf = k.split('.').pop() ?? k, such = /such as (\S+?)(,|$| )/.exec(s.pattern ? ruleOf(s.pattern) : '')?.[1];
    // else the field's own name as a name, which every name pattern allows (backupBucket reads backup-bucket)
    return BY_FORMAT[s.format ?? ''] ?? BY_NAME.find(([re]) => re.test(leaf))?.[1] ?? such ?? leaf.replace(/([a-z0-9])([A-Z])/g, '$1-$2').toLowerCase();
  }
  // A list's choices in the order its description names them (small, medium, large where the schema lists them
  // alphabetically, cold test 5 M15); the schema's order when the description does not name every one.
  // a choice in words (cold test 10 C11): the label the schema gives it (x-pacto-labels), else its value in words
  export const choiceLabel = (s: JsonSchema, x: string) => (s as { 'x-pacto-labels'?: Record<string, string> })['x-pacto-labels']?.[x] ?? valueWords(x);
  export function choicesOf(s: JsonSchema): string[] {
    const xs = [...new Set((s.enum ?? []).map(String))], d = s.description ?? '';
    const at = (x: string) => d.search(new RegExp(`(?<![\\w-])${x.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}(?![\\w-])`));
    return xs.length > 1 && xs.every((x) => at(x) >= 0) ? [...xs].sort((a, b) => at(a) - at(b)) : xs;
  }
  // What a schema pattern allows, in plain words (cold test C4): the one place a pattern becomes a sentence, so no form, no
  // help line and no inline check shows a raw regular expression. A pattern this table does not know says '' and the
  // caller names an example instead.
  const DNS = '[a-z0-9]([-a-z0-9]*[a-z0-9])?';
  const RULES: Record<string, string> = {
    [`^${DNS}$`]: 'lowercase letters, numbers and dashes',
    [`^(${DNS})?$`]: 'lowercase letters, numbers and dashes, or nothing',
    '^[a-z0-9]([-.a-z0-9]*[a-z0-9])?$': 'lowercase letters, numbers, dashes and dots',
    '^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$': 'lowercase letters, numbers, dashes and dots',
    '^([a-z0-9]([-.a-z0-9]*[a-z0-9])?)?$': 'lowercase letters, numbers, dashes and dots, or nothing',
    '^[a-z0-9]([-a-z0-9.]{0,251}[a-z0-9])?$': 'lowercase letters, numbers, dashes and dots, up to 253 characters',
    [`^${DNS}(\\.${DNS})+$`]: 'a domain name, such as api.example.com',
    [`^${DNS}(\\.${DNS})*$`]: 'a host name, such as api.example.com, or a name inside the cluster, such as postgresql',
    [`^(\\*\\.)?${DNS}(\\.${DNS})+$`]: 'a domain name, such as api.example.com, or a wildcard such as *.example.com',
    '^[a-z0-9_]([-a-z0-9_]*[a-z0-9])?(\\.[a-z0-9_]([-a-z0-9_]*[a-z0-9])?)+$': 'a DNS name, such as _acme.example.com',
    '^[A-Za-z0-9_./-]+$': 'letters, numbers, dots, dashes, underscores and slashes',
    '^[A-Za-z0-9_.-]+$': 'letters, numbers, dots, dashes and underscores',
    '^[-._a-zA-Z0-9]+$': 'letters, numbers, dots, dashes and underscores',
    '^[a-zA-Z0-9_.:/-]+$': 'letters, numbers, dots, dashes, underscores, colons and slashes',
    '^[a-zA-Z0-9][-a-zA-Z0-9_. ]*$': 'letters, numbers, spaces, dots, dashes and underscores, starting with a letter or number',
    '^https://[^\\s]+$': 'an https:// address with no spaces',
    '^[a-z0-9]([-.a-z0-9]*[a-z0-9])?(:[0-9]{1,5})?(/[a-z0-9]([-._a-z0-9]*[a-z0-9])?)*$': 'a registry address, such as registry.example.com/team/app',
    '^[0-9a-f.:]+/[0-9]{1,3}$': 'an address range, such as 10.0.0.0/16',
    '^/[-a-zA-Z0-9._~/]*$': 'a path that starts with /',
    '^(/[-a-zA-Z0-9._~/]*)?$': 'a path that starts with /, or nothing',
    '^([0-9*/,-]+ ){4}[0-9*/,-]+$': 'a five-field cron schedule, such as 0 3 * * * for every day at 03:00',
    '^([!-~]+( [!-~]+)*)?$': 'printable characters, with single spaces between words',
    '^sg-[0-9a-f]{8,17}$': 'a security group ID, such as sg-0123abcd',
    '^db\\.[a-z0-9]+\\.[a-z0-9]+$': 'an instance class, such as db.t3.micro',
    '^[a-z]{2}(-[a-z]+)+-[0-9]$': 'a region, such as eu-west-1',
    '^[0-9]+m?$': 'a whole number, or a number of thousandths ending in m, such as 500m',
    '^[0-9]+(Mi|Gi)$': 'a size, such as 512Mi or 10Gi',
  };
  export function ruleOf(pattern: string): string { return RULES[pattern] ?? ''; }
  // what the field allows, in plain words: its range or length, its form and its default
  export function allowsOf(s: JsonSchema): string {
    const lo = s.minimum ?? s.exclusiveMinimum, hi = s.maximum ?? s.exclusiveMaximum;
    const form = s.pattern ? ruleOf(s.pattern) : s.items?.pattern ? ruleOf(s.items.pattern) : '';
    const ni = s.minItems, xi = s.maxItems;
    const parts = [ni != null && xi != null ? `${ni} to ${xi} items` : ni != null ? `at least ${ni} items` : xi != null ? `at most ${xi} items` : '',lo != null && hi != null ? `${lo} to ${hi}` : lo != null ? `at least ${lo}` : hi != null ? `at most ${hi}` : '',
      form.includes('characters') ? '' : s.minLength != null && s.maxLength != null ? `${s.minLength} to ${s.maxLength} characters` : s.maxLength != null ? `at most ${s.maxLength} characters` : '',
      form, s.default != null && s.default !== '' ? `default ${typeof s.default === 'string' ? s.default : JSON.stringify(s.default)}` : ''];
    return parts.filter(Boolean).join('; ');
  }
  // a five-field cron schedule in words on the reader's clock (kit/cron.ts, the one wording), capitalized; '' for one it
  // cannot say plainly
  export function cronWords(c: string): string { const w = cronPhrase(c); return w && w[0].toUpperCase() + w.slice(1); }
  const isCron = (k: string, s: JsonSchema) => s.format === 'cron' || /(^|\.)(schedule|cron)$/i.test(k);
  // a list's items are one control each when they are plain values; a list of objects stays one advanced field
  export const isList = (s: JsonSchema) => typeOf(s) === 'array' && !!s.items && ['string', 'integer', 'number', ''].includes(typeOf(s.items)) && !s.items.properties;
  // a free-form object (no fields of its own) is for the platform team: it waits under Advanced (builder round 10 C22)
  export const isFree = (s: JsonSchema) => typeOf(s) === 'object' && !s.properties && !s.writeOnly;
  // A field's names in a sentence become its label: values.storageGi or environments[prod].values.storageGi reads
  // "Storage" or "Storage in prod", and a bare walGi reads "wal".
  function plainKeys(text: string, label: (k: string) => string, keys: Iterable<string> = []): string {
    let out = text.replace(/(?:environments\[([^\]]+)\]\.|adapters\.([a-z0-9-]+)\.)?values\.([A-Za-z0-9_.]+[A-Za-z0-9_])/g, (_, env: string | undefined, aenv: string | undefined, k: string) => label(k) + (env || aenv ? ` in ${env || aenv}` : ''))
      .replace(/\badapterValues\.([A-Za-z0-9_.]+[A-Za-z0-9_])/g, (_, k: string) => label(k));
    for (const k of keys) { const leaf = k.split('.').pop()!; if (/[A-Z.]/.test(k) || /[A-Z]/.test(leaf)) out = out.replace(new RegExp(`(?<![\\w.-])${k.replace(/\./g, '\\.')}(?![\\w-])`, 'g'), inSentence(label(k))); }
    return out;
  }
  // the refusal as the plan said it, for the Code toggle beside the plain words; '' when the words are the same
  export const rawOf = (r: Refusal, label: (k: string) => string) => (/matching \^|platform\.allowed\./.test(r.message) && plainRefusal(r, label) !== r.message ? r.message : '');
  // a refusal in plain words: its code stays on the element (data-code) for tools, never in the text a person reads
  export function plainRefusal(r: Refusal, label: (k: string) => string): string {
    // cold test 15 B1: a pattern reads as its shape in words and a chart key as the list it names; the raw text stays
    // behind Code (rawOf)
    const msg = r.message.replace(/matching (\^\S*\$)/g, (_, re: string) => `that is ${ruleOf(re) || 'in the form the offering sets'}`)
      .replace(/platform\.allowed\.([A-Za-z]+)/g, (_, k: string) => `the installation's allowed ${inSentence(labelOf(k))}`);
    // a key in camel case reads as its label, rewritten in place (nothing is taken out of the words, R15-fields)
    return plainKeys(msg, label).replace(/(?<![\w.-])[a-z][a-z0-9]*[A-Z][A-Za-z0-9]*(?![\w-])/g, (k) => inSentence(label(k))).replace(/a value of type integer/g, 'a whole number').replace(/a value of type number/g, 'a number').replace(/\bat least 1 items\b/g, 'at least 1 item').replace(/>= ?/g, 'at least ').replace(/<= ?/g, 'at most ').replace(/([^.!?])$/, '$1.');
  }
  // A field's one line of help (cold test C4): the schema's description with field names in words and without its own
  // "set once" (the tier says that once), what it allows, then the tier; a field the schema leaves undescribed gets a
  // plain line for its kind, never its label said again.
  // #706 W3: the help is one sentence (line), the rest behind its More disclosure; every form reads this one split
  const SENTENCE_END = /(?<!\b(?:e\.g|i\.e|etc|vs))[.!?]\s+(?=[A-Z0-9"'`(])/;
  export function helpOf(l: Leaf, tier: string, keys: string[]): { line: string; rest: string } {
    const t = helpText(l, tier, keys), m = SENTENCE_END.exec(t);
    return m ? { line: t.slice(0, m.index + 1), rest: t.slice(m.index + m[0].length) } : { line: t, rest: '' };
  }
  function helpText(l: Leaf, tier: string, keys: string[]): string {
    const s = l.s, t = typeOf(s), unit = unitOf(l.k);
    const desc = FIELD_HELP[l.k.split('.').pop() ?? ''] ?? plainKeys((s.description ?? '').replace(/,? set once(?=[.;]|$)/i, ''), labelOf, keys).trim();
    // cold test 14 M11: a cron field whose description already gives its example says no second one
    // cold test 15 C6: a field that names another block is picked from a list, so it says no typing rule
    const allows = s.enum?.length || needOf(l.slot) || t === 'boolean' || (isCron(l.k, s) && /cron/i.test(desc)) ? '' : allowsOf(s);
    const own = desc ? (/[.!?]$/.test(desc) ? desc : desc + '.')
      : t === 'boolean' ? 'Turn it on, or leave it off.'
      : s.enum?.length ? 'Pick one of the choices in the list.'
      : t === 'object' || t === 'array' ? `Advanced settings${unit ? `, in ${unit}` : ''}: leave it empty unless your platform team asks you to set it.`
      : t === 'integer' || t === 'number' ? `A number${unit ? ` of ${unit}` : ''}.`
      : `${l.required ? 'Required' : 'Optional'}: type the value your service needs.`;
    const ds = s['x-pacto-allowed'] === 'domains' ? s['x-pacto-domains'] : undefined;
    // a description that names every allowed domain already (the server adds them) says them once (cold test 3 M4)
    const doms = ds?.length && !ds.every((d) => desc.includes(d)) ? `Allowed domains: ${ds.slice(0, -1).join(', ')}${ds.length > 1 ? ' and ' : ''}${ds.at(-1)}.` : '';
    return [own, doms, allows ? `Allows ${allows}.` : '', tier ? `${tier[0].toUpperCase()}${tier.slice(1)}.` : ''].filter(Boolean).join(' ');
  }
</script>

<script lang="ts">
  import { untrack, type Snippet } from 'svelte';
  import AskAccess from './AskAccess.svelte';
  import { FieldCheck, fieldResult } from './fieldCheck.svelte.ts';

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
    // what follows each field (Request's 'Different value in prod?'), with the field's served slot
    after?: Snippet<[string, JsonSchema, FormSlot | undefined]>;
    // the fields that name another block, as the server serves them beside the schema (FormSlot)
    slots?: readonly FormSlot[];
    // cold test 13 C13: a field that names another block (a need) offers "Add a <kind>" in its own list when
    // addable says the kind can be added here; adddep adds one and selects it (one rule for every reference field)
    addable?: (dep: string) => boolean;
    adddep?: (k: string, dep: string) => void;
    // a form for something that exists already (a block opened in the builder): a required value it lacks is refused at
    // once, never only after an edit (cold test 5 C17)
    eager?: boolean;
    // quiet: the page itself says which required values are missing, with its way to them (the builder's Fill in …): a
    // missing value is marked on its field, never said again under it
    quiet?: boolean;
    // the values it arrives with are the page's proposals (an offering's snippet), never the person's
    proposed?: boolean;
    // the published values of what the form edits (a block opened in the builder): a field that differs is marked changed
    // and its help starts "Changed from <published>"
    published?: Record<string, string>;
    // where the values sit in a plan, when not values. (a binding's adapters.<env>.values.): refusals at prefix+field show there
    at?: string;
    // the refusals a plan answered, for a form that runs no check of its own (check null)
    given?: readonly { code: string; path?: string; message: string }[] | null;
    // checked: hands the page every answer of this form's check, so what the page says about the values (the builder's
    // Fill in …: the server's ParameterRequired, R15-fields) is the same answer the fields show, never a rule of its own
    checked?: (refusals: readonly Refusal[]) => void;
    // #452 composable blocks: a field that names a service by what it serves (a use) offers the services that
    // serve it; served lists them (null: not read), the catalog's by default (data/flows/reads.ts servingServices)
    served?: (name: string) => Promise<string[] | null>;
    // #706 W3: the builder's panel asks only for required fields: the required leaves and the leaves holding a value of
    // their own show, and every other leaf sits under the one More settings fold, with what the panel adds (extra)
    more?: boolean;
    extra?: Snippet;
  };
  let { schema, vals = $bindable(), env = '', check, name = (k) => 'p.' + k, onset, unchecked = 'Pacto cannot check these values here, so they are not checked.', after, eager = false, quiet = false, proposed = false, published, at: atPath, given = null, slots = [], addable, adddep, checked, more = false, extra, served = (n) => import('../data/flows/reads.ts').then((m) => m.servingServices(n)) }: Props = $props();
  // the services that serve each name a field asks for, read once per name; absent while reading, null when not read
  let serving = $state<Record<string, string[] | null>>({});
  $effect(() => { for (const n of new Set(all.map((l) => servesOf(l.slot)).filter(Boolean))) if (!(n in untrack(() => serving))) { const look = served; void look(n).catch(() => null).then((xs) => { serving = { ...serving, [n]: xs }; }); } });
  const changedFrom = (k: string) => (published && k in published && String(vals[k] ?? '') !== published[k] ? published[k] : null);
  const helpWith = (k: string, h: string) => { const was = changedFrom(k); return was == null ? h : `Changed from ${was === '' ? 'no value' : valueWords(was)}. ${h}`; };
  const ADD = ':add'; // the "Add a <kind>" option's value: a colon is never in a block name
  const all = $derived(leaves(schema).map((l) => ({ ...l, slot: slots.find((x) => x.path === l.k) })));
  const keyNames = $derived(all.map((l) => l.k));
  // the issuer set beside field k (a sibling closed against the installation's issuers), which the host rule reads
  // required fields first, then the fields naming another block and the optional ones that hold a value of their own;
  // the other optional fields fold away under More settings (cold test 5 M15). Split once per schema, so a field never
  // jumps out of the fold as it is typed: the values are copied untracked, since reading a key of the untracked proxy
  // would track it and fold a field the person just emptied.
  const own = (l: Leaf, v: Record<string, string>) => (!more && !!l.slot) || (v[l.k] != null && v[l.k] !== '' && v[l.k] !== String(l.s.default ?? ''));
  // keyed by the fields' names and required marks, never the schema object: a parent that builds its schema again as a
  // value changes would otherwise split again
  const fieldSet = $derived(all.map((l) => l.k + (l.required ? '*' : '')).join('|'));
  const shownKeys = $derived.by(() => { void fieldSet; const a = untrack(() => all), v = untrack(() => ({ ...vals })), req = a.filter((l) => l.required);
    return new Set((req.length || more ? [...req, ...a.filter((l) => !l.required && own(l, v))] : a).map((l) => l.k)); });
  const split = $derived.by(() => { const shown = all.filter((l) => shownKeys.has(l.k)).sort((a, b) => Number(!!b.required) - Number(!!a.required));
    const rest = all.filter((l) => !shown.includes(l)), fold = rest.filter((l) => !isFree(l.s));
    if (more) return { shown, folded: rest, adv: [] };
    // cold test 15 M11: a fold that would hide one field costs a click for nothing, so that field shows with the others
    return fold.length === 1 ? { shown: [...shown, ...fold], folded: [], adv: rest.filter((l) => isFree(l.s)) } : { shown, folded: fold, adv: rest.filter((l) => isFree(l.s)) }; });
  // a required field the person has not reached yet is marked, not refused: ParameterRequired shows once they set a value
  // or the form arrived with values (a shared link, Back from Review), never on a fresh form or one the page proposed (catalog-02)
  let touched = $state(untrack(() => eager || (!proposed && Object.values(vals).some((v) => v != null && v !== ''))));
  // a field's label (flow audit B6): its schema title when the schema gives one, else its key in words; a refusal that
  // names a key reads the same label
  const titled = (k: string) => all.find((l) => l.k === k || l.k.endsWith('.' + k))?.s.title || labelOf(k);
  // a field with no value starts at its schema default
  $effect(() => { for (const l of all) if (vals[l.k] == null && l.s.default != null) untrack(() => (vals[l.k] = String(l.s.default))); });

  const prefix = $derived(atPath ?? (env ? `environments[${env}].values.` : 'values.'));
  // the values the refusals answer: a field's refusal clears the moment its value changes (cold test 5 M15)
  let judged = $state<Record<string, string>>({});
  const sig = $derived(JSON.stringify(valuesOf(schema, vals)));
  // R15-09: the one field validator (kit/fieldCheck.svelte.ts) runs check, the plan check of these values, as they are
  // typed; a form that runs no check of its own shows the refusals a plan answered (given) through the same validator. A
  // refusal maps to the field its path names (prefix + field) and answers the values held when it was judged.
  const fc = new FieldCheck(() => {
    const run = check, g = given;
    if (run) void sig; // a plan's refusals answer the values held when they arrive, never values typed after
    const values = untrack(() => valuesOf(schema, vals));
    const plan = run ? () => run(values) : g ? () => Promise.resolve([...g]) : null;
    return plan && (() => plan().then((r) => { judged = flat(values); return r; }));
  }, (p0) => { const p = p0.replace(/\[\d+\]$/, ''); return keys.has(p) ? p.slice(prefix.length) : belongs(p) ? '' : `\u0000${p}`; });
  const failed = $derived(check ? fc.failed : '');
  $effect(() => { const r = fc.refusals; if (r && checked) untrack(() => checked(r as Refusal[])); });
  // a refusal at one of this form's fields shows there, while its value is the one it judged; one at none of them shows
  // above the fields, in the form of the values set once (an environment's form shows only its own)
  const fresh = (k: string) => (judged[k] ?? '') === String(vals[k] ?? '').trim();
  // (H2) the refusals are never filtered: each shows at the one field its path names, at the form ('') when it names none
  // of its fields, or at another form's (another environment's) key no field here reads; a field whose value changed
  // since it was judged, or a required field not reached yet (only ParameterRequired at it), shows nothing meanwhile
  // (quiet: the page says the missing ones itself, with its way to them, so a missing value is marked on its field and
  // never said under it, 3ebb7b8cc0: at() is what the field says, marked() what marks it)
  const unreached = (rs: readonly Refusal[], q = quiet) => (q || !touched) && rs.every((r) => r.code === 'ParameterRequired');
  const at = (k: string) => (fresh(k) && !unreached(fc.at(k) as Refusal[]) ? fc.at(k) : []) as Refusal[];
  const marked = (k: string) => (fresh(k) && !unreached(fc.at(k) as Refusal[], false) ? fc.at(k) : []) as Refusal[];
  // a field's one validation result: the plan check's refusals at it
  const fv = (k: string) => fieldResult(k, marked(k));
  const keys = $derived(new Set(all.map((l) => prefix + l.k)));
  const belongs = (p: string) => (env || atPath ? p.startsWith(prefix) : !p.startsWith('environments['));
  const loose = $derived((unreached(fc.at('') as Refusal[]) ? [] : fc.at('')) as Refusal[]);
  const eid = (k: string) => 'sf-e-' + (env ? env + '-' : '') + k.replace(/\W+/g, '-');
  const tunable = (s: JsonSchema) => s['x-pacto-tier'] === 'tunable';
  const lo = (s: JsonSchema) => s.minimum ?? s.exclusiveMinimum;
  const hi = (s: JsonSchema) => s.maximum ?? s.exclusiveMaximum;
  const set = (k: string, v: string) => { touched = true; vals[k] = v; onset?.(k, v); };
  // a fold opens when one of its fields has an error and otherwise keeps what the person chose: a re-render never closes it
  function openWhen(node: HTMLDetailsElement, v: boolean) { if (v) node.open = true; return { update(x: boolean) { if (x) node.open = true; } }; }
</script>

<fieldset class="fld ci-envv" data-cienv={env || undefined} data-schemaform="1"><legend>{env ? `Values in ${env}` : 'Values'}</legend>
  {#if !check && unchecked}<p class="more" role="status" data-sfstate="unchecked">{unchecked}</p>{:else if failed}<p class="more" role="status" data-sfstate="failed">Pacto could not check these values ({failed}), so they are not checked.</p>{/if}
  {#each loose as r, i (i)}<p class="ferr" role="alert" data-err="" data-code={r.code}>{plainRefusal(r, titled)}</p>{#if r.next?.edit}<AskAccess next={r.next} />{/if}{/each}
  {#snippet help(l: Leaf, tier: string)}{@const h = helpOf(l, tier, keyNames)}<small id={eid(l.k)} data-sf-help={l.k}>{helpWith(l.k, h.line)}</small>{#if h.rest}<details class="sf-hm" data-sf-helpmore={l.k}><summary>More</summary><small>{h.rest}</small></details>{/if}{/snippet}
  {#snippet field(l: Leaf)}{@const s = l.s}{@const t = typeOf(s)}{@const dep = needOf(l.slot)}{@const use = servesOf(l.slot)}{@const er = at(l.k)}{@const once = !!env && !tunable(s)}{@const tier = atPath != null ? '' : once ? 'set once in the contract' : !env && !tunable(s) ? 'set once, the same in every environment' : ''}
    <div class="sf-f">
    {#if s.writeOnly}<label class="fld"><span>🔒︎ {titled(l.k)}</span><input name={name(l.k)} value="" placeholder="set by the platform" disabled aria-describedby={eid(l.k)}><small id={eid(l.k)}>Locked: sensitive: its value comes from a secret the platform supplies, never from the request</small></label>
    {:else if s.enum?.length || t === 'boolean' || dep || (use && serving[use]?.length)}{@const opts = t === 'boolean' && !s.enum?.length ? ['true', 'false'] : use && !s.enum?.length ? serving[use] ?? [] : choicesOf(s)}{@const rec = s['x-pacto-recommended']}{@const v = vals[l.k] ?? ''}
      <label class="fld" title={once ? 'set once in the contract' : undefined} data-changed={changedFrom(l.k) != null || undefined}><span>{titled(l.k)}{l.required && s.default === undefined ? ' *' : ''}</span><select name={name(l.k)} aria-required={l.required ? 'true' : undefined} value={v} disabled={once} aria-invalid={fv(l.k).invalid(l.k)} aria-describedby={eid(l.k)} onchange={(e) => { const el = e.target as HTMLSelectElement; if (el.value === ADD && dep) { el.value = v; adddep?.(l.k, dep); } else set(l.k, el.value); }}>{#if s.default === undefined && (!l.required || !v || !opts.length)}<option value="">{l.required ? 'Choose one' : 'Not set'}</option>{/if}{#if v && !opts.includes(v)}<option value={v}>{valueWords(v)}</option>{/if}{#each opts as x (x)}<option value={x}>{choiceLabel(s, x)}{x === rec ? ' (recommended)' : ''}</option>{/each}{#if dep && adddep && addable?.(dep)}<option value={ADD} data-sf-adddep={dep}>Add a {dep}…</option>{/if}</select></label>{@render help(l, tier)}
    {:else if isList(s)}{@const items = itemsOf(vals[l.k])}{@const rows = items.length ? items : Array.from({ length: Math.max(s.minItems ?? 1, 1) }, () => '')}{@const put = (xs: string[]) => set(l.k, JSON.stringify(xs))}
      <fieldset class="fld sf-list" data-changed={changedFrom(l.k) != null || undefined} name={name(l.k)} data-sf-list={l.k} aria-describedby={eid(l.k)}><legend>{titled(l.k)}{l.required ? ' *' : ''}</legend>
        {#each rows as x, i (i)}<div class="sf-li"><input data-sf-item={l.k} aria-label="{titled(l.k)} {i + 1}" value={x} placeholder={exampleSaid(exampleOf(l.k, s.items ?? {}))} autocomplete="off" spellcheck="false" aria-invalid={fv(l.k).invalid(l.k)} oninput={(e) => put(rows.map((y, j) => (j === i ? (e.target as HTMLInputElement).value : y)))}><button type="button" class="btn sm" data-sf-remove={l.k} aria-label="Remove {inSentence(titled(l.k))} {i + 1}" disabled={rows.length <= 1} onclick={() => put(rows.filter((_, j) => j !== i))}>Remove</button></div>{/each}
        <button type="button" class="btn sm" data-sf-add={l.k} disabled={s.maxItems != null && rows.length >= s.maxItems} onclick={() => put([...rows, ''])}>Add one</button>
        {@render help(l, tier)}</fieldset>
    {:else}{@const num = t === 'integer' || t === 'number'}{@const unit = unitOf(l.k)}
      <label class="fld" title={once ? 'set once in the contract' : undefined} data-changed={changedFrom(l.k) != null || undefined}><span>{titled(l.k)}{unit ? ` (${unit})` : ''}{l.required && s.default === undefined ? ' *' : ''}</span><input name={name(l.k)} aria-required={l.required ? 'true' : undefined} type={num ? 'number' : 'text'} min={num ? lo(s) : undefined} max={num ? hi(s) : undefined} step={t === 'integer' ? 1 : undefined} value={vals[l.k] ?? ''} disabled={once} placeholder={exampleSaid(exampleOf(l.k, s, dep))} autocomplete="off" spellcheck="false" aria-invalid={fv(l.k).invalid(l.k)} aria-describedby={eid(l.k)} oninput={(e) => set(l.k, (e.target as HTMLInputElement).value)}></label>{@render help(l, tier)}
      {#if isCron(l.k, s) && cronWords(vals[l.k] ?? '')}<p class="more" data-sf-cron={l.k}>{cronWords(vals[l.k] ?? '')}</p>{/if}
    {/if}
    {#each er as r, i (i)}{@const raw = rawOf(r, titled)}<p class="ferr" role="alert" data-err={l.k} data-code={r.code}>{plainRefusal(r, titled)}</p>{#if raw}<details class="sf-raw" data-sf-raw={l.k}><summary>Code</summary><code class="mono">{raw}</code></details>{/if}{#if r.next?.edit}<AskAccess next={r.next} />{/if}{/each}{@render after?.(l.k, s, l.slot)}
    </div>
  {/snippet}
  {#each split.shown as l (l.k)}{@render field(l)}{/each}
  {#if split.adv.length}<details class="sf-more" data-sf-adv use:openWhen={split.adv.some((l) => at(l.k).length)}><summary>Advanced, for your platform team</summary><div>{#each split.adv as l (l.k)}{@render field(l)}{/each}</div></details>{/if}
  {#if split.folded.length || extra}<details class="sf-more" data-sf-more use:openWhen={split.folded.some((l) => at(l.k).length)}><summary>More settings</summary><div>{#each split.folded as l (l.k)}{@render field(l)}{/each}{@render extra?.()}</div></details>{/if}
</fieldset>
