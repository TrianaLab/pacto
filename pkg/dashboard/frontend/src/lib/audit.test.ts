import { describe, expect, it } from 'vitest';
import { auditQuery, chains, exportName, auditCommand, kindLabel, versionOf, actorParts, actorLabel, actionVerb, clockOf, pendingProposals, refOf, changedFrom, agentRefusal, isProblem, stripDays, listOf, groupOf, neighbours, viewName, readSavedViews, saveView, ACTION_GROUPS, type AuditEvent } from './audit.ts';

const NOW = Date.parse('2026-11-22T09:40:00Z');
const ev = (o: Partial<AuditEvent>): AuditEvent => ({
  time: '2026-11-20T10:00:00Z', registry: 'ghcr.io', repository: 'acme/payments', digest: 'sha256:' + 'a'.repeat(64), kind: 'application/vnd.pacto.bundle.v1+tar',
  verdict: 'verified', object: 'payments', ...o,
} as AuditEvent);

describe('auditQuery', () => {
  it('maps every multi filter, the range and the match', () => {
    const q = auditQuery({ registry: 'ghcr.io,eu.acme.io', verdict: 'dangling', range: '7d', match: 'payments@1', cursor: 'c' }, NOW);
    expect(q).toEqual({ registry: ['ghcr.io', 'eu.acme.io'], verdict: ['dangling'], since: '2026-11-15T09:40:00Z', match: 'payments@1', cursor: 'c' });
  });
  it('defaults to 30 days and reads a custom range', () => {
    expect(auditQuery({}, NOW).since).toBe('2026-10-23T09:40:00Z');
    expect(auditQuery({ range: '2026-11-01T00:00Z..2026-11-02T00:00Z' }, NOW)).toEqual({ since: '2026-11-01T00:00:00Z', until: '2026-11-02T00:00:00Z' });
    expect(auditQuery({ range: 'all' }, NOW)).toEqual({});
  });
  it('reads empty lists as every value', () => expect(listOf('')).toEqual([]));
});

describe('chains', () => {
  const pub1 = ev({ digest: 'sha256:1', time: '2026-11-18T00:00:00Z', tags: ['1.0.0'] });
  const pub2 = ev({ digest: 'sha256:2', time: '2026-11-19T00:00:00Z', tags: ['1.1.0'], verdict: 'invalid' });
  const sig = ev({ digest: 'sha256:3', subject: 'sha256:1', kind: 'application/vnd.dev.sigstore.bundle.v0.3+json' });
  const lost = ev({ digest: 'sha256:4', subject: 'sha256:gone', dangling: true });
  const other = ev({ object: 'postgresql', repository: 'platform/offerings', digest: 'sha256:5', time: '2026-11-21T00:00:00Z' });
  it('hangs referrers under their subject and keeps loose ones apart', () => {
    const [first, second] = chains([lost, sig, pub2, pub1, other]);
    expect(first.object).toBe('postgresql');
    expect(second.blocks.map((b) => b.event.digest)).toEqual(['sha256:1', 'sha256:2']);
    expect(second.blocks[0].referrers).toEqual([sig]);
    expect(second.loose).toEqual([lost]);
    expect(second.kind).toBe('contract');
  });
  it('keeps only chains with a problem on request', () => {
    expect(chains([pub1, sig, other], true)).toEqual([]);
    expect(chains([pub1, pub2, other], true).map((c) => c.object)).toEqual(['payments']);
    expect(chains([lost], true)[0].kind).toBe('contract');
  });
});

describe('labels', () => {
  it('names kinds, versions and actors', () => {
    expect(kindLabel('application/vnd.pacto.block.offering.v1')).toBe('offering');
    expect(kindLabel('application/vnd.dev.sigstore.bundle.v0.3+json')).toBe('signature');
    expect(kindLabel('text/plain')).toBe('text/plain');
    expect(versionOf(ev({ tags: ['ref-x', '1.2.0'] }))).toBe('1.2.0');
    expect(versionOf(ev({ tags: [] }))).toBe('a'.repeat(12));
    expect(actorParts('agent:claude on behalf of ana@acme.io')).toEqual({ who: 'agent:claude', onBehalfOf: 'ana@acme.io' });
    expect(actorParts('')).toEqual({ who: 'unknown actor', onBehalfOf: '' });
  });
  it('finds problems', () => {
    expect(isProblem(ev({ verdict: 'unsigned' }))).toBe(true);
    expect(isProblem(ev({ verdict: 'unsigned', subject: 'sha256:1' }))).toBe(false);
    expect(isProblem(ev({ verdict: 'untrusted' }))).toBe(true);
    expect(isProblem(ev({}))).toBe(false);
  });
});

