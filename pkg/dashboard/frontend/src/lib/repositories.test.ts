import { describe, it, expect } from 'vitest';
import { callerWord, planTone, planWord, badgeSnippet, repositorySegments, repositoryQuery, repositoryKeyOf, repositoryFigureModel, BADGE_METRICS, MAX_REPOSITORY_MARKS } from './repositories.ts';

describe('repository words', () => {
  it('says every caller in words, and unknown is never connected', () => {
    expect(callerWord('old')).toBe('CI on an old version (pacto-actions)');
    expect(callerWord('workflow')).toBe('CI from its own workflow');
    expect(callerWord('v2')).toBe('CI unknown');
    expect(callerWord('none')).toBe('No CI run');
    expect(callerWord('unknown')).toBe('CI unknown');
    expect(callerWord(undefined)).toBe('CI unknown');
    expect(callerWord('anything-else')).toBe('CI unknown');
  });

  it('says every plan state with the D9 words', () => {
    expect(planWord('clear')).toBe('checked');
    expect(planWord('blocked')).toBe('blocked');
    expect(planWord('unverified')).toBe('unverified');
    expect(planWord('none')).toBe('no CI run');
    expect(planWord('unknown')).toBe('unknown');
    expect(planWord(undefined)).toBe('unknown');
    for (const s of ['clear', 'blocked', 'unverified', 'none', 'unknown']) {
      expect(planWord(s)).not.toMatch(/compliant|proves|impossible/i);
    }
  });

  it('gives the ok tone to a clear plan only', () => {
    expect(planTone('clear')).toBe('ok');
    expect(planTone('blocked')).toBe('err');
    expect(planTone('unverified')).toBe('warn');
    expect(planTone('none')).toBe('neutral');
    expect(planTone('unknown')).toBe('neutral');
    expect(planTone(undefined)).toBe('neutral');
    expect(planTone('something')).toBe('neutral');
  });
});

describe('badgeSnippet', () => {
  it('is a Markdown image linked to the repository page', () => {
    expect(badgeSnippet('https://pacto.acme.io', 'payments', 'ci-plan', 'github.com/acme/payments')).toBe(
      '[![Pacto ci-plan for payments](https://pacto.acme.io/badge/payments/ci-plan.svg)](https://pacto.acme.io/#/fleet/repositories/github.com%2Facme%2Fpayments)',
    );
  });

  it('escapes the service name in the URL and the Markdown brackets in the text', () => {
    const s = badgeSnippet('https://p.example/', 'a b]c', 'match', 'github.com/x/y');
    expect(s).toContain('https://p.example/badge/a%20b%5Dc/match.svg');
    expect(s).toContain('[![Pacto match for a b\\]c]');
    expect(s).not.toContain('example//badge');
  });

  it('lists the three metrics the endpoint serves', () => {
    expect(BADGE_METRICS).toEqual(['ci-plan', 'completeness', 'match']);
  });
});

describe('repositorySegments', () => {
  it('partitions a tally into the lens segments, the gap from the one gap count', () => {
    const segs = repositorySegments({ byCaller: { old: 4, workflow: 1, none: 3, unknown: 2 }, byPlan: { clear: 1, blocked: 5, unverified: 6, none: 0, unknown: 7 }, gaps: 2 });
    expect(segs.map((s) => [s.key, s.n])).toEqual([['workflow', 1], ['old', 4], ['gap', 2], ['blocked', 5], ['unverified', 6], ['unknown', 2]]);
    expect(segs.find((s) => s.key === 'old')?.tone).toBe('warn');
    expect(segs.find((s) => s.key === 'blocked')?.tone).toBe('err');
    expect(segs.some((s) => s.tone === 'ok')).toBe(false);
    expect(segs.every((s) => s.label.length > 0)).toBe(true);
  });

  it('reads a missing tally as zeroes', () => {
    expect(repositorySegments(undefined).every((s) => s.n === 0)).toBe(true);
  });

  it('maps each URL value to its filter and an unknown one to none', () => {
    expect(repositoryQuery('gap')).toEqual({ noCi: true });
    expect(repositoryQuery('old')).toEqual({ caller: 'old' });
    expect(repositoryQuery('blocked')).toEqual({ plan: 'blocked' });
    expect(repositoryQuery('unknown')).toEqual({ caller: 'unknown' });
    expect(repositoryQuery('v2')).toEqual({});
    expect(repositoryQuery('')).toEqual({});
  });
});

describe('repositoryKeyOf', () => {
  it('writes a repository URL as the fleet keys it', () => {
    expect(repositoryKeyOf('https://GitHub.com/Acme/Payments.git')).toBe('github.com/Acme/Payments');
    expect(repositoryKeyOf('http://gitlab.com/acme/x/')).toBe('gitlab.com/acme/x');
    expect(repositoryKeyOf('github.com/acme/x')).toBe('github.com/acme/x');
    expect(repositoryKeyOf('HOST')).toBe('host');
  });
});

describe('repositoryFigureModel', () => {
  const refs = (n: number, p: string) => Array.from({ length: n }, (_, i) => ({ key: `${p}${i}`, label: `${p}${i}` }));
  it('names at most four a side and counts the rest, within the 20-mark figure rule', () => {
    const m = repositoryFigureModel('x', refs(7, 'o'), refs(9, 's'), 240);
    expect(m.owners).toHaveLength(MAX_REPOSITORY_MARKS);
    expect(m.services).toHaveLength(MAX_REPOSITORY_MARKS);
    expect(m.ownersMore).toBe(3);
    expect(m.servicesMore).toBe(236);
    // Nodes (both sides and the hub) plus one wire each.
    expect(m.owners.length + m.services.length + 1 + m.wires.length).toBeLessThanOrEqual(20);
    expect(m.alt).toBe('x publishes 240 services, owned by 7 owners.');
  });
  it('says when no owner is known', () => {
    expect(repositoryFigureModel('x', [], refs(1, 's'), 1).alt).toBe('x publishes 1 service, with no known owner.');
  });
});
