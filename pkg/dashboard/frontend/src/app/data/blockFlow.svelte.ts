// One plan-then-publish lifecycle for every block write (frontend-07). preview() plans the changes the page holds now
// and keeps each change beside its plan; publish() sends exactly the changes that were planned, each with its own intent
// digest, so an edit after the preview can never publish new declarations under an old digest. A preview that answers
// after a newer one started is dropped. After a publish the cache empties and the page reads again.
import { holdCheck } from './checks.ts';
import { api, type BlockChangeBody, type BlockPlan, type BlockPublished, type BlockPublishedSet } from '../../lib/api.ts';
import { refusalOf, type Refusal } from './errors.ts';
import { draftSaid, publishedSaid as said } from '../kit/vocab.ts';
import { markMine } from './mine.ts';
import { write, waitingLike } from './write.ts';
import { plain } from './plain.ts';
import { ui, clearToast } from '../ui.svelte.ts';
import { may, draftTo, ownerOfKind } from './flows/perm.ts';
import { madeKind, flowOutcome, outcomeSaid, type FlowOutcome } from './changeFlow.ts';

// what a person published counts as theirs, so To decide lists its decisions first (r4 C1); a draft changes nothing yet
const mine = (l: BlockPublished[]) => markMine(l.filter((r) => !r.draft).map((r) => r.ref));

