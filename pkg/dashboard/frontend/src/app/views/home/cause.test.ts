// The cause of a finding (#600 M15o): its words, its family and the evidence a dependency family draws with versions.
import { describe, it, expect } from 'vitest';
import { causeOf, fixHref, refName, sentenceOf, worstFirst, distinctFindings, CATEGORIES, familyOf } from './cause.ts';

const ent = { key: 'service:billing', kind: 'service', label: 'billing', href: '' } as never;
const succ = { fixKey: 'checks:billing:lifecycle', severity: 'error', category: 'lifecycle', code: 'SUCCESSOR_OUT_OF_RANGE', label: 'billing uses postgresql', summary: "Its range excludes the provider's successor", reason: 'billing accepts postgresql ^16.0.0, which excludes its successor 17.0.0', nextStep: 'Widen the range', nextAction: { verb: 'edit-contract', cli: 'pacto ci' }, service: 'billing', entity: ent, source: 'pacto' } as never;
const edge = (over = {}) => ({ from: { label: 'billing' }, to: { label: 'postgresql' }, relation: 'dependency', declaredClaims: { items: [{ compatibility: '^16.0.0', rangeStatus: 'unknown' }] }, providerLifecycle: { deprecated: '2026-11-01', sunset: '2027-06-30', successor: 'oci://ghcr.io/x/postgresql:17.0.0' }, ...over }) as never;

