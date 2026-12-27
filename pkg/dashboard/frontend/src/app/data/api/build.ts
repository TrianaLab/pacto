// Build's Path to production edits (#600 M16 phase 9): the live name check of a new environment, the '+' insert on a
// ladder with its one checks question, the check kinds a step can take (each one it cannot take named with the reason), a
// check's effective value, the approvers an approval check starts from and who follows each ladder (the default ladder
// plus its exceptions). Every edit goes into the shared ladder draft that the sticky bar's Review and publish plans.
import { isTeamKey, teamSaid } from '../../../lib/team.ts';
import { validName } from '../../kit/validation.ts';
import { edGraph, edLadderPath, edDropGate, blockFor, slugName, type EdDraft, type EdErr, type EdRule, type EditRule, type PlatformMap } from './arrives.ts';
import { gateName, DRAWN_AS } from '../../kit/vocab.ts';
import type { Gate } from './delivery.ts';
import { findByName } from '../names.ts';

const ENV_NAME = { test: validName };
// The live name check of a new environment: err is the refusal shown at the field (and counted), like the environment it
// exactly duplicates, offered as Use it here, with the ladders it is on. An empty name says nothing yet.
export type NameCheck = { err?: EdErr; like?: { id: string; name: string; on: string[] } };
export function envNameCheck(x: EdDraft, v: string): NameCheck {
  v = v.trim();
  if (!v) return {};
  const on = (id: string) => x.ladders.filter((l) => l.path.includes(id)).map((l) => l.name);
  // RC68: only an exact identity is the same environment (data/names.ts); a near miss is a new name
  const same = findByName(x.envs, v);
  if (!same) return ENV_NAME.test(v) ? {} : { err: ['NameInvalid', 'Lowercase letters, digits and dashes, at most 63.'] };
  const o = on(same.id);
  return { err: ['NameTaken', `${same.name} already exists${o.length ? ` on ladder ${o.join(', ')}` : ''}.`], like: { id: same.id, name: same.name, on: o } };
}

// The '+' on a ladder: env goes into the ladder's path at position at (0 is before the first step, path.length after the
// last). A check guards the way into its environment, so inserting between two steps keeps the checks on the step into
// the old target by default (inserting never weakens prod); move puts the checks the platform map sets there on the step
// into the new environment instead. A check a Stage sets is that Stage's and always stays.
export function edInsertStep(m: NonNullable<PlatformMap>, x: EdDraft, lid: string, at: number, env: string, move = false): EdErr | null {
  const l = x.ladders.find((y) => y.id === lid); if (!l) return ['NotFound', `No ladder ${lid} in the draft.`];
  if (at < 0 || at > l.path.length) return ['ParameterOutOfRange', `No position ${at} on ${l.name}.`];
  const prev = l.path[at - 1], next = l.path[at];
  const moving = move && prev && next ? (edGraph(m, x).ladders.find((y) => y.id === lid)?.gates[`${prev}>${next}`] ?? []).filter((g) => !!g.block || g.state.startsWith('draft')) : [];
  const bad = edLadderPath(x, lid, [...l.path.slice(0, at), env, ...l.path.slice(at)]); if (bad) return bad;
  for (const g of moving) {
    const b = g.block ?? blockFor(m, g.type);
    edDropGate(x, lid, `${prev}>${next}`, g.type, g.block);
    l.gates = { ...(l.gates ?? {}), [`${prev}>${env}`]: [...(l.gates?.[`${prev}>${env}`] ?? []), b] };
  }
  return null;
}

