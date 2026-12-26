// R7-05 (RC06): one state per request, read once. A request's state (Requested, Approved, Creating, Ready or a Problem)
// is computed from the offering's provisioning report and the service's delivered version through requestAt, and said in
// one wording, so My requests and the request's own page never say two states ("claimed, no configuration yet" beside
// "Creating, step 3 of 4") for one request.
import { REQUEST_STATES, requestAt, requestStatus, type RequestStatus } from '../api/offerings.ts';
import { loadIso } from '../api/entity.ts';
import { is } from '../states.ts';

export type RequestState = { at: number; word: string; tone: 'ok' | 'err' | 'wait' | 'unknown' };
// the steps of a request: the fixed process REQUEST_STATES names, checked at compile time (a fifth state fails to build)
const REQUEST_STEPS: (typeof REQUEST_STATES)['length'] = 4;
// requestWord: the state and its step, the words both pages say
export function requestWord(at: number, st: RequestStatus | null): RequestState {
  const failed = failedOf(st);
  if (failed) return { at, word: `Problem: ${failed.reason || 'the provider could not create it'}`, tone: 'err' };
  if (st === null) return { at, word: 'unknown: Pacto could not read its state', tone: 'unknown' };
  // a requested claim says the one word every surface says for it (pkg/facts service.claims), at its step
  const s = at === 1 && st.claim === 'requested' ? 'Claimed, not created' : REQUEST_STATES[at];
  return { at, word: `${s}, step ${at + 1} of ${REQUEST_STEPS}`, tone: is('provisioning.phase', s, 'ready') ? 'ok' : 'wait' };
}
// requestState: a request the service's published contract makes (a claim or a configuration), as its page reads it
export async function requestState(svc: string, offering: string): Promise<RequestState> {
  const [st, me] = await Promise.all([requestStatus(offering, svc).catch(() => null), loadIso(svc).catch(() => null)]);
  return requestWord(requestAt(false, true, st, !!me?.undelivered), st);
}

// the provisioning rows a request result draws: each environment and external reference once per phase, [null] while
// Pacto reads none; failedOf: the first one that failed (M-F1: read here, never inferred in the view)
type Prov = RequestStatus['provisioning'][number];
const provKey = (p: Prov) => [p.environment, p.externalRef ?? '', p.phase].join('\u0000');
export const provRows = (st: RequestStatus | null | undefined): (Prov | null)[] => (st?.provisioning.length ? st.provisioning.filter((p, i, all) => all.findIndex((q) => provKey(q) === provKey(p)) === i) : [null]);
export const failedOf = (st: RequestStatus | null | undefined) => st?.provisioning.find((p) => is('provisioning.phase', p.phase, 'failed'));
