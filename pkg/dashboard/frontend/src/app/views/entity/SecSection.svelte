<script lang="ts">
  import FactList from '../../kit/FactList.svelte';
  import { countedRow } from '../../data/factRows.ts';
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
  import { toneOf } from '../../data/states.ts';
  import { copyText } from '../../ui.svelte.ts';
  import { promptOf, promptCtx } from '../../kit/prompts.ts';
  import { scanAge, secState } from '../../data/shell/entity.ts';
  import { SECW } from '../../kit/vocab.ts';
  import { localStamp, withQ, q } from '../../kit/kit.ts';
  import { docsHref } from '../../kit/docs.ts';
  import { frame } from '../../data/frame.svelte.ts';
  import Focus, { type FocusSpec } from '../../kit/Focus.svelte';
  import Identifier from '../../kit/Identifier.svelte';
  import type { Prov, Security } from '../../data/shell/entity.ts';
  let { name, sbom, sec = null, inferred = false }: { name: string; sbom: Prov['sbom']; sec?: Security | null; inferred?: boolean } = $props();
  const SEV = ['critical', 'high', 'medium', 'low', 'unknown'] as const;
  const counts = $derived(sec ? SEV.filter((k) => sec!.open[k]).map((k) => `${fmt(sec!.open[k])} ${k === 'unknown' ? 'of unknown severity' : k}`).join(', ') : '');
  const scan = $derived(sec?.lastScan ? `last scan ${localStamp(sec.lastScan)}${sec.scanner ? ` by ${sec.scanner}` : ''}` : '');
  const vulnWord = $derived(!sec ? 'vulnerabilities unknown' : secState(sec) !== 'scanned' ? `vulnerabilities unknown (${sec.reason || 'no reason given'})` : counts || 'no open vulnerabilities');
  const summary = $derived(sec && secState(sec) === 'no-sbom' ? 'Unknown: no SBOM'
    : [sec?.format || sbom ? `SBOM ${sec?.format || sbom?.format}` : '', sec ? plural(sec.packages, 'package') : sbom ? (sbom.packages != null ? plural(sbom.packages, 'package') : 'packages unknown') : '', vulnWord, scan].filter(Boolean).join(' · '));
  // the VSEV strip and VTONE_D diagram tones: severity as colour
  const VSEV = [['critical', 'Critical'], ['high', 'High'], ['medium', 'Medium'], ['low', 'Low']] as const;
  // an advisory's severity as its tone, the server's (pkg/facts States advisory.severity, RC06)
  const VT = (sev: string) => toneOf('advisory.severity', sev);
  const vHref = (id: string) => withQ('#/vulnerabilities/' + encodeURIComponent(id), {});
  const pkgs: FocusSpec | null = $derived(sec?.findings.length ? { center: { label: name, sub: `${plural(sec.packages, 'package')} · ${sec.format || sbom?.format || 'SBOM'}`, tone: VT(sec.findings[0].sev), ent: 'svc:' + name }, rt: 'Packages with an advisory',
    right: sec.findings.map((f) => ({ label: `${f.pkg || 'unknown package'} ${f.version}`.trim(), sub: `${f.id} · ${f.fix ? `fixed in ${f.fix}` : 'no fix yet'}`, tone: VT(f.sev), href: vHref(f.id), edge: { label: f.sev, tone: VT(f.sev), href: vHref(f.id) } })) } : null);
  const cmd = SECW.rescan;
  // RC12: the bars are the served sbom.licences rows ('<licence>: <count>'), the answer the heading counts
  const LF = $derived(fact('sbom.licences', { object: name }));
  const excHref = $derived(withQ('#/', { show: 'all', lens: 'security', exc: name }));
  const opened = $derived(!!(q().get('sec') || q().get('lcp')));
  const rescan = $derived(promptOf({ kind: 'scan', name, goal: `Rescan ${name} for vulnerabilities in CI`, ev: [sbom ? `${sbom.format} · ${sbom.packages} packages` : 'no SBOM attached'], codes: sbom ? [] : ['SBOMNotProduced'], cmd, mcp: 'pacto_fleet_get', steps: [`Run ${cmd} in the CI of ${name} on its merged commit: it scans the published SBOM again and attaches a fresh signed scan, with no new publish (pacto ci --publish only when the SBOM itself must change).`, 'Report the packages with an advisory; a person decides an exception.'] }));
  const declare = $derived(promptOf({ kind: 'scan', name, goal: `Get an SBOM for ${name}`, ev: ['no contract describes it, so no SBOM is attached'], codes: [], cmd: `pacto block plan service --start workload:${name}`, mcp: 'pacto_fleet_explain', steps: ['Draft the contract from what runs.', 'A person declares it; pacto ci then generates and attaches the SBOM on the next build.'] }));
</script>

