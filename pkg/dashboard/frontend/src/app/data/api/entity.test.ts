// The entity pages (#600, phase M5): one truth per kind (the strip, the page header and the body read the same statusOf
// answer), no cluster uid or other key shown as a label, and the answer's asOf on the page.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { statusOf, matchName, serviceModel, targetModel, ownerModel, contractModel, toProblem, stateOf, arrivesCode } from './entity.ts';
import ViewService from '../../views/entity/ViewService.svelte';
import ViewTarget from '../../views/entity/ViewTarget.svelte';
import ViewOwner from '../../views/entity/ViewOwner.svelte';
import ViewContract from '../../views/entity/ViewContract.svelte';
import { asOfText } from '../../kit/kit.ts';

const UID = '5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11';
const AS_OF = '2026-11-30T15:18:18Z';
const meta = { schemaVersion: 'pacto.dev/fleet-product/v1', snapshotId: 's', asOf: AS_OF, completeness: 'partial' };
const parts = [
  { name: 'contract', state: 'ok', reason: 'the contract is valid' },
  { name: 'runtime', state: 'ok', reason: 'every operational target conforms to its contract' },
  { name: 'dependencies', state: 'unknown', reason: 'Pacto cannot tell whether postgresql fits the range ^16.0.0' },
  { name: 'health', state: 'unknown', reason: 'Pacto cannot tell what its health check reports' },
  { name: 'readiness', state: 'warn', reason: 'readiness scores 70, below its minimum of 80' },
];
const es = { parts, worst: 4, reason: parts[4].reason };
const target = { kind: 'target', key: `${UID}/prod/Deployment/payments-service`, label: 'production / prod / payments-service', status: 'Compliant', scope: 'prod', parentService: 'payments-service' };
const svcDetail = {
  meta, status: 'Compliant', entityStatus: es,
  entity: { kind: 'service', key: 'payments-service', label: 'payments-service', status: 'Compliant', businessDomain: 'payments', declaration: 'declared' },
  service: {
    ownership: { owner: 'payments-team' }, currentRevision: { kind: 'revision', key: 'payments-service@sha256:acc9', label: 'payments-service 2.1.0', version: '2.1.0' },
    dependents: { total: 1, count: 1, items: [{ kind: 'service', key: 'api-gateway', label: 'api-gateway', status: 'Compliant' }] },
    relationships: { items: [{ relation: 'dependency', expected: true, observed: false, from: { kind: 'service', key: 'payments-service', label: 'payments-service' }, to: { kind: 'service', key: 'fraud-service', label: 'fraud-service', status: 'Compliant' }, declaredClaims: { items: [{ required: true, compatibility: '^1.0.0', rangeStatus: 'in-range' }] } }] },
    deployments: { total: 1, count: 1, items: [target] },
    contractCompleteness: { sections: [{ section: 'interfaces', state: 'declared' }, { section: 'summary', state: 'missing' }] },
    sources: { items: [{ kind: 'source', key: 'k8s-production', label: 'k8s-production', status: 'available' }] }, capabilities: { items: ['health'] },
  },
};
const code = arrivesCode('payments-service', 'pacto fleet get service:payments-service');
const text = (sel: string) => document.querySelector(sel)?.textContent?.replace(/\s+/g, ' ').trim() ?? '';

describe('the entity data', () => {
  it('folds readiness into Contract valid and names the worst dimension, one answer for the whole page', () => {
    const s = statusOf(es as never)!;
    expect(s.dims.contract.s).toBe('warn');
    expect(s.dims.contract.r).toBe('readiness scores 70, below its minimum of 80');
    expect(s.wd).toBe('contract');
    expect(s.headline).toBe(s.dims.contract.r);
    // a dimension the server does not report is unknown, never fine
    expect(statusOf({ parts: [{ name: 'contract', state: 'ok', reason: 'valid' }] } as never)!.dims.health.s).toBe('unknown');
    expect(stateOf('Bogus')).toBe('unknown');
  });

  it('resolves a mockup name by label, by key or by an inferred workload key\'s last step', () => {
    const list = [{ kind: 'service', key: 'payments-service', label: 'payments-service' }, { kind: 'service', key: `k8s:${UID}%2Fshop%2FDeployment%2Flegacy-billing`, label: 'k8s:5b0c6c3e/shop/Deployment/legacy-billing' }, { kind: 'service', key: 'payments-service-v2', label: 'payments-service-v2' }];
    expect(matchName('payments-service', list as never).map((e) => e.key)).toEqual(['payments-service']);
    expect(matchName('legacy-billing', list as never)).toHaveLength(1);
    expect(matchName('missing', list as never)).toEqual([]);
  });

  it('turns an attention item into a problem row that keeps its source', () => {
    const p = toProblem({ service: 'orders-service', severity: 'error', category: 'non-compliant', reason: 'the target has confirmed compliance drift against its contract', source: 'k8s-production' } as never, 'commerce-team');
    expect(p).toMatchObject({ sev: 'err', dim: 'runtime', src: 'k8s-production', text: 'orders-service the target has confirmed compliance drift against its contract' });
  });
});

