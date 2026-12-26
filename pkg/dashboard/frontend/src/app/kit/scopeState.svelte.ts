// The scope's reactive half (kit/scope.ts is the API): the session's teams as $state, so every label, query and link
// that reads them follows a switch of person without a reload (flow audit B2).
export const scope = $state({ teams: [] as string[], keys: [] as string[] });

// R13-18 (RC32): a switch of person changes the scope only out loud. kit/scope.ts asks to be told once the new person's
// teams are read (afterTeams); the frame's read sets scope.teams, which runs it. A read that leaves the teams as they were
// runs it too, after a short wait (the caller's fallback), so the change is said either way.
let pending: (() => void) | null = null;
export const afterTeams = (f: () => void) => { pending = f; };
export const runPending = () => { const f = pending; pending = null; f?.(); };
$effect.root(() => { $effect(() => { void scope.teams.join(','); if (pending) queueMicrotask(runPending); }); });
