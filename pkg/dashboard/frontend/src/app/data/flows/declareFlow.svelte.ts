// R6-12 (RC50): a declaration (accept an inferred offering, take ownership of an external system, declare a golden path a
// catalog holds, accept or supersede a service's draft) is one more flow kit/ChangeFlow.svelte renders: the same Review and
// publish drawer, fresh sign-in, Who publishes and one Result, projected from the planned declaration. It plans with
// POST /api/fleet/declare and writes through the one write path (data/write.ts fleetDeclareAccept) exactly the body it
// planned, so no declare door keeps a modal, a verb or a done state of its own (kit/Declare.svelte draws the fields only).
import { api, type BlockChangeBody, type BlockPlan, type BlockPublished } from '../../../lib/api.ts';
import { refusalOf, type Refusal } from '../errors.ts';
import { write } from '../write.ts';
import { may, draftTo, ownerOfKind } from './perm.ts';
import { is } from '../states.ts';
import type { Planned } from '../blockFlow.svelte.ts';

type Body = Parameters<typeof api.fleetDeclare>[0];
export type DraftRef = { tag: string; digest: string };
// the block kind a declaration publishes, by the page's word for it (ownerOfKind reads the owning team from it)
const KIND: Record<string, string> = { service: 'service', offering: 'offering', 'golden path': 'golden-path', 'external system': 'service' };

// withdrawDraft closes a declaration draft; the workload stays inferred. It answers Pacto's refusal, or null.
export async function withdrawDraft(serviceKey: string, intentDigest: string, fromDraft: DraftRef): Promise<Refusal | null> {
  const r = (await write('fleetDeclareAccept', { serviceKey, intentDigest, mode: 'withdraw', fromDraft })).result;
  return r.refusal ?? null; // R15-fields: the served DeclareRefusal (code and message required), handed through unchanged
}

