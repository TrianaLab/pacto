// Build's Path to production edits (#600 M16 phase 9): the live name check of a new environment, the '+' insert on a
// ladder with its one checks question, the check kinds a step can take (each one it cannot take named with the reason), a
// check's effective value, the approvers an approval check starts from and who follows each ladder (the default ladder
// plus its exceptions). Every edit goes into the shared ladder draft that the sticky bar's Review and publish plans.
import { isTeamKey, ownerName, teamSaid } from '../../../lib/team.ts';
import { edGraph, edLadderPath, edDropGate, blockFor, slugName, madeGateName, type EdDraft, type EdRule, type EditRule, type PlatformMap } from './arrives.ts';
import { gateName, drawnAs, isDrafted } from '../../kit/vocab.ts';
import type { components } from '../../../lib/generated/schema';
export type MapStepGate = components['schemas']['MapStepGate'];
import type { Gate } from './delivery.ts';
import { findByName } from '../names.ts';
import { wordOf } from '../states.ts';

// The environment a new name exactly duplicates (RC68, data/names.ts), offered as Use it here, with the ladders it is on;
// none for an empty or a new name. Whether the name is taken, or a name at all, is the server's name rule (POST
// /api/field-check, given the draft's names as held), which the form runs beside it (R15-forms): never judged here.
export type NameCheck = { like?: { id: string; name: string; on: string[] } };
export function envNameCheck(x: EdDraft, v: string): NameCheck {
  const same = v.trim() ? findByName(x.envs, v.trim()) : undefined;
  if (!same) return {};
  return { like: { id: same.id, name: same.name, on: x.ladders.filter((l) => l.path.includes(same.id)).map((l) => l.name) } };
}

// The '+' on a ladder: env goes into the ladder's path at position at (0 is before the first step, path.length after the
// last). A check guards the way into its environment, so inserting between two steps keeps the checks on the step into
// the old target by default (inserting never weakens prod); move puts the checks the platform map sets there on the step
// into the new environment instead. A check a Stage sets is that Stage's and always stays. An environment already on the
// ladder goes in too: the platform map plan refuses the ladder that passes through it twice, at its path.
export function edInsertStep(m: NonNullable<PlatformMap>, x: EdDraft, lid: string, at: number, env: string, move = false) {
  const l = x.ladders.find((y) => y.id === lid); if (!l) return;
  const prev = l.path[at - 1], next = l.path[at];
  const moving = move && prev && next ? (edGraph(m, x).ladders.find((y) => y.id === lid)?.gates[`${prev}>${next}`] ?? []).filter((g) => !!g.block || isDrafted(g.state)) : [];
  edLadderPath(x, lid, [...l.path.slice(0, at), env, ...l.path.slice(at)]);
  for (const g of moving) {
    const b = g.block ?? blockFor(m, g.type);
    edDropGate(x, lid, `${prev}>${next}`, g.type, g.block);
    l.gates = { ...(l.gates ?? {}), [`${prev}>${env}`]: [...(l.gates?.[`${prev}>${env}`] ?? []), b] };
  }
}

// The check kinds a gate block takes (policy.schema.json), drawn as the gate types a step shows. A kind the step cannot take
// says why in words: one of each kind per step, and the vulnerability check and the contract check are no gate block.
export const CHECK_KINDS = ['approval', 'readiness', 'impact', 'window', 'progressive', 'runtime', 'policy', 'external'];
export type CheckKind = { kind: string; type: string; label: string; why: string };
// served: the platform map plan's step gates for this step (BlockPlan stepGates: published, added by this draft, or held by
// the reader's open ask), null while it is planned
export function checkKinds(onStep: readonly Pick<Gate, 'type' | 'block' | 'state'>[], served: readonly MapStepGate[] | null = null): CheckKind[] {
  // ponytail: while the plan is read (served null) a kind a gate block sets on the step keeps Add off as already there
  const published = (t: string) => served == null && onStep.some((g) => g.type === t && !!g.block);
  return [
    // R6-02 (RC03), root review 18 item 14: a kind only the reader's draft adds is proposed, and one their open ask holds is
    // sent for review, as the plan serves it per step and kind; never "already on this step", never worked out here
    ...CHECK_KINDS.map((k) => { const t = drawnAs(k); const st = served?.find((x) => x.kind === t)?.state ?? (published(t) ? 'published' : ''); return { kind: k, type: t, label: gateName(k), why: wordOf('mapStepGate.state', st) }; }),
    { kind: 'vulnerability', type: 'vuln', label: gateName('vuln'), why: 'Each Stage turns it on itself: change the threshold in Settings.' },
    { kind: 'check', type: 'check', label: gateName('check'), why: 'Every promotion runs it already.' },
  ];
}

