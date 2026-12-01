import { describe, it, expect } from 'vitest';
import { PRODUCERS_TITLE, stateChip, installText, identityLine, policyState, refLabel, offeringProducers, rendersOnWords } from './producers.ts';
import type { ProducerList } from './api.ts';

type Producer = NonNullable<ProducerList['producers']>[number];
type Cluster = NonNullable<Producer['clusters']>[number];

const ref = (name: string, v: string) => `oci://demo.pacto.local/platform/producers/${name}:${v}@sha256:4b2a9c1e${'0'.repeat(56)}`;
const cluster = (member: string, state: Cluster['state'], extra: Partial<Cluster> = {}): Cluster =>
  ({ member, state, next: `pacto block get ${ref('provider-aws', '1.14.0')} --detail install --cluster ${member}`, prompt: `Producer provider-aws 1.14.0 installs on ${member}.`, ...extra });
const aws: Producer = { ref: ref('provider-aws', '1.14.0'), name: 'provider-aws', version: '1.14.0', type: 'provider', usedBy: ['postgresql'],
  clusters: [cluster('hub', 'installed'), cluster('eu-prod', 'missing', { needed: true, code: 'ProducerNotInstalled' })] };
const list: ProducerList = { level: 'govern', asOf: '', completeness: 'complete', producers: [aws],
  offerings: [{ offering: 'postgresql', rendersOn: 'workload', producers: [{ environment: 'test', producer: ref('cloudnative-pg', '0.23.0') }, { environment: 'prod', producer: aws.ref }] }] };

describe('stateChip', () => {
  it('names the cluster and its state, needed only when it lacks the producer', () => {
    expect(stateChip(aws.clusters![0])).toBe('hub: installed');
    expect(stateChip(aws.clusters![1])).toBe('eu-prod: missing, needed');
    expect(stateChip(cluster('us-west', 'unread', { needed: true }))).toBe('us-west: not read, needed');
    expect(stateChip(cluster('hub', 'installed', { needed: true }))).toBe('hub: installed');
  });
});

describe('installText', () => {
  const eu = aws.clusters![1];
  it('says what installing takes at each level', () => {
    expect(installText('platform', aws, eu)).toBe('Once provider-aws 1.14.0 is published the producer installer installs it on eu-prod; plan it with pacto block plan producer/provider-aws');
    expect(installText('govern', aws, eu)).toBe(`Apply the manifests this prints on eu-prod with that cluster's own credentials: ${eu.next}`);
    expect(installText('observe', aws, eu)).toBe(eu.prompt);
  });
  it('never renders a credential', () => {
    for (const l of ['platform', 'govern', 'observe'] as const) expect(installText(l, aws, eu)).not.toMatch(/secret|password|token|AKIA/i);
  });
});

describe('cloud identity', () => {
  const id = { cloud: 'aws', source: 'IRSA', principal: 'arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod', providerConfig: '', check: '' };
  it('reads cloud, source and principal, never a secret reference', () => {
    expect(identityLine(id)).toBe('aws IRSA arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod');
    expect(identityLine({ ...id, principal: undefined })).toBe('aws IRSA');
  });
  it('says an unknown kind leaves no policy and fails the check', () => {
    expect(policyState(id)).toBe('Generated from the offerings that use it');
    expect(policyState({ ...id, unknown: ['a/A', 'b/B'] })).toBe('No policy: no action row for a/A and b/B, so the check fails');
  });
});

describe('offering producers', () => {
  it('lists the producer per environment with a short digest', () => {
    expect(offeringProducers(list, 'postgresql')).toEqual([
      { environment: 'test', label: 'cloudnative-pg 0.23.0 · 4b2a9c1e', ref: ref('cloudnative-pg', '0.23.0') },
      { environment: 'prod', label: 'provider-aws 1.14.0 · 4b2a9c1e', ref: aws.ref }]);
    expect(offeringProducers(list, 'redis')).toEqual([]);
    expect(offeringProducers({ ...list, offerings: null }, 'postgresql')).toEqual([]);
    expect(refLabel('oci://r/platform/producers/p:1.0.0')).toBe('p 1.0.0');
  });
  it('says where claims render', () => {
    expect(rendersOnWords('workload')).toBe('renders on the workload cluster');
    expect(rendersOnWords('control-plane')).toBe('renders on the control plane');
  });
});

describe('copy', () => {
  const words = [PRODUCERS_TITLE, policyState({ cloud: 'aws', source: 'IRSA', providerConfig: '', check: '', unknown: ['a/A', 'b/B', 'c/C'] }),
    installText('govern', aws, aws.clusters![1]), installText('platform', aws, aws.clusters![1])];
  it('says what makes it in the UI', () => expect(PRODUCERS_TITLE).toBe('What makes it'));
  it('uses no serial comma', () => { for (const w of words) expect(w).not.toMatch(/, (and|or) /); });
});
