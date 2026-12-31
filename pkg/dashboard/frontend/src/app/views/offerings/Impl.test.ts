// Interfaces and adapters (#600 M15a, CI11): an offering's bindings per environment with their conformance and each
// consumer's portability, the binding edit planned and published through the offering edit paths, an adapter's old
// address and the impact panel's rebinds and portability lines.
import { it, expect, afterEach, vi } from 'vitest';
import { resetPending } from '../../data/write.ts';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../../Frame.svelte';
import Impl from './Impl.svelte';
import ImplEdit from '../arrives/ImplEdit.svelte';
import ViewChooser from './ViewChooser.svelte';
import PortLines from '../changes/PortLines.svelte';
import { ui } from '../../ui.svelte.ts';
import { api } from '../../../lib/api.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; vi.restoreAllMocks(); resetPending(); });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const at = (C: never, props: Record<string, unknown>) => { const t = document.createElement('div'); document.body.append(t); apps.push(mount(C, { target: t, props })); flushSync(); return t; };
const bnd = (adapter: string, environment: string, state: string, reason = '') => ({ adapter, environment, at: `adapters.${environment}.ref`, ref: `oci://r/${adapter}@sha256:a`, conformance: { state, reason } });
const impl = {
  interface: { ref: 'oci://r/postgresql:1.0.0', name: 'postgresql', read: true, version: '1.0.0' },
  adapters: [{ adapter: 'cloudnativepg', at: 'adapter', ref: 'oci://r/cnpg@sha256:a', conformance: { state: 'conformant' } }, bnd('aws-rds', 'prod', 'unknown', 'no proof read')],
  resources: { total: 0, items: [] },
  portability: { portable: 1, nonPortable: 1, items: [
    { consumer: { key: 'orders', label: 'orders' }, configuration: 'db', via: 'interface', portable: true },
    { consumer: { key: 'billing', label: 'billing' }, configuration: 'db', via: 'offering', portable: false, adapters: ['cloudnativepg'], reasons: [{ code: 'EXTENSION_NOT_PORTABLE', field: 'instances', message: 'sets an extension' }] },
  ] },
};

it('How it is built: one node per adapter with where it serves and what it writes, never an unjudged one as conformant, and each consumer\'s portability (M16 phase 10)', () => {
  const t = at(Impl as never, { impl: { ...impl, adapters: [{ ...impl.adapters[0], target: 'postgresql.cnpg.io/v1/Cluster' }, impl.adapters[1]] }, name: 'postgresql' });
  const rows = [...t.querySelectorAll('[data-impl-adapters] li')].map((l) => l.textContent!.replace(/\s+/g, ' ').trim());
  expect(rows[0]).toContain('postgresql 1.0.0What teams ask for');
  expect(rows[0]).toContain('cloudnativepgDefault, every environment except prod');
  // cold test 14 M23: the kind by its name, its API group in the title; no separator left dangling after the proof word
  expect(rows[0]).toContain('ClusterWrites');
  expect(rows[0]).not.toContain('postgresql.cnpg.io/v1/Cluster');
  expect(t.querySelector('[data-impl-adapters] li dd[title]')!.getAttribute('title')).toBe('postgresql.cnpg.io/v1/Cluster');
  expect(rows.every((r) => !/·\s*$/.test(r))).toBe(true);
  expect(rows[1]).toContain('aws-rdsOverride for prod');
  expect(t.querySelector('[data-impl-adapters] li:nth-child(2) .stn:nth-child(3)')!.className, 'an unjudged adapter is never conformant').toContain('st-unknown');
  expect(rows[1]).toContain('no proof read');
  expect(t.querySelector('#impl-h')!.textContent, 'the heading names the section and counts nothing (text diet)').toBe('How it is built');
  const cs = [...t.querySelectorAll('[data-portability] li')].map((l) => l.textContent!.replace(/\s+/g, ' ').trim());
  expect(cs[0]).toContain('portable');
  expect(cs[1]).toContain('tied to cloudnativepg');
  expect(t.querySelector('[data-portability] li:nth-child(2) .stw')!.getAttribute('title')).toContain('EXTENSION_NOT_PORTABLE');
  // the Offerings page draws it read only: no editor (#600 M16 phase 13b-2)
  expect(t.querySelectorAll('button:not(.cpb), [data-canon], [data-bind-edit]')).toHaveLength(0);
});

