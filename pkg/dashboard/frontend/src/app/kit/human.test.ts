import { describe, it, expect } from 'vitest';
import { human, humanText, identity, operationName, digest, nameClusters, nameRevisions, gateIdWord } from './human.ts';

// U24 (RC22): one humanizer for codes, enums, keys, ids and identities
describe('human', () => {
  // a command in a sentence reads as the way to it, whole: a dot inside it (an OCI reference) never ends it and leaks its rest
  it.each([
    ['Next: set it; pacto block get oci://ghcr.io/trianalab/pacto/catalog/offerings/http-route:2.2.0 --detail input_schema lists the parameters; fix the values.', 'Next: set it; the command under Ask an agent; fix the values.'],
    ['Fix it, then run pacto block plan --file pacto.yaml again. Done.', 'Fix it (Ask an agent has the command). Done.'],
  ])('%s', (raw, want) => expect(humanText(raw)).toBe(want));
  it.each([
    ['INTERFACE_PROTOCOL_MISMATCH', 'Interface protocol mismatch'], ['READINESS_BELOW_MINIMUM', 'Readiness below minimum'],
    ['ReadinessBelowMinimum', 'Readiness below minimum'], ['notAffected', 'not affected'], ['spec.gates.vulnerabilities', 'gates vulnerabilities'],
    ['oidc:alice@example.com', 'alice@example.com'], ['agent:refunds-agent', 'refunds-agent (agent)'], ['system:serviceaccount:agents:pay-agent', 'pay-agent (agent)'],
    ['payments-restart-50-restart', 'Restart of payments'], ['payments-freeze-42-freeze', 'Freeze of payments'],
    ['payments-service', 'payments-service'], ['Already words.', 'Already words.'], ['GitHub', 'GitHub'],
    // W28 W39: acronyms stay capitals, media types and snake enums read as words
    ['AWS_RDS', 'AWS RDS'], ['issuerURL', 'issuer URL'], ['application/vnd.oci.image.manifest.v1+json', 'OCI image manifest'], ['not_affected', 'not affected'], ['vendor-api', 'vendor API'],
  ])('%s reads %s', (raw, want) => expect(human(raw)).toBe(want));
  it('keeps both sides of on behalf of', () => expect(identity('agent:refunds-agent on behalf of oidc:alice@example.com')).toBe('refunds-agent (agent) on behalf of alice@example.com'));
  it('leaves a name that is no operation', () => expect(operationName('orders-service')).toBe('orders-service'));
  // a member cluster's record names it by its target-snapshot source: its name once a clusters read named it, never the uid
  it('reads a cluster source as the cluster, never its uid', () => {
    const src = 'targets-c2d8a6f0-5e1b-4a73-9c4d-8b2f6e0a1d95';
    expect(operationName(src)).toBe('a member cluster');
    nameClusters([{ uid: 'c2d8a6f0-5e1b-4a73-9c4d-8b2f6e0a1d95', name: 'us-west' }]);
    expect(operationName(src)).toBe('cluster us-west');
  });
  it('names the revision a digest stands for in words, never the digest', () => {
    expect(digest(`Approve sha256:${'a'.repeat(64)}`)).toBe('Approve an unnamed revision');
    expect(digest('Promoted mfa-service@sha256:2ba7ad2a13ac… into prod')).toBe('Promoted mfa-service into prod');
    expect(digest(`the record sha256:${'b'.repeat(64)} does not match the catalog`)).toBe('the record of an unnamed revision does not match the catalog');
    // the version the revision index holds names it
    nameRevisions({ ['sha256:2ba7ad2a13ac' + 'c'.repeat(52)]: '1.4.0', ['sha256:' + 'b'.repeat(64)]: '2.0.0' });
    expect(digest('Promoted mfa-service@sha256:2ba7ad2a13ac… into prod')).toBe('Promoted mfa-service 1.4.0 into prod');
    expect(digest(`the record sha256:${'b'.repeat(64)} does not match the catalog`)).toBe('the record of 2.0.0 does not match the catalog');
  });
});

