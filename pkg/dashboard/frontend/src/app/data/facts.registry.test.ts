// The facts registry's conventions, read from the source (no mock, no client function compared with itself): every
// registered fact names a selector that exists and a surface that draws it, every figure a component draws is a registered
// fact, and every served key is one pkg/facts answers. The cross-surface properties of the figures themselves (one number
// on the dashboard, the CLI and MCP, over the demo and the scale fleets) are Go tests over the real handlers
// (tests/factstest, examples/demo facts_property_test.go, pkg/facts every_key_test.go).
import { describe, it, expect } from 'vitest';

// every registered fact names a selector that exists, so a lane's new data/<lane>/ fact is held to these properties too
import { facts, type FactKind } from './factRegistry.ts';
describe('facts: every registered fact answers through one selector (conventions)', () => {
  const all = facts();
  const mods = import.meta.glob(['../**/*.ts', '!../**/*.test.ts'] as never, {} as never) as Record<string, () => Promise<Record<string, unknown>>>;
  it('the registry finds the facts of every kind, each id once', () => {
    const kinds = new Set(all.map((f) => f.kind));
    for (const k of ['count', 'permission', 'status', 'pending', 'read', 'name'] as FactKind[]) expect(kinds, k).toContain(k);
    const ids = all.map((f) => f.id);
    expect(ids.filter((x, i) => ids.indexOf(x) !== i)).toEqual([]);
  });
  it.each(all.map((f) => [f.id, f] as const))('%s: its selector is exported where it says, and a surface shows it', async (_id, f) => {
    const [file, name] = f.selector.split('#');
    const load = mods[`../${file}`] ?? mods[`./${file.replace(/^data\//, '')}`];
    expect(load, f.selector).toBeTruthy();
    expect(typeof (await load!())[name], f.selector).toBe('function');
    expect(f.surfaces.length, f.id).toBeGreaterThan(0);
  });
  // (round 8 M5) a surface with no fact, or a fact no surface draws, fails: each surface attribute a fact names is drawn by
  // some component, and every figure a component draws (data-fig) is a registered figure. e2e/stress.spec.ts factProblems
  // then holds every surface of one fact to one value on the demo and the scale fixtures.
  const SRC = import.meta.glob(['../**/*.svelte', '../**/*.ts', '!../**/*.test.ts'] as never, { query: '?raw', import: 'default', eager: true } as never) as Record<string, string>;
  const text = Object.values(SRC).join('\n');
  it.each(all.map((f) => [f.id, f] as const))('%s: every surface it names is drawn somewhere', (_id, f) => {
    for (const sf of f.surfaces) expect(text.includes(sf.split('=')[0]), `${f.id}: ${sf}`).toBe(true);
  });
  it('every figure a component draws is a registered fact', () => {
    const ids = new Set(all.filter((f) => f.kind === 'count').flatMap((f) => f.surfaces.map((x) => x.split('=')[1]).filter(Boolean)));
    const drawn = [...text.matchAll(/data-fig="([a-z][\w.-]*)"|figAttrs\('([a-z][\w.-]*)'/g)].map((m) => m[1] ?? m[2]);
    expect(drawn.length).toBeGreaterThan(0);
    expect([...new Set(drawn.filter((d) => !ids.has(d)))]).toEqual([]);
  });
});

// a later backup supersedes the failure notes before it: served (pkg/facts databox.failedSinceSuccess, TestBoxFacts)

// R10 S0 (c), R11-01, RC12: the count registry (data/facts.registry.ts). A SERVED key is computed by one Go function
// (pkg/facts, held to its properties over the demo and the scale fleet by tests/factstest through the dashboard, the
// CLI and MCP) and read with fact(key, scope), which takes no rows and no total; a HELD key counts a list one component
// holds, through heldFigure in that one component only, so no second surface can count it another way.
import { REGISTRY, HOMES, type FactKey } from './facts.registry.ts';
import served from './testdata/facts-keys.json' with { type: 'json' };
describe('facts: one registry fact per figure (R10 S0, R11-01, round 13)', () => {
  const KEYS = Object.keys(REGISTRY) as FactKey[];
  const SRC2 = import.meta.glob(['../**/*.svelte', '../**/*.ts', '!../**/*.test.ts', '!./facts.registry.ts', '!./fact.svelte.ts', '!./shell/facts.ts', '!./builder/facts.ts'] as never, { query: '?raw', import: 'default', eager: true } as never) as Record<string, string>;
  const reEsc = (x: string) => x.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const def = (k: FactKey) => REGISTRY[k] as { served?: true; held?: true; parts?: readonly FactKey[] };
  const drawnIn = (k: FactKey) => Object.entries(SRC2).filter(([, s]) => s.includes(`figAttrs('${k}'`) || s.includes(`data-fig="${k}"`) || s.includes(`fact="${k}"`) || new RegExp(String.raw`\[[^\]]*'${reEsc(k)}'\]`).test(s)).map(([f]) => f);
  const heldIn = (k: FactKey) => Object.entries(SRC2).filter(([, s]) => s.includes(`heldFigure('${k}'`)).map(([f]) => f);
  // round 13: there is no third tier. Every key is served (one Go function, pkg/facts) or held (one component's list)
  it('every key is served or held, never both and never neither', () => {
    expect(KEYS.filter((k) => !def(k).served === !def(k).held)).toEqual([]);
  });
  it.each(KEYS.filter((k) => def(k).held))('%s (held): counted by heldFigure in one component, the one that draws it', (k) => {
    const where = heldIn(k);
    expect(where.length, `${k} is counted in ${where.join(', ')}: a list two surfaces count is a served fact (pkg/facts)`).toBeLessThanOrEqual(1);
    // a held figure is drawn only where its list is held: no other component labels a figure with its key
    for (const f of drawnIn(k)) expect(where, `${f} draws the held ${k} but does not hold its list`).toContain(f);
  });
  it.each(KEYS.filter((k) => def(k).served))('%s (served): read with fact(key, scope), never counted from rows, and the server answers it', (k) => {
    for (const [f, s] of Object.entries(SRC2)) expect(s.includes(`heldFigure('${k}'`), `${f} counts the served fact ${k} itself`).toBe(false);
  });
  // every key pkg/facts answers (data/testdata/facts-keys.json, written by examples/demo TestFactsGolden from facts.Keys):
  // every served key the client registers is one of them, so no served key lacks its Go function
  it('every served key is a key pkg/facts answers', () => {
    const keys = new Set(served as string[]);
    expect(KEYS.filter((k) => def(k).served && !keys.has(k))).toEqual([]);
  });
  // one figure, one place (2026-12-29): every key the client registers is counted on one screen, its home (pkg/facts
  // homes.go, testdata/facts-homes.json), a route of the dashboard
  it('every key has a home route', () => {
    expect(KEYS.filter((k) => !/^#\/(?:$|[a-z-])/.test(HOMES[k] ?? '')).map((k) => `${k}: no home`)).toEqual([]);
  });
  it.each(KEYS.filter((k) => def(k).parts))('%s: a sum is its parts, each served when it is', (k) => {
    if (def(k).served) for (const p of def(k).parts!) expect(def(p).served, `${k} is served, its part ${p} too`).toBe(true);
  });
});

// R16 rule 6 (scope is honoured, RC32): a key is scope 'view' exactly when pkg/facts narrows it by a team
// (data/testdata/facts-team-keys.json, written by examples/demo TestFactsGolden from Def.Scopes), so every read of a key
// a Showing can narrow takes the page scope (data/fact.svelte.ts ScopeArg: a read that omits it does not compile). Ladders
// and the temporary environments read as 'fleet' while the server took a team, so Delivery drew the fleet's under a team.
import teamKeys from './testdata/facts-team-keys.json' with { type: 'json' };
describe('facts: a key a team narrows takes the page scope (rule 6)', () => {
  const team = new Set(teamKeys as string[]);
  const keys = Object.keys(REGISTRY) as (keyof typeof REGISTRY)[];
  it('scope view is exactly the served keys pkg/facts narrows by a team', () => {
    expect(keys.filter((k) => (REGISTRY[k].scope === 'view') !== team.has(k)).map((k) => `${k}: ${REGISTRY[k].scope}${team.has(k) ? ', takes a team' : ', takes no team'}`)).toEqual([]);
  });
  // only the page scope store mints a PageScope (kit/scope.ts factScopeOf; EVERY_TEAM in data/fact.svelte.ts): a cast elsewhere would
  // let a read claim the page's scope without reading it
  const SRC3 = import.meta.glob(['../**/*.svelte', '../**/*.ts', '!../**/*.test.ts', '!../**/*.typetest.ts', '!../kit/scope.ts', '!./fact.svelte.ts'] as never, { query: '?raw', import: 'default', eager: true } as never) as Record<string, string>;
  it('nothing but the scope store mints a PageScope', () => {
    expect(Object.entries(SRC3).filter(([, s]) => /as PageScope\b/.test(s)).map(([f]) => f)).toEqual([]);
  });
});

// R17-04 (RC02): a fleet fact never reads its viewer. A key is person (its answer depends on who reads it) exactly when
// pkg/facts declares its addressed relation (Def.PersonScoped, one addressed relation per person-scoped key in
// testdata/facts-relations.json; TestFleetFactsIgnoreTheViewer holds every other key to one answer for every persona), so a
// page that draws a person key as the fleet's (Home's "3 decisions wait at a gate" from todo.decide) is found by rule 7.
import rels from './testdata/facts-relations.json' with { type: 'json' };
describe('facts: the person flag is the server\'s person-scoped keys', () => {
  it('person is exactly the keys pkg/facts declares addressed', () => {
    const person = new Set((rels as { kind: string; key: string }[]).filter((r) => r.kind === 'addressed').map((r) => r.key));
    const all = Object.entries(REGISTRY) as [string, { person?: true }][];
    expect(all.filter(([k, d]) => !!d.person !== person.has(k)).map(([k, d]) => `${k}: ${d.person ? 'person' : 'fleet'}, the server says ${person.has(k) ? 'person' : 'fleet'}`)).toEqual([]);
  });
});

// R17 rule 7 (related facts agree): the relations between keys are declared once, on the server (pkg/facts Relations,
// data/testdata/facts-relations.json, written by examples/demo TestRelationsGolden). A sum the client registers is exactly
// one the server declares: the To do rail's Decide + Fix + Review, the services' declared + inferred and every other sum a
// surface draws with its parts, so the client never keeps a sum the server does not hold (nor drops one it does).
import relations from './testdata/facts-relations.json' with { type: 'json' };
describe('facts: a sum is the server\'s relation (rule 7)', () => {
  const sums = new Map((relations as { kind: string; key: string; parts: string[] }[]).filter((r) => r.kind === 'sum').map((r) => [r.key, r.parts]));
  const reg = REGISTRY as Record<string, { parts?: readonly string[] }>;
  it('every sum the client registers is the server\'s, part for part', () => {
    expect(Object.keys(reg).filter((k) => reg[k].parts).map((k) => [k, reg[k].parts]).filter(([k, p]) => JSON.stringify(sums.get(k as string)) !== JSON.stringify(p))).toEqual([]);
  });
  it('every server sum over keys the client registers is registered with its parts', () => {
    expect([...sums.keys()].filter((k) => k in reg && !reg[k].parts)).toEqual([]);
  });
});
import { atHomeOf } from './facts.registry.ts';
describe('facts: a home is a page by the router\'s same-page rule (one figure, one place)', () => {
  it('a home covers its tabs, never its object pages or another page under its path', () => {
    expect(atHomeOf('delivery.stages', '#/delivery/stages?show=payments')).toBe(true);
    expect(atHomeOf('clusters.listed', '#/build/path/clusters')).toBe(true);
    expect(atHomeOf('clusters.listed', '#/build/path/sources'), 'Clusters is its own part of The platform (W5 P2)').toBe(false);
    expect(atHomeOf('offerings.declared', '#/offerings/cache')).toBe(false);
    expect(atHomeOf('drafts.pending', '#/build/catalog')).toBe(false);
    expect(atHomeOf('todo.decide', '#/delivery')).toBe(false);
    expect(atHomeOf('todo.decide', '#/?show=all')).toBe(true);
    expect(atHomeOf('target.errors', '#/targets/a/prod/Deployment/x')).toBe(true);
  });
});
