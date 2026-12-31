// The producers Pacto installs: Install a producer and Edit plan the values set over the newest declaration and publish
// the plan reviewed; Remove plans the delete (#600 M13c2). A list Pacto could not read is unknown.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../../Frame.svelte';
import Producers from './Producers.svelte';
import { ui } from '../../ui.svelte.ts';
import { api } from '../../../lib/api.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const set = (el: HTMLInputElement | HTMLTextAreaElement, v: string) => { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); };
const frame = () => {
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  return g;
};
const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`)!;

const DET = { producer: 'r/producers/cnpg:1.0.0@sha256:a', name: 'cnpg', version: '1.0.0', type: 'provider', package: 'xpkg.upbound.io/upbound/cnpg@sha256:b', signer: 'oidc:alice@x', usedBy: ['postgresql'], level: 'platform', asOf: '', completeness: 'complete',
  clusters: [{ member: 'hub', state: 'installed', next: '', prompt: '', identity: { member: 'hub', cloud: 'aws', source: 'IRSA', principal: 'arn:aws:iam::1:role/p', policy: { Version: '2012-10-17' }, providerConfig: 'kind: ProviderConfig', snippets: { Terraform: 'resource', CLI: 'aws iam', Export: '' }, check: 'pacto block test producer/cnpg --cluster hub --attached-policy attached.json' } },
    { member: 'eu', state: 'missing', next: '', prompt: '' }] };
const mocks = () => {
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ kind: 'producer', name: 'cnpg', ref: 'r/producers/cnpg:1.0.0@sha256:a' }] } as never);
  vi.spyOn(api, 'blockGet').mockImplementation(((q: { detail?: string }) => Promise.resolve(q.detail === 'install' ? { install: DET } : { declarations: 'kind: Producer\nname: cnpg\n' })) as never);
  vi.spyOn(api, 'fleetClusters').mockResolvedValue({ hub: { uid: 'h', name: 'hub' }, clusters: [{ uid: 'e', name: 'eu', state: 'approved' }, { uid: 'p', name: 'ap', state: 'pending' }] } as never);
  vi.spyOn(api, 'audit').mockResolvedValue({ events: [], total: 0 } as never);
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'producer', declarations: 'kind: Producer\n', intentDigest: 'sha256:p', refusals: [] } as never);
  const pub = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'r/producers/cnpg:1.1.0', draft: false } as never);
  return { plan, pub };
};

it('lists each producer per cluster and edits, upgrades and deletes it through plans', async () => {
  const { plan, pub } = mocks();
  const g = frame();
  apps.push(mount(Producers, { target: g })); await settle();
  expect(g.textContent).toContain('used by postgresql');
  expect(g.querySelector('[title^="signed by"]')?.getAttribute('title')).toBe('signed by alice@x');
  expect(g.querySelector('.prod-cl')!.textContent).toMatch(/hub: healthy[\s\S]*eu: missing, needed/);
  g.querySelector<HTMLButtonElement>('[data-predit="cnpg"]')!.click(); await settle();
  expect(q('details pre.code').textContent).toContain('name: cnpg');
  // Edit is a form like Install (#600 M15l D14): the type and the clusters, starting from what it declares; only what
  // changed is planned, and nothing changed plans nothing
  expect(q<HTMLSelectElement>('[data-prf="type"]').value).toBe('provider');
  expect(q<HTMLButtonElement>('[data-cf-review]').disabled || q('[data-cf-review]').getAttribute('aria-disabled') === 'true').toBe(true);
  expect(document.querySelector('[role=dialog] textarea')).toBeNull();
  const eu = q<HTMLInputElement>('[data-prf-cl="eu"]'); eu.checked = false; eu.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
  // the one Review and publish (kit/ChangeFlow): Plan the change opens its review, its Publish publishes the plan reviewed
  expect(q('[data-cf-review]').textContent).toBe('Plan the change');
  q<HTMLButtonElement>('[data-cf-review]').click(); await settle();
  expect(plan).toHaveBeenCalledWith({ kind: 'producer', name: 'cnpg', values: { install: [{ member: 'hub' }] } });
  q<HTMLButtonElement>('[data-cf-publish]').click(); await settle();
  await vi.waitFor(() => expect(pub).toHaveBeenCalled());
  expect(pub).toHaveBeenCalledWith({ kind: 'producer', name: 'cnpg', values: { install: [{ member: 'hub' }] }, intentDigest: 'sha256:p' });
  ui.dialog = null; flushSync();
  g.querySelector<HTMLButtonElement>('[data-prup="cnpg"]')!.click(); await settle();
  expect(q<HTMLInputElement>('[data-prf="package"]').value).toBe(DET.package);
  // the dialog plans as it opens, and again a moment after the package changes; one button publishes the plan reviewed
  expect(plan).toHaveBeenLastCalledWith({ kind: 'producer', name: 'cnpg', values: { package: DET.package } });
  const pk = q<HTMLInputElement>('[data-prf="package"]'); set(pk, 'xpkg.upbound.io/upbound/cnpg@sha256:c'); await new Promise((r) => setTimeout(r, 450)); await settle();
  expect(plan).toHaveBeenLastCalledWith({ kind: 'producer', name: 'cnpg', values: { package: 'xpkg.upbound.io/upbound/cnpg@sha256:c' } });
  expect(q<HTMLButtonElement>('[data-cf-publish]').textContent).toBe('Publish the upgrade of cnpg');
  ui.dialog = null; flushSync();
  g.querySelector<HTMLButtonElement>('[data-del="producer:cnpg"]')!.click(); await settle();
  expect(plan).toHaveBeenLastCalledWith({ kind: 'producer', name: 'cnpg', action: 'delete' });
});

it('installs by reference on the chosen clusters and on the missing ones, and plans a cloud identity binding', async () => {
  const { plan } = mocks();
  const g = frame();
  apps.push(mount(Producers, { target: g })); await settle();
  // the joined clusters, the hub checked first; a pending one is no install target
  expect([...g.querySelectorAll<HTMLInputElement>('[data-pic]')].map((x) => `${x.dataset.pic}:${x.checked}`)).toEqual(['hub:true', 'eu:false']);
  set(g.querySelector<HTMLInputElement>('[data-pi="ref"]')!, 'xpkg.upbound.io/upbound/provider-aws-ec2:v1.14.0@sha256:d'); flushSync();
  g.querySelector<HTMLButtonElement>('.prod-inst [data-cf-review]')!.click(); await settle();
  expect(plan).toHaveBeenLastCalledWith({ kind: 'producer', name: 'provider-aws-ec2', values: { type: 'provider', package: 'xpkg.upbound.io/upbound/provider-aws-ec2:v1.14.0@sha256:d', install: [{ member: 'hub' }] } });
  g.querySelector<HTMLButtonElement>('[data-pimiss="cnpg"]')!.click(); await settle();
  expect(plan).toHaveBeenLastCalledWith({ kind: 'producer', name: 'cnpg', values: { type: 'provider', package: DET.package, install: [{ member: 'hub' }, { member: 'eu' }] } });
  // the cloud identity: the generated policy, its ProviderConfig, and a changed principal plans the producer's identity
  g.querySelector<HTMLButtonElement>('.ci-pol [data-code]')!.click();
  expect(ui.dialog?.kind === 'code' ? ui.dialog.code.files[0].text : '', 'the policy sits behind Code').toContain('2012-10-17');
  ui.dialog = null;
  set(g.querySelector<HTMLInputElement>('[data-ci="arn"]')!, 'arn:aws:iam::1:role/q'); flushSync();
  g.querySelector<HTMLButtonElement>('.ci-box [data-cf-review]')!.click(); await settle();
  expect(plan).toHaveBeenLastCalledWith({ kind: 'producer', name: 'cnpg', values: { identity: [{ member: 'hub', cloud: 'aws', source: 'IRSA', principal: 'arn:aws:iam::1:role/q' }] } });
  // a cluster chip opens that member's install detail, and a missing one offers Install it
  g.querySelector<HTMLButtonElement>('[data-prcl="cnpg|eu"]')!.click(); await settle();
  expect(q('h2').textContent).toContain('cnpg on eu');
  expect([...document.querySelectorAll('[role=dialog] button')].map((b) => b.textContent)).toContain('Install it');
  ui.dialog = null; flushSync();
  g.querySelector<HTMLButtonElement>('[data-cicheck]')!.click(); flushSync();
  expect(g.querySelector('.ci-res')!.textContent).toContain('pacto block test producer/cnpg --cluster hub');
});

it('says the producers are unknown when Pacto could not list them', async () => {
  vi.spyOn(api, 'blockList').mockRejectedValue(new Error('registry down')); vi.spyOn(api, 'fleetClusters').mockResolvedValue(null);
  const g = frame();
  apps.push(mount(Producers, { target: g })); await settle();
  expect(g.textContent).toContain('The producers Pacto installs are unknown: registry down.');
});

it('sends a missing trusted publisher to the Settings rows that hold it, never the bare page (#600 M15l P14)', async () => {
  mocks();
  const g = frame();
  apps.push(mount(Producers, { target: g })); await settle();
  const links = [...g.querySelectorAll<HTMLAnchorElement>('a')].filter((a) => a.textContent === 'Add a trusted publisher in Settings');
  expect(links.length).toBeGreaterThan(0);
  expect(links.every((a) => a.getAttribute('href') === '#/settings?q=publishers')).toBe(true);
});

// The conformance table's form column for the producer rows (pkg/block/testdata/conformance.yaml, #600 M15r): the
// producer form plans through the kernel, and the refusal it answers shows with its code in the dialog.
for (const code of ['BlockRefNotPinned', 'ProducerNeedsPerson', 'ProducerNotInstalled', 'BlockPublisherNotTrusted']) {
  it(`shows the plan's ${code} refusal in the producer form`, async () => {
    const { plan } = mocks();
    plan.mockResolvedValue({ kind: 'producer', declarations: '', refusals: [{ code, path: 'install', message: `refused ${code}` }] } as never);
    const g = frame();
    apps.push(mount(Producers, { target: g })); await settle();
    g.querySelector<HTMLButtonElement>('[data-predit="cnpg"]')!.click(); await settle();
    const eu = q<HTMLInputElement>('[data-prf-cl="eu"]'); eu.checked = false; eu.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
    q<HTMLButtonElement>('[data-cf-review]').click(); await settle();
    // the review's problem line: words for the person, the code kept in data-code (flow audit B6, builder round 10 C22)
    expect(q('[data-tri="Problem"][data-code]').getAttribute('data-code')).toBe(code);
    const go = q<HTMLButtonElement>('[data-cf-publish]');
    expect(go.disabled || go.getAttribute('aria-disabled') === 'true', 'a refused plan never publishes').toBe(true);
  });
}

