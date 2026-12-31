import { describe, it, expect, afterEach, vi } from 'vitest';
import { zoneName } from '../../lib/format.ts';
import { mount, unmount, flushSync, tick } from 'svelte';
import SchemaForm, { leaves, valuesOf, flat, CHECK_MS, unitOf, labelOf, exampleOf, choicesOf, choiceLabel, allowsOf, ruleOf, plainRefusal, rawOf, cronWords, itemsOf, type JsonSchema, type Refusal } from './SchemaForm.svelte';
import rows from './conformance-form.fixtures.json' with { type: 'json' };
import { checksIdle } from './fieldCheck.testkit.ts';

// The form column of the conformance table (pkg/block/testdata/conformance.yaml), as POST /api/block/check answered each
// row: pkg/dashboard TestConformanceForm writes the fixture from the route itself and fails when it goes stale.
type Row = { name: string; form: string; field?: string; schema: JsonSchema; values: Record<string, unknown>; environments?: Record<string, Record<string, unknown>>; refusals: Refusal[] };
const ROWS = rows as unknown as Row[];

let apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.forEach((a) => unmount(a)); apps = []; document.body.innerHTML = ''; vi.useRealTimers(); });
const show = (props: Record<string, unknown>) => { const target = document.body.appendChild(document.createElement('div')); apps.push(mount(SchemaForm, { target, props: props as never })); flushSync(); return target; };
// the values a page holds as state, as a binding hands them in
const held = (v: Record<string, string>) => { const s = $state(v); return s; };
const waitCheck = async () => { vi.advanceTimersByTime(CHECK_MS + 1); for (let i = 0; i < 4; i++) { await tick(); await Promise.resolve(); } flushSync(); };

describe('SchemaForm: a field that names a service by what it serves (#452 composable blocks)', () => {
  const schema: JsonSchema = { type: 'object', required: ['backend'], properties: { backend: { type: 'string' } } };
  const slots = [{ path: 'backend', kind: 'use' as const, serves: 'otlp' }];
  it('offers the services that serve the name, from the lookup it is given', async () => {
    const served = vi.fn(async (n: string) => (n === 'otlp' ? ['obs-payments', 'obs-platform'] : []));
    const vals = held({});
    const el = show({ schema, slots, vals, check: null, unchecked: '', served });
    for (let i = 0; i < 4; i++) { await tick(); await Promise.resolve(); } flushSync();
    expect(served).toHaveBeenCalledWith('otlp');
    const sel = el.querySelector<HTMLSelectElement>('select[name="p.backend"]')!;
    expect([...sel.options].map((o) => o.value)).toEqual(['', 'obs-payments', 'obs-platform']);
    sel.value = 'obs-platform'; sel.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
    expect(vals.backend).toBe('obs-platform');
  });
  it('is a text field while no service serves it, never an empty list', async () => {
    const el = show({ schema, slots, vals: held({}), check: null, unchecked: '', served: async () => null });
    for (let i = 0; i < 4; i++) { await tick(); await Promise.resolve(); } flushSync();
    expect(el.querySelector('input[name="p.backend"]')).not.toBeNull();
  });
  it('says the named service has not allowed this one yet, with Ask for access, which asks its owner', async () => {
    const access = await import('../data/flows/reads.ts');
    const ask = vi.spyOn(access, 'askForAccess').mockResolvedValue('');
    const r: Refusal = { code: 'UseNotAllowed', path: 'values.backend', message: 'obs-platform does not allow payments/cart', next: { draft: 'service/obs-platform', set: 'lgtm.ingest.allow+=payments/cart', service: 'obs-platform', entry: 'payments/cart', edit: '{"remove_configuration_refs":["lgtm"]}' } };
    const el = show({ schema, vals: held({ backend: 'obs-platform' }), check: null, unchecked: '', served: async () => ['obs-platform'], given: [r] });
    await checksIdle(); // the one validator answers after CHECK_MS
    for (let i = 0; i < 4; i++) { await tick(); await Promise.resolve(); } flushSync();
    const box = el.querySelector('[data-ask-access="obs-platform"]')!;
    // the server's refusal is the field's, said by the one refusal renderer; Ask for access stands beside it
    expect(el.querySelector('.ferr[data-code="UseNotAllowed"]')).not.toBeNull();
    box.querySelector<HTMLButtonElement>('[data-ask-btn]')!.click();
    for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); } flushSync();
    expect(ask).toHaveBeenCalledWith(r.next);
    expect(el.querySelector('[data-ask-sent]')!.textContent).toBe('Asked: the owner of obs-platform reviews it.');
  });
});

