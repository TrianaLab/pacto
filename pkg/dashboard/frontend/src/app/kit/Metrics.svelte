<script lang="ts">
  // metrics() (maintainer feedback 5, 2026-12-16): a page's quiet Metrics section about its own object, the twin of its
  // Audit log section, in the same place on every page (Metrics.placement.test.ts). Its figures, their labels and the
  // run records each opens come from one selector (data/metrics.ts, R6-06 RC13): the object's own records over the
  // last 90 days, whoever's team it is, with the window and the object as chips, a known zero said as 0 and a figure Pacto
  // could not read said Unknown. Only the figures that fit the object: a data store counts its service's changes, never
  // gate or delivery figures; promotions are named the deploy frequency. With no run records repository the section is
  // not drawn at all.
  import { fmt } from './kit.ts';
  import Waiting from './Waiting.svelte';
  import { drill } from './drill.ts';
  import { latest } from './resource.svelte.ts';
  import { frame } from '../data/frame.svelte.ts';
  import { figuresOf, chipsOf, figureShown, type Obj } from '../data/metrics.ts';
  import { metricFact } from '../data/facts.registry.ts';
  // service: the service the records name; env: one environment (a Stage page passes both); services: a group's services
  // (a team, domain, cluster or offering page counts its own, flow audit C11); label: the object's name; kind: data for a
  // data store, whose figures are its service's changes
  // team, domain, cluster: a team's, a domain's or a cluster's page (its owner key, its name, its id): the figures are the
  // served metrics over that scope and the drill keeps it (R11-02, RC13), every service in it. Such a page passes no
  // services: the type refuses services beside a scope, so a group's figures are never read off the page of services it
  // listed (a cluster read of 50 under a figure of 3000). services is for a group with no scope of its own (an offering's
  // consumers)
  type Of = { team: string; domain?: never; cluster?: never; services?: never } | { domain: string; team?: never; cluster?: never; services?: never } | { cluster: string; team?: never; domain?: never; services?: never } | { team?: never; domain?: never; cluster?: never; services?: string[] | null };
  type Props = Of & { service?: string; env?: string; label: string; kind?: '' | 'data'; box?: string };
  let { service = '', env = '', services = null, team = '', domain = '', cluster = '', label, kind = '', box = '' }: Props = $props();
  const WEEKS = 90 / 7;
  // a group's figures are the served metrics over its team, domain or cluster scope; services only narrow its drill
  const obj = $derived<Obj>({ service, env, services, team, domain, cluster, kind, box, ...(team ? { scope: { scope: 'teams' as const, teams: team } } : {}) });
  // a group with no services has no records of its own: no section, rather than the whole fleet's figures
  const on = $derived(frame.caps?.stats !== false && (services == null || services.length > 0));
  const read = latest(() => (on ? figuresOf(obj) : null), () => `${service}\n${env}\n${team}\n${domain}\n${cluster}\n${kind}\n${box}`);
  // R11-02 (RC13): the environment chip is the set the server counted the delivery figures over (their chain end)
  const chips = $derived(chipsOf(obj, '90', label, read.value?.find((f) => f.envs.length)?.envs ?? []));
  const promoted = $derived(read.value?.find((f) => f.metric === 'promotions')?.n);
  const hid = $derived('metm-' + `${service}-${env}-${label}`.replace(/[^A-Za-z0-9_-]+/g, '-'));
</script>

{#if on}<section class="sec met-mini" aria-labelledby={hid} aria-busy={read.value === undefined} data-metrics={service || env || label}>
  <h2 class="h4" id={hid}>Metrics</h2>
  <p class="hchips" data-metrics-chips>{#each chips as c (c)}<span class="fchip">{c}</span>{/each}</p>
  {#if read.value === undefined}<Waiting say="Reading the run records" />{:else}
  <ul class="met-strip">{#each read.value ?? [] as f (f.metric)}<li><a href={drill(f.href, { label })} data-metric={f.metric}><b data-fact={metricFact(f.metric)} data-fact-of={metricFact(f.metric) ? `${service}|${env}|${services?.join(',') ?? ''}|${kind}` : undefined} data-fact-value={f.n ?? undefined}>{f.metric === 'leadTime' && f.n == null && promoted === 0 ? 'None' : figureShown(f.metric, f.n)}</b> <span>{f.metric === 'leadTime' && f.n == null && promoted === 0 ? 'lead time: no promotion' : f.label}{#if f.metric === 'promotions' && f.n != null} · about {fmt(Math.round((f.n / WEEKS) * 10) / 10)} a week{/if}</span></a></li>{/each}</ul>{/if}
</section>{/if}
