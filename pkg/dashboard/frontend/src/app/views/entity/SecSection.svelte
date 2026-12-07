<script lang="ts">
  // The mockup's secSection(): the service's software inventory and its vulnerabilities. sec is the worst running
  // revision's vulnerability state read from the signed SBOMs, scans and VEX statements attached to its images; with no
  // such evidence the SBOM is the current revision's own and every advisory reads unknown, which the production gate
  // never counts as safe. Rescan runs in the service's CI.
  import Sec from './Sec.svelte';
  import Sw from './Sw.svelte';
  import Cli from '../../kit/Cli.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { fmt, plural } from '../../kit/kit.ts';
  import { copyText } from '../../ui.svelte.ts';
  import { promptOf, promptCtx } from '../../kit/prompts.ts';
  import { scanAge } from '../../data/api/vulns.ts';
  import { localStamp, withQ } from '../../kit/kit.ts';
  import Focus, { type FocusSpec } from '../../kit/Focus.svelte';
  import Copyable from './Copyable.svelte';
  import type { Prov, Security } from '../../data/api/entity.ts';
  let { name, sbom, sec = null, inferred = false }: { name: string; sbom: Prov['sbom']; sec?: Security | null; inferred?: boolean } = $props();
  const SEV = ['critical', 'high', 'medium', 'low', 'unknown'] as const;
  const counts = $derived(sec ? SEV.filter((k) => sec!.open[k]).map((k) => `${fmt(sec!.open[k])} ${k === 'unknown' ? 'of unknown severity' : k}`).join(', ') : '');
  const scan = $derived(sec?.lastScan ? `last scan ${localStamp(sec.lastScan)}${sec.scanner ? ` by ${sec.scanner}` : ''}` : '');
  const vulnWord = $derived(!sec ? 'vulnerabilities unknown' : sec.status !== 'scanned' ? `vulnerabilities unknown (${sec.reason || 'no reason given'})` : counts || 'no open vulnerabilities');
  const summary = $derived(sec && sec.status === 'unknown' && sec.reason === 'noSbom' ? 'Unknown: no SBOM'
    : [sec?.format || sbom ? `SBOM ${sec?.format || sbom?.format}` : '', sec || sbom ? plural(sec?.packages || sbom?.packages || 0, 'package') : '', vulnWord, scan].filter(Boolean).join(' · '));
  // the mockup's VSEV strip and VTONE_D diagram tones: severity as colour
  const VSEV = [['critical', 'Critical'], ['high', 'High'], ['medium', 'Medium'], ['low', 'Low']] as const;
  const VT: Record<string, string> = { critical: 'err', high: 'warn', medium: 'reference', low: 'none' };
  const vHref = (id: string) => withQ('#/vulnerabilities/' + encodeURIComponent(id), {});
  const nOpen = $derived(sec ? SEV.reduce((a, k) => a + sec!.open[k], 0) : 0);
  const pkgs: FocusSpec | null = $derived(sec?.findings.length ? { center: { label: name, sub: `${plural(sec.packages, 'package')} · ${sec.format || sbom?.format || 'SBOM'}`, tone: VT[sec.findings[0].sev] ?? 'unknown', ent: 'svc:' + name }, rt: 'Packages with an advisory',
    right: sec.findings.map((f) => ({ label: `${f.pkg || 'unknown package'} ${f.version}`.trim(), sub: `${f.id} · ${f.fix ? `fixed in ${f.fix}` : 'no fix yet'}`, tone: VT[f.sev] ?? 'unknown', href: vHref(f.id), edge: { label: f.sev, tone: VT[f.sev] ?? 'unknown', href: vHref(f.id) } })) } : null);
  const cmd = 'pacto ci --publish';
  const rescan = $derived(promptOf({ kind: 'scan', name, goal: `Rescan ${name} for vulnerabilities in CI`, ev: [sbom ? `${sbom.format} · ${sbom.packages} packages` : 'no SBOM attached'], codes: sbom ? [] : ['SBOMNotProduced'], cmd, mcp: 'pacto_fleet_get', steps: [`Rerun the CI of ${name} on its merged commit: ${cmd} publishes it again with a new SBOM.`, 'Report the packages with an advisory; a person decides an exception.'] }));
  const declare = $derived(promptOf({ kind: 'scan', name, goal: `Get an SBOM for ${name}`, ev: ['no contract describes it, so no SBOM is attached'], codes: [], cmd: `pacto block plan service --start workload:${name}`, mcp: 'pacto_fleet_explain', steps: ['Draft the contract from what runs.', 'A person declares it; pacto ci then generates and attaches the SBOM on the next build.'] }));
