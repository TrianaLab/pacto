import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import SecSection from './SecSection.svelte';
import { securityOf, type Security } from '../../data/api/entity.ts';
import { serveFacts, settle } from '../../data/facts.testkit.ts';

const sec = (over: Partial<Security> = {}): Security => ({ version: '1.4.0', status: 'scanned', reason: '', packages: 3, format: 'SPDX', open: { critical: 1, high: 0, medium: 0, low: 0, unknown: 0 }, notAffected: 0, exceptions: 0, lastScan: '2026-11-20T10:00:00Z', scanner: 'grype 0.84.0', sbomRef: '', findings: [{ id: 'CVE-2026-0002', pkg: 'lodash', version: '4.17.20', sev: 'critical', fix: '4.17.21' }], ...over });
let app: Record<string, unknown> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
const draw = (props: Record<string, unknown>) => { app = mount(SecSection, { target: document.body, props: { name: 'svc', sbom: null, ...props } }); flushSync(); return document.body.textContent ?? ''; };

describe('the service Security section (D-15.11)', () => {
  it('counts the open vulnerabilities by severity from the evidence', () => {
    const t = draw({ sec: sec() });
    expect(t).toContain('1 critical');
    expect(t).not.toContain('vulnerabilities unknown');
    // the severity strip and the package each open one is in, linking its advisory
    expect(document.querySelector('.sev-strip')!.getAttribute('aria-label')).toBe('Critical 1, High 0, Medium 0, Low 0');
    expect(t).toContain('Packages with an advisory');
  });
  it('says no package has an open advisory when the scan finds none', () => {
    expect(draw({ sec: sec({ open: { critical: 0, high: 0, medium: 0, low: 0, unknown: 0 }, findings: [] }) })).toContain('No package in the last scan has an open advisory');
  });
  it('reads unknown with its reason, never safe, when the scan is missing', () => {
    const t = draw({ sec: sec({ status: 'unknown', reason: 'notScanned', open: { critical: 0, high: 0, medium: 0, low: 0, unknown: 0 } }) });
    expect(t).toContain('vulnerabilities unknown (notScanned)');
    expect(t).not.toContain('no open vulnerabilities');
  });
  it('says Unknown: no SBOM for an image with nothing attached', () => {
    expect(draw({ sec: sec({ status: 'unknown', reason: 'noSbom' }) })).toContain('Unknown: no SBOM');
  });
  it('links its exceptions to the Security lens, rescans with pacto ci scan and shows the SBOM licences (M15l)', async () => {
    // the licence bars are the served sbom.licences rows (RC12)
    serveFacts({ 'sbom.licences': { total: 2, known: true, rows: ['MIT: 2', 'Apache-2.0: 1'], unit: 'licence' } });
    const t = draw({ name: 'pay', sec: sec({ exceptions: 2 }), sbom: { format: 'SPDX', packages: 3, licenses: [{ id: 'MIT', n: 2 }, { id: 'Apache-2.0', n: 1 }], other: 0 } });
    const a = document.querySelector<HTMLAnchorElement>('[data-secexc]')!;
    expect(a.textContent).toBe('2 covered by an exception');
    expect(a.getAttribute('href')).toBe('#/?show=all&lens=security&exc=pay');
    expect(t).toContain('pacto ci scan');
    expect(t).not.toContain('pacto ci --publish');
    expect(t).toContain('Licences');
    await settle();
    expect(document.querySelector('ol.bars')!.textContent).toContain('MIT');
  });
  it('picks the worst running revision, else the newest', () => {
    const s = (v: string, critical: number) => ({ revision: { key: v, version: v }, security: { status: 'scanned', packages: 1, open: { critical, high: 0, medium: 0, low: 0, unknown: 0 }, vex: { notAffected: 0, underInvestigation: 0, affected: 0, fixed: 0 }, exceptions: 0, untrusted: 0 } });
    expect(securityOf({ security: { running: [s('1.0.0', 2)], runningTotal: 1, newest: s('1.1.0', 0) } } as never)?.version).toBe('1.0.0');
    expect(securityOf({ security: { running: [], runningTotal: 0, newest: s('1.1.0', 0) } } as never)?.version).toBe('1.1.0');
    expect(securityOf({} as never)).toBeNull();
  });
});
