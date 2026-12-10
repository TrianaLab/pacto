// One plan-then-publish lifecycle for every block write (frontend-07). preview() plans the changes the page holds now
// and keeps each change beside its plan; publish() sends exactly the changes that were planned, each with its own intent
// digest, so an edit after the preview can never publish new declarations under an old digest. A preview that answers
// after a newer one started is dropped. After a publish the cache empties and the page reads again.
import { api, type BlockChangeBody, type BlockPlan, type BlockPublished } from '../../lib/api.ts';
import { forget } from './core.ts';
import { refusalOf, type Refusal } from './errors.ts';

// What a publish became, in the words every block dialog says: published, or a draft a person accepts.
export const publishedSaid = (p: BlockPublished) => (p.draft ? `Saved ${p.ref} as a draft: a person accepts it with their own signature.` : `Published ${p.ref}.`);

// error: what the plan call threw (an ApiError carries the refused draft and what uses the block)
export type Planned = { c: BlockChangeBody; plan: BlockPlan | null; refused: Refusal | null; error?: unknown };
// changes returns the page's changes now, or the refusal that keeps it from planning (a draft that does not parse).
// named: prefix each plan's refusals with its block even when there is one (a page whose blocks vary by goal).
export function createBlockFlow(changes: () => BlockChangeBody[] | Refusal, o: { named?: boolean } = {}) {
  let seq = 0;
  const s = $state({ plans: [] as Planned[], refused: null as Refusal | null, error: undefined as unknown, busy: false, published: [] as BlockPublished[] });
  const reset = () => { seq++; s.plans = []; s.refused = null; s.error = undefined; s.busy = false; s.published = []; };
  return {
    get plans() { return s.plans; },
    // the first change's plan, for a page that writes one block
    get plan() { return s.plans[0]?.plan ?? null; },
    get refused() { return s.refused; },
    // what the publish threw
    get error() { return s.error; },
    get busy() { return s.busy; },
    get published() { return s.published; },
    // every refusal: the call's own, then each plan's, named by its block when the page writes several
    get errs(): Refusal[] {
      const many = o.named || s.plans.length > 1;
      return [...(s.refused ? [s.refused] : []), ...s.plans.flatMap((p) => [...(p.refused ? [p.refused] : []), ...(p.plan?.refusals ?? [])].map((r) => ({ code: r.code, message: many ? `${p.c.kind} ${p.c.name}: ${r.message}` : r.message, ...(r.cli ? { cli: r.cli } : {}) })))];
    },
    get ready() { return s.plans.length > 0 && s.plans.every((p) => !!p.plan?.intentDigest && !p.refused && !p.plan.refusals?.length) && !s.refused && !s.busy && !s.published.length; },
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
      try {
        for (const p of ps) out.push(await api.blockPublish({ ...p.c, intentDigest: p.plan!.intentDigest! }));
        s.published = out;
        forget(); window.dispatchEvent(new Event('pacto:refresh'));
        return true;
      } catch (e) { s.refused = refusalOf(e); s.error = e; s.published = out; return false; } finally { s.busy = false; }
    },
  };
}
