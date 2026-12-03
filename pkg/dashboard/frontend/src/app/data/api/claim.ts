// Take ownership of an external system (the mockup's actionSpec claim): the acting kit's claim:<identity> plans the
// claim through POST /api/fleet/declare (serviceKey external:<identity>, owner your first team) and confirming signs it as
// you, or saves a draft when this host cannot sign. Every other id passes on to whatever planned it before.
import { api, ApiError, type DeclareAnswer } from '../../../lib/api.ts';
import { actions } from '../../kit/acting.ts';
import type { ActionPlan } from '../../kit/prompts.ts';
import { scope } from '../../kit/scope.ts';
import { forget } from '../core.ts';

const plans = new Map<string, DeclareAnswer>();
const why = (e: unknown) => (e instanceof ApiError ? e.message : (e as Error)?.message || 'Pacto did not answer');
const refused = (r: NonNullable<DeclareAnswer['refusal']>) => `${r.message || 'Pacto refused the claim'}${r.code ? ` (${r.code})` : ''}`;

export async function claimPlan(id: string): Promise<ActionPlan | null> {
  const ext = id.replace(/^claim:/, '');
  if (ext === id) return null;
  const owner = scope.teams[0] || '';
  const title = `Claim ${ext}`;
  let a: DeclareAnswer;
  try { a = await api.fleetDeclare({ serviceKey: `external:${ext}`, ...(owner ? { owner } : {}) }); } catch (e) { return { title, plan: [why(e)], impact: '', why: '', signed: false, done: 'Not claimed' }; }
  if (a.refusal || !a.plan) return { title, plan: [a.refusal ? refused(a.refusal) : `Pacto has no claim plan for ${ext}.`], impact: '', why: '', signed: false, done: 'Not claimed' };
  plans.set(ext, a);
  const p = a.plan, sign = a.signing.mode === 'fresh-login';
  return {
    title, signed: sign, done: sign ? `Claimed ${ext} for ${p.owner || owner}` : `Saved a claim draft for ${ext}`,
    plan: [`Publish ${p.service} ${p.version}${p.bundleRepo ? ` to ${p.bundleRepo}` : ''}, owned by ${p.owner || owner || 'the team you name'}`, ...(p.notes ?? [])],
    impact: `Changes to ${ext} start reaching ${p.owner || owner || 'its owner'} for review. Claiming grants no right.`,
    why: `Any signed-in person may claim an unowned external system; it grants no right.${sign ? '' : ` This host cannot sign${a.signing.reason ? ` (${a.signing.reason})` : ''}, so confirming saves a draft its owner accepts.`}`,
    facts: a.command ? [['command', a.command]] : undefined,
  };
}

export async function claimConfirm(id: string): Promise<{ receipt?: string }> {
  const ext = id.replace(/^claim:/, '');
  const a = plans.get(ext);
  if (!a?.plan) throw new Error('plan the claim first');
  const sign = a.signing.mode === 'fresh-login';
  if (!sign && !a.write.available) throw new Error(`${a.write.reason || 'this host saves no draft'}${a.command ? `. Run ${a.command}` : ''}`);
  const owner = a.plan.owner || scope.teams[0] || '';
  const r = await api.fleetDeclareAccept({ serviceKey: `external:${ext}`, intentDigest: a.plan.intentDigest, mode: sign ? 'sign' : 'draft', ...(owner ? { owner } : {}) }).catch((e) => { throw new Error(why(e)); });
  if (r.refusal) throw new Error(refused(r.refusal));
  plans.delete(ext);
  forget();
  return { receipt: r.draft ? `Saved ${r.tag || 'a draft'}` : r.published ? `Published ${r.published}` : undefined };
}

// installClaim chains claim:<identity> in front of whatever plans the other actions.
export function installClaim() {
  const plan = actions.plan, confirm = actions.confirm;
  actions.plan = async (id) => (id.startsWith('claim:') ? claimPlan(id) : plan(id));
  actions.confirm = async (id) => (id.startsWith('claim:') ? claimConfirm(id) : confirm(id));
}
