<script lang="ts">
  // The mockup's viewOwners: teams sized by the services they own, framed by domain once the server nests them, with
  // their errors and warnings. A nested answer carries no per-team findings, so those cells read unknown.
  import PageHeader from '../../PageHeader.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Treemap from '../../kit/Treemap.svelte';
  import TreemapN from '../../kit/TreemapN.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table from '../../kit/Table.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { plural, fmt, detailHref, q } from '../../kit/kit.ts';
  import type { OwnersModel, GroupRow } from '../../data/api/entity.ts';
  let { m }: { m: OwnersModel } = $props();
  const named = (r: GroupRow) => r.kind === 'team';
  // a special group has no page: the unowned one opens Home's unowned lens, an unknown owner Home's teams
  const tile = (r: GroupRow) => ({ v: r.n, name: r.kind === 'unowned' ? 'No owner declared' : r.name, sub: plural(r.n, 'service'), err: r.err, warn: r.warn, cls: r.kind === 'unowned' ? 'unowned' : '', href: named(r) ? detailHref('team', r.name) : r.kind === 'unowned' ? detailHref('team', '') : '#/?group=team', ent: named(r) ? 'team:' + r.name : undefined, tip: `${r.name}: ${r.n} services${r.err != null ? `, ${r.err} errors` : ''}` });
  const owners = $derived(m.rows.filter(named).length);
  const top = $derived(m.rows.filter((r) => named(r) && r.err).sort((a, b) => (b.err ?? 0) - (a.err ?? 0)).slice(0, 5));
  const rows = $derived(m.rows.slice().sort((a, b) => (b.err ?? 0) - (a.err ?? 0) || b.n - a.n));
  const unk = (n?: number) => (n == null ? 'unknown' : fmt(n));
</script>

<PageHeader title="Owners" n={plural(owners, 'owner')} asOf={m.meta.asOf} />
<Fig question="Who owns what, and where does the load fall?" answer="Teams sized by the services they own{m.nested ? ', framed by domain' : ''}, with their errors and warnings.{m.unowned ? ` ${fmt(m.unowned)} services declare no owner: the hatched tile.` : ''} Select a team to light up its services, domains and offerings everywhere.">
  {#if m.nested}<TreemapN groups={m.frames.map((f) => ({ name: f.name, href: detailHref('dom', f.name), ent: 'dom:' + f.name, items: f.items.map(tile) }))} label="Teams by number of services, framed by domain" />
  {:else}<Treemap items={m.rows.map(tile)} label="Teams by number of services" />{/if}
  {#if top.length}<div class="ofoot"><b>Most errors</b><span class="chips">{#each top as r (r.key)}<a class="chipl" href={detailHref('team', r.name)} data-ent="team:{r.name}"><span class="g g-err">✕</span>{r.err} · {r.name}</a>{/each}</span></div>{/if}
</Fig>
<Tv n="{rows.length} rows"><Table cols={[{ l: 'Owner', w: '30%', v: (r) => r.name }, { l: 'Services', w: '7rem', num: true, v: (r) => fmt(r.n) }, { l: 'Errors', w: '7rem', num: true, v: (r) => unk(r.err) }, { l: 'Warnings', w: '7rem', num: true, v: (r) => unk(r.warn) }, { l: 'Domains', w: '30%', v: (r) => r.doms.join(', ') }]} {rows} page={+(q().get('page') ?? '') || 1} label="Owners" /></Tv>
<Cli s="pacto fleet map --group-by team" mcp="pacto_fleet_map" />
