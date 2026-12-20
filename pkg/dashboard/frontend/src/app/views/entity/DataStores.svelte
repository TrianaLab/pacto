<script lang="ts">
  // A service's data stores (#452 Lane M item 9; M11): each database, cache or bucket with the backup attached to it, listed
  // here once and never under Uses. Each configuration of its current revision that claims an offering
  // holding state, with its backup status, linking to the box's own page, where backups are read, run and restored. The
  // section always shows: a service with none says so and offers Add. It has no Restore of its own: the box's page holds it.
  import { untrack } from 'svelte';
  import { storesOf, boxHref, type Store } from '../../data/api/databox.ts';
  import { addDataHref } from '../../kit/kit.ts';

  // add: may the person change the service (Add opens its builder); given: the stores the page already read (null: still
  // reading, 'unread': Pacto could not read them, undefined: read them here)
  let { svc, add = false, given }: { svc: string; add?: boolean; given?: Store[] | 'unread' | null } = $props();
  // null: still reading; 'unread': Pacto could not read the current revision, so what it stores is unknown
  let read = $state<Store[] | 'unread' | null>(null);
  $effect(() => { if (given !== undefined) return; const s = svc; untrack(() => void storesOf(s).catch(() => null).then((r) => { if (s === svc) read = r ?? 'unread'; })); });
  const rows = $derived(given !== undefined ? given : read);
  const glyph = (t: Store['tone']) => (t === 'ok' ? '✓' : t === 'err' ? '✕' : '○');
  const addHref = $derived(addDataHref(svc));
</script>

<section class="sec" aria-labelledby="s-data-h" data-svc-data={Array.isArray(rows) ? rows.length : undefined}><h2 class="h4" id="s-data-h">Data <span class="more">{Array.isArray(rows) ? rows.length : ''}</span>{#if add}{' '}<a class="linkb" href={addHref} data-svc-data-add="1" title="Add a database, a cache or a bucket to {svc} in its builder">Add data</a>{/if}</h2>
  {#if rows === null}<p class="more" role="status">Reading what {svc} stores…</p>
  {:else if rows === 'unread'}<p class="more" data-svc-data-unread>Pacto could not read the current revision of {svc}, so what it stores is unknown.</p>
  {:else if !rows.length}<p class="more" data-svc-nodata>This service has no database yet.{#if add} Add one, and its backup, with Add data.{/if}</p>
  {:else}<ul class="rows">{#each rows as r (r.name)}{@const on = [...new Set([...(r.attached ?? []).map((x) => x.name), ...(r.backup ? [r.backup.name] : [])])]}<li data-svc-box={r.name}><a class="t1" href={boxHref(svc, r.name)}>{r.name}</a><span class="s">{#if r.offering}<a href="#/offerings/{encodeURIComponent(r.offering)}" title="The offering it comes from">the {r.offering} offering</a>{/if}{on.length ? ` · with ${on.join(', ')}` : ''}</span><span class="r">{#if (r.envs ?? []).length > 1}{#each r.envs ?? [] as e, i (e.env)}{i ? ' · ' : ''}<span data-svc-box-env={e.env}><span class="g g-{e.tone}" aria-hidden="true">{glyph(e.tone)}</span> {e.env}: {e.status}</span>{/each}{:else}<span class="g g-{r.tone}" aria-hidden="true">{glyph(r.tone)}</span> {r.envs?.[0] ? `${r.envs[0].env}: ` : ''}{r.status}{/if}</span></li>{/each}</ul>{/if}
</section>
