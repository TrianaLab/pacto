// R6-16 (RC33): the class detector of per-object event sections. For every ref an Audit section is mounted with on any
// page (read from the views), every event the section keeps is about that exact object: a service's section never lists
// another service's promotions, a vulnerability's only the events that name it, a Stage's only its environment's; every
// row link carries focus and the way back (from, fl); a group's log is one scope chip; a Changes tab's evidence is its own.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { subjectOf, sectionSubject, about, eventsAbout, recordHref, scopeChip, evidenceAbout } from './events.ts';
import type { AuditEvent } from '../api/audit.ts';

const ev = (o: Partial<AuditEvent>): AuditEvent => ({ digest: 'sha256:' + Math.random().toString(16).slice(2).padEnd(64, '0'), kind: 'application/vnd.pacto.bundle', label: 'revision not named', registry: 'r', repository: 'acme/x', time: '2026-12-01T00:00:00Z', verdict: 'verified', words: 'stored', ...o });
const EVENTS = [
  ev({ object: 'payments-api', tags: ['1.2.0'], version: '1.2.0', environment: 'prod' }),
  ev({ object: 'payments-api', tags: ['1.1.0'], version: '1.1.0', environment: 'staging' }),
  ev({ object: 'newsletter-service', tags: ['0.3.0'], version: '0.3.0', environment: 'prod' }),
  ev({ object: 'ledger', tags: ['2.0.0'], version: '2.0.0', environment: 'prod' }),
  ev({ object: 'payments-api', tags: ['CVE-2026-1234'], kind: 'application/vnd.pacto.vex' }),
  ev({ object: 'payments-api/db', environment: 'dev' }),
];

// every ref an Audit section is mounted with in the views, as written there
const VIEWS = join(__dirname, '../../views');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });
const REFS = [...new Set(files(VIEWS).flatMap((f) => [...readFileSync(f, 'utf8').matchAll(/<AuditSection\b[^>]*\bref=(?:"([^"]+)"|\{([^}]+)\})/g)].map((m) => (m[1] ?? m[2]).replace(/\{[^}]+\}/g, 'x').split('/')[0])))];

const SAMPLE: Record<string, [string, string[], (e: AuditEvent) => boolean]> = {
  service: ['service/payments-api', ['payments-api'], (e) => e.object === 'payments-api'],
  version: ['service/payments-api@1.2.0', ['payments-api'], (e) => e.object === 'payments-api' && e.tags?.[0] === '1.2.0'],
  vulnerability: ['vulnerability/CVE-2026-1234', ['payments-api', 'newsletter-service', 'ledger'], (e) => !!e.tags?.includes('CVE-2026-1234')],
  stage: ['stage/payments-api/prod', ['payments-api'], (e) => e.object === 'payments-api' && e.environment === 'prod'],
  data: ['data/payments-api/db', ['payments-api/db'], (e) => e.object === 'payments-api/db'],
  domain: ['domain/payments', ['payments-api', 'ledger'], (e) => ['payments-api', 'ledger'].includes(e.object ?? '')],
  environment: ['environment/prod', [], (e) => e.environment === 'prod'],
};

describe('a per-object section lists its own object only (R6-16, RC33)', () => {
  it('reads every section ref the views mount', () => expect(REFS.length).toBeGreaterThan(8));
  for (const [name, [ref, objs, own]] of Object.entries(SAMPLE)) it(`${name}: every kept event is about ${ref}`, () => {
    const kept = eventsAbout(EVENTS, subjectOf(ref), objs);
    expect(kept.length).toBeGreaterThan(0);
    expect(kept.every(own)).toBe(true);
    expect(EVENTS.filter((e) => !kept.includes(e)).some(own)).toBe(false);
  });
  it('every mounted kind parses to a subject: a group or one object', () => {
    for (const k of REFS) { const s = subjectOf(`${k}/x`); expect(s.kind, k).toBe(k.includes('{') ? 'object' : k); }
  });
  it('a service section never keeps another service, whatever the page asked the log for', () => {
    expect(EVENTS.filter((e) => about(e, subjectOf('service/payments-api'), ['payments-api', 'newsletter-service'])).some((e) => e.object === 'newsletter-service')).toBe(false);
  });
  it('each row opens its own record with focus and the way back', () => {
    location.hash = '#/services/payments-api?tab=history';
    const h = new URLSearchParams(recordHref(EVENTS[0].digest, { label: 'payments-api' }).split('?')[1]);
    expect(h.get('focus')).toBe(EVENTS[0].digest);
    expect(h.get('from')).toBe('#/services/payments-api?tab=history');
    expect(h.get('fl')).toBe('payments-api');
    // R18-10 (RC52): opening a record keeps the reader's Showing (the record is read by its id whatever the Showing)
    expect(h.get('show')).toBeNull();
  });
  it('a group scope is one chip', () => {
    expect(scopeChip(subjectOf('domain/payments'), 'payments')).toBe('domain payments');
    expect(scopeChip(subjectOf('service/payments-api'), 'payments-api')).toBe('payments-api');
  });
  it("a Changes tab's evidence is its own service's", () => {
    // R15-fields: the service a limitation names is its served field, never read out of the message
    const items = [{ code: 'EXTERNAL_CATALOG_MISMATCH', message: 'newsletter-service@sha256:abc does not match the catalog', service: 'newsletter-service' }, { code: 'X', message: 'payments-api@sha256:def is unsigned', service: 'payments-api' }, { code: 'Y', message: 'a source did not answer' }];
    expect(evidenceAbout('payments-api', items).map((x) => x.code)).toEqual(['X', 'Y']);
  });
});

describe('sectionSubject', () => {
  it('a section that asks for several objects is about all of them, its log on those objects', () => {
    const s = sectionSubject('ladder/platform-map', '', ['platform-map', 'payments-api']);
    expect(s.group && s.members).toBe(true);
    expect(about(ev({ object: 'payments-api' }), s, ['platform-map', 'payments-api'])).toBe(true);
  });
  it('one object stays one object', () => expect(sectionSubject('offering/pg', '', ['pg']).group).toBe(false));
  it('a vulnerability keeps its own match: its count is its rows', () => expect(sectionSubject('vulnerability/CVE-x', '', ['a', 'b']).group).toBe(false));
});

// R8-14 (RC33): the class detector of a focus or a chain that drops the page's scope. Every Audit log read in the views
// and the kit (the list, the chain view, a zoomed event) passes the page's query on whole: none clears its scope or teams,
// so the chain with a focus never counts more than the list without it (210 chains over a list of 58).
describe('a focus narrows the Audit log, never widens it (R8-14)', () => {
  const APP = join(__dirname, '../..');
  const all = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? all(p) : /\.(ts|svelte)$/.test(f) && !f.endsWith('.test.ts') ? [p] : []; });
  it('no audit read clears the scope or the teams of its query', () => {
    const bad = [...all(join(APP, 'views')), ...all(join(APP, 'kit'))].flatMap((f) => {
      const s = readFileSync(f, 'utf8');
      return [...s.matchAll(/readAudit(?:Wide|Page)?\(([^;\n]*)/g)].filter((m) => /\b(scope|teams)\s*:\s*undefined\b/.test(m[1])).map((m) => `${f}: ${m[0].slice(0, 120)}`);
    });
    expect(bad).toEqual([]);
  });
});
