// Bundled offerings (#600 M15l D4): the golden path's page adds and removes what every service created from it requests,
// each change its next version through the dependencies.<name> edit path, published by the plan's intent digest.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';

vi.mock('../../data/api/offerings.ts', async (orig) => ({ ...(await orig<object>()), catalog: async () => ({ offerings: [
  { n: 'postgresql', key: 'postgresql', v: '17.0.0', requestable: true, snippet: { yaml: '', ref: 'oci://r/postgresql' } },
  { n: 'redis', key: 'redis', v: '7.2.0', requestable: true, snippet: { yaml: '', ref: 'oci://r/redis' } },
  { n: 'xbucket', key: 'xbucket', v: '', requestable: false },
] }) }));
const { api } = await import('../../../lib/api.ts');
const { default: Bundled } = await import('./Bundled.svelte');
const { serveFacts } = await import('../../data/facts.testkit.ts');
// what it bundles: the served golden.bundled (pkg/facts: the offerings its dependencies request), as GET /api/facts answers it
const bundled = () => serveFacts({ 'golden.bundled': { total: 1, known: true, rows: ['postgresql via postgresql'], unit: 'offering' } });

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; vi.restoreAllMocks(); });
import { beforeEach } from 'vitest';
beforeEach(() => { bundled(); });
const settle = async () => { for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); } flushSync(); };

it('adds a requestable offering it does not bundle yet and removes one it does, each planned then published', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'golden-path', declarations: 'dependencies: []\n', intentDigest: 'sha256:g', refusals: [] } as never);
  const pub = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/http-service:1.1.0', draft: false } as never);
  // the one write path (data/write.ts) reads the publish back from the block list every view reads
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ name: 'http-service', ref: 'r/http-service:1.1.0' }] } as never);
  app = mount(Bundled, { target: document.body, props: { name: 'http-service', gpKey: 'service:http-service' } });
  await settle();
  expect([...document.querySelectorAll('#gp-bundled .pe-chip a')].map((a) => a.textContent)).toEqual(['postgresql']);
  // only the requestable offerings it does not bundle yet are offered
  expect([...document.querySelectorAll('[data-gpb-pick] option')].map((o) => o.getAttribute('value'))).toEqual(['', 'redis']);
  const sel = document.querySelector<HTMLSelectElement>('[data-gpb-pick]')!; sel.value = 'redis'; sel.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
  document.querySelector<HTMLButtonElement>('[data-gpb-add]')!.click(); await settle();
  expect(plan).toHaveBeenCalledWith({ kind: 'golden-path', name: 'http-service', edit: { 'dependencies.redis': { ref: 'oci://r/redis', compatibility: '^7.0.0' } } });
  // the one Review and publish (kit/ChangeFlow): its Publish button names what it makes
  const go = document.querySelector<HTMLButtonElement>('[data-cf-publish]')!;
  expect(go.textContent).toBe('Publish the next version');
  go.click(); await settle();
  await vi.waitFor(() => expect(pub).toHaveBeenCalled());
  expect(pub).toHaveBeenCalledWith({ kind: 'golden-path', name: 'http-service', edit: { 'dependencies.redis': { ref: 'oci://r/redis', compatibility: '^7.0.0' } }, intentDigest: 'sha256:g' });
  // the one write path (data/write.ts) reads the publish back before the form is ready again
  for (let i = 0; i < 12; i++) await settle();
  document.querySelector<HTMLButtonElement>('[data-gpb-rm="postgresql"]')!.click(); await settle();
  expect(plan).toHaveBeenLastCalledWith({ kind: 'golden-path', name: 'http-service', edit: { 'dependencies.postgresql': null } });
});

// The conformance table's form column for the golden-path rows (pkg/block/testdata/conformance.yaml, #600 M15r): the
// golden path's page plans each change through the kernel and shows the refusal it answers with its code.
for (const code of ['OriginUpgradeConflict', 'TemplateFileSensitive']) {
  it(`shows the plan's ${code} refusal on the golden path's page`, async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'golden-path', declarations: '', refusals: [{ code, path: 'dependencies', message: `refused ${code}` }] } as never);
    app = mount(Bundled, { target: document.body, props: { name: 'http-service', gpKey: 'service:http-service' } });
    await settle();
    document.querySelector<HTMLButtonElement>('[data-gpb-rm="postgresql"]')!.click(); await settle();
    const r = document.querySelector('[data-tri="Problem"][data-code]')!;
    expect(r.getAttribute('data-code')).toBe(code);
    expect(r.textContent, 'the code never reads as text (flow audit B6)').not.toContain(code);
    expect(document.querySelector<HTMLButtonElement>('[data-cf-publish]')?.getAttribute('aria-disabled') === 'true' || document.querySelector<HTMLButtonElement>('[data-cf-publish]')?.disabled, 'a refused plan never publishes').toBe(true);
  });
}
