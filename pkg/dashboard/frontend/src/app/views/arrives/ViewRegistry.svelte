<script lang="ts">
  // The mockup's viewRegistry() (#600, M10): where your platform lives, read-only from the Audit log's registry index:
  // each connected registry, whether Pacto read all of it, and the kinds of artifact it holds. A registry Pacto could not
  // read is unknown, never empty. Removing a catalog and the signed block history arrive with the building-block system.
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Station from '../../kit/Station.svelte';
  import Arrives from './Arrives.svelte';
  import AgentLine from './AgentLine.svelte';
  import OpsCard from './OpsCard.svelte';
  import { plural, fmt } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import type { RegistryData } from '../../data/api/arrives.ts';

  let { registry = null }: { registry?: RegistryData } = $props();
  const regs = $derived(registry?.registries ?? []);
  const n = $derived(registry ? plural(regs.length, 'registry', 'registries') : 'registries unknown');
  const spec = promptOf({ kind: 'registry', name: 'the connected registries', goal: 'Summarize what the registries hold and what Pacto could not read', cmd: 'pacto fleet audit', mcp: 'pacto_fleet_audit', scope: 'read-only',
    steps: ['Read the registry index with pacto_fleet_audit.', 'Name each registry Pacto could not read and why: its events are unknown, never none.'] });
</script>

<Crumb parts={[['Your platform', '#/build'], ['Where your platform lives']]} /><PageHeader title="Where your platform lives" {n} asOf={registry?.asOf || undefined}>{#snippet actions()}<AgentPrompt {spec} />{/snippet}</PageHeader>
<p class="purpose">Every signed artifact in your registry.</p>
<Fig question="What does your registry hold?" answer="One repository per kind of artifact. Versions are signed; records and evidence attach as referrers." key={false}>
  {#if registry}<div class="flow regflow">{#each regs as r (r.registry)}<Station name={r.registry} sub={r.state === 'read' ? `source of truth · ${plural(r.events, 'event')}` : 'unknown: Pacto could not read every repository'} state={r.state === 'read' ? 'ok' : 'unknown'} />{:else}<p class="more">No registry is connected.</p>{/each}
    {#if registry.kinds.length}<span class="arrow" aria-hidden="true"></span><span class="fork">{#each registry.kinds as c (c.value)}<span class="stn st-unknown"><b>{c.value}</b><span class="sub">{fmt(c.count)}</span></span>{/each}</span>{/if}</div>
    {#if registry.completeness !== 'complete'}<p class="more">Partial: an artifact Pacto did not read is unknown, not missing.</p>{/if}
    {#if registry.hidden}<p class="more">{plural(registry.hidden, 'event')} name a service outside your view.</p>{/if}
  {:else}<p class="more">Pacto could not read the registry index: unknown, not empty.</p>{/if}
</Fig>
<section class="card"><h2>Artifacts <span class="more">every artifact and referrer</span></h2><p class="more">{registry ? plural(registry.total, 'artifact') : 'Unknown: Pacto could not read the registry index.'} · <a href="#/audit">newest first, in the Audit log</a></p><Arrives a="history" /><AgentLine tools={['pacto_fleet_audit']} note="reads the same registry index" /></section>
<OpsCard />
