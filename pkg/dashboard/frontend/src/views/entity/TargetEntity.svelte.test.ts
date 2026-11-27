/**
 * The Cluster fact of a target page: which cluster reported the target, how its name
 * was found (or who reported it), and the cluster UID behind the name.
 */
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount } from 'svelte';

// @ts-expect-error — Svelte component has no declaration file
import TargetEntity from './TargetEntity.svelte';

const UID = '5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11';

function render(target: Record<string, unknown>) {
  const el = document.createElement('div');
  document.body.appendChild(el);
  const component = mount(TargetEntity, { target: el, props: { detail: { target: { linkState: 'unresolved', identity: {}, ...target } } } });
  return { el, component };
}

let mounted: ReturnType<typeof render> | null = null;
afterEach(() => { if (mounted) unmount(mounted.component); mounted = null; document.body.innerHTML = ''; });

const fact = (el: HTMLElement) => el.querySelector('[data-testid="target-cluster"]') as HTMLElement | null;
const text = (el: HTMLElement | null) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();

describe('TargetEntity cluster fact', () => {
  it.each([
    ['approval', 'approval'],
    ['node-label', 'node label'],
    ['context', 'context name'],
    ['file', 'target-state file'],
    ['uid', 'cluster id'],
  ])('names how a %s name was found', (nameSource, words) => {
    mounted = render({ cluster: { id: UID, name: 'production', nameSource }, clusterRelation: 'runs-in' });
    const f = fact(mounted.el);
    expect(text(f)).toBe(`Runs in cluster production (from ${words}) uid 5b0c6c3e`);
    expect(f?.querySelector('bdi')?.textContent).toBe('production');
    expect(f?.querySelector(`[title="${UID}"]`)?.textContent).toBe('5b0c6c3e');
  });

  it('says the cluster only reported the target unless a Kubernetes source read it there', () => {
    mounted = render({ cluster: { id: UID, name: 'production', nameSource: 'context' } });
    expect(text(fact(mounted.el))).toMatch(/^Reported through cluster production/);
    unmount(mounted.component);
    mounted = render({ cluster: { id: UID, name: 'production', nameSource: 'context' }, clusterRelation: 'reported-through' });
    expect(text(fact(mounted.el))).toMatch(/^Reported through cluster production/);
  });

  it('says who reported a name the process did not read itself', () => {
    mounted = render({ cluster: { id: UID, name: 'eu-prod', nameSource: 'node-label', reportedBy: 'evidence-x' }, clusterRelation: 'reported-through' });
    expect(text(fact(mounted.el))).toBe('Reported through cluster eu-prod (reported by evidence-x as node label) uid 5b0c6c3e');
  });

  it('shows no cluster row when no source reported a cluster', () => {
    mounted = render({});
    expect(fact(mounted.el)).toBeNull();
    expect(mounted.el.textContent).not.toContain('cluster');
  });
});

describe('TargetEntity link', () => {
  const DIGEST = `sha256:ab12${'0'.repeat(60)}`;
  const link = (el: HTMLElement) => el.querySelector('[data-testid="target-link"]') as HTMLElement | null;

  it('shows one mark on a linked target, the full digest in its tip and title', () => {
    mounted = render({ link: { signal: 'image-digest', value: DIGEST, since: '2026-11-20T11:57:00Z' } });
    const row = link(mounted.el);
    expect(text(row)).toMatch(/^Linked image digest sha256:ab1200000000…/);
    expect(row?.querySelector(`[title="${DIGEST}"]`)).not.toBeNull();
    expect(mounted.el.querySelectorAll('.prov-mark')).toHaveLength(1);
    expect(row?.querySelector('.prov-tip')?.textContent).toContain(DIGEST);
  });

  it('shows no link row and no mark on an unlinked target', () => {
    mounted = render({});
    expect(link(mounted.el)).toBeNull();
    expect(mounted.el.querySelectorAll('.prov-mark')).toHaveLength(0);
  });
});

