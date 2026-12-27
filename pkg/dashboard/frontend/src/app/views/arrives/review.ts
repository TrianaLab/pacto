// The service builder's review findings (cold test 5, rule a): each is a Check the one readiness verdict (kit/readiness.ts)
// reads, so a required field left empty, a version the service does not accept and what only happens after publishing
// are said the same way for every block kind.
import { possessive } from '../../kit/words.ts';
import { andList } from '../../kit/kit.ts';
import { restoreAllows, noBackupSaid, addBackupHref } from '../../data/builder/reads.ts';
import { prereqResolved } from '../../data/builder/states.ts';
import type { Check } from '../../kit/readiness.ts';
import { askTeam, type Prereq } from '../../data/prereq.ts';
import { deliverWords } from '../../data/attention.svelte.ts';
import type { Off } from '../../data/api/offerings.ts';
import { defaultsOf, missingOf, modelOf, node, ownerOf, type Canvas } from './canvas.ts';
import { labelOf, inSentence } from '../../kit/SchemaForm.svelte';

// ── versions against the ranges a service accepts (r5 C19) ──
type V = [number, number, number];
const ver = (s: string): V | null => { const m = /^v?(\d+)(?:\.(\d+))?(?:\.(\d+))?/.exec(s.trim()); return m ? [+m[1], +(m[2] ?? 0), +(m[3] ?? 0)] : null; };
const cmp = (a: V, b: V) => a[0] - b[0] || a[1] - b[1] || a[2] - b[2];
// one comparator of a range ('^16.0.0', '>=1.2', '1.x', '17'); null when it cannot be read
function holds(v: V, c: string): boolean | null {
  if (c === '*' || c === 'x') return true;
  const m = /^(\^|~|>=|<=|>|<|=)?\s*v?(\d+)(?:\.(\d+|x|\*))?(?:\.(\d+|x|\*))?$/.exec(c);
  if (!m) return null;
  const op = m[1] ?? '', wild = (x?: string) => x === undefined || x === 'x' || x === '*';
  const b: V = [+m[2], wild(m[3]) ? 0 : +m[3]!, wild(m[4]) ? 0 : +m[4]!];
  const d = cmp(v, b);
  if (op === '>=') return d >= 0; if (op === '>') return d > 0; if (op === '<=') return d <= 0; if (op === '<') return d < 0;
  // ^ keeps the leftmost non-zero part, ~ the minor; a bare version with wildcards or missing parts matches what it names
  const upper: V = op === '^' ? (b[0] ? [b[0] + 1, 0, 0] : b[1] ? [0, b[1] + 1, 0] : [0, 0, b[2] + 1])
    : op === '~' ? (wild(m[3]) ? [b[0] + 1, 0, 0] : [b[0], b[1] + 1, 0])
    : wild(m[3]) ? [b[0] + 1, 0, 0] : wild(m[4]) ? [b[0], b[1] + 1, 0] : [b[0], b[1], b[2] + 1];
  return d >= 0 && cmp(v, upper) < 0;
}
// whether version v is inside range: true for no range and for a range Pacto cannot read (never a false warning)
export function inRange(v: string, range: string): boolean {
  const x = ver(v);
  if (!x || !range.trim()) return true;
  const alts = range.split('||').map((a) => a.trim().replace(/(>=|<=|>|<|=)\s+/g, '$1').split(/\s+/).filter(Boolean).map((c) => holds(x, c)));
  if (alts.some((a) => a.includes(null))) return true;
  return alts.some((a) => a.every(Boolean));
}
// the highest of vals inside range, '' when none is
export const bestIn = (vals: readonly string[], range: string) => vals.filter((v) => ver(v) && inRange(v, range)).sort((a, b) => cmp(ver(b)!, ver(a)!))[0] ?? '';
// the block's version a change chooses: its version field, else the catalog version it pins
export const versionKey = (o: Pick<Off, 'tune'>) => o.tune.find((t) => /(^|\.)version$/i.test(t.k));
// a new block's values: its defaults (defaultsOf), its version the highest its service accepts when the default is outside
export function defaultsIn(o: Pick<Off, 'tune'>, range = ''): Record<string, string> {
  const d = defaultsOf(o), t = versionKey(o), best = t?.vals && range ? bestIn(t.vals, range) : '';
  return best && !inRange(d[t!.k] ?? '', range) ? { ...d, [t!.k]: best } : d;
}

