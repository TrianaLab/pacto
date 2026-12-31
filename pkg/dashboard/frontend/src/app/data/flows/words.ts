// The flows' sentences (unified audit round 9, lane flows, M-F1): what Review and publish says a change reaches, read
// here once from the plan's own answers, so no view writes an impact or a known-empty line by hand (facts.arch.test.ts
// 'empty') and every Review says it in the same words.
import { andList } from '../../kit/kit.ts';
import { wordOf } from '../states.ts';
import { hrefFor } from '../../router.ts';
import { ApiError } from '../errors.ts';
import { callerOfRow } from '../factRows.ts';
import { fact } from '../facts.registry.ts';

// Impact: the one verdict on who else a change reaches, read by every line that says it (DelMenu's list of what uses
// it, ChangeFlow's What changes), so no surface decides it alone (impact.arch.test.ts). The delete dialog said
// "Services that request it: unknown" over "No other service is affected": each line judged the plan on its own.
// is: planning (no plan has answered yet), loading (the callers are still read), unknown (Pacto cannot tell: every plan
// failed, an in-use refusal that lists nothing, callers it cannot read), named (it names who) or none (no other service
// is affected). reached: the services the plan reaches, each with how; callers: the served callers; uses: what the host
// lists as using it; listed: what a list of what uses it draws (uses, else reached and callers). Empty unless named.
export type Impact = { is: 'planning' | 'loading' | 'unknown' | 'named' | 'none'; reached: string[]; callers: string[]; uses: string[]; listed: string[] };
export type ImpactFlow = { busy: boolean; plans: readonly { c?: { action?: string }; plan?: { impact?: { service: string; why?: string }[] | null } | null; error?: unknown }[]; errs: readonly { code: string }[] };
const say = (is: Impact['is'], reached: string[] = [], callers: string[] = [], uses: string[] = []): Impact => ({ is, reached, callers, uses, listed: uses.length ? uses : [...reached, ...callers] });
// flow: the plan of the change, null when the host plans none (what it lists is then the whole answer); callers: the
// object's one served caller list (pkg/facts service.callers, external.callers), none for a kind none serves
export function impactOf(flow: ImpactFlow | null, kind: string, name: string, uses: readonly string[] = []): Impact {
  const callers = kind === 'external system' ? fact('external.callers', { object: name }) : kind === 'service' || kind === 'canvas' ? fact('service.callers', { object: name }) : null;
  const answered = !!flow?.plans.some((p) => p.plan || (p.error instanceof ApiError && p.error.blockPlan));
  if (flow && !answered && !flow.errs.length) return say('planning');
  const all = (flow?.plans ?? []).flatMap((p) => p.plan?.impact ?? []);
  const reached = [...new Set(all.map((a) => a.service))].map((svc) => { const why = all.find((a) => a.service === svc && a.why)?.why?.replace(/\.$/, ''); return why ? `${svc} (${why})` : svc; });
  // the callers named, or the state of a read that has none to give (loading, unknown); a kind none serves names none
  const named = callers?.state === 'known' ? callers.rows.map((r) => callerOfRow(r).name) : callers ? callers.state : null;
  const cs = Array.isArray(named) ? named : [];
  if (reached.length || cs.length || uses.length) return say('named', reached, cs, [...uses]);
  if (named === 'loading') return say('loading');
  // a change that only creates its object (action create: a source being connected) reaches nobody, whatever its plan
  // answered: nothing can use what does not exist yet
  if (flow?.plans.length && flow.plans.every((p) => p.c?.action === 'create')) return say('none');
  // the kernel checks what uses a removed block before anything else it refuses: a plan refused for another reason found
  // nothing that relies on it; an in-use refusal that lists nothing, or a change no plan answered, leaves it unknown
  if (typeof named === 'string' || (flow && (!answered || flow.errs.some((r) => /InUse$/.test(r.code))))) return say('unknown');
  return say('none');
}
// PLANNING: the verdict while the change is still planned (Review and publish's first line, before the plan answers)
export const PLANNING: Impact = say('planning');
// USES: the verdict in words beside a list of what uses the object (DelMenu): nothing, still checked, or unknown
export const USES = { none: 'Nothing uses it.', checking: 'Pacto is checking what uses it.', unknown: 'unknown' } as const;
// impactSaid: the verdict in words, and whether the change breaks what is published (ChangeFlow's What changes). holds:
// who the changed object holds when the plan names no service it reaches (a gate: every Stage on its ladders)
export function impactSaid(imp: Impact, o: { name: string; holds: string; grade: string }): string {
  if (imp.is === 'planning') return 'Pacto is planning it…';
  const who = imp.reached.length ? `It also affects ${andList(imp.reached)}.`
    : imp.callers.length ? `${andList(imp.callers)} ${imp.callers.length === 1 ? `calls ${o.name}; it needs no change` : `call ${o.name}; none of them needs a change`}.`
    : o.holds || (imp.is === 'loading' ? `Pacto is reading which services call ${o.name}…`
      : imp.is === 'unknown' ? `Pacto cannot tell what uses ${o.name}, so it cannot say whether another service is affected.`
      : imp.uses.length ? 'No other service is affected beyond the list above.' : 'No other service is affected.');
  const breaks = o.grade ? ` ${wordOf('change.consequence', o.grade)}` : '';
  return who + breaks;
}
// EMPTY: the known-empty lines a flow draws with kit/Empty, each with its cause
export const EMPTY = {
  publish: { title: 'Nothing to publish', why: 'The change holds no edit yet: make one, then review it here.' },
  envs: { title: 'No environment yet', why: 'A ladder orders environments, and the platform map holds none.' },
  registry: { title: 'No registry is connected', why: 'Pacto reads contracts, blocks and their records from a registry.' },
  steps: { title: 'No ladder has a step yet', why: 'Make a new environment first, then put the environments in order on a ladder.' },
} as const;
// availNone: an environment whose offerings Pacto reads and that offers none yet, with what adds one
export const availNone = (env: string, may: boolean) => `${env} offers no offering yet${may ? ': add one below' : ''}.`;
// EMPTY_LINE: a one-line known-empty answer inside a form, with what fixes it
export const EMPTY_LINE = {
  envs: 'The platform map holds no environment yet: add one in Build › Path to production.',
  signed: 'It holds no signed version yet: its first publish signs one.',
  referrers: 'No record refers to it yet: a signature, scan or acceptance attached to it is listed here.',
  risks: 'No vulnerability is accepted as a risk on a running revision.',
  owners: 'No affected service declares an owner: Pacto has nobody to notify until a contract names its team.',
  adapters: 'No adapter is bound yet.',
  unused: 'No service uses it yet: a team requests it from Offerings.',
  created: 'No service was created from it yet that you can see: Start from it creates the first.',
} as const;
// AGENTS_HREF (R8-22, RC64): the one home of agent access, Settings › Agents; a Stage's autonomy links here (lane ax)
export const AGENTS_HREF = hrefFor('/settings/agents');
