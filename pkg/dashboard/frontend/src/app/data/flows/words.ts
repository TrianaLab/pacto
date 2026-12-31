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
// planning: no plan has answered yet; loading: the callers are still read; unknown: Pacto cannot tell (every plan
// failed, an in-use refusal that lists nothing, callers it cannot read); known: the services the plan reaches, each with
// how (reached), the served callers (callers) and what the host lists as using it (uses). All three empty: no other
// service is affected.
export type Impact = { state: 'planning' | 'loading' | 'unknown' } | { state: 'known'; reached: string[]; callers: string[]; uses: string[] };
export type ImpactFlow = { busy: boolean; plans: readonly { plan?: { impact?: { service: string; why?: string }[] | null } | null; error?: unknown }[]; errs: readonly { code: string }[] };
// flow: the plan of the change, null when the host plans none (what it lists is then the whole answer); callers: the
// object's one served caller list (pkg/facts service.callers, external.callers), none for a kind none serves
export function impactOf(flow: ImpactFlow | null, kind: string, name: string, uses: readonly string[] = []): Impact {
  const callers = kind === 'external system' ? fact('external.callers', { object: name }) : kind === 'service' || kind === 'canvas' ? fact('service.callers', { object: name }) : null;
  const answered = !!flow?.plans.some((p) => p.plan || (p.error instanceof ApiError && p.error.blockPlan));
  if (flow && !answered && !flow.errs.length) return { state: 'planning' };
  const all = (flow?.plans ?? []).flatMap((p) => p.plan?.impact ?? []);
  const reached = [...new Set(all.map((a) => a.service))].map((svc) => { const why = all.find((a) => a.service === svc && a.why)?.why?.replace(/\.$/, ''); return why ? `${svc} (${why})` : svc; });
  const named = callers?.state === 'known' ? callers.rows.map((r) => callerOfRow(r).name) : [];
  if (reached.length || named.length || uses.length) return { state: 'known', reached, callers: named, uses: [...uses] };
  if (callers?.state === 'loading') return { state: 'loading' };
  // the kernel checks what uses a removed block before anything else it refuses: a plan refused for another reason found
  // nothing that relies on it; an in-use refusal that lists nothing, or a change no plan answered, leaves it unknown
  if ((callers && callers.state !== 'known') || (flow && (!answered || flow.errs.some((r) => /InUse$/.test(r.code))))) return { state: 'unknown' };
  return { state: 'known', reached: [], callers: [], uses: [] };
}
// PLANNING: the verdict while the change is still planned (Review and publish's first line, before the plan answers)
export const PLANNING: Impact = { state: 'planning' };
// USES: the verdict in words beside a list of what uses the object (DelMenu): nothing, still checked, or unknown
export const USES = { none: 'Nothing uses it.', checking: 'Pacto is checking what uses it.', unknown: 'unknown' } as const;
// impactSaid: the verdict in words, and whether the change breaks what is published (ChangeFlow's What changes). holds:
// who the changed object holds when the plan names no service it reaches (a gate: every Stage on its ladders)
export function impactSaid(imp: Impact, o: { name: string; holds: string; grade: string }): string {
  if (imp.state === 'planning') return 'Pacto is planning it…';
  const who = imp.state === 'known' && imp.reached.length ? `It also affects ${andList(imp.reached)}.`
    : imp.state === 'known' && imp.callers.length ? `${andList(imp.callers)} ${imp.callers.length === 1 ? `calls ${o.name}; it needs no change` : `call ${o.name}; none of them needs a change`}.`
    : o.holds || (imp.state === 'loading' ? `Pacto is reading which services call ${o.name}…`
      : imp.state === 'unknown' ? `Pacto cannot tell what uses ${o.name}, so it cannot say whether another service is affected.`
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
