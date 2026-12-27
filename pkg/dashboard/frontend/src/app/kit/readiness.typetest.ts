/**
 * Compile-time type tests for the readiness verdict (R15-fields). Type-checked by `npm run lint` (svelte-check): each
 * `@ts-expect-error` asserts that a page cannot make a finding that stops a publish. A stop is the plan's refusal alone
 * (readiness errs, ChangeFlow's flow.errs): the builder's own copies of the server's ParameterRequired (a required field, a
 * route's public address), ParameterOutOfRange (a field naming another block) and its RouteServesNoEnvironment note made
 * a stop of the page's own. If a Check could carry one again, the unused directive would itself fail lint. It runs no code.
 */
import type { Check } from './readiness.ts';

// @ts-expect-error a Check has no stop: what stops a publish is the plan's refusal
export const stop: Check = { code: 'ParameterRequired', text: 'orders-db needs its class before it can be published.', block: true };
// @ts-expect-error nor under a list a page hands Review
export const stops: Check[] = [{ code: 'RouteServesNoEnvironment', text: 'the route would answer nowhere', block: true }];

// what compiles: a warning, a next step, a warning with its action
export const warn: Check = { code: 'NoBackup', text: 'postgresql keeps no backup in prod.', fix: 'Add a backup.' };
export const next: Check = { code: 'deliver', text: 'Deliver pay 1.2.0.', next: true };
