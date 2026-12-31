// The flows' permission answers (RC02): pure re-exports of the one permission module (kit/acting.ts, R10-14), so a flow
// asks here without a second rule (facts.arch.test.ts 'perm').
export { canAct, may, draftTo, door, when, objRef, teamRef, PLATFORM_REF, MINE, type ObjRef, type May, viewOnlyFor, isViewOnly, viewOnlyNow, writeDoor } from '../../kit/acting.ts';
export { PLATFORM, ownerOfKind } from '../../../lib/session.svelte.ts';
