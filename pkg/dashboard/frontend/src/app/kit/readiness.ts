// The one publish-readiness verdict (cold test 5, rule a): every review that says whether a change is ready to publish
// says it through readiness(), so a ready verdict never sits beside a warning or a problem.
// A finding (check) is what Pacto would flag after publishing: a warning. What stops a publish is the plan's refusal alone
// (refused, the server's answer), so a check carries no stop of its own: the type has no place for one (readiness.typetest.ts)
// next: something that only happens after publishing (deliver the version): listed as a next step, never a finding,
// so it never lowers the verdict.
// run: the finding's own action (cold test 17 M3), drawn as a button labelled act wherever the finding is listed
export type Check = { code: string; text: string; fix?: string; href?: string; act?: string; next?: boolean; run?: () => void };
export type Readiness = { state: 'blocked' | 'warn' | 'ok'; text: string; findings: Check[]; next: Check[] };

// refused: the plan answered a refusal, a problem. The verdict words no figure of its own (convergence round 4, item 15,
// R11-06): the findings are listed under it, each once, so it names them ("these problems") and never counts them here.
export function readiness(checks: readonly Check[], refused = false): Readiness {
  const once = checks.filter((x, i) => checks.findIndex((y) => y.text === x.text) === i);
  const findings = once.filter((x) => !x.next);
  const state = refused ? 'blocked' : findings.length ? 'warn' : 'ok';
  const text = state === 'blocked' ? 'Not ready to publish: fix the problems listed here first.'
    : state === 'warn' ? 'You can publish, but read the warnings listed here first.'
    : 'Ready to publish: Pacto checked the change and found no problem.';
  return { state, text, findings, next: once.filter((x) => x.next) };
}
