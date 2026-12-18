// Interfaces and adapters (#600 M15a, CI11): an offering's bindings per environment with their conformance and each
// consumer's portability, the binding edit planned and published through the offering edit paths, an adapter's old
// address and the impact panel's rebinds and portability lines.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../../Frame.svelte';
import Impl from './Impl.svelte';
import ImplEdit from '../arrives/ImplEdit.svelte';
import ViewChooser from './ViewChooser.svelte';
import PortLines from '../changes/PortLines.svelte';
import { ui } from '../../ui.svelte.ts';
import { api } from '../../../lib/api.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; vi.restoreAllMocks(); });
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
  const t = at(Impl as never, { impl: { ...impl, adapters: [{ ...impl.adapters[0], target: 'postgresql.cnpg.io/v1/Cluster' }, impl.adapters[1]] }, name: 'postgresql', asks: 'size, storage' });
  const rows = [...t.querySelectorAll('[data-impl-adapters] li')].map((l) => l.textContent!.replace(/\s+/g, ' ').trim());
  expect(rows[0]).toContain('postgresql 1.0.0What teams ask for: size, storage');
  expect(rows[0]).toContain('cloudnativepgHow it is provided: every environment, except prod');
  expect(rows[0]).toContain('postgresql.cnpg.io/v1/ClusterWrites');
  expect(rows[1]).toContain('aws-rdsHow it is provided: prod only');
  expect(t.querySelector('[data-impl-adapters] li:nth-child(2) .stn:nth-child(3)')!.className, 'an unjudged adapter is never conformant').toContain('st-unknown');
  expect(rows[1]).toContain('no proof read');
  expect(t.querySelector('#impl-h')!.textContent).toContain('1 interface · 2 adapters');
  const cs = [...t.querySelectorAll('[data-portability] li')].map((l) => l.textContent!.replace(/\s+/g, ' ').trim());
  expect(cs[0]).toContain('portable');
  expect(cs[1]).toContain('tied to cloudnativepg');
  expect(t.querySelector('[data-portability] li:nth-child(2) .stw')!.getAttribute('title')).toContain('EXTENSION_NOT_PORTABLE');
  // the Offerings page draws it read only: no editor, and its owner changes it in Build (#600 M16 phase 13b-2)
  expect(t.querySelectorAll('button, [data-canon], [data-bind-edit]')).toHaveLength(0);
  expect(t.querySelector('#impl-h')!.textContent).toContain('its owner changes it in Build');
});