describe('causeOf', () => {
  it('draws the same finding on two resources once, counting them (cold test 3, C9)', () => {
    const a = { summary: 'Workload does not read its connection Secret', label: 'pay: cache' }, b = { summary: 'Workload does not read its connection Secret', label: 'pay: db' }, c = { summary: 'Other', label: 'x' };
    expect(distinctFindings([a, b, c] as never).map((x) => x.i)).toEqual([0, 2]);
  });

  // cold test 3, C9: a provisioning finding reads as a plain sentence and one fix, never the provider's own words or a timestamp
  // the words come from the API: pkg/finding's catalog sets reason and nextStep (TestProvisioningCaseWords)
  it('says the catalog sentence and fix the API sends, and opens the service builder for a contract edit', () => {
    const it0 = { fixKey: 'checks:pay:provisioning', severity: 'warning', category: 'provisioning', code: 'PROVISIONING_NONCONFORMANT', service: 'pay', label: 'pay: cache in default is Ready', summary: 'Workload does not read its connection Secret', reason: 'The resource is ready, and no workload of pay reads its connection Secret yet: the version that runs does not use it.', nextStep: 'Deliver the version of pay that uses the resource, or map the keys of its Secret in the service builder.', nextAction: { verb: 'edit-contract', cli: 'pacto ci' } } as never;
    const c = causeOf(it0, []);
    expect(c.sentence).toMatch(/no workload of pay reads its connection Secret/);
    expect(c.sentence).not.toMatch(/2026-/);
    expect(c.next).toMatch(/^Deliver /);
    expect(c.fixTo).toBe('#/services/pay?edit=1&focus=pay'); // R4-07: on the part to fix, never bare
  });

  // cold test 11 B2: an invalid contract's Why names the field in the validator's words, and Fix opens that block's field
  it('opens the block and field an invalid contract\'s first error is about', () => {
    const it0 = { fixKey: 'checks:pay:contract', severity: 'error', category: 'invalid', code: 'INVALID_CONTRACT', service: 'pay', label: 'pay 1.10.0', summary: 'Revision contract is invalid',
      reason: 'the contract pay 1.10.0 is not valid at environments[0].file: environment prod: http-route-gw-api.host is contract-tier', field: 'http-route-gw-api.host', nextAction: { verb: 'edit-contract', cli: 'pacto ci' } } as never;
    const c = causeOf(it0, []);
    expect(c.sentence).toContain('http-route-gw-api.host');
    expect(c.fixTo).toBe('#/services/pay?edit=1&focus=http-route-gw-api&field=host');
    expect(fixHref('pay', 'db')).toBe('#/services/pay?edit=1&focus=db');
  });

  it('says the cause in words and keeps the code as secondary text', () => {
    const c = causeOf(succ, []);
    expect(c.sentence, 'a sentence that opens on a service name keeps its case').toBe('billing accepts postgresql ^16.0.0, which excludes its successor 17.0.0.');
    expect(c.code).toBe('SUCCESSOR_OUT_OF_RANGE');
    expect(c.family).toBe('lifecycle');
    expect(c.cli).toBe('pacto ci');
    expect(c.facts).toContainEqual(['Seen by', 'pacto']);
    expect(c.evidence, 'no neighbourhood, nothing drawn').toBeNull();
  });
  it('draws the accepted range, the provider and the successor the range excludes, each with its version', () => {
    const e = causeOf(succ, [edge(), edge({ to: { label: 'redis' } })]).evidence!;
    expect(e.left![0]).toMatchObject({ label: 'billing', edge: { label: 'accepts ^16.0.0' } });
    expect(e.center).toMatchObject({ label: 'postgresql', sub: 'sunset 2027-06-30' });
    expect(causeOf(succ, [edge()]).facts).toContainEqual(['Deprecated since', '2026-11-01']);
    expect(e.right![0]).toMatchObject({ label: 'postgresql 17.0.0', sub: 'outside ^16.0.0', tone: 'err', edge: { label: 'excluded' } });
  });
  it('maps every family the drill knows and orders the worst first', () => {
    expect(new Set(CATEGORIES.map(familyOf))).toEqual(new Set(['lifecycle', 'range', 'ownership', 'compliance', 'readiness', 'health', 'evidence', 'knowledge', 'cluster', 'delivery', 'security']));
    expect(worstFirst([{ severity: 'info' }, { severity: 'error' }, { severity: 'warning' }]).map((i) => i.severity)).toEqual(['error', 'warning', 'info']);
  });
  it('names a successor reference as a reader says it', () => {
    expect(refName('oci://ghcr.io/x/postgresql:17.0.0')).toBe('postgresql 17.0.0');
    expect(refName('oci://ghcr.io/x/pg@sha256:0123456789abcdef0123')).toBe('pg sha256:0123456789ab');
    expect(refName('pg')).toBe('pg');
    expect(sentenceOf('done.')).toBe('Done.');
    expect(sentenceOf('billing-cycles accepts pg ^16', ['billing-cycles'])).toBe('billing-cycles accepts pg ^16.');
    expect(sentenceOf('billing accepts', ['bill']), 'a name that is only a prefix of the first word').toBe('Billing accepts.');
  });
  it('draws an out-of-range dependency from the item fields: the range and each version the fleet holds, no reason parsed', () => {
    const it = { fixKey: 'range:reporting', severity: 'warning', category: 'out-of-range', code: 'DEPENDENCY_RANGE_UNSATISFIED', label: 'x', summary: 's', reason: '', service: 'reporting', entity: ent, accepts: '^2.0.0', providerVersions: ['1.6.2', '1.7.0'], provider: { kind: 'service', key: 'acme/ledger', label: 'ledger', href: '' } } as never;
    const e = causeOf(it, []).evidence!;
    expect(e.left![0]).toMatchObject({ label: 'reporting', edge: { label: 'accepts ^2.0.0' } });
    expect(e.center).toMatchObject({ label: 'ledger', sub: 'range does not fit' });
    expect(e.right!.map((n) => n.label)).toEqual(['ledger 1.6.2', 'ledger 1.7.0']);
    expect(causeOf(it, []).provider).toBe('ledger');
  });
  it('finds the edge of an inferred provider by the key the fleet graph uses and draws the undeclared call', () => {
    const it = { fixKey: 'checks:payments:deps', severity: 'warning', category: 'undeclared', code: 'DEPENDENCY_UNDECLARED', label: 'payments calls audit-log', summary: 's', reason: '', service: 'payments', entity: ent, provider: { kind: 'service', key: 'k8s:ns/Deployment/audit-log', label: 'audit-log', declaration: 'inferred', href: '' } } as never;
    const nb = [{ from: { label: 'payments' }, to: { key: 'k8s:ns/Deployment/audit-log', label: 'audit-log', version: '' }, relation: 'observed' }] as never;
    const e = causeOf(it, nb).evidence!;
    expect(e.left![0].edge).toMatchObject({ label: 'calls, undeclared', style: 'dash' });
    expect(e.center).toMatchObject({ label: 'audit-log', sub: 'inferred, observed calls', tone: 'inferred' });
  });
  it('explains an open advisory: the running revision, the package and the version that fixes it, and what is in force', () => {
    const it = { fixKey: 'checks:payments:security', severity: 'error', category: 'vulnerability', code: 'VULNERABILITY_OPEN', label: 'payments carries CVE-1', summary: 's', reason: 'payments 1.0.0 carries CVE-1 (high) in openssl 3.0.7; 3.0.8 fixes it', service: 'payments', entity: ent, source: 'grype',
      advisory: { id: 'CVE-1', severity: 'high', package: 'openssl', version: '3.0.7', fixedIn: '3.0.8', revision: '1.0.0', exceptions: 2, vex: { notAffected: 1, underInvestigation: 0, affected: 0, fixed: 0 } } } as never;
    const c = causeOf(it, []);
    expect(c.family).toBe('security');
    expect(c.sentence).toBe('payments 1.0.0 carries CVE-1 (high) in openssl 3.0.7; 3.0.8 fixes it.');
    expect(c.evidence!.left![0]).toMatchObject({ label: 'payments 1.0.0', edge: { label: 'carries' } });
    expect(c.evidence!.center).toMatchObject({ label: 'openssl 3.0.7', sub: 'CVE-1, high' });
    expect(c.evidence!.right![0]).toMatchObject({ label: 'openssl 3.0.8', tone: 'ok' });
    expect(c.facts).toContainEqual(['In force on the revision', '2 exceptions and 1 VEX statement, none of them for CVE-1']);
    const nofix = causeOf({ ...(it as object), advisory: { ...(it as { advisory: object }).advisory, fixedIn: '' } } as never, []);
    expect(nofix.evidence!.right![0]).toMatchObject({ label: 'no fixed version', tone: 'unknown' });
    // one item per service (#600 M15r): it reports the worst advisory and how many are open
    expect(c.facts).toContainEqual(['Advisory', 'CVE-1, high']);
    const many = causeOf({ ...(it as object), advisory: { ...(it as { advisory: object }).advisory, open: 4 } } as never, []);
    expect(many.facts).toContainEqual(['Advisory', 'CVE-1, high, the worst of 4 open']);
  });
});

