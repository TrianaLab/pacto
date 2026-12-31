<script lang="ts">
  import { clusterJoinHref } from '../../kit/doors.ts';
  import { drillKey } from '../../data/shell/home.ts';
  import { rowText, svcKeyOfRow } from '../../data/factRows.ts';
  import { toneWord } from '../../data/states.ts';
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
  // home: approve-joined-member (a joined member's re-approval and removal are offered on its cluster page)
  import MemberActs from '../ops/MemberActs.svelte';
  import { doorOf, PLATFORM_PARTS } from '../../kit/vocab.ts';
  import Act from '../../kit/Act.svelte';
  import { objRef } from '../../kit/acting.ts';
  import { clusterRemoval } from '../ops/ops.ts';
  import { hrefFor } from '../../router.ts';
  import { envHref } from '../../kit/kit.ts';
  import EntCause from '../../kit/EntCause.svelte';
  import { plural, problemsSaid, fmt, asOfText, detailHref } from '../../kit/kit.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import FactList from '../../kit/FactList.svelte';
  import Calm from '../../kit/Calm.svelte';
  import { figAttrs } from '../../data/figures.ts';
import { sourceTone, liveChannel, clusterPending, serviceMarks } from '../../data/facts.ts';
  import { evidenceOf, type ClusterModel } from '../../data/shell/entity.ts';
  import { clusterState } from '../../../lib/clusters.ts';
  let { m }: { m: ClusterModel } = $props();
  // the services observed running here: the one population services in the cluster's scope (pkg/facts, RC12), its heading
  // and its list one answer, scoped by the cluster's name as its page is addressed (pkg/facts reads it by its id; R13-02)
  const F = $derived(fact('services', { cluster: m.name }));
  const byName = $derived(new Map(m.services.map((v) => [v.name, v])));
  // each row's status is the service's one status in this cluster (data/facts serviceMarks), the rule the heading's ✕ ▲ count by
  const marks = $derived(serviceMarks({ cluster: m.name }));
  // R4-05 (RC06): the pill and the drawing's node read the one cluster state
  const cs = $derived(clusterState(m));
  const tone = $derived(cs.tone), word = $derived(cs.word);
  // the live channel and the approval wait, from the one map of a cluster's state (data/facts.ts)
  const live = $derived(liveChannel(m.status)), pending = $derived(clusterPending(m));
  // the hosted services' marks: the served facts services.error and services.warning of this cluster (pkg/facts), the rule
  // the map, a team and a domain count by; the mark opens the worst of them
  const FE = $derived(fact('services.error', { cluster: m.name }));
  const FW = $derived(fact('services.warning', { cluster: m.name }));
  // RC60, RC06: the marks are known counts only; one Pacto cannot tell (or still reads) is said so and tones unknown, never ok
  const sev = $derived(FE.state === 'known' && FW.state === 'known' ? { err: FE.total, warn: FW.total, worst: FE.rows[0] ?? FW.rows[0] } : null);
  const worst = $derived(sev?.worst);
  // Re-approve and Remove from the fleet: the one member lifecycle the Data sources zoom shows too (#600 M15l)
  const spec = $derived({
    center: { label: m.name, sub: m.role === 'hub' ? 'hub' : `member · ${word.toLowerCase()}`, tone, ent: 'cl:' + m.name },
    lt: 'Reported by', rt: 'Hosts',
    left: [{ label: m.role === 'hub' ? 'kubernetes reader' : 'member channel', sub: m.asOf ? `as of ${asOfText(m.asOf)}` : 'no snapshot yet', tone, edge: { label: pending ? 'not read until approved' : live ? 'live' : 'no live channel', style: (live && !pending ? 'solid' : 'dot') as 'solid' | 'dot' } },
      ...(m.srcs ?? []).map((x) => ({ label: x.label, sub: x.kind, tone: sourceTone(x.status), ent: 'src:' + x.id, href: '#/build/path/sources/' + encodeURIComponent(x.id), edge: { label: 'reads', style: 'dash' as const } }))],
    // the hosted services' mark opens the worst of them
    // R17-02: a member that waits for approval sends no snapshot, so what it hosts is unknown, never a green 0
    right: [pending ? { label: 'what it hosts', sub: 'unknown until a person approves it', tone: 'unknown', href: '#cl-svcs', edge: { label: 'runs', style: 'dot' as const } } : { label: factSaid(F), sub: `✕ ${factSaid(FE)} ▲ ${factSaid(FW)}`, tone: !sev ? 'unknown' : sev.err ? 'err' : sev.warn ? 'warn' : 'ok', pk: worst ? drillKey(rowText(worst)) : undefined, href: '#cl-svcs', edge: { label: 'runs' } }],
  });
</script>

