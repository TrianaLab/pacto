// round 3 W13 (RC21) property test: every finding code Pacto can raise (pkg/finding's registry and the fleet's attention
// codes) and every attention category resolves to one cause: a family and its title, who is asked to fix it, and a next
// step into a control that exists (a route the app draws, a Stage the operation runs on), never a link back to the page.
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { causeOf } from './cause.ts';
import { CATEGORIES, familyOf, FAMILY_TITLE } from '../../data/api/findings.ts';
import { nextStepOf } from '../../data/fix.ts';
import { askedToFix } from '../../kit/kit.ts';
import { route } from '../../router.ts';
import openapi from '../../../lib/generated/openapi.json' with { type: 'json' };
import { fromWire } from '../../data/fact.svelte.ts';

const repo = join(__dirname, '../../../../../../..');
const findingCodes = [...readFileSync(join(repo, 'pkg/finding/codes.go'), 'utf8').matchAll(/^\s+Code[A-Za-z0-9]+\s+(?:Code\s+)?=\s+"([A-Za-z_0-9]+)"/gm)].map((m) => m[1]);
const fleetDir = join(repo, 'pkg/fleet');
const attentionCodes = [...new Set(readdirSync(fleetDir).filter((f) => f.endsWith('.go') && !f.endsWith('_test.go')).flatMap((f) => [...readFileSync(join(fleetDir, f), 'utf8').matchAll(/Code:\s*"([A-Z][A-Z_0-9]+)"/g)].map((m) => m[1])))];
const schemas = (openapi as unknown as { components: { schemas: Record<string, { properties?: Record<string, { enum?: string[] }> }> } }).components.schemas;
const categories = schemas.ProductAttentionItem.properties!.category.enum!;
const verbs = [undefined, ...schemas['Fleet.NextAction'].properties!.verb.enum!];

describe('every finding has one cause, owner and next step (W13 RC21)', () => {
  it('reads the codes it iterates', () => {
    expect(findingCodes.length).toBeGreaterThan(100);
    expect(attentionCodes.length).toBeGreaterThan(10);
    expect(categories.length).toBeGreaterThan(10);
  });
  it('maps every attention category to a family with a title', () => {
    for (const c of categories) { expect(CATEGORIES, c).toContain(c); expect(FAMILY_TITLE[familyOf(c)], c).toBeTruthy(); }
  });
  for (const code of [...findingCodes, ...attentionCodes]) {
    it(code, () => {
      for (const category of categories) for (const verb of verbs) {
        const it0 = { code, category, severity: 'error', label: 'orders', service: 'orders', summary: 's', reason: 'r', owner: 'shop', entity: { label: 'orders', environment: 'prod', kind: 'target' }, ...(verb ? { nextAction: { verb, cli: 'pacto ci' } } : {}) } as never;
        const c = causeOf(it0);
        expect(c.title, `${code} ${category}`).toBeTruthy();
        expect(askedToFix('shop')).toMatch(/shop/);
        for (const here of ['#/', '#/services/orders', '#/stages/orders/prod']) {
          const n = nextStepOf(it0, here);
          const r = route(n.href);
          expect(r.kind, `${code} ${category} ${verb}: ${n.href}`).toBe('area');
          expect(n.label, `${code} ${category} ${verb}`).toBeTruthy();
          // never back to the page the drill stands on
          expect(n.href.split('?')[0] === here && !n.href.includes('?'), `${code} ${category} ${verb} loops on ${here}`).toBe(false);
          if (c.fixTo) expect(c.fixTo.split('?')[0]).toBe(n.href.split('?')[0]);
          // R4-07: an editor step opens on the part to fix, never a bare ?edit=1 with nothing in view
          expect(/\?edit=1$/.test(n.href), `${code} ${category} ${verb}: bare editor ${n.href}`).toBe(false);
          if (n.flow === 'editor') expect(new URLSearchParams(n.href.split('?')[1]).get('focus'), `${code} ${category} ${verb}`).toBeTruthy();
        }
      }
    });
  }
});