describe('export', () => {
  it('names the file after the filters and the range', () => {
    expect(exportName({ actor: 'agent:claude on behalf of ana', verdict: 'invalid,dangling', match: 'sha256:ab', range: '7d' }, 'csv', NOW))
      .toBe('pacto-audit_actor-agent-claude-on-behalf-o_verdict-invalid+dangling_match-sha256-ab_2026-11-15..2026-11-22.csv');
    expect(exportName({ range: 'all' }, 'ndjson', NOW)).toBe('pacto-audit_start..2026-11-22.ndjson');
  });
  it('writes the same read as a command', () => {
    expect(auditCommand({ action: 'promoted', match: 'x', range: '7d' })).toBe('pacto fleet audit --action promoted --match x --since 7d --format ndjson');
    expect(auditCommand({ range: '2026-11-01T00:00Z..2026-11-02T00:00Z' })).toBe('pacto fleet audit --since 2026-11-01T00:00:00Z --until 2026-11-02T00:00:00Z --format ndjson');
    expect(auditCommand({ range: 'all' })).toBe('pacto fleet audit --format ndjson');
  });
});

describe('stripDays', () => {
  it('fills the days without events', () => {
    const d = stripDays([{ day: '2026-11-21T00:00:00Z', count: 4, actions: null }], 3, NOW);
    expect(d.map((x) => x.count)).toEqual([0, 4, 0]);
  });
  it('splits each day by action group, the rest past the facet cap in the last group', () => {
    const [d] = stripDays([{ day: '2026-11-22T00:00:00Z', count: 9, actions: [{ value: 'signed', count: 3 }, { value: 'held', count: 2 }, { value: 'refused', count: 1 }, { value: 'mystery', count: 1 }] }], 1, NOW);
    expect(d.groups).toEqual([3, 0, 2, 1, 3]);
    expect(d.groups.reduce((a, b) => a + b, 0)).toBe(d.count);
  });
  it('groups an unnamed action as the last group', () => {
    expect(groupOf(undefined)).toBe(ACTION_GROUPS.length - 1);
    expect(groupOf('promoted')).toBe(1);
  });
});

describe('neighbours', () => {
  const d = (c: string) => 'sha256:' + c.repeat(64);
  const a1 = ev({ digest: d('1'), time: '2026-11-18T10:00:00Z', tags: ['1.0.0'] });
  const a2 = ev({ digest: d('2'), time: '2026-11-19T10:00:00Z', tags: ['1.1.0'] });
  const a3 = ev({ digest: d('3'), time: '2026-11-20T10:00:00Z', tags: ['1.2.0'] });
  const r2 = ev({ digest: d('4'), time: '2026-11-19T11:00:00Z', subject: d('2'), action: 'approved' });
  const lost = ev({ digest: d('5'), subject: d('9'), dangling: true });
  const all = [a3, r2, a1, a2, lost];
  it('steps to the revisions before and after an artifact', () => {
    expect(neighbours(all, a2)).toEqual({ prev: a1, next: a3, up: undefined });
    expect(neighbours(all, a1).prev).toBeUndefined();
  });
  it('a referrer goes up to its subject and steps from it', () => expect(neighbours(all, r2)).toEqual({ prev: a1, next: a3, up: a2 }));
  it('a loose referrer has no neighbours', () => expect(neighbours(all, lost)).toEqual({}));
  it('an event of no chain on the page has none', () => expect(neighbours([a1], a2)).toEqual({}));
});