<Fold id="s-sec" title="Security" summary={sbom || sec ? summary : 'Unknown: no SBOM'} open={opened}>
  {#if sec && secState(sec) !== 'no-sbom'}<dl class="kvg"><dt>SBOM</dt><dd><Sw status="ok" word="present" /> {sec.format || sbom?.format || 'unknown format'}{#if sec.sbomRef} · <Identifier full={sec.sbomRef} shown={sec.sbomRef.length > 36 ? sec.sbomRef.slice(0, 34) + '…' : sec.sbomRef} />{/if}</dd><dt>packages</dt><dd>{fmt(sec.packages)}</dd>{#if sec.lastScan}<dt>last scan</dt><dd><Sw status={scanTone(sec.status)} word={localStamp(sec.lastScan)} />{scanAge(sec.lastScan, promptCtx.asOf) ? `, ${scanAge(sec.lastScan, promptCtx.asOf)}` : ''}{sec.scanner ? ` by ${sec.scanner}` : ''}{sec.reason === 'scanTooOld' ? ' ' : ''}{#if sec.reason === 'scanTooOld'}<span class="mono">ScanTooOld</span>{/if}</dd>{/if}<dt>vulnerabilities</dt><dd>{#if secState(sec) !== 'scanned'}<Sw status="unknown" word="unknown" /> <span class="mono">{sec.reason}</span>: never safe, the production gate waits for a person{:else if counts}<Sw status={sec.open.critical || sec.open.high ? 'err' : 'warn'} word={counts} />{:else}<Sw status="ok" word="no open vulnerabilities" />{/if}{#if sec.notAffected}{' · '}{fmt(sec.notAffected)} not affected (VEX){/if}{#if sec.exceptions}{' · '}<a href={excHref} data-secexc>{fmt(sec.exceptions)} {SECW.covered}</a>{/if}{#if sec.version}{' · '}revision {sec.version}{/if}</dd></dl>
    {#if secState(sec) === 'scanned'}<h3 class="h4">Open vulnerabilities <span class="more">by severity{sec.notAffected ? ' · some not affected (VEX)' : ''}</span></h3><p class="sev-strip" role="img" aria-label={VSEV.map(([k, l]) => `${l} ${sec!.open[k]}`).join(', ')}>{#each VSEV as [k, l] (k)}<span class="sev-c sev-{k}{sec.open[k] ? '' : ' zero'}"><b>{sec.open[k]}</b> {l}</span>{/each}</p>
      {#if pkgs}<Focus spec={pkgs} />{:else}<Calm>No package in the last scan has an open advisory.</Calm>{/if}{/if}
  {:else if !sbom}<p class="callout warn" role="status"><b>Unknown</b> No SBOM is attached to this image, so Pacto cannot tell which packages it carries. Unknown is never safe: the production gate waits for a person (unknown reason <span class="mono">noSbom</span>). {#if inferred}<a href={docsHref({ page: 'github-actions.md', anchor: 'scheduled-scans', about: 'how a release attaches its SBOM' }, frame.docs)} target="_blank" rel="noopener">How a release attaches its SBOM<span class="visually-hidden"> (opens a new tab)</span></a>{:else}<a href="#/services/{encodeURIComponent(name)}/contract">Open its contract</a>{/if}</p>
    {#if inferred}<p class="more">Declare the service and let Pacto's CI step generate the SBOM on its next build, or point <span class="mono">publish.sbom</span> at your own.</p><div class="actions"><AgentPrompt spec={declare} /></div><!-- Declare it is the page header's action -->
    {:else}<p class="more">Let Pacto's CI step generate the SBOM on its next build, or point <span class="mono">publish.sbom</span> at your own.</p>{/if}
  {:else}<dl class="kvg"><dt>SBOM</dt><dd><Sw status="ok" word="present" /> {sbom.format}</dd><dt>packages</dt><dd>{fmt(sbom.packages)}</dd><dt>vulnerabilities</dt><dd><Sw status="unknown" word="unknown" /> Pacto could not read the scan of this image, so which advisories match its packages is unknown</dd></dl>{/if}
  {#if sbom?.licenses.length}<h3 class="h4">Licences <span class="more"><span {...figAttrs('sbom.licences', name)}><FactFig f={LF} /></span> in the SBOM</span></h3><FactList k="sbom.licences" at={{ object: name }} per={8} page="lcp" label="the licences in the SBOM of {name}">{#snippet list(rows)}{@const ls = rows.map(countedRow)}{@const top = Math.max(1, ...ls.flatMap((l) => (l.n == null ? [] : [l.n])))}<ol class="bars hb">{#each ls as l (l.id)}<li><span>{l.id}</span><span class="bar">{#if l.n != null}<i style="inline-size:{(l.n / top) * 100}%"></i>{/if}</span><span class="v">{l.n ?? 'unknown'}</span></li>{/each}</ol>{/snippet}</FactList>{/if}
  {#if !inferred}<div class="actions"><button type="button" class="btn" onclick={() => void copyText(cmd, `Copied ${cmd}: run it in the CI of ${name} on its merged commit`)}>Rescan in CI</button><span class="more">copies <code class="mono">{cmd}</code></span><AgentPrompt spec={rescan} /></div>{/if}
</Fold>
