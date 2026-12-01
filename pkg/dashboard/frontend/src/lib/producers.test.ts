import { describe, it, expect } from 'vitest';
import { PRODUCERS_TITLE, stateChip, installText, identityLine, policyState, refLabel, offeringProducers, rendersOnWords } from './producers.ts';
import type { BlockDetail, InstallDetail } from './api.ts';

type Cluster = NonNullable<InstallDetail['clusters']>[number];
type Identity = NonNullable<Cluster['identity']>;

const ref = (name: string, v: string) => `oci://demo.pacto.local/platform/producers/${name}:${v}@sha256:4b2a9c1e${'0'.repeat(56)}`;
const cluster = (member: string, state: Cluster['state'], extra: Partial<Cluster> = {}): Cluster =>
  ({ member, state, next: `pacto block get ${ref('provider-aws', '1.14.0')} --detail install --cluster ${member}`, prompt: `Producer provider-aws 1.14.0 installs on ${member}.`, ...extra });
const detail = (level: InstallDetail['level']): InstallDetail => ({ producer: ref('provider-aws', '1.14.0'), name: 'provider-aws', version: '1.14.0', type: 'provider',
  usedBy: ['postgresql'], level, asOf: '', completeness: 'complete',
  clusters: [cluster('hub', 'installed'), cluster('eu-prod', 'missing', { code: 'ProducerNotInstalled' })] });
const id: Identity = { cloud: 'aws', source: 'IRSA', principal: 'arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod', member: 'eu-prod', providerConfig: '', check: '',
  snippets: { Terraform: '', CLI: '', Export: '' } };

describe('stateChip', () => {
  it('names the cluster and its state; an unread inventory is never installed', () => {
    expect(stateChip(cluster('hub', 'installed'))).toBe('hub: installed');
    expect(stateChip(cluster('eu-prod', 'missing'))).toBe('eu-prod: missing');
    expect(stateChip(cluster('us-west', 'unread'))).toBe('us-west: not read');
  });
});

describe('installText', () => {
  const eu = detail('govern').clusters![1];
  it('says what installing takes at each level', () => {
    expect(installText(detail('platform'), eu)).toBe('Once provider-aws 1.14.0 is published the producer installer installs it on eu-prod; plan it with pacto block plan producer/provider-aws');
    expect(installText(detail('govern'), eu)).toBe(`Apply the manifests this prints on eu-prod with that cluster's own credentials: ${eu.next}`);
    expect(installText(detail('observe'), eu)).toBe(eu.prompt);
  });
  it('never renders a credential', () => {
    for (const l of ['platform', 'govern', 'observe'] as const) expect(installText(detail(l), eu)).not.toMatch(/secret|password|token|AKIA/i);
  });
});

describe('cloud identity', () => {
  it('reads cloud, source and principal, never a secret reference', () => {
    expect(identityLine(id)).toBe('aws IRSA arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod');
    expect(identityLine({ ...id, principal: undefined })).toBe('aws IRSA');
  });
  it('says what was not read leaves no policy and fails the check', () => {
    expect(policyState(id)).toBe('Generated from the offerings that use it');
    expect(policyState({ ...id, unknown: ['a/A', 'b/B'] })).toBe('No policy: a/A and b/B was not read, so the check fails');
  });
});

describe('offering producers', () => {
  const pg: BlockDetail = { kind: 'offering', name: 'postgresql', ref: 'oci://demo.pacto.local/offerings/postgresql:1.0.0@sha256:p', rendersOn: 'workload',
    requires: [{ kind: 'producer', name: 'prod', ref: ref('provider-aws', '1.14.0'), environments: ['prod'] },
      { kind: 'producer', name: 'test', ref: ref('cloudnative-pg', '0.23.0'), environments: ['test'] },
      { kind: 'external', name: 'dns' }] };
  it('lists the producer per environment with a short digest', () => {
    expect(offeringProducers(pg)).toEqual([
      { environment: 'prod', label: 'provider-aws 1.14.0 · 4b2a9c1e', ref: ref('provider-aws', '1.14.0') },
      { environment: 'test', label: 'cloudnative-pg 0.23.0 · 4b2a9c1e', ref: ref('cloudnative-pg', '0.23.0') }]);
    expect(offeringProducers({ ...pg, requires: [{ kind: 'producer', name: 'cnpg', observed: 'k8s:db/cnpg' }] })).toEqual([
      { environment: 'every environment', label: 'cnpg (observed)', ref: '' }]);
    expect(offeringProducers({ ...pg, requires: null })).toEqual([]);
    expect(refLabel('oci://r/platform/producers/p:1.0.0')).toBe('p 1.0.0');
  });
  it('says where claims render', () => {
    expect(rendersOnWords(pg.rendersOn)).toBe('renders on the workload cluster');
    expect(rendersOnWords('control-plane')).toBe('renders on the control plane');
  });
});

describe('copy', () => {
  const words = [PRODUCERS_TITLE, policyState({ ...id, unknown: ['a/A', 'b/B', 'c/C'] }),
    installText(detail('govern'), detail('govern').clusters![1]), installText(detail('platform'), detail('platform').clusters![1])];
  it('says what makes it in the UI', () => expect(PRODUCERS_TITLE).toBe('What makes it'));
  it('uses no serial comma', () => { for (const w of words) expect(w).not.toMatch(/, (and|or) /); });
});
