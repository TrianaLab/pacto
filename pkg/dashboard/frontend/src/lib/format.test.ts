import { describe, it, expect } from 'vitest';
import { statusClass, actorWord } from './format.ts';

describe('statusClass', () => {
  it('maps Compliant to ok', () => expect(statusClass('Compliant')).toBe('ok'));
  it('maps Warning to warn', () => expect(statusClass('Warning')).toBe('warn'));
  it('maps NonCompliant to err', () => expect(statusClass('NonCompliant')).toBe('err'));
  it('maps Invalid to err', () => expect(statusClass('Invalid')).toBe('err'));
  // One state, one colour. Unknown was blue here, amber in the distribution legend and
  // grey on the graph canvas -- three renderings on one screen. Neutral is the answer,
  // drawn as the hatch wherever it is a fill: never a status tone and never green.
  it('maps Unknown to neutral, the same tone the legends and the graph draw it in', () => expect(statusClass('Unknown')).toBe('neutral'));
  it('maps Reference to reference', () => expect(statusClass('Reference')).toBe('reference'));
  it('maps NotEvaluated to neutral', () => expect(statusClass('NotEvaluated')).toBe('neutral'));
  it('maps undefined to neutral', () => expect(statusClass(undefined)).toBe('neutral'));
});

describe('plural', () => {
  it('matches the noun to the figure', async () => {
    const { plural: countOf } = await import('./format.ts');
    expect(countOf(1, 'consumer')).toBe('1 consumer');
    expect(countOf(0, 'consumer')).toBe('0 consumers');
    expect(countOf(1500, 'Stage')).toBe('1,500 Stages');
    expect(countOf(2, 'entity', 'entities')).toBe('2 entities');
  });
});

describe('formatCount', () => {
  it('groups thousands', async () => {
    const { formatCount } = await import('./format.ts');
    expect(formatCount(12431)).toBe('12,431');
    expect(formatCount(7)).toBe('7');
  });
});

describe('cost currency (#600 amendment 2026-11-29: cost currency is configurable)', () => {
  it('no source file hard-codes a currency symbol or code', async () => {
    const { readFileSync, readdirSync } = await import('node:fs');
    const { join } = await import('node:path');
    const walk = (d: string): string[] => readdirSync(d, { withFileTypes: true }).flatMap((e) =>
      e.isDirectory() ? (e.name === 'generated' ? [] : walk(join(d, e.name))) : /\.(ts|svelte)$/.test(e.name) && !/\.test\.ts$/.test(e.name) ? [join(d, e.name)] : []);
    const bad = walk(join(process.cwd(), 'src')).flatMap((f) => readFileSync(f, 'utf8').split('\n').flatMap((l, i) =>
      /[€£¥₹]|['"`](EUR|USD|GBP|JPY)['"`]/.test(l) ? [`${f}:${i + 1}`] : []));
    expect(bad).toEqual([]);
  }, 30_000); // reads every source file: slow under a loaded machine
});

describe('actorWord', () => {
  it('names a service account as the agent it is and leaves a person alone', () => {
    expect(actorWord('system:serviceaccount:agents:pay-agent')).toBe('pay-agent (agent)');
    expect(actorWord('repo:acme/payments:ref:refs/heads/main')).toBe('acme/payments (main)');
    expect(actorWord('alice@example.com')).toBe('alice@example.com');
    // Pacto's own controllers read as Pacto, never as an agent named after their service account (r4 M12)
    expect(actorWord('system:serviceaccount:pacto-system:pacto-operator-delivery')).toBe('Pacto');
    expect(actorWord('verified by keyless system:serviceaccount:agents:pay-agent on behalf of dana')).toBe('verified by keyless pay-agent (agent) on behalf of dana');
  });
});

// r14 M7 done safely: one user formatter, names from the people directory only
describe('personName and actorWord', () => {
  it('reads the signed-in person by their name and everyone else in full, with no issuer prefix', async () => {
    const { personName } = await import('./format.ts');
    const { session } = await import('./session.svelte.ts');
    expect(actorWord('approved by oidc:alice@example.com')).toBe('approved by alice@example.com');
    session.data = { name: 'Alice', user: 'alice@example.com' } as never;
    expect(actorWord('approved by oidc:alice@example.com and bob@example.com')).toBe('approved by Alice and bob@example.com');
    expect(personName('ALICE@example.com')).toBe('Alice');
    expect(personName('alice@northwind.example')).toBe('alice@northwind.example');
    session.data = null;
    // a host's people directory names the people it lists, by id or email
    (globalThis as unknown as { __pactoPeople?: unknown }).__pactoPeople = [['sam', 'Sam', 'payments lead', 'sam@example.com', ['payments']]];
    try { expect(actorWord('approved by oidc:sam@example.com')).toBe('approved by Sam'); expect(personName('dana@example.com')).toBe('dana@example.com'); }
    finally { delete (globalThis as unknown as { __pactoPeople?: unknown }).__pactoPeople; }
  });
});

// R10-36 and R10-34: the one joiner and the one duration formatter
import { joinParts, hoursText, bucketAgo, agoText } from './format.ts';
describe('joinParts drops an empty or repeated-unknown part with its separator (R10-36)', () => {
  it.each([
    [['version unknown', 'unknown'], 'version unknown'],
    [['consumers unknown', ''], 'consumers unknown'],
    [['', 'a', null, 'b', false], 'a · b'],
    ['consumers unknown · ', 'consumers unknown'],
    [' · a ·  · b · ', 'a · b'],
    [['unknown', 'held 2 h'], 'unknown · held 2 h'],
  ] as const)('%j reads %j', (parts, want) => expect(joinParts(parts as never)).toBe(want));
});
describe('the one duration formatter (R10-34)', () => {
  it('writes hours, ages and bucket ages', () => {
    expect(hoursText(3.7 * 3600)).toBe('3.7 h');
    expect(hoursText(12.4 * 3600)).toBe('12 h');
    expect(bucketAgo(0, true)).toBe('This week');
    expect(bucketAgo(2, false)).toBe('2d ago');
    expect(agoText(undefined)).toBe('never');
    expect(agoText(new Date(Date.now() - 7200e3).toISOString())).toBe('2 h ago');
  });
});

// R12-38 (RC-minor): one pluralizer, the regular English plural
import { pluralOf, plural as pl } from './format.ts';
describe('the one pluralizer', () => {
  it('writes the regular English plural', () => {
    expect(['dependency', 'day', 'policy', 'key', 'process', 'box', 'match', 'service'].map(pluralOf)).toEqual(['dependencies', 'days', 'policies', 'keys', 'processes', 'boxes', 'matches', 'services']);
    expect(pl(2, 'dependency')).toBe('2 dependencies');
    expect(pl(10171, 'service')).toBe('10,171 services');
  });
});