describe('humanText (the cause renderer, U23)', () => {
  it('reads every code, identity and operation inside a sentence in words', () => {
    expect(humanText('INTERFACE_PROTOCOL_MISMATCH: api speaks grpc, observed by oidc:carol@x.io after payments-restart-50-restart'))
      .toBe('interface protocol mismatch: api speaks grpc, observed by carol@x.io after Restart of payments');
    expect(humanText('Readiness below 80')).toBe('Readiness below 80');
    // R7-10: a compare of a version never published says so, never the server's raw sentence
    expect(humanText('revision "9.9.9" not found in the fleet snapshot')).toBe('there is no published version 9.9.9');
    // W28: a camelCase enum mid-sentence and a media type read as words; a path stays
    expect(humanText('the target is notFound, so its application/vnd.oci.image.manifest.v1+json is missing')).toBe('the target is not found, so its OCI image manifest is missing');
    expect(humanText('openapi.paths stays')).toBe('openapi.paths stays');
  });
});

// V24 (RC22) and R18-38: raw identities, keys and refusal codes the round-2 testers saw read in words
import { opAsk } from './human.ts';
import { refusalSaid, refusalLine } from '../data/refusal.ts';
import { MACHINE } from './vocab.ts';
describe('V24: the forms the testers saw read in words', () => {
  it('a CI identity, an outside system key and a decision type', () => {
    expect(human('repo:acme/payments:ref:refs/heads/main')).toBe('acme/payments (main)');
    expect(human('external/stripe')).toBe('stripe (outside system)');
    expect(human('natsJetstream')).toBe('nats jetstream');
    expect(human('notAffected')).toBe('not affected');
    expect(opAsk('delivery.pacto.trianalab.io/trust', 'audit-log')).toBe('a new signer for audit-log');
    expect(opAsk('delivery.pacto.trianalab.io/adopt', 'stripe')).toBe('adopting stripe');
    expect(opAsk('delivery.pacto.trianalab.io/restore', 'pay')).toBe('the restore of pay');
  });
  it('a switched-off setting names the setting and where it is turned on; no command or key in the line', () => {
    // NotPermitted has no words of its own (R15-fields: it refuses many things), so its message reads, its key as the setting
    const s = refusalSaid({ code: 'NotPermitted', message: 'NotPermitted: break-glass is off in this installation (delivery.breakGlass.enabled)' });
    expect(s.cause + s.next.text).not.toMatch(/breakGlass|NotPermitted/);
    expect(s.cause).toContain('the Emergency access setting');
    const line = refusalLine({ code: 'SomethingOdd', message: 'odd', cli: 'pacto block plan x' });
    expect(line).not.toMatch(/Do it from a terminal|pacto block/);
    for (const [rule, re] of MACHINE) expect(re.test(s.cause + ' ' + s.next.text), rule).toBe(false);
  });
});

// W28 RC22: a refusal's next step names its target and a command never reaches the sentence
describe('W28: refusals name a target and keep commands behind Code', () => {
  it('names the field, the service or what the cause names', () => {
    expect(refusalSaid({ code: 'Odd', message: 'bad value', path: 'spec.minScore' }).next.text).toBe('Correct min score, then try again');
    expect(refusalSaid({ code: 'Odd', message: 'bad value', subject: 'service:orders' }).next).toMatchObject({ text: 'Open orders and correct what the cause names', href: '#/services/orders' });
    expect(refusalLine({ code: 'Odd', message: 'bad' })).not.toMatch(/Correct it and try again/);
  });
  it('moves a command the message names behind Code', () => {
    // R15-fields: the command is the refusal's served cli, never taken out of the words; the sentence names the CLI
    const s = refusalSaid({ code: 'Odd', message: 'The cluster is unknown; run pacto cluster list to see them', cli: 'pacto cluster list' });
    expect(s.cause).not.toMatch(/pacto /);
    expect(s.next.cli).toBe('pacto cluster list');
  });
});