describe('TargetEntity scope fact', () => {
  const reported = (el: HTMLElement) => el.querySelector('[data-testid="target-reported-by"]') as HTMLElement | null;

  it('names the producer that reported the target', () => {
    mounted = render({ scope: 'my-idp', kind: 'external', reportedBy: 'my-idp' });
    const f = reported(mounted.el);
    expect(f?.querySelector('.te-k')?.textContent).toBe('Reported by');
    expect(f?.querySelector('bdi')?.textContent).toBe('my-idp');
    expect(mounted.el.textContent).not.toContain('Scope');
  });

  it('keeps Scope for an external target no producer reported', () => {
    mounted = render({ scope: 'billing', kind: 'external' });
    expect(reported(mounted.el)).toBeNull();
    expect(mounted.el.textContent).toContain('Scopebilling');
  });
});

describe('TargetEntity conformance (#600 P22)', () => {
  const finding = (code: string, severity: string, contractPath = '', message = 'm') => ({ code, severity, contractPath, message });
  const findings = (items: unknown[]) => ({ count: items.length, total: items.length, truncated: false, items });

  it('every finding names its contract path, or says it names none', () => {
    mounted = render({ findings: findings([finding('PORT_NOT_DECLARED', 'error', 'interfaces[0].port'), finding('PROBE_MISSING', 'warning')]) });
    const paths = [...mounted.el.querySelectorAll('[data-testid="finding-path"]')].map((e) => text(e as HTMLElement));
    expect(paths).toEqual(['interfaces[0].port', 'names no contract path']);
    // A severity is a glyph and a word, never colour alone.
    expect(text(mounted.el.querySelector('.te-f[data-state="err"] .te-f-sev'))).toBe('✕ Error');
  });

  it('groups the findings by code, worst first, each with its count', () => {
    mounted = render({ findings: findings([finding('B', 'warning'), finding('A', 'error'), finding('B', 'warning')]) });
    const segs = [...mounted.el.querySelectorAll('[data-testid="target-finding-codes"] .seg-o')].map((e) => text(e as HTMLElement));
    expect(segs).toEqual(['All3', '✕ A1', '▲ B2']);
  });

  it('pages the findings at ten', () => {
    mounted = render({ findings: findings(Array.from({ length: 25 }, (_, i) => finding(`C${i}`, 'error', `p.${i}`))) });
    expect(mounted.el.querySelectorAll('[data-testid="target-findings"] li')).toHaveLength(10);
  });

  it('shows the coverage as a meter with its words and what could not run', () => {
    mounted = render({ coverage: { evaluated: 5, required: 8 } });
    const cov = mounted.el.querySelector('[data-testid="target-coverage"]') as HTMLElement;
    expect(cov.querySelector('meter')?.getAttribute('aria-label')).toBe('5 of 8 checks evaluated');
    expect(text(cov)).toContain('3 checks could not run');
  });

  it('never says the running digest is the published one while a finding says it differs', () => {
    const rev = { kind: 'revision', key: 'svc@sha256:1', label: 'svc 1.2.0', href: '/fleet/revisions/svc%40sha256%3A1' };
    mounted = render({ linkState: 'exact', revision: rev, identity: { digest: 'sha256:aa' } });
    expect(text(mounted.el.querySelector('[data-testid="target-match"]'))).toContain('the running image digest is the published one');
    unmount(mounted.component);
    mounted = render({ linkState: 'exact', revision: rev, identity: { digest: 'sha256:aa' }, findings: findings([finding('IMAGE_DIGEST_MISMATCH', 'error', 'publish')]) });
    const s = text(mounted.el.querySelector('[data-testid="target-match"]'));
    expect(s).not.toContain('is the published one');
    expect(s).toContain('differs from the published one (IMAGE_DIGEST_MISMATCH)');
  });

  it('banners a stale and a quarantined target with a glyph and a word', () => {
    mounted = render({ stale: true, quarantined: true });
    expect(text(mounted.el.querySelector('[data-testid="target-stale"]'))).toContain('Evidence stale.');
    expect(text(mounted.el.querySelector('[data-testid="target-quarantined"]'))).toMatch(/^✕ Quarantined\./);
  });

  it('links the cluster to its page', () => {
    mounted = render({ cluster: { id: UID, name: 'eu-prod', nameSource: 'context' }, clusterRelation: 'runs-in' });
    expect(fact(mounted.el)?.querySelector('a')?.getAttribute('href')).toBe(`#/fleet/clusters/${UID}`);
  });
});
