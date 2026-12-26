<script lang="ts">
  import FactFig from '../../kit/FactFig.svelte';
  import { human } from '../../kit/human.ts';
  import Fold from '../../kit/Fold.svelte';
  import { unread } from '../../kit/vocab.ts';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import PageHeader from '../../PageHeader.svelte';
  // viewCluster: what Pacto sees in one cluster, who reports it and what it hosts.
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus from '../../kit/Focus.svelte';
  import St from '../../kit/St.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import Metrics from '../../kit/Metrics.svelte';
  import MemberActs from '../ops/MemberActs.svelte';
  import Act from '../../kit/Act.svelte';
  import { objRef } from '../../kit/acting.ts';
  import { clusterRemoval } from '../ops/ops.ts';
  import { hrefFor } from '../../router.ts';
  import { envHref } from '../../kit/kit.ts';
  import EntCause from '../../kit/EntCause.svelte';
  import { plural, problemsSaid, fmt, asOfText, detailHref, STL } from '../../kit/kit.ts';
  import { fact, factSaid, factMore } from '../../data/facts.registry.ts';
  import { figAttrs } from '../../data/figures.ts';
import { sourceTone, liveChannel, clusterPending } from '../../data/facts.ts';
  import { evidenceOf, type ClusterModel } from '../../data/shell/entity.ts';
  import { clusterState } from '../../../lib/clusters.ts';
  let { m }: { m: ClusterModel } = $props();
  // the services observed running here: the served fact cluster.services (pkg/facts), its heading and Show more alike,
  // scoped by the cluster's id as every fact of a cluster is (R13-02: by its name it counted 0 above 12 listed)
  const F = $derived(fact('cluster.services', { object: m.uid }));
  const runs = $derived(`${factSaid(F)} ${F?.total === 1 ? 'runs' : 'run'} here.`);
  // R4-05 (RC06): the pill and the drawing's node read the one cluster state
  const cs = $derived(clusterState(m));
  const tone = $derived(cs.tone), word = $derived(cs.word);
  // the live channel and the approval wait, from the one map of a cluster's state (data/facts.ts)
  const live = $derived(liveChannel(m.status)), pending = $derived(clusterPending(m));
  // the hosted services' marks: the served facts services.error and services.warning of this cluster (pkg/facts), the rule
  // the map, a team and a domain count by; the mark opens the worst of them
  const FE = $derived(fact('services.error', { cluster: m.uid }));
  const FW = $derived(fact('services.warning', { cluster: m.uid }));
  const err = $derived(FE?.total ?? 0), warn = $derived(FW?.total ?? 0), worst = $derived(FE?.rows?.[0] ?? FW?.rows?.[0]);
  // Re-approve and Remove from the fleet: the one member lifecycle the Data sources zoom shows too (#600 M15l)
  const spec = $derived({
    center: { label: m.name, sub: m.role === 'hub' ? 'hub' : `member · ${word.toLowerCase()}`, tone, ent: 'cl:' + m.name },
    lt: 'Reported by', rt: 'Hosts',
    left: [{ label: m.role === 'hub' ? 'kubernetes reader' : 'member channel', sub: m.asOf ? `as of ${asOfText(m.asOf)}` : 'no snapshot yet', tone, edge: { label: live ? 'live' : 'no live channel', style: (live ? 'solid' : 'dot') as 'solid' | 'dot' } },
      ...(m.srcs ?? []).map((x) => ({ label: x.label, sub: x.kind, tone: sourceTone(x.status), ent: 'src:' + x.id, href: '#/sources/' + encodeURIComponent(x.id), edge: { label: 'reads', style: 'dash' as const } }))],
    // the hosted services' mark opens the worst of them
    right: [{ label: factSaid(F), sub: `✕ ${factSaid(FE)} ▲ ${factSaid(FW)}`, tone: err ? 'err' : warn ? 'warn' : 'ok', pk: worst ? 'checks:' + worst : undefined, href: '#cl-svcs', edge: { label: 'runs' } }],
  });
</script>

