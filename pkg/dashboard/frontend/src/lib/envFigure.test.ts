import { describe, it, expect } from 'vitest';
import { fleetEnvModel, promotionModel, rowState, servicePath, ENV_STATES, MAX_ENV_STATIONS, envStateWord, upstreamText, sourceProblem } from './envFigure.ts';

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
type Any = any;
const env = (environment: string, c: Partial<Record<string, number>> = {}, upstream: string[] = []): Any => ({
  environment, stages: Object.values(c).reduce((a, b) => a! + b!, 0), failed: 0, frozen: 0, autoHold: 0, waiting: 0, unverified: 0, empty: 0, verified: 0, upstream, ...c,
});
const node = (environment: string, level: number, upstream: Any, ns = environment): Any => ({ namespace: ns, stage: 'svc', environment, level, upstream });
const row = (ns: string, r: Any = {}): Any => ({ namespace: ns, stage: 'svc', service: 'svc', environment: ns, verified: true, failed: false, frozen: false, autoHold: false, held: 0, pointer: 'sha256:a', version: '1.0.0', actions: [], ...r });

describe('fleetEnvModel', () => {
  it('counts each environment in canonical order and arrows only declared links (S10, SPEC 21)', () => {
    const m = fleetEnvModel([env('test', { verified: 2, unverified: 1 }), env('prod', { failed: 1, verified: 1 }, ['test']), env('books', { frozen: 1 })]);
    expect(m.stations.map((s) => s.label)).toEqual(['test', 'prod', 'books']);
    expect(m.stations[0].counts.map((c) => c.s.key)).toEqual(['unverified', 'verified']);
    expect(m.stations[1].counts.map((c) => [c.s.key, c.n])).toEqual([['failed', 1], ['verified', 1]]);
    expect(m.wires.map((w) => [w.from, w.to])).toEqual([['e0-r', 'e1-l']]);
    expect(m.caption).toBe('6 Stages in 3 environments: 1 failed, 0 waiting for a person and 1 frozen.');
    // Unknown is the hatch, never a status tone; order is err, warn, frozen, unknown, ok.
    expect(ENV_STATES.find((s) => s.key === 'unverified')).toMatchObject({ tone: 'neutral', hatch: true });
    expect(ENV_STATES.map((s) => s.tone)).toEqual(['err', 'warn', 'warn', 'frost', 'neutral', 'neutral', 'neutral', 'ok']);
  });

  it('names a feeder that is not the left neighbour, so no declared link goes unsaid', () => {
    const m = fleetEnvModel([env('test', { verified: 1 }), env('prod', { verified: 1 }, ['test']), env('prod-eu', { verified: 1 }, ['test']), env('prod-us', { verified: 1 }, ['test', 'prod-eu'])]);
    expect(m.wires.map((w) => [w.from, w.to])).toEqual([['e0-r', 'e1-l'], ['e2-r', 'e3-l']]);
    expect(m.stations.map((s) => s.fedBy)).toEqual([[], [], ['test'], ['test']]);
    expect(m.figRef).toContain('A station fed by any other environment names it.');
    expect(m.alt).toContain('prod-eu, fed by test: 1 verified');
  });

  it('caps the stations at any fleet size, keeps the worst and folds the rest (S2)', () => {
    for (const n of [1, 8, 40, 400]) {
      const all = Array.from({ length: n }, (_, i) => env(`env-${i}`, { failed: i % 9, verified: 3 }, i ? [`env-${i - 1}`] : []));
      const m = fleetEnvModel(all);
      expect(m.stations.length).toBe(Math.min(n, MAX_ENV_STATIONS));
      expect(m.stations.length + m.wires.length).toBeLessThanOrEqual(20);
      const sum = m.stations.reduce((a, s) => a + s.counts.reduce((b, c) => b + c.n, 0), 0);
      expect(sum).toBe(m.stages);
      if (n > MAX_ENV_STATIONS) {
        expect(m.stations.at(-1)!.key).toBe('+');
        // Its filter is every environment but the ones drawn.
        expect(m.stations.at(-1)!.except).toEqual(m.stations.slice(0, -1).map((s) => s.env));
        expect(m.stations.slice(0, -1).every((s) => s.counts[0].s.key === 'failed')).toBe(true);
      }
    }
  });

  it('names paused Stages in the caption and never folds a paused station first', () => {
    expect(fleetEnvModel([env('test', { paused: 3 }), env('prod', { paused: 1 }, ['test'])]).caption)
      .toBe('4 Stages in 2 environments: 4 paused, 0 failed, 0 waiting for a person and 0 frozen.');
    const all = Array.from({ length: MAX_ENV_STATIONS + 3 }, (_, i) => env(`env-${i}`, i === 0 ? { paused: 1 } : { failed: 1 }));
    expect(fleetEnvModel(all).stations.map((s) => s.env)).toContain('env-0');
  });

  it('says when a cycle places environments by name', () => {
    expect(fleetEnvModel([{ ...env('a', { verified: 1 }), cycle: true }]).caption).toContain('A Stage in a is on a cycle of upstream links, so it is placed by name.');
    const both = fleetEnvModel([{ ...env('eu', { verified: 1 }), unordered: true }, { ...env('us', { verified: 1 }), unordered: true }]).caption;
    expect(both).toContain('Services order eu and us both ways, so they are placed by name.');
    expect(both).not.toContain('cycle');
  });
});

