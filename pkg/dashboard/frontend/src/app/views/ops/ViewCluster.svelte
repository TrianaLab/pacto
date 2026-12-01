<script lang="ts">
  // The mockup's viewCluster(): one cluster as the snapshot reports it (its ClusterSummary in the meta of
  // fleet-providers), its member join from get-fleet-clusters (or the hub), the sources that report it, the services
  // that run there (fleet-entities by cluster UID) and the Audit log section about those services. A cluster whose
  // sources are not all available makes a missing result unknown; a restricted view says so and shows nothing of it.
  import Crumb from '../../kit/Crumb.svelte';
  import St from '../../kit/St.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus, { type FocusNode } from '../../kit/Focus.svelte';
  import Sw from './Sw.svelte';
  import AudSection from './AudSection.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { fmt, plural } from '../../kit/kit.ts';
  import { clusterCode, ago } from './ops.ts';
  import type { readCluster } from '../../data/api/ops.ts';

  let { name, cl }: { name: string; cl: Awaited<ReturnType<typeof readCluster>> } = $props();
  const s = $derived(cl.summary);
  const CL = $derived(cl.src.clusters);
  const hub = $derived(CL?.hub.name === name);
  const join = $derived((CL?.clusters ?? []).find((c) => (c.name || c.uid) === name && c.state !== 'removed') ?? null);
  const srcs = $derived(s ? (cl.src.providers.meta.sources ?? []).filter((x) => x.cluster?.id === s.id) : []);
  const pending = $derived(join?.state === 'pending');
  const state = $derived(pending ? 'unknown' : s?.status === 'available' ? 'ok' : s?.status === 'unavailable' || !s ? 'unknown' : 'warn');
  const word = $derived(pending ? 'Pending approval' : !s ? 'Unknown' : s.status === 'available' ? 'Available' : s.status === 'unavailable' ? 'Unreachable' : s.status === 'stale' ? 'Stale' : 'Partial');
  const n = $derived(cl.svcs?.total ?? null);
  const link = $derived(s?.link);
  const live = $derived(link?.channel === 'live');
  const issuers = $derived((link?.issuers ?? []).some((i) => i.model !== 'shared-issuer') ? 'group mapping; issuers differ' : 'shared issuer');
  const srcTone = (st: string) => (st === 'available' ? 'ok' : st === 'unavailable' ? 'unknown' : 'warn');
  const left = $derived<FocusNode[]>([
    ...(link ? [{ label: 'member channel', sub: issuers, tone: live ? 'ok' : 'warn', edge: { label: live ? 'live' : 'no live channel', style: (live ? 'solid' : 'dot') as 'solid' | 'dot', tone: live ? 'none' : 'warn' } }] : []),
    ...srcs.map((x) => ({ label: x.id, sub: x.kind, tone: srcTone(x.status), ent: 'src:' + x.id, href: '#/sources/' + encodeURIComponent(x.id), edge: { label: 'reads', style: 'dash' as const } })),
  ]);
  const right = $derived<FocusNode[]>([
    { label: n == null ? 'services Unknown' : `${fmt(n)} services`, sub: n == null ? 'Pacto could not list them' : 'with a target or a workload here', tone: n == null || state === 'unknown' ? 'unknown' : 'ok', edge: { label: 'runs' } },
    ...(s ? [{ label: `${fmt(s.targets)} targets`, sub: s.asOf ? `read ${ago(s.asOf)}` : 'never read', tone: state === 'ok' ? 'ok' : 'unknown', edge: { label: 'places' } }] : []),
  ]);
  const answer = $derived(`${n == null ? 'Which services run here is unknown.' : plural(n, 'service') + ' run here.'}${state !== 'ok' && !pending ? ' A missing result from it means unknown.' : ''}`);
</script>

<Crumb parts={[['Data sources', '#/sources'], ['Clusters', '#/sources'], [name]]} />
{#if !s && !join && !hub}<div class="ph"><h1>{name}</h1></div><div class="empty"><b>No cluster {name}</b>The snapshot reports no cluster with this name. <a href="#/sources">Show Data sources</a></div>
{:else}
  <div class="ph"><h1>{name}</h1><St s={state} label={word} /><span class="asof">{hub ? 'hub' : 'member'}</span><span class="ph-actions"><button type="button" class="btn code-btn" data-code="1" aria-haspopup="dialog" onclick={() => openDialog({ kind: 'code', code: clusterCode(name, s, join) })}><span aria-hidden="true">{'{ }'}</span> Code</button></span></div>
  {#if s?.access}<div class="empty"><b>Your view shows nothing of {name}</b>Your role may not read this cluster, so what runs there is unknown to you.</div>
  {:else}
    <div data-live="cluster-lead"><Fig question="What does Pacto see in {name}?" {answer}><Focus spec={{ center: { label: name, sub: hub ? 'hub' : pending ? 'pending approval' : live ? 'member · live' : link ? 'member · no live channel' : 'member', tone: state, ent: 'cl:' + name }, lt: 'Reported by', rt: 'Hosts', left: left.length ? left : [{ label: 'no source', sub: 'nothing reports it yet', tone: 'unknown', edge: { label: 'reads', style: 'dash' } }], right }} /></Fig></div>
    <div class="folds"><details class="fold"><summary><b>Coverage by kind of evidence</b><span class="more">{srcs.length ? [...new Set(srcs.map((x) => x.kind))].join(', ') : 'no source reports it'}</span></summary><div class="fold-b"><div data-live="coverage">{#if srcs.length}<ul class="rows">{#each srcs as x (x.id)}<li><span class="t1"><a href={'#/sources/' + encodeURIComponent(x.id)}>{x.id}</a></span><span class="s">{x.kind} · <Sw status={srcTone(x.status)} word={x.status} /> · last successful sync {x.lastSuccessfulSync ? ago(x.lastSuccessfulSync) : 'never'}</span></li>{/each}</ul>{:else}<p class="more">No source reports {name} yet, so what runs there is unknown.</p>{/if}</div></div></details></div>
    {#if cl.names.length}<AudSection page={cl.aud} objs={cl.names} label={name} />
    {:else}<section class="sec aud-mini" aria-labelledby="audm-h"><h2 class="h4" id="audm-h">Audit log <span class="more">about {name}</span></h2><p class="more">{n == null ? `Pacto could not list the services in ${name}, so events about them are unknown.` : `No service runs in ${name}, so no event is about it yet.`}</p><p class="more"><a href="#/audit">Open in Audit log</a></p></section>{/if}
  {/if}
{/if}
