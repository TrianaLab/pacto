<script lang="ts">
  // The mockup's viewSettings() (#600, M10): how this installation runs, read-only from the host's installation facts,
  // each with a discreet mark for where Pacto learned it. Guided settings, preview, apply and roll back, and agent access
  // documents arrive with the declarative platform update.
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Pv from '../../kit/Pv.svelte';
  import Arrives from './Arrives.svelte';
  import AgentLine from './AgentLine.svelte';
  import { plural } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import type { Fact } from '../../data/api/arrives.ts';
  import type { VGate } from '../../data/api/vulns.ts';
  import { q } from '../../kit/kit.ts';

  let { facts = null, gates = null }: { facts?: Fact[] | null; gates?: VGate[] | null } = $props();
  const spec = promptOf({ kind: 'installation', name: 'this Pacto installation', goal: 'Explain how this Pacto installation runs', cmd: 'pacto fleet overview', mcp: 'pacto_capabilities', scope: 'read-only',
    steps: ['Read the installation facts with pacto_capabilities.', 'Name each fact Pacto has not read: it is unknown, never a default.'] });
</script>

<PageHeader title="Settings" n={facts ? plural(facts.length, 'fact') : undefined}>{#snippet actions()}<AgentPrompt {spec} />{/snippet}</PageHeader><p class="purpose">Pacto's chart values: how this installation runs.</p>
<section class="card selfm" aria-labelledby="sm-h"><h2 class="h4" id="sm-h">Pacto governs itself</h2><Arrives a="settings" /></section>
<section class="card set-export" id="set-export" aria-labelledby="sx-h"><h2 id="sx-h" class="h4">Installation <span class="more">as Pacto reads it</span></h2>
  {#if facts}<dl class="kvg">{#each facts as f (f.label)}<dt>{f.label}</dt><dd>{f.value} <Pv kind={f.provenance} tip="{f.provenance}, from {f.source || 'an unnamed source'}; {f.completeness}" /></dd>{/each}</dl>
  {:else}<p class="more">Pacto could not read the installation: unknown.</p>{/if}
</section>
<details class="fold" id="set-security" open={q().get('open') === 'security'}><summary><b>Security</b><span class="more">Which vulnerabilities count and how fresh a scan must be · {gates ? plural(gates.length, 'environment') + ' gated' : 'unknown'} · default scan age 168h</span></summary><div class="fold-b">
  {#if gates}<ul class="rows">{#each gates as g (g.into)}<li><span class="t1">Into {g.into}</span><span class="r">{g.min} or above refuses</span><span class="s">scans no older than {g.age} · {g.rule}</span></li>{:else}<li><span class="t1">No Stage declares a vulnerability gate</span><span class="s">a promote is not judged on vulnerabilities until a Stage sets gates.vulnerabilities</span></li>{/each}</ul>{:else}<p class="more">Pacto could not read the Stages, so which gates judge vulnerabilities is unknown.</p>{/if}
  <p class="more">Each Stage sets its own gate in <span class="mono">spec.gates.vulnerabilities</span> (minSeverity, maxScanAge). A scan older than its maxScanAge, 168h when unset, reads Unknown and waits for a person.</p></div></details>
<details class="fold"><summary><b>Agents</b><span class="more">agent access, one document per set of agent identities</span></summary><div class="fold-b"><Arrives a="agents" /></div></details>
<AgentLine tools={['pacto_capabilities']} note="reads the same installation facts" />
