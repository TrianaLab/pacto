// The ordered publish of a block flow created with set (blockFlow.svelte.ts): every plan as one publish under one change
// set id, and a retry passes the set and the failed step back. Only the service builder publishes so, so it loads lazily.
import { api, type BlockChangeBody, type BlockPublished, type BlockPublishedSet } from '../../lib/api.ts';
import { forget } from './core.ts';
import { refusalOf, type Refusal } from './errors.ts';
import { untilServed, type FlowState, type Planned } from './blockFlow.svelte.ts';

// one ordered publish of every plan; a retry passes the set and the failed step back
export async function publishSet(s: FlowState, ps: Planned[], then?: (done: BlockPublishedSet) => BlockChangeBody[]): Promise<boolean> {
  const failed = s.steps?.steps?.findIndex((x) => x.status === 'failed') ?? -1;
  const published = (r: BlockPublishedSet) => (r.steps ?? []).filter((x) => x.status === 'published').map((x): BlockPublished => ({ ref: x.ref ?? '', draft: false }));
  try {
    const r = await api.blockPublishSet({ changes: ps.map((p) => ({ ...p.c, intentDigest: p.plan!.intentDigest! })), ...(s.steps ? { changeSet: s.steps.changeSet } : {}), ...(failed > 0 ? { resumeFrom: failed } : {}) });
    // done: what this publish answered, kept here: a reset while it waits (the page moves on) empties s.steps
    let done: BlockPublishedSet = r;
    s.steps = r; s.refused = null;
    const bad = r.steps?.find((x) => x.status === 'failed');
    if (bad) { s.refused = { code: bad.code || 'Unknown', message: `${bad.kind} ${bad.name}: ${bad.error ?? 'failed'}; Publish again resumes from it` }; return false; }
    // what waited for these blocks plans now and publishes right after, under the same change set
    const more = then?.(r) ?? [];
    if (more.length) {
      const plans = await Promise.all(more.map((c) => api.blockPlan(c).then((plan) => ({ c, plan, err: null as Refusal | null }), (e) => ({ c, plan: null, err: refusalOf(e) }))));
      const no = plans.find((x) => x.err || x.plan?.refusals?.length || !x.plan?.intentDigest);
      const r2 = no ? null : await api.blockPublishSet({ changes: plans.map((x) => ({ ...x.c, intentDigest: x.plan!.intentDigest! })), changeSet: r.changeSet });
      done = { changeSet: r.changeSet, steps: [...(r.steps ?? []), ...(r2?.steps ?? [])] }; s.steps = done;
      const bad2 = r2?.steps?.find((x) => x.status === 'failed');
      const why = no ? (no.err ?? no.plan?.refusals?.[0] ?? { code: 'Unknown', message: 'it did not plan' }) : bad2 ? { code: bad2.code || 'Unknown', message: bad2.error ?? 'failed' } : null;
      if (why) s.refused = { code: why.code, message: `${no?.c.kind ?? bad2?.kind} ${no?.c.name ?? bad2?.name}: ${why.message}; it was to run right after the blocks above, which published` };
    }
    // a change set is said published once the store serves each block it published, as a single publish is, so the
    // pages read after it (the service's Uses) show it at once (cold test 1, B2)
    // (each service it changed; a retire or another kind is said at once, as before)
    // a service the set published twice (a combined offering's blocks, then its golden path) reads back its last revision:
    // the earlier one is never the newest again
    const all = (done.steps ?? []).filter((x) => x.status === 'published' && x.kind === 'service' && x.name && x.ref);
    const svc = all.filter((x, i) => !all.slice(i + 1).some((y) => y.name === x.name));
    const served = await Promise.all(svc.map((x) => untilServed('service', x.name!, x.ref!)));
    s.unconfirmed = svc.filter((_, i) => !served[i]).map((x) => x.ref!);
    s.published = published(done);
    forget(); window.dispatchEvent(new Event('pacto:refresh'));
    return !s.refused;
  } catch (e) { s.refused = refusalOf(e); s.error = e; return false; } finally { s.busy = false; }
}
