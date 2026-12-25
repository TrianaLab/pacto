// Delivery Now's lists (round 9 M-A1, R8-01, R11-01): every heading is a served fact (pkg/facts delivery.waiting,
// delivery.moving, ladders) and the list under it is that fact's rows, drawn as the chips the map holds for them, so a
// heading never says 7 over two rows and nothing here counts.
import type { Tok } from '../api/delivery.ts';

// listedToks: the changes a served fact lists (each row <namespace>/<name> first), as the map's chips for them, each once;
// by: the key a chip stands for (its operation for a moving change, stopAt for a Stage a change is stopped at)
export function listedToks(f: { rows?: string[] | null } | null | undefined, toks: readonly Tok[], by: (t: Tok) => string | undefined): Tok[] {
  const on = new Set((f?.rows ?? []).map((r) => r.split(' ')[0]));
  const seen = new Set<string>();
  return toks.filter((t) => { const k = by(t) ?? ''; if (!on.has(k) || seen.has(k)) return false; seen.add(k); return true; });
}
// decidable: a change a person decides now (Approve or Reject): one the inbox offers its hold: actions on (offered only on a
// held decision the caller may answer; a frozen Stage or a failed change carries none)
export const decidable = (n: { acts: readonly (readonly [string, ...unknown[]])[] }) => n.acts.some(([a]) => a.startsWith('hold:'));
// pactoStageSaid: one of Pacto's own Stages as its switch reads it: verified (ok) or not verified yet (unknown)
export { pactoStageSaid } from '../status.ts';
