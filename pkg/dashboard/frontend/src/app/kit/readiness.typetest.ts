/**
 * Compile-time type tests for the readiness verdict (R15-fields). Type-checked by `npm run lint` (svelte-check): each
 * `@ts-expect-error` asserts that a page cannot hand the verdict a finding of its own. A finding is the server's
 * (data/served.ts Finding, made by fromServer from what a route answered): the builder's own version range parser
 * (VersionOutOfRange), its hard-coded data models (the connection Secret), its backup rule (NoBackup) and its
 * prerequisite rule (HostNeedsDnsRecord and the rest) made findings a person read with no server behind them. A finding
 * has no stop either: what stops a publish is the plan's refusal alone. If any of these compiled again, the unused
 * directive would itself fail lint. It runs no code.
 */
import { readiness, type Finding, type Step } from './readiness.ts';
import { verdictOf } from '../data/changeFlow.ts';
import { fromServer } from '../data/served.ts';

// @ts-expect-error a page cannot write a finding: only fromServer makes one
export const own: Finding = { code: 'VersionOutOfRange', text: 'postgresql uses version 17, which fee does not accept.' };
// @ts-expect-error nor hand readiness a list of its own
export const list = readiness([{ code: 'NoBackup', text: 'postgresql keeps no backup in prod.' }]);
// @ts-expect-error nor hand verdictOf one
export const verdict = verdictOf({ findings: [{ code: 'HostNeedsDnsRecord', text: 'no DNS record' }] });
// @ts-expect-error a next step is no finding
export const step: Finding = { code: 'deliver', text: 'Deliver pay 1.2.0.' } satisfies Step;
// @ts-expect-error and a served finding has no stop: what stops a publish is the plan's refusal
export const stop: Finding = { ...fromServer({ code: 'NoBackup', message: 'm' }), block: true };

// what compiles: a served finding with its action, and a next step
export const served: Finding = fromServer({ code: 'NoBackup', message: 'postgresql keeps no backup in prod.', next: 'Add a backup.' }, { act: 'Add a backup', href: '#/services/pay' });
export const next: Step = { code: 'deliver', text: 'Deliver pay 1.2.0.' };
export const ok = readiness([served], false, [next]);
