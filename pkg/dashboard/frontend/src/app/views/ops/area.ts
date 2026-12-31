// The ops area (#600, phase M9): Metrics with its run records, the Audit log, Data sources and the cluster pages, as the
// router picks viewMetrics, viewRuns, viewAudit, the Data sources pages and viewCluster. Each page's load reads
// what it shows before it renders.
import { readStats, readRuns, readCost, costBy, costWindow, windowOf, METRICS, auditQuery, readAuditPage, readAuditWide, readAudit, readSources, readEvidence, readClusterInstall, type Metric, type AuditPage, readAuditAbout, type AuditEvent, readTeams, fleetMapRead, scopeQuery } from '../../data/ax/reads.ts';
import ViewMetrics from './ViewMetrics.svelte';
import ViewRuns from './ViewRuns.svelte';
import ViewAudit from './ViewAudit.svelte';
import SrcHub from './SrcHub.svelte';
import ViewAddCluster from './ViewAddCluster.svelte';
import ViewSource from './ViewSource.svelte';
import ViewConnect from './ViewConnect.svelte';
import { pageParam } from '../../kit/kit.ts';
import { page, type Route } from '../../router.ts';


import type { AuditQuery } from '../../../lib/api.ts';

import { frame } from '../../data/frame.svelte.ts';
import { bucketLabels, SRC_DOC } from './ops.ts';
import { scope, showTeams } from '../../kit/scope.ts';



// A host without a run records repository answers no Metrics: the page says so instead of asking.
const statsOn = () => frame.caps?.stats !== false;

const at = (a: string, b?: (s: string | undefined) => boolean) => (r: Route) => r.seg[0] === a && (!b || b(r.seg[1]));

// nearestOf(): when no event matches, the newest one with the time window dropped, then also the person, so the empty
// state names the nearest ('Nearest: last prod change 3 d ago'); none when the filters name nothing to drop
async function nearestOf(q: AuditQuery): Promise<{ e: AuditEvent; what: string } | null> {
  const tries = [{ ...q, since: undefined, until: undefined }, { ...q, since: undefined, until: undefined, actor: undefined }].filter((t) => JSON.stringify(t) !== JSON.stringify(q));
  for (const t of tries) {
    const e = (await readAudit(t, undefined, 1).catch(() => null))?.events?.[0];
    if (e) return { e, what: `last ${e.environment ? e.environment + ' ' : ''}change` };
  }
  return null;
}