describe('SchemaForm', () => {
  it('marks a field whose value differs from the published one, and its help says what it was', () => {
    const schema: JsonSchema = { type: 'object', required: ['storage', 'tier'], properties: { storage: { type: 'string' }, tier: { type: 'string', enum: ['small', 'large'] } } };
    const el = show({ schema, vals: held({ storage: '80Gi', tier: 'small' }), check: null, published: { storage: '50Gi', tier: 'small' } });
    const fld = (k: string) => el.querySelector(`[name="p.${k}"]`)!.closest('.fld')!;
    expect(fld('storage').hasAttribute('data-changed')).toBe(true);
    expect(fld('storage').querySelector('[data-sf-help]')!.textContent).toMatch(/^Changed from 50Gi\. /);
    expect(fld('tier').hasAttribute('data-changed')).toBe(false);
    expect(fld('tier').querySelector('[data-sf-help]')!.textContent).not.toMatch(/^Changed/);
  });
  // builder round 10 B6: every value type a schema declares maps to a control that sends a value the schema takes; an
  // array was one text box that refused a single ID, JSON and a comma list alike
  it('everyTypeHasAWorkingControl: a list of values is a list editor with add and remove, sent as an array', async () => {
    const schema: JsonSchema = { type: 'object', required: ['securityGroups', 'region'], properties: {
      region: { type: 'string', pattern: '^[a-z]{2}(-[a-z]+)+-[0-9]$' }, instances: { type: 'integer', minimum: 1, maximum: 5 }, ratio: { type: 'number' },
      multiAz: { type: 'boolean' }, size: { type: 'string', enum: ['small', 'large'] }, extra: { type: 'object' },
      securityGroups: { type: 'array', minItems: 1, maxItems: 2, items: { type: 'string', pattern: '^sg-[0-9a-f]{8,17}$' } } } };
    const vals = held({});
    const el = show({ schema, vals, check: null, unchecked: '' });
    for (const l of leaves(schema)) expect(el.querySelector(`[name="p.${l.k}"]`), l.k).not.toBeNull();
    expect(el.querySelector('[data-sfstate]')).toBeNull();
    // every required field at once, before any plan; the free-form object waits under Advanced
    expect([...el.querySelectorAll('.sf-f')].slice(0, 2).map((f) => f.querySelector('[name]')?.getAttribute('name'))).toEqual(['p.region', 'p.securityGroups']);
    expect(el.querySelector('[data-sf-adv] [name="p.extra"]')).not.toBeNull();
    const item = () => [...el.querySelectorAll<HTMLInputElement>('[data-sf-item="securityGroups"]')];
    expect(item().length).toBe(1);
    item()[0].value = 'sg-0123abcd'; item()[0].dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    el.querySelector<HTMLButtonElement>('[data-sf-add="securityGroups"]')!.click(); flushSync();
    item()[1].value = 'sg-4567abcd'; item()[1].dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    expect(el.querySelector<HTMLButtonElement>('[data-sf-add="securityGroups"]')!.disabled).toBe(true);
    expect(valuesOf(schema, vals)).toEqual({ securityGroups: ['sg-0123abcd', 'sg-4567abcd'] });
    el.querySelectorAll<HTMLButtonElement>('[data-sf-remove="securityGroups"]')[0].click(); flushSync();
    expect(valuesOf(schema, vals)).toEqual({ securityGroups: ['sg-4567abcd'] });
    item()[0].value = 'nope'; item()[0].dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    expect(el.querySelector('[data-sf-live]'), 'R15-forms: the form says no verdict of its own: the check judges every value').toBeNull();
  });
  it('itemsOf reads JSON or a typed list', () => {
    expect(itemsOf('sg-1, sg-2 sg-3')).toEqual(['sg-1', 'sg-2', 'sg-3']);
    expect(valuesOf({ properties: { n: { type: 'array', items: { type: 'integer' } } } }, { n: '["1","2"]' })).toEqual({ n: [1, 2] });
  });
  it('plainRefusal words a binding path by its field and environment, never the raw path', () => {
    expect(plainRefusal({ code: 'ParameterNotDeclared', path: 'adapters.prod.values.region', message: 'adapters.prod.values.region is no platform field of an adapter the offering binds there' }, labelOf)).toBe('Region in prod is no platform field of an adapter the offering binds there.');
    // a list's item reads as its list, never its index (the path walk's "The field 0 is outside")
    expect(plainRefusal({ code: 'ParameterOutOfRange', path: 'values.tools.0', message: 'The field values.tools.0 is outside this offering\'s parameters' }, labelOf)).toBe('The field Tools is outside this offering\'s parameters.');
    expect(plainRefusal({ code: 'ParameterOutOfRange', path: 'adapterValues.securityGroups', message: 'adapterValues.securityGroups: use at least 1 items' }, labelOf)).toBe('Security groups: use at least 1 item.');
  });
  it('offers no control for a field its schema deprecates (cold test 2, C10)', () => {
    expect(leaves({ type: 'object', properties: { backup: { type: 'boolean', deprecated: true }, class: { type: 'string' } } }).map((l) => l.k)).toEqual(['class']);
  });
  it('formMirrorsSchema: offers one control per field of every fixture schema, with its enum and bounds', () => {
    const schemas = [...new Map(ROWS.map((r) => [JSON.stringify(r.schema), r.schema])).values()];
    expect(schemas.length).toBeGreaterThan(0);
    for (const schema of schemas) {
      const el = show({ schema, vals: held({}), check: null });
      for (const l of leaves(schema)) {
        const c = el.querySelector<HTMLInputElement & HTMLSelectElement>(`[name="p.${l.k}"]`);
        expect(c, l.k).not.toBeNull();
        if (l.s.writeOnly) { expect(c!.disabled).toBe(true); continue; }
        if (l.s.enum) expect([...c!.options].map((o) => o.value).filter(Boolean)).toEqual(choicesOf(l.s));
        else if (l.s.type === 'boolean') expect([...c!.options].map((o) => o.value).filter(Boolean)).toEqual(['true', 'false']);
        else if (l.s.type === 'integer' || l.s.type === 'number') expect([c!.type, c!.min, c!.max]).toEqual(['number', String(l.s.minimum ?? ''), String(l.s.maximum ?? '')]);
        else expect(c!.type).toBe('text');
      }
      expect(el.querySelectorAll('[name^="p."]').length).toBe(leaves(schema).length);
      apps.forEach((a) => unmount(a)); apps = []; document.body.innerHTML = '';
    }
  });

  // TestConformanceForm: every row with a form code, entered in the form, shows that code from the check's answer at the
  // row's field (or above the fields when it names none); a row marked n/a disables the control in an environment's form.
  for (const row of ROWS) {
    it(`TestConformanceForm: ${row.name} (${row.form})`, async () => {
      vi.useFakeTimers();
      const check = vi.fn(async () => row.refusals);
      const base = show({ schema: row.schema, vals: held(flat(row.values)), check });
      const envs = Object.entries(row.environments ?? {}).map(([env, v]) => [env, show({ schema: row.schema, vals: held(flat(v)), env, check })] as const);
      await waitCheck();
      expect(check).toHaveBeenCalledWith(valuesOf(row.schema, flat(row.values)));
      if (row.form === 'n/a') {
        for (const [, el] of envs) expect(el.querySelector<HTMLInputElement>(`[name="p.${row.field}"]`)?.disabled, row.field).toBe(true);
        return;
      }
      for (const r of row.refusals) {
        const env = /^environments\[([^\]]+)\]\.values\.(.+)$/.exec(r.path), own = /^values\.(.+)$/.exec(r.path);
        const el = env ? envs.find(([e]) => e === env[1])![1] : base;
        const k = env ? env[2] : own?.[1];
        const field = k && el.querySelector(`[name="p.${k}"]`) ? k : '';
        const fe = el.querySelector(`.ferr[data-err="${field}"]`);
        expect(fe?.getAttribute('data-code'), r.path).toBe(row.form);
        expect(fe?.textContent, 'a refusal reads in words, never its code').not.toContain(row.form);
      }
    });
  }

  it('R15-fields: a quiet form hands the page every answer of its check, and marks no ParameterRequired under a field', async () => {
    vi.useFakeTimers();
    const schema: JsonSchema = { type: 'object', required: ['class'], properties: { class: { type: 'string' }, size: { type: 'integer' } } };
    const answers: (readonly Refusal[])[] = [];
    const rs: Refusal[] = [{ code: 'ParameterRequired', path: 'values.class', message: 'class is required by offering postgresql 1.0.0 and has no value' }];
    const el = show({ schema, vals: held({ size: '2' }), eager: true, quiet: true, check: async () => rs, checked: (r: readonly Refusal[]) => answers.push(r) });
    await waitCheck();
    expect(answers.at(-1), 'the server\'s answer, as the fields read it').toEqual(rs);
    expect(el.querySelector('.ferr[data-err]'), 'the page says the missing value itself').toBeNull();
    // r5 C17 (3ebb7b8cc0): an existing block's missing value is marked on its field as it opens, only its words are the page's
    expect(el.querySelector('[name="p.class"]')?.getAttribute('aria-invalid'), 'the missing value is marked on its field').toBe('true');
    expect(el.querySelector('[name="p.size"]')?.getAttribute('aria-invalid'), 'a field with no refusal is not marked').not.toBe('true');
  });
  it('rule 7 pristine: a quiet form the page proposed marks no missing value until the person sets one', async () => {
    vi.useFakeTimers();
    const schema: JsonSchema = { type: 'object', required: ['class'], properties: { class: { type: 'string' } } };
    const rs: Refusal[] = [{ code: 'ParameterRequired', path: 'values.class', message: 'class is required by offering postgresql 1.0.0 and has no value' }];
    const el = show({ schema, vals: held({}), proposed: true, quiet: true, check: async () => rs });
    await waitCheck();
    expect(el.querySelector('[name="p.class"]')?.getAttribute('aria-invalid'), 'pristine: nothing marked as it opens').not.toBe('true');
  });

  it('says a check that cannot run leaves the values not checked, never fine', async () => {
    vi.useFakeTimers();
    const schema: JsonSchema = { type: 'object', properties: { size: { type: 'integer', minimum: 1, maximum: 5 } } };
    expect(show({ schema, vals: held({}), check: null }).querySelector('[data-sfstate="unchecked"]')).not.toBeNull();
    const el = show({ schema, vals: held({ size: '9' }), check: async () => { throw new Error('no registry'); } });
    await waitCheck();
    expect(el.querySelector('[data-sfstate="failed"]')?.textContent).toBe('Pacto could not check these values (no registry), so they are not checked.');
    expect(el.querySelector('.ferr[data-err]')).toBeNull();
    // R15-forms: no inline verdict stands in for the check that could not run
    expect(el.querySelector('[data-sf-live]'), 'R15-forms: the form says no verdict of its own: the check judges every value').toBeNull();
  });

  it('checks again 250 ms after the last change, with the typed values', async () => {
    vi.useFakeTimers();
    const check = vi.fn(async () => []);
    const vals = held({});
    const el = show({ schema: { type: 'object', properties: { size: { type: 'integer' }, ha: { type: 'boolean' } } }, vals, check });
    await waitCheck();
    const inp = el.querySelector<HTMLInputElement>('[name="p.size"]')!;
    inp.value = '3'; inp.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    vi.advanceTimersByTime(CHECK_MS - 50);
    expect(check).toHaveBeenCalledTimes(1);
    await waitCheck();
    expect(check).toHaveBeenLastCalledWith({ size: 3 });
  });

  it('marks a required field on a fresh form and refuses it only once the person sets a value (catalog-02)', async () => {
    vi.useFakeTimers();
    const schema: JsonSchema = { type: 'object', required: ['storageGi'], properties: { storageGi: { type: 'integer', minimum: 10, maximum: 500 }, class: { type: 'string', enum: ['small', 'large'] } } };
    const check = vi.fn(async () => [{ code: 'ParameterRequired', path: 'values.storageGi', message: 'values.storageGi is required: set storageGi' }]);
    const el = show({ schema, vals: held({}), check });
    await waitCheck();
    expect(check).toHaveBeenCalled();
    expect(el.querySelector('.ferr')).toBeNull();
    expect(el.querySelector('[name="p.storageGi"]')!.closest('label')!.querySelector('span')!.textContent).toBe('Storage (GiB) *');
    const c = el.querySelector<HTMLSelectElement>('[name="p.class"]')!;
    c.value = 'large'; c.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
    await waitCheck();
    expect(el.querySelector('.ferr[data-err="storageGi"]')?.getAttribute('data-code')).toBe('ParameterRequired');
    expect(el.querySelector('.ferr[data-err="storageGi"]')?.textContent).toBe('Storage is required: set storage.');
  });
  it('refuses nothing on a form that arrives with the values the page proposed, until the person sets one (catalog-02)', async () => {
    vi.useFakeTimers();
    const schema: JsonSchema = { type: 'object', required: ['name', 'type'], properties: { name: { type: 'string' }, type: { type: 'string', enum: ['A', 'CNAME'] } } };
    const check = vi.fn(async () => [{ code: 'ParameterRequired', path: 'values.name', message: 'set name' }]);
    const el = show({ schema, vals: held({ type: 'A' }), check, proposed: true });
    await waitCheck();
    expect(check).toHaveBeenCalled();
    expect(el.querySelector('.ferr')).toBeNull();
    const t = el.querySelector<HTMLSelectElement>('[name="p.type"]')!;
    t.value = 'CNAME'; t.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
    await waitCheck();
    expect(el.querySelector('.ferr[data-err="name"]')?.getAttribute('data-code')).toBe('ParameterRequired');
  });
  it('marks a required field only when it has no default: hostname, not the tunables', () => {
    const schema: JsonSchema = { type: 'object', required: ['size', 'storageGi'], properties: { size: { type: 'string', enum: ['small', 'large'], default: 'small' }, storageGi: { type: 'integer' } } };
    const el = show({ schema, vals: held({}), check: null });
    const lab = (k: string) => el.querySelector(`[name="p.${k}"]`)!.closest('label')!.querySelector('span')!.textContent;
    expect([lab('size'), lab('storageGi')]).toEqual(['Size', 'Storage (GiB) *']);
  });
  it('secretsNeverInCode: a writeOnly field takes no literal and shows none, even one an address carried', () => {
    const el = show({ schema: { type: 'object', properties: { password: { type: 'string', writeOnly: true } } }, vals: held({ password: 'hunter2' }), check: null });
    const c = el.querySelector<HTMLInputElement>('[name="p.password"]')!;
    expect([c.disabled, c.value]).toEqual([true, '']);
    expect(el.textContent).not.toContain('hunter2');
  });

  it('gives every free field a label in words, its unit, one line of help, a real example, what it allows and its default', () => {
    const schema: JsonSchema = { type: 'object', properties: {
      ttl: { type: 'string', format: 'duration', description: 'How long the preview lives' },
      egressCIDRs: { type: 'string' },
      storageGi: { type: 'integer', minimum: 10, maximum: 500, default: 20 },
      host: { type: 'string', pattern: '^[a-z.]+$', examples: ['shop.example.com'], maxLength: 253 },
    } };
    const el = show({ schema, vals: held({ host: 'Bad Host' }), check: null });
    const ph = (k: string) => el.querySelector<HTMLInputElement>(`[name="p.${k}"]`)!.placeholder;
    const help = (k: string) => el.querySelector(`[data-sf-help="${k}"]`)!.textContent;
    expect([ph('ttl'), ph('egressCIDRs'), ph('host')]).toEqual(['e.g. 15m', 'e.g. 10.0.0.0/16', 'e.g. shop.example.com']);
    expect(help('ttl')).toBe('How long the preview lives. Set once, the same in every environment.');
    expect(help('storageGi')).toBe('A number of GiB. Allows 10 to 500; default 20. Set once, the same in every environment.');
    expect(el.querySelector('[data-sf-live]'), 'R15-forms: the form says no verdict of its own: the check judges every value').toBeNull();
  });
  it('says a pattern and a refusal in plain words, in one shared place (C4)', () => {
    expect(ruleOf('^[a-z0-9]([-a-z0-9]*[a-z0-9])?$')).toBe('lowercase letters, numbers and dashes');
    expect(ruleOf('^([0-9*/,-]+ ){4}[0-9*/,-]+$')).toContain('cron');
    expect(ruleOf('^q+$')).toBe('');
    expect(allowsOf({ pattern: '^[a-z0-9]([-a-z0-9]*[a-z0-9])?$', maxLength: 63 })).toBe('at most 63 characters; lowercase letters, numbers and dashes');
    const labels = (k: string) => labelOf(k);
    expect(plainRefusal({ code: 'ParameterOutOfRange', path: 'values.storageGi', message: "values.storageGi is outside this offering's parameters: use a value of type integer, >= 10, <= 500" }, labels)).toBe("Storage is outside this offering's parameters: use a whole number, at least 10, at most 500.");
    expect(plainRefusal({ code: 'ParameterNotBelow', path: 'values.walGi', message: 'values.walGi: walGi (20) is not below storageGi (20). Next: set walGi below storageGi, or raise storageGi' }, labels)).toBe('WAL: WAL (20) is not below storage (20). Next: set WAL below storage, or raise storage.');
    expect(plainRefusal({ code: 'TierNotTunable', path: 'environments[production].values.engine', message: 'environments[production].values.engine is contract-tier' }, labels)).toBe('Engine in production is contract-tier.');
  });
  it('offers no blank choice on a list that has a default, and names the blank one where it stays (C4)', () => {
    const schema: JsonSchema = { type: 'object', required: ['region'], properties: { method: { type: 'string', enum: ['a', 'b'], default: 'b' }, region: { type: 'string', enum: ['eu', 'us'] }, tls: { type: 'boolean' } } };
    const el = show({ schema, vals: held({}), check: null });
    const opts = (k: string) => [...el.querySelector<HTMLSelectElement>(`[name="p.${k}"]`)!.options].map((o) => o.textContent);
    expect([opts('method'), opts('region'), opts('tls')]).toEqual([['a', 'b'], ['Choose one', 'eu', 'us'], ['Not set', 'on', 'off']]);
  });
  it('M6: says a cron schedule in words on the reader clock next to the field (U39)', () => {
    const lt = (h: number, m: number) => { const d = new Date(); d.setUTCHours(h, m, 0, 0); return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`; };
    expect(cronWords('0 2 * * *')).toBe(`Every day at ${lt(2, 0)} ${zoneName()}`);
    expect(cronWords('0 4 1 * *')).toBe(`On day 1 of every month at ${lt(4, 0)} ${zoneName()}`);
    expect(cronWords('30 12 * * 0')).toBe(`Every Sunday at ${lt(12, 30)} ${zoneName()}`);
    expect(cronWords('15 * * * *')).toBe('Every hour at minute 15');
    expect(cronWords('*/10 * * * *')).toBe('Every 10 minutes');
    expect(cronWords('0 */6 * * *')).toBe('Every 6 hours, on the hour');
    expect(cronWords('1,2 3 * 4 *'), 'a schedule it cannot say plainly').toBe('');
    expect(cronWords('nonsense')).toBe('');
    // a time of day names its zone (RC34): on a reader clock in UTC that name is UTC, so no test forbids the word
    const el = show({ schema: { type: 'object', properties: { schedule: { type: 'string', default: '0 2 * * *' } } }, vals: held({}), check: null });
    expect(el.querySelector('[data-sf-cron="schedule"]')!.textContent).toBe(`Every day at ${lt(2, 0)} ${zoneName()}`);
  });

  it('C4: an installation list is a choice; a host states the allowed domains, and the check judges it', async () => {
    const schema: JsonSchema = { type: 'object', required: ['host', 'issuer'], properties: {
      host: { type: 'string', description: 'The host the certificate names.', 'x-pacto-allowed': 'domains', 'x-pacto-domains': ['example.com', 'apps.example.org'] },
      issuer: { type: 'string', enum: ['letsencrypt-prod', 'internal-ca'] } } };
    const vals = held({});
    const el = show({ schema, vals, check: null });
    expect(el.querySelector('select[name="p.issuer"]'), 'the allowed issuers are a list').not.toBeNull();
    expect(el.querySelector('[data-sf-help="host"]')!.textContent).toContain('Allowed domains: example.com and apps.example.org.');
    // cold test 3 M4: a description that already names the allowed domains (the server's) says them once
    const twice = show({ schema: { type: 'object', properties: { host: { ...schema.properties!.host, description: 'The host the certificate names. The installation allows hosts under example.com, apps.example.org.' } } }, vals: held({}), check: null });
    expect(twice.querySelector('[data-sf-help="host"]')!.textContent).not.toContain('Allowed domains:');
    const host = el.querySelector<HTMLInputElement>('input[name="p.host"]')!;
    host.value = 'api.evil.com'; host.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    expect(el.querySelector('[data-sf-live]'), 'R15-forms: the form says no verdict of its own: the check judges every value').toBeNull();
  });

  it('cold test 15 M11: a fold never hides a single field; two or more still fold under More settings', () => {
    const one = show({ schema: { type: 'object', required: ['owner'], properties: { owner: { type: 'string' }, domain: { type: 'string' } } }, vals: held({}), check: null });
    expect(one.querySelector('[data-sf-more]'), 'nothing to fold').toBeNull();
    expect(one.querySelector('input[name="p.domain"]')).not.toBeNull();
    const two = show({ schema: { type: 'object', required: ['owner'], properties: { owner: { type: 'string' }, domain: { type: 'string' }, tier: { type: 'string' } } }, vals: held({}), check: null });
    expect(two.querySelector('[data-sf-more] summary')?.textContent).toContain('More settings');
  });

  it('cold test 15 B1: a refusal says a pattern and a chart key in words, and keeps the raw text behind Code', () => {
    const r = { code: 'HostNotAllowed', path: 'values.host', message: "values.host is outside this offering's parameters: use a value matching ^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)+$. Next: ask the platform team to add it to platform.allowed.domains" };
    const words = plainRefusal(r, labelOf);
    expect(words).not.toMatch(/\^|platform\.allowed/);
    expect(words).toContain('that is a domain name, such as api.example.com');
    expect(words).toContain("the installation's allowed domains");
    expect(rawOf(r, labelOf)).toBe(r.message);
    expect(rawOf({ ...r, message: 'values.host: use a host under apps.example.io' }, labelOf), 'nothing to hide').toBe('');
  });

  it('cold test 15 B1: the host field states its shape in words; whether a host is allowed is the check\'s', () => {
    const schema: JsonSchema = { type: 'object', properties: {
      host: { type: 'string', 'x-pacto-allowed': 'domains', 'x-pacto-domains': ['apps.example.io', 'shop.example.com'], pattern: '^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$' },
      issuer: { type: 'string', enum: ['internal-ca', 'public-ca'], 'x-pacto-allowed': 'issuers' } } };
    const vals = held({ issuer: 'internal-ca', host: 'postgresql' });
    const el = show({ schema, vals, check: null });
    vals.issuer = 'public-ca'; flushSync();
    expect(el.querySelector('[data-sf-live]'), 'R15-forms: the form says no verdict of its own: the check judges every value').toBeNull();
    expect(el.querySelector('[data-sf-help="host"]')!.textContent, 'the shape in words, never the pattern').not.toContain('^[a-z');
  });

  it('finds a unit, a label and an example for any field name', () => {
    expect([unitOf('cpuMillis'), unitOf('retentionDays'), unitOf('plain')]).toEqual(['1000 = one CPU', 'days', '']);
    // plain words for network jargon in parameter names (cold test 3, M24)
    expect([labelOf('egressCIDRs'), labelOf('ingressCidrs'), labelOf('cpuMillis')]).toEqual(['Outbound address ranges', 'Inbound address ranges', 'CPU']);
    expect([labelOf('backup.retentionDays'), labelOf('max_context_tokens')]).toEqual(['Retention', 'Max context tokens']);
    expect([exampleOf('schedule', {}), exampleOf('n', { type: 'integer', minimum: 2 }), exampleOf('n', { type: 'number' }), exampleOf('x', {}), exampleOf('x', { default: 3 })]).toEqual(['0 3 * * *', '2', '1', 'x', '3']);
    expect(allowsOf({ minimum: 1 })).toBe('at least 1');
    expect(allowsOf({ maximum: 9, maxLength: 4 })).toBe('at most 9; at most 4 characters');
    expect(allowsOf({ minLength: 1, maxLength: 4, default: { a: 1 } })).toBe('1 to 4 characters; default {"a":1}');
  });
  // ── cold test 5 (r5 C16, C17, M15, M7) ──
  it('r5 M15: lists choices in the order the description names them, else in the schema order', () => {
    const cls: JsonSchema = { type: 'string', enum: ['large', 'medium', 'small'], description: 'The named size: small runs one instance, medium a primary and one replica, large a primary and two replicas.' };
    expect(choicesOf(cls)).toEqual(['small', 'medium', 'large']);
    // cold test 10 C11: a choice reads the label its schema gives it, else its value in words, never a raw id
    expect(choiceLabel({ enum: ['csiSnapshot'], 'x-pacto-labels': { csiSnapshot: 'Volume snapshots' } } as JsonSchema, 'csiSnapshot')).toBe('Volume snapshots');
    // cold test 11 C16: the labels live in the schema, so a value it gives none reads as itself, never from a table here
    expect(choiceLabel({ enum: ['databaseNative'] }, 'databaseNative')).toBe('databaseNative');
    expect(choicesOf({ type: 'string', enum: ['b', 'a'], description: 'Pick a.' })).toEqual(['b', 'a']);
    const el = show({ schema: { type: 'object', required: ['class'], properties: { class: cls } }, vals: held({}), check: null });
    expect([...el.querySelector<HTMLSelectElement>('[name="p.class"]')!.options].map((o) => o.value)).toEqual(['', 'small', 'medium', 'large']);
  });
  it('r5 M7: a label never shows its raw key, and a choice reads in words', () => {
    const el = show({ schema: { type: 'object', properties: { evictionPolicy: { type: 'string', enum: ['allkeys-lru', 'noeviction'], default: 'allkeys-lru' }, memoryMiB: { type: 'integer' } } }, vals: held({}), check: null });
    expect(el.textContent).not.toContain('evictionPolicy');
    expect(el.textContent).not.toContain('memoryMiB');
    expect([...el.querySelector<HTMLSelectElement>('[name="p.evictionPolicy"]')!.options].map((o) => o.textContent)).toEqual(['least recently used keys first', 'nothing: writes fail when it is full']);
  });
  it('r5 M15: required fields come first and the optional ones without a value of their own fold under More settings', () => {
    const schema: JsonSchema = { type: 'object', required: ['class'], properties: { storageGi: { type: 'integer', default: 10 }, note: { type: 'string' }, class: { type: 'string', enum: ['small'] }, gateway: { type: 'string' } } };
    const el = show({ schema, vals: held({ gateway: 'edge' }), check: null });
    const top = [...el.querySelectorAll(':scope fieldset > .sf-f [name]')].map((x) => x.getAttribute('name'));
    expect(top).toEqual(['p.class', 'p.gateway']);
    const more = el.querySelector<HTMLDetailsElement>('[data-sf-more]')!;
    expect([more.open, [...more.querySelectorAll('[name]')].map((x) => x.getAttribute('name'))]).toEqual([false, ['p.storageGi', 'p.note']]);
    // a form with nothing required folds nothing
    expect(show({ schema: { type: 'object', properties: { a: { type: 'string' } } }, vals: held({}), check: null }).querySelector('[data-sf-more]')).toBeNull();
  });
  it('keeps a field the person empties where it is when the parent builds the schema again (the builder\'s service name)', () => {
    const base = (): JsonSchema => ({ type: 'object', required: ['owner'], properties: { owner: { type: 'string' }, name: { type: 'string' } } });
    const props = $state({ schema: base(), vals: held({ owner: 'payments', name: 'svc' }), check: null });
    const el = show(props);
    const input = el.querySelector<HTMLInputElement>('[name="p.name"]')!;
    input.value = ''; input.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    const before = [input.isConnected, !!el.querySelector('[data-sf-more] [name="p.name"]')];
    props.schema = base(); flushSync();
    expect(before).toEqual([true, false]);
    expect([input.isConnected, el.querySelector('[data-sf-more] [name="p.name"]')]).toEqual([true, null]);
  });
  it('r5 M15: a field\'s refusal clears the moment its value changes, before the next check answers', async () => {
    vi.useFakeTimers();
    const schema: JsonSchema = { type: 'object', required: ['class'], properties: { class: { type: 'string', enum: ['small', 'large'] } } };
    const check = vi.fn(async (v: Record<string, unknown>) => (v.class ? [] : [{ code: 'ParameterRequired', path: 'values.class', message: 'values.class is required: set class' }]));
    const el = show({ schema, vals: held({}), check, eager: true });
    await waitCheck();
    const sel = el.querySelector<HTMLSelectElement>('[name="p.class"]')!;
    expect([sel.getAttribute('aria-invalid'), el.querySelector('.ferr[data-err="class"]')?.getAttribute('data-code')]).toEqual(['true', 'ParameterRequired']);
    sel.value = 'small'; sel.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
    expect([sel.getAttribute('aria-invalid'), el.querySelector('.ferr[data-err="class"]')]).toEqual([null, null]);
  });
  it('r5 C17: a form for something that exists refuses a missing required value as soon as it opens', async () => {
    vi.useFakeTimers();
    const schema: JsonSchema = { type: 'object', required: ['class'], properties: { class: { type: 'string', enum: ['small'] } } };
    const check = vi.fn(async () => [{ code: 'ParameterRequired', path: 'values.class', message: 'values.class is required: set class' }]);
    const el = show({ schema, vals: held({}), check, eager: true });
    await waitCheck();
    expect(el.querySelector('.ferr[data-err="class"]')?.getAttribute('data-code')).toBe('ParameterRequired');
  });
  it('r5 C16: a field naming another block is a choice of the blocks that exist, with a real example, never "a value"', () => {
    const backup: JsonSchema = { type: 'string', pattern: '^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$' };
    expect(exampleOf('backup', backup, 'backup')).toBe('backup');
    expect([exampleOf('extensions', { type: 'object' }), exampleOf('readerAuthRef', { type: 'string' })]).toEqual(['{}', 'reader-auth-ref']);
    const el = show({ schema: { type: 'object', properties: { backup, other: { ...backup, enum: ['nightly'] }, extensions: { type: 'object' } } }, slots: ['backup', 'other'].map((path) => ({ path, kind: 'need' as const, offering: 'backup' })), vals: held({}), check: null });
    expect(el.querySelector('select[name="p.backup"]'), 'none exists yet: still a choice, never free text').not.toBeNull();
    expect([...el.querySelector<HTMLSelectElement>('select[name="p.other"]')!.options].map((o) => o.value)).toEqual(['', 'nightly']);
    expect(el.innerHTML).not.toContain('a value');
  });
  it('r5 C5: the choice the attach target recommends says so', () => {
    const el = show({ schema: { type: 'object', properties: { method: { type: 'string', enum: ['csiSnapshot', 'databaseNative'], default: 'csiSnapshot', 'x-pacto-recommended': 'databaseNative', 'x-pacto-labels': { csiSnapshot: 'Volume snapshots', databaseNative: "The database's own backups" } } } }, vals: held({}), check: null });
    expect([...el.querySelector<HTMLSelectElement>('[name="p.method"]')!.options].map((o) => o.textContent)).toEqual(['Volume snapshots', "The database's own backups (recommended)"]);
  });
});

// Every field of every starter-catalog interface and offering renders with one line of help in plain words and a
// placeholder with an example (#452 Lane M item 10, cold test C4): no raw pattern, no sentence said twice, no field that
// only repeats its own label.
describe('the starter catalog in the schema form', () => {
  const files = {
    ...import.meta.glob('../../../../../../catalog/starter/interfaces/*/configuration/provisioning.schema.json', { eager: true, import: 'default' }),
    ...import.meta.glob('../../../../../../catalog/starter/offerings/*/configuration/provisioning.schema.json', { eager: true, import: 'default' }),
  } as Record<string, JsonSchema>;
  it('reads every starter interface and offering', () => expect(Object.keys(files).length).toBeGreaterThan(25));
  for (const [path, schema] of Object.entries(files)) {
    it(`gives every field of ${path.split('/').slice(-4, -2).join(' ')} help in plain words and an example`, () => {
      const el = show({ schema, vals: held({}), check: null });
      const free = [...el.querySelectorAll<HTMLInputElement>('input[type=text], input[type=number]')].filter((i) => !i.disabled);
      for (const i of free) expect(i.placeholder, `${i.name} has an example`).not.toBe('');
      for (const l of leaves(schema)) {
        if (l.s.writeOnly) continue;
        const help = el.querySelector(`[data-sf-help="${l.k}"]`)?.textContent?.trim() ?? '';
        expect(help, `${l.k} has help`).toBeTruthy();
        expect(help, `${l.k} help says more than its label`).not.toMatch(new RegExp(`^${labelOf(l.k)}(, in [^.]+)?\\.( Set once[^.]*\\.)?$`));
        expect(help, `${l.k} help shows no raw pattern`).not.toMatch(/\^|\$|\[[a-z0-9]|\{\d/i);
        const said = help.split(/(?<=\.)\s+/).map((x) => x.toLowerCase().replace(/[.,]/g, '').trim()).filter(Boolean);
        expect(new Set(said).size, `${l.k} help says each sentence once: ${help}`).toBe(said.length);
        expect((help.match(/set once/gi) ?? []).length, `${l.k} says set once at most once: ${help}`).toBeLessThan(2);
      }
    });
  }
  it('cold test 13 C13: a reference field offers "Add a <kind>" in its own list, which adds one instead of setting a value', () => {
    const schema: JsonSchema = { type: 'object', properties: { backupBucket: { type: 'string' } } };
    const slots = [{ path: 'backupBucket', kind: 'need' as const, offering: 'bucket' }];
    const added: string[] = [];
    const vals = held({});
    const el = show({ schema, slots, vals, check: null, unchecked: '', addable: (d: string) => d === 'bucket', adddep: (k: string, d: string) => added.push(`${k}:${d}`) });
    const sel = el.querySelector<HTMLSelectElement>('select[name="p.backupBucket"]')!;
    const add = sel.querySelector<HTMLOptionElement>('[data-sf-adddep=bucket]')!;
    expect(add.textContent).toBe('Add a bucket…');
    sel.value = add.value; sel.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
    expect(added).toEqual(['backupBucket:bucket']);
    expect(vals.backupBucket ?? '', 'the option is no value').toBe('');
    expect(sel.value, 'the list goes back to what it held').toBe('');
    // a kind that cannot be added here offers no such option
    const none = show({ schema, slots, vals: held({}), check: null, unchecked: '', addable: () => false, adddep: () => {} });
    expect(none.querySelector('[data-sf-adddep]')).toBeNull();
  });
});

// vite's import.meta.glob, typed for this file only
declare global { interface ImportMeta { glob: (pattern: string, o: { eager: true; import: 'default'; query?: string }) => Record<string, unknown> } }

describe('flow audit B6: a field reads its schema title, never its raw key', () => {
  it('labels a field by its title, else its key in words', () => {
    const schema = { type: 'object', properties: { minScore: { type: 'integer', title: 'Lowest score' }, backupBucket: { type: 'string' } } } as JsonSchema;
    const el = show({ schema, vals: held({}), check: null });
    const labels = [...el.querySelectorAll('label.fld > span')].map((s) => s.textContent);
    expect(labels).toContain('Lowest score');
    expect(labels).toContain('Backup bucket');
    expect(el.textContent).not.toMatch(/minScore|backupBucket/);
  });
});

describe('cold test 14 C6: one glossary phrase for backups', () => {
  it('the backup bucket field says the glossary, never "keeps no backup"', async () => {
    const { helpOf } = await import('./SchemaForm.svelte');
    const { BACKUP_GLOSSARY } = await import('./vocab.ts');
    const s = { type: 'string', description: 'The name of another configuration that provisions a bucket. Without it the database keeps no backup.' } as JsonSchema;
    const h = helpOf({ k: 'backupBucket', s, required: false } as never, '', []);
    expect(h).toContain(BACKUP_GLOSSARY);
    expect(h).not.toContain('keeps no backup');
    // cold test 15 C6: picked from a list of blocks, so no rule about typing it
    const dep = { type: 'string', pattern: '^[a-z0-9-]{1,63}$' } as JsonSchema;
    expect(helpOf({ k: 'backupBucket', s: dep, required: false, slot: { path: 'backupBucket', kind: 'need', offering: 'bucket' } }, '', [])).not.toMatch(/Allows|characters/);
    expect(helpOf({ k: 'backupRetentionDays', s: { type: 'integer', description: 'How many days of backups and write-ahead log are kept' }, required: false } as never, '', [])).not.toContain('write-ahead');
  });
});

describe('cold test 14 M11: a schedule says its example once', () => {
  it('a cron field whose description gives an example adds no second one', async () => {
    const { helpOf } = await import('./SchemaForm.svelte');
    const s = { type: 'string', description: 'When a backup runs, as a five-field cron expression in UTC: 0 2 * * * runs every day at 02:00 UTC.', pattern: '^([0-9*/,-]+ ){4}[0-9*/,-]+$' } as JsonSchema;
    const h = helpOf({ k: 'schedule', s, required: false } as never, '', []);
    expect(h.match(/\* \* \*/g)?.length, 'one example').toBe(1);
  });
});

// R12-09 (RC05), the property over every field kind SchemaForm draws: what a person types lands in the values object the
// caller handed in, under the same key the caller's own check reads (the leaf key), as it is typed (input) and once it is
// committed (change, onset), so a caller's Continue never reads a copy the form never wrote (ad.region vs region)
describe('R12-09: the form writes the caller\'s object under the key it checks', () => {
  it('every text, number and choice field, typed live and committed', () => {
    const schema: JsonSchema = { type: 'object', required: ['region', 'subnetGroup', 'size', 'tier'], properties: {
      region: { type: 'string', pattern: '^[a-z]{2}(-[a-z]+)+-[0-9]$' }, subnetGroup: { type: 'string' }, size: { type: 'integer', minimum: 1, maximum: 9 }, tier: { type: 'string', enum: ['small', 'large'] } } };
    const vals = held({});
    const sets: string[] = [];
    const el = show({ schema, vals, check: null, name: (k: string) => 'ad.' + k, onset: (k: string) => sets.push(k) });
    const typed: Record<string, string> = { region: 'eu-west-1', subnetGroup: 'db-subnets', size: '3' };
    for (const [k, v] of Object.entries(typed)) {
      const i = el.querySelector<HTMLInputElement>(`[name="ad.${k}"]`)!;
      i.value = v; i.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
      expect(vals[k], `${k} as typed`).toBe(v);
      i.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
    }
    const s = el.querySelector<HTMLSelectElement>('[name="ad.tier"]')!;
    s.value = 'large'; s.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
    expect(vals.tier).toBe('large');
    expect(sets).toEqual(['region', 'subnetGroup', 'size', 'tier']);
    for (const i of el.querySelectorAll<HTMLInputElement>('input[type=text]')) expect(i.placeholder, i.name).toMatch(/^(e\.g\. |$)/);
  });
});
