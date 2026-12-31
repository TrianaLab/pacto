// The Audit log's one vocabulary of actions (RC33): what an action (io.pacto.action, an operation's type) reads as in the
// past tense, what an operation of it is called and the kinds of record it makes (an operation, a change outside a plan)
// are decided once, in Go (pkg/auditlog Actions), and mirrored here as lib/generated/actions.json (pkg/dashboard
// TestActionsMirror fails a copy that drifts). No module keeps a table of its own (actions.arch.test.ts).
import ACTIONS from '../../lib/generated/actions.json' with { type: 'json' };

type Served = { words: string; noun?: string; ask?: string; is?: string[] };
const A = ACTIONS as Record<string, Served>;
const of = (a: string | null | undefined): Served | undefined => (a && Object.hasOwn(A, a) ? A[a] : undefined);

// actionIs: whether the server says action a makes a record of kind
export const actionIs = (a: string | null | undefined, kind: 'operation' | 'outsidePlan'): boolean => !!of(a)?.is?.includes(kind);
// actionPast: a in the past tense, as a row reads it ('restarted'); '' for an action the server does not name
export const actionPast = (a: string | null | undefined): string => of(a)?.words ?? '';
// actionNoun: what an operation of a is called ('Restart'), fallback when the server names none
export const actionNoun = (a: string | null | undefined, fallback = ''): string => of(a)?.noun ?? fallback;
// actionAsk: what a person asks for to run an operation of a ('Back up now'), its noun when the server names no other
export const actionAsk = (a: string | null | undefined): string => of(a)?.ask ?? of(a)?.noun ?? '';
// actionsWith: every action the server names whose meaning keep admits
export const actionsWith = (keep: (s: Served) => boolean): string[] => Object.keys(A).filter((a) => keep(A[a]));
