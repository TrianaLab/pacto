// The service builder's review (cold test 5, rule a; R15-fields): every finding Review lists is the server's, the plan's
// notes and prerequisites (data/served.ts Finding, made in ServiceBuilder from what the plan answered); this module says
// only what happens after publishing, a Step (kit/readiness.ts) that judges nothing.
import { andList } from '../../kit/kit.ts';
import { restoreAllows } from '../../data/builder/reads.ts';
import type { Step } from '../../kit/readiness.ts';
import { deliverWords } from '../../data/attention.svelte.ts';
import type { Off } from '../../data/api/offerings.ts';
import { node, type Canvas } from './canvas.ts';

// ── required fields, public addresses and references to another block: the plan's own refusals (ParameterRequired at the
// field, pkg/validation BlockFindings; ParameterOutOfRange, dependencyFindings), which Review lists and stops on (flow.errs),
// so the builder makes no finding of its own for them (R15-fields)

// ── the next step after publishing (r5 C2): delivering the version is what makes the service use its new blocks ──
// cold test 13 C14: what a restore will allow comes from the one rule the recovery record reads (restoreAllows)
// runsAs: the running workload a declare start adopts (audit r3 W17): it runs already, so publishing only describes it
export function afterPublish(o: { ver: string; envs: readonly string[]; svc: string; uses: readonly string[]; backup: boolean; bucket?: boolean; runsAs?: string }): string {
  const then = [o.uses.length ? `${o.svc} uses ${andList([...o.uses])}` : '', o.backup ? 'backups start' : '', restoreAllows({ backup: o.backup, bucket: !!o.bucket })].filter(Boolean).join(', ');
  if (o.runsAs && !o.envs.length) return `After publishing, ${o.svc} is described as it runs (${o.runsAs}); nothing restarts${then ? `, then ${then}` : ''}.`;
  // R13-14 (RC64): where and how the version is delivered is said once, by the one delivery model (data/attention deliverWords
  // over the Stage records, the builder's What changes line); the next step only says what follows once it runs
  return then ? `Once ${o.ver} runs, ${then}.` : `Follow ${o.svc} ${o.ver} on its page as it is delivered.`;
}
// deliverOf (R13-14, RC64): the builder's one delivery sentence, over the Stage records (stages: the environments a Stage
// delivers svc into, [] none, null not known) and the one model's words (data/attention deliverWords); a service no Stage
// delivers that runs somewhere keeps running what runs there, never "runs nowhere" and never a Stage it does not have
export function deliverOf(svc: string, stages: readonly string[] | null, runs: readonly string[], takes: Readonly<Record<string, string>> = {}): string {
  if (stages && !stages.length && runs.length) return `Publishing does not deliver it: no Stage delivers ${svc}, so ${andList([...runs])} ${runs.length === 1 ? 'keeps' : 'keep'} running what runs there now until a Stage delivers the new version.`;
  return deliverWords(stages, takes);
}
// the next step of a builder change: the blocks the service starts using once its new version is delivered
export function nextSteps(c: Canvas, offs: readonly Off[], o: { ver: string; envs: readonly string[]; svc: string; svcId?: string; runsAs?: string }): Step[] {
  const added = c.edges.filter((e) => !e.pub && e.kind === 'claim' && e.from === o.svcId).map((e) => node(c, e.to)).filter((n) => !!n);
  // every change that moves the version has the step, whatever it adds (minor 6, cold test 11: the route review had none)
  if (!o.ver) return [];
  // a backup is the catalog's backup family (data, never a block name)
  const isBackup = (n: { offering?: string }) => offs.find((x) => x.n === n.offering)?.fam === 'backup';
  const backup = added.some(isBackup);
  // a database whose backup bucket this change sets returns to any moment (the rule the recovery record reads); the
  // summary describes this change alone, never a bucket an earlier version set (cold test 15 C3)
  const bucket = c.nodes.some((n) => n.kind === 'offering' && (!n.pub || n.changed) && typeof n.values?.backupBucket === 'string' && !!n.values.backupBucket);
  // what goes on another block (a certificate on the database) is no block the service uses (cold test 11 C2)
  const onBlock = (n: { id: string }) => c.edges.some((e) => e.kind === 'attach' && e.from === n.id);
  return [{ code: 'after-publish', text: afterPublish({ ...o, uses: added.filter((n) => !isBackup(n) && !onBlock(n)).map((n) => n.name), backup, bucket }) }];
}
