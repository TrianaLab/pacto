<script lang="ts">
  // A service's data stores (#452 Lane M item 9): each configuration of its current revision that claims an offering
  // holding state, with its backup status, linking to the box's own page, where backups are read, run and restored. The
  // section always shows: a service with none says so and offers Add, and a box with a backup offers Restore…, which
  // opens the box's page (the backup or time choice and the confirmation stay delivery operations there).
  import { untrack } from 'svelte';
  import { api } from '../../../lib/api.ts';
  import { boxesOf } from '../../data/api/databox.ts';
  import { familyOf } from '../../data/api/offerings.ts';
  import { withQ } from '../../kit/kit.ts';

  // add: may the person change the service (Add opens its builder); restore: the address asked for Restore (?restore=1)
  let { svc, add = false, restore = false }: { svc: string; add?: boolean; restore?: boolean } = $props();
  const DATA = ['relational', 'keyValue', 'object', 'queue', 'volume', 'block'];
  type Row = { name: string; offering: string; status: string; tone: 'ok' | 'err' | 'wait'; backed: boolean };
  // null: still reading; 'unread': Pacto could not read the current revision, so what it stores is unknown
  let rows = $state<Row[] | 'unread' | null>(null);
  let sec = $state<HTMLElement>();
  $effect(() => { const s = svc; untrack(() => void read(s)); });
  async function read(s: string) {
    const cfgs = await boxesOf(s);
    if (!cfgs) { rows = 'unread'; return; }
    // each offering looked up by its name, never off the catalog's first page
    const fams = new Map(await Promise.all([...new Set(cfgs.map((c) => c.offering))].map(async (o) => [o, await familyOf(o)] as const)));
    const data = cfgs.filter((c) => DATA.includes(fams.get(c.offering) ?? ''));
    rows = await Promise.all(data.map(async (c): Promise<Row> => {
      const b = await api.fleetBackups(s, c.name).catch(() => null);
      const r = b?.runs?.[0];
      return { name: c.name, offering: c.offering, backed: !!b?.policy && !!b.restore?.length, ...(!b?.policy ? { status: 'no backup', tone: 'wait' as const } : !r ? { status: 'backup policy, no run yet', tone: 'wait' as const } : r.status === 'succeeded' ? { status: `backed up ${new Date(r.at ?? '').toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })}`, tone: 'ok' as const } : { status: 'last backup failed', tone: 'err' as const }) };
    }));
  }
  // ?restore=1 (the palette's Restore a database): the section comes into view, its first Restore… focused
  $effect(() => { if (restore && sec && Array.isArray(rows)) untrack(() => { sec!.scrollIntoView({ block: 'center' }); sec!.querySelector<HTMLElement>('[data-svc-restore]')?.focus(); }); });
  const addHref = $derived(withQ(`#/services/${encodeURIComponent(svc)}`, { edit: '1', find: 'database' }));
  const boxHref = (n: string) => `#/services/${encodeURIComponent(svc)}/data/${encodeURIComponent(n)}`;
</script>

<section class="sec" aria-labelledby="s-data-h" data-svc-data={Array.isArray(rows) ? rows.length : undefined} bind:this={sec}><h2 class="h4" id="s-data-h">Data <span class="more">{Array.isArray(rows) ? rows.length : ''}</span>{#if add}{' '}<a class="btn sm" href={addHref} data-svc-data-add="1" title="Add a database, a cache or a bucket to {svc} in its builder">Add</a>{/if}</h2>
  {#if rows === null}<p class="more" role="status">Reading what {svc} stores…</p>
  {:else if rows === 'unread'}<p class="more" data-svc-data-unread>Pacto could not read the current revision of {svc}, so what it stores is unknown.</p>
  {:else if !rows.length}<p class="more" data-svc-nodata>This service has no database yet.{#if add} Add one, and its backup, with Add.{/if}</p>
  {:else}<ul class="rows">{#each rows as r (r.name)}<li data-svc-box={r.name}><a class="t1" href={boxHref(r.name)}>{r.name}</a><span class="s">{r.offering}</span><span class="r"><span class="g g-{r.tone}" aria-hidden="true">{r.tone === 'ok' ? '✓' : r.tone === 'err' ? '✕' : '○'}</span> {r.status}{#if r.backed}{' '}<a class="btn sm" href={boxHref(r.name)} data-svc-restore={r.name} title="Pick a backup or a point in time, then confirm: it runs as a delivery operation">Restore…</a>{/if}</span></li>{/each}</ul>{/if}
</section>
