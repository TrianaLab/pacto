import { describe, it, expect } from 'vitest';
import { sigOf, advIds, agentSaid, MACHINE, PACTO_COMMANDS } from './vocab.ts';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { complianceTone, complianceWord, swTone, money } from './kit.ts';

describe('compliance vocabulary', () => {
  it.each([
    ['Compliant', 'ok', 'compliant'], ['NonCompliant', 'err', 'not compliant'], ['Invalid', 'err', 'invalid'],
    ['Warning', 'warn', 'warning'], ['Unknown', 'unknown', 'unknown'], ['Reference', 'reference', 'not judged'],
    ['NotEvaluated', 'reference', 'not evaluated'], ['Bogus', 'unknown', 'unknown'], [undefined, 'unknown', 'unknown'],
  ])('%s is %s and reads %s', (s, tone, word) => {
    expect(complianceTone(s)).toBe(tone);
    expect(complianceWord(s)).toBe(word);
  });
  it('never reads a status it does not know as compliant', () => expect(complianceTone('compliant')).toBe('unknown'));
});

describe('signature vocabulary (D5)', () => {
  it.each([
    ['verified', 'ok'], ['signed', 'ok'], ['unsigned', 'unknown'], ['untrusted', 'warn'], ['dangling', 'err'],
    ['invalid', 'err'], ['unverified', 'err'], ['not-checked', 'unknown'], ['unknown', 'unknown'], ['nonsense', 'unknown'],
  ])('%s is %s', (v, tone) => expect(sigOf(v)[0]).toBe(tone));
  it('a dangling event is an error whatever its verdict', () => expect(sigOf({ verdict: 'verified', dangling: true })).toEqual(sigOf('dangling')));
  it('reads a missing verdict as unknown', () => expect(sigOf(null)).toEqual(sigOf('unknown')));
});

describe('sw tones', () => {
  it.each([['verified', 'ok'], ['pass', 'ok'], ['expired', 'warn'], ['fail', 'err'], ['unsigned', 'unknown'], ['reference', 'unknown'], ['x', 'unknown']])('%s is %s', (s, t) => expect(swTone(s)).toBe(t));
});

describe('money', () => {
  it('names the currency and keeps cents only under 10', () => {
    expect(money(1234, 'EUR')).toMatch(/EUR/);
    expect(money(1234, 'EUR')).not.toMatch(/[.,]\d\d\b(?!\d)/);
    expect(money(4.5, 'USD')).toMatch(/4[.,]50/);
  });
});

// #600 M15l: one word per security concept (SECW). A security page that names the exception's date, the SBOM, the VEX
// download or the rescan command another way fails here.
describe('security vocabulary (M15l)', () => {
  const SEC = ['views/arrives/ViewVuln.svelte', 'views/arrives/ExceptionForm.svelte', 'views/arrives/VexForm.svelte', 'views/arrives/VRing.svelte', 'views/entity/SecSection.svelte', 'views/entity/ViewContract.svelte', 'views/ops/SrcHub.svelte', 'data/api/vulns.ts', 'data/api/audit.ts'];
  const BANNED = [/Last day it covers/, /Change until/, /new until/, /until \{/, /covers it until/, /accepted by an exception/, /approved exception/, /oftware inventory/, /'pacto ci --publish'/, /Record a VEX statement/, /'VulnerabilityException/, /VEX recorded/];
  it.each(SEC)('%s uses the security words', (f) => {
    const src = readFileSync(join(__dirname, '..', f), 'utf8');
    for (const re of BANNED) expect(src, `${f} says ${re}`).not.toMatch(re);
  });
  it('reads the advisory ids a gate refusal names, once each', () => {
    expect(advIds('2 vulnerabilities at or above high: CVE-2026-48213, GHSA-abcd-1234-wxyz, CVE-2026-48213')).toEqual(['CVE-2026-48213', 'GHSA-abcd-1234-wxyz']);
    expect(advIds('the revision deploys no image')).toEqual([]);
  });
});

describe('agent sentence (M16 phase 11)', () => {
  it('derives the row from the tools and environments, never a tool name', () => {
    expect(agentSaid(['pacto_block_list'])).toBe('can read everything');
    expect(agentSaid(['pacto_block_plan'], ['test'])).toBe('can draft changes in test; a person approves each one');
    expect(agentSaid(['pacto_block_plan'], ['test', 'staging', 'prod'])).toBe('can draft changes in test, staging and prod; a person approves each one');
    expect(agentSaid(['pacto_block_plan'])).toBe('can draft changes; a person approves each one');
  });
});

describe('the cli rule (13b-2)', () => {
  const cli = MACHINE.find(([r]) => r === 'cli')![1];
  it('names every pacto command the CLI reference documents, and no other', () => {
    const doc = readFileSync(join(__dirname, '../../../../../../docs/cli-reference.md'), 'utf8');
    expect(PACTO_COMMANDS).toEqual([...new Set([...doc.matchAll(/^## `pacto ([a-z-]+)/gm)].map((m) => m[1]))].sort());
    expect(cli.source).toBe(`\\bpacto (?:${PACTO_COMMANDS.join('|')})\\b`);
  });
  it('flags a CLI line, never an entity named pacto beside a word', () => {
    expect(cli.test('run pacto block plan offering/x')).toBe(true);
    expect(cli.test('pacto fleet entities --kind offering')).toBe(true);
    expect(cli.test('oidc-auth Used by 0 services pacto provided by pacto')).toBe(false);
    expect(cli.test('pacto\ncluster. kubeconfigEntry'), 'two text nodes never make one CLI line').toBe(false);
  });
});
