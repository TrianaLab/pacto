<script lang="ts">
  import Waiting from '../../kit/Waiting.svelte';
  // A service's data stores (#452 Lane M item 9; M11): each database, cache or bucket with the backup attached to it, listed
  // here once and never under Uses. Each configuration of its current revision that claims an offering
  // holding state, with its backup status, linking to the box's own page, where backups are read, run and restored. The
  // section always shows: a service with none says so and offers Add. It has no Restore of its own: the box's page holds it.
  import { untrack } from 'svelte';
  import { fact } from '../../data/fact.svelte.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import Act from '../../kit/Act.svelte';
  import { storesOf, boxHref, statusLine, backupFindings, type Store } from '../../data/shell/entity.ts';
  import { figAttrs } from '../../data/figures.ts';
  import { addDataHref, plural, toneGlyph, detailHref } from '../../kit/kit.ts';
  import type { Claim } from '../../data/shell/entity.ts';
  import { claimSaid } from '../../data/status.ts';
  import { requestResultHref } from '../../data/shell/entity.ts';

  // add: may the person change the service (Add opens its builder); given: the stores the page already read (null: still
  // reading, 'unread': Pacto could not read them, undefined: read them here); order: its environments in ladder order
  // claimed (U08): the data offerings the service claims that its current revision names no configuration of, listed here
  // too, so the section and Uses read the same claims
  let { svc, team = '', add = false, given, order = [], claimed = [] }: { svc: string; team?: string; add?: boolean; given?: Store[] | 'unread' | null; order?: readonly string[]; claimed?: readonly Claim[] } = $props();
  // null: still reading; 'unread': Pacto could not read the current revision, so what it stores is unknown
  let read = $state<Store[] | 'unread' | null>(null);
  $effect(() => { if (given !== undefined) return; const s = svc; let on = true; untrack(() => void storesOf(s).catch(() => null).then((r) => { if (on) read = r ?? 'unread'; })); return () => { on = false; }; });
  const rows = $derived(given !== undefined ? given : read);
  const addHref = $derived(addDataHref(svc));
</script>

<section class="sec" aria-labelledby="s-data-h" data-svc-data={Array.isArray(rows) ? rows.length + claimed.length : undefined}><h2 class="h4" id="s-data-h">Data {#if add}{' '}<Act action={{ owner: team || '\u0000', verb: 'request', what: `a data store of ${svc}` }} class="linkb" href={addHref} data-svc-data-add="1" title="Add a database, a cache or a bucket to {svc} in its builder">Add a data store</Act>{/if}</h2>
  {#if rows === null}<Waiting say="Reading what {svc} stores…" />
  {:else if rows === 'unread'}<p class="more" data-svc-data-unread>Pacto could not read the current revision of {svc}, so what it stores is unknown.</p>
  {:else if !rows.length && !claimed.length}<p class="more" data-svc-nodata>This service has no database yet.{#if add}{' '}Add one with Add a data store above, then attach a backup to it.{/if}</p>
  {:else}<ul class="rows data-rows">{#each rows as r (r.name)}{@const ak = fact('databox.asked', { object: `${svc}/${r.name}` })}{@const on = [...new Set([...(r.attached ?? []).map((x) => x.name), ...(r.backup ? [r.backup.name] : [])])]}<li data-svc-box={r.name}><a class="t1" href={boxHref(svc, r.name)}>{r.name}</a><span class="r" data-svc-box-status><span class="g g-{r.tone}" aria-hidden="true">{toneGlyph(r.tone)}</span> {statusLine(r, order)}</span><span class="s">{#if r.offering}<a href="#/offerings/{encodeURIComponent(r.offering)}" title="The offering it comes from">the {r.offering} offering</a> · <a href={requestResultHref(svc, r.offering)} data-svc-box-request={r.name} title="Where its request stands in each environment">its request</a>{/if}{on.length ? ` · with ${on.join(', ')}` : ''}</span>{#each backupFindings(svc, [r]) as w (w.box)}<span class="s" data-svc-box-nobackup={w.envs.join(',')}><span class="g g-warn" aria-hidden="true">{toneGlyph('warn')}</span> {w.text}{' '}<!-- R11-11 (RC60): the notice always carries its fix: the person's own Add, or a proposal the owning team reviews; the one permission rule (Act) says who can to a reader who may do neither --><Act action={{ owner: team || '\u0000', verb: 'request', what: `a backup of ${r.name}` }} class="linkb" href={w.href} data-nobackup-fix>{add ? 'Add a backup' : 'Propose a backup to its team'}</Act></span>{/each}{#if ak.state === 'known' && ak.total}<a class="s" href={boxHref(svc, r.name)} data-svc-box-asked><FactFig f={ak} /> asked for, not done yet</a>{/if}</li>{/each}{#each claimed as c, i (`${c.offering}|${i}`)}<li data-svc-claimed={c.offering}><a class="t1" href={detailHref('off', c.offering)}>{c.offering}</a><span class="r" data-state-of="request:{svc}/{c.offering}" data-state-word={c.word}><span class="g g-{c.tone}" aria-hidden="true">{toneGlyph(c.tone)}</span> {c.word}</span><span class="s" title="It claims {c.offering}{c.version ? ` (${claimSaid(c)})` : ''}, and its current revision names no configuration of it, so Pacto creates and backs up nothing for it.{add ? ' Add it with Add a data store above.' : ''}">no configuration yet</span></li>{/each}</ul>{/if}
</section>
