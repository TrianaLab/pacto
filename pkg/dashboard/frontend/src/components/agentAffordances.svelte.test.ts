/**
 * The shared affordances of the approved mockup (#600 P37a): Agent prompt, Code, Start
 * here and the sidebar footer.
 */
import { describe, it, expect, vi, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
// @ts-expect-error — Svelte component has no declaration file
import AgentPrompt from './AgentPrompt.svelte';
// @ts-expect-error — Svelte component has no declaration file
import CodeDrawer from './CodeDrawer.svelte';
import StartHere from './StartHere.svelte';
// @ts-expect-error — Svelte component has no declaration file
import Sidebar from './Sidebar.svelte';
import { kustomizeBundle } from '../lib/code.ts';

let cleanup: (() => void) | null = null;
afterEach(() => { cleanup?.(); cleanup = null; localStorage.clear(); });
// eslint-disable-next-line @typescript-eslint/no-explicit-any
function render(C: any, props: Record<string, unknown> = {}) {
  const target = document.createElement('div'); document.body.appendChild(target);
  const c = mount(C, { target, props });
  flushSync();
  cleanup = () => { unmount(c); target.remove(); };
  return target;
}
const click = (el: Element | null | undefined) => { (el as HTMLElement).click(); flushSync(); };

describe('AgentPrompt', () => {
  it('names the button by its goal and opens the drawer with the command, tool and codes', () => {
    const t = render(AgentPrompt, { goal: 'Widen the range', cli: 'pacto fleet explain range:a:b', tool: 'pacto_fleet_explain', codes: ['RANGE_MISMATCH'] });
    const b = t.querySelector('[data-testid="agent-prompt"]')!;
    expect([b.textContent, b.getAttribute('aria-label'), b.getAttribute('aria-haspopup')]).toEqual(['Agent prompt', 'Agent prompt: Widen the range', 'dialog']);
    expect(t.querySelector('[data-testid="agent-prompt-drawer"]')).toBeNull();
    click(b);
    const d = t.querySelector('[data-testid="agent-prompt-drawer"]')!;
    expect(d.textContent).toContain('Widen the range.');
    expect(d.textContent).toContain('RANGE_MISMATCH');
    expect(d.querySelector('[aria-label="Copy command: pacto fleet explain range:a:b"]')).not.toBeNull();
    expect(d.textContent).toContain('pacto_fleet_explain');
    // Never hand-written prompt text: until the host serves its templates it says so.
    expect(d.querySelector('[data-testid="agent-prompt-arrives"]')).not.toBeNull();
    expect(d.querySelector('textarea')).toBeNull();
  });

  it('over a list says "Prompt to fix all of these", and Connect an agent opens Agents', () => {
    const t = render(AgentPrompt, { goal: 'Fix them', all: true });
    const b = t.querySelector('[data-testid="agent-prompt-all"]')!;
    expect([b.textContent, b.getAttribute('aria-label')]).toEqual(['Prompt to fix all of these', 'Prompt to fix all of these']);
    click(b);
    const seen = vi.fn();
    window.addEventListener('pacto:agents', seen);
    click([...t.querySelectorAll('button')].find((x) => x.textContent === 'Not connected yet? Connect an agent'));
    window.removeEventListener('pacto:agents', seen);
    expect(seen).toHaveBeenCalledOnce();
    expect(t.querySelector('[data-testid="agent-prompt-drawer"]')).toBeNull();
  });

  it('says a person-only ask prepares the decision', () => {
    const t = render(AgentPrompt, { goal: 'Approve billing', person: true });
    click(t.querySelector('[data-testid="agent-prompt"]'));
    expect(t.querySelector('[data-testid="agent-prompt-drawer"] h2')?.textContent).toBe('Agent prompt to prepare this decision');
  });
});

describe('CodeDrawer', () => {
  it('reads the declarations once, with the OCI reference, digest and the same YAML from an agent', async () => {
    const load = vi.fn().mockResolvedValue([{ name: 'pacto.yaml', kind: 'contract', text: 'pactoVersion: "2.4"\n' }]);
    const t = render(CodeDrawer, { title: 'billing 1.2.0', ref: 'oci://r/billing:1.2.0', digest: 'sha256:ab', load, cli: 'pacto pull oci://r/billing:1.2.0', tool: 'pacto_fleet_revision_document' });
    const b = t.querySelector('[data-testid="code-button"]')!;
    expect(b.textContent).toBe('{ } Code');
    click(b);
    await vi.waitFor(() => expect(t.querySelector('[data-testid="code-text"]')?.textContent).toBe('pactoVersion: "2.4"\n'));
    const d = t.querySelector('[data-testid="code-drawer"]')!;
    expect(d.querySelector('h2')?.textContent).toBe('Code: billing 1.2.0');
    expect(d.textContent).toContain('oci://r/billing:1.2.0');
    expect(d.textContent).toContain('sha256:ab');
    expect(d.textContent).toContain('pacto_fleet_revision_document');
    expect([...d.querySelectorAll('button')].map((x) => x.textContent)).toEqual(['Copy', 'Download pacto.yaml', 'Close']);
    click([...d.querySelectorAll('button')].find((x) => x.textContent === 'Close'));
    click(b);
    expect(load).toHaveBeenCalledOnce();
  });

  it('offers a Kustomize bundle over several files, and says so when nothing is served', async () => {
    const files = [{ name: 'a.yaml', text: 'a: 1\n' }, { name: 'b.yaml', text: 'b: 2\n' }];
    let t = render(CodeDrawer, { title: 'x', load: () => Promise.resolve(files) });
    click(t.querySelector('[data-testid="code-button"]'));
    await vi.waitFor(() => expect(t.querySelector('[role="group"][aria-label="Files"]')).not.toBeNull());
    expect([...t.querySelectorAll('[data-testid="code-drawer"] button')].map((x) => x.textContent)).toContain('Download the bundle (Kustomize)');
    cleanup?.();
    t = render(CodeDrawer, { title: 'x' });
    click(t.querySelector('[data-testid="code-button"]'));
    expect(t.querySelector('[data-testid="code-arrives"]')).not.toBeNull();
  });

  it('zips a kustomization.yaml that lists every file', () => {
    const bytes = new TextDecoder().decode(kustomizeBundle([{ name: 'a.yaml', text: 'a: 1\n' }]));
    expect(bytes).toContain('kustomization.yaml');
    expect(bytes).toContain('resources:\n  - a.yaml\n');
  });
});

describe('Start here', () => {
  it('shows three steps on a first visit and stays dismissed after Got it', () => {
    let t = render(StartHere);
    const nav = t.querySelector('nav[aria-label="Start here"]')!;
    expect(nav.querySelectorAll('li')).toHaveLength(3);
    click([...nav.querySelectorAll('button')].find((x) => x.textContent === 'Got it'));
    expect(t.querySelector('[data-testid="start-here"]')).toBeNull();
    cleanup?.();
    localStorage.setItem('pacto-hint-scope', '1');
    t = render(StartHere);
    expect(t.querySelector('[data-testid="start-here"]')).toBeNull();
  });
});

describe('the sidebar footer', () => {
  it('says the level is unknown until the host reports it, and names a configured portal', () => {
    let t = render(Sidebar, { groups: [], portal: { name: 'Backstage', entityURL: 'https://b/{name}' } });
    const foot = t.querySelector('[data-testid="side-foot"]')!;
    expect(foot.textContent?.replace(/\s+/g, ' ').trim()).toBe('Level unknown Portal Backstage');
    expect(foot.querySelector('a')?.getAttribute('href')).toBe('#/settings');
    cleanup?.();
    t = render(Sidebar, { groups: [] });
    expect(t.querySelector('[data-testid="side-foot"]')?.textContent?.trim()).toBe('Level unknown');
  });
});
