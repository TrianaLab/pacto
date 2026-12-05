<script lang="ts">
  // The mockup's viewCluster: what Pacto sees in one cluster, who reports it and what it hosts.
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus from '../../kit/Focus.svelte';
  import St from '../../kit/St.svelte';
  import CodeBtn from './CodeBtn.svelte';
  import AsOf from './AsOf.svelte';
  import AudMini from './AudMini.svelte';
  import { plural, fmt, asOfText } from '../../kit/kit.ts';
  import { evidenceOf, type ClusterModel } from '../../data/api/entity.ts';
  let { m }: { m: ClusterModel } = $props();
  const state = $derived(m.state === 'pending' ? 'unknown' : m.status === 'available' ? 'ok' : m.status === 'partial' ? 'warn' : 'unknown');
  const word = $derived(m.state === 'pending' ? 'Pending approval' : m.status === 'available' ? 'Available' : m.status === 'partial' ? 'Partial' : 'Unreachable');
  const srcTone = (st: string) => (st === 'available' ? 'ok' : st === 'unavailable' ? 'unknown' : 'warn');
  const err = $derived(m.services.filter((s) => s.state === 'err').length), warn = $derived(m.services.filter((s) => s.state === 'warn').length);
  const worst = $derived((m.services.find((s) => s.state === 'err') ?? m.services.find((s) => s.state === 'warn'))?.name);
  const spec = $derived({
    center: { label: m.name, sub: m.role === 'hub' ? 'hub' : `member · ${m.status}`, tone: state, ent: 'cl:' + m.name },
    lt: 'Reported by', rt: 'Hosts',
    left: [{ label: m.role === 'hub' ? 'kubernetes reader' : 'member channel', sub: m.asOf ? `as of ${asOfText(m.asOf)}` : 'no snapshot yet', tone: state, edge: { label: m.status === 'available' ? 'live' : 'no live channel', style: (m.status === 'available' ? 'solid' : 'dot') as 'solid' | 'dot' } },
      ...(m.srcs ?? []).map((x) => ({ label: x.label, sub: x.kind, tone: srcTone(x.status), ent: 'src:' + x.id, href: '#/sources/' + encodeURIComponent(x.id), edge: { label: 'reads', style: 'dash' as const } }))],
    // the hosted services' mark opens the worst of them (the mockup's problemFor on a cluster)
    right: [{ label: plural(m.servicesTotal, 'service'), sub: `✕ ${err} ▲ ${warn}`, tone: err ? 'err' : warn ? 'warn' : 'ok', pk: worst ? 'checks:' + worst : undefined, href: `#/services?ctx=cl:${encodeURIComponent(m.name)}`, edge: { label: 'runs' } }],
  });
</script>

<Crumb parts={[['Data sources', '#/sources'], ['Clusters', '#/sources'], [m.name]]} />
<div class="ph"><h1>{m.name}</h1><St s={state} label={word} /><span class="asof">{m.role}<AsOf asOf={m.meta.asOf || m.asOf} /></span>{#if m.code}<span class="ph-actions"><CodeBtn code={m.code} /></span>{/if}</div>
<div data-live="cluster-lead"><Fig question="What does Pacto see in {m.name}?" answer="{plural(m.servicesTotal, 'service')} run here.{m.environments.length ? ` Environments: ${m.environments.join(', ')}.` : ''}"><Focus {spec} /></Fig></div>
<div class="folds"><details class="fold"><summary><b>Coverage by kind of evidence</b><span class="more">{m.srcs == null ? 'unknown' : m.srcs.length ? evidenceOf(m.srcs.map((x) => x.kind)).join(', ') : 'no source reports it'}</span></summary><div class="fold-b"><div data-live="coverage">{#if m.srcs?.length}<ul class="rows">{#each m.srcs as x (x.id)}<li><span class="t1"><a href={'#/sources/' + encodeURIComponent(x.id)}>{x.label}</a></span><span class="s">{x.kind} · <St s={srcTone(x.status)} label={x.status} /> · last successful sync {x.lastSuccessfulSync ? asOfText(x.lastSuccessfulSync) : 'never'}</span></li>{/each}</ul>{:else}<p class="more">{m.srcs == null ? `Pacto could not read which sources report ${m.name}: unknown, not none.` : `No source reports ${m.name} yet, so what runs there is unknown.`}</p>{/if}</div></div></details></div>
<AudMini aud={m.aud} ref="cluster/{m.name}" />
