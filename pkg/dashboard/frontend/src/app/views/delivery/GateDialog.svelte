<script lang="ts">
  // The mockup's gateDialog(): one gate on a step, its rule, where it is set, its rule per ladder and what waits at it. What
  // waits names the changes at the gate (Here now); the gate draws no state of its own beside them, as the mockup's. On a step
  // its title names the gate's kind (the mockup's "soak staging → production", "vuln audit → production"); readiness keeps its
  // minimum, the figure the step is judged by.
  import Gico from './Gico.svelte';
  import { edgeGate, type MapX } from './delivery.ts';
  import { plural } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import type { Gate, Rung } from '../../data/api/delivery.ts';
  let { X, g, r, from }: { X: MapX; g: Gate; r: Rung; from: string } = $props();
  const nm = (id: string) => X.rungs.find((x) => x.id === id)?.name || id;
  const k = $derived(X.rungs.indexOf(r));
  const here = $derived(X.toks.filter((t) => t.k === k && t.at === 'c' && (!from || t.from === from)));
  // the vulnerability gate's threshold and scan age, from the rule the server writes (vulns.ts vGatesOf reads it the same way)
  const sev = $derived(g.rule.match(/at or above (\w+)/)?.[1] ?? 'unknown');
  const age = $derived(g.rule.match(/no older than (\S+)/)?.[1] ?? '168h');
  const vSpec = $derived(promptOf({ kind: 'gate', name: `vulnerabilities into ${r.name}`, goal: `Explain why each change waits at the vulnerability gate into ${r.name}`, payoff: 'owners know whether to upgrade, record a VEX statement or ask for an exception', ev: [g.rule, ...here.map((t) => `${t.svc} ${t.ver}: waits at the gate`)], codes: ['VulnerabilityBlocksPromotion', 'VulnerabilityUnknown', 'ScanTooOld'], cmd: 'pacto delivery explain', mcp: 'pacto_delivery_explain, then pacto_fleet_affected', steps: ['Read each verdict with pacto_delivery_explain.', 'For a block, name the advisory and the fixed version with pacto_fleet_affected.', 'Report per change: upgrade, VEX statement or exception, and who decides.'] }));
  const per = $derived(from ? X.ladders.filter((l) => l.path.some((x, i) => i && l.path[i - 1] === from && x === r.id)) : []);
</script>

<h2 tabindex="-1" class="lm-dh"><Gico k={g.type} /> {from && g.type !== 'readiness' ? g.type : g.label} <span class="more">{from ? `${nm(from)} → ` : 'into '}{r.name}</span></h2><ul class="rows"><li><span class="t1">{g.rule || g.label}</span></li></ul><dl class="kvg"><dt>Set in</dt><dd>{g.stages ? `the ${plural(g.stages, 'Stage')} into ${r.name}` : `the Stages into ${r.name}`}</dd>{#if g.type === 'vuln'}<dt>Scans</dt><dd>Judged on the signed SBOM, scan and VEX statements attached to each image: a refusal is <span class="mono">VulnerabilityBlocksPromotion</span>; an image with no SBOM or a scan too old waits for a person (<span class="mono">VulnerabilityUnknown</span>, <span class="mono">ScanTooOld</span>). <a href="#/settings?open=security">Vulnerability settings</a></dd>{/if}{#if per.length}<dt>Per ladder</dt><dd>{#each per as l, i (l.id)}{#if i}<br>{/if}{l.name}: {edgeGate(X, r, from, l).map((x) => x.label).join(', ') || 'no gate'}{/each}</dd>{/if}<dt>Here now</dt><dd>{here.length ? here.map((t) => `${t.svc} ${t.ver}`).join(', ') : 'nothing'}</dd></dl>{#if g.type === 'vuln'}<h3 class="h4">Verdicts <span class="more">severity {sev}, scans within {age}</span></h3><ul class="rows vg-rows">{#each here as t (t.id)}<li><span class="t1"><a href="#/services/{encodeURIComponent(t.svc)}">{t.svc}</a> {t.ver}</span><span class="s">{t.why}</span></li>{:else}<li class="more">Nothing waits at this gate.</li>{/each}</ul>{/if}<div class="actions">{#if g.type === 'vuln'}<a class="btn" href="#/vulnerabilities">Open vulnerabilities</a><AgentPrompt spec={vSpec} />{/if}<button type="button" class="btn" data-dclose="1">Close</button></div>