export async function withSubjects(w: AuditPage): Promise<AuditPage> {
  const evs = w.events ?? [];
  const want = new Set(evs.map((e) => e.subject).filter(Boolean));
  const objs = [...new Set(evs.filter((e) => e.subject).map((e) => e.object).filter((o): o is string => !!o))].slice(0, 50);
  if (!want.size || !objs.length) return w;
  const more = await readAuditWide({ object: objs }).catch(() => null);
  const subj = (more?.events ?? []).filter((e) => want.has(e.digest) && !evs.some((x) => x.digest === e.digest));
  return { ...w, events: [...evs, ...subj] };
}
export const pages = [
  page({
    match: at('metrics', (s) => s === 'runs'), view: ViewRuns, values: { metric: METRICS, verdict: METRICS },
    // R4-17 (RC52): a run the address names that this page of records does not hold is said, never an unopened drawer
    refuse: (pr, r) => { const id = r.query.get('run'); return id && pr.runs && !pr.runs.items?.some((x) => x.record.id === id) ? [['run', 'no run record with that id is on this page, so no record opens']] : []; },
    load: async (r) => {
      const p = r.query;
      const window = windowOf(p.get('window'));
      // a bare Run records page lists every change the verdict figure counts, with no filter chip
      const v = p.get('verdict') || p.get('metric') || 'changes';
      const metric = (METRICS.includes(v as Metric) ? v : 'changes') as Metric;
      // round 3 W05 (RC52): a metric the address names that Pacto does not know is said, never silently read as every change
      const unknown = metric === v ? '' : v;
      const wk = p.get('week');
      const week = wk != null && wk !== '' && Number.isInteger(+wk) ? +wk : undefined;
      if (!statsOn()) return { runs: null, metric, weekLabel: '', unknown };
      const [runs, stats] = await Promise.all([readRuns({ window, metric, week, page: pageParam('rrp', Infinity, p), service: p.get('svc') || undefined, services: p.get('svcs') || undefined, domain: p.get('dom') || undefined, cluster: p.get('clu') || undefined, environment: p.get('env') || undefined, environments: p.get('envs') || undefined, configuration: p.get('box') || undefined, group: p.get('group') || undefined }), week != null ? readStats(window) : null]);
      return { runs, metric, unknown, weekLabel: week != null && stats?.buckets?.[week] ? bucketLabels(stats.buckets)[week] : '' };
    },
  }),
  page({
    match: at('metrics'), view: ViewMetrics,
    load: async (r) => {
      const p = r.query;
      // the Cost lens reads fleet-cost over the address's window, grouped as its ?by= asks; an unread cost is unknown
      if (p.get('lens') === 'cost') {
        // the Showing filter narrows the spend to its teams
        const owners = showTeams();
        const [cost, teams] = await Promise.all([readCost(costBy(p.get('by'), scope.teams.length)[1], costWindow(p.get('window')), owners).catch(() => null), readTeams()]);
        // an unread team list offers no other team, never a crash (ShowChip filters it)
        return { stats: null, cost, teams: teams ?? [] };
      }
      // the Home figures in depth (maintainer feedback 12): the fleet map Home reads, in the scope Home reads it, grouped
      // three ways; a grouping that does not answer is unknown, never empty
      const sq = scopeQuery();
      const grp = (groupBy: string) => fleetMapRead({ groupBy, ...sq }).catch(() => null);
      const figsP = Promise.all([grp('team'), grp('environment'), grp('domain')]).then(([team, environment, domain]) => ({ map: domain ?? team ?? environment, by: { team: team?.groups ?? null, environment: environment?.groups ?? null, domain: domain?.groups ?? null } }));
      if (!statsOn()) return { stats: null, figs: await figsP };
      // every delivery figure counts the run records of this window and scope (round 3 W09: never an Audit log count beside them)
      // R11-02 (RC13): the delivery tiles read the answer's delivery, counted by the server function a page's Metrics
      // section's records read counts with (deliveryOver), over the environments the lead-time chart pools
      const [stats, teams] = await Promise.all([readStats(windowOf(p.get('window')), p.get('svc') || ''), readTeams()]);
      return { stats, teams: teams ?? [], figs: await figsP };
    },
  }),
  page({
    match: at('audit'), view: ViewAudit,
    // R4-17 (RC52): an event the address zooms to that the Audit log has not is said, never the whole log silently
    refuse: (pr, r) => (r.query.get('focus') && !pr.ev ? [['focus', 'no record with that id is in the Audit log, so the page shows the whole log']] : []),
    load: async (r) => {
      const p = r.query;
      const query = auditQuery(p);
      const chain = p.get('view') === 'chain';
      const focus = (p.get('focus') || '').replace(/^ev:/, '');
      const [{ page }, wide0, teams] = await Promise.all([readAuditPage(query, chain ? 1 : pageParam('ap', Infinity, p)), chain || focus ? readAuditWide(query) : null, readTeams()]);
      // round 3 W10 (RC33): a chain filtered by action or kind still draws each referrer's subject: the subjects of the
      // objects it names are read too, so the chain never hides every subject
      const wide = chain && wide0 && (query.action?.length || query.kind?.length) ? await withSubjects(wide0) : wide0;
      // a zoomed event outside the filtered view is looked up by its digest; the chain keeps the list's scope and filters
      // (R8-14: a focus narrows and never widens; events.test.ts holds every audit read to it)
      // RC33: focus is a record's exact id (recordHref): its digest, or the run id its decision records name
      const isIt = (e: { digest: string; run?: string }) => e.digest === focus || (!!e.run && e.run === focus);
      const ev = focus ? (wide?.events?.find(isIt) ?? (await readAudit({ match: focus })).events?.find(isIt) ?? null) : null;
      return { page, wide, ev, query, teams: teams ?? [], nearest: page.total ? null : await nearestOf(query) };
    },
  }),
  page({ match: at('sources', (s) => !s || s === 'touched' || s === 'clusters' || s === 'repositories'), view: SrcHub, load: async () => { const [src, evidence] = await Promise.all([readSources(), readEvidence()]); return { src: { ...src, evidence } }; } }),
  page({
    match: at('sources', (s) => s === 'add-cluster'), view: ViewAddCluster,
    load: async () => {
      // both installs: "Or declare it with Argo CD or Flux" shows each, as the hub generates it
      const inst = (from: 'argocd' | 'flux') => readClusterInstall(from).then((t) => ({ t, err: '' }), (e: Error) => ({ t: null, err: e.message }));
      const [src, argo, flux] = await Promise.all([readSources(), inst('argocd'), inst('flux')]);
      return { src, install: { argocd: argo.t, flux: flux.t }, installErr: argo.err || flux.err };
    },
  }),
  // R18-10 (RC52): a kind Pacto does not connect is said through the one notice, never a silent list of every kind
  page({ match: at('sources', (s) => s === 'connect'), view: ViewConnect, load: async () => ({ src: await readSources() }), values: { kind: Object.keys(SRC_DOC) } }),
  page({
    match: at('sources'), view: ViewSource,
    load: async (r) => {
      // a source page: the snapshot's sources and the Audit log section about it (an unreadable log is unknown, not empty)
      const id = r.seg.slice(1).join('/');
      const [src, aud] = await Promise.all([readSources(), readAuditAbout([id])]);
      return { src, id, aud };
    },
  }),
];