// o.body: the declaration as the fields hold it now; o.owner: the team that owns what it declares, when the page knows it
// (an external system's chosen owner); o.supersedes: a draft the new draft replaces, withdrawn once it is saved
export function createDeclareFlow(o: { kind: string; name: string; body: () => Body; owner?: () => string; supersedes?: () => DraftRef | null }) {
  const kind = KIND[o.kind] ?? o.kind;
  let seq = 0;
  const s = $state({ plans: [] as Planned[], refused: null as Refusal | null, busy: false, published: [] as BlockPublished[], unconfirmed: [] as string[], note: '', why: '', off: '' });
  // the body the plan was made for: publish sends exactly it, never the fields as they read after the plan
  let planned: Body | null = null;
  let ticket = '', signs = false;
  // the one permission decision (data/flows/perm.ts decision) over the owner of what it declares: a person off the owning team saves
  // a draft for that team, and the review says so before Publish
  const proposeTo = () => { const w = ownerOfKind(kind, o.owner?.() ?? ''); return w ? draftTo(may({ owner: w, what: o.name, verb: 'declare' })) : ''; };
  const reset = () => { seq++; s.plans = []; s.refused = null; s.busy = false; s.published = []; s.unconfirmed = []; s.note = ''; s.off = ''; planned = null; };
  return {
    get plans() { return s.plans; },
    get plan() { return s.plans[0]?.plan ?? null; },
    get busy() { return s.busy; },
    get published() { return s.published; },
    get unconfirmed() { return s.unconfirmed; },
    get proposeTo() { return proposeTo(); },
    // the team that owns what it declares ('' when Pacto reads none: an inferred service nobody owns yet), and whether the
    // declaration claims such an object: kit/ChangeFlow then asks person.may to own it (R12-01: a person on a team claims what
    // nobody owns, an agent never does), never a publish asked of nobody
    get owner() { return ownerOfKind(kind, o.owner?.() ?? ''); },
    get given() { return o.owner?.() ?? ''; },
    get claims() { return !ownerOfKind(kind, o.owner?.() ?? ''); },
    // why no write of this plan can land on this host, a draft for the owning team included: the host cannot write, or
    // the publish would save a draft and the host saves none (the browser demo accepts an offering only signed)
    get off() { return s.off; },
    get proposed() { return s.published.length && s.published[0].draft ? proposeTo() : ''; },
    get joined() { return ''; },
    // what the write said beside its result (the superseded draft withdrawn, or kept with why)
    get note() { return s.note; },
    // Who publishes when the declaration saves a draft without going to a team: the host cannot sign for this person, or
    // the change supersedes a draft (a saved draft is immutable); '' leaves ChangeFlow's one rule to say it
    // the one verb: a declaration that saves a draft without going to a team says so on its button, never Publish
    get verb() { return s.plans[0]?.plan && !proposeTo() && (!signs || o.supersedes?.()) ? 'Save a draft of' : ''; },
    get whoSays() { return !s.plans[0]?.plan || proposeTo() ? '' : !signs ? `A person who may sign accepts it: this saves a draft, since ${s.why || 'this dashboard cannot sign for you'}.` : o.supersedes?.() ? `A person accepts it: this saves a new draft that supersedes ${o.supersedes()!.tag}.` : ''; },
    get errs(): Refusal[] { return [...(s.refused ? [s.refused] : []), ...s.plans.flatMap((p) => (p.refused ? [p.refused] : []))]; },
    get ready() { return s.plans.length > 0 && s.plans.every((p) => !!p.plan?.intentDigest && !p.refused) && !s.refused && !s.busy && !s.published.length; },
    reset,
    async preview() {
      reset();
      // a declaration that replaces a draft says so, so the server's after (a draft a person who may sign accepts) is the plan's
      const sup = o.supersedes?.(), my = seq, plain = o.body(), body = { ...plain, ...(sup ? { supersedes: sup } : {}) };
      s.busy = true;
      let p: Planned;
      try {
        const a = await api.fleetDeclare(body);
        const pl = a.plan;
        ticket = a.signTicket ?? ''; signs = is('signing.mode', a.signing?.mode, 'signs'); s.why = (a.signing?.reason ?? '').replace(/\.$/, '');
        // the host cannot write, or this person can neither sign nor leave a draft: Publish says why, never a dead button
        // R7-12 (RC02): a change that goes to another team as a draft, on a host that saves no draft, is decided here, before
        // the fresh sign-in, in the words the accept would refuse with: the pre-check and the accept never disagree
        const off = !a.write?.available ? a.write?.reason || 'This dashboard cannot write it.' : (!signs || proposeTo() || o.supersedes?.()) && a.noDraft ? (proposeTo() ? `Only team ${proposeTo()} accepts it here: ${a.noDraft}.` : a.noDraft) : '';
        s.off = off;
        const c = { kind, name: pl?.service || o.name, ...(pl?.version ? { version: pl.version } : {}) } as unknown as BlockChangeBody;
        p = a.refusal || !pl
          // R15-fields: an answer with no plan always carries its refusal (the route's planOrRefusal): shown as served
          ? { c, plan: null, refused: a.refusal! }
          : { c, refused: null, plan: { after: a.after, intentDigest: pl.intentDigest, declarations: pl.contract?.text ?? '', notes: [...(pl.unchanged ? [`${pl.service} is already declared at ${pl.unchanged}: nothing changes.`] : []), ...(pl.notes ?? [])].map((message) => ({ message })), ...(off ? { notPublishable: off } : {}) } as unknown as BlockPlan };
        planned = plain; // the accept takes the declaration as planned; supersedes is only the plan's question
      } catch (e) { p = { c: { kind, name: o.name } as unknown as BlockChangeBody, plan: null, refused: refusalOf(e), error: e }; }
      if (my !== seq) return;
      s.plans = [p]; s.busy = false;
    },
    async publish(): Promise<boolean> {
      const intentDigest = s.plans[0]?.plan?.intentDigest;
      if (!intentDigest || !planned) return false;
      const team = proposeTo(), mode = signs && !team && !o.supersedes?.() ? 'sign' : 'draft';
      s.busy = true;
      // every publish asks for a fresh sign-in first (data/freshSignIn.ts); a draft for the owning team is signed the same way
      if (!(await import('../freshSignIn.ts').then((m) => m.freshSignIn([{ intentDigest, signTicket: ticket }], 'this revision'), () => false))) { s.busy = false; return false; }
      try {
        const w = await write('fleetDeclareAccept', { ...planned, intentDigest, mode });
        const r = w.result;
        if (r.refusal) { s.refused = r.refusal; return false; } // the served refusal as it is (R15-fields)
        const ref = r.published ? `${r.published.split('@')[0]}:${r.tag ?? ''}${r.published.includes('@') ? '@' + r.published.split('@')[1] : ''}` : `${o.name}:${r.tag ?? ''}`;
        const sup = o.supersedes?.();
        if (r.draft && sup) { const x = await withdrawDraft(planned.serviceKey, intentDigest, sup).catch((e) => refusalOf(e)); s.note = x ? `${sup.tag} stays open: ${x.message || x.code}` : `It supersedes ${sup.tag}, now withdrawn.`; }
        s.unconfirmed = w.visible || r.draft ? [] : [ref];
        s.published = [{ ref, draft: !!r.draft } as BlockPublished];
        return true;
      } catch (e) { s.refused = refusalOf(e); return false; } finally { s.busy = false; }
    },
  };
}
