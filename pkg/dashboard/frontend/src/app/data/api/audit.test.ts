// The Audit log vocabulary is one table (frontend-01): every kind Pacto stores reads as one word and links one page, the
// way the Audit log page says it; the catalog's copy got settings and data-source events wrong.
import { describe, it, expect } from 'vitest';
import { kindWord, audObjHref, audWhen, proposalHref, audVer } from './audit.ts';

const ev = (kind: string, object = 'x', repository = 'r') => ({ kind, object, repository, digest: 'sha256:d', time: '2026-12-08T10:00:00Z', registry: 'reg' }) as never;
describe('the Audit log vocabulary', () => {
  it('names the version an event is about, never the action a record appends to its tag', () => {
    expect(['0.2.0-refused', '0.2.0-approved-prod', '1.4.0-signed', '2.1.3-today', '1.0.0-rc.1', '2.2.1', undefined].map((t) => audVer({ tags: t ? [t] : [] })))
      .toEqual(['0.2.0', '0.2.0', '1.4.0', '2.1.3', '1.0.0-rc.1', '2.2.1', '']);
  });
  it('words and links every kind Pacto stores', () => {
    const rows: [string, string, string][] = [
      ['application/vnd.pacto.bundle.v1+tar', 'contract', '#/services/x/contract'],
      ['application/vnd.pacto.block.offering.v1', 'block · offering', '#/offerings/x'],
      ['application/vnd.pacto.block.golden-path.v1', 'block · golden path', '#/services/x'],
      ['application/vnd.pacto.block.ladder.v1', 'block · ladder', '#/services/x'],
      ['application/vnd.pacto.decision.v1', 'decision', '#/services/x'],
      ['application/vnd.pacto.conformance.v1', 'evidence', '#/services/x'],
      ['application/vnd.dev.sigstore.bundle.v0.3+json', 'signature', '#/services/x'],
      ['application/vnd.pacto.settings.v1', 'settings', '#/settings'],
      ['application/vnd.cncf.helm.chart.content.v1.tar+gzip', 'installation chart', '#/settings'],
      ['application/vnd.pacto.source.v1', 'data source', '#/sources/x'],
      ['application/vnd.cyclonedx+json', 'SBOM', '#/services/x'],
      ['application/sarif+json', 'scan', '#/services/x'],
      ['application/vnd.openvex+json', 'VEX statement', '#/services/x'],
      ['application/vnd.pacto.run.v1', 'run record', '#/services/x'],
      ['application/vnd.oci.image.manifest.v1+json', 'image', '#/services/x'],
      ['text/plain', 'text/plain', '#/services/x'],
    ];
    expect(rows.map(([k]) => [k, kindWord(k), audObjHref(ev(k))])).toEqual(rows);
  });
  it('links a settings referrer to its record and an event with no object to the log', () => {
    expect(audObjHref(ev('application/vnd.dev.sigstore.bundle.v0.3+json', 'x', 'acme/pacto-settings'))).toBe('#/audit?view=chain&focus=sha256%3Ad');
    expect(audObjHref(ev('application/vnd.pacto.bundle.v1+tar', ''))).toBe('#/audit');
  });
  it('opens a proposed contract on its service\'s Changes by reference, and nothing else', () => {
    const p = { ...(ev('application/vnd.pacto.bundle.v1+tar', 'payments-api', 'acme/payments-api') as object), action: 'proposed' } as never;
    expect(proposalHref(p)).toBe('#/services/payments-api/changes?proposal=oci%3A%2F%2Freg%2Facme%2Fpayments-api%40sha256%3Ad');
    expect(proposalHref({ ...(p as object), subject: 'sha256:s' } as never)).toBe('');
    expect(proposalHref({ ...(p as object), action: 'published' } as never)).toBe('');
    expect(proposalHref({ ...(p as object), kind: 'application/vnd.pacto.decision.v1' } as never)).toBe('');
  });
  it('says when on the reader clock with its zone', () => {
    expect(audWhen('2026-12-08T10:00:00Z'), 'as every page writes a time, with no zone of its own (r5 M10)').toMatch(/^2026-12-08 \d\d:00$/);
    expect(audWhen('not a time')).toBe('not a time');
  });
});

describe('outside a plan', () => {
  it('reads a change recorder action in plain words and names where it was seen', async () => {
    const { actWord, outsidePlan, audWhere } = await import('./audit.ts');
    expect(outsidePlan('outsidePlanApplied')).toBe(true);
    expect(outsidePlan('approved')).toBe(false);
    expect(actWord('outsidePlanApplied')).toBe('changed');
    expect(actWord('outsidePlanAttempted')).toBe('tried a change');
    expect(actWord('outsidePlanSomethingNew')).toBe('changed');
    expect(audWhere({ environment: 'prod', cluster: 'eu-prod' })).toBe('prod on eu-prod');
    expect(audWhere({ cluster: 'eu-prod' })).toBe('on eu-prod');
    expect(audWhere({ environment: 'prod' })).toBe('prod');
  });
});
