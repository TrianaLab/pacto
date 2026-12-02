<script lang="ts">
  // The mockup's secSection(): the service's software inventory and its vulnerabilities. The SBOM is the current
  // revision's; matching it against advisories arrives with the affected-images read, so every advisory is unknown until
  // then and the production gate never counts that as safe. Rescan runs in the service's CI.
  import Sec from './Sec.svelte';
  import Sw from './Sw.svelte';
  import Cli from '../../kit/Cli.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { fmt } from '../../kit/kit.ts';
  import { copyText } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import type { Prov } from '../../data/api/entity.ts';
  let { name, sbom, inferred = false }: { name: string; sbom: Prov['sbom']; inferred?: boolean } = $props();
  const cmd = 'pacto ci --publish';
  const rescan = $derived(promptOf({ kind: 'scan', name, goal: `Rescan ${name} for vulnerabilities in CI`, ev: [sbom ? `${sbom.format} · ${sbom.packages} packages` : 'no SBOM attached'], codes: sbom ? [] : ['SBOMNotProduced'], cmd, mcp: 'pacto_fleet_get', steps: [`Rerun the CI of ${name} on its merged commit: ${cmd} publishes it again with a new SBOM.`, 'Report the packages with an advisory; a person decides an exception.'] }));
  const declare = $derived(promptOf({ kind: 'scan', name, goal: `Get an SBOM for ${name}`, ev: ['no contract describes it, so no SBOM is attached'], codes: [], cmd: `pacto block plan service --start workload:${name}`, mcp: 'pacto_fleet_explain', steps: ['Draft the contract from what runs.', 'A person declares it; pacto ci then generates and attaches the SBOM on the next build.'] }));
</script>

<Sec id="s-sec" title="Security" summary={sbom ? `SBOM ${sbom.format} · ${fmt(sbom.packages)} packages · vulnerabilities unknown` : 'Unknown: no SBOM'}>
  {#if !sbom}<p class="callout warn" role="status"><b>Unknown</b> No SBOM is attached to this image, so Pacto cannot tell which packages it carries. Unknown is never safe: the production gate waits for a person (unknown reason <span class="mono">noSbom</span>).</p>
    {#if inferred}<p class="more">Declare the service and let <span class="mono">pacto ci</span> generate the SBOM on its next build, or point <span class="mono">publish.sbom</span> at your own.</p><div class="actions"><a class="btn" href="#/services/{encodeURIComponent(name)}?declare=1">Declare it</a><AgentPrompt spec={declare} /></div>
    {:else}<p class="more">Let <span class="mono">pacto ci</span> generate the SBOM on its next build, or point <span class="mono">publish.sbom</span> at your own.</p>{/if}
  {:else}<dl class="kvg"><dt>SBOM</dt><dd><Sw status="ok" word="present" /> {sbom.format}</dd><dt>packages</dt><dd>{fmt(sbom.packages)}</dd><dt>vulnerabilities</dt><dd><Sw status="unknown" word="unknown" /> matching packages against advisories arrives with the affected-images read</dd></dl>{/if}
  {#if !inferred}<div class="actions"><button type="button" class="btn" onclick={() => void copyText(cmd, `Copied ${cmd}: rerun it in the CI of ${name} on its merged commit`)}>Rescan in CI</button><AgentPrompt spec={rescan} /></div><Cli s={cmd} mcp="pacto_fleet_get" />{/if}
</Sec>
