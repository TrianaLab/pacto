// The Audit log vocabulary is one table (frontend-01): every kind Pacto stores reads as one word and links one page, the
// way the Audit log page says it; the catalog's copy got settings and data-source events wrong.
import { describe, it, expect } from 'vitest';
import { kindWord, audObjHref, audWhen, proposalHref, audVer, audObject, AUD_SEARCH_COVERS, audOutcome } from './audit.ts';
import { readFileSync } from 'node:fs';

const ev = (kind: string, object = 'x', repository = 'r') => ({ kind, object, repository, digest: 'sha256:d', time: '2026-12-08T10:00:00Z', registry: 'reg' }) as never;
describe('the Audit log vocabulary', () => {
  // R15-fields: the rule is the server's (auditlog.VersionOf, TestVersionOf); a row reads the served version, never its tag
  it('names the version the server serves on the event, never one parsed from its tag', () => {
    expect(audVer({ version: '0.2.0' })).toBe('0.2.0');
    expect(audVer({})).toBe('');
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
      ['application/vnd.pacto.source.v1', 'data source', '#/build/path/sources/x'],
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
    expect(audObjHref(ev('application/vnd.pacto.conformance.v1+json', 'vc-pr-482', 'platform/clusters/vc-pr-482')), 'a cluster is no service').toBe('#/audit?view=chain&focus=sha256%3Ad');
    const mesh = 'mesh-9f1c4e2a-3b7d-4e19-a2c5-6d8f0b1e7a34';
    // root review 18, item 14: what the object is comes from the server (objectKind, read from the fleet's sources), never
    // from the shape of its name: the same name with no served kind is linked as any other name
    expect(audObjHref({ ...(ev('application/vnd.pacto.decision.v1+json', mesh, 'platform/sources/' + mesh) as object), objectKind: 'source' } as never), 'a member\'s source is no service').toBe(`#/build/path/sources/${mesh}`);
    expect(audObjHref({ ...(ev('application/vnd.pacto.decision.v1+json', 'targets-x', 'platform/targets') as object), objectKind: 'cluster' } as never)).toBe('#/build/path/clusters');
    expect(audObjHref(ev('application/vnd.pacto.decision.v1+json', mesh, 'platform/sources/' + mesh))).toBe(`#/services/${mesh}`);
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
    const { outsidePlan, audWhere } = await import('./audit.ts');
    expect(outsidePlan('outsidePlanApplied')).toBe(true);
    expect(outsidePlan('approved')).toBe(false);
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

// R4-18 (RC33): an action value reads in the words the server served for it (facets.actions[].words, auditlog.Words);
// every operation type reading as a verb is held in Go (pkg/auditlog TestEveryComputedActionReadsAsWords)
import { actionWords as aw418 } from './audit.ts';
import { it as itR418, expect as exR418 } from 'vitest';
itR418('an action value reads as the served words', () => {
  const w = aw418({ facets: { actions: [{ value: 'autonomy', count: 1, words: 'set who approves' }] } } as never);
  exR418(w('autonomy')).toBe('set who approves');
  exR418(w('unserved'), 'a value the page names no words for reads as written').toBe('unserved');
  exR418(aw418(null)('autonomy')).toBe('autonomy');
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
