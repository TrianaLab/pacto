<script lang="ts">
  // The mockup's fedSection(): installations are the top grouping when Home shows everything (installation › domain ›
  // service). This dashboard reads its own installation; child installations arrive with federation (515-S14).
  import { fmt } from '../../kit/kit.ts';
  import type { FleetMapAnswer } from '../../../lib/api.ts';
  import { isSpecial } from '../../../lib/fleetMap/lens';
  let { map, name, group }: { map: FleetMapAnswer; name: string; group: string } = $props();
  const doms = $derived(group === 'domain' ? [...(map.groups ?? [])].filter((g) => !isSpecial(g)).sort((a, b) => b.services - a.services).slice(0, 4) : []);
  const pct = $derived(map.match?.percent);
</script>

<section class="fed" id="fed" aria-labelledby="fed-h"><h2 id="fed-h" class="h4">Installations</h2><ul class="fed-chips"><li class="fed-c{pct == null ? ' unk' : ''}"><b>{name}</b> <span class="more">this one</span> {#if pct != null}<span class="stw"><span class="g g-ok">✓</span>match {pct}%</span>{:else}<span class="stw"><span class="g g-unknown">?</span>Unknown</span>{/if}<span class="tag dash" title="Child installations arrive with federation (515-S14)">children arrive with 515-S14</span></li></ul>{#if doms.length}<details class="fold"><summary><b>installation › domain › service</b><span class="more">each installation and its domains</span></summary><div class="fold-b"><ul class="rows"><li><span class="t1"><b>{name}</b></span><span class="s">{#each doms as d, i (d.key)}{i ? ', ' : ''}<a href="#/domains/{encodeURIComponent(d.label || d.key)}">{d.label || d.key}</a> ({fmt(d.services)}){/each}</span></li></ul></div></details>{/if}</section>
