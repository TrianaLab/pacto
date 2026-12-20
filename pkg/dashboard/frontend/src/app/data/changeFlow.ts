// The change flow's words (#600 M16 phase 5): edit, plan, Review and publish, result. One verb per outcome, the change
// as before and after, and what the result says, so every page that changes something says it the same way.
import { api, type BlockPlan, type BlockPublished } from '../../lib/api.ts';
import { parseYaml } from '../yaml.ts';
import { publishedSaid } from '../kit/vocab.ts';
import { labelOf } from '../kit/labels.ts';

// One field the change sets: its dotted key, what it was and what it becomes ('' before: the field is new; '' after: removed).
export type Delta = { key: string; from: string; to: string };
const word = (v: unknown): string => (v == null ? '' : typeof v === 'string' ? v : Array.isArray(v) && v.every((x) => typeof x !== 'object' || x == null) ? v.join(', ') : JSON.stringify(v));
function flat(v: unknown, at: string, out: Map<string, string>) {
  if (v && typeof v === 'object' && !Array.isArray(v)) { for (const [k, x] of Object.entries(v)) flat(x, at ? `${at}.${k}` : k, out); return; }
  if (at) out.set(at, word(v));
}
const tree = (y: unknown): unknown => { if (typeof y !== 'string') return y ?? {}; try { return parseYaml(y) ?? {}; } catch { return {}; } };
// beforeAfter lists every field that differs between two documents (YAML text or parsed), in the order the new one names them.
export function beforeAfter(before: unknown, after: unknown): Delta[] {
  const a = new Map<string, string>(), b = new Map<string, string>();
  flat(tree(before), '', a); flat(tree(after), '', b);
  const keys = [...new Set([...b.keys(), ...a.keys()])];
  return keys.filter((k) => (a.get(k) ?? '') !== (b.get(k) ?? '')).map((k) => ({ key: k, from: a.get(k) ?? '', to: b.get(k) ?? '' }));
}

// A delta in words (cold test 14 B1), one rule for every surface that shows a change field by field: a binding path names
// its adapter and environment ('Default adapter', 'Adapter in prod', 'Region in prod'), any other path its parts in plain
// words, and a block reference its name and version, never its digest ('awsRds 1.1.0').
export function keyWords(k: string): string {
  if (k === 'adapter') return 'Default adapter';
  if (k === 'allowedAccounts') return 'Allowed cloud accounts';
  const env = /^adapters\.([^.]+)\.(?:ref|values\.(.+))$/.exec(k);
  if (env) return env[2] ? `${labelOf(env[2])} in ${env[1]}` : `Adapter in ${env[1]}`;
  const dv = /^adapterValues\.(.+)$/.exec(k);
  if (dv) return `${labelOf(dv[1])}, default adapter`;
  return k.replace(/^service\./, '').split('.').map((x) => labelOf(x)).join(' › ');
}
const REF = /^oci:\/\/(?:[^/]+\/)*([^/:@]+)(?::([^@]+))?(?:@sha256:[0-9a-f]+)?$/;
export const valueWords = (v: string) => v.split(', ').map((x) => { const m = REF.exec(x); return m ? `${m[1]}${m[2] ? ' ' + m[2] : ''}` : x; }).join(', ');
// planDeltas is every field plan p changes against what is published (the revision a draft was planned on, which the
// server answers as base, else what the block publishes now), the files beside its declarations included (an offering's
// producers file, where its adapter and accounts live); a field both name is said once. A draft's review, its card and the
// ask preview read it, so all three show the same change.
export async function planDeltas(p: BlockPlan, read = publishedOf): Promise<Delta[]> {
  const all = [...beforeAfter(p.base ?? (p.name ? await read(p.kind, p.name) : ''), p.declarations ?? ''),
    ...Object.keys(p.files ?? {}).filter((f) => p.baseFiles && f in p.baseFiles).flatMap((f) => beforeAfter(p.baseFiles![f], p.files![f]))];
  return all.filter((x, i) => all.findIndex((y) => y.key === x.key) === i);
}

