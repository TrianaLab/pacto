<script lang="ts">
  import FactFig from '../../kit/FactFig.svelte';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { figAttrs } from '../../data/figures.ts';
import { scanTone } from '../../data/facts.ts';
  // secSection(): the service's SBOM (packages and licences) and its vulnerabilities. sec is the worst running
  // revision's vulnerability state read from the signed SBOMs, scans and VEX statements attached to its images; with no
  // such evidence the SBOM is the current revision's own and every advisory reads unknown, which the production gate
  // never counts as safe. Rescan runs pacto ci scan in the service's CI (#600 M15l): a fresh scan, no republish. The
  // exceptions in force link to the Security lens's list, filtered to this service.
  import Fold from '../../kit/Fold.svelte';
  import Calm from '../../kit/Calm.svelte';
  import Sw from '../../kit/Sw.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { fmt, plural } from '../../kit/kit.ts';
  import { copyText } from '../../ui.svelte.ts';
  import { promptOf, promptCtx } from '../../kit/prompts.ts';
  import { scanAge, secState } from '../../data/shell/entity.ts';
  import { SECW } from '../../kit/vocab.ts';
  import PagedList from '../../kit/PagedList.svelte';
  import { localStamp, withQ, q } from '../../kit/kit.ts';
  import { docsHref } from '../../kit/docs.ts';
  import { frame } from '../../data/frame.svelte.ts';
  import Focus, { type FocusSpec } from '../../kit/Focus.svelte';
  import Copyable from '../../kit/Copyable.svelte';
  import type { Prov, Security } from '../../data/shell/entity.ts';
  let { name, sbom, sec = null, inferred = false }: { name: string; sbom: Prov['sbom']; sec?: Security | null; inferred?: boolean } = $props();
  const SEV = ['critical', 'high', 'medium', 'low', 'unknown'] as const;
  const counts = $derived(sec ? SEV.filter((k) => sec!.open[k]).map((k) => `${fmt(sec!.open[k])} ${k === 'unknown' ? 'of unknown severity' : k}`).join(', ') : '');
  const scan = $derived(sec?.lastScan ? `last scan ${localStamp(sec.lastScan)}${sec.scanner ? ` by ${sec.scanner}` : ''}` : '');
  const vulnWord = $derived(!sec ? 'vulnerabilities unknown' : secState(sec) !== 'scanned' ? `vulnerabilities unknown (${sec.reason || 'no reason given'})` : counts || 'no open vulnerabilities');
  const summary = $derived(sec && secState(sec) === 'no-sbom' ? 'Unknown: no SBOM'
    : [sec?.format || sbom ? `SBOM ${sec?.format || sbom?.format}` : '', sec || sbom ? plural(sec?.packages || sbom?.packages || 0, 'package') : '', vulnWord, scan].filter(Boolean).join(' · '));
  // the VSEV strip and VTONE_D diagram tones: severity as colour
  const VSEV = [['critical', 'Critical'], ['high', 'High'], ['medium', 'Medium'], ['low', 'Low']] as const;
  const VT: Record<string, string> = { critical: 'err', high: 'warn', medium: 'reference', low: 'none' };
  const vHref = (id: string) => withQ('#/vulnerabilities/' + encodeURIComponent(id), {});
  const pkgs: FocusSpec | null = $derived(sec?.findings.length ? { center: { label: name, sub: `${plural(sec.packages, 'package')} · ${sec.format || sbom?.format || 'SBOM'}`, tone: VT[sec.findings[0].sev] ?? 'unknown', ent: 'svc:' + name }, rt: 'Packages with an advisory',
    right: sec.findings.map((f) => ({ label: `${f.pkg || 'unknown package'} ${f.version}`.trim(), sub: `${f.id} · ${f.fix ? `fixed in ${f.fix}` : 'no fix yet'}`, tone: VT[f.sev] ?? 'unknown', href: vHref(f.id), edge: { label: f.sev, tone: VT[f.sev] ?? 'unknown', href: vHref(f.id) } })) } : null);
  const cmd = SECW.rescan;
  // RC12: the bars are the served sbom.licences rows ('<licence>: <count>'), the answer the heading counts
  const LF = $derived(fact('sbom.licences', { object: name }));
  const lic8 = $derived(LF.state === 'known' ? LF.rows.slice(0, 8).map((r) => { const at = r.lastIndexOf(': '); return { id: r.slice(0, at), n: +r.slice(at + 2) }; }) : []), licMax = $derived(Math.max(1, ...lic8.map((l) => l.n)));
  const excHref = $derived(withQ('#/', { show: 'all', lens: 'security', exc: name }));
  const opened = $derived(!!(q().get('sec') || q().get('lcp')));
  const rescan = $derived(promptOf({ kind: 'scan', name, goal: `Rescan ${name} for vulnerabilities in CI`, ev: [sbom ? `${sbom.format} · ${sbom.packages} packages` : 'no SBOM attached'], codes: sbom ? [] : ['SBOMNotProduced'], cmd, mcp: 'pacto_fleet_get', steps: [`Run ${cmd} in the CI of ${name} on its merged commit: it scans the published SBOM again and attaches a fresh signed scan, with no new publish (pacto ci --publish only when the SBOM itself must change).`, 'Report the packages with an advisory; a person decides an exception.'] }));
  const declare = $derived(promptOf({ kind: 'scan', name, goal: `Get an SBOM for ${name}`, ev: ['no contract describes it, so no SBOM is attached'], codes: [], cmd: `pacto block plan service --start workload:${name}`, mcp: 'pacto_fleet_explain', steps: ['Draft the contract from what runs.', 'A person declares it; pacto ci then generates and attaches the SBOM on the next build.'] }));
