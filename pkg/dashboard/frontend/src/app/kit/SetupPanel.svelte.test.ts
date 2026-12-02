import { describe, it, expect, vi, beforeEach } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';

const api = vi.hoisted(() => ({ blockGet: vi.fn() }));
vi.mock('../../lib/api.ts', async (importOriginal) => ({ ...(await importOriginal<typeof import('../../lib/api.ts')>()), api }));
import SetupPanel, { setupText } from './SetupPanel.svelte';

const REF = 'oci://reg.io/acme/dns:1.0.0@sha256:d';
const DOC = { provider: 'aws', steps: '# Set up DNS on AWS\n', agentPrompt: 'Set up DNS.\n', readiness: ['dns-ready'] };
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };

describe('the setup panel (C0 F14/F18)', () => {
  beforeEach(() => { api.blockGet.mockReset(); localStorage.clear(); document.body.innerHTML = ''; });

  // setupSameTextAsCli: Copy all is exactly what pacto block get --setup prints for the same answer
  // (internal/cli/block_test.go TestSetupSameTextEverySurface: steps, "Agent prompt:", "Post-setup check: readiness")
  it('setupSameTextAsCli: copies the text pacto block get --setup prints', () => {
    expect(setupText(DOC)).toBe(DOC.steps + '\nAgent prompt:\n' + DOC.agentPrompt + '\nPost-setup check: readiness dns-ready\n');
    expect(setupText({ steps: 's' })).toBe('s');
  });

  it('draws one tab per provider the block ships steps for and reads the chosen one', async () => {
    api.blockGet.mockImplementation(async (q: { detail?: string; provider?: string }) => (q.detail ? { ...DOC, provider: q.provider, steps: `steps on ${q.provider}` } : { setup: ['aws', 'generic'] }));
    const app = mount(SetupPanel, { target: document.body, props: { ref: REF, tool: 'dns' } });
    await settle();
    expect([...document.querySelectorAll('[data-su-prov]')].map((b) => b.textContent)).toEqual(['AWS', 'Generic']);
    expect(document.querySelector('.su-steps pre')?.textContent).toBe('steps on aws');
    expect(document.querySelector('.su-check')?.textContent).toContain('dns-ready: waiting for evidence');
    (document.querySelector('[data-su-prov="generic"]') as HTMLButtonElement).click();
    await settle();
    expect(api.blockGet).toHaveBeenLastCalledWith({ ref: REF, detail: 'setup', provider: 'generic' });
    expect(document.querySelector('.su-steps pre')?.textContent).toBe('steps on generic');
    expect(localStorage.getItem('pacto-setup-prov')).toBe('generic');
    unmount(app);
  });

  it('draws nothing for a block with no setup steps or one Pacto cannot read', async () => {
    api.blockGet.mockRejectedValue(new Error('no registry'));
    const app = mount(SetupPanel, { target: document.body, props: { ref: REF } });
    await settle();
    expect(document.querySelector('.setup')).toBeNull();
    unmount(app);
  });
});