it('plans the binding of one environment with its edit path and publishes the reviewed plan', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering', declarations: 'x', files: { 'producers.yaml': 'adapters:\n  prod: {}\n' }, intentDigest: 'sha256:b', refusals: [] } as never);
  const pub = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/postgresql:17.2.0@sha256:c', draft: false } as never);
  at(Frame as never, { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } });
  const t = at(ImplEdit as never, { impl, name: 'postgresql' });
  t.querySelector<HTMLButtonElement>('[data-bind-edit="prod"]')!.click(); await settle();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`)!;
  const ref = q<HTMLInputElement>('[data-bind-ref="prod"]');
  expect(ref.value).toBe('oci://r/aws-rds@sha256:a');
  ref.value = 'oci://r/cnpg@sha256:a'; ref.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  q<HTMLButtonElement>('[data-bind-plan]').click(); await settle();
  expect(plan).toHaveBeenCalledWith({ kind: 'offering', name: 'postgresql', edit: { 'adapters.prod.ref': 'oci://r/cnpg@sha256:a' } });
  expect(document.querySelector('[role=dialog] pre')!.textContent).toContain('prod');
  q<HTMLButtonElement>('[data-bind-pub]').click(); await settle();
  expect(pub).toHaveBeenCalledWith({ kind: 'offering', name: 'postgresql', edit: { 'adapters.prod.ref': 'oci://r/cnpg@sha256:a' }, intentDigest: 'sha256:b' });
  expect(document.querySelector('[role=dialog] [role=status]')!.textContent).toContain('postgresql 17.2.0 is published.');
});

it('answers an adapter\'s old address with the offerings that bind it, and an unknown one as not found (#600 M16 phase 9)', () => {
  const canon = { kind: 'adapter', n: 'postgresql-cloudnativepg', key: 'k', v: '1.0.0', cat: 'database', fam: 'relational', summary: '', owner: '', asOf: '', partial: false, unread: [],
    facts: { interface: 'postgresql', adapter: 'cloudnativepg', offerings: ['postgresql'] }, bindings: [] };
  const t = at(ViewChooser as never, { canon, name: 'cloudnativepg', kind: 'adapter' });
  expect(t.querySelector('h1')?.textContent).toBe('postgresql-cloudnativepg');
  expect([...t.querySelectorAll('[data-choose="adapter"] a')].map((a) => a.getAttribute('href'))).toEqual(['#/build/offer/postgresql?tab=built']);
  expect(t.querySelectorAll('button')).toHaveLength(0);
  const none = at(ViewChooser as never, { canon: { ...canon, facts: { offerings: [] } }, name: 'x', kind: 'interface' });
  expect(none.querySelector('[data-choose-none] a')?.getAttribute('href')).toBe('#/build/offer#unused');
  const nf = at(ViewChooser as never, { canon: null, name: 'nope', kind: 'interface' });
  expect(nf.querySelector('h1')?.textContent).toBe('Interface not found');
  expect(nf.querySelectorAll('button')).toHaveLength(0);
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
  expect(t.querySelector('[data-rebinds] li')!.textContent).toContain('1 live resource keep the old adapter');
  expect(t.querySelector('[data-port-lines] li')!.textContent).toContain('warning');
  expect(t.querySelector('[data-port-lines] li')!.getAttribute('data-code'), 'the code stays for tools, never as text (flow audit B6)').toBe('EXTENSION_NOT_APPLIED');
});

it('opens the one binding editor from a binding row elsewhere, with the interface\'s adapters to pick from (#600 M15l D6)', async () => {
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ kind: 'interface', key: 'postgresql', label: 'postgresql', canonical: { adapters: ['acme/aws-rds'], offerings: [] } }] } as never);
  vi.spyOn(api, 'fleetEntityDetail').mockRejectedValue(new Error('unread'));
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ kind: 'adapter', name: 'aws-rds', ref: 'oci://r/aws-rds:2.0.0@sha256:z' }] } as never);
  at(Frame as never, { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } });
  at(ImplEdit as never, { impl, name: 'postgresql', bind: 'prod' }); await settle();
  expect(ui.dialog).toMatchObject({ kind: 'custom', label: 'Change the adapter of postgresql in prod' });
  await vi.waitFor(() => expect([...document.querySelectorAll('[role=dialog] [data-bind-pick] option')].map((o) => o.textContent)).toEqual(['the default adapter', 'aws-rds']));
});

// The conformance table's form column for the offering author's rows (pkg/block/testdata/conformance.yaml, #600 M15r):
// the offering's binding edit plans the offering through the kernel and shows the refusal it answers with its code.
for (const code of ['ParameterNotDeclared', 'ParameterOutOfRange', 'TierNotTunable', 'ParameterPrivileged', 'ProducerResourceNotAllowed', 'OfferingWithoutProducer', 'BindingNeedsPerson', 'ExtensionOwnerMismatch']) {
  it(`shows the offering plan's ${code} refusal in the binding edit`, async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering', declarations: '', refusals: [{ code, path: 'adapters.prod', message: `refused ${code}` }] } as never);
    at(Frame as never, { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } });
    const t = at(ImplEdit as never, { impl, name: 'postgresql' });
    t.querySelector<HTMLButtonElement>('[data-bind-edit="prod"]')!.click(); await settle();
    const ref = document.querySelector<HTMLInputElement>('[role=dialog] [data-bind-ref="prod"]')!;
    ref.value = 'oci://r/cnpg@sha256:a'; ref.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    document.querySelector<HTMLButtonElement>('[role=dialog] [data-bind-plan]')!.click(); await settle();
    expect(document.querySelector('[role=dialog] [data-refusal]')!.getAttribute('data-code')).toBe(code);
    expect(document.querySelector('[role=dialog] [data-bind-pub]')).toBeNull();
  });
}

// flow audit B6: an adapter's camelCase name reads in words; a lowercase name stays as it is
it('names a camelCase adapter in words and keeps a plain name', () => {
  const t = at(Impl as never, { impl: { ...impl, adapters: [{ ...impl.adapters[0], adapter: 'awsRds' }, impl.adapters[1]] }, name: 'postgresql' });
  const names = [...t.querySelectorAll('[data-impl-adapters] li')].map((l) => l.querySelectorAll('.stn b')[1]?.textContent);
  expect(names).toEqual(['Aws rds', 'aws-rds']);
});
