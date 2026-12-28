// The one publish-readiness verdict (cold test 5, rule a): every review that says whether a change is ready to publish
// says it through readiness(), so a ready verdict never sits beside a warning or a problem.
// A finding is what Pacto would flag after publishing: a warning the server answered (data/served.ts Finding, R15-fields),
// never one a page computes: the type takes nothing else (readiness.typetest.ts). What stops a publish is the plan's
// refusal alone (refused, the server's answer), so a finding carries no stop of its own.
// A step is something that only happens after publishing (deliver the version): listed as a next step, never a finding,
// so it never lowers the verdict; it carries no code a server owns and judges nothing.
// run: the item's own action (cold test 17 M3), drawn as a button labelled act wherever it is listed
import type { Finding } from '../data/served.ts';
export type { Finding } from '../data/served.ts';
export type Step = { code: string; text: string; fix?: string; href?: string; act?: string; run?: () => void };
export type Readiness = { state: 'blocked' | 'warn' | 'ok'; text: string; findings: Finding[]; next: Step[] };

// refused: the plan answered a refusal, a problem. The verdict words no figure of its own (convergence round 4, item 15,
// R11-06): the findings are listed under it, each once, so it names them ("these problems") and never counts them here.
export function readiness(findings: readonly Finding[], refused = false, next: readonly Step[] = []): Readiness {
  const once = <T extends { text: string }>(xs: readonly T[]) => xs.filter((x, i) => xs.findIndex((y) => y.text === x.text) === i);
  const f = once(findings);
  const state = refused ? 'blocked' : f.length ? 'warn' : 'ok';
  const text = state === 'blocked' ? 'Not ready to publish: fix the problems listed here first.'
    : state === 'warn' ? 'You can publish, but read the warnings listed here first.'
    : 'Ready to publish: Pacto checked the change and found no problem.';
  return { state, text, findings: f, next: once(next) };
}