it('plans the binding of one environment with its edit path and publishes the reviewed plan', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering', declarations: 'x', files: { 'producers.yaml': 'adapters:\n  prod: {}\n' }, intentDigest: 'sha256:b', refusals: [] } as never);
  const pub = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/postgresql:17.2.0@sha256:c', draft: false } as never);
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ name: 'postgresql', ref: 'r/postgresql:17.2.0@sha256:c' }] } as never); // the list reads it back
  const real = api.fleetEntityDetail;
  vi.spyOn(api, 'fleetEntityDetail').mockImplementation(((k: string, n: string) => (k === 'offering' && n === 'postgresql' ? Promise.resolve({ entity: { kind: 'offering' } }) : real(k as never, n))) as never); // and the catalog's page
  at(Frame as never, { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } });
  const t = at(ImplEdit as never, { impl, name: 'postgresql' });
  t.querySelector<HTMLButtonElement>('[data-bind-edit="prod"]')!.click(); await settle();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`)!;
  const ref = q<HTMLInputElement>('[data-bind-ref="prod"]');
  expect(ref.value).toBe('oci://r/aws-rds@sha256:a');
  ref.value = 'oci://r/cnpg@sha256:a'; ref.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  q<HTMLButtonElement>('[data-cf-review]').click(); await settle();
  expect(plan).toHaveBeenCalledWith({ kind: 'offering', name: 'postgresql', edit: { 'adapters.prod.ref': 'oci://r/cnpg@sha256:a' } });
  expect(document.querySelector('[role=dialog] pre')!.textContent).toContain('prod');
  q<HTMLButtonElement>('[data-cf-publish]').click(); await settle();
  await vi.waitFor(() => expect(pub).toHaveBeenCalled());
  expect(pub).toHaveBeenCalledWith({ kind: 'offering', name: 'postgresql', edit: { 'adapters.prod.ref': 'oci://r/cnpg@sha256:a' }, intentDigest: 'sha256:b' });
  // the one write path (data/write.ts) reads the publish back before the page says it
  await vi.waitFor(() => expect(document.querySelector('[role=dialog] [role=status]:not([data-bind-schema])')?.textContent).toContain('Published postgresql 17.2.0.'), 4000);
});

it('answers an adapter\'s old address with the offerings that bind it, and an unknown one as not found (#600 M16 phase 9)', () => {
  const canon = { kind: 'adapter', n: 'postgresql-cloudnativepg', key: 'k', v: '1.0.0', cat: 'database', fam: 'relational', summary: '', owner: '', asOf: '', partial: false, unread: [],
    facts: { interface: 'postgresql', adapter: 'cloudnativepg', offerings: ['postgresql'] }, bindings: [] };
  const t = at(ViewChooser as never, { canon, name: 'cloudnativepg', kind: 'adapter' });
  expect(t.querySelector('h1')?.textContent).toBe('postgresql-cloudnativepg');
  expect([...t.querySelectorAll('[data-choose="adapter"] a')].map((a) => a.getAttribute('href'))).toEqual(['#/build/offer/postgresql/adapter']);
  expect(t.querySelectorAll('button')).toHaveLength(0);
  const none = at(ViewChooser as never, { canon: { ...canon, facts: { offerings: [] } }, name: 'x', kind: 'interface' });
  expect(none.querySelector('[data-choose-none] a')?.getAttribute('href')).toBe('#/build/catalog?open=adapters');
  const nf = at(ViewChooser as never, { canon: null, name: 'nope', kind: 'interface' });
  expect(nf.querySelector('h1')?.textContent).toBe('Interface not found');
  // the one not-found page's ways out (W30): Search for it and the way back, nothing else
  expect([...nf.querySelectorAll('button')].map((b) => b.textContent)).toEqual(['Search for it']);
});

it('opens the one offering that implements an interface, never a page with one link on it (cold test minor 3)', () => {
  location.hash = '#/interfaces/backup';
  const canon = { kind: 'interface', n: 'backup', key: 'k', v: '1.0.0', cat: 'storage', fam: 'backup', summary: '', owner: '', asOf: '', partial: false, unread: [], facts: { offerings: ['backup'] }, bindings: [] };
  at(ViewChooser as never, { canon, name: 'backup', kind: 'interface' });
  expect(location.hash).toBe('#/offerings/backup');
});

it('lists the rebinds over live resources and the consumer lines of a change', () => {
  const t = at(PortLines as never, { p: { offering: 'postgresql', rebinds: [{ at: 'adapters.prod.ref', from: 'aws-rds', to: 'cloudnativepg', live: [{}] }], lines: [{ code: 'EXTENSION_NOT_APPLIED', consumer: 'billing', configuration: 'db', message: 'instances is not applied', breaking: false }] } });
  expect(t.querySelector('details')!.open).toBe(true);
  expect(t.querySelector('[data-rebinds] li')!.textContent).toContain('live resources keep the old adapter');
  expect(t.querySelector('[data-port-lines] li')!.textContent).toContain('warning');
  expect(t.querySelector('[data-port-lines] li')!.getAttribute('data-code'), 'the code stays for tools, never as text (flow audit B6)').toBe('EXTENSION_NOT_APPLIED');
});

it('opens the one binding editor from a binding row elsewhere, with the interface\'s adapters to pick from (#600 M15l D6)', async () => {
  vi.spyOn(api, 'versionOrder').mockResolvedValue({ versions: ['2.0.0'] }); // the served order the choices read (R15-fields)
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ kind: 'interface', key: 'postgresql', label: 'postgresql', canonical: { adapters: ['acme/aws-rds'], offerings: [] } }] } as never);
  vi.spyOn(api, 'fleetEntityDetail').mockRejectedValue(new Error('unread'));
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ kind: 'adapter', name: 'aws-rds', ref: 'oci://r/aws-rds:2.0.0@sha256:z' }] } as never);
  at(Frame as never, { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } });
  at(ImplEdit as never, { impl, name: 'postgresql', bind: 'prod' }); await settle();
  // cold test 14 C16: the dialog names the row's own scope, through the one scope formatter
  expect(ui.dialog).toMatchObject({ kind: 'custom', label: 'Change the adapter of postgresql: Override for prod' });
  await vi.waitFor(() => expect([...document.querySelectorAll('[role=dialog] [data-bind-pick] option')].map((o) => o.textContent)).toEqual(['The default adapter, cloudnativepg', 'aws-rds 2.0.0 · not proven yet']));
});

// The conformance table's form column for the offering author's rows (pkg/block/testdata/conformance.yaml, #600 M15r):
// the offering's binding edit plans the offering through the kernel and shows the refusal it answers with its code.
for (const code of ['ParameterNotDeclared', 'ParameterOutOfRange', 'TierNotTunable', 'ParameterPrivileged', 'ProducerResourceNotAllowed', 'OfferingWithoutProducer', 'BindingNeedsPerson', 'ExtensionOwnerMismatch']) {
  it(`shows the offering plan's ${code} refusal in the binding edit`, async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering', declarations: '', refusals: [{ code, path: 'adapters.prod', message: `refused ${code}` }] } as never);
    at(Frame as never, { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } });
    const t = at(ImplEdit as never, { impl, name: 'postgresql' });
    t.querySelector<HTMLButtonElement>('[data-bind-edit="prod"]')!.click(); await settle();
    const ref = document.querySelector<HTMLInputElement>('[role=dialog] [data-bind-ref="prod"]')!;
    ref.value = 'oci://r/cnpg@sha256:a'; ref.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-review]')!.click(); await settle();
    // the one refusal renderer (flow audit B6, builder round 10 C22): the code stays in data-code, the person reads words
    const r = document.querySelector('[role=dialog] [data-tri="Problem"][data-code]')!;
    expect(r.getAttribute('data-code')).toBe(code);
    expect(r.textContent).not.toContain(code);
    expect(document.querySelector('[role=dialog] .callout.err b.mono')).toBeNull();
    expect(document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-publish]')!.disabled, 'a refused plan never publishes').toBe(true);
  });
}

