// One reader per row kind a fact answers (pkg/facts stageRow, decisionRow and the findings' rows): a page draws a fact's
// row through these, never with a split of its own, so a row format changes in one place.
import { keyName } from './api/findings.ts';
import type { Fact } from './fact.svelte.ts';
import type { components } from '../../lib/generated/schema';
import type { RuleWords } from './api/delivery.ts';

// a Stage row: "<service> <environment> (<namespace>/<name>)"
export const stageOfRow = (r: string) => {
  const [svc = '', env = ''] = r.split(' ');
  return { svc, env };
};
// a decision row: "<namespace>/<name> <service> <version or ?> <environment>"
export const decisionOfRow = (r: string) => {
  const [op = '', svc = '', ver = '', env = ''] = r.split(' ');
  const at = op.indexOf('/');
  return { ns: at < 0 ? '' : op.slice(0, at), name: op.slice(at + 1), svc, ver: ver === '?' ? '' : ver, env };
};
// the page a finding's entity has: a service's (its target's, its revision's) or the entity's own
const PAGE: Record<string, string> = { service: 'services', target: 'services', revision: 'services', external: 'externals', source: 'sources', cluster: 'clusters', offering: 'offerings', owner: 'teams', domain: 'domains' };
// a finding row: "<kind>:<key> <code> <reason>"; a service's finding names its service by name
export const findingOfRow = (r: string) => {
  const sp = r.indexOf(' '), ent = sp < 0 ? r : r.slice(0, sp), rest = sp < 0 ? '' : r.slice(sp + 1);
  const at = ent.indexOf(':'), kind = ent.slice(0, at), key = ent.slice(at + 1);
  const cs = rest.indexOf(' ');
  const name = PAGE[kind] === 'services' ? keyName(key) : key.slice(key.indexOf(':') + 1);
  return { kind, key, name, href: `#/${PAGE[kind] ?? 'services'}/${encodeURIComponent(name)}`, code: cs < 0 ? rest : rest.slice(0, cs), why: cs < 0 ? '' : rest.slice(cs + 1) };
};
// a gate row of ladder.checks (pkg/facts ladderGateRow): its fields as a query string, every one written
export const gateOfRow = (row: string) => {
  const v = new URLSearchParams(row);
  const s = (k: string) => v.get(k) ?? '';
  // a count the row does not write (or writes as no number) is absent, unknown, never 0 (RC60)
  const n = (k: string) => { const x = v.get(k); return x == null || x.trim() === '' || !Number.isFinite(Number(x)) ? undefined : Number(x); };
  // threshold: the gate's figures as the server's fields (pkg/facts GateThreshold, RC10), absent when it declares none
  return { type: s('type'), state: s('state'), rule: s('rule') as unknown as RuleWords, stages: n('stages'), holds: n('holds'), platform: s('platform') === 'true', group: s('group'), ...(v.get('block') ? { block: s('block') } : {}),
    ...(v.get('threshold') ? { threshold: JSON.parse(s('threshold')) as components['schemas']['Facts.GateThreshold'] } : {}) };
};
// an entity row: its key (an offering's, a golden path's, a found release's), and the name its last part gives
export const entityOfRow = (r: string) => ({ key: r, name: r.slice(r.lastIndexOf('/') + 1).replace(/^offering:/, '') });
// a bundled offering row of golden.bundled: "<offering> via <dependency>"
export const bundleOfRow = (r: string) => {
  const at = r.indexOf(' via ');
  return at < 0 ? { offering: r, dep: r } : { offering: r.slice(0, at), dep: r.slice(at + 5) };
};
// a row keyed by its first word: "<key> <words…>" (a starter group and its label, a draft id and its kind and name)
export const keyedRow = (r: string) => {
  const sp = r.indexOf(' ');
  return sp < 0 ? { key: r, rest: '' } : { key: r.slice(0, sp), rest: r.slice(sp + 1) };
};
// rowKeys: the first word of every row of the facts given, once all of them are known (null until then): the set a
// drawing keeps its items to (a membership, never a list of its own)
export const rowKeys = (...fs: Fact[]): Set<string> | null => (fs.every((f) => f.state === 'known') ? new Set(fs.flatMap((f) => (f.state === 'known' ? f.rows.map((r) => keyedRow(r).key) : []))) : null);
// an exception row of security.exceptions (pkg/facts security): "<service>|<advisory id>"
export const exceptionOfRow = (r: string) => {
  const at = r.indexOf('|');
  return { svc: at < 0 ? r : r.slice(0, at), id: at < 0 ? '' : r.slice(at + 1) };
};
// a draft row of drafts.pending and drafts.review: "<id> <kind> <name>"
export const draftOfRow = (r: string) => {
  const { key, rest } = keyedRow(r), sp = rest.indexOf(' ');
  return { id: key, kind: sp < 0 ? rest : rest.slice(0, sp), name: sp < 0 ? '' : rest.slice(sp + 1) };
};
// a claim row of service.claims: "<offering>\t<phase>\t<tone>\t<word>"
export const claimOfRow = (r: string) => {
  const [offering = '', phase = '', tone = '', word = ''] = r.split('\t');
  return { offering, phase, tone, word };
};
// a version row of service.versionStates: "<version>\t<state>\t<environments, comma-separated>"
export const versionOfRow = (r: string) => {
  const [v = '', state = '', envs = ''] = r.split('\t');
  return { v, state, envs: envs ? envs.split(',') : [] };
};
// an accepted break row of contract.acceptedBreaks: "<consumer and provider>@<version>"
export const breakOfRow = (r: string) => {
  const at = r.lastIndexOf('@');
  return at < 0 ? { who: r, version: '' } : { who: r.slice(0, at), version: r.slice(at + 1) };
};
// a target row (a target key, "<cluster uid>/<namespace>/<kind>/<name>"): its name and the page it opens
export const targetOfRow = (k: string) => ({ key: k, name: keyName(k), href: `#/targets/${k.split('/').map(encodeURIComponent).join('/')}` });
// a counted row: "<label>: <count>" (a licence and the packages that carry it)
export const countedRow = (r: string) => {
  const at = r.lastIndexOf(': '), x = at < 0 ? '' : r.slice(at + 2).trim();
  // a row with no count, or one that is no number, says none: unknown, never 0 (RC60)
  return at < 0 || x === '' || !Number.isFinite(Number(x)) ? { id: at < 0 ? r : r.slice(0, at), n: undefined } : { id: r.slice(0, at), n: Number(x) };
};
// a validation finding row: "<severity> <code> <message>"
export const checkedRow = (r: string) => {
  const a = r.indexOf(' '), b = a < 0 ? -1 : r.indexOf(' ', a + 1);
  return { severity: a < 0 ? r : r.slice(0, a), code: a < 0 ? '' : b < 0 ? r.slice(a + 1) : r.slice(a + 1, b), message: b < 0 ? '' : r.slice(b + 1) };
};
// a caller row of service.callers: "<service>" or "<service> route <route>"
export const callerOfRow = (r: string) => {
  const at = r.indexOf(' route ');
  return at < 0 ? { name: r, how: '' } : { name: r.slice(0, at), how: `route ${r.slice(at + 7)}` };
};
