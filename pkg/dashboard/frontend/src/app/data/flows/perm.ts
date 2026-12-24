// The flows' permission answers (unified audit round 6, lane flows; RC02): every write flow, wizard and form of Build,
// Settings, the catalog and the cluster and source forms asks here, and here asks the one permission selector
// (kit/acting.ts may), so a page never decides a permission from the session itself (facts.arch.test.ts 'perm').
import { may, canAct, type Verb } from '../../kit/acting.ts';
// canAct: the one permission per person, object and operation (kit/acting.ts), re-exported for the flows
export { canAct };
export { PLATFORM, ownerOfKind } from '../../../lib/session.svelte.ts';

export type Decision = { mode: 'publish' | 'draft' | 'denied'; who: string; why: string };
// '\u0000' names no team: a person on a shared dashboard changes it only with a team, a local one always may
const NOBODY = '\u0000';

// decision: what the person's change to an object owner owns becomes: published by them, a draft the owning team reviews,
// or nothing (view-only, or Pacto is still reading who they are). owner '' leaves it to the server.
export function decision(owner: string, what?: string, verb: Verb = 'publish'): Decision {
  // R9-05 (RC02): an owner Pacto does not read leaves it to the server, but a view-only person is still refused up front
  const m = may({ owner, verb, what });
  if (!owner) return m.allowed ? { mode: 'publish', who: '', why: '' } : { mode: 'denied', who: '', why: m.why };
  return { mode: m.allowed ? 'publish' : m.ask === 'draft' ? 'draft' : 'denied', who: m.who, why: m.why };
}
// the three answers of a decision, read once (M-F1): the person publishes it, drafts it for the owning team, or may not
export const publishes = (d: Decision) => d.mode === 'publish';
export const drafts = (d: Decision) => d.mode === 'draft';
export const denied = (d: Decision) => d.mode === 'denied';
// mayChange: the person changes an object owner owns themselves
export const mayChange = (owner: string, verb: Verb = 'publish'): boolean => may({ owner: owner || NOBODY, verb }).allowed;
// isViewOnly: the person changes nothing anywhere (no team, or the session has not answered yet)
export const isViewOnly = (): boolean => { const m = may({ owner: NOBODY, verb: 'publish' }); return !m.allowed && m.ask !== 'draft'; };