describe('saved views', () => {
  const mem = () => { const m = new Map<string, string>(); return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) }; };
  it('names a view by its filters and range', () => {
    expect(viewName({ action: 'promoted', verdict: 'untrusted', range: 'all' })).toBe('promoted · signer not trusted · all time');
    expect(viewName({})).toBe('last 30d');
    expect(viewName({ kind: 'application/vnd.pacto.bundle.v1+tar', match: 'x', range: '2026-11-01T00:00Z..' })).toBe('contract · x · 2026-11-01 to now');
    expect(viewName({ range: '2026-11-01T00:00Z..2026-11-02T00:00Z' })).toBe('2026-11-01 to 2026-11-02');
  });
  it('keeps six, newest first, one per name', () => {
    const s = mem();
    for (let i = 0; i < 8; i++) saveView({ name: `v${i}`, hash: `#/audit?i=${i}` }, s);
    const out = saveView({ name: 'v5', hash: '#/audit?again' }, s);
    expect(out.map((v) => v.name)).toEqual(['v5', 'v7', 'v6', 'v4', 'v3', 'v2']);
    expect(readSavedViews(s)).toEqual(out);
  });
  it('reads a broken or foreign store as none and survives a store that refuses', () => {
    expect(readSavedViews({ getItem: () => '{' })).toEqual([]);
    expect(readSavedViews({ getItem: () => JSON.stringify([{ name: 'x', hash: 'javascript:alert(1)' }]) })).toEqual([]);
    expect(readSavedViews({ getItem: () => '{}' })).toEqual([]);
    expect(saveView({ name: 'a', hash: '#/audit' }, { getItem: () => null, setItem: () => { throw new Error('quota'); } })).toEqual([{ name: 'a', hash: '#/audit' }]);
    expect(readSavedViews(null)).toEqual([]);
  });
});

describe('what an agent did (#640)', () => {
  it('names an agent as an agent, its name in the title, and the person it acted for', () => {
    expect(actorLabel('agent:refunds-agent on behalf of alice@acme.io')).toEqual({ who: 'an agent', title: 'refunds-agent', onBehalfOf: 'alice@acme.io' });
    expect(actorLabel('bob@acme.io')).toEqual({ who: 'bob@acme.io', title: 'bob@acme.io', onBehalfOf: '' });
    expect(actorLabel('')).toEqual({ who: 'unknown actor', title: 'unknown actor', onBehalfOf: '' });
  });
  it('reads the verb and the time of day', () => {
    expect(actionVerb(ev({ action: 'proposed' }))).toBe('Proposed');
    expect(actionVerb(ev({ action: '' }))).toBe('Contract');
    expect(clockOf('2026-11-20T10:00:00Z')).toMatch(/^\d{2}:\d{2}$/);
    expect(clockOf('nope')).toBe('');
  });
  it('finds the newest proposal nothing published since', () => {
    const p5 = ev({ action: 'proposed', tags: ['5.0.0'], digest: 'sha256:5', time: '2026-11-20T10:00:00Z' });
    const p43 = ev({ action: 'proposed', tags: ['4.3.0'], digest: 'sha256:43p', time: '2026-11-20T11:00:00Z' });
    const pub43 = ev({ action: 'published', tags: ['4.3.0'], digest: 'sha256:43', time: '2026-11-20T11:01:00Z' });
    const refused = ev({ action: 'refused', subject: 'sha256:5', time: '2026-11-20T10:00:01Z' });
    const p6 = ev({ action: 'proposed', tags: ['6.0.0'], digest: 'sha256:6', time: '2026-11-20T12:00:00Z' });
    expect(pendingProposals([pub43, refused, p5, p43])).toEqual([p5]);
    expect(pendingProposals([p5, p6])).toEqual([p6, p5]);
    expect(pendingProposals([pub43, refused])).toEqual([]);
    expect(refOf(p5)).toBe('oci://ghcr.io/acme/payments@sha256:5');
  });
  it('steps to the revision a version changed from', () => {
    const revs = [{ key: 'a@1', label: '4.10.0' }, { key: 'a@2', label: '4.9.0' }, { key: 'a@3' }];
    expect(changedFrom(revs, 'a@1')).toBe('a@2');
    expect(changedFrom(revs, 'a@3')).toBe('');
    expect(changedFrom(revs, 'a@9')).toBe('');
  });
  it('finds the approval an agent was refused on a change', () => {
    const r = ev({ action: 'refused', code: 'AgentsMayNotApprove', subject: 'sha256:w2' });
    expect(agentRefusal([ev({ action: 'refused', code: 'Other', subject: 'sha256:w2' }), r], 'oci://demo/refunds-worker@sha256:w2')).toBe(r);
    expect(agentRefusal([r], 'oci://demo/refunds-worker@sha256:w3')).toBeNull();
    expect(agentRefusal([ev({ action: 'refused', code: 'AgentsMayNotApprove' })], 'x')).toBeNull();
  });
});
