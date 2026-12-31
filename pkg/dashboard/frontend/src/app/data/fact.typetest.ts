/**
 * Compile-time type tests for the fact union (RC13, RC60, lane factunion). Type-checked by `npm run lint` (svelte-check):
 * each `@ts-expect-error` asserts that a reader which would draw a fact still read, or one Pacto cannot tell, as a number
 * does NOT compile; if one ever compiled again, the unused directive would itself fail lint. It runs no code.
 */
import { fact, factNow, factSaid, factMore, factsSettled, type Fact, type FactKnown } from './fact.svelte.ts';
import { claimOfRow } from './factRows.ts';

declare const f: Fact;

// the collapse the round-14 audit kept finding: a fact read or unknown drawn as 0
// @ts-expect-error total exists only on a known fact
export const collapsed = f?.total ?? 0;
// @ts-expect-error there is no known flag to collapse on: the state is the one discriminant
export const flagged = f.known ? 1 : 0;
// @ts-expect-error rows exist only on a known fact
export const rows = f.rows ?? [];
// @ts-expect-error a loading fact carries no unit to word as a count
export const unit = fact('services').unit;
// @ts-expect-error fact() is never null: loading is a state, so a null check cannot stand in for it
export const nullable: null = fact('services');
// @ts-expect-error factMore folds the rows of a known fact only
export const more = factMore(f, 3);
// @ts-expect-error an awaited answer is settled: loading is not one of its states
export const settled: 'loading' = (await factNow('services')).state;

// the reads that compile: narrowed on state, or worded by factSaid (loading '…', unknown 'unknown')
export const total = f.state === 'known' ? f.total : undefined;
export const said: string = factSaid(f);
export const known = (k: FactKnown) => [k.total, k.rows.length, factMore(k, 1)];

// RC13: the stats answer carries no window figure a served metric fact counts, so a tile's answer can never read the stats
// total beside the fact (ViewMetrics read T.gates.blocked beside metric.blocked)
declare const stats: import('../../lib/api.ts').ProductStats;
// @ts-expect-error the gate verdicts of the window are metric.clear, .blocked and .unverified
export const gates = stats.totals?.gates.blocked;
// @ts-expect-error the changes of the window are metric.changes
export const changes = stats.totals?.changes;
// @ts-expect-error the promotions of the window are metric.promotions
export const promotions = stats.delivery.promotions;
// @ts-expect-error the lead time of the window is metric.leadTime
export const lead = stats.delivery.leadTime.p50Seconds;
// @ts-expect-error the change failures of the window are metric.changeFailures
export const failures = stats.delivery.changeFailures;
// @ts-expect-error the consumers the blocked changes held back are metric.consumersProtected
export const protectedN = stats.totals?.consumersProtected.count;
// @ts-expect-error the changes caught BREAKING are metric.breaking
export const breaking = stats.totals?.breakingCaught.distinct;
// @ts-expect-error a bucket's verdicts are metric.clear, .unverified and .blocked over its bucket (window <window>/<n>)
export const weekly = stats.buckets?.[0]?.metrics?.gates.blocked;
// @ts-expect-error a service's changes caught BREAKING are metric.breakingByService
export const perService = stats.services?.[0]?.metrics.breakingCaught.distinct;
// @ts-expect-error the services the window counts are capped at 25: the services a page lists or narrows to are a fact's rows
export const capped = stats.services?.map((x) => x.label);
// RC12 (lane factunion debt 2): Home's security read keeps no capped list a page could list, dress or draw from
declare const sec: NonNullable<import('./api/home.ts').HomeExtra['sec']>;
// @ts-expect-error the open advisories are the served security.advisories rows, never the overview's first 100
export const advisories = sec.advisories;
// @ts-expect-error the exceptions in force are the served security.exceptions rows, never the overview's first 100
export const exceptions = sec.exceptions;
// @ts-expect-error the services that carry an advisory are the served security.carriers rows, never the overview's first 500
export const carriers = sec.carriers;
// what no fact serves stays: the environments the delivery figures pool, a bucket's span and coverage record
export const pooled = stats.delivery.environments;
export const span = stats.buckets?.[0]?.days;

// RC60: a step's gates still read, or that Pacto cannot tell, are no step without gates (five callers wrote
// `stepGates(..) ?? []` and drew loading as "no gate")
declare const stepGates: typeof import('./api/delivery.ts').stepGates;
// @ts-expect-error the answer is a state, never a list a missing answer defaults to
export const noGate: import('./api/delivery.ts').Gate[] = stepGates('main', 'staging', 'prod') ?? [];
// @ts-expect-error a step's gates are read only once known
export const gateCount = stepGates('main', 'staging', 'prod').gates.length;
export const gatesKnown = ((g) => (g.state === 'known' ? g.gates.length : undefined))(stepGates('main', 'staging', 'prod'));

// RC12 (lane factunion debt): a fact's row is read by data/factRows.ts alone. A row has no string method, so no page cuts
// one itself, whatever wraps it (data/api/entity.ts split service.claims rows; ServiceBuilder split service.versionStates)
declare const kf: FactKnown;
// @ts-expect-error a row is no string: a split of it is a reader of data/factRows.ts
export const split = kf.rows[0].split('\t');
// @ts-expect-error nor does a ternary over the rows hand out strings
export const viaTernary = (f: Fact) => (f.state === 'known' ? f.rows : []).map((r) => r.startsWith('preview:'));
// @ts-expect-error nor a function that takes rows as strings
export const asStrings: readonly string[] = kf.rows;
// @ts-expect-error a FactList's row snippet hands its row over as a row
export const rowSnippet: NonNullable<import('svelte').ComponentProps<typeof import('../kit/FactList.svelte').default>['row']> = null as unknown as import('svelte').Snippet<[string, number]>;
export const read = kf.rows.map(claimOfRow).map((c) => c.offering);

// RC60/RC10 (lane factunion debt): a served ladder carries no gates, so no page reads a step's gates beside stepGates
// (the Code view, the hover preview and a raise's readiness gate read Ladder.gates from the environments read)
declare const served: import('./api/delivery.ts').Ladder;
// @ts-expect-error a served step's gates are read by stepGates (gatesOfStep), never off the ladder
export const offLadder = served.gates;
// the platform map a person edits holds its own (the builder, an open draft)
declare const edited: import('./api/delivery.ts').MapLadder;
export const ofDocument = edited.gates;

// R16 rule 6 (scope is honoured, RC32): a key a Showing narrows (registry scope 'view') takes the page scope; a read that
// omits it, or hands it an empty or environment-only scope, draws every team's figure under a team and does not compile
declare const page: import('./fact.svelte.ts').PageScope;
// @ts-expect-error the services in scope need the page's Showing
export const unscoped = fact('services.external');
// @ts-expect-error an empty scope is every team's, which only EVERY_TEAM says on purpose
export const emptied = fact('delivery.temporary', {});
// @ts-expect-error an environment narrows the page's Showing, it does not replace it
export const envOnly = fact('delivery.stages', { env: 'prod' });
// @ts-expect-error factsSettled holds a sum and its parts to the page scope when any of them is a view key
export const settledNone = factsSettled(['todo.decide', 'todo.fix']);
// the reads that compile: the page scope, narrowed further, or one team, domain, cluster or service named
export const paged = [fact('ladders', page), fact('delivery.stages', { ...page, env: 'prod' }), fact('services', { team: 'team:payments' }), fact('todo.view', { service: 'card-tokens' })];
// a key no Showing narrows takes any scope, or none
export const fleetWide = fact('platform.environments');
