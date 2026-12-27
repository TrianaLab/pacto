// The flows' sentences (unified audit round 9, lane flows, M-F1): what Review and publish says a change reaches, read
// here once from the plan's own answers, so no view writes an impact or a known-empty line by hand (facts.arch.test.ts
// 'empty') and every Review says it in the same words.
import { andList } from '../../kit/kit.ts';
import { hrefFor } from '../../router.ts';

// impactSaid: who else a planned change reaches and whether it breaks what is published (ChangeFlow's What changes)
// callers: the served callers, or the state of a read that has none to give (loading, unknown): never "no other service"
export function impactSaid(o: { planning: boolean; reached: string[]; callers: string[] | 'loading' | 'unknown'; name: string; holds: string; grade: string }): string {
  if (o.planning) return 'Pacto is planning it…';
  const who = o.reached.length ? `It also affects ${andList(o.reached)}.`
    : typeof o.callers !== 'string' && o.callers.length ? `${andList(o.callers)} ${o.callers.length === 1 ? `calls ${o.name}; it needs no change` : `call ${o.name}; none of them needs a change`}.`
    : o.holds || (o.callers === 'loading' ? `Pacto is reading which services call ${o.name}…`
      : o.callers === 'unknown' ? `Pacto cannot tell which services call ${o.name}, so it cannot say whether another one is affected.`
      : 'No other service is affected.');
  const breaks = !o.grade ? '' : o.grade === 'NON_BREAKING' ? ' Nothing that is published breaks.' : o.grade === 'BREAKING' ? ' It breaks what is published: the services that use it need a change too.' : ' It may break what is published.';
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
  noMatch: 'Nothing found matches what you typed. Clear it, or pick "Not listed?" to name it yourself.',
} as const;
// AGENTS_HREF (R8-22, RC64): the one home of agent access, Settings › Agents; a Stage's autonomy links here (lane ax)
export const AGENTS_HREF = hrefFor('/settings/agents');
