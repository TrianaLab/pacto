// One plan-then-publish lifecycle for every block write (frontend-07). preview() plans the changes the page holds now
// and keeps each change beside its plan; publish() sends exactly the changes that were planned, each with its own intent
// digest, so an edit after the preview can never publish new declarations under an old digest. A preview that answers
// after a newer one started is dropped. After a publish the cache empties and the page reads again.
import { api, type BlockChangeBody, type BlockPlan, type BlockPublished, type BlockPublishedSet } from '../../lib/api.ts';
import { forget } from './core.ts';
import { refusalOf, type Refusal } from './errors.ts';
import { draftSaid } from '../kit/vocab.ts';

// Store consistency (#600 M16 phase 1): after a publish the store has to serve the new revision before any page says
// Published, and until it does every zone marks the object Changing. changing holds the kind:name keys in that window.
export const changing = $state({ keys: [] as string[] });
export const isChanging = (kind: string, name: string) => changing.keys.includes(`${kind}:${name}`);
const bare = (r: string) => r.replace(/^oci:\/\//, '');
// served reads the block list until it lists the published reference. A list that cannot be read, or that never lists a
// block of that name (a kind the index does not hold), cannot be waited on and counts as served.
// ponytail: polls 8 times 250 ms apart (2 s); a registry index slower than that shows Published before it serves it
export async function untilServed(kind: string, name: string, ref: string, read = api.blockList, wait = 250): Promise<boolean> {
  const key = `${kind}:${name}`;
  changing.keys = [...changing.keys, key];
  try {
    for (let i = 0; i < 8; i++) {
      const l = await Promise.resolve().then(() => read({ kind, q: name, pageSize: 50 })).catch(() => null);
      const mine = (l?.blocks ?? []).filter((b) => b.name === name);
      if (!l || !mine.length || mine.some((b) => bare(b.ref) === bare(ref))) return true;
      await new Promise((ok) => setTimeout(ok, wait));
    }
    return false;
  } finally { changing.keys = changing.keys.filter((k) => k !== key); }
}

// What a publish became, in the words every block dialog says: published, or a draft a person accepts.
export const publishedSaid = (p: BlockPublished) => (p.draft ? draftSaid(p.ref) : `Published ${p.ref}.`);

// error: what the plan call threw (an ApiError carries the refused draft and what uses the block)
export type Planned = { c: BlockChangeBody; plan: BlockPlan | null; refused: Refusal | null; error?: unknown };
// changes returns the page's changes now, or the refusal that keeps it from planning (a draft that does not parse).
// named: prefix each plan's refusals with its block even when there is one (a page whose blocks vary by goal).
// set: publish every plan as one ordered publish (POST /api/block/publish/set) under one change set id, so the Audit log
// names one action; a failed step keeps the set, and publish() again resumes from it.
// then: with set, the changes that wait for the set's blocks (a new service's edges): planned once the set published, against
// what it published, and published in the same change set right after, in the one Review and publish.
export function createBlockFlow(changes: () => BlockChangeBody[] | Refusal, o: { named?: boolean; set?: boolean; then?: (done: BlockPublishedSet) => BlockChangeBody[] } = {}) {
  let seq = 0;
  const s = $state({ plans: [] as Planned[], refused: null as Refusal | null, error: undefined as unknown, busy: false, published: [] as BlockPublished[], steps: null as BlockPublishedSet | null });
  const reset = () => { seq++; s.plans = []; s.refused = null; s.error = undefined; s.busy = false; s.published = []; s.steps = null; };
  return {
    get plans() { return s.plans; },
    // the first change's plan, for a page that writes one block
    get plan() { return s.plans[0]?.plan ?? null; },
    get refused() { return s.refused; },
    // what the publish threw
    get error() { return s.error; },
    get busy() { return s.busy; },
    get published() { return s.published; },
    // an ordered publish's answer: the change set and each step's outcome
    get steps() { return s.steps; },
    // every refusal: the call's own, then each plan's, named by its block when the page writes several
    get errs(): Refusal[] {
      const many = o.named || s.plans.length > 1;
      return [...(s.refused ? [s.refused] : []), ...s.plans.flatMap((p) => [...(p.refused ? [p.refused] : []), ...(p.plan?.refusals ?? [])].map((r) => ({ code: r.code, message: many ? `${p.c.kind} ${p.c.name}: ${r.message}` : r.message, ...(r.cli ? { cli: r.cli } : {}) })))];
    },
    get ready() { return s.plans.length > 0 && s.plans.every((p) => !!p.plan?.intentDigest && !p.refused && !p.plan.refusals?.length) && (!s.refused || !!s.steps) && !s.busy && !s.published.length; },
    reset,
    async preview() {
      reset();
      const my = seq;
      let cs: BlockChangeBody[] | Refusal;
      try { cs = changes(); } catch (e) { cs = refusalOf(e); }
      if (!Array.isArray(cs)) { s.refused = cs; return; }
      s.busy = true;
      const snap = cs.map((c) => structuredClone($state.snapshot(c)) as BlockChangeBody);
      const plans = await Promise.all(snap.map(async (c): Promise<Planned> => { try { return { c, plan: await api.blockPlan(c), refused: null }; } catch (e) { return { c, plan: null, refused: refusalOf(e), error: e }; } }));
      if (my !== seq) return; // a newer preview or a reset came after this one: its answer is the one the page shows
      s.plans = plans; s.busy = false;
    },
    async publish(): Promise<boolean> {
      const ps = s.plans;
      if (!ps.length || ps.some((p) => !p.plan?.intentDigest)) return false;
      s.busy = true; const out: BlockPublished[] = [];
      if (o.set) return publishSet(ps);
      try {
        for (const p of ps) out.push(await api.blockPublish({ ...p.c, intentDigest: p.plan!.intentDigest! }));
        // a draft changes nothing yet; a publish is said once the store serves it
        await Promise.all(out.map((r, i) => (r.draft || !ps[i].c.name ? true : untilServed(ps[i].c.kind, ps[i].c.name!, r.ref))));
        forget(); window.dispatchEvent(new Event('pacto:refresh'));
        s.published = out;
        return true;
      } catch (e) { s.refused = refusalOf(e); s.error = e; s.published = out; return false; } finally { s.busy = false; }
    },
  };
  // one ordered publish of every plan; a retry passes the set and the failed step back
  async function publishSet(ps: Planned[]): Promise<boolean> {
    const failed = s.steps?.steps?.findIndex((x) => x.status === 'failed') ?? -1;
    const published = (r: BlockPublishedSet) => (r.steps ?? []).filter((x) => x.status === 'published').map((x): BlockPublished => ({ ref: x.ref ?? '', draft: false }));
    try {
      const r = await api.blockPublishSet({ changes: ps.map((p) => ({ ...p.c, intentDigest: p.plan!.intentDigest! })), ...(s.steps ? { changeSet: s.steps.changeSet } : {}), ...(failed > 0 ? { resumeFrom: failed } : {}) });
      s.steps = r; s.refused = null;
      const bad = r.steps?.find((x) => x.status === 'failed');
      if (bad) { s.refused = { code: bad.code || 'Unknown', message: `${bad.kind} ${bad.name}: ${bad.error ?? 'failed'}; Publish again resumes from it` }; return false; }
      // what waited for these blocks plans now and publishes right after, under the same change set
      const more = o.then?.(r) ?? [];
      if (more.length) {
        const plans = await Promise.all(more.map((c) => api.blockPlan(c).then((plan) => ({ c, plan, err: null as Refusal | null }), (e) => ({ c, plan: null, err: refusalOf(e) }))));
        const no = plans.find((x) => x.err || x.plan?.refusals?.length || !x.plan?.intentDigest);
        const r2 = no ? null : await api.blockPublishSet({ changes: plans.map((x) => ({ ...x.c, intentDigest: x.plan!.intentDigest! })), changeSet: r.changeSet });
        s.steps = { changeSet: r.changeSet, steps: [...(r.steps ?? []), ...(r2?.steps ?? [])] };
        const bad2 = r2?.steps?.find((x) => x.status === 'failed');
        const why = no ? (no.err ?? no.plan?.refusals?.[0] ?? { code: 'Unknown', message: 'it did not plan' }) : bad2 ? { code: bad2.code || 'Unknown', message: bad2.error ?? 'failed' } : null;
        if (why) s.refused = { code: why.code, message: `${no?.c.kind ?? bad2?.kind} ${no?.c.name ?? bad2?.name}: ${why.message}; it was to run right after the blocks above, which published` };
      }
      // a change set is said published once the store serves each block it published, as a single publish is, so the
      // pages read after it (the service's Uses) show it at once (cold test 1, B2)
      // (each service it changed; a retire or another kind is said at once, as before)
      await Promise.all((s.steps.steps ?? []).filter((x) => x.status === 'published' && x.kind === 'service' && x.name && x.ref).map((x) => untilServed('service', x.name!, x.ref!)));
      s.published = published(s.steps);
      forget(); window.dispatchEvent(new Event('pacto:refresh'));
      return !s.refused;
    } catch (e) { s.refused = refusalOf(e); s.error = e; return false; } finally { s.busy = false; }
  }
}