// The value a check takes on this step, in a few words: what its gate block sets when Pacto read it, else the threshold the
// server serves (RC10, pkg/facts GateThreshold: never a figure read out of the rule's words), else on (a check with
// nothing to set). Unknown is said, never guessed.
export function effectiveOf(g: Pick<Gate, 'type' | 'rule' | 'block' | 'threshold'>, v?: Record<string, unknown>): string {
  const th = g.threshold;
  switch (g.type) {
    case 'readiness': { const n = typeof v?.minScore === 'number' ? v.minScore : th?.minScore; const to = th?.maxScore != null && typeof v?.minScore !== 'number' ? th.maxScore : null; return n == null ? 'unknown' : to != null ? `scores ${n} to ${to}` : `score ${n}`; }
    case 'person': { const who = approversOf(g, v); return who.length ? who.map((w) => (isTeamKey(w) ? teamSaid(w) : w.replace(/^(role|user):/, '$1 '))).join(', ') : 'any person'; }
    case 'waves': { const n = typeof v?.waves === 'number' ? v.waves : th?.waves; return n == null ? 'unknown' : `moves in ${n} waves`; }
    case 'budget': return th?.budgetMin == null ? 'unknown' : `${th.budgetMin}% left`;
    case 'soak': return th?.window || 'unknown';
    // R6-05: a change window reads its days, hours and time zone, never "on"
    case 'window': { const days = Array.isArray(v?.days) ? (v.days as string[]).join(', ') : '', hours = typeof v?.hours === 'string' ? v.hours : '', tz = typeof v?.timezone === 'string' ? `(${v.timezone})` : ''; return [days, hours, tz].filter(Boolean).join(' ') || 'unknown'; }
    default: return 'on';
  }
}

// The approvers an approval check starts from when it is opened: the gate block's approvers when Pacto read them, else
// the teams its rule names (team <name>), so a published approval never opens empty and fails ParameterRequired.
export function approversOf(g: Pick<Gate, 'threshold'>, v?: Record<string, unknown>): string[] {
  if (Array.isArray(v?.approvers)) return (v.approvers as unknown[]).map(String).filter(Boolean);
  return g.threshold?.approvers ?? [];
}

// Who follows each ladder: one default ladder (everything else) and exceptions by domain, team or label. ladderFor answers
// the ladder a service follows, exceptions first; followsLine says it for one ladder, naming the exceptions the default
// gives way to. An unset rule keeps the published one, which Pacto did not read: unknown, never a guess.
export type Follower = { domain?: string; team?: string; labels?: Record<string, string> };
export function ladderFor(s: Follower, ls: readonly { id: string; rule?: EdRule }[]): string | null {
  const hit = ls.find((l) => { const r = l.rule; if (!r || r.k === 'default' || !r.v) return false;
    if (r.k === 'label') { const [k, val] = r.v.split('='); return s.labels?.[k] === val; } return s[r.k] === r.v; });
  return hit?.id ?? ls.find((l) => l.rule?.k === 'default')?.id ?? null;
}
const ruleWords = (r: EdRule) => (r.k === 'label' ? `label ${r.v ?? ''}` : `${r.k} ${r.v ?? ''}`);
export function followsLine(lid: string, ls: readonly { id: string; name: string; rule?: EdRule }[]): string {
  const l = ls.find((x) => x.id === lid); if (!l?.rule) return 'Who follows it is as published.';
  if (l.rule.k !== 'default') return `Services with ${ruleWords(l.rule)}.`;
  const ex = ls.filter((x) => x.id !== lid && x.rule && x.rule.k !== 'default');
  return ex.length ? `Every service no other ladder takes. Except ${ex.map((x) => `${ruleWords(x.rule!)} (${x.name})`).join(', ')}.` : 'Every service.';
}

