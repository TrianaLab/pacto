// The scope's reactive half (kit/scope.ts is the API): the session's teams as $state, so every label, query and link
// that reads them follows a switch of person without a reload (flow audit B2). One list (RC38): each of the reader's
// teams once, as /api/me names it, its label (the one team form) beside its owner key (the fleet's spelling, or dri:);
// teams is that list's labels, never a second list kept beside it.
export type MyTeam = { label: string; key: string };
class ScopeState {
  mine = $state<MyTeam[]>([]);
  // owner: the team a change of the reader's names until they pick another, as /api/me serves it (MeAnswer.owner); '' on none
  owner = $state('');
  get teams(): string[] { return this.mine.map((t) => t.label); }
}
export const scope = new ScopeState();

// R13-18 (RC32): a switch of person changes the scope only out loud. kit/scope.ts asks to be told once the new person's
// teams are read (afterTeams); the frame's read sets scope.teams, which runs it. A read that leaves the teams as they were
// runs it too, after a short wait (the caller's fallback), so the change is said either way.
let pending: (() => void) | null = null;
export const afterTeams = (f: () => void) => { pending = f; };
export const runPending = () => { const f = pending; pending = null; f?.(); };
$effect.root(() => { $effect(() => { void scope.teams.join(','); if (pending) queueMicrotask(runPending); }); });