// Store consistency (#600 M16 phase 1): after a publish the store has to serve the new revision before any page says
// Published, and until it does every zone marks the object Changing. changing holds the kind:name keys in that window.
export const changing = $state({ keys: [] as string[] });
export const isChanging = (kind: string, name: string) => changing.keys.includes(`${kind}:${name}`);
const bare = (r: string) => r.replace(/^oci:\/\//, '');
// untilServed reads the store back until it serves the published reference (unified audit round 1, U03: success shows
// only after the change reads back from the store every view reads). A service reads back from its page's own answer, its
// newest published revision; an offering from the block list and the catalog's fleet page; any other kind from the block
// list, else (a kind the index holds nothing of) its pinned revision. A store that cannot be read has not shown it
// (R5-01). false: the store did not show the change in time, and the result says so (unconfirmed) instead of Published.
// ponytail: polls 8 times 250 ms apart (2 s); a store slower than that reads as not confirmed yet
// one artifact named two ways (repository:tag@digest and repository@digest) is the same reference: the digest decides
const digestOf = (ref: string) => ref.match(/sha256:[0-9a-f]+$/)?.[0] ?? '';
const sameRef = (a: string, b: string) => bare(a) === bare(b) || (!!digestOf(a) && digestOf(a) === digestOf(b));
const verOf = (ref: string) => bare(ref).match(/:([^:@/]+)(?:@|$)/)?.[1] ?? '';
const svcServed = async (name: string, ref: string) => {
  const d = await Promise.resolve().then(() => api.fleetEntityDetail('service', name)).catch(() => null);
  // R5-01 (RC03): a store that does not answer has not shown the change: never served
  if (!d) return false;
  // a reference that names no version and no digest (an exception record's repository) cannot be matched to a revision:
  // it cannot be waited on, so it counts as served, as an unreadable store does
  if (!verOf(ref) && !/sha256:[0-9a-f]+/.test(ref)) return true;
  const pub = 'service' in d ? d.service?.publishedRevision : undefined;
  return !!pub && (verOf(ref) ? pub.label?.endsWith(verOf(ref)) || pub.key?.includes(verOf(ref)) : !!ref.match(/sha256:[0-9a-f]+/) && !!pub.key?.includes(ref.match(/sha256:[0-9a-f]+/)![0]));
};
const fleetHas = (kind: 'offering', name: string) => Promise.resolve().then(() => api.fleetEntityDetail(kind, name)).then((d) => d?.entity?.kind === kind, () => false);
export async function untilServed(kind: string, name: string, ref: string, read = api.blockList, wait = 250): Promise<boolean> {
  const key = `${kind}:${name}`;
  changing.keys = [...changing.keys, key];
  try {
    for (let i = 0; i < 8; i++) {
      if (kind === 'service' && read === api.blockList) { if (await svcServed(name, ref)) return true; }
      else {
        const l = await Promise.resolve().then(() => read({ kind, q: name, pageSize: 50 })).catch(() => null);
        const mine = (l?.blocks ?? []).filter((b) => b.name === name);
        // R5-01 (RC03): served only once the list every view reads shows it; an unreadable list, or one that indexes nothing of
        // the kind, has not shown it (it said Published while no list showed pg-small). An offering is listed by the catalog
        // from the fleet, so it reads back once the fleet answers its page too.
        if (l && mine.some((b) => sameRef(b.ref, ref)) && (kind !== 'offering' || read !== api.blockList || (await fleetHas('offering', name)))) return true;
        // a kind the list indexes nothing of is read back by its pinned revision instead, never assumed served
        if (l && !mine.length && read === api.blockList && !l.blocks?.length && (await Promise.resolve().then(() => api.blockGet({ ref } as never)).then(() => true, () => false))) return true;
      }
      await new Promise((ok) => setTimeout(ok, wait));
    }
    return false;
  } finally { changing.keys = changing.keys.filter((k) => k !== key); }
}

// R7-08 (RC03): a publish's outcome, the only source of the word a live region, a heading or a toast says: published
// only when the store served every reference back and nothing went to a team or became a draft
export { flowOutcome, outcomeSaid, type FlowOutcome } from './changeFlow.ts';
// What a publish became, in the words every block dialog says: published, or a draft a person accepts.
export const publishedSaid = (p: BlockPublished) => (p.draft ? draftSaid(p.ref) : said(p.ref));

// R4-06: a golden path's start creates a service: its refusals talk about the service, never 'golden-path refund-api'
// it is a new service, so its owner is the service's team, never team platform's by the golden-path kind (proposeTo)
const kindSaid = madeKind; // one rule: a golden path started is the service it makes
// what a flow holds; blockSet.ts writes it for an ordered publish
// unconfirmed: the published references the store did not serve back in time (untilServed), which the result says
// later: the server's refusals of the values the then changes consume (laterChecks), before they can be planned
// Hold (R15-fields): a state the page is in before anything can be planned, never a refusal and never a code: reading,
// while Pacto still reads what the changes need, or moved, a draft another tab changed since this one kept it (Reload)
export type Hold = { hold: 'reading' | 'moved'; why: string };
export type FlowState = { plans: Planned[]; refused: Refusal | null; hold?: Hold | null; error: unknown; busy: boolean; published: BlockPublished[]; steps: BlockPublishedSet | null; joined?: string; unconfirmed?: string[]; later?: Refusal[] };
// laterChecks (R15-fields): a then change is planned only once the set published (a new service's claims and routes wait
// for its first revision), so before the publish the server judges what it can of them: each configuration a then change
// consumes, by its pinned reference, against that offering's closed parameters (POST /api/block/check: a required field
// left empty is its ParameterRequired, once and per environment). Its refusals are the flow's own, so the one Review stops
// on them before anything is published; a reference no catalog pins is judged by the plan after the publish, in words.
type Cfg = { name?: string; ref?: string; values?: Record<string, unknown> };
type EnvVals = { environment?: string; configuration?: string; values?: Record<string, unknown> };
export function laterChecks(cs: readonly BlockChangeBody[]): { change: BlockChangeBody; name: string; ref: string; values: Record<string, unknown>; environments?: Record<string, Record<string, unknown>> }[] {
  return cs.flatMap((change) => {
    const e = ((change as { edit?: Record<string, unknown> }).edit ?? {}) as { add_configuration_refs?: Cfg[]; set_environment_values?: EnvVals[] };
    return (e.add_configuration_refs ?? []).filter((x) => !!x.name && !!x.ref && x.ref.includes('@sha256:')).map((x) => {
      const envs = Object.fromEntries((e.set_environment_values ?? []).filter((v) => v.configuration === x.name && v.environment).map((v) => [v.environment!, { ...x.values, ...v.values }]));
      return { change, name: x.name!, ref: x.ref!, values: x.values ?? {}, ...(Object.keys(envs).length ? { environments: envs } : {}) };
    });
  });
}
// error: what the plan call threw (an ApiError carries the refused draft and what uses the block)
export type Planned = { c: BlockChangeBody; plan: BlockPlan | null; refused: Refusal | null; error?: unknown };
// changes returns the page's changes now, or the refusal that keeps it from planning (a draft that does not parse).
// named: prefix each plan's refusals with its block even when there is one (a page whose blocks vary by goal).
// set: publish every plan as one ordered publish (POST /api/block/publish/set) under one change set id, so the Audit log
// names one action; a failed step keeps the set, and publish() again resumes from it.
// then: with set, the changes that wait for the set's blocks (a new service's edges): planned once the set published, against
// what it published, and published in the same change set right after, in the one Review and publish.
// propose: the owning team when the person may not change it (kit/propose.ts): publish sends each planned change to that
// team as a draft they review instead, and proposed says which team (cold test 11 B5)
// owner: the team that owns what the flow changes, when the changes do not say it (a published service's owner). R4-04
// (RC02): with no propose of its own, a flow proposes whenever the one decision (session decide) says draft for the owner
// of any change it holds: a platform object (owner team platform by its kind) or the owner given, so no flow can say
// 'Who publishes: You' to a person whose change goes to another team as a draft
// laterRefusals: the server's answer to each of laterChecks, as the flow's refusals, named by the change and configuration
async function laterRefusals(cs: readonly BlockChangeBody[]): Promise<Refusal[]> {
  const each = await Promise.all(laterChecks(cs).map(async (x) => {
    let rs: { code: string; message: string; path?: string }[];
    try { rs = (await api.blockCheck({ ref: x.ref, values: x.values, ...(x.environments ? { environments: x.environments } : {}) })).refusals ?? []; } catch (e) { rs = [refusalOf(e)]; }
    return rs.map((r): Refusal => ({ code: r.code, message: `${kindSaid(x.change)} ${x.change.name}: ${x.name}: ${r.message}`, ...(r.path ? { path: `${x.name}.${r.path}` } : {}), configuration: x.name, of: x.change.name ?? '' }));
  }));
  return each.flat();
}
export function createBlockFlow(changes: () => BlockChangeBody[] | Refusal | Hold, o: { named?: boolean; set?: boolean; then?: (done: BlockPublishedSet) => BlockChangeBody[] | Promise<BlockChangeBody[]>; propose?: () => string; owner?: () => string } = {}) {
  let seq = 0, soon: ReturnType<typeof setTimeout> | undefined, endSoon = () => {};
  const s: FlowState = $state({ plans: [] as Planned[], refused: null as Refusal | null, hold: null as Hold | null, error: undefined as unknown, busy: false, published: [] as BlockPublished[], steps: null as BlockPublishedSet | null, unconfirmed: [] as string[], later: [] as Refusal[] });
  // the team the changes go to as a draft: the flow's own rule, else the one decision over the owner of every change it
  // planned (cs: the changes a preview is about to plan, before any plan exists)
  // a service a golden path starts is the person's own service, never a golden path team platform owns (madeKind); the
  // owner a change names comes first, as the server's draftOwner reads it
  const ownersOf = (cs: readonly BlockChangeBody[] = s.plans.map((p) => p.c)): string[] => [o.owner?.() ?? '', ...cs.map((c) => ownerOfKind(madeKind(c), (c as { owner?: string }).owner))].filter(Boolean);
  const proposeTo = (cs?: readonly BlockChangeBody[]): string => {
    if (o.propose) return o.propose();
    for (const w of ownersOf(cs)) { const to = draftTo(may({ owner: w, verb: 'publish' })); if (to) return to; }
    return '';
  };
  const reset = () => { seq++; s.plans = []; s.refused = null; s.hold = null; s.error = undefined; s.busy = false; s.published = []; s.steps = null; s.unconfirmed = []; s.later = []; };
  return {
    get plans() { return s.plans; },
    // the first change's plan, for a page that writes one block
    get plan() { return s.plans[0]?.plan ?? null; },
    get refused() { return s.refused; },
    // what the page waits for before it plans (Hold), null when nothing holds it
    get hold() { return s.hold ?? null; },
    // what the publish threw
    get error() { return s.error; },
    get busy() { return s.busy; },
    get published() { return s.published; },
    // the published references the store did not read back in time: the result says so, never Published
    get unconfirmed() { return s.unconfirmed ?? []; },
    // an ordered publish's answer: the change set and each step's outcome
    get steps() { return s.steps; },
    // the team the change goes to as a proposal ('' when the person publishes it), and once sent, that it went there
    get proposeTo() { return proposeTo(); },
    // the team that owns what it publishes, the first the flow or its planned changes name ('' when Pacto reads none): the
    // one person.may question Publish asks (kit/ChangeFlow.svelte)
    get owner() { return ownersOf()[0] ?? ''; },
    // given: the owner the flow was made with (o.owner), the one a Review and publish asks its Publish of when its host names none
    get given() { return o.owner?.() ?? ''; },
    // the team a publish sent the change to as a proposal ('' before, or when it published)
    get proposed() { return s.published.length ? proposeTo() : ''; },
    // R7-08 (RC03): what the publish became, read from its outcome (a draft, a proposal to a team, a reference the store
    // did not serve back), never from having answered: every live region, heading and done state reads it
    get outcome(): FlowOutcome { return flowOutcome(s.published, proposeTo(), s.unconfirmed ?? []); },
    get outcomeSaid() { return outcomeSaid(flowOutcome(s.published, proposeTo(), s.unconfirmed ?? []), proposeTo()); },
    // the person's open draft the proposal joined ('' for a new draft): one draft per person and object (cold test 12 B4)
    get joined() { return s.joined ?? ''; },
    // every refusal: the call's own, then each plan's, then the later changes' (laterRefusals), named by its block when the
    // page writes several; each carries the change it refuses (of) and its configuration, so a page finds the block from
    // the refusal itself, never from a second list rebuilt in the same order
    get errs(): Refusal[] {
      const many = o.named || s.plans.length > 1;
      return [...(s.refused ? [s.refused] : []), ...s.plans.flatMap((p) => [...(p.refused ? [p.refused] : []), ...(p.plan?.refusals ?? [])].map((r) => ({ code: r.code, message: many ? `${kindSaid(p.c)} ${p.c.name}: ${r.message}` : r.message, ...(r.cli ? { cli: r.cli } : {}), ...(r.path ? { path: r.path } : {}), ...(r.configuration ? { configuration: r.configuration } : {}), of: p.c.name ?? '' }))), ...(s.later ?? [])];
    },
    get ready() { return s.plans.length > 0 && s.plans.every((p) => !!p.plan?.intentDigest && !p.refused && !p.plan.refusals?.length) && !s.later?.length && (!s.refused || !!s.steps) && !s.busy && !s.published.length; },
    reset,
    // previewSoon: the plan of the changes as they are typed, ms after the last key; the wait counts as a check on its way
    // (data/checks.ts), so nothing reads the form as settled before its answer lands
    previewSoon(ms: number) { reset(); clearTimeout(soon); endSoon(); const end = (endSoon = holdCheck()); soon = setTimeout(() => void this.preview().finally(end), ms); },
    async preview() {
      const end = holdCheck(); try {
      reset();
      const my = seq;
      let cs: BlockChangeBody[] | Refusal | Hold;
      try { cs = changes(); } catch (e) { cs = refusalOf(e); }
      if (!Array.isArray(cs)) { if ('hold' in cs) s.hold = cs; else s.refused = cs; return; }
      s.busy = true;
      // R9-06 (RC75): the changes planned are plain data (data/plain.ts), never the page's reactive state
      const snap = cs.map((c) => plain($state.snapshot(c)) as BlockChangeBody);
      // a proposal plans as its ask stores it, on top of the person's open draft (cold test 14 B1, kit/propose.ts planAs)
      const proposing = !!proposeTo(snap), { planAs } = proposing ? await import('../kit/propose.ts') : { planAs: null };
      const plans = await Promise.all(snap.map(async (c): Promise<Planned> => { try { return { c, plan: await (planAs ? planAs(c, true) : api.blockPlan(c)), refused: null }; } catch (e) { return { c, plan: null, refused: refusalOf(e), error: e }; } }));
      // the then changes, judged by the server as far as they can be before the set publishes (laterChecks): nothing is
      // published yet, so the set's answer is empty
      let later: Refusal[] = [];
      if (o.then) { try { later = await laterRefusals(await o.then({ changeSet: '', steps: [] })); } catch (e) { later = [refusalOf(e)]; } }
      if (my !== seq) return; // a newer preview or a reset came after this one: its answer is the one the page shows
      s.plans = plans; s.later = later; s.busy = false;
      // R14-08 (RC46): one action is one request. A proposal of exactly these changes already waits (sent before a reload,
      // which laid its values over the page again): the flow reads as sent to that team, never as a change to send again
      if (proposing && snap.every((c) => waitingLike('blockDraftAsk', [c]))) s.published = snap.map((c) => ({ ref: c.name ?? c.kind, draft: true }) as BlockPublished);
      } finally { end(); }
    },
    // signedIn: the person signed in again for this action already (the step a deletion publishes right after it)
    async publish(signedIn = false): Promise<boolean> {
      const ps = s.plans;
      if (!ps.length || ps.some((p) => !p.plan?.intentDigest)) return false;
      s.busy = true; const out: BlockPublished[] = [];
      // every publish asks for a fresh sign-in first (data/freshSignIn.ts); without it nothing is sent
      if (!signedIn && !(await import('./freshSignIn.ts').then((m) => m.freshSignIn(ps.map((p) => p.plan), ps.every((p) => p.c.action === 'delete' || p.c.action === 'retire') ? 'this removal' : 'this revision'), () => false))) return (s.busy = false);
      // who is off the owning team sends it to them as a draft (kit/propose.ts), read once the sign-in says who they are
      if (proposeTo()) {
        try { s.joined = await (await import('../kit/propose.ts')).propose(ps.map((p) => p.c)); s.published = ps.map((p) => ({ ref: p.c.name ?? p.c.kind, draft: true }) as BlockPublished); return true; }
        catch (e) { s.refused = refusalOf(e); s.error = e; return false; } finally { s.busy = false; }
      }
      // the ordered publish loads with the one page that uses it (the service builder), never on first load
      if (o.set) return import('./blockSet.ts').then((m) => m.publishSet(s, ps, o.then), (e) => { s.refused = refusalOf(e); s.error = e; s.busy = false; return false; }).then((ok) => { if (ok) { mine(s.published); if (ui.tx.act) clearToast(); } return ok; });
      try {
        // every write goes through the one write path (data/write.ts): it reads the change back from the store every view
        // reads and registers what waits, so a publish is said only once it shows
        const served: boolean[] = [];
        for (const p of ps) { const w = await write('blockPublish', { ...p.c, intentDigest: p.plan!.intentDigest! }); out.push(w.result); served.push(w.visible); }
        s.unconfirmed = out.filter((_, i) => !served[i]).map((r) => r.ref);
        s.published = out; mine(out);
        // an edit's toast and its Undo (Undo connect) close once the change is published (cold test 11 m3)
        if (ui.tx.act) clearToast();
        return true;
      } catch (e) { s.refused = refusalOf(e); s.error = e; s.published = out; return false; } finally { s.busy = false; }
    },
  };
}
