import { describe, expect, it } from 'vitest';
import { auditQuery, chains, exportName, auditCommand, kindLabel, versionOf, actorParts, isProblem, stripDays, listOf, type AuditEvent } from './audit.ts';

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
    const d = stripDays([{ day: '2026-11-21T00:00:00Z', count: 4 }], 3, NOW);
    expect(d.map((x) => x.count)).toEqual([0, 4, 0]);
  });
});
