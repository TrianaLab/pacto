// The changes area (#600, phase M6): #/changes (Check a change), #/services/<name>/changes and #/externals/<name>/changes.
// load reads everything the page shows before it renders; the page itself only draws.
import { serviceCode, readEntityDetail } from '../../data/ax/reads.ts';
import { page, type Route } from '../../router.ts';
import { pageParam, detailHref } from '../../kit/kit.ts';

import { cached, soft } from '../../data/core.ts';
import { readEnvironments, prodEnv } from '../../data/shell/entity.ts';
import * as D from '../../data/api/changes.ts';

import { chgHref } from './changes.ts';
import ViewExtChanges from './ViewExtChanges.svelte';
import SvcChanges from './SvcChanges.svelte';

const PAGE = 50;

// The reference a revision was read from (oci://...); '' when the revision names none
async function refOf(key: string): Promise<string> {
  const d = await cached(`det:revision:${key}`, () => readEntityDetail('revision', key)).catch(() => null);
  const id = d && 'revision' in d ? (d.revision as { identity?: { requestedRef?: string; resolvedRef?: string } }).identity : undefined;
  return id?.requestedRef || id?.resolvedRef || '';
}

const pageOf = (r: Route) => pageParam('page', Infinity, r.query);

// isProd: the server's production predicate over the environments answer's tiers (data/states.ts prodEnv); an answer that
// failed reads names only
async function prodOf(): Promise<(env: string) => boolean> {
  const env = await soft(readEnvironments({}));
  return (e) => prodEnv(e, env?.environmentTiers);
}

// ?proposal=<oci ref> or ?contract=1 with a pasted pacto.yaml (B7): who a contract no fleet source names yet would break,
// against what runs in production. The To side is the proposal, named by the version its contract declares; the CLI line
// names both references when there are two.
async function proposed(svc: D.Svc, revs: D.VerRow[] | null, to: { ref: string } | { yaml: string }, page: number, offset: number) {
  const from = D.fromOf(revs, await prodOf());
  const ask = (f: D.Rev) => ('ref' in to ? D.impactProposal(svc, f, to.ref, offset) : D.impactContract(svc, f, to.yaml, offset));
  const [imp, landed, code, ref] = await Promise.all([
    from ? ask(from).catch(() => null) : Promise.resolve(null),
    D.landed(),
    serviceCode(svc.name, svc.key),
    from ? refOf(from.key) : Promise.resolve(''),
  ]);
  const key = 'ref' in to ? to.ref : imp?.newRevision?.key || 'the pasted contract';
  const rto: D.Rev = { key, v: imp?.newRevision?.version || ('ref' in to ? 'the proposal' : 'the pasted contract'), tag: 'proposed' };
  return { svc, revs, pair: from ? ([from, rto] as [D.Rev, D.Rev]) : null, mode: '' as const, rev: '', imp, landed, code, page, refs: 'ref' in to ? [ref, to.ref] : [], proposal: key, pasted: !('ref' in to) };
}


export const pages = [
  page({
    match: (r) => r.seg[0] === 'changes', view: SvcChanges,
    load: async (r) => {
      // the old ?svc= and ?external= links land on the service's or the external system's Changes
      const svc = r.query.get('svc'), ext = r.query.get('external'), off = r.query.get('offering');
      if (svc) location.replace(chgHref(svc));
      else if (ext) location.replace(detailHref('ext', ext) + '/changes');
      if (svc || ext) return { pick: { list: [] } };
      // ?offering=<name>: what happens if every provider of a platform offering becomes unavailable or is removed
      if (off) {
        const o = await D.resolveOffering(off), page = pageOf(r);
        const mode: D.EventKind = D.eventOf(r.query) === 'removed' ? 'removed' : 'unavailable';
        const imp = o ? await D.impactEvent(o, mode, { offering: true }, (page - 1) * PAGE) : null;
        return o ? { changes: { svc: o, revs: [], pair: null, mode, offering: true, imp, landed: await D.landed(), code: null, page } } : { pick: { miss: off, list: await D.suggest('').catch(() => []) } };
      }
      const [list, pool] = await Promise.all([D.suggest(''), D.suggestPool().catch(() => [])]);
      return { pick: { list, pool } };
    },
  }),
  page({
    match: (r) => r.seg[0] === 'externals', view: ViewExtChanges,
    load: async (r) => {
      const name = r.seg[1] ?? '', page = pageOf(r);
      const ext = await D.resolve('external', name);
      if (!ext || ext === 'ambiguous') return { name, ext: null, imp: null, page };
      return { name, ext, imp: await D.impactExternal(ext, (page - 1) * PAGE), page };
    },
  }),
  page({
    match: () => true, view: SvcChanges,
    load: async (r) => {
      const name = r.seg[1] ?? '', page = pageOf(r), offset = (page - 1) * PAGE;
      const svc = await D.resolve('service', name);
      if (!svc || svc === 'ambiguous') return { pick: { miss: name, several: svc === 'ambiguous', list: await D.suggest(name).catch(() => []), pool: await D.suggestPool().catch(() => []) } };
      const mode = D.eventOf(r.query), rev = r.query.get('rev') ?? '', proposal = mode ? '' : r.query.get('proposal') ?? '';
      const revs = await D.versionList(svc.name), pasted = mode ? '' : D.pastedContract(svc.name);
      if (proposal) return { changes: await proposed(svc, revs, { ref: proposal }, page, offset) };
      if (pasted && r.query.get('contract') === '1') return { changes: await proposed(svc, revs, { yaml: pasted }, page, offset) };
      // a door that names its pair in the compare form's words (latest, running:production) is resolved by fleet-compare
      const asked = mode ? '' : r.query.get('compare') ?? '', [qa, qb] = asked.split('..');
      const served = qa && qb && !(revs?.some((x) => x.v === qa) && revs?.some((x) => x.v === qb)) ? await D.compareOf(svc.name, qa, qb).catch(() => null) : null;
      const sv = served ? { a: served.a.version || served.a.key, b: served.b.version || served.b.key } : null;
      // a pair the address names that Pacto cannot find is said, never swapped for another pair
      const miss = qa && qb && !D.askedPair(revs, asked, sv) ? { a: qa, b: qb } : null;
      // B7: the address's pair, else running in production → the next candidate
      const pair = mode || miss ? null : asked ? D.askedPair(revs, asked, sv) : D.defaultPair(revs, await prodOf());
      // a regression names the revision it is about; with none named yet the page asks for one
      const [imp, landed, code] = await Promise.all([
        mode === 'regressed' && !rev ? Promise.resolve(null) : mode ? D.impactEvent(svc, mode, { revision: rev }, offset) : pair ? D.impactPair(svc, pair[0], pair[1], offset) : Promise.resolve(null),
        D.landed(),
        serviceCode(svc.name, svc.key),
      ]);
      // the CLI line names the two revisions by the references Pacto read them from, never a placeholder
      const refs = pair ? await Promise.all(pair.map((x) => refOf(x.key))) : [];
      // what changed, the one compare component's answer for the same pair, opens under the consumers (#706 4.1)
      const cmp = pair ? await D.compareOf(svc.name, pair[0].v, pair[1].v).catch(() => null) : null;
      return { changes: { svc, revs, pair, mode, rev, imp, landed, code, page, refs, cmp, miss } };
    },
  }),
];
