// The changes area (#600, phase M6): #/changes (Check a change), #/services/<name>/changes and #/externals/<name>/changes.
// load reads everything the page shows before it renders; the page itself only draws.
import { page, type Route } from '../../router.ts';
import { pageParam } from '../../kit/kit.ts';
import { api } from '../../../lib/api.ts';
import { cached } from '../../data/core.ts';
import * as D from '../../data/api/changes.ts';
import { serviceCode } from '../../data/api/entity.ts';
import { chgHref } from './changes.ts';
import ViewCheckChange from './ViewCheckChange.svelte';
import ViewExtChanges from './ViewExtChanges.svelte';
import SvcChanges from './SvcChanges.svelte';

const PAGE = 50;

// The reference a revision was read from (oci://...); '' when the revision names none
async function refOf(key: string): Promise<string> {
  const d = await cached(`det:revision:${key}`, () => api.fleetEntityDetail('revision', key)).catch(() => null);
  const id = d && 'revision' in d ? (d.revision as { identity?: { requestedRef?: string; resolvedRef?: string } }).identity : undefined;
  return id?.requestedRef || id?.resolvedRef || '';
}

const pageOf = (r: Route) => pageParam('page', Infinity, r.query);


export const pages = [
  page({
    match: (r) => r.seg[0] === 'changes', view: ViewCheckChange,
    load: async (r) => {
      // the mockup's old ?svc= and ?external= links land on the service's or the external system's Changes
      const svc = r.query.get('svc'), ext = r.query.get('external');
      if (svc) location.replace(chgHref(svc));
      else if (ext) location.replace(`#/externals/${encodeURIComponent(ext)}/changes`);
      if (svc || ext) return { list: [] };
      const [list, pool] = await Promise.all([D.suggest(''), D.suggestPool().catch(() => [])]);
      return { list, pool };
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
      const ev = r.query.get('event') === 'unavailable';
      const revs = await D.revisionsOf(svc);
      const pair = ev ? null : D.pairOf(revs, svc, r.query.get('compare'));
      const [imp, landed, code] = await Promise.all([
        ev ? D.impactUnavailable(svc, offset) : pair ? D.impactPair(svc, pair[0], pair[1], offset) : Promise.resolve(null),
        D.landed(),
        serviceCode(svc.name, svc.key),
      ]);
      // the CLI line names the two revisions by the references Pacto read them from, never a placeholder
      const refs = pair ? await Promise.all(pair.map((x) => refOf(x.key))) : [];
      return { changes: { svc, revs, pair, ev, imp, landed, code, page, refs } };
    },
  }),
];