describe('the entity pages', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

  it('service: the strip headline and the figure read the same status, no uid is a label, asOf is shown', () => {
    const m = serviceModel(svcDetail as never, undefined, { list: [], total: 0 }, code);
    app = mount(ViewService, { target: document.body, props: { m } });
    flushSync();
    expect(text('h1')).toBe('payments-service');
    expect(text('.headline')).toContain(m.status!.headline);
    expect(text('figure .fa, figure details p.fa')).toContain(m.status!.headline);
    expect(text('.plist .k a')).toBe('payments-service');
    expect(text('.plist')).toContain('prod on production');
    expect(document.body.textContent).not.toContain(UID);
    expect(text('.ph .asof-t')).toBe(asOfText(AS_OF));
    expect(document.querySelector('.ph .code-btn')).not.toBeNull();
  });

  it('target: the header word is the compliance the body reads, the cluster by its name', () => {
    const d = { meta, entityStatus: es, entity: target, target: { kind: 'Deployment', compliance: 'NonCompliant', scope: 'prod', cluster: { id: UID, name: 'production' }, linkState: 'exact', service: { kind: 'service', key: 'payments-service', label: 'payments-service' }, revision: { kind: 'revision', key: 'r', label: 'payments-service 2.1.0', version: '2.1.0' }, findings: { items: [{ severity: 'error', code: 'PORT_NOT_DECLARED', contractPath: 'interfaces[0].port', message: 'Port 9464 is open' }] }, observedRuntime: { items: [{ key: 'replicas', value: '6' }] }, labels: { items: [] }, evidenceAt: AS_OF } };
    app = mount(ViewTarget, { target: document.body, props: { m: targetModel(d as never, code) } });
    flushSync();
    expect(text('.ph .stw')).toBe('✕not compliant');
    expect(text('#t-find summary .more')).toContain('PORT_NOT_DECLARED 1');
    expect(text('.ph .asof')).toContain('Deployment in production/prod');
    expect(text('.ph .asof-t')).toBe(asOfText(AS_OF));
  });

  it('owner: counts come from the same answer the cards draw, and nothing invents a member', () => {
    const d = { meta, entityStatus: { ...es, services: { ok: 0, warn: 1, err: 0, unknown: 1 } }, entity: { kind: 'owner', key: 'team:payments-team', label: 'payments-team' }, owner: { services: { total: 2, items: [{ kind: 'service', key: 'fraud-service', label: 'fraud-service', status: 'Warning', businessDomain: 'payments' }, { kind: 'service', key: 'payments-service', label: 'payments-service', status: 'Compliant', businessDomain: 'payments' }] } } };
    app = mount(ViewOwner, { target: document.body, props: { m: ownerModel(d as never, null, []) } });
    flushSync();
    expect(text('.ph .asof')).toContain('2 services · ✕ 0 ▲ 1');
    expect(document.querySelectorAll('.scard')).toHaveLength(2);
    expect(text('.teamcard')).toContain('membership is unknown');
    expect(text('.ph .asof-t')).toBe(asOfText(AS_OF));
  });

  it('contract: the version in the header is the revision the body and the Code view read', () => {
    const d = { meta, entityStatus: es, entity: { kind: 'revision', key: 'payments-service@sha256:acc9', label: 'payments-service 2.1.0' }, revision: { version: '2.1.0', current: true, valid: true, identity: { digest: 'sha256:acc9ec9460a6b15052380611d1d8560838731ae0db2830027a91ca74e460ee83' }, interfaces: { items: [{ name: 'http', type: 'openapi', ref: 'interfaces/openapi.json', visibility: 'internal', operationsKnown: true, operations: { total: 8 } }] }, dependencies: { items: [] }, contractCompleteness: { sections: [{ section: 'interfaces', state: 'declared' }] } } };
    const yaml = "pactoVersion: '2.0'\nservice:\n  name: payments-service\n  version: 2.1.0\n";
    const m = contractModel(d as never, 'payments-service', null, { ...code, files: [{ name: 'pacto.yaml', kind: 'contract', text: yaml }] });
    app = mount(ViewContract, { target: document.body, props: { m } });
    flushSync();
    expect(text('h1')).toBe('payments-service 2.1.0');
    expect(text('figure h2.fq')).toBe('What does payments-service 2.1.0 offer, and what does it need?');
    expect(m.code.files[0].text).toBe(yaml); // the Code view shows the server's document byte for byte
    expect(text('.ph .asof-t')).toBe(asOfText(AS_OF));
  });
});
