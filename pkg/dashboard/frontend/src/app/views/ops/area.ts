// The ops area (#600, phase M9): Metrics with its run records, the Audit log, Data sources and the cluster pages. load() reads what the
// address's page shows before it renders; OpsPage picks the page.
import OpsPage from './OpsPage.svelte';
import { pageParam } from '../../kit/kit.ts';
import type { Route } from '../../router.ts';
import { readStats, readRuns, readCost, costBy, costWindow, windowOf, METRICS, auditQuery, readAuditPage, readAuditWide, readAudit, readSources, readEvidence, readClusterInstall, type Metric } from '../../data/api/ops.ts';
import { readAuditAbout } from '../../data/api/audit.ts';
import { readTeams } from '../../data/api/fleet.ts';
import { frame } from '../../data/frame.svelte.ts';
import { bucketLabels } from './ops.ts';
import { scope, showTeams } from '../../kit/scope.ts';

export default OpsPage;

// A host without a run records repository answers no Metrics: the page says so instead of asking.
const statsOn = () => frame.caps?.stats !== false;

export async function load(r: Route): Promise<Record<string, unknown>> {
  const [seg0, seg1] = r.seg;
  const p = r.query;
  if (seg0 === 'metrics' && seg1 === 'runs') {
    const window = windowOf(p.get('window'));
    // a bare Run records page lists every change the verdict figure counts, with no filter chip
    const v = p.get('verdict') || p.get('metric') || 'changes';
    const metric = (METRICS.includes(v as Metric) ? v : 'changes') as Metric;
    const wk = p.get('week');
    const week = wk != null && wk !== '' && Number.isInteger(+wk) ? +wk : undefined;
    if (!statsOn()) return { runs: null, metric, weekLabel: '' };
    const [runs, stats] = await Promise.all([readRuns({ window, metric, week, page: pageParam('rrp', Infinity, p), service: p.get('svc') || undefined }), week != null ? readStats(window) : null]);
    return { runs, metric, weekLabel: week != null && stats?.buckets?.[week] ? bucketLabels(stats.buckets)[week] : '' };
  }
  if (seg0 === 'metrics') {
    // the Cost lens reads fleet-cost over the address's window, grouped as its ?by= asks; an unread cost is unknown
    if (p.get('lens') === 'cost') {
      // the Showing filter narrows the spend to its teams
      const owners = showTeams();
      const [cost, teams] = await Promise.all([readCost(costBy(p.get('by'), scope.teams.length)[1], costWindow(p.get('window')), owners).catch(() => null), readTeams()]);
      return { cost, teams };
    }
    if (!statsOn()) return { stats: null };
    const [stats, teams] = await Promise.all([readStats(windowOf(p.get('window'))), readTeams()]);
    return { stats, teams };
  }
  if (seg0 === 'audit') {
    const query = auditQuery(p);
    const chain = p.get('view') === 'chain';
    const focus = (p.get('focus') || '').replace(/^ev:/, '');
    const [{ page }, wide] = await Promise.all([readAuditPage(query, chain ? 1 : pageParam('ap', Infinity, p)), chain || focus ? readAuditWide(query) : null]);
    // a zoomed event outside the filtered view is looked up by its digest
    const ev = focus ? (wide?.events?.find((e) => e.digest === focus) ?? (await readAudit({ match: focus })).events?.find((e) => e.digest === focus) ?? null) : null;
    return { page, wide, ev };
  }
  if (seg0 === 'sources' && (!seg1 || seg1 === 'touched')) { const [src, evidence] = await Promise.all([readSources(), readEvidence()]); return { src: { ...src, evidence } }; }
  if (seg0 === 'sources' && seg1 === 'add-cluster') {
    // both installs: "Or declare it with Argo CD or Flux" shows each, as the hub generates it
    const inst = (from: 'argocd' | 'flux') => readClusterInstall(from).then((t) => ({ t, err: '' }), (e: Error) => ({ t: null, err: e.message }));
    const [src, argo, flux] = await Promise.all([readSources(), inst('argocd'), inst('flux')]);
    return { src, install: { argocd: argo.t, flux: flux.t }, installErr: argo.err || flux.err };
  }
  if (seg0 === 'sources' && seg1 === 'connect') return { src: await readSources() };
  if (seg0 === 'sources') {
    // a source page: the snapshot's sources and the Audit log section about it (an unreadable log is unknown, not empty)
    const id = r.seg.slice(1).join('/');
    const [src, aud] = await Promise.all([readSources(), readAuditAbout([id])]);
    return { src, id, aud };
  }
  return {};
}
