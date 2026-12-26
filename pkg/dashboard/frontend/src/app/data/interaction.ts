// The client's interaction state (convergence round 2, coordinator decision): what this browser itself is doing, never a
// fact of the fleet. A write in flight (sending, not visible yet, waiting for its owners to accept it, running until its
// record concludes), the server's hold of a write inside its Undo window as the HTTP layer polls it, and whether the live
// poll is paused. Domain state comes from the server (data/states.ts reads the server's state words); this is the one
// module that decides interaction state. facts.arch.test.ts holds it to that: it imports nothing (no model, no client),
// and every export reads only the interaction states declared here.

// PendingState: where one of this browser's writes stands (data/write.ts keeps the list of them)
export type PendingState = 'sending' | 'not visible yet' | 'waits' | 'running';
// HoldState: the server's hold of a write inside its Undo window, as lib/transport.ts reads it until it is sent
export type HoldState = 'held' | 'sending' | 'sent' | 'cancelled';
// PollState: the live poll (data/live.svelte.ts): paused (?live=0) and polling fast while Pacto discovers
export type PollState = { paused: boolean; discovering: boolean };

// a pending write waits for its owners to accept it; is still being sent; runs until its record concludes
export const waits = (p: { state: PendingState }) => p.state === 'waits';
export const sending = (p: { state: PendingState }) => p.state === 'sending';
export const running = (p: { state: PendingState }) => p.state === 'running';
// a pending write still on its way: sending, waiting for its owners or running (one more of the same is no new write)
export const inFlight = (p: { state: PendingState }) => waits(p) || running(p) || sending(p);
// a hold Undo cancelled, and one the server sent
export const holdCancelled = (h: { state: HoldState }) => h.state === 'cancelled';
export const holdSent = (h: { state: HoldState }) => h.state === 'sent';
// the live poll is paused
export const pollPaused = (p: PollState) => p.paused;
