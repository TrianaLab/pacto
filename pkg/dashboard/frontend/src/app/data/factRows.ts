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
  // threshold: the gate's figures as the server's fields (pkg/facts GateThreshold, RC10), absent when it declares none
  return { type: s('type'), state: s('state'), rule: s('rule') as unknown as RuleWords, stages: Number(s('stages')), holds: Number(s('holds')), platform: s('platform') === 'true', group: s('group'), ...(v.get('block') ? { block: s('block') } : {}),
    ...(v.get('threshold') ? { threshold: JSON.parse(s('threshold')) as components['schemas']['Facts.GateThreshold'] } : {}) };
};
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
// todoKeyOfRow: the attention item a served To do row names (RC02), by its part: a decision by its operation (its first
// word), a Fix by its drill key (fix:<row>), a review by its own key (ladder:, preview:, review:ci) or its draft id
export const todoKeyOfRow = (group: 'decide' | 'fix' | 'review', r: string): string => {
  const k = keyedRow(r).key;
  return group === 'fix' ? `fix:${r}` : group === 'decide' || /^(ladder|preview|review):/.test(k) ? k : `draft:${k}`;
};
// rowKeys: the first word of every row of the facts given, once all of them are known (null until then): the set a
// drawing keeps its items to (a membership, never a list of its own)
export const rowKeys = (...fs: Fact[]): Set<string> | null => (fs.every((f) => f.state === 'known') ? new Set(fs.flatMap((f) => (f.state === 'known' ? f.rows.map((r) => keyedRow(r).key) : []))) : null);
// a counted row: "<label>: <count>" (a licence and the packages that carry it)
export const countedRow = (r: string) => {
  const at = r.lastIndexOf(': ');
  return at < 0 ? { id: r, n: 0 } : { id: r.slice(0, at), n: Number(r.slice(at + 2)) };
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
