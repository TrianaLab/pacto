import { describe, it, expect } from 'vitest';
import { postureColumn, trustModel, sourceKindNoun, POSTURE_FLOOR } from './fleetFigures.ts';
import { knowsModel } from './explainers.ts';
import { provenance } from './provenance.ts';
import { complianceSegments } from './distributions.ts';
import { timeline } from './narrate.ts';

describe('postureColumn', () => {
  it('stacks worst on top with a floor, draws nothing for empty strata and wires each to its row', () => {
    const segs = complianceSegments({ nonCompliant: 1, unknown: 300, compliant: 4699 });
    const m = postureColumn(segs, 5000);
    expect(m.strata.map((s) => segs[s.i].label)).toEqual(['Not compliant', 'Unknown', 'Compliant']);
    expect(m.strata[0].h).toBe(POSTURE_FLOOR);
    expect(m.strata[1].hatch).toBe(true);
    // Unknown is never ok-toned: its wire is the neutral line.
    expect(m.wires.map((w) => w.tone)).toEqual(['err', 'neutral', 'ok']);
    expect(m.strata[1].y).toBeGreaterThan(m.strata[0].y + m.strata[0].h);
  });
  it('keeps a minimal column for an empty population', () => {
    expect(postureColumn(complianceSegments({}), 0)).toMatchObject({ strata: [], wires: [], H: 10 });
  });
});

const hrefs = { services: (g: string) => `#/s?g=${g}`, groups: '#/groups?sort=nonCompliant' };

describe('trustModel', () => {
  it('always shows unavailable, stale and current, partial only when present', () => {
    expect(trustModel({ total: 3, available: 3 }).rows.map((r) => r.st)).toEqual(['unavailable', 'stale', 'available']);
    expect(trustModel({ total: 4, available: 3, partial: 1 }).rows.map((r) => r.st)).toEqual(['unavailable', 'stale', 'partial', 'available']);
  });
  it('narrates only unavailable and stale, never a signal on a broken wire, nothing on partial alone', () => {
    const calm = trustModel({ total: 4, available: 3, partial: 1 });
    expect(calm.steps).toEqual([]);
    const m = trustModel({ total: 50, available: 44, partial: 2, stale: 2, unavailable: 2 });
    expect(m.steps.map((s) => s.cap)).toEqual(['No report from 2 sources: unavailable.', '2 sources last reported too long ago: stale.']);
    const broken = m.wires.filter((w) => w.style === 'broken').map((w) => w.id);
    expect(m.steps.flatMap((s) => s.sig ?? []).some((id) => broken.includes(id))).toBe(false);
    expect(() => timeline(m.steps)).not.toThrow();
    // The key holds only what the steps animate.
    expect(trustModel({ total: 51, available: 45, partial: 2, stale: 2, unavailable: 2 }).key).toEqual(m.key);
  });
});

describe('sourceKindNoun', () => {
  it('names a kind in words, one or many', () => {
    expect(sourceKindNoun('oci', 1)).toBe('OCI registry');
    expect(sourceKindNoun('detection', 1)).toBe('cluster detection');
    expect(sourceKindNoun('detection', 2)).toBe('cluster detections');
    expect(sourceKindNoun('target-state', 2)).toBe('target-state files');
    expect(sourceKindNoun('kubernetes-workloads', 4)).toBe('Kubernetes workload readers');
    expect(sourceKindNoun('mesh', 1)).toBe('service mesh reader');
    expect(sourceKindNoun('mesh', 2)).toBe('service mesh readers');
    expect(sourceKindNoun('acme', 2)).toBe('acme sources');
  });
  it('names trace backends and OTLP receivers', () => {
    expect(sourceKindNoun('traces', 1)).toBe('trace backend');
    expect(sourceKindNoun('traces', 3)).toBe('trace backends');
    expect(sourceKindNoun('otlp-receiver', 1)).toBe('OTLP receiver');
    expect(sourceKindNoun('otlp-receiver', 2)).toBe('OTLP receivers');
  });
  it('names Backstage catalogs', () => {
    expect(sourceKindNoun('backstage-catalog', 1)).toBe('Backstage catalog');
    expect(sourceKindNoun('backstage-catalog', 2)).toBe('Backstage catalogs');
  });
  it('names the organization index', () => {
    expect(sourceKindNoun('index', 1)).toBe('organization index');
    expect(sourceKindNoun('index', 2)).toBe('organization indexes');
  });
});

describe('provenance', () => {
  it('says how complete the snapshot is, never complete when it is not', () => {
    expect(provenance({ asOf: 't', sourceCounts: { total: 50, available: 47, unavailable: 2, stale: 1 } })).toEqual({ asOf: 't', sources: 50, partial: true, text: 'Partial: 2 of 50 sources unavailable, 1 stale', hidden: false });
    expect(provenance({ sourceCounts: { total: 1, available: 1 } }).text).toBe('Complete: its one source is current');
    expect(provenance({ sourceCounts: { total: 4, available: 4 } }).text).toBe('Complete: all 4 sources are current');
    expect(provenance({ completeness: 'partial', sourceCounts: { total: 4, available: 4 } })).toMatchObject({ partial: true, text: 'Partial: some knowledge is missing' });
    expect(provenance(null)).toMatchObject({ sources: 0, asOf: '', hidden: false });
    // Restricted by the caller's access: said, never counted.
    expect(provenance({ completeness: 'partial', limitations: [{ code: 'STALE_SOURCE' }, { code: 'HIDDEN_BY_PERMISSIONS' }] }).hidden).toBe(true);
  });
});

describe('explainers', () => {
  it('walks how Pacto knows in neutral and accent, one step per station, within the Ration', () => {
    const m = knowsModel();
    expect(m.stations.map((s) => s.tone)).toEqual(['neutral', 'accent', 'neutral', 'accent']);
    expect(m.wires.every((w) => w.tone === 'accent' && w.head)).toBe(true);
    expect(m.steps).toHaveLength(m.stations.length);
    expect(timeline(m.steps, { walk: true }).total).toBeLessThanOrEqual(1200);
  });
});
