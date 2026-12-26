// The builder's permission answers (RC02): pure re-exports of the one permission module (kit/acting.ts, R10-14), so a
// builder page asks here without a second rule (facts.arch.test.ts 'perm').
export { canAct, when, door, viewOnlyFor, blockedWhy, mayDraft, mayNew, ownWant, mineTeam, objRef, teamRef, PLATFORM_REF, MINE, type ObjRef } from '../../kit/acting.ts';
export { PLATFORM } from '../../../lib/session.svelte.ts';
