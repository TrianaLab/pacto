// Cold test 14 B3 and C10, the one prerequisite rule, served (R15-fields): what a block needs that Pacto does not make is
// computed by the server alone (pkg/prereq), on the plan of a service change (BlockPlan.prerequisites, read by the builder's
// Review) and for a published revision (GET /api/fleet/prerequisites, read by the service page, the approve dialog and the
// decision page through data/api/databox.ts prereqsFor), so no surface says OK while another warns and none judges a
// block itself. This module only draws what was served: its state, its words split around names, and the Ask.
import { detailHref } from '../kit/kit.ts';
import { copyRaw, toast } from '../ui.svelte.ts';

// A prerequisite as the server answers it (pkg/prereq Finding, components['schemas']['Prereq.Finding']): its code, words,
// owning team (teamKind: the page that reaches them), the request to send, the environments it holds in (envs, served as a
// list: none for every one) and its stable id (code:block:env:host), with,
// client-side, its state (open while the blocks need it, resolved once a draft no longer does, resolvedBy) and the page of
// the team that owns the next step
export type Served = { id: string; code: string; block: string; envs?: string[] | null; host?: string; text: string; fix: string; solved: string; short: string; team: string; teamKind: string; who: string; action: string; request: string; use?: { block: string; host: string } };
export type Prereq = Served & { state: 'open' | 'resolved'; href: string };
export const prereqOf = (f: Served): Prereq => ({ ...f, state: 'open', href: detailHref(f.teamKind === 'team' ? 'team' : 'svc', f.team) });
// a finding's state in the one set of words every surface draws: open (a warning, with its ask) or resolved
export const prereqSaid = (x: Pick<Prereq, 'state'>) => (x.state === 'open' ? { open: true, tone: 'warn', word: 'Open' } as const : { open: false, tone: 'ok', word: 'Resolved' } as const);

// a sentence split around the environment variable names it holds (POSTGRESQL_TLS_URI): the odd parts are names, drawn as
// code so a reader sees a name to type, never a code to decode
export const envParts = (t: string) => t.split(/\b([A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+)\b/);

// the findings of before that after no longer has, resolved: what a draft fixes, said beside what stays open
export const resolvedBy = (before: readonly Prereq[], after: readonly Prereq[]): Prereq[] =>
  before.filter((p) => !after.some((q) => q.id === p.id)).map((p) => ({ ...p, state: 'resolved' as const }));
// what a result line carries: the open to-dos by name ('open to-dos: DNS record, certificate'), '' with none; named, never
// counted (convergence round 2, item 17)
// openPrereq: a prerequisite still open (the to-do lists and the counts read it here)
export const openPrereq = (p: { state?: string }) => p.state === 'open';
export const openSaid = (ps: readonly Prereq[]) => { const open = [...new Set(ps.filter(openPrereq).map((p) => p.short))]; return open.length ? `open to-do${open.length > 1 ? 's' : ''}: ${open.join(', ')}` : ''; };
// askTeam (R18-59, RC02: a denied action names who can act and how to reach them): the one Ask of a prerequisite, on every
// surface (the service page, the approve dialog, the builder's review). It copies the request and says where it goes: the
// toast links the team's page, where their contacts and members are, never a bare 'send it to' with nowhere to send it.
export async function askTeam(p: Pick<Prereq, 'request' | 'who' | 'href'>) {
  const ok = await copyRaw(p.request);
  toast(`${ok ? 'Request copied' : 'Copy failed'}. Reach ${p.who} through their page, which lists their contacts`, { href: p.href, ms: 10000 });
}
