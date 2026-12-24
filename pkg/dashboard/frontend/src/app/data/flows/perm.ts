// The flows' permission answers (RC02): pure re-exports of the one permission module (kit/acting.ts, R10-14), so a flow
// asks here without a second rule (facts.arch.test.ts 'perm'; acting.guard.property.test.ts holds no logic here).
export { canAct, decision, publishes, drafts, denied, mayChange, isViewOnly, decisionActs, onHomes, type Decision } from '../../kit/acting.ts';
export { PLATFORM, ownerOfKind } from '../../../lib/session.svelte.ts';