// accepts: the range the service accepts for each dependency, by its name and by its offering's
export function versionChecks(c: Canvas, offs: readonly Off[], accepts: Readonly<Record<string, string>>, svc: string): Check[] {
  return c.nodes.flatMap((n) => {
    if (n.kind !== 'offering' || n.tmpl || (n.pub && !n.changed)) return [];
    const o = offs.find((x) => x.n === n.offering), range = accepts[n.offering ?? ''] || accepts[n.name];
    if (!o || !range) return [];
    const t = versionKey(o), chosen = t ? String(n.values?.[t.k] ?? t.def ?? '') : o.v;
    if (!chosen || inRange(chosen, range)) return [];
    const best = t?.vals ? bestIn(t.vals, range) : '';
    return [{ code: 'VersionOutOfRange', text: `${n.name} uses version ${chosen}, which ${svc} does not accept: it accepts ${n.offering} ${range}.`,
      fix: best ? `Select ${n.name} and pick ${best}.` : `Accept ${chosen} for ${n.offering} in the contract of ${svc}.` }];
  });
}

// ── required fields (r4 B3): every block kind, from its schema's required fields (missingOf) ──
const said = (k: string) => inSentence(labelOf(k));
export const requiredChecks = (c: Canvas, offs: readonly Off[]): Check[] => missingOf(c, offs).map(({ node: n, keys }) => ({
  code: 'ParameterRequired', block: true, text: `${n.name} needs its ${andList(keys.map(said))} before it can be published.`, fix: `Select ${n.name} and fill ${keys.length > 1 ? 'them' : 'it'} in.`,
}));

// ── a route's public address (r5 B4): a route that would publish with no host in an environment is held, the same as a
// required field left empty; an environment whose gateway has no base domain is GatewayHasNoBaseDomain's, said once
export const addressChecks = (routes: readonly { name: string; lines: readonly { env: string; host: string }[]; noDomain: readonly string[] }[]): Check[] => routes.flatMap((r) => {
  const miss = r.lines.filter((l) => !l.host && !r.noDomain.includes(l.env)).map((l) => l.env);
  return miss.length ? [{ code: 'ParameterRequired', block: true, text: `${r.name} needs its public address in ${andList(miss)} before it can be published.`, fix: 'Select the connection and fill in its address, or wait while Pacto reads the gateway\'s base domain.' }] : [];
});

// ── a field naming another block (r5 C16): every block kind, from its schema's x-pacto-dependency ──
// The value must be a block of that offering the same service holds (or one no service holds yet); a name that is none
// is the plan's ParameterOutOfRange (pkg/validation dependencyFindings), said before the publish.
export function referenceChecks(c: Canvas, offs: readonly Off[]): Check[] {
  return c.nodes.flatMap((n) => {
    if (n.kind !== 'offering' || n.tmpl || (n.pub && !n.changed)) return [];
    const own = ownerOf(c, n.id);
    return (offs.find((x) => x.n === n.offering)?.tune ?? []).flatMap((t) => {
      const dep = t.p?.dependency, v = String(n.values?.[t.k] ?? '').trim();
      if (!dep || !v || c.nodes.some((x) => x.kind === 'offering' && x.name === v && x.offering === dep && (!ownerOf(c, x.id) || ownerOf(c, x.id) === own))) return [];
      return [{ code: 'ParameterOutOfRange', block: true, text: `${possessive(n.name)} ${said(t.k)} names ${v}, and no ${dep} called ${v} is in this service.`, fix: `Select ${n.name} and pick a ${dep} from the list, or add one.` }];
    });
  });
}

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
export function nextSteps(c: Canvas, offs: readonly Off[], o: { ver: string; envs: readonly string[]; svc: string; svcId?: string; runsAs?: string }): Check[] {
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
  return [{ code: 'PROVISIONING_NONCONFORMANT', next: true, text: afterPublish({ ...o, uses: added.filter((n) => !isBackup(n) && !onBlock(n)).map((n) => n.name), backup, bucket }) }];
}

