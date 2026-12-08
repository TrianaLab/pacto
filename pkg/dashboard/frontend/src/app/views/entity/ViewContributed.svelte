<script lang="ts">
  // The mockup's viewContributed: a service a platform producer reports as a signed inferred record. Who told Pacto,
  // the signed record in the registry, then the inferred service and what it calls. It never clears a gate.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Station from '../../kit/Station.svelte';
  import Pv from '../../kit/Pv.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { asOfText } from '../../kit/kit.ts';
  import type { ContributedModel } from '../../data/api/entity.ts';
  let { m }: { m: ContributedModel } = $props();
  const tip = $derived(`Producer ${m.producer}, ref ${m.ref}${m.keyId ? ', key ' + m.keyId : ''}${m.asOf ? ', recorded ' + asOfText(m.asOf) : ''}`);
</script>

<Crumb parts={[[m.name]]} />
<PageHeader title={m.name} bdi asOf={m.meta.asOf} code={m.code}>{#snippet status()}<span class="st unk"><i></i>Contributed</span>{/snippet}{#snippet sub()}contributed by {m.producer} <Pv kind="contributed" {tip} />{/snippet}</PageHeader>
<Fig question="Who told Pacto about this service?" answer="The platform producer {m.producer} reports it as a signed inferred record. A declared contract with the same name would replace it; it never clears a gate.">
  <div class="flow"><span data-ent="src:{m.producer}"><Station name={m.producer} sub="producer{m.keyId ? ' · key ' + m.keyId : ''}" state={m.stale ? 'warn' : 'ok'} /></span><span class="arrow"></span><Station name={m.repository} sub="signed record in the registry{m.stale ? ' · stale' : ''}" state={m.stale ? 'warn' : 'ok'} /><span class="arrow"></span><Station name={m.name} sub="inferred service{m.calls.length ? ' · calls ' + m.calls.join(', ') : ''}" state="inferred" /></div>
</Fig>
{#if m.newerRefused}<p class="callout warn" role="status"><b>A newer record was refused</b> {m.newerRefused}. Pacto keeps showing the older one, marked stale.</p>{/if}
<Cli s="pacto fleet get service:{m.key}" mcp="pacto_fleet_get" />