// flow audit B6: an adapter's camelCase name reads in words; a lowercase name stays as it is
it('names a camelCase adapter in words and keeps a plain name', () => {
  const t = at(Impl as never, { impl: { ...impl, adapters: [{ ...impl.adapters[0], adapter: 'awsRds' }, impl.adapters[1]] }, name: 'postgresql' });
  const names = [...t.querySelectorAll('[data-impl-adapters] li')].map((l) => l.querySelectorAll('.stn b')[1]?.textContent);
  expect(names).toEqual(['AWS RDS', 'aws-rds']);
});

// builder round 10 B6: the dialog is drawn from the picked adapter's input schema, its platform fields all at once with a
// list as a list editor, starting from the binding's own values; the plan's removals are listed in words, and the default
// adapter is a plan that drops the override
it('draws the picked adapter\'s platform fields, sends them at the binding paths and lists what the plan removes', async () => {
  const rds = { ...bnd('aws-rds', 'prod', 'conformant'), values: { region: 'eu-west-1', securityGroups: ['sg-0a1b2c3d'], zone: 'a' } };
  vi.spyOn(api, 'blockGet').mockResolvedValue({ kind: 'adapter', name: 'aws-rds', ref: 'x', inputSchema: { type: 'object', properties: {
    region: { type: 'string', 'x-pacto-owner': 'platform' }, instanceClass: { type: 'string' },
    securityGroups: { type: 'array', minItems: 1, maxItems: 5, items: { type: 'string' }, 'x-pacto-owner': 'platform' } } } } as never);
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering', declarations: '', intentDigest: 'sha256:b', refusals: [], files: {},
    notes: [{ code: 'ParameterNotDeclared', path: 'adapters.prod.values.subnetGroup', message: 'subnetGroup will be removed: no adapter bound there takes it' }] } as never);
  at(Frame as never, { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } });
  const t = at(ImplEdit as never, { impl: { ...impl, adapters: [impl.adapters[0], rds] }, name: 'postgresql' });
  t.querySelector<HTMLButtonElement>('[data-bind-edit="prod"]')!.click(); await settle(); await settle();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`);
  // every required platform field at once, the consumer-owned one left out, the values the binding holds filled in
  expect(q<HTMLInputElement>('[name="b.region"]')!.value).toBe('eu-west-1');
  expect(q('[name="b.instanceClass"]')).toBeNull();
  // a binding's value is set for the environment it binds, never 'the same in every environment'
  expect(q('[data-sf-help="region"]')!.textContent).not.toContain('every environment');
  expect([...document.querySelectorAll<HTMLInputElement>('[role=dialog] [data-sf-item="securityGroups"]')].map((i) => i.value)).toEqual(['sg-0a1b2c3d']);
  q<HTMLButtonElement>('[data-sf-add="securityGroups"]')!.click(); flushSync();
  const second = document.querySelectorAll<HTMLInputElement>('[role=dialog] [data-sf-item="securityGroups"]')[1];
  second.value = 'sg-4567abcd'; second.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
  expect(plan).toHaveBeenLastCalledWith({ kind: 'offering', name: 'postgresql', edit: { 'adapters.prod.ref': rds.ref, 'adapters.prod.values.region': 'eu-west-1', 'adapters.prod.values.securityGroups': ['sg-0a1b2c3d', 'sg-4567abcd'] } });
  expect(q('[data-removed-path="adapters.prod.values.subnetGroup"]')!.textContent).toContain('Subnet group in prod will be removed');
  // The default adapter drops the override: no values are sent, the plan removes what only aws-rds took
  const pick = q<HTMLSelectElement>('[data-bind-pick="prod"]')!;
  pick.value = ''; pick.dispatchEvent(new Event('change', { bubbles: true })); await settle();
  expect(q('[data-bind-default]')!.textContent).toContain('prod drops its own adapter');
  q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
  expect(plan).toHaveBeenLastCalledWith({ kind: 'offering', name: 'postgresql', edit: { 'adapters.prod.ref': null } });
});

// cold test 15 C14: the adapter choice says what it moves, counted, in the environments it applies in
it('counts the services an adapter change moves', async () => {
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ kind: 'interface', key: 'postgresql', label: 'postgresql', canonical: { adapters: ['acme/aws-rds'], offerings: [] } }] } as never);
  vi.spyOn(api, 'fleetEntityDetail').mockRejectedValue(new Error('unread'));
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ kind: 'adapter', name: 'aws-rds', ref: 'oci://r/aws-rds:2.0.0@sha256:z' }] } as never);
  vi.spyOn(api, 'blockGet').mockResolvedValue({ kind: 'adapter', name: 'aws-rds', ref: 'x', inputSchema: { type: 'object', properties: {} } } as never);
  at(Frame as never, { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } });
  at(ImplEdit as never, { impl, name: 'postgresql', bind: 'prod', users: 64, envs: ['test', 'prod'] }); await settle();
  await vi.waitFor(() => expect(document.querySelectorAll('[role=dialog] [data-bind-pick] option').length).toBe(2));
  const pick = document.querySelector<HTMLSelectElement>('[role=dialog] [data-bind-pick]')!;
  pick.value = 'oci://r/aws-rds:2.0.0@sha256:z'; pick.dispatchEvent(new Event('change', { bubbles: true })); await settle();
  // cold test 17 C16: a count over every environment never sits beside a narrower scope
  expect(document.querySelector('[role=dialog] [data-bind-moves]')!.textContent).toBe('64 services use it; those that run in prod move, and the plan lists each.');
  const { movesSaid } = await import('../../data/api/offerings.ts');
  expect(movesSaid(1, ['test', 'prod'])).toBe('1 service moves, in test and prod.');
  expect(movesSaid(0, [])).toBe('No service uses it yet, so nothing moves now.');
  expect(movesSaid(68, ['dev', 'staging'], ['dev', 'staging', 'test', 'prod'])).toBe('68 services use it; those that run in dev and staging move, and the plan lists each.');
  expect(movesSaid(68, ['test', 'prod'], ['test', 'prod'])).toBe('68 services move, in test and prod.');
});

// cold test 18 R18-10 (RC05): Plan stays off while a required field of the picked adapter is empty and says which (required())
it('keeps Plan off and names the empty required fields of the picked adapter', async () => {
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ kind: 'interface', key: 'postgresql', label: 'postgresql', canonical: { adapters: ['acme/aws-rds'], offerings: [] } }] } as never);
  vi.spyOn(api, 'fleetEntityDetail').mockRejectedValue(new Error('unread'));
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ kind: 'adapter', name: 'aws-rds', ref: 'oci://r/aws-rds:2.0.0@sha256:z' }] } as never);
  vi.spyOn(api, 'blockGet').mockResolvedValue({ kind: 'adapter', name: 'aws-rds', ref: 'x', inputSchema: { type: 'object', required: ['region', 'subnetGroup'], properties: { region: { type: 'string', 'x-pacto-owner': 'platform' }, subnetGroup: { type: 'string', 'x-pacto-owner': 'platform' } } } } as never);
  at(Frame as never, { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } });
  at(ImplEdit as never, { impl, name: 'postgresql', bind: 'prod', users: 64, envs: ['test', 'prod'] }); await settle();
  await vi.waitFor(() => expect(document.querySelectorAll('[role=dialog] [data-bind-pick] option').length).toBe(2));
  const pick = document.querySelector<HTMLSelectElement>('[role=dialog] [data-bind-pick]')!;
  pick.value = 'oci://r/aws-rds:2.0.0@sha256:z'; pick.dispatchEvent(new Event('change', { bubbles: true })); await settle();
  await vi.waitFor(() => expect(document.querySelector('[role=dialog] [data-act-why]')?.textContent).toBe('Give region.'));
  expect(document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-review]')!.disabled).toBe(true);
});

// cold test 12 C22, 13 C24: the plan's checks read one line each, with the field and the next step, never one paragraph
it('lists each check the plan could not pass alone on its own line, with its field path and next step', async () => {
  vi.spyOn(api, 'blockGet').mockResolvedValue({ kind: 'adapter', name: 'aws-rds', ref: 'x', inputSchema: { type: 'object', properties: {} } } as never);
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering', declarations: '', intentDigest: 'sha256:b', refusals: [], files: {},
    checks: [{ code: 'AdapterNotConformant', path: 'adapters.prod.ref', message: 'Pacto could not prove aws-rds conforms', next: 'pacto adapter prove aws-rds' }, { code: 'SensitiveEdit', message: 'only a person changes how an offering is built' }, { code: 'CertificateUnattached', message: 'CERTIFICATE_UNATTACHED raw', next: 'attach it', person: 'A person checks that the certificate is attached to a gateway' }],
    notes: [{ code: 'ParameterNotDeclared', path: 'adapters.prod.values.subnetGroup', message: 'm' }] } as never);
  at(Frame as never, { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } });
  const t = at(ImplEdit as never, { impl, name: 'postgresql' });
  t.querySelector<HTMLButtonElement>('[data-bind-edit="prod"]')!.click(); await settle(); await settle();
  // cold test 16 C17 and 17 C18: the dialog opens on what prod binds now, so Plan is off until a value differs
  const plan = document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-review]')!;
  expect(plan.disabled).toBe(true);
  // nothing differs from what it binds now: no sentence, so the review says there is nothing to change (H3: no words of
  // the form's own beside the presence rule); the picked line says what it binds
  expect(document.querySelector('[role=dialog] [data-act-why]')!.textContent).toBe('Add or change something first.');
  const pick = document.querySelector<HTMLSelectElement>('[role=dialog] [data-bind-pick]')!;
  pick.value = ''; pick.dispatchEvent(new Event('change', { bubbles: true })); await settle();
  expect(plan.disabled).toBe(false);
  plan.click(); await settle();
  const rows = [...document.querySelectorAll('[role=dialog] [data-plan-check]')];
  expect(rows.map((r) => r.getAttribute('data-plan-check'))).toEqual(['AdapterNotConformant', 'SensitiveEdit', 'CertificateUnattached']);
  // cold test 15 C13: the line names the field in words; its raw path and a CLI next step stay behind Code
  expect(rows[0].querySelector('.s')!.textContent).toBe('Adapter in prod');
  expect(document.querySelector('[role=dialog] [data-check-code="AdapterNotConformant"]')!.textContent).toBe('adapters.prod.ref · pacto adapter prove aws-rds');
  expect(rows[1].querySelector('.t1')!.textContent).toBe('only a person changes how an offering is built.');
  // R18-11: a check with the server's person sentence reads that sentence, and no second Next beside it
  expect(rows[2].querySelector('.t1')!.textContent).toBe('A person checks that the certificate is attached to a gateway.');
  expect(rows[2].querySelector('.s')!.textContent).toBe('');
  expect(document.querySelector('[role=dialog] [data-plan-checks] + [role=status]')!.textContent).toMatch(/^Pacto could not pass these checks alone: a person decides them\./);
});

// builder round 10 B7: Allowed cloud accounts beside Change adapter, a list editor planned at allowedAccounts
it('plans the cloud accounts the offering\'s claims may reach, beside Change adapter', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering', declarations: '', refusals: [{ code: 'ParameterOutOfRange', path: 'allowedAccounts[0]', message: '"x" is no cloud account' }] } as never);
  at(Frame as never, { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } });
  const t = at(ImplEdit as never, { impl: { ...impl, allowedAccounts: ['123456789012'] }, name: 'postgresql', lv: 5 });
  expect(t.querySelector('[data-accounts]')!.textContent).toContain('Producer and scope: cloud accounts its claims may reach: 123456789012.');
  t.querySelector<HTMLButtonElement>('[data-accounts-edit]')!.click(); await settle();
  const items = () => [...document.querySelectorAll<HTMLInputElement>('[role=dialog] [data-sf-item="allowedAccounts"]')];
  expect(items().map((i) => i.value)).toEqual(['123456789012']);
  document.querySelector<HTMLButtonElement>('[role=dialog] [data-sf-add="allowedAccounts"]')!.click(); flushSync();
  items()[1].value = 'x'; items()[1].dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
  document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-review]')!.click(); await settle();
  expect(plan).toHaveBeenCalledWith({ kind: 'offering', name: 'postgresql', edit: { allowedAccounts: ['123456789012', 'x'] } });
  // the refusal shows at the list, in words, never as a raw path
  // the form shows it through its field check, CHECK_MS after the plan answers (fake timers: no other test's timer runs)
  vi.advanceTimersByTime(260); await settle();
  vi.useRealTimers();
  expect(document.querySelector('[role=dialog] [data-err="allowedAccounts"]')!.textContent).toBe('"x" is no cloud account.');
});

// builder round 10 C23: one ownership rule; who may not change the offering sees every editor disabled with the reason
it('turns every How it is built editor into a proposal, its action named, with the reason when the person may not change the offering (cold test 11 B5, 12 C23)', async () => {
  const { session } = await import('../../../lib/session.svelte.ts');
  const was = session.data;
  session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never;
  // cold test 14 B1: a proposal plans as its ask stores it, on top of the person's open draft
  const plan = vi.spyOn(api, 'blockDraftAskPlan').mockResolvedValue({ intentDigest: 'sha256:p', refusals: [] } as never);
  const ask = vi.spyOn(api, 'blockDraftAsk').mockResolvedValue({} as never);
  vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [] } as never);
  const pub = vi.spyOn(api, 'blockPublish');
  // a route change an earlier test queued lands before the dialog opens, never while the review waits (it closes dialogs)
  await new Promise((r) => setTimeout(r, 0));
  try {
    at(Frame as never, { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } });
    // the adapter screen (level 4) and the producer and scope screen (level 5), each with its own editors
    const t4 = at(ImplEdit as never, { impl, name: 'postgresql', owner: 'infra-data' });
    const t = at(ImplEdit as never, { impl, name: 'postgresql', owner: 'infra-data', lv: 5 });
    const bs = [...t4.querySelectorAll<HTMLButtonElement>('[data-bind-edit]'), ...t.querySelectorAll<HTMLButtonElement>('[data-accounts-edit]')];
    expect(bs.length).toBeGreaterThan(1);
    expect(bs.every((b) => !b.disabled && /^Change (the default adapter|the override for|allowed cloud accounts)/.test(b.textContent ?? '') && b.dataset.propose === '1')).toBe(true);
    expect(t.querySelector('[data-propose-why]')!.textContent).toBe('Only team infra-data changes how this offering is built: your change goes to them as a draft they review.');
    expect(t.querySelector('[data-blocked]')).toBeNull();
    // the same form, sent to the owning team as a draft, never published
    t.querySelector<HTMLButtonElement>('[data-accounts-edit]')!.click(); flushSync();
    const dlg = document.querySelector('[role=dialog]')!;
    dlg.querySelector<HTMLButtonElement>('[data-cf-review]')!.click();
    await vi.waitFor(() => expect(plan).toHaveBeenCalled()); await settle();
    const send = dlg.querySelector<HTMLButtonElement>('[data-cf-publish]')!;
    expect(send.textContent).toMatch(/^Send to team infra-data for review/);
    send.click();
    await vi.waitFor(() => expect(ask).toHaveBeenCalledWith(expect.objectContaining({ kind: 'offering', name: 'postgresql' })));
    expect(pub).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(dlg.querySelector('[data-cf-result="Proposed"]')).not.toBeNull()); flushSync();
    expect(dlg.querySelector('[data-cf-result]')!.textContent).toContain("Proposed. It waits in team infra-data's Review.");
    // cold test 18 R18-21: sentences never run together (a full stop followed at once by the next sentence), in any block
    for (const b of dlg.querySelectorAll('p, li, h2, h3')) expect(b.textContent!.replace(/\b(?:e\.g|i\.e)\./g, '')).not.toMatch(/[a-z)]\.[A-Z0-9]/);
    // cold test 14 M21: once sent, the dialog is no longer editable and links to the draft
    expect(dlg.querySelectorAll('input, select, [data-cf-review], [data-cf-publish]')).toHaveLength(0);
    expect(dlg.querySelector('[data-cf-review-link]')!.getAttribute('href')).toBe('#/build/offer/postgresql');
  } finally { session.data = was; vi.restoreAllMocks(); }
});

// cold test 14 B1: planning a second change on an open draft shows the whole draft, field by field, against the published
// revision (the first change included), and names the open draft by its title, never its id
it('previews a second proposal with the first change of the open draft, field by field', async () => {
  const { session } = await import('../../../lib/session.svelte.ts');
  const was = session.data;
  session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never;
  // the server's one field diff (plan.changes), the same the draft's card and its review read
  vi.spyOn(api, 'blockDraftAskPlan').mockResolvedValue({ kind: 'offering', name: 'postgresql', intentDigest: 'sha256:p', refusals: [], declarations: 'version: 1.0.0\n', base: 'version: 1.0.0\n',
    changes: [{ key: 'adapter', from: 'oci://r/acme/cloudnativepg:1.1.0@sha256:aa', to: 'oci://r/acme/awsRds:1.1.0@sha256:bb' }, { key: 'adapterValues.region', from: '', to: 'eu-west-1' }, { key: 'allowedAccounts', from: '', to: '123456789012' }],
    joins: { id: '1-ask-1', kind: 'offering', name: 'postgresql', fields: ['adapter', 'adapterValues.region'], baseDigest: 'sha256:1' } } as never);
  try {
    at(Frame as never, { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } });
    const t = at(ImplEdit as never, { impl, name: 'postgresql', owner: 'infra-data', lv: 5 });
    t.querySelector<HTMLButtonElement>('[data-accounts-edit]')!.click(); flushSync();
    const dlg = document.querySelector('[role=dialog]')!;
    dlg.querySelector<HTMLButtonElement>('[data-cf-review]')!.click();
    await vi.waitFor(() => expect(dlg.querySelector('[data-delta]')).not.toBeNull()); flushSync();
    const lines = [...dlg.querySelectorAll('[data-delta]')].map((l) => l.textContent!.replace(/\s+/g, ' ').trim());
    expect(lines).toEqual(['Default adapter: cloudnativepg 1.1.0 → awsRds 1.1.0', 'Region, default adapter: not set → eu-west-1', 'Allowed cloud accounts: not set → 123456789012']);
    expect(dlg.textContent).toContain('your open draft (Change adapter and adapter values of offering postgresql)');
    expect(dlg.textContent).not.toContain('1-ask-1');
  } finally { session.data = was; vi.restoreAllMocks(); }
});

// cold test 15 C16: the person's open draft is the stored object the views read: the accounts line and the row it changes say
// pending in your draft, and the dialog reopened starts from the values the draft holds
it('reads the open draft: pending badges and a dialog that starts from its values', async () => {
  const { session } = await import('../../../lib/session.svelte.ts');
  const was = session.data;
  session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never;
  (await import('../../data/core.ts')).forget();
  vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [{ id: 'd1', kind: 'offering', name: 'postgresql', author: 'alice@example.com', authorSource: 'reviewed', actorClass: 'person', intentDigest: 'sha256:a', createdAt: '', expiresAt: '',
    fields: ['adapter', 'allowedAccounts'], baseDigest: 'sha256:1', set: { allowedAccounts: ['123456789012'], adapter: 'oci://r/aws-rds:2.0.0@sha256:z' }, notPublishable: 'you planned this draft yourself' }], hidden: 0, asOf: '' } as never);
  try {
    at(Frame as never, { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } });
    const t5 = at(ImplEdit as never, { impl, name: 'postgresql', owner: 'infra-data', lv: 5 });
    const t = at(ImplEdit as never, { impl, name: 'postgresql', owner: 'infra-data' });
    for (let i = 0; i < 4; i++) await settle();
    expect(t5.querySelector('#off-accounts [data-pending-draft]')).not.toBeNull();
    expect(t.querySelectorAll('[data-impl-row] [data-pending-draft]').length).toBe(1);
    // cold test 18 R18-18: the pill sits on the adapter the draft changes and says from and to
    expect(t.querySelector('[data-impl-row] [data-pending-draft]')!.textContent).toMatch(/ → aws-rds.*, pending in your draft$/);
    t5.querySelector<HTMLButtonElement>('[data-accounts-edit]')!.click(); flushSync();
    const dlg = document.querySelector('[role=dialog]')!;
    expect(dlg.querySelector('[data-draft-start]')!.textContent).toContain('Change adapter and allowed accounts of offering postgresql');
    expect([...dlg.querySelectorAll<HTMLInputElement>('input')].map((i) => i.value)).toContain('123456789012');
  } finally { session.data = was; vi.restoreAllMocks(); }
});

// builder round 10 C26: one row per environment override, each box opening its detail, the status in plain words
it('draws one row per environment override whose boxes open their detail, with the proof in plain words', () => {
  const t = at(Impl as never, { impl: { ...impl, adapters: [impl.adapters[0], { ...impl.adapters[0], environment: 'test', at: 'adapters.test.ref', ref: 'oci://r/cnpg@sha256:b', version: '1.1.1' }, { ...impl.adapters[1], conformance: { state: 'notConformant', reason: 'render or live leg failed' }, values: { region: 'eu-west-1' } }] }, name: 'postgresql' });
  const rows = [...t.querySelectorAll<HTMLDetailsElement>('[data-impl-row]')];
  expect(rows.map((r) => r.querySelector('summary')!.getAttribute('aria-label'))).toEqual(['cloudnativepg, Default, every environment except test and prod: details', 'cloudnativepg 1.1.1, Override for test: details', 'aws-rds, Override for prod: details']);
  rows[2].querySelector('summary')!.click(); flushSync();
  expect(rows[2].open).toBe(true);
  expect(rows[2].querySelector('[data-conf]')!.textContent).toBe('Not proven: its conformance test failed (render or live leg failed).');
  expect(rows[2].querySelector('[data-impl-values]')!.textContent).toBe('region: eu-west-1');
  expect(t.querySelectorAll('[data-conf-word]')[2].textContent).toBe('not conformant');
});

// cold test 14 C16: each binding row says whether it is the default or an override, and an adapter's own owner and retire
// actions show once, on its first row, however many rows bind it
it('labels each binding row default or override and shows an adapter\'s own actions once', async () => {
  (await import('../../data/core.ts')).forget();
  vi.spyOn(api, 'fleetEntities').mockImplementation(async (q) => ({ entities: [{ kind: "adapter", key: q?.text, label: q?.text, canonical: { adapter: q?.text, offerings: [] } }] }) as never);
  vi.spyOn(api, 'fleetEntityDetail').mockRejectedValue(new Error('unread'));
  const t = at(ImplEdit as never, { impl: { ...impl, adapters: [impl.adapters[0], { ...impl.adapters[0], environment: 'test', at: 'adapters.test.ref' }, impl.adapters[1]] }, name: 'postgresql' });
  for (let i = 0; i < 4; i++) await settle();
  expect([...t.querySelectorAll('[data-bind-edit]')].map((b) => b.textContent)).toEqual(['Change the default adapter', 'Change the override for test', 'Change the override for prod']);
  // cold test 18 R18-17: an adapter's own actions sit once in its row's detail, never beside the lane's status and Change
  expect([...t.querySelectorAll('[data-canon="adapter"]')].map((c) => c.closest('[data-impl-row]')!.getAttribute('data-impl-row'))).toEqual(['||cloudnativepg', 'prod||aws-rds']);
  expect(t.querySelectorAll('[data-bind-at] [data-canon]')).toHaveLength(0);
});

// cold test 14 C18: Allowed cloud accounts offers the accounts Pacto knows from its producers, with a realistic example
it('offers the cloud accounts Pacto knows from its producers', async () => {
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ kind: 'producer', name: 'aws', ref: 'oci://r/aws:1.0.0' }] } as never);
  vi.spyOn(api, 'blockGet').mockResolvedValue({ install: { clusters: [{ member: 'hub', identity: { principal: 'arn:aws:iam::210987654321:role/x' } }, { member: 'm', identity: { account: '123456789012' } }] } } as never);
  at(Frame as never, { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } });
  const t = at(ImplEdit as never, { impl, name: 'postgresql', lv: 5 });
  t.querySelector<HTMLButtonElement>('[data-accounts-edit]')!.click(); await settle();
  const dlg = document.querySelector('[role=dialog]')!;
  // cold test 16 C19: each account is named by its producer and cluster
  expect([...dlg.querySelectorAll('[data-add-account]')].map((b) => b.textContent)).toEqual(['Add 123456789012 (aws on m)', 'Add 210987654321 (aws on hub)']);
  dlg.querySelector<HTMLButtonElement>('[data-add-account="210987654321"]')!.click(); await settle();
  expect([...dlg.querySelectorAll<HTMLInputElement>('[data-sf-item]')].map((i) => i.value)).toContain('210987654321');
  expect([...dlg.querySelectorAll('[data-add-account]')].map((b) => b.textContent)).toEqual(['Add 123456789012 (aws on m)']);
  // a neutral placeholder no real account can equal
  for (const i of dlg.querySelectorAll<HTMLInputElement>('[data-sf-item]')) if (!i.value) expect(i.placeholder).toBe('12-digit account ID');
  // the offering's page names an allowed account by what it is
  const t2 = at(ImplEdit as never, { impl: { ...impl, allowedAccounts: ['210987654321'] }, name: 'postgresql', lv: 5 }); await settle();
  expect(t2.querySelector('[data-accounts]')!.textContent).toMatch(/(Producer and scope: c|C)loud accounts its claims may reach: 210987654321 \(aws on hub\)\./);
});

it('cold test 14 M23: an offering\'s settings read in words and an API kind by its name', async () => {
  const { kindLabel, settingsWords } = await import('../../data/api/canonical.ts');
  expect(kindLabel('catalog.pacto.trianalab.io/v1 PostgreSQL')).toBe('PostgreSQL');
  expect(settingsWords(0, 7)).toBe('settings teams can change');
  expect(settingsWords(2, 1)).toBe('settings teams can change, some fixed by its owner');
  expect(settingsWords(0, 0)).toBe('nothing teams can change');
});