// The gate block a new check plans, named after the step it guards so two steps never share one by accident
export const checkBlockName = madeGateName;

// A check's rule as the gate block it plans (policy.schema.json): one kind with its own values. Its values are judged by
// the plan check alone (GateRule's field validator, R15-09), never here.
// the waves as typed (10,50,100): each size but a last 100, the share the waves up to it cover, sent as typed so the plan
// check judges it (a number reads as a percentage)
const sizesOf = (r: EditRule) => { const xs = (r.waves ?? '').split(/[\s,]+/).filter(Boolean); if (xs.at(-1) === '100') xs.pop(); return xs.map((x) => (/^\d+$/.test(x) ? `${x}%` : x)); };
export function ruleValues(r: EditRule, tz = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'): Record<string, unknown> {
  const sizes = sizesOf(r);
  switch (r.t) {
    case 'approval': return { type: 'approval', approvers: (r.who ?? '').split(/[\s,]+/).filter(Boolean), count: r.n ?? 1 };
    case 'readiness': return { type: 'readiness', minScore: r.min ?? 70 };
    case 'impact': return { type: 'impact', unknown: 'hold' };
    case 'window': return { type: 'window', timezone: tz, ...(r.days?.length ? { days: r.days } : {}), ...(r.hours ? { hours: r.hours } : {}) };
    case 'policy': return { type: 'policy', bundle: r.bundle };
    case 'progressive': return { type: 'progressive', waves: sizes.length + 1, ...(sizes.length ? { sizes } : {}), ...(r.wait ? { wait: r.wait } : {}), ...(r.budget != null ? { budget: r.budget } : {}) };
    case 'external': return { type: 'external', provider: r.prov };
    default: return { type: r.t };
  }
}
export const NEW_RULE: Record<string, EditRule> = { approval: { t: 'approval', n: 1, who: '' }, readiness: { t: 'readiness', min: 70 }, window: { t: 'window', days: [], hours: '' }, policy: { t: 'policy', bundle: '' }, progressive: { t: 'progressive', waves: '10,50,100', wait: '', budget: null }, external: { t: 'external', prov: '' }, impact: { t: 'impact' }, runtime: { t: 'runtime' } };

// A check set on a step in the draft: its gate block's values go into the draft (planned with the platform map by the
// one Review and publish) and a new block is put on the step. name is the block a published check already is. A second
// check of one kind on a step is the platform map plan's refusal there (GateAlreadyOnStep at ladders.<l>.gates.<step>).
export function edCheck(x: EdDraft, lid: string, seg: string, r: EditRule, name?: string) {
  const to = seg.split('>')[1];
  const block = name ?? checkBlockName(r.t, x.envs.find((e) => e.id === to)?.name ?? to);
  if (!name) {
    const l = x.ladders.find((y) => y.id === lid); if (!l) return;
    l.gates = { ...(l.gates ?? {}), [seg]: [...(l.gates?.[seg] ?? []), block] };
  }
  x.pol = { ...(x.pol ?? {}), [block]: ruleValues(r) };
}

// RC08 (audit r3 W18), the one golden-path expansion: a golden path's start reads its published template once, the
// digest-pinned reference its start takes (the kernel refuses any other) and its contract, which the builder draws and
// Code shows; a golden path with no pinned reference says why it cannot start yet.
// open (R10-22, RC67): the slots the golden path leaves open, which the person chooses when a service starts from it
export type GpExpansion = { ref: string; doc: Record<string, unknown>; open: string[] } | { why: string };
export async function gpExpansion(name: string): Promise<GpExpansion> {
  const { goldenPath } = await import('./offerings.ts');
  const { parseYaml } = await import('../../yaml.ts');
  const g = await goldenPath(name).catch(() => null);
  const t = g?.d.service.template;
  if (!t?.instantiate?.ref) return { why: t?.instantiateReason || `Pacto cannot read the golden path ${name}: open its page to see why.` };
  let doc: Record<string, unknown> = {};
  try { const d = parseYaml(g!.contract); if (d && typeof d === 'object' && !Array.isArray(d)) doc = d as Record<string, unknown>; } catch { /* a contract Pacto cannot read draws what the catalog lists */ }
  return { ref: t.instantiate.ref, doc, open: (t.unresolvedRequirements?.items ?? []).map((r) => r.ref).filter(Boolean) };
}