describe('rowState', () => {
  it('counts a paused row as paused before failed', () => {
    expect(rowState(row('x', { failed: true, frozen: true, paused: { reason: 'PromoterNotSeen', message: 'm', asOf: '' } })).key).toBe('paused');
    // Paused is a can't-observe state: grey hatch, in the unknown position.
    expect(ENV_STATES.find((s) => s.key === 'paused')).toMatchObject({ field: 'paused', tone: 'neutral', hatch: true, glyph: 'unknown' });
    expect(ENV_STATES.map((s) => s.key).indexOf('paused')).toBe(ENV_STATES.map((s) => s.key).indexOf('unverified') - 1);
  });

  it('counts a row in the first state that holds, as the server does', () => {
    expect(rowState(row('x', { failed: true, frozen: true })).key).toBe('failed');
    expect(rowState(row('x', { frozen: true, autoHold: true })).key).toBe('frozen');
    expect(rowState(row('x', { autoHold: true, held: 1 })).key).toBe('autohold');
    expect(rowState(row('x', { held: 2 })).key).toBe('waiting');
    expect(rowState(row('x', { pointer: '' })).key).toBe('empty');
    expect(rowState(row('x', { verified: false })).key).toBe('unverified');
    expect(rowState(row('x')).key).toBe('verified');
  });
});

describe('envStateWord and upstreamText', () => {
  it('names every state, unknown included', () => {
    expect(envStateWord('empty')).toBe('running nothing yet');
    expect(envStateWord('verified')).toBe('verified');
    expect(envStateWord('unknown')).toBe('not known: its operations could not be read');
  });
  it('says a sound source, and leaves a broken one to sourceProblem', () => {
    expect(upstreamText(row('prod', { upstream: { kind: 'stage', namespace: 'staging', stage: 'svc', environment: 'staging' } }))).toBe('Source: staging, the Stage staging/svc');
    expect(upstreamText(row('prod', { upstream: { kind: 'artifact', repository: 'repo' } }))).toBe('Source: New artifacts, from repo');
    const broken = row('prod', { upstream: { kind: 'artifact', problem: 'missing', repository: 'gone' } });
    expect(upstreamText(broken)).toBe('');
    expect(sourceProblem(broken)).toContain('Missing artifacts');
    expect(upstreamText(row('prod'))).toBe('');
  });
});