<Crumb parts={[[doorOf('platform').t, '#/build/path'], [PLATFORM_PARTS.clusters, '#/build/path/clusters'], [m.name]]} />
<PageHeader title={m.name} asOf={m.meta.asOf || m.asOf} code={m.code} owner={PLATFORM} dels={m.join && !pending ? [clusterRemoval(m.name, m.environments ?? [], m.join.uid, m.join.repo)] : []} delOwner={PLATFORM} verdict={pending ? `${m.name} waits for a person to approve it.` : live ? (sev ? problemsSaid(sev.err, sev.warn) : FE.state === 'loading' || FW.state === 'loading' ? 'Reading its open problems…' : 'Pacto cannot tell its open problems') : `Pacto has no live channel to ${m.name}, so what runs there may be out of date.`}>{#snippet status()}<St s={tone} label={word} />{/snippet}{#snippet sub()}{m.role}{/snippet}{#snippet actions()}<!-- R11-16 (RC02): a pending member is approved in one place, its join tracker (Add a cluster); this page links there, so it is never approvable from two -->{#if m.join && pending}<Act action={{ ref: objRef('cluster', m.name), verb: 'decide', what: `the join of ${m.name}` }} class="btn primary" data-cl-approve-at href={clusterJoinHref(m.name)}>Approve {m.name} where it joins</Act>{:else if m.join}<MemberActs name={m.name} uid={m.join.uid} keyID={m.join.keyID} repo={m.join.repo} pending={false} canApprove={m.join.canApprove} envs={m.environments} remove={false} />{/if}{#if m.srcs?.length}<EntCause kind="source" keys={m.srcs.map((x) => x.id)} />{/if}{/snippet}</PageHeader>

<!-- the drawing is who reports the cluster and the count it hosts; the services that count names are the list under
     Services that run here (one answer, FactList), never a second list in the drawing -->
<div data-live="cluster-lead"><Fig question="What does Pacto see in this cluster?" answer="Who reports {m.name} and what it hosts; the services it runs are listed below."><Focus {spec} /></Fig>{#if m.environments.length}<p class="more cl-envs">Environments: {#each m.environments as e, i (e)}{#if i}, {/if}<a href={envHref(e)}>{e}</a>{/each}</p>{/if}</div>
<div class="folds"><Fold title="Coverage by kind of evidence">{#snippet summary()}{m.srcs == null ? 'unknown' : m.srcs.length ? evidenceOf(m.srcs.map((x) => x.kind)).join(', ') : 'no source reports it'}{/snippet}<div data-live="coverage">{#if m.srcs?.length}<ul class="rows">{#each m.srcs as x (x.id)}<li><span class="t1"><a href={'#/build/path/sources/' + encodeURIComponent(x.id)}>{x.label}</a></span><span class="s">{evidenceOf([x.kind])[0] ?? human(x.kind)} · <St s={sourceTone(x.status)} label={(x.status || 'unknown').toLowerCase()} /> · last successful sync {x.lastSuccessfulSync ? asOfText(x.lastSuccessfulSync) : 'never'}</span></li>{/each}</ul>{:else}<p class="more">{m.srcs == null ? unread(`which sources report ${m.name}`) : `No source reports ${m.name} yet, so what runs there is unknown.`}</p>{/if}</div></Fold></div>
<!-- the services the count names, listed here (flow audit B8: "12 services run here" once listed none) -->
<section class="sec" id="cl-svcs" aria-labelledby="cl-svcs-h"><h2 class="h4" id="cl-svcs-h">Services that run here <span class="more" {...figAttrs('services', m.name)}><FactFig f={F} /></span></h2><FactList k="services" at={{ cluster: m.name }} per={50} page="clp" label="services that run in {m.name}">{#snippet row(k)}{@const n = svcKeyOfRow(k).name}{@const v = byName.get(n)}<li data-cl-service={n}><a class="t1" href={detailHref('svc', n)}>{n}</a>{#if v}{@const s = marks ? marks(n, v.state) : 'unknown'}<span class="r"><St {s} label={toneWord(s)} /></span>{:else}<span class="r more">open it for its state</span>{/if}</li>{/snippet}{#snippet none()}{#if pending}<p class="more" data-cl-unread>What runs in {m.name} is unknown: Pacto reads it once a person approves the cluster.</p>{:else}<Calm>Nothing Pacto knows of runs in {m.name}.</Calm>{/if}{/snippet}</FactList></section>
<!-- every place that knows of found workloads lists them with the one declare door (U10, RC09) -->
<section class="sec" id="cl-found" aria-labelledby="cl-found-h"><h2 class="h4" id="cl-found-h">Found running here, no contract </h2>{#if m.found == null}<p class="more">{unread('what runs here that no contract describes')}</p>{:else if m.found.length}<ul class="rows" data-cl-found={m.found.length}>{#each m.found as f (f.name + f.what)}<li><a class="t1" href={detailHref('svc', f.name)}>{f.name}</a><span class="s more">{f.what}</span><a class="r" href={detailHref('svc', f.name)} aria-label="Describe {f.name} in a contract">Describe it in a contract</a></li>{/each}</ul>{#if m.foundTotal > m.found.length}<p class="more">More workloads found here are not in this answer.</p>{/if}{:else}<p class="more">Pacto found nothing here that no contract describes.</p>{/if}</section>
<Metrics cluster={m.uid} label={m.name} /><AuditSection {...m.aud} ref="cluster/{m.name}" />
