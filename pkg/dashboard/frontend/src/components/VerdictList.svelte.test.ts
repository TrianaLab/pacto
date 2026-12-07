import { describe, it, expect } from 'vitest';
import { mount, unmount } from 'svelte';
// @ts-expect-error — Svelte component has no declaration file
import VerdictList from './VerdictList.svelte';

describe('VerdictList', () => {
  it('folds the cause of a verdict that could not complete a call into its proof', () => {
    const target = document.createElement('div');
    document.body.appendChild(target);
    const c = mount(VerdictList, { target, props: { verdicts: [{ gate: 'health', phase: 'verify', result: 'Unknown',
      message: "reading spans from Mira: the call failed; the verdict's cause says why", cause: 'dial tcp 10.0.0.1:5000: connect: connection refused' }] } });
    const cause = target.querySelector('[data-testid="verdict-cause"]');
    expect(cause?.textContent).toBe('Cause: dial tcp 10.0.0.1:5000: connect: connection refused');
    expect(cause?.closest('details')).not.toBeNull();
    expect(target.querySelector('.vl-msg')?.textContent).not.toContain('10.0.0.1');
    unmount(c);
    target.remove();
  });

  it('shows the objects and refusals of a pacto.manifests verdict', () => {
    const target = document.createElement('div');
    document.body.appendChild(target);
    const c = mount(VerdictList, { target, props: { verdicts: [{ gate: 'pacto.manifests', phase: 'pre', result: 'Fail',
      message: 'the version reaches outside payments: ClusterRoleBinding orders-admin is cluster-scoped',
      citation: { artifact: 'manifests', objects: 'Deployment orders, ClusterRoleBinding orders-admin', refused: 'ClusterRoleBinding orders-admin is cluster-scoped' } }] } });
    expect(target.querySelector('strong')?.textContent).toBe('Objects stay in the Stage namespace');
    const proof = [...target.querySelectorAll('.vl-cite dt')].map((dt) => [dt.textContent, dt.nextElementSibling?.textContent]);
    expect(proof).toContainEqual(['objects', 'Deployment orders, ClusterRoleBinding orders-admin']);
    expect(proof).toContainEqual(['refused', 'ClusterRoleBinding orders-admin is cluster-scoped']);
    unmount(c);
    target.remove();
  });

  it('shows the code and missing checks of a pacto.readiness verdict', () => {
    const target = document.createElement('div');
    document.body.appendChild(target);
    const c = mount(VerdictList, { target, props: { verdicts: [{ gate: 'pacto.readiness', phase: 'pre', result: 'Fail',
      message: 'readiness 70 is below minScore 90 (missing: load-test)',
      citation: { code: 'READINESS_BELOW_MINIMUM', score: '70', minScore: '90', missing: 'load-test', provenance: 'declared' } },
    { gate: 'pacto.diff', phase: 'pre', result: 'Pass', citation: { classification: 'NON_BREAKING' } }] } });
    expect(target.querySelector('strong')?.textContent).toBe('Production readiness');
    // The code is in the head, visible with the Proof still folded; the
    // declared provenance is its tooltip, never a chip.
    const codes = target.querySelectorAll('[data-testid="verdict-code"]');
    expect(codes).toHaveLength(1);
    expect(codes[0].closest('.vl-head')).not.toBeNull();
    expect(codes[0].closest('details')).toBeNull();
    expect(codes[0].textContent).toBe('READINESS_BELOW_MINIMUM');
    expect(codes[0].getAttribute('title')).toContain('Declared in the contract');
    expect(target.querySelector('[data-testid="verdict-chip"]')).toBeNull();
    expect(target.querySelector('.vl-msg')?.textContent).toContain('missing: load-test');
    const proof = [...target.querySelectorAll('.vl-cite dt')].map((dt) => [dt.textContent, dt.nextElementSibling?.textContent]);
    expect(proof).toContainEqual(['missing', 'load-test']);
    unmount(c);
    target.remove();
  });

  it('TestVerdictListValuesLine: says which values file of this version a pacto.manifests verdict applies', () => {
    const target = document.createElement('div');
    document.body.appendChild(target);
    const digest = 'sha256:' + '5'.repeat(64);
    const c = mount(VerdictList, { target, props: { verdicts: [{ gate: 'pacto.manifests', phase: 'pre', result: 'Pass', message: 'the objects stay in production',
      citation: { artifact: 'chart', valuesFile: 'values-production.yaml', valuesDigest: digest } }, { gate: 'pacto.diff', phase: 'pre', result: 'Pass', citation: { valuesFile: 'x.yaml' } }] } });
    const lines = target.querySelectorAll('[data-testid="verdict-values"]');
    expect(lines).toHaveLength(1);
    expect(lines[0].textContent?.replace(/\s+/g, ' ')).toContain('Applies values-production.yaml from this version, digest ');
    expect(lines[0].querySelector('bdi')?.getAttribute('title')).toBe('values-production.yaml');
    expect(lines[0].querySelector('button.dt-id')?.getAttribute('title')).toBe(`${digest} (click to copy)`);
    // The line says them, so the proof does not repeat them.
    const proof = [...target.querySelectorAll('.vl-cite dt')].map((dt) => dt.textContent);
    expect(proof).toEqual(['artifact']);
    unmount(c);
    target.remove();
  });
});