describe('promotionModel', () => {
  const art = { kind: 'artifact', repository: 'svc-candidates' };
  it('draws a fork from an artifact entry, one column per link (SPEC 21)', () => {
    const graph = {
      nodes: [node('dev', 0, art), node('staging', 1, { kind: 'stage', namespace: 'dev', stage: 'svc', environment: 'dev' }),
        node('prod-eu', 2, { kind: 'stage', namespace: 'staging', stage: 'svc' }), node('prod-us', 2, { kind: 'stage', namespace: 'staging', stage: 'svc' })],
      edges: [{ from: 'dev/svc', to: 'staging/svc' }, { from: 'staging/svc', to: 'prod-eu/svc' }, { from: 'staging/svc', to: 'prod-us/svc' }],
    };
    const m = promotionModel('svc', graph, [row('dev'), row('staging', { held: 1 }), row('prod-eu', { failed: true }), row('prod-us')]);
    expect(m.stations.map((s) => [s.env, s.col, s.row])).toEqual([['dev', 2, 1], ['staging', 3, 1], ['prod-eu', 4, 1], ['prod-us', 4, 2]]);
    expect(m.stations[0].source).toMatchObject({ kind: 'artifact', label: 'New artifacts', sub: 'from svc-candidates' });
    expect(m.stations.slice(1).every((s) => s.source === null)).toBe(true);
    expect(m.wires.map((w) => `${w.from}>${w.to}`)).toEqual(['src0>s0-l', 's0-r>s1-l', 's1-r>s2-l', 's1-r>s3-l']);
    expect(m.stations.map((s) => s.state?.key)).toEqual(['verified', 'waiting', 'failed', 'verified']);
    expect(m.caption).toBe('svc is delivered through 4 Stages, a path that forks declared by each Stage\'s upstream.');
  });

  it('draws the last promotion as an accent arrow with badges and a replay on its real times', () => {
    const graph: Any = {
      nodes: [node('test', 0, art), node('prod', 1, { kind: 'stage', namespace: 'test', stage: 'svc', environment: 'test' })],
      edges: [{ from: 'test/svc', to: 'prod/svc' }],
      last: { to: 'prod/svc', from: 'test/svc', digest: 'sha256:a', started: '2026-11-08T10:00:00Z', finished: '2026-11-08T12:04:00Z' },
    };
    const m = promotionModel('svc', graph, [row('test'), row('prod')]);
    expect(m.stations.map((s) => s.promoted)).toEqual(['from', 'here']);
    expect(m.wires.find((w) => w.id === 'wp1')?.tone).toBe('accent');
    expect(m.steps).toEqual([{ cap: 'Replaying 1 event: 1.0.0 promoted from test to prod, started 2026-11-08 10:00 and concluded 2026-11-08 12:04 UTC.', dur: 240, sig: ['wp1'] }]);
    expect(m.caption).toContain('The accent arrow is the last promotion: 1.0.0 from test to prod, concluded 2026-11-08 12:04 UTC.');
    expect(m.key).toEqual(['prod/svc', 'test/svc', 'sha256:a', '2026-11-08T12:04:00Z']);
    // A promotion into an entry, or a digest the row no longer runs, draws no arc or names the digest.
    expect(promotionModel('svc', { ...graph, last: { ...graph.last, from: '' } }, []).steps).toEqual([]);
    const moved = promotionModel('svc', { ...graph, last: { ...graph.last, digest: 'sha256:bbbbbbbbbbbbbbbbbbbbbbbb', started: '' } }, [row('test'), row('prod')]);
    expect(moved.steps[0].cap).toBe('Replaying 1 event: sha256:bbbbbbbbbbbb promoted from test to prod, concluded 2026-11-08 12:04 UTC.');
    expect(promotionModel('svc', { ...graph, last: undefined }, []).key).toBeNull();
  });

  it('draws a source it cannot follow hatched, with the reason and no wire (SPEC 21 rule 4)', () => {
    const graph = { nodes: [node('prod', 0, { kind: 'none' }), node('qa', 0, { kind: 'stage', namespace: 'x', stage: 'gone', problem: 'missing' }),
      node('dr', 0, { kind: 'records', stream: 'c/n/s' }), node('ext', 0, { kind: 'stage', namespace: 'o', stage: 'other', environment: 'test' })], edges: [] };
    const m = promotionModel('svc', graph, []);
    expect(m.stations.map((s) => s.source?.kind)).toEqual(['unknown', 'unknown', 'records', 'stage']);
    expect(m.stations[0].source!.sub).toBe('the Stage declares no candidates, so it never promotes');
    expect(m.stations[1].source!.sub).toBe('the Stage x/gone does not exist');
    const away = promotionModel('svc', { nodes: [node('qa', 0, { kind: 'stage', namespace: 'x', stage: 'away', problem: 'outOfScope' })], edges: [] }, []);
    // A Stage that names itself is a cycle of one, never a feed from another service.
    const self = promotionModel('svc', { nodes: [{ ...node('prod', 0, { kind: 'stage', namespace: 'prod', stage: 'svc', problem: 'self' }), cycle: true }], edges: [] }, []);
    expect(self.stations[0].source).toMatchObject({ kind: 'unknown', label: 'Waits on itself' });
    expect(self.wires).toEqual([]);
    expect(away.stations[0].source).toMatchObject({ kind: 'unknown', label: 'Upstream out of scope', sub: 'the Stage x/away is in a namespace this dashboard does not show' });
    expect(m.stations[3].source).toMatchObject({ label: 'test', sub: 'the Stage o/other, of another service' });
    expect(m.wires.map((w) => w.to)).toEqual(['s2-l', 's3-l']);
    expect(m.caption).toContain('prod and qa have no source Pacto can follow, drawn hatched');
    expect(m.stations.every((s) => s.state === null)).toBe(true);
  });

  it('draws an OCIRepository that is gone or verifies no publisher as unknown, never as a live source (SPEC 21 rule 4)', () => {
    const m = promotionModel('svc', { nodes: [node('dev', 0, { ...art, problem: 'missing' }), node('qa', 0, { ...art, problem: 'unverified' })], edges: [] }, []);
    expect(m.stations.map((s) => [s.source?.kind, s.source?.label])).toEqual([['unknown', 'Missing artifacts'], ['unknown', 'Unverified artifacts']]);
    expect(m.stations[1].source!.sub).toBe("the OCIRepository svc-candidates verifies no publisher's signature, so the Stage never promotes");
    expect(m.wires).toEqual([]);
  });

  it('stays within 20 marks however many Stages a service has, and says how many more (S2)', () => {
    for (const n of [1, 8, 40]) {
      const nodes = Array.from({ length: n }, (_, i) => node(`e${i}`, i, i ? { kind: 'stage', namespace: `e${i - 1}`, stage: 'svc' } : art));
      const edges = nodes.slice(1).map((_, i) => ({ from: `e${i}/svc`, to: `e${i + 1}/svc` }));
      const m = promotionModel('svc', { nodes, edges }, []);
      const marks = m.stations.length + m.stations.filter((s) => s.source).length + m.wires.length;
      expect(marks).toBeLessThanOrEqual(20);
      expect(m.more).toBe(n - m.stations.length);
      if (m.more) expect(m.moreExcept).toEqual(m.stations.map((s) => s.env));
    }
  });

  it('names the Stage when an environment holds two of the service, and marks a cycle', () => {
    const graph = { nodes: [node('prod', 0, { kind: 'stage', namespace: 'b', stage: 'svc' }, 'a'), { ...node('prod', 1, { kind: 'stage', namespace: 'a', stage: 'svc' }, 'b'), cycle: true }],
      edges: [{ from: 'a/svc', to: 'b/svc' }, { from: 'b/svc', to: 'a/svc' }] };
    const m = promotionModel('svc', graph, []);
    expect(m.stations.map((s) => s.stage)).toEqual(['a/svc', 'b/svc']);
    expect(m.stations.map((s) => s.source)).toEqual([null, null]);
    expect(m.wires.map((w) => `${w.from}>${w.to}`)).toEqual(['s1-r>s0-l', 's0-r>s1-l']);
    expect(m.caption).toContain('Some Stages feed each other in a cycle');
    expect(promotionModel('svc', { nodes: [node('prod', 0, art)], edges: null } as Any, []).caption).toContain('1 Stage, one Stage');
  });
});

