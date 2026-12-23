<script lang="ts">
  // metrics() (maintainer feedback 5, 2026-12-16): a page's quiet Metrics strip about its own object, the twin of its
  // Audit log section. Only the figures that matter for that object, read from the run records over the last 90 days:
  // a service counts the changes its gate checked and stopped and its promotions that failed or rolled back; a Stage
  // (one environment) counts its promotions that waited on a person, failed or rolled back. Each figure is one link to
  // the run records behind it, filtered to the object (the one drill-down pattern, kit/drill.ts). A figure Pacto could
  // not read says Unknown, never 0; with no run records repository the strip is not drawn at all, since it would only
  // say unknown four times.
  import { fmt } from './kit.ts';
  import { drill } from './drill.ts';
  import { latest } from './resource.svelte.ts';
  import { readObjFigure, type Metric } from '../data/api/ops.ts';
  import { frame } from '../data/frame.svelte.ts';
  // service: the service the records name; env: one environment (a Stage page passes both); services: a group's services
  // (a team, domain or cluster page counts its own, flow audit C11); label: the object's name
  // ponytail: a group page passes the services it read (its first page); the figures of a larger group read that page only
  let { service = '', env = '', services = null, label }: { service?: string; env?: string; services?: string[] | null; label: string } = $props();
  const svcs = $derived(services?.join(',') ?? '');
  // deployed: the verified promotions the lead time is measured on, so the figure is the deploy frequency and its records
  // name each lead time (unified audit round 1, U14: a Stage answers how often it deploys and how long a change takes)
  const SVC: [Metric, string][] = [['leadTime', 'deployed, each with its lead time'], ['changes', 'changes checked'], ['blocked', 'stopped at the gate'], ['failed', 'promotions failed'], ['rolledBack', 'rolled back']];
  const ENV: [Metric, string][] = [['leadTime', 'deployed, each with its lead time'], ['held', 'waited on a person'], ['failed', 'promotions failed'], ['rolledBack', 'rolled back']];
  const figs = $derived(env ? ENV : SVC);
  // a group with no services has no records of its own: no strip, rather than the whole fleet's figures
  const on = $derived(frame.caps?.stats !== false && (services == null || services.length > 0));
  const read = latest(() => (on ? Promise.all(figs.map(([metric]) => readObjFigure(metric, service, env, svcs).catch(() => null))) : null), () => `${service}\n${env}\n${svcs}`);
  const href = (metric: Metric) => drill(`#/metrics/runs?${new URLSearchParams({ metric, window: '90', show: 'all', ...(service ? { svc: service } : {}), ...(svcs ? { svcs } : {}), ...(env ? { env } : {}) })}`, { label });
  const hid = $derived('metm-' + `${service}-${env}-${label}`.replace(/[^A-Za-z0-9_-]+/g, '-'));
</script>

{#if on}<section class="sec met-mini" aria-labelledby={hid} aria-busy={read.value === undefined} data-metrics={service || env || label}>
  <h2 class="h4" id={hid}>Metrics <span class="more">last 90 days</span></h2>
  <ul class="met-strip">{#each figs as [metric, l], i (metric)}{@const n = read.value?.[i]}<li><a href={href(metric)} data-metric={metric}><b>{n == null ? (read.value === undefined ? '…' : 'Unknown') : fmt(n)}</b> <span>{l}</span></a></li>{/each}</ul>
</section>{/if}