// ── the connection Secret (cold test 18 R18-26a, RC05 one preflight): every data block this change adds gives the app a
// connection Secret, and until a version of the service that reads it runs, the fleet raises PROVISIONING_NONCONFORMANT
// "Workload does not read its connection Secret" (pkg/finding words). Review says the same before the publish, with the
// one action that shows what the app must read, so "found no problem" never precedes that Fix item.
// show: selects the connection whose "What the app receives" lists the keys
export const SECRET_UNREAD = 'Workload does not read its connection Secret';
const DATA_MODELS = new Set(['offering-database', 'offering-cache', 'offering-queue', 'offering-bucket']);
export function secretChecks(c: Canvas, offs: readonly Off[], svc: string, svcId?: string, show?: (edge: string) => void): Check[] {
  const fam = (o?: string) => offs.find((x) => x.n === o)?.fam ?? '';
  return c.edges.filter((e) => !e.pub && e.kind === 'claim' && e.from === svcId).flatMap((e) => {
    const n = node(c, e.to);
    // only a block that holds data (a database, cache, queue or bucket: the catalog's model of it) gives the app a
    // connection Secret; a route, a certificate or a backup gives none of its own
    if (!n?.offering || n.tmpl || fam(n.offering) === 'backup' || !DATA_MODELS.has(modelOf(n, offs)) || c.edges.some((a) => a.kind === 'attach' && a.from === n.id)) return [];
    return [{ code: 'PROVISIONING_NONCONFORMANT', text: `${possessive(svc)} workload must read ${possessive(n.name)} connection Secret. Until a version of ${svc} that reads it runs, Pacto flags "${SECRET_UNREAD}" on ${svc}.`,
      fix: `Make ${svc} read the keys of ${possessive(n.name)} Secret, or map them to the names it reads.`, act: 'Show what the app must read', ...(show ? { run: () => show(e.id) } : {}) }];
  });
}

// ── prerequisites (cold test 14 B3): what a block needs that Pacto does not make, from the one rule the approve dialog and
// the service page read too (data/prereq.ts); each stays a warning until the draft no longer needs it
// cold test 15 C1: an open finding is a warning; one this change resolves is said as a step after it, never a warning
// cold test 17 M3: an open finding carries its action (copy the request to the owning team), a button in Review as on the page
export const prereqChecks = (ps: readonly Prereq[]): Check[] => ps.map((p) => (prereqResolved(p) ? { code: p.code, next: true, text: `Resolved by this change: ${p.solved}.` } : { code: p.code, text: p.text, fix: p.fix, act: p.action, run: () => askTeam(p) }));

// ── a missing backup (cold test 15 C3): a block this change adds whose offering takes a backup (a field naming a backup,
// x-pacto-dependency backup) and that none backs up keeps no backup where it will run. Review says it before the publish
// in the approve dialog's sentence (noBackupSaid), so the risk never first appears at the approval
// cold test 17 M3: the finding carries its action once, the approve dialog's Add a backup, so Review offers it as a button
// too (svc: the service the builder edits, '' for one not published yet, whose box is selected on the drawing instead)
export function backupChecks(c: Canvas, offs: readonly Off[], envs: readonly string[], svc = ''): Check[] {
  if (!envs.length) return [];
  return c.nodes.flatMap((n) => {
    if (n.kind !== 'offering' || n.tmpl || n.pub) return [];
    const t = offs.find((x) => x.n === n.offering)?.tune.find((x) => x.p?.dependency === 'backup');
    const backed = !!t && (!!String(n.values?.[t.k] ?? '').trim() || c.edges.some((e) => e.kind === 'attach' && e.to === n.id && offs.find((x) => x.n === node(c, e.from)?.offering)?.fam === 'backup'));
    return t && !backed ? [{ code: 'NoBackup', text: noBackupSaid(n.name, envs), ...(svc ? { fix: `Add a backup to ${n.name}`, href: addBackupHref(svc, n.name, envs[0]) } : { fix: `Select ${n.name} and add a backup.` }) }] : [];
  });
}
