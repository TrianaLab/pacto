<script lang="ts">
  import { readObjFigure, readObjLeadTime, type Metric } from '../data/ax/reads.ts';
  // metrics() (maintainer feedback 5, 2026-12-16): a page's quiet Metrics strip about its own object, the twin of its
  // Audit log section, in the same place on every page. Only the figures that fit the object, read from the run records
  // over the last 90 days with the definitions the Metrics page uses (round 3 W09, RC13: one name and one set per
  // figure): promotions (the promote operations, with how often a week), the typical lead time (one service, or one
  // service in one environment), and for a service its changes checked and stopped; a Stage its promotions that waited
  // on a person; every object its change failures (failed promotions and rollbacks, the change failure rate's records).
  // A data store counts the changes of the service that owns it, never deploy figures. Each figure is one link to exactly
  // the run records behind it (kit/drill.ts). A figure Pacto could not read says Unknown, never 0; with no run records
  // repository the strip is not drawn at all.
  import { fmt } from './kit.ts';
  import { drill } from './drill.ts';
  import { latest } from './resource.svelte.ts';
  import { frame } from '../data/frame.svelte.ts';
  import { metricLabel, metricSaid } from '../data/metrics.ts';
  // service: the service the records name; env: one environment (a Stage page passes both); services: a group's services
  // (a team, domain, cluster or offering page counts its own, flow audit C11); label: the object's name; kind: data for a
  // data store, whose figures are its service's changes
  // ponytail: a group page passes the services it read (its first page); the figures of a larger group read that page only
  let { service = '', env = '', services = null, label, kind = '' }: { service?: string; env?: string; services?: string[] | null; label: string; kind?: '' | 'data' } = $props();
  const svcs = $derived(services?.join(',') ?? '');
  const WEEKS = 90 / 7;
  // the figures that fit each object kind, named through the metric registry (data/metrics.ts: one name per metric)
  const L = (ms: Metric[]): [Metric, string][] => ms.map((m) => [m, metricLabel(m!, true)]);
  const SVC = L(['promotions', 'leadTime', 'changes', 'blocked', 'changeFailures']);
  const ENV = L(['promotions', 'leadTime', 'held', 'changeFailures']);
  const DATA = L(['changes', 'blocked']);
  // a group has no one lead time: its promotions and change failures only
  const GROUP = L(['promotions', 'changes', 'changeFailures']);
  const figs = $derived(kind === 'data' ? DATA : env ? ENV : service ? SVC : GROUP);
  // a group with no services has no records of its own: no strip, rather than the whole fleet's figures
  const on = $derived(frame.caps?.stats !== false && (services == null || services.length > 0));
  const one = (metric: Metric) => Promise.resolve().then(() => (metric === 'leadTime' ? readObjLeadTime(service, env) : readObjFigure(metric, service, env, svcs))).catch(() => null);
  const read = latest(() => (on ? Promise.all(figs.map(([metric]) => one(metric))) : null), () => `${service}\n${env}\n${svcs}\n${kind}`);
  // hours as the Metrics page rounds them: one decimal under 10
  const hours = (s: number) => { const h = s / 3600; return h < 10 ? Math.round(h * 10) / 10 : Math.round(h); };
  const shown = (metric: Metric, n: number) => (metric === 'leadTime' ? `${hours(n)} h` : fmt(n));
  const href = (metric: Metric) => drill(`#/metrics/runs?${new URLSearchParams({ metric, window: '90', show: 'all', ...(service ? { svc: service } : {}), ...(svcs ? { svcs } : {}), ...(env ? { env } : {}) })}`, { label });
  const hid = $derived('metm-' + `${service}-${env}-${label}`.replace(/[^A-Za-z0-9_-]+/g, '-'));
</script>

{#if on}<section class="sec met-mini" aria-labelledby={hid} aria-busy={read.value === undefined} data-metrics={service || env || label}>
  <h2 class="h4" id={hid}>Metrics <span class="more">last 90 days</span></h2>
  <ul class="met-strip">{#each figs as [metric, l], i (metric)}{@const n = read.value?.[i]}<li><a href={href(metric)} data-metric={metric}><b>{n == null ? (read.value === undefined ? '…' : 'Unknown') : shown(metric, n)}</b> <span>{n == null ? l : metricSaid(metric!, n, true)}{#if metric === 'promotions' && n != null} · about {fmt(Math.round((n / WEEKS) * 10) / 10)} a week{/if}</span></a></li>{/each}</ul>
</section>{/if}
