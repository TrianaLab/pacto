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
  import type { ClusterModel } from '../../data/api/entity.ts';
  let { m }: { m: ClusterModel } = $props();
  const state = $derived(m.state === 'pending' ? 'unknown' : m.status === 'available' ? 'ok' : m.status === 'partial' ? 'warn' : 'unknown');
  const word = $derived(m.state === 'pending' ? 'Pending approval' : m.status === 'available' ? 'Available' : m.status === 'partial' ? 'Partial' : 'Unreachable');
  const err = $derived(m.services.filter((s) => s.state === 'err').length), warn = $derived(m.services.filter((s) => s.state === 'warn').length);
  const spec = $derived({
    center: { label: m.name, sub: m.role === 'hub' ? 'hub' : `member · ${m.status}`, tone: state, ent: 'cl:' + m.name },
    lt: 'Reported by', rt: 'Hosts',
    left: [{ label: m.role === 'hub' ? 'kubernetes reader' : 'member channel', sub: m.asOf ? `as of ${asOfText(m.asOf)}` : 'no snapshot yet', tone: state, edge: { label: m.status === 'available' ? 'live' : 'no live channel', style: (m.status === 'available' ? 'solid' : 'dot') as 'solid' | 'dot' } }],
    right: [{ label: `${fmt(m.servicesTotal)} services`, sub: `✕ ${err} ▲ ${warn}`, tone: err ? 'err' : 'ok', href: `#/services?ctx=cl:${encodeURIComponent(m.name)}`, edge: { label: 'runs' } }],
  });
</script>

<Crumb parts={[['Data sources', '#/sources'], ['Clusters', '#/sources'], [m.name]]} />
<div class="ph"><h1>{m.name}</h1><St s={state} label={word} /><span class="asof">{m.role}<AsOf asOf={m.meta.asOf || m.asOf} /></span><span class="ph-actions"><CodeBtn code={m.code} /></span></div>
<div data-live="cluster-lead"><Fig question="What does Pacto see in {m.name}?" answer="{plural(m.servicesTotal, 'service')} run here.{m.environments.length ? ` Environments: ${m.environments.join(', ')}.` : ''}"><Focus {spec} /></Fig></div>
<AudMini aud={m.aud} ref="cluster/{m.name}" />