</script>

<Sec id="s-sec" title="Security" summary={sbom || sec ? summary : 'Unknown: no SBOM'}>
  {#if sec && !(sec.status === 'unknown' && sec.reason === 'noSbom')}<dl class="kvg"><dt>SBOM</dt><dd><Sw status="ok" word="present" /> {sec.format || sbom?.format || 'unknown format'}{#if sec.sbomRef} · <Copyable full={sec.sbomRef} shown={sec.sbomRef.length > 36 ? sec.sbomRef.slice(0, 34) + '…' : sec.sbomRef} />{/if}</dd><dt>packages</dt><dd>{fmt(sec.packages)}</dd>{#if sec.lastScan}<dt>last scan</dt><dd><Sw status={sec.status === 'scanned' ? 'ok' : 'warn'} word={localStamp(sec.lastScan)} />{scanAge(sec.lastScan, promptCtx.asOf) ? `, ${scanAge(sec.lastScan, promptCtx.asOf)}` : ''}{sec.scanner ? ` by ${sec.scanner}` : ''}{sec.reason === 'scanTooOld' ? ' ' : ''}{#if sec.reason === 'scanTooOld'}<span class="mono">ScanTooOld</span>{/if}</dd>{/if}<dt>vulnerabilities</dt><dd>{#if sec.status !== 'scanned'}<Sw status="unknown" word="unknown" /> <span class="mono">{sec.reason}</span>: never safe, the production gate waits for a person{:else if counts}<Sw status={sec.open.critical || sec.open.high ? 'err' : 'warn'} word={counts} />{:else}<Sw status="ok" word="no open vulnerabilities" />{/if}{#if sec.notAffected}{' · '}{fmt(sec.notAffected)} not affected (VEX){/if}{#if sec.exceptions}{' · '}{fmt(sec.exceptions)} accepted by an exception{/if}{#if sec.version}{' · '}revision {sec.version}{/if}</dd></dl>
    {#if sec.status === 'scanned'}<h3 class="h4">Open vulnerabilities <span class="more">{fmt(nOpen)}{sec.notAffected ? ` · ${fmt(sec.notAffected)} not affected (VEX)` : ''}</span></h3><p class="sev-strip" role="img" aria-label={VSEV.map(([k, l]) => `${l} ${sec!.open[k]}`).join(', ')}>{#each VSEV as [k, l] (k)}<span class="sev-c sev-{k}{sec.open[k] ? '' : ' zero'}"><b>{sec.open[k]}</b> {l}</span>{/each}</p>
      {#if pkgs}<Focus spec={pkgs} />{:else}<p class="calm"><span class="g g-ok" aria-hidden="true">✓</span> No package in the last scan has an open advisory.</p>{/if}{/if}
  {:else if !sbom}<p class="callout warn" role="status"><b>Unknown</b> No SBOM is attached to this image, so Pacto cannot tell which packages it carries. Unknown is never safe: the production gate waits for a person (unknown reason <span class="mono">noSbom</span>).</p>
    {#if inferred}<p class="more">Declare the service and let <span class="mono">pacto ci</span> generate the SBOM on its next build, or point <span class="mono">publish.sbom</span> at your own.</p><div class="actions"><a class="btn" href="#/services/{encodeURIComponent(name)}?declare=1">Declare it</a><AgentPrompt spec={declare} /></div>
    {:else}<p class="more">Let <span class="mono">pacto ci</span> generate the SBOM on its next build, or point <span class="mono">publish.sbom</span> at your own.</p>{/if}
  {:else}<dl class="kvg"><dt>SBOM</dt><dd><Sw status="ok" word="present" /> {sbom.format}</dd><dt>packages</dt><dd>{fmt(sbom.packages)}</dd><dt>vulnerabilities</dt><dd><Sw status="unknown" word="unknown" /> Pacto could not read the scan of this image, so which advisories match its packages is unknown</dd></dl>{/if}
  {#if !inferred}<div class="actions"><button type="button" class="btn" onclick={() => void copyText(cmd, `Copied ${cmd}: rerun it in the CI of ${name} on its merged commit`)}>Rescan in CI</button><AgentPrompt spec={rescan} /></div><Cli s={cmd} mcp="pacto_fleet_get" />{/if}
</Sec>