<Crumb parts={[['Data sources', '#/sources'], ['Clusters', '#/sources/clusters'], [m.name]]} />
<PageHeader title={m.name} asOf={m.meta.asOf || m.asOf} code={m.code} owner={PLATFORM} dels={m.join && !pending ? [clusterRemoval(m.name, m.environments ?? [], m.join.uid, m.join.repo)] : []} delOwner={PLATFORM} verdict={pending ? `${m.name} waits for a person to approve it.` : live ? problemsSaid(err, warn) : `Pacto has no live channel to ${m.name}, so what runs there may be out of date.`}>{#snippet status()}<St s={tone} label={word} />{/snippet}{#snippet sub()}{m.role}{/snippet}{#snippet actions()}<!-- R11-16 (RC02): a pending member is approved in one place, its join tracker (Add a cluster); this page links there, so it is never approvable from two -->{#if m.join && pending}<Act action={{ ref: objRef('cluster', m.name), verb: 'decide', what: `the join of ${m.name}` }} class="btn primary" data-cl-approve-at href={hrefFor('/sources/add-cluster', { cl: m.name })}>Approve {m.name} where it joins</Act>{:else if m.join}<MemberActs name={m.name} uid={m.join.uid} keyID={m.join.keyID} repo={m.join.repo} pending={false} canApprove={m.join.canApprove} envs={m.environments} remove={false} />{/if}{#if m.srcs?.length}<EntCause kind="source" keys={m.srcs.map((x) => x.id)} />{/if}{/snippet}</PageHeader>

<div data-live="cluster-lead"><Fig question="What does Pacto see in {m.name}?" answer={runs}><Focus {spec} />{#if m.environments.length}<p class="more cl-envs">Environments: {#each m.environments as e, i (e)}{#if i}, {/if}<a href={envHref(e)}>{e}</a>{/each}</p>{/if}</Fig></div>
<div class="folds"><Fold title="Coverage by kind of evidence">{#snippet summary()}{m.srcs == null ? 'unknown' : m.srcs.length ? evidenceOf(m.srcs.map((x) => x.kind)).join(', ') : 'no source reports it'}{/snippet}<div data-live="coverage">{#if m.srcs?.length}<ul class="rows">{#each m.srcs as x (x.id)}<li><span class="t1"><a href={'#/sources/' + encodeURIComponent(x.id)}>{x.label}</a></span><span class="s">{evidenceOf([x.kind])[0] ?? human(x.kind)} · <St s={sourceTone(x.status)} label={x.status} /> · last successful sync {x.lastSuccessfulSync ? asOfText(x.lastSuccessfulSync) : 'never'}</span></li>{/each}</ul>{:else}<p class="more">{m.srcs == null ? unread(`which sources report ${m.name}`) : `No source reports ${m.name} yet, so what runs there is unknown.`}</p>{/if}</div></Fold></div>
<!-- the services the count names, listed here (flow audit B8: "12 services run here" once listed none) -->
<section class="sec" id="cl-svcs" aria-labelledby="cl-svcs-h"><h2 class="h4" id="cl-svcs-h">Services that run here {#if F?.total}<span class="more" {...figAttrs('cluster.services', m.uid)} data-fig-value={F.total}><FactFig f={F} /></span>{/if}</h2>{#if m.services.length}<ul class="rows" data-cl-services={m.services.length}>{#each m.services as v (v.name)}<li><a class="t1" href={detailHref('svc', v.name)}>{v.name}</a><span class="r"><St s={v.state} label={STL[v.state] ?? 'Unknown'} /></span></li>{/each}</ul>{#if factMore(F, m.services.length)}<p class="more" {...figAttrs('cluster.services', m.uid)}>{plural(factMore(F, m.services.length), 'more service')} run here that this answer does not list.</p>{/if}{:else}<p class="more" {...figAttrs('cluster.services', m.uid)} data-fig-value={F?.total || undefined}>{F?.total ? `Pacto counts ${factSaid(F)} here but could not list them.` : `Nothing Pacto knows of runs in ${m.name}.`}</p>{/if}</section>
<!-- every place that knows of found workloads lists them with the one declare door (U10, RC09) -->
<section class="sec" id="cl-found" aria-labelledby="cl-found-h"><h2 class="h4" id="cl-found-h">Found running here, no contract </h2>{#if m.found == null}<p class="more">{unread(`what runs in ${m.name} that no contract describes`)}</p>{:else if m.found.length}<ul class="rows" data-cl-found={m.found.length}>{#each m.found as f (f.name + f.what)}<li><a class="t1" href={detailHref('svc', f.name)}>{f.name}</a><span class="s more">{f.what}</span><a class="r" href={detailHref('svc', f.name)} aria-label="Describe {f.name} in a contract">Describe it in a contract</a></li>{/each}</ul>{#if m.foundTotal > m.found.length}<p class="more">More workloads found here are not in this answer.</p>{/if}{:else}<p class="more">Pacto found nothing in {m.name} that no contract describes.</p>{/if}</section>
<Metrics cluster={m.name} services={m.services.map((x) => x.name)} label={m.name} /><AuditSection {...m.aud} ref="cluster/{m.name}" />
