// R13-14 (RC64): one Review verdict for every flow. For every flow (the builder, the offer wizard, a golden path, Connect, a
// declaration) x role (publishes, sends for review) x plan (no note, an advisory note, an unread proof, a finding, a
// problem): data/changeFlow verdictOf gives exactly one sentence; an unread proof is conformance unknown, never "found no
// problem"; a person whose change goes to the owning team reads "send for review", never "Ready to publish". Then ChangeFlow
// itself, rendered with a plan whose note says its proofs could not be read, says one verdict and never "Ready to publish".
// And every Review sentence generator routes through it: no file but kit/readiness.ts words a ready verdict.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { mount, unmount, flushSync, tick, createRawSnippet } from 'svelte';
import { verdictOf, CONFORMANCE_UNKNOWN } from '../data/changeFlow.ts';
import ChangeFlow from './ChangeFlow.svelte';
import { createBlockFlow } from '../data/blockFlow.svelte.ts';
import { api } from '../../lib/api.ts';
import { resetPending } from '../data/write.ts';
import type { Finding, Step } from './readiness.ts';
import { fromServer } from '../data/served.ts';
import type { PlanNote } from '../data/changeFlow.ts';

// R15-fields: the server codes an unread proof (ConformanceUnknown, marked a warning); the words are never matched
const PROOF: PlanNote = { code: CONFORMANCE_UNKNOWN, message: 'oci://reg.io/acme/adapters/postgresql/aws-rds:1.1.0: its conformance proofs could not be read: unauthorized', person: 'Conformance unknown: Pacto could not read the proofs of aws-rds 1.1.0.', warning: true };
// an advisory note that happens to say "could not be read" is no finding: the server did not mark it
const ADVISORY: PlanNote = { code: 'AvailabilityUnchecked', message: 'the platform map could not be read' };
const PLANS: [string, { findings: Finding[]; planNotes: PlanNote[]; next?: Step[]; refused?: boolean }][] = [
  ['clean', { findings: [], planNotes: [] }],
  ['advisory note', { findings: [], planNotes: [ADVISORY] }],
  ['unread proof', { findings: [], planNotes: [PROOF] }],
  ['warning', { findings: [fromServer({ code: 'NoBackup', message: 'db keeps no backup in prod.' })], planNotes: [] }],
  ['refused and unread proof', { findings: [], planNotes: [PROOF], refused: true }],
  ['next step only', { findings: [], planNotes: [], next: [{ code: 'deliver', text: 'Follow pay 1.2.0 on its page.' }] }],
];
const FLOWS = ['builder', 'offer', 'golden-path', 'connect', 'declare'];
const ROLES: [string, boolean][] = [['publishes', false], ['sends for review', true]];

describe('R13-14: one verdict for every flow, role and plan (RC64)', () => {
  for (const f of FLOWS) for (const [role, sends] of ROLES) for (const [plan, p] of PLANS) it(`${f}, ${role}, ${plan}`, () => {
    const v = verdictOf({ ...p, sends });
    expect(typeof v.text).toBe('string');
    const unread = p.planNotes.some((n) => n.code === CONFORMANCE_UNKNOWN);
    if (unread) {
      expect(v.state, 'an unread proof is never ok').not.toBe('ok');
      expect(v.findings.some((x) => x.code === CONFORMANCE_UNKNOWN && /Conformance unknown/.test(x.text))).toBe(true);
    }
    if (plan === 'advisory note') expect(v.state, 'a note the server does not mark is no finding').toBe('ok');
    if (v.state !== 'ok') expect(v.text).not.toMatch(/found no problem/);
    if (sends) { expect(v.text).toMatch(/send it for review|send for review/); expect(v.text).not.toMatch(/publish/i); }
    else expect(v.text).not.toMatch(/review/);
    expect(v.findings.some((x) => x.code === 'deliver'), 'a next step never lowers the verdict').toBe(false);
  });
});

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); resetPending(); });
const settle = async () => { await new Promise((ok) => setTimeout(ok)); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const edit = createRawSnippet(() => ({ render: () => '<p>form</p>' }));

describe('R13-14: ChangeFlow reads every plan note into its one verdict', () => {
  it('a plan whose conformance proofs could not be read is never "Ready to publish" or "found no problem"', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering', name: 'rds-postgres', declarations: 'x: 1\n', intentDigest: 'sha256:o', notes: [PROOF] } as never);
    const flow = createBlockFlow(() => [{ kind: 'offering', name: 'rds-postgres', edit: { 'service.owner.team': 'platform' } }]);
    const d = document.createElement('div'); document.body.append(d);
    apps.push(mount(ChangeFlow, { target: d, props: { flow, kind: 'offering', name: 'rds-postgres', home: '#/offerings/rds-postgres', edit, sentences: [{ text: 'Offers rds-postgres 0.1.0' }] } }));
    flushSync();
    d.querySelector<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
    const verdicts = [...d.querySelectorAll('[data-cf-verdict]')];
    expect(verdicts).toHaveLength(1);
    expect(verdicts[0].getAttribute('data-cf-verdict')).toBe('warn');
    expect(d.textContent).not.toMatch(/Ready to publish|found no problem/);
    expect(d.querySelector(`[data-cf-check="${CONFORMANCE_UNKNOWN}"]`)?.textContent).toMatch(/Conformance unknown/);
  });
});

describe('R13-14: every Review verdict sentence routes through the one verdict', () => {
  const APP = join(__dirname, '..');
  const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : /\.(svelte|ts)$/.test(e.name) && !e.name.includes('.test.') ? [join(dir, e.name)] : []));
  it('no file but kit/readiness.ts and data/changeFlow.ts words a ready verdict', () => {
    const bad = walk(APP).map((f) => ({ rel: relative(APP, f).split('\\').join('/'), src: readFileSync(f, 'utf8') }))
      .filter((f) => !['kit/readiness.ts', 'data/changeFlow.ts'].includes(f.rel) && /['`"](Ready to publish|Ready to send for review)\b/.test(f.src)).map((f) => f.rel);
    expect(bad).toEqual([]);
  });
});

describe('R13-14: owner, domain and summary of a published service have one editor (OwnerEdit)', () => {
  it('the builder panel of a published service draws no owner, domain or name field of its own', async () => {
    const { serviceSchema } = await import('../views/arrives/canvas.ts');
    expect(Object.keys(serviceSchema(false, false).properties ?? {})).toEqual([]);
    const src = readFileSync(join(__dirname, '../views/arrives/ServiceBuilder.svelte'), 'utf8');
    expect(src).toMatch(/serviceSchema\(fresh, fresh && /);
    for (const f of ['views/arrives/ServiceBuilder.svelte', 'views/entity/ViewService.svelte']) {
      const tags = readFileSync(join(__dirname, '..', f), 'utf8').match(/<OwnerEdit\b[^>]*kind="service"[^>]*>|<OwnerEdit\b(?![^>]*kind=)[^>]*>/g) ?? [];
      for (const t of tags) expect(t, `${f}: the one owner form carries the domain`).toMatch(/domain=/);
    }
  });
});
