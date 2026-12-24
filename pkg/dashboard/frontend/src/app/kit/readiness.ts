// The one publish-readiness verdict (cold test 5, rule a): every review that says whether a change is ready to publish
// says it through readiness(), so a ready verdict never sits beside a warning or a problem.
// A finding (check) is what Pacto would flag: block when the change cannot work as drawn (a problem), else a warning.
// next: something that only happens after publishing (deliver the version): listed as a next step, never a finding,
// so it never lowers the verdict.
// run: the finding's own action (cold test 17 M3), drawn as a button labelled act wherever the finding is listed
export type Check = { code: string; text: string; fix?: string; block?: boolean; href?: string; act?: string; next?: boolean; run?: () => void };
export type Readiness = { state: 'blocked' | 'warn' | 'ok'; text: string; findings: Check[]; next: Check[] };

// errs: the refusals the plan answered, each a problem
// sendTo (R11-06, RC02): the team the change goes to for review when this person cannot publish it: the verdict says the
// change is ready to send to them, never "Ready to publish" to a person whose only action is a proposal
export function readiness(checks: readonly Check[], errs = 0, sendTo = ''): Readiness {
  const once = checks.filter((x, i) => checks.findIndex((y) => y.text === x.text) === i);
  const findings = once.filter((x) => !x.next).sort((a, b) => Number(!!b.block) - Number(!!a.block));
  const stops = errs + findings.filter((x) => x.block).length, warns = findings.length;
  const state = stops ? 'blocked' : warns ? 'warn' : 'ok';
  const text = stops ? `Not ready to publish: fix ${stops > 1 ? `these ${stops} problems` : 'this problem'} first.`
    : warns ? `You can ${sendTo ? 'send it' : 'publish'}, but read ${warns > 1 ? `these ${warns} warnings` : 'this warning'} first.`
    : sendTo ? `Ready to send: Pacto checked the change and found no problem. Team ${sendTo.replace(/^team /, '')} reviews and publishes it.`
    : 'Ready to publish: Pacto checked the change and found no problem.';
  return { state, text, findings, next: once.filter((x) => x.next) };
}