describe('servicePath', () => {
  const up = (environment: string, over = {}) => ({ kind: 'stage' as const, namespace: environment, stage: 's', environment, ...over });
  const row = (environment: string, upstream?: object) => ({ namespace: environment, stage: 's', service: 'a', environment, held: 0, upstream }) as never;
  it('orders a service by its declared upstreams, never by name, and links only declared neighbours', () => {
    const rows = [row('prod-us', up('staging')), row('prod-eu', up('staging')), row('staging', up('alpha')), row('alpha', { kind: 'artifact' })];
    expect(servicePath(rows, ['prod-us', 'prod-eu', 'staging', 'alpha'])).toEqual([
      { env: 'alpha', fedBy: [], linked: false },
      { env: 'staging', fedBy: ['alpha'], linked: true },
      { env: 'prod-eu', fedBy: ['staging'], linked: true },
      { env: 'prod-us', fedBy: ['staging'], linked: false },
    ]);
  });
  it('never links a missing upstream, an environment out of the set or a cycle', () => {
    const rows = [row('b', up('a', { problem: 'missing' })), row('c', up('elsewhere')), row('x', up('y')), row('y', up('x'))];
    expect(servicePath(rows, ['c', 'b', 'x', 'y']).map((m) => `${m.env}:${m.linked}`)).toEqual(['b:false', 'c:false', 'x:false', 'y:false']);
  });
});

describe('promotionModel across clusters', () => {
  it('keeps same-named Stages of two clusters apart and wires each to its own upstream', () => {
    const EU = '9f1c4e2a-3b7d-4e19-a2c5-6d8f0b1e7a34';
    const art = { kind: 'artifact', repository: 'svc-candidates' };
    const graph: Any = {
      nodes: [node('staging', 0, art), node('prod', 1, { kind: 'stage', namespace: 'staging', stage: 'svc' }),
        { ...node('staging', 0, art), cluster: EU }, { ...node('prod', 1, { kind: 'stage', namespace: 'staging', stage: 'svc' }), cluster: EU }],
      edges: [{ from: 'staging/svc', to: 'prod/svc' }, { from: `${EU}/staging/svc`, to: `${EU}/prod/svc` }],
    };
    const m = promotionModel('svc', graph, [row('staging'), row('prod'), row('staging', { cluster: EU }), row('prod', { cluster: EU, failed: true })]);
    expect(new Set(m.stations.map((s) => s.key)).size).toBe(4);
    expect(m.stations.map((s) => s.state?.key)).toEqual(['verified', 'verified', 'verified', 'failed']);
    expect(m.wires.filter((w) => w.id.startsWith('wp')).map((w) => `${w.from}>${w.to}`)).toEqual(['s0-r>s1-l', 's2-r>s3-l']);
    expect(m.stations.some((s) => s.stage.includes(EU))).toBe(false);
  });
});