// a next step reads as a person's step; the CLI run it ends on is the agent's (W13: "… and run pacto ci")
import { personStep } from './cause.ts';
it('drops the CLI run a next step ends on', () => {
  expect(personStep('Add evidence for the runbook check to the contract of chargebacks-service and run pacto ci')).toBe('Add evidence for the runbook check to the contract of chargebacks-service');
  expect(personStep('Widen the range, then run `pacto ci`.')).toBe('Widen the range.');
  expect(personStep('Set service.name in the contract.')).toBe('Set service.name in the contract.');
});

// R5-15 (RC21): every runtime conformance code pkg/finding registers (Family 1 confirmed violations, the undeclared peer,
// Family 2 evidence and the health check) has its own concrete fix naming the object it is about, opening the editor on
// that object, the Stage it runs on or Data sources; never the generic service editor. A target's drift opens its checks.
import { checkStepOf, CHECK_CODES } from '../../data/fix.ts';
const codesGo = readFileSync(join(repo, 'pkg/finding/codes.go'), 'utf8');
const block = codesGo.slice(codesGo.indexOf('// Family 1'), codesGo.indexOf('// Structural (crossfield) — capability binding'));
const runtimeCodes = [...block.matchAll(/Code\s*=\s*"([A-Z_]+)"/g)].map((m) => m[1]);
describe('every conformance check names its own fix (R5-15)', () => {
  it('reads the runtime codes', () => expect(runtimeCodes.length).toBeGreaterThan(15));
  for (const code of runtimeCodes) it(code, () => {
    expect(CHECK_CODES, `${code} has no row in data/fix.ts CHECK`).toContain(code);
    const n = checkStepOf({ code, env: 'test', subject: { kind: 'interface', name: 'http' } }, 'orders');
    expect(route(n.href).kind).toBe('area');
    expect(n.label).toMatch(/orders/);
    // R17-09 (RC21): the editor lands on the object in the check's environment (an undeclared call searched in the Add list,
    // since it is no block yet); a collector is the platform's: anyone off team platform is sent to that team's page
    const q = new URLSearchParams(n.href.split('?')[1]);
    if (n.flow === 'editor') { expect(q.get(code === 'DEPENDENCY_UNDECLARED' ? 'find' : 'focus'), `${code}: ${n.href}`).toBe('http'); expect(q.get('env')).toBe('test'); }
    else expect(n.href).toMatch(/^#\/(stages\/orders\/test|teams\/platform)$/);
  });
  it('names the object in the fix: declare fraud-service, serve the http interface', () => {
    expect(checkStepOf({ code: 'DEPENDENCY_UNDECLARED', env: 'prod', subject: { kind: 'dependency', name: 'fraud-service' } }, 'orders').label).toBe('Declare the call to fraud-service in the contract of orders, or stop the call');
    expect(checkStepOf({ code: 'INTERFACE_ABSENT', env: 'test', subject: { name: 'http' } }, 'orders').label).toMatch(/^Serve the http interface from orders/);
  });
  it('opens the checks from their drift item, never the builder', () => {
    const n = nextStepOf({ fixKey: 'checks:orders:runtime', code: 'NON_COMPLIANT', category: 'non-compliant', severity: 'error', label: 'orders', service: 'orders', entity: { label: 'orders', kind: 'target', environment: 'prod' } } as never, '#/');
    expect(n.flow).toBe('drill');
    expect(new URLSearchParams(n.href.split('?')[1]).get('drill')).toBe('checks:orders:runtime');
    expect(n.href).not.toMatch(/edit=1/);
  });
});

// R6-15 (RC21) detector: every next step the fleet writes (pkg/**/*.go NextStep) opens on an imperative verb a person acts
// on, never a noun read as a verb ("Evidence the runbook check"), so the drill's next step reads as an instruction. A new
// verb joins VERBS; a step that is a command (pacto …) is Ask an agent's and the drill drops it (personStep).
import { execFileSync } from 'node:child_process';
describe('every next step opens on a verb (R6-15, RC21)', () => {
  const VERBS = new Set(['Add', 'Assess', 'Attach', 'Check', 'Confirm', 'Declare', 'Find', 'Give', 'Make', 'Move', 'move', 'Open', 'Publish', 'Raise', 'Refresh', 'Remove', 'Renew', 'Run', 'Ship', 'pacto']);
  it('pkg NextStep literals', () => {
    const out = execFileSync('git', ['grep', '-hE', 'NextStep(:| =) +"[A-Za-z]+', '--', 'pkg/**/*.go', ':!*_test.go'], { cwd: join(__dirname, '../../../../../../..'), encoding: 'utf8' });
    // a, b = "summary", "next step" assigns the step second
    const first = out.split('\n').filter(Boolean).map((l) => { const lits = [...l.slice(l.indexOf('NextStep')).matchAll(/"([A-Za-z]+)/g)].map((m) => m[1]); return /Summary, \w+\.NextStep =/.test(l) ? lits[1] : lits[0]; });
    expect(first.length).toBeGreaterThan(10);
    expect(first.filter((w) => !VERBS.has(w))).toEqual([]);
  });
});

// R7-13 (RC21): one count per drill. The runtime drill said "4 conformance checks fail" while its node said "3 findings":
// the node counted attention items, the lede the checks. Every count the drill shows reads drillFig, for every mix of
// results, and its parts sum to its total.
import { drillRows } from '../../data/facts.registry.ts';
import { drillSaid } from './RenderDrill.svelte';
const served = (key: string, total: number, unit: string, known = true) => fromWire({ key, total, known, unit, rows: [], scope: {}, asOf: '' });
const NONE = [served('drill.error', 0, 'problem'), served('drill.warning', 0, 'warning'), served('drill.unknown', 0, "finding Pacto can't tell"), served('drill.ok', 0, 'suggestion')];
const drillFig = (items: { severity?: string | null; category?: string }[], checks: { severity?: string | null }[], runtime: boolean, tally: (ReturnType<typeof served> | null)[] = NONE) => { const rows = drillRows(items, checks, runtime); return { rows, n: rows.length, said: drillSaid(tally, rows, runtime) }; };
describe('the drill shows one count of what it lists (R7-13)', () => {
  const SEVS = ['error', 'warning', 'info'];
  it('a runtime drill words its checks by result and counts none of them (item 2)', () => {
    for (let n = 0; n <= 5; n++) for (let seed = 0; seed < 9; seed++) {
      const checks = Array.from({ length: n }, (_, i) => ({ severity: SEVS[(i * 7 + seed) % 3] }));
      const f = drillFig([{ severity: 'error', category: 'non-compliant' }], checks, true);
      expect(f.n).toBe(n);
      expect(f.said).toMatch(/^conformance checks/);
      expect(f.said, 'no figure in the words').not.toMatch(/\d/);
    }
    expect(drillFig([], [{ severity: 'error' }, { severity: 'error' }, { severity: 'warning' }, { severity: 'warning' }], true).said).toBe('conformance checks: some fail, some warn');
  });
  it('any other drill says its served four-state tally (pkg/facts drill.*), never a tally of its rows', () => {
    const tally = [served('drill.error', 1, 'problem'), served('drill.warning', 1, 'warning'), served('drill.unknown', 0, "finding Pacto can't tell", false), served('drill.ok', 0, 'suggestion')];
    // the rows hold three findings; the words are the served parts: a part Pacto cannot tell says unknown, a zero part is left out
    expect(drillFig([{ severity: 'error', category: 'invalid' }, { severity: 'error', category: 'invalid' }, { severity: 'warning', category: 'health' }], [], false, tally)).toMatchObject({ n: 3, said: "1 problem, 1 warning, unknown" });
    expect(drillFig([], [], false).said).toBe('no open finding');
    expect(drillFig([], [], false, [null, ...NONE.slice(1)]).said, 'a part still read').toBe('…');
  });
  it('the drill draws no count of its own beside drillFig', () => {
    const src = readFileSync(join(__dirname, 'RenderDrill.svelte'), 'utf8');
    expect(src).not.toMatch(/plural\([^;]*, '(finding|conformance check)'\)/);
    expect((src.match(/fig!\.said/g) ?? []).length).toBeGreaterThanOrEqual(4);
    expect(src, 'the drill counts none of its rows (item 2)').not.toMatch(/heldFigure|\.filter\([^)]*cls[^)]*\)\.length/);
  });
});

// R8-12 (RC21) property: the text and the drawing classify each row the same way. For every mix of results (checks of every
// severity; findings of every severity and every attention category) the count the lede says per class equals the number
// of drawn rows labelled with that class's word, so "2 fail, 1 warn, 1 other" never sits beside Error, Warning, Warning, Error.
import { wordOf } from '../../data/states.ts';
// a check's and a finding's word, as the server says them (pkg/facts States tone.check, tone.finding)
const CHECK_WORD = { err: wordOf('tone.check', 'err'), warn: wordOf('tone.check', 'warn'), unknown: wordOf('tone.check', 'unknown') };
const FINDING_WORD = { err: wordOf('tone.finding', 'err'), warn: wordOf('tone.finding', 'warn'), unknown: wordOf('tone.finding', 'unknown'), ok: wordOf('tone.finding', 'ok') };
describe('the drill text and its drawing agree on every row (R8-12)', () => {
  const SEVS = ['error', 'warning', 'info', 'unknown', undefined];
  it('a runtime drill: each class the lede names is a class of a row drawn with its word', () => {
    for (let n = 1; n <= 6; n++) for (let seed = 0; seed < 10; seed++) {
      const checks = Array.from({ length: n }, (_, i) => ({ severity: SEVS[(i * 3 + seed) % SEVS.length] }));
      const f = drillFig([], checks, true);
      expect(f.rows.length).toBe(n);
      for (const [word, said] of [[CHECK_WORD.err, 'some fail'], [CHECK_WORD.warn, 'some warn'], [CHECK_WORD.unknown, "Pacto can't tell for some"]] as const)
        expect(f.said.includes(said), `${f.said} vs ${word}`).toBe(f.rows.some((r) => r.word === word));
    }
  });

  it('a findings drill: the served tally words match the drawn labels for every category and severity', () => {
    const W: Record<string, RegExp> = { [FINDING_WORD.err]: /(\d+) problems?/, [FINDING_WORD.warn]: /(\d+) warnings?/, [FINDING_WORD.unknown]: /(\d+) findings? Pacto can't tell/, [FINDING_WORD.ok]: /(\d+) suggestions?/ };
    // the server's classification (pkg/facts drill.go drillClass), restated by hand: info is a suggestion, an evidence
    // finding one Pacto cannot tell, else its severity. The drawing's labels (drillRows) must agree with what it counts.
    const served = (it: { severity: string; category: string }) => (it.severity === 'info' ? 'drill.ok' : it.category === 'stale' || it.category === 'unknown' ? 'drill.unknown' : it.severity === 'error' ? 'drill.error' : 'drill.warning');
    for (const category of categories) for (const severity of ['error', 'warning', 'info']) {
      const items = [{ severity, category }, { severity: 'error', category: 'non-compliant' }];
      const tally = NONE.map((t) => ({ ...t, total: items.filter((it) => served(it) === t.key).length }));
      const f = drillFig(items, [], false, tally);
      for (const [word, re] of Object.entries(W)) { const m = f.said.match(re); expect(m ? Number(m[1]) : 0, `${category}/${severity}: ${f.said}`).toBe(f.rows.filter((r) => r.word === word).length); }
    }
  });
  it('the drawing writes each row with the word drillFig counted', () => {
    const src = readFileSync(join(__dirname, 'RenderDrill.svelte'), 'utf8');
    expect(src).toMatch(/edge: \{ label: fig!\.rows\[i\]\.word/);
    expect(src).toMatch(/const r = fig!\.rows\[j\]/);
    expect(src, 'one classification: no severity table of its own').not.toMatch(/SEV_LABEL|FT\[/);
  });
});

// R8-12 (RC21): a next step prefers the page's own control: an unowned external system is claimed with its Take ownership
// (?accept=1 opens it), never a declare or a CLI line with a placeholder to fill in
import { personStep as ps } from './cause.ts';
it('an external system nobody owns: the next step is its Take ownership (R8-12)', () => {
  for (const verb of ['claim', 'declare']) {
    const n = nextStepOf({ fixKey: 'checks:stripe:owner', category: 'unowned', nextAction: { verb }, entity: { kind: 'external', label: 'stripe' }, label: 'stripe' } as never, '#/externals/stripe');
    expect(n).toMatchObject({ href: '#/externals/stripe?accept=1', label: 'Take ownership of stripe' });
    expect(route(n.href).kind).toBe('area');
  }
  expect(ps('Run pacto fleet claim external:stripe --owner <team>')).toBe('');
  expect(ps('Set an owner team')).toBe('Set an owner team');
});