// V16 (RC21): who is asked to fix a finding is one sentence, never 'the 2 owners claim it team'; the drill's next step
// never links back to the page it is on
import { askedToFix } from '../../kit/kit.ts';
import { readFileSync } from 'node:fs';
describe('V16: owner and next step of a cause', () => {
  it('names a team, owners who disagree, contacts only or nobody, in words', () => {
    expect(askedToFix('payments')).toBe('The payments team is asked to fix it.');
    expect(askedToFix('2 owners claim it')).not.toMatch(/owners claim it team/);
    expect(askedToFix('2 owners claim it')).toContain('2 teams claim it');
    expect(askedToFix('declared by contacts only')).toContain('Only contacts');
    expect(askedToFix('')).toContain('names no owner');
  });
  it('every surface says it with askedToFix and the next step is no self-link', () => {
    for (const f of ['src/app/views/home/DrillCause.svelte', 'src/app/data/attention.svelte.ts']) expect(readFileSync(f, 'utf8'), f).toContain('askedToFix(');
    const d = readFileSync('src/app/views/home/DrillCause.svelte', 'utf8');
    expect(d).not.toMatch(/team will be asked/);
    expect(d).not.toMatch(/'unknown'\}\{#if f0\.at\}/);
  });
});

// R6-15 (RC63): a line beside the cause never repeats it
import { restates, addsNumbers } from './cause.ts';
import { it as itC, expect as exC } from 'vitest';
itC('a subtitle that restates the title, and a wait that repeats the figures, are left out', () => {
  exC(restates('Readiness is below its minimum', 'Readiness below minimum')).toBe(true);
  exC(restates('Readiness is below its minimum', 'Interface protocol mismatch')).toBe(false);
  exC(addsNumbers('Readiness scores 50, below its minimum of 80.', 'Readiness 50, minimum 80: Problem, readiness 50 is below min score 80')).toBe(false);
  exC(addsNumbers('Readiness scores 50, below its minimum of 80.', 'Error budget: 12% left')).toBe(true);
  exC(addsNumbers('Anything.', 'Waiting for a person.')).toBe(true);
});
