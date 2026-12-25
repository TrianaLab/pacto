// Delivery Now's words (round 9, M-A1): the figures Now draws (Waiting, Moving now, the ladders) are the served facts
// delivery.waiting, delivery.moving and ladders (pkg/facts), read in the view with fact(); nothing here counts them.
// pactoStageSaid: one of Pacto's own Stages as its switch reads it: verified (ok) or not verified yet (unknown)
export { pactoStageSaid } from '../status.ts';
// traceTone: the published station's tone: unsigned versions warn, unknown ones are unknown, else ok
export const traceTone = (c: { unsigned: number; unknown: number }) => (c.unsigned ? 'warn' : c.unknown ? 'unknown' : 'ok');