// builder round 10 B7 and C25: a deep link from an offering picks the producer it uses and scrolls to its cloud identity,
// and the generated policy names each offering it leaves out for allowing other cloud accounts only
it('picks the producer an offering uses and names the offerings its policy leaves out', async () => {
  mocks();
  const other = { ...DET, name: 'aws', usedBy: ['bucket'], clusters: [{ ...DET.clusters[0], identity: { ...DET.clusters[0].identity!, excluded: ['bucket'] } }] };
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ kind: 'producer', name: 'cnpg', ref: 'r/cnpg@sha256:a' }, { kind: 'producer', name: 'aws', ref: 'r/aws@sha256:a' }] } as never);
  vi.spyOn(api, 'blockGet').mockImplementation(((q: { ref: string; detail?: string }) => Promise.resolve(q.detail === 'install' ? { install: q.ref.includes('aws') ? other : DET } : { declarations: '' })) as never);
  const g = frame();
  apps.push(mount(Producers, { target: g, props: { offering: 'bucket' } })); await settle(); await settle();
  expect(g.querySelector<HTMLSelectElement>('[data-ci="prov"]')!.value).toBe('aws');
  expect(g.querySelector('#pi-ci')).not.toBeNull();
  expect(g.querySelector('[data-ci-excluded]')!.textContent).toBe('Left out: bucket allows other cloud accounts only, so this policy grants nothing for it.');
});
