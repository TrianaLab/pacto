/**
 * Safe inline actions (#600 Decision 14). Every action that changes something confirms
 * its plan and impact first, then holds the request in the browser for an undo window
 * (nothing leaves before it ends) and, once a signed record is written, says so and that
 * it cannot be undone. The plan, the impact and why the reader may act come from the
 * server's own answer; this module only names each kind and keeps the window.
 */

export type ActionKind = 'approve' | 'reject' | 'accept' | 'declare' | 'claim' | 'apply' | 'approve-cluster';

export interface ActionSpec {
  /** The dialog title, naming the outcome. */
  title: string;
  /** The confirm button. */
  confirm: string;
  /** Whether the request writes a signed record (then the receipt says it cannot be undone). */
  signed: boolean;
}

export const ACTION_SPECS: Record<ActionKind, ActionSpec> = {
  approve: { title: 'Approve this change', confirm: 'Approve', signed: true },
  reject: { title: 'Reject this change', confirm: 'Reject', signed: true },
  accept: { title: 'Accept these ranges', confirm: 'Accept', signed: true },
  declare: { title: 'Declare this service', confirm: 'Declare', signed: true },
  claim: { title: 'Claim this external system', confirm: 'Claim', signed: true },
  apply: { title: 'Apply this plan', confirm: 'Apply', signed: false },
  'approve-cluster': { title: 'Approve this cluster', confirm: 'Approve', signed: true },
};

/** The undo window, in milliseconds. */
export const UNDO_MS = 10_000;

/**
 * hold runs send once the window ends, calling onTick with the whole seconds left
 * (10, 9, ... 1) on the way. cancel() before the end means send never runs; no window (ms <= 0) sends at once.
 */
export function hold(send: () => void, onTick: (secondsLeft: number) => void, ms: number = UNDO_MS): { cancel(): void } {
  if (ms <= 0) { send(); return { cancel: () => {} }; }
  let left = Math.ceil(ms / 1000);
  onTick(left);
  const timer = setInterval(() => {
    left--;
    if (left > 0) { onTick(left); return; }
    clearInterval(timer);
    send();
  }, 1000);
  return { cancel: () => clearInterval(timer) };
}