// The one verb a change ends with: Request for what someone else provides, Approve and publish for a draft someone else
// planned, Send for approval when an agent plans what only a person changes (the plan's needsPerson codes and
// personKeys), else Publish. A person publishes those themselves: only the publish result says when a second signature
// is needed (resultOf).
export type Verb = 'Publish' | 'Send for approval' | 'Request' | 'Approve and publish';
export function verbOf(o: { request?: boolean; review?: boolean; agent?: boolean; plan?: Pick<BlockPlan, 'needsPerson' | 'personKeys'> | null }): Verb {
  if (o.request) return 'Request';
  if (o.review) return 'Approve and publish';
  return o.agent && (o.plan?.needsPerson?.length || o.plan?.personKeys?.length) ? 'Send for approval' : 'Publish';
}
// Who publishes, in words: the plan's keys only a person changes are named; its codes (SettingNeedsPerson) never are.
// gateways: another team's shared gateways the change routes through: the kernel pins the gateway's published version and
// asks its owner nothing (pkg/block/gateway.go), so the words say why that team does not sign (cold test 5, C4)
export function whoPublishes(o: { agent?: boolean; plan?: Pick<BlockPlan, 'needsPerson' | 'personKeys'> | null; gateways?: readonly { name: string; owner: string }[] }): string {
  const keys = [...new Set((o.plan?.personKeys ?? []).filter((k) => !/^[A-Z][A-Za-z]+$/.test(k)))];
  const gw = (o.gateways ?? []).filter((g) => g.owner).map((g) => ` ${routeSign(g)}.`).join('');
  if (!o.agent || (!keys.length && !o.plan?.needsPerson?.length)) return `You. No second person needed.${gw}`;
  return (keys.length ? `A person publishes it: only a person changes ${keys.join(', ')}.` : 'A person publishes it: only a person makes this change.') + gw;
}
// why the owner of a shared gateway does not sign a route through it, the one wording the review and the route's notes use
export const teamWords = (owner: string) => (/^team\b/i.test(owner) ? owner.replace(/^team-/i, 'team ') : `team ${owner}`);
// cold test 13 C15: a route is the service's own (the gateway sends traffic to it); the gateway's team keeps the gateway
export const routeSign = (g: { name: string; owner: string }) => `${g.name} belongs to ${teamWords(g.owner)}, who do not need to sign: a route is owned by the service the gateway sends traffic to, and ${teamWords(g.owner)} keeps the shared gateway running for every service that routes through it`;
// cold test 13 C15 and M3, the one publish label: the verb with the version it makes (Publish payments-webhooks 1.9.0),
// else with what it adds (Request database), else with how many changes it holds, so no button reads a bare Publish
// here and Publish 2 changes elsewhere
export const publishLabel = (verb: string, o: { n: number; what?: string; name?: string; ver?: string }) =>
  o.ver && o.name ? `${verb} ${o.name} ${o.ver}` : o.what ? `${verb} ${o.what}` : `${verb} ${o.n} ${o.n === 1 ? 'change' : 'changes'}`;

// What the result says once the write answered: a draft waiting for a second signature is never Published.
// digest: the published artifact's, when the reference names it: the Audit log event the result links to
export type Result = { state: 'Published' | 'Needs a second signature'; text: string; ref: string; digest: string };
export function resultOf(p: Pick<BlockPublished, 'ref' | 'draft'>): Result {
  const rev = p.ref.replace(/^oci:\/\//, '').replace(/@sha256:.*$/, '');
  const digest = p.ref.match(/sha256:[0-9a-f]+$/)?.[0] ?? '';
  return p.draft
    ? { state: 'Needs a second signature', text: `Saved ${rev} as a draft: a second person signs it before it changes anything.`, ref: rev, digest }
    : { state: 'Published', text: publishedSaid(rev), ref: rev, digest };
}

// publishedOf reads the declarations the block publishes now: '' for a block not published yet or a read that failed.
export async function publishedOf(kind: string, name: string, a: Pick<typeof api, 'blockList' | 'blockGet'> = api): Promise<string> {
  const l = await Promise.resolve().then(() => a.blockList({ kind, q: name, pageSize: 50 })).catch(() => null);
  const b = l?.blocks?.find((x) => x.name === name);
  if (!b) return '';
  return (await Promise.resolve().then(() => a.blockGet({ ref: b.ref, detail: 'code' })).catch(() => null))?.declarations ?? '';
}
