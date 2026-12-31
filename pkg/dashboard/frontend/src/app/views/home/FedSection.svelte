<script lang="ts">
  import { figAttrs } from '../../data/figures.ts';
  import Sw from '../../kit/Sw.svelte';
  import Fold from '../../kit/Fold.svelte';
  // fedSection(): installations are the top grouping when Home shows everything (installation › domain ›
  // service): this one (its match is Metrics'), then each child installation it reads (fleet-status) with its services and asOf.
  // A child that does not answer is Unknown as of its last read, never fine. Each child opens its one card in Data sources.
  import { fmt, plural, asOfText, detailHref } from '../../kit/kit.ts';
  import type { FleetMapAnswer } from '../../data/shell/types.ts';
  import type { HomeExtra } from '../../data/shell/home.ts';
  import { isSpecial } from '../../../lib/fleetMap/lens';
  import { knownTone } from '../../data/status.ts';
  let { map, name, group, kids = null }: { map: FleetMapAnswer; name: string; group: string; kids?: HomeExtra['installations'] } = $props();
  const doms = $derived(group === 'domain' ? [...(map.groups ?? [])].filter((g) => !isSpecial(g)).sort((a, b) => b.services - a.services).slice(0, 4) : []);
  const pct = $derived(map.match?.percent);
</script>

<section class="fed" id="fed" aria-labelledby="fed-h"><h2 id="fed-h" class="h4">Installations</h2><ul class="fed-chips"><li class="fed-c{pct == null ? ' unk' : ''}"><b>{name}</b> <span class="more">this one</span> <Sw status={pct != null ? 'ok' : 'unknown'} word={pct != null ? 'answers' : 'nothing to match yet'} /></li>{#each kids ?? [] as k (k.name)}<li class="fed-c{k.ok ? '' : ' unk'}"><a href="#/build/path/sources?focus={encodeURIComponent('src:fed:' + k.name)}" data-fedcard={k.name}><b>{k.name}</b></a> <span class="more">child</span> <span {...(k.ok ? { ...figAttrs('fleet.status', k.name), 'data-fig-value': k.total } : {})}><Sw status={knownTone(k.ok)} word={k.ok ? plural(k.total, 'service') : `Unknown${k.asOf ? ` · as of ${asOfText(k.asOf)}` : ''}`} /></span></li>{/each}</ul>{#if doms.length || kids?.length}<Fold title="installation › domain › service" summary="each installation and its domains"><ul class="rows">{#if doms.length}<li><span class="t1"><b>{name}</b></span><span class="s">{#each doms as d, i (d.key)}{i ? ', ' : ''}<a href={detailHref('dom', d.key)}>{d.label || d.key}</a> ({fmt(d.services)}){/each}</span></li>{/if}{#each kids ?? [] as k (k.name)}<li><span class="t1"><b>{k.name}</b></span><span class="s">{#each k.doms as [dm, n], i (dm)}{i ? ', ' : ''}{dm} ({fmt(n)}){/each}</span></li>{/each}</ul></Fold>{/if}</section>
