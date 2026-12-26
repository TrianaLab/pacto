// The Audit log vocabulary is one table (frontend-01): every kind Pacto stores reads as one word and links one page, the
// way the Audit log page says it; the catalog's copy got settings and data-source events wrong.
import { describe, it, expect } from 'vitest';
import { kindWord, audObjHref, audWhen, proposalHref, audVer, audObject, AUD_SEARCH_COVERS, audOutcome } from './audit.ts';
import { readFileSync } from 'node:fs';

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
    expect(audObjHref(ev('application/vnd.dev.sigstore.bundle.v0.3+json', 'x', 'acme/pacto-settings'))).toBe('#/audit?view=chain&focus=sha256%3Ad&show=all');
    expect(audObjHref(ev('application/vnd.pacto.bundle.v1+tar', ''))).toBe('#/audit');
    expect(audObjHref(ev('application/vnd.pacto.conformance.v1+json', 'vc-pr-482', 'platform/clusters/vc-pr-482')), 'a cluster is no service').toBe('#/audit?view=chain&focus=sha256%3Ad&show=all');
  });
  it('opens a proposed contract on its service\'s Changes by reference, and nothing else', () => {
    const p = { ...(ev('application/vnd.pacto.bundle.v1+tar', 'payments-api', 'acme/payments-api') as object), action: 'proposed' } as never;
    expect(proposalHref(p)).toBe('#/services/payments-api/changes?proposal=oci%3A%2F%2Freg%2Facme%2Fpayments-api%40sha256%3Ad');
    expect(proposalHref({ ...(p as object), subject: 'sha256:s' } as never)).toBe('');
    expect(proposalHref({ ...(p as object), action: 'published' } as never)).toBe('');
    expect(proposalHref({ ...(p as object), kind: 'application/vnd.pacto.decision.v1' } as never)).toBe('');
  });
  it('says when on the reader clock with its zone', () => {
    expect(audWhen('2026-12-08T10:00:00Z'), 'as every page writes a time, with its zone named (R12-37)').toMatch(/^2026-12-08 \d\d:00 \S+/);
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

// U38 (RC33): a promotion links the approval behind it, and an approval the promotion it let through
import { sameDecision } from './audit.ts';
describe('sameDecision', () => {
  const D = 'application/vnd.pacto.decision.v1+json';
  const ev = (digest: string, action: string, subject = 'sha256:pub', kind = D, time = '2026-11-23T0' + digest.slice(-1) + ':00:00Z') => ({ digest, action, subject, kind, time });
  const all = [ev('d3', 'promoted'), ev('d1', 'approved'), ev('d2', 'signed', 'sha256:pub', 'application/vnd.dev.cosign'), ev('d4', 'approved', 'sha256:other')];
  it('lists the other decisions on the same version, oldest first, and nothing for a non-decision', () => {
    expect(sameDecision(all[0], all).map((x) => x.digest)).toEqual(['d1']);
    expect(sameDecision(all[1], all).map((x) => x.digest)).toEqual(['d3']);
    expect(sameDecision(all[2], all)).toEqual([]);
  });
});

describe('audObject', () => {
  it('names a cluster UUID in an object by its first 8 hex', () => {
    expect(audObject({ object: 'catalog-9f1c4e2a-3b7d-4e19-a2c5-6d8f0b1e7a34', repository: '' })).toBe('catalog-9f1c4e2a');
  });
});

// round 3 W10: a gate document's tag reads as its revision, never 'vuln vuln-5'
import { audVer as audV } from './audit.ts';
import { it as itA, expect as exA } from 'vitest';
itA('W10: audVer reads <object>-<n> as a revision', () => {
  exA(audV({ tags: ['vuln-5'], object: 'vuln' })).toBe('revision 5');
  exA(audV({ tags: ['1.2.0-approved'], object: 'pay' })).toBe('1.2.0');
  exA(audV({ tags: ['readiness-6'], object: 'readiness' })).toBe('revision 6');
  // a record name is never read as a version
  exA(audV({ tags: ['run-0012-promoted'], object: 'pay' })).toBe('');
  exA(audV({ tags: ['latest'] })).toBe('');
});

// round 3 W10: a promotion that names its approval as its subject links it, and the approval links back
import { sameDecision as sd } from './audit.ts';
import { it as itW10, expect as expectW10 } from 'vitest';
itW10('W10: a promotion and the approval it names are one decision, read from either side', () => {
  const K = 'application/vnd.pacto.decision.v1+json';
  const ap = { kind: K, digest: 'sha256:a', time: '2026-11-09T09:50:00Z' }, pr = { kind: K, digest: 'sha256:p', subject: 'sha256:a', time: '2026-11-09T10:00:00Z' };
  const other = { kind: K, digest: 'sha256:o', subject: 'sha256:z', time: '2026-11-09T10:00:00Z' };
  expectW10(sd(pr, [ap, pr, other]).map((x) => x.digest)).toEqual(['sha256:a']);
  expectW10(sd(ap, [ap, pr, other]).map((x) => x.digest)).toEqual(['sha256:p']);
});

// R4-18 (RC33): every operation type Pacto records418 reads as a verb in a row's sentence, never its bare id
import { readFileSync as rfs418, readdirSync as rds418 } from 'node:fs';
import { join as pj418 } from 'node:path';
import { actWord as aw418 } from './audit.ts';
import { it as itR418, expect as exR418 } from 'vitest';
itR418('every delivery operation type reads as a verb', () => {
  const dir = pj418(__dirname, '../../../../../../../pkg/delivery');
  const types = [...new Set(rds418(dir).filter((f) => f.endsWith('.go') && !f.endsWith('_test.go')).flatMap((f) => [...rfs418(pj418(dir, f), 'utf8').matchAll(/\bType\w*\s*=\s*"delivery\.pacto\.trianalab\.io\/([a-z-]+)"/g)].map((m) => m[1])))];
  exR418(types.length).toBeGreaterThan(15);
  for (const t of types) exR418(aw418(t), t).not.toBe(t);
});

// R5-16 (RC33): a referrer is drawn under the chain of the artifact it refers to, never under another object that shares
// its repository
import { chainObjs } from './audit.ts';
import { it as itC, expect as exC } from 'vitest';
itC('groups each referrer under its subject\'s object', () => {
  const ev = (o: Partial<import('./audit.ts').AuditEvent>) => ({ registry: 'r', repository: 'story/approvals', kind: 'k', time: '2026-01-01T00:00:00Z', digest: '', verdict: 'verified', ...o }) as never;
  const objs = chainObjs([
    ev({ digest: 'sha256:a', object: 'billing-cycles', time: '2026-01-01T00:00:01Z' }),
    ev({ digest: 'sha256:b', object: 'clickstream-collector', time: '2026-01-01T00:00:02Z' }),
    ev({ digest: 'sha256:c', subject: 'sha256:b', object: '', time: '2026-01-01T00:00:03Z' }),
    ev({ digest: 'sha256:d', subject: 'sha256:a', object: '', time: '2026-01-01T00:00:04Z' }),
  ]);
  const of = (n: string) => objs.find((o) => o.name === n)!;
  exC(of('billing-cycles').refs.map((e) => e.digest)).toEqual(['sha256:d']);
  exC(of('clickstream-collector').refs.map((e) => e.digest)).toEqual(['sha256:c']);
});

// R12-12 (RC60): the page says what its search looked through in the words the server searches by
describe('the Audit search', () => {
  it('names what it covers as pkg/auditlog MatchCovers does', () => {
    const go = readFileSync(`${process.cwd()}/../../auditlog/auditlog.go`, 'utf8');
    expect(go).toContain(`const MatchCovers = "${AUD_SEARCH_COVERS}"`);
    expect(AUD_SEARCH_COVERS).toContain('who did it');
  });
  it('a record of an operation that did not succeed says how it ended, the word its run reads (R14-12)', () => {
    expect(['Succeeded', 'Witnessed', '', undefined].map((o) => audOutcome({ outcome: o }))).toEqual(['', '', '', '']);
    expect(['Failed', 'Rejected', 'Cancelled', 'Expired'].map((o) => audOutcome({ outcome: o }))).toEqual(['failed', 'refused', 'cancelled', 'expired']);
  });
});