// The check kinds a gate block takes (policy.schema.json), drawn as the gate types a step shows. A kind the step cannot take
// says why in words: one of each kind per step, and the vulnerability check and the contract check are no gate block.
export const CHECK_KINDS = ['approval', 'readiness', 'impact', 'window', 'progressive', 'runtime', 'policy', 'external'];
export type CheckKind = { kind: string; type: string; label: string; why: string };
export function checkKinds(onStep: readonly Pick<Gate, 'type' | 'block' | 'state'>[]): CheckKind[] {
  const mapSet = (t: string) => onStep.some((g) => g.type === t && (!!g.block || g.state.startsWith('draft')));
  return [
    // R6-02 (RC03): a kind only the reader's draft adds is proposed, said so, never "already on this step"
    ...CHECK_KINDS.map((k) => { const t = DRAWN_AS[k] ?? k; const proposed = onStep.some((g) => g.type === t && g.state.startsWith('draft')) && !onStep.some((g) => g.type === t && !g.state.startsWith('draft')); return { kind: k, type: t, label: gateName(k), why: proposed ? 'Already in your draft: proposed, not published yet.' : mapSet(t) ? 'Already on this step: one of each kind per step.' : '' }; }),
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
    case 'readiness': { const n = typeof v?.minScore === 'number' ? v.minScore : th?.minScore; return n == null ? 'unknown' : `${n}${th?.maxScore != null && typeof v?.minScore !== 'number' ? ` to ${th.maxScore}` : ''}`; }
    case 'person': { const who = approversOf(g, v); return who.length ? who.map((w) => (isTeamKey(w) ? teamSaid(w) : w.replace(/^(role|user):/, '$1 '))).join(', ') : 'any person'; }
    case 'waves': { const n = typeof v?.waves === 'number' ? v.waves : th?.waves; return n == null ? 'unknown' : `${n} waves`; }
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
export const checkBlockName = (kind: string, to: string) => slugName(`${kind}-into-${to}`);

// A check's rule as the gate block it plans (policy.schema.json): one kind with its own values. ruleErr is what a rule
// needs before it can be planned; its values are judged by the plan's document check, never here.
const wavesOf = (r: EditRule) => (r.waves ?? '').split(/[\s,]+/).filter((x) => /^\d+$/.test(x)).map(Number);
export function ruleErr(r: EditRule): string {
  const w = wavesOf(r);
  return r.t === 'approval' && !(r.who ?? '').trim() ? 'Pick who approves.'
    : r.t === 'policy' && !(r.bundle ?? '').trim() ? 'Name the policy bundle.'
    : r.t === 'external' && !(r.prov ?? '').trim() ? 'Name the provider that signs the verdict.'
    : r.t === 'progressive' && !(w.length > 0 && w.length <= 20 && w.at(-1) === 100 && w.every((x, i) => x >= 1 && (!i || x > w[i - 1]))) ? 'Waves are rising percentages that end at 100, such as 10,50,100.' : '';
}
export function ruleValues(r: EditRule, tz = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'): Record<string, unknown> {
  const w = wavesOf(r);
  switch (r.t) {
    case 'approval': return { type: 'approval', approvers: (r.who ?? '').split(/[\s,]+/).filter(Boolean), count: r.n ?? 1 };
    case 'readiness': return { type: 'readiness', minScore: r.min ?? 70 };
    case 'impact': return { type: 'impact', unknown: 'hold' };
    case 'window': return { type: 'window', timezone: tz, ...(r.days?.length ? { days: r.days } : {}), ...(r.hours ? { hours: r.hours } : {}) };
    case 'policy': return { type: 'policy', bundle: r.bundle };
    case 'progressive': return { type: 'progressive', waves: w.length, ...(w.length > 1 ? { sizes: w.slice(0, -1).map((x) => `${x}%`) } : {}), ...(r.wait ? { wait: r.wait } : {}), ...(r.budget != null ? { budget: r.budget } : {}) };
    case 'external': return { type: 'external', provider: r.prov };
    default: return { type: r.t };
  }
}
export const NEW_RULE: Record<string, EditRule> = { approval: { t: 'approval', n: 1, who: '' }, readiness: { t: 'readiness', min: 70 }, window: { t: 'window', days: [], hours: '' }, policy: { t: 'policy', bundle: '' }, progressive: { t: 'progressive', waves: '10,50,100', wait: '', budget: null }, external: { t: 'external', prov: '' }, impact: { t: 'impact' }, runtime: { t: 'runtime' } };

// A check set on a step in the draft: its gate block's values go into the draft (planned with the platform map by the
// one Review and publish) and a new block is put on the step. name is the block a published check already is.
export function edCheck(m: NonNullable<PlatformMap>, x: EdDraft, lid: string, seg: string, r: EditRule, name?: string): EdErr | null {
  const bad = ruleErr(r); if (bad) return ['ParameterRequired', bad];
  const to = seg.split('>')[1];
  const block = name ?? checkBlockName(r.t, x.envs.find((e) => e.id === to)?.name ?? to);
  if (!name) {
    const l = x.ladders.find((y) => y.id === lid); if (!l) return ['NotFound', `No ladder ${lid} in the draft.`];
    const t = DRAWN_AS[r.t] ?? r.t;
    if ((edGraph(m, x).ladders.find((y) => y.id === lid)?.gates[seg] ?? []).some((g) => g.type === t && (!!g.block || g.state.startsWith('draft')))) return ['GateAlreadyOnStep', `${gateName(r.t)} is already on this step: one of each kind per step.`];
    l.gates = { ...(l.gates ?? {}), [seg]: [...(l.gates?.[seg] ?? []), block] };
  }
  x.pol = { ...(x.pol ?? {}), [block]: ruleValues(r) };
  return null;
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
  return { name: nm, workload, owner: own.includes(':') ? own.split(/:(.*)/s)[1] : own, deps: (plan?.ranges ?? []).map((x) => x.dependency), observed: [...new Set(deps.map((t) => envName(t.environment ?? '')).filter(Boolean))], clusters: [...new Set([k[0], plan?.cluster].filter((x): x is string => !!x))] };
}