</script>

<Fold id="s-sec" title="Security" summary={sbom || sec ? summary : 'Unknown: no SBOM'} open={opened}>
  {#if sec && secState(sec) !== 'no-sbom'}<dl class="kvg"><dt>SBOM</dt><dd><Sw status="ok" word="present" /> {sec.format || sbom?.format || 'unknown format'}{#if sec.sbomRef} · <Copyable full={sec.sbomRef} shown={sec.sbomRef.length > 36 ? sec.sbomRef.slice(0, 34) + '…' : sec.sbomRef} />{/if}</dd><dt>packages</dt><dd>{fmt(sec.packages)}</dd>{#if sec.lastScan}<dt>last scan</dt><dd><Sw status={scanTone(sec.status)} word={localStamp(sec.lastScan)} />{scanAge(sec.lastScan, promptCtx.asOf) ? `, ${scanAge(sec.lastScan, promptCtx.asOf)}` : ''}{sec.scanner ? ` by ${sec.scanner}` : ''}{sec.reason === 'scanTooOld' ? ' ' : ''}{#if sec.reason === 'scanTooOld'}<span class="mono">ScanTooOld</span>{/if}</dd>{/if}<dt>vulnerabilities</dt><dd>{#if secState(sec) !== 'scanned'}<Sw status="unknown" word="unknown" /> <span class="mono">{sec.reason}</span>: never safe, the production gate waits for a person{:else if counts}<Sw status={sec.open.critical || sec.open.high ? 'err' : 'warn'} word={counts} />{:else}<Sw status="ok" word="no open vulnerabilities" />{/if}{#if sec.notAffected}{' · '}{fmt(sec.notAffected)} not affected (VEX){/if}{#if sec.exceptions}{' · '}<a href={excHref} data-secexc>{fmt(sec.exceptions)} {SECW.covered}</a>{/if}{#if sec.version}{' · '}revision {sec.version}{/if}</dd></dl>
    {#if secState(sec) === 'scanned'}<h3 class="h4">Open vulnerabilities <span class="more">by severity{sec.notAffected ? ' · some not affected (VEX)' : ''}</span></h3><p class="sev-strip" role="img" aria-label={VSEV.map(([k, l]) => `${l} ${sec!.open[k]}`).join(', ')}>{#each VSEV as [k, l] (k)}<span class="sev-c sev-{k}{sec.open[k] ? '' : ' zero'}"><b>{sec.open[k]}</b> {l}</span>{/each}</p>
      {#if pkgs}<Focus spec={pkgs} />{:else}<Calm>No package in the last scan has an open advisory.</Calm>{/if}{/if}
  {:else if !sbom}<p class="callout warn" role="status"><b>Unknown</b> No SBOM is attached to this image, so Pacto cannot tell which packages it carries. Unknown is never safe: the production gate waits for a person (unknown reason <span class="mono">noSbom</span>). {#if inferred}<a href={docsHref({ page: 'github-actions.md', anchor: 'scheduled-scans', about: 'how a release attaches its SBOM' }, frame.version)} target="_blank" rel="noopener">How a release attaches its SBOM<span class="visually-hidden"> (opens a new tab)</span></a>{:else}<a href="#/services/{encodeURIComponent(name)}/contract">Open its contract</a>{/if}</p>
    {#if inferred}<p class="more">Declare the service and let Pacto's CI step generate the SBOM on its next build, or point <span class="mono">publish.sbom</span> at your own.</p><div class="actions"><AgentPrompt spec={declare} /></div><!-- Declare it is the page header's action -->
    {:else}<p class="more">Let Pacto's CI step generate the SBOM on its next build, or point <span class="mono">publish.sbom</span> at your own.</p>{/if}
  {:else}<dl class="kvg"><dt>SBOM</dt><dd><Sw status="ok" word="present" /> {sbom.format}</dd><dt>packages</dt><dd>{fmt(sbom.packages)}</dd><dt>vulnerabilities</dt><dd><Sw status="unknown" word="unknown" /> Pacto could not read the scan of this image, so which advisories match its packages is unknown</dd></dl>{/if}
  {#if sbom?.licenses.length}<h3 class="h4">Licences <span class="more"><span {...figAttrs('sbom.licences', name)}><FactFig f={LF} /></span> in the SBOM</span></h3><ol class="bars hb">{#each lic8 as l (l.id)}<li><span>{l.id}</span><span class="bar"><i style="inline-size:{(l.n / licMax) * 100}%"></i></span><span class="v">{l.n}</span></li>{/each}{#if sbom.other}<li><span>other licences</span><span class="bar"><i style="inline-size:{Math.min(100, (sbom.other / licMax) * 100)}%;--bg:var(--c-text-3)"></i></span><span class="v">{sbom.other}</span></li>{/if}</ol>
    {#if sbom.licenses.length > 8}<PagedList items={sbom.licenses.slice(8)} key="lcp" per={16} label="other licences">{#snippet row(l)}<li><span class="k" title={l.id}>{l.id}</span><span>{l.n} packages</span><span></span><span></span></li>{/snippet}</PagedList>{/if}{/if}
  {#if !inferred}<div class="actions"><button type="button" class="btn" onclick={() => void copyText(cmd, `Copied ${cmd}: run it in the CI of ${name} on its merged commit`)}>Rescan in CI</button><span class="more">copies <code class="mono">{cmd}</code></span><AgentPrompt spec={rescan} /></div>{/if}
</Fold>
