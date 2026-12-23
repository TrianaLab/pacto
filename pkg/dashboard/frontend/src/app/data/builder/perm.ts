// The builder's permission answers (unified audit round 7, lane builder; RC02): the service builder, the catalog's
// editors and the Build doors ask here, and here asks the one permission selector (kit/acting.ts canAct), so a builder
// page never decides a permission from the session itself (facts.arch.test.ts 'perm').
import { canAct } from '../../kit/acting.ts';
import { changeBlocked } from '../../../lib/session.svelte.ts';
export { isViewOnly } from '../flows/perm.ts';
export { PLATFORM } from '../../../lib/session.svelte.ts';

// '\u0000' names no team: a person on a shared dashboard changes it only with a team, a local one always may
const NOBODY = '\u0000';
// mayPublish: the person publishes a change to what owner owns themselves (op: the write operation it would take)
export const mayPublish = (owner: string, what = 'it', op = 'blockPublish'): boolean => canAct(owner || NOBODY, op, what).allowed;
// blockedWhy: why the person may not change what owner owns, in words ('' when they may): every disabled editor says it
export const blockedWhy = (owner: string, what = 'it'): string => (mayPublish(owner, what) ? '' : changeBlocked(owner, what) || canAct(owner, 'blockPublish', what).why);
