// R17-12 (RC101): a signature Pacto plans nothing for (a member cluster's approval) is one more flow kit/ChangeFlow renders:
// the same Review and publish, the fresh sign-in, Who publishes and one Result, so no signature keeps a modal of its own.
// Its review is the record it signs, said in words; publish asks the fresh sign-in (data/freshSignIn.ts) and then writes
// through the one write path. intent names exactly what is signed (the member and the key checked), so a second press of
// the same review signs the same record.
import type { BlockChangeBody, BlockPlan, BlockPublished } from '../../../lib/api.ts';
import { refusalOf, type Refusal } from '../errors.ts';
import type { Planned } from '../blockFlow.svelte.ts';
import { send } from '../write.ts';

// op and args: the registered signature (data/flows/ops.ts, via changeflow) and what it sends; done: what the page reads
// again once it is written
export function createSignFlow(o: { kind: string; name: () => string; intent: () => string; record: () => string; op: 'fleetClusterApprove'; args: () => [string, string, string]; done?: () => void }) {
  const s = $state({ plans: [] as Planned[], refused: null as Refusal | null, busy: false, published: [] as BlockPublished[] });
  const reset = () => { s.plans = []; s.refused = null; s.busy = false; s.published = []; };
  return {
    get plans() { return s.plans; },
    get busy() { return s.busy; },
    get published() { return s.published; },
    get unconfirmed() { return [] as string[]; },
    get errs(): Refusal[] { return s.refused ? [s.refused] : []; },
    get ready() { return s.plans.length > 0 && !s.refused && !s.busy && !s.published.length; },
    get proposeTo() { return ''; },
    get proposed() { return ''; },
    get joined() { return ''; },
    reset,
    async preview() {
      reset();
      s.plans = [{ c: { kind: o.kind, name: o.name() } as unknown as BlockChangeBody, refused: null, plan: { intentDigest: o.intent(), declarations: o.record(), notes: [] } as unknown as BlockPlan }];
    },
    async publish(): Promise<boolean> {
      const intentDigest = s.plans[0]?.plan?.intentDigest;
      if (!intentDigest) return false;
      s.busy = true;
      // every signature asks for a fresh sign-in first (data/freshSignIn.ts): that sign-in signs it
      if (!(await import('../freshSignIn.ts').then((m) => m.freshSignIn([{ intentDigest }], 'this change'), () => false))) { s.busy = false; return false; }
      try { await send(o.op, ...o.args()); o.done?.(); s.published = [{ ref: o.name(), draft: false } as BlockPublished]; return true; }
      catch (e) { s.refused = refusalOf(e); return false; } finally { s.busy = false; }
    },
  };
}