// R4-25 (RC22): the raw forms round 4 met read in words
import { humanText as ht } from './human.ts';
import { humanValue, keyWords } from '../../lib/settings.ts';
describe('R4-25: contract paths, values paths, cluster keys, durations and setting names', () => {
  it('reads each in words', () => {
    expect(ht('changed openapi.paths[/status] and openapi.paths[/pay].post')).toBe('changed the /status endpoint and the POST /pay endpoint');
    expect(ht('it sets values.regions')).toBe('it sets the regions value');
    expect(ht('Found running k8s:5b0c6c3e/orders')).toBe('Found running orders');
    expect(ht('seen by k8s:5b0c6c3e')).toBe('seen by a cluster');
    expect(ht('expires after 168h')).toBe('expires after 7 days');
    expect([humanValue('168h'), humanValue('90m'), humanValue('eu-west-1'), humanValue('30s')]).toEqual(['7 days', '1 hour 30 minutes', 'eu-west-1', '30 seconds']);
    expect([keyWords('dashboard.auth.oidc.issuerURL'), keyWords('delivery.breakGlass.windowMinutes'), keyWords('replicaCount')]).toEqual(['Issuer URL', 'Window minutes', 'Replica count']);
  });
});

// R5-22 (RC22): a who-approves level inside a server message reads in the Stage's own words, never its enum
it('names who-approves levels in words (R5-22)', () => {
  expect(humanText('lowering pay-agent from autonomous to auto-nonbreaking needs no approval')).toBe('lowering pay-agent from "everything goes on its own" to "safe changes go on their own" needs no approval');
  expect(humanText('the target is notFound')).toBe('the target is not found');
  expect(humanText('NON_COMPLIANT in prod')).toBe('non compliant in prod');
  expect(human('application/vnd.openvex+jsons'), 'never Openvexs').toBe('OpenVEX statements');
});

// R6-15 (RC22): a one-word enum the server sends (a check's UNKNOWN state) reads as a word in a drill's subtitle
import { human as hu } from './human.ts';
import { it as itH, expect as exH } from 'vitest';
itH('a one-word enum reads as a word, a protocol acronym stays', () => {
  exH(hu('UNKNOWN')).toBe('Unknown');
  exH(hu('PENDING')).toBe('Pending');
  exH(hu('HTTPS')).toBe('HTTPS');
  exH(hu('GRPC')).toBe('GRPC');
});

// R10-23 (RC22): the one humanizer reads every raw form the round 10 testers saw in words: a gate id, a camelCase error
// token, a CI identity, a config key, a digest, and Unknown mid-phrase in lower case
describe('round 10 raw forms (R10-23, R10-36)', () => {
  it('reads each in words', () => {
    expect(human('pacto.errorbudget')).toBe('Error budget');
    expect(human('pacto.readiness')).toBe('Readiness minimum');
    expect(human('pacto.provisionTarget')).toBe('Provision target');
    expect(human('pacto.yaml')).toBe('pacto.yaml');
    expect(gateIdWord('person')).toBe('Approval');
    expect(human('notFound')).toBe('not found');
    expect(human('repo:acme/payments:ref:refs/heads/main')).toBe('acme/payments (main)');
    expect(human('dashboard.auth.oidc.issuerURL')).toBe('OIDC issuer URL');
    expect(humanText('held by pacto.errorbudget: the budget is low')).toBe('held by Error budget: the budget is low');
    expect(humanText('the target is notFound')).toBe('the target is not found');
    expect(humanText('readiness Unknown, signer Unknown')).toBe('readiness unknown, signer unknown');
    expect(humanText('Unknown at the start stays')).toBe('Unknown at the start stays');
  });
});
