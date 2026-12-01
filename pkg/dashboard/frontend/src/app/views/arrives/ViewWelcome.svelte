<script lang="ts">
  // The mockup's viewWelcome() (#600, M10): what Pacto found at install, before any contract. The counts come from the
  // fleet overview and the detected providers; the first block to build and moving GitOps objects to OCI arrive with
  // their stories.
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Station from '../../kit/Station.svelte';
  import Arrives from './Arrives.svelte';
  import { fmt, plural, asOfText } from '../../kit/kit.ts';
  import { copyText } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import type { Found } from '../../data/api/arrives.ts';

  let { found = null }: { found?: Found } = $props();
  // the report as Markdown, from the same answer the page shows
  const report = (f: NonNullable<Found>) => `## What Pacto reads and what it gives our teams\n\n- Services Pacto reads: ${fmt(f.services)}\n- Services with no contract yet: ${fmt(f.inferred)}\n- Golden paths: ${fmt(f.goldenPaths)}\n\nAs of ${asOfText(f.asOf)}; completeness: ${f.completeness}. Counts come from Pacto's contract records.`;
  const spec = promptOf({ kind: 'platform', name: 'what Pacto found', goal: 'Propose which services to describe with a contract first', cmd: 'pacto fleet overview', mcp: 'pacto_fleet_overview', scope: 'read-only',
    steps: ['Read the overview and the services with no contract yet.', 'Propose which to describe first and why; change nothing.'] });
</script>

<PageHeader title="Pacto found your platform's raw materials" asOf={found?.asOf || undefined}>{#snippet actions()}<AgentPrompt {spec} />{/snippet}</PageHeader><p class="purpose">Read from what runs; nothing is written yet.</p>
<Fig question="What can you build from?" answer="Found at install, before any contract." key={false}>
  {#if found}<div class="flow"><Station name="{fmt(found.services)} running workloads" sub="{fmt(found.inferred)} with no contract yet" state="inferred" />{#each found.providers.slice(0, 3) as p, i (i)}<span class="arrow dash" aria-hidden="true"></span><Station name={p.name} sub={p.status} state={p.status === 'available' ? 'inferred' : 'unknown'} />{/each}{#if found.providers.length > 3}<span class="arrow dash" aria-hidden="true"></span><Station name="{fmt(found.providers.length - 3)} more providers" sub="in Data sources" state="inferred" />{/if}<span class="arrow dash" aria-hidden="true"></span><Station name="Templates" sub={plural(found.goldenPaths, 'golden path')} state="inferred" /></div>
    {#if found.completeness !== 'complete'}<p class="more">Partial: what Pacto did not read is unknown, not absent.</p>{/if}
  {:else}<p class="more">Pacto could not read what runs: unknown, not empty.</p>{/if}
</Fig>
<section class="welcome-cta" aria-labelledby="wc-h"><h2 class="h2" id="wc-h">Build your first block</h2><Arrives a="create" /></section>
<div class="folds">
  <section class="card report" aria-labelledby="vr-h"><h2 id="vr-h">What you built and what it gives your teams</h2>{#if found}<dl class="kv"><dt>Services Pacto reads</dt><dd>{fmt(found.services)}</dd><dt>Services with no contract yet</dt><dd>{fmt(found.inferred)}</dd><dt>Golden paths</dt><dd>{fmt(found.goldenPaths)}</dd></dl>{:else}<p class="more">Unknown: Pacto could not read the fleet.</p>{/if}<p class="more">From contract records.</p>{#if found}<div class="actions"><button type="button" class="btn" onclick={() => copyText(report(found!), 'Report copied')}>Copy as Markdown</button></div>{/if}</section>
</div>
<details class="fold"><summary><b>Move your Argo CD and Flux objects to OCI</b><span class="more">read from Git today</span></summary><div class="fold-b"><Arrives a="adoption" /></div></details>
<p class="more"><a href="#/">Open the contract map of every service</a> · <a href="#/build">Open your platform</a> · <a href="#/build/registry">Where your platform lives</a></p>
