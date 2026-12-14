<script lang="ts">
  // A service's data stores (#452 Lane M item 9): each configuration of its current revision that claims an offering
  // holding state, with its backup status, linking to the box's own page, where backups are read, run and restored. The
  // service's page has no restore of its own.
  import { untrack } from 'svelte';
  import { api } from '../../../lib/api.ts';
  import { boxesOf } from '../../data/api/databox.ts';
  import { catalog } from '../../data/api/offerings.ts';

  let { svc }: { svc: string } = $props();
  const DATA = ['relational', 'keyValue', 'object', 'queue', 'volume', 'block'];
  type Row = { name: string; offering: string; status: string; tone: 'ok' | 'err' | 'wait' };
  let rows = $state<Row[] | null>(null);
  $effect(() => { const s = svc; untrack(() => void read(s)); });
  async function read(s: string) {
    const [cfgs, cat] = await Promise.all([boxesOf(s), catalog().catch(() => null)]);
    const data = (cfgs ?? []).filter((c) => DATA.includes(cat?.offerings.find((o) => o.n === c.offering)?.fam ?? ''));
    rows = await Promise.all(data.map(async (c): Promise<Row> => {
      const b = await api.fleetBackups(s, c.name).catch(() => null);
      const r = b?.runs?.[0];
      return { name: c.name, offering: c.offering, ...(!b?.policy ? { status: 'no backup', tone: 'wait' as const } : !r ? { status: 'backup policy, no run yet', tone: 'wait' as const } : r.status === 'succeeded' ? { status: `backed up ${new Date(r.at ?? '').toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })}`, tone: 'ok' as const } : { status: 'last backup failed', tone: 'err' as const }) };
    }));
  }
</script>

{#if rows?.length}<section class="sec" aria-labelledby="s-data-h" data-svc-data="1"><h2 class="h4" id="s-data-h">Data stores <span class="more">{rows.length}</span></h2>
  <ul class="rows">{#each rows as r (r.name)}<li data-svc-box={r.name}><a class="t1" href="#/services/{encodeURIComponent(svc)}/data/{encodeURIComponent(r.name)}">{r.name}</a><span class="s">{r.offering}</span><span class="r"><span class="g g-{r.tone}" aria-hidden="true">{r.tone === 'ok' ? '✓' : r.tone === 'err' ? '✕' : '○'}</span> {r.status}</span></li>{/each}</ul></section>{/if}
