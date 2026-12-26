// bootParam reads a boot switch (live, as, theme, scale) from the address's query or, when a person put it after the hash
// (#/?scale=1000), from the hash's query: both forms open the same dashboard (unified audit round 1, U01). The browser
// demo's boot.js reads its own switches the same way (bootParam there); bootParam.test.ts keeps the two in step.
export function bootParam(name: string, loc: { search: string; hash: string } = location): string | null {
  const q = new URLSearchParams(loc.search);
  if (q.has(name)) return q.get(name);
  const i = loc.hash.indexOf('?');
  return i < 0 ? null : new URLSearchParams(loc.hash.slice(i + 1)).get(name);
}

// demoState (R6-39, RC72): the demo state the address opens, the same rule as boot.js demoState: ?state=<name> (empty,
// loading, error, partial, large, long, restricted, stopped), or the older spellings ?demo=<name>, ?empty=1, ?fail=1,
// ?fixture=long and ?state=expired (the decision that stopped waiting).
export const DEMO_STATES = ['empty', 'loading', 'error', 'partial', 'large', 'long', 'restricted', 'stopped'] as const;
export function demoState(loc: { search: string; hash: string } = location): string {
  const s = bootParam('state', loc) ?? bootParam('demo', loc);
  if (s === 'fail') return 'error';
  if (s === 'expired') return 'stopped';
  if (s) return s;
  if (bootParam('empty', loc) !== null || /(^|,)[a-zA-Z]+:0(,|$)/.test(bootParam('scale', loc) ?? '')) return 'empty';
  if (bootParam('fail', loc) !== null) return 'error';
  // R13-12, R14-09 (RC23): ?names=long, ?long=1 and the plan's fixture name ?fixture=P4 are the long-names fixture too
  return ['long', 'P4', 'p4'].includes(bootParam('fixture', loc) ?? '') || bootParam('names', loc) === 'long' || bootParam('long', loc) !== null ? 'long' : '';
}