// RC09 (audit r3 W17, B2), the one declare read: every declare door (Describe it in a contract, ?declare=1, a found
// workload's Adopt) opens the builder with the name or workload it declares, and the builder reads the full proposed
// contract here once: the workload, the owner a source proposes, every dependency Pacto saw and the environments where it
// was seen running. expandDeclare (canvas.ts) puts it into the draft every surface reads.
// adopt: a service's name, or the workload's namespace/kind/name (then name is the service's name)
// clusters: the clusters Pacto saw the workload in (its key's and the declare read's), which place it in an environment
// when no deployment names one (R5-29: the builder opens on the environment where it runs, never the usual one)
export type DeclareSeed = { name: string; workload: string; owner: string; deps: string[]; observed: string[]; clusters?: string[] };
// adoptedWorkload: the namespace/kind/name a declare start adopts, from the door's adopt (a workload, or a found workload's
// label, which names its cluster: k8s:<cluster>/<namespace>/<Kind>/<name>) or else the resolved service key's segments k.
// Never the label: an Undo back to the workload start once planned the label and the kernel found nothing
export function adoptedWorkload(adopt: string, k: readonly string[] = []): string {
  const wl = adopt.startsWith('k8s:') ? adopt.slice(adopt.indexOf('/') + 1) : adopt;
  return wl.includes('/') ? wl : k.length >= 4 ? `${k[1]}/${k[2]}/${k.slice(3).join('/')}` : '';
}
// workloadOfKey: the namespace/kind/name a found service's key names, '' when it names none (an external system, a
// service read from a registry): the one rule of which found services a workload start may adopt
export const workloadOfKey = (key: string): string => (key.startsWith('k8s:') ? adoptedWorkload('', decodeURIComponent(key.slice(4)).split('/')) : '');
// foundAdopts: the found services a workload start may adopt, each as the workload its key names (what its declare door
// carries as adopt) and the label it is drawn by. A door carries the workload, never the label: a label is words
// ("redis-master (stateful set in cache-ns)"), which adoptedWorkload cannot read, so the seed planned an empty workload
export type FoundAdopt = { label: string; workload: string };
export const foundAdopts = (es: readonly { key: string; label: string }[]): FoundAdopt[] => es.flatMap((e) => { const workload = workloadOfKey(e.key); return workload ? [{ label: e.label, workload }] : []; });
export async function declareSeed(adopt: string, name = ''): Promise<DeclareSeed> {
  const { resolve, detail } = await import('./entity.ts');
  const { api } = await import('../../../lib/api.ts');
  const { envName } = await import('../envName.svelte.ts');
  const nm = name || adopt.split('/').pop() || adopt;
  const r = await resolve('service', nm).catch(() => null);
  const key = r && 'key' in r ? r.key : '';
  const k = key.startsWith('k8s:') ? decodeURIComponent(key.slice(4)).split('/') : [];
  const workload = adoptedWorkload(adopt, k);
  if (!key) return { name: nm, workload, owner: '', deps: [], observed: [] };
  const [d, plan] = await Promise.all([detail('service', key).catch(() => null), api.fleetDeclare({ serviceKey: key }).then((x) => x.plan ?? null, () => null)]);
  const deps = (d as { service?: { deployments?: { items?: { environment?: string }[] } } } | null)?.service?.deployments?.items ?? [];
  const own = plan?.fields?.find((f) => f.field === 'service.owner')?.value ?? '';
  return { name: nm, workload, owner: ownerName(own), deps: (plan?.ranges ?? []).map((x) => x.dependency), observed: [...new Set(deps.map((t) => envName(t.environment ?? '')).filter(Boolean))], clusters: [...new Set([k[0], plan?.cluster].filter((x): x is string => !!x))] };
}
