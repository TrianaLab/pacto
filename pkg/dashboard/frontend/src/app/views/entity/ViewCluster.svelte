<script lang="ts">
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
  import MemberActs from '../ops/MemberActs.svelte';
  import { envHref } from '../../kit/kit.ts';
  import EntCause from '../../kit/EntCause.svelte';
  import { plural, problemsSaid, fmt, asOfText } from '../../kit/kit.ts';
  import { evidenceOf, type ClusterModel } from '../../data/api/entity.ts';
  let { m }: { m: ClusterModel } = $props();
  const tone = $derived(m.state === 'pending' ? 'unknown' : m.status === 'available' ? 'ok' : m.status === 'partial' ? 'warn' : 'unknown');
  const word = $derived(m.state === 'pending' ? 'Pending approval' : m.status === 'available' ? 'Available' : m.status === 'partial' ? 'Partial' : 'Unreachable');
  const srcTone = (st: string) => (st === 'available' ? 'ok' : st === 'unavailable' ? 'unknown' : 'warn');
  const err = $derived(m.services.filter((s) => s.state === 'err').length), warn = $derived(m.services.filter((s) => s.state === 'warn').length);
  const worst = $derived((m.services.find((s) => s.state === 'err') ?? m.services.find((s) => s.state === 'warn'))?.name);
  // Re-approve and Remove from the fleet: the one member lifecycle the Data sources zoom shows too (#600 M15l)
  const spec = $derived({
    center: { label: m.name, sub: m.role === 'hub' ? 'hub' : `member · ${m.status}`, tone, ent: 'cl:' + m.name },
    lt: 'Reported by', rt: 'Hosts',
    left: [{ label: m.role === 'hub' ? 'kubernetes reader' : 'member channel', sub: m.asOf ? `as of ${asOfText(m.asOf)}` : 'no snapshot yet', tone, edge: { label: m.status === 'available' ? 'live' : 'no live channel', style: (m.status === 'available' ? 'solid' : 'dot') as 'solid' | 'dot' } },
      ...(m.srcs ?? []).map((x) => ({ label: x.label, sub: x.kind, tone: srcTone(x.status), ent: 'src:' + x.id, href: '#/sources/' + encodeURIComponent(x.id), edge: { label: 'reads', style: 'dash' as const } }))],
    // the hosted services' mark opens the worst of them
    right: [{ label: plural(m.servicesTotal, 'service'), sub: `✕ ${err} ▲ ${warn}`, tone: err ? 'err' : warn ? 'warn' : 'ok', pk: worst ? 'checks:' + worst : undefined, href: `#/services?ctx=cl:${encodeURIComponent(m.name)}`, edge: { label: 'runs' } }],
  });
</script>

<Crumb parts={[['Data sources', '#/sources'], ['Clusters', '#/sources/clusters'], [m.name]]} />
<PageHeader title={m.name} asOf={m.meta.asOf || m.asOf} code={m.code} owner={PLATFORM} verdict={m.state === 'pending' ? `${m.name} waits for a person to approve it.` : m.status === 'available' ? problemsSaid(err, warn) : `Pacto has no live channel to ${m.name}, so what runs there may be out of date.`}>{#snippet status()}<St s={tone} label={word} />{/snippet}{#snippet sub()}{m.role}{/snippet}{#snippet actions()}{#if m.join}<MemberActs name={m.name} uid={m.join.uid} keyID={m.join.keyID} repo={m.join.repo} pending={m.state === 'pending'} canApprove={m.join.canApprove} envs={m.environments} />{/if}{#if m.srcs?.length}<EntCause kind="source" keys={m.srcs.map((x) => x.id)} />{/if}{/snippet}</PageHeader>

<div data-live="cluster-lead"><Fig question="What does Pacto see in {m.name}?" answer="{plural(m.servicesTotal, 'service')} run here."><Focus {spec} />{#if m.environments.length}<p class="more cl-envs">Environments: {#each m.environments as e, i (e)}{#if i}, {/if}<a href={envHref(e)}>{e}</a>{/each}</p>{/if}</Fig></div>
<div class="folds"><Fold title="Coverage by kind of evidence">{#snippet summary()}{m.srcs == null ? 'unknown' : m.srcs.length ? evidenceOf(m.srcs.map((x) => x.kind)).join(', ') : 'no source reports it'}{/snippet}<div data-live="coverage">{#if m.srcs?.length}<ul class="rows">{#each m.srcs as x (x.id)}<li><span class="t1"><a href={'#/sources/' + encodeURIComponent(x.id)}>{x.label}</a></span><span class="s">{x.kind} · <St s={srcTone(x.status)} label={x.status} /> · last successful sync {x.lastSuccessfulSync ? asOfText(x.lastSuccessfulSync) : 'never'}</span></li>{/each}</ul>{:else}<p class="more">{m.srcs == null ? unread(`which sources report ${m.name}`) : `No source reports ${m.name} yet, so what runs there is unknown.`}</p>{/if}</div></Fold></div>
<AuditSection {...m.aud} ref="cluster/{m.name}" />
