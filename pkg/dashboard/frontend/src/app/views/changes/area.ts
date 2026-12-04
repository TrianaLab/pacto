// The changes area (#600, phase M6): #/changes (Check a change), #/services/<name>/changes and #/externals/<name>/changes.
// load reads everything the page shows before it renders; the page itself only draws.
import type { Route } from '../../router.ts';
import type { CodeSpec } from '../../ui.svelte.ts';
import { api } from '../../../lib/api.ts';
import { cached } from '../../data/core.ts';
import * as D from '../../data/api/changes.ts';
import { chgHref } from './changes.ts';
export { default } from './Page.svelte';

const PAGE = 50;

// The service's contract as the Code view shows it: the newest compared revision's pacto.yaml, byte for byte as the
// server holds it. A revision whose document does not read has no Code view.
async function codeOf(svc: D.Svc, rev: D.Rev | undefined): Promise<CodeSpec | null> {
  if (!rev) return null;
  try {
    const d = await cached(`chg:doc:${rev.key}`, () => api.fleetRevisionDocument(rev.key, 'pacto.yaml'));
    return { title: svc.name, ref: rev.key, cmd: `pacto fleet get service/${svc.name} -o yaml`, mcp: 'pacto_fleet_get', files: [{ name: 'pacto.yaml', kind: 'contract', text: d.document.content, nodiff: true }] };
  } catch {
    return null;
  }
}

// The reference a revision was read from (oci://...); '' when the revision names none
async function refOf(key: string): Promise<string> {
  const d = await cached(`det:revision:${key}`, () => api.fleetEntityDetail('revision', key)).catch(() => null);
  const id = d && 'revision' in d ? (d.revision as { identity?: { requestedRef?: string; resolvedRef?: string } }).identity : undefined;
  return id?.requestedRef || id?.resolvedRef || '';
}

export async function load(r: Route): Promise<Record<string, unknown>> {
  const page = Math.max(1, +(r.query.get('page') || 1));
  const offset = (page - 1) * PAGE;
  if (r.seg[0] === 'changes') {
    // the mockup's old ?svc= and ?external= links land on the service's or the external system's Changes
    const svc = r.query.get('svc'), ext = r.query.get('external');
    if (svc) location.replace(chgHref(svc));
    else if (ext) location.replace(`#/externals/${encodeURIComponent(ext)}/changes`);
    if (svc || ext) return { kind: 'pick', list: [] };
    const [list, pool] = await Promise.all([D.suggest(''), D.suggestPool().catch(() => [])]);
    return { kind: 'pick', list, pool };
  }
  const name = r.seg[1] ?? '';
  if (r.seg[0] === 'externals') {
    const ext = await D.resolve('external', name);
    if (!ext || ext === 'ambiguous') return { kind: 'ext', name, ext: null, imp: null, page };
    return { kind: 'ext', name, ext, imp: await D.impactExternal(ext, offset), page };
  }
  const svc = await D.resolve('service', name);
  if (!svc || svc === 'ambiguous') return { kind: 'pick', miss: name, several: svc === 'ambiguous', list: await D.suggest(name).catch(() => []), pool: await D.suggestPool().catch(() => []) };
  const ev = r.query.get('event') === 'unavailable';
  const revs = await D.revisionsOf(svc);
  const pair = ev ? null : D.pairOf(revs, svc, r.query.get('compare'));
  const [imp, landed, code] = await Promise.all([
    ev ? D.impactUnavailable(svc, offset) : pair ? D.impactPair(svc, pair[0], pair[1], offset) : Promise.resolve(null),
    D.landed(),
    codeOf(svc, pair?.[1] ?? revs[0]),
  ]);
  // the CLI line names the two revisions by the references Pacto read them from, never a placeholder
  const refs = pair ? await Promise.all(pair.map((x) => refOf(x.key))) : [];
  return { kind: 'svc', svc, revs, pair, ev, imp, landed, code, page, refs };
}
