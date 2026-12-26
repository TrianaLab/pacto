/**
 * Compile-time type tests for the fact union (RC13, RC60, lane factunion). Type-checked by `npm run lint` (svelte-check):
 * each `@ts-expect-error` asserts that a reader which would draw a fact still read, or one Pacto cannot tell, as a number
 * does NOT compile; if one ever compiled again, the unused directive would itself fail lint. It runs no code.
 */
import { fact, factNow, factSaid, factMore, type Fact, type FactKnown } from './fact.svelte.ts';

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
