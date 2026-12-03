<script lang="ts">
  // The mockup's gateDialog(): one gate on a step, its rule, where it is set, its rule per ladder and what waits at it.
  import Gico from './Gico.svelte';
  import { edgeGate, type MapX } from './delivery.ts';
  import { plural } from '../../kit/kit.ts';
  import type { Gate, Rung } from '../../data/api/delivery.ts';
  let { X, g, r, from }: { X: MapX; g: Gate; r: Rung; from: string } = $props();
  const nm = (id: string) => X.rungs.find((x) => x.id === id)?.name || id;
  const k = $derived(X.rungs.indexOf(r));
  const here = $derived(X.toks.filter((t) => t.k === k && t.at === 'c' && (!from || t.from === from)));
  const per = $derived(from ? X.ladders.filter((l) => l.path.some((x, i) => i && l.path[i - 1] === from && x === r.id)) : []);
  const STATE: Record<string, string> = { clear: 'clear: nothing on this step waits on it', holding: 'holding a change on this step', unknown: 'unknown: a change\'s verdict on it is unknown, never counted as passed' };
</script>

<h2 tabindex="-1" class="lm-dh"><Gico k={g.type} /> {g.label} <span class="more">{from ? `${nm(from)} → ` : 'into '}{r.name}</span></h2><ul class="rows"><li><span class="t1">{g.rule || g.label}</span></li></ul><dl class="kvg"><dt>Set in</dt><dd>{g.stages ? `the ${plural(g.stages, 'Stage')} into ${r.name}` : `the Stages into ${r.name}`}</dd><dt>State</dt><dd>{STATE[g.state] ?? g.state}</dd>{#if g.type === 'vuln'}<dt>Scans</dt><dd>Judged on the signed SBOM, scan and VEX statements attached to each image: a refusal is <span class="mono">VulnerabilityBlocksPromotion</span>; an image with no SBOM or a scan too old waits for a person (<span class="mono">VulnerabilityUnknown</span>, <span class="mono">ScanTooOld</span>). <a href="#/settings?open=security">Vulnerability settings</a></dd>{/if}{#if per.length > 1}<dt>Per ladder</dt><dd>{#each per as l, i (l.id)}{#if i}<br>{/if}{l.name}: {edgeGate(X, r, from, l).map((x) => x.label).join(', ') || 'no gate'}{/each}</dd>{/if}<dt>Here now</dt><dd>{here.length ? here.map((t) => `${t.svc} ${t.ver}`).join(', ') : 'nothing'}</dd></dl><div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>
