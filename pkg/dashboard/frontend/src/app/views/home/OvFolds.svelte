<script lang="ts">
  // The mockup's ovFolds(): everything the list pages showed, one click away and closed by default: who needs someone
  // in this view, the repositories (the repository kind arrives with 508-S9) and the outside systems and who owns them.
  // ?fold=externals|repos|needs opens its fold, as the old list addresses land here.
  import ProbRows from '../../kit/ProbRows.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { fmt, plural, withQ, pathOf } from '../../kit/kit.ts';
  import { SCOPE, scopeLabel } from '../../kit/scope.ts';
  import { problemsOf, type HomeExtra } from '../../data/api/home.ts';
  import type { ProductAttentionList } from '../../../lib/api.ts';
  type Item = NonNullable<ProductAttentionList['items']>[number];
  let { items, externals, group, hash }: { items: Item[]; externals: HomeExtra['externals']; group: string; hash: string } = $props();
  const p = $derived((void hash, new URLSearchParams(location.hash.split('?')[1] || '')));
  const fo = $derived(p.get('fold'));
  const probs = $derived(problemsOf(items));
  const LENS_L: Record<string, string> = { problems: 'services that need someone', inferred: 'inferred services', linked: 'running with no Pacto object', unowned: 'services with no owner' };
  const ext = $derived(externals?.rows ?? []);
  const unclaimed = $derived(ext.filter((e) => e.unclaimed).length);
  const maxC = $derived(Math.max(1, ...ext.map((e) => e.consumers)));
</script>

<div id="ov-folds"><p class="more ov-scope">{(void hash, scopeLabel())}{#if (void hash, SCOPE.get()) !== 'fleet'} · <a href={withQ(pathOf(), { show: 'all' })} data-scopeto="fleet">show the whole fleet</a>{/if}</p>
  <details class="fold" id="ov-needs" open={fo === 'needs' || p.get('lens') === 'problems'}><summary><b>Needs someone</b><span class="more">{fmt(probs.length)} services in this view</span></summary><div class="fold-b"><ProbRows list={probs} opts={{ max: 7, label: 'Services that need someone', moreHref: withQ(pathOf(), { lens: 'problems', table: '1' }), empty: 'Nothing in this view needs someone.' }} /><p class="more">Lenses: {#each Object.entries(LENS_L) as [k, l], i (k)}{i ? ' · ' : ''}<a href={withQ(pathOf(), { lens: p.get('lens') === k ? '' : k })} aria-current={p.get('lens') === k ? 'true' : undefined}>{l}</a>{/each}</p></div></details>
  <details class="fold" id="ov-repos" open={fo === 'repos' || !!p.get('rf')}><summary><b>Repositories</b><span class="more">arrive with 508-S9</span></summary><div class="fold-b"><Fig question="Which repositories publish contracts, and is their CI connected?" answer="Repositories arrive with the repository kind (508-S9)." key={false}><p class="empty">Pacto does not read repositories as their own kind yet, so which repositories publish contracts and run Pacto in CI is unknown.</p></Fig></div></details>
  <details class="fold" id="ov-ext" open={fo === 'externals' || !!p.get('owner')}><summary><b>External systems</b><span class="more">{#if externals}{plural(externals.total, 'outside system')} and who owns them{:else}unknown{/if}</span></summary><div class="fold-b"><Fig question="Which outside systems do the services depend on, and who owns them?" answer={externals ? `${fmt(externals.total)} external systems; disc size is the number of consumers. ${fmt(unclaimed)} of these have no owner.` : 'Pacto could not read the external systems, so they are unknown.'} long>{#if ext.length}<div class="constel"><section class="cgrp"><div class="cdots">{#each ext as e (e.key)}<a class="cdot{e.unclaimed ? ' unc' : ''}" data-ent="ext:{e.label}" href={e.href} style="--s:{Math.round(56 + (e.consumers / maxC) * 48)}px" title="{e.label}: {plural(e.consumers, 'consumer')}, {e.unclaimed ? 'unclaimed' : `owned by ${e.owner}`}"><span class="disc"><span>{fmt(e.consumers)}</span></span><span class="cn"><bdi>{e.label}</bdi></span>{#if e.unclaimed}<span class="cu">Unclaimed</span>{/if}</a>{/each}</div></section></div>{#if externals && externals.total > ext.length}<p class="more">{fmt(externals.total - ext.length)} more, with fewer consumers.</p>{/if}{:else if externals}<p class="calm">No service depends on an outside system Pacto knows.</p>{/if}</Fig><Cli s="pacto fleet search --kind external" mcp="pacto_fleet_search" /></div></details>
  <Cli s="pacto fleet search --group-by {group === 'env' ? 'environment' : group}" mcp="pacto_fleet_search" />
</div>
