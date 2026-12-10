<script lang="ts">
  // A service's declared changes across its revisions (owner, domain, dependencies, environments, findings), newest first,
  // each with when its revision reached a Stage from signed delivery records. Read when the fold opens: the address's
  // ?chg=<kind> opens it filtered to one kind (owner shows a handover as a change, never as a dispute), ?chg=all unfiltered.
  import Fold from '../../kit/Fold.svelte';
  import { cached } from '../../data/core.ts';
  import { api, isServiceDetail } from '../../../lib/api.ts';
  import { plural, localStamp } from '../../kit/kit.ts';
  let { svc, kind = '' }: { svc: { key: string; name: string }; kind?: string } = $props();
  // opened by the reader (the fold's toggle) or by the address (?chg=)
  let toggled = $state(false);
  const open = $derived(toggled || !!kind);
  type Ch = { kind: string; subject?: string; from?: string; to?: string; fields?: string[] | null; change: string; revision: { label?: string; version?: string; key: string }; reached?: { at: string; environment?: string; stage?: string }[] | null };
  let read = $state<{ items: Ch[]; total: number; times: string; completeness: string } | null>(null);
  let fail = $state('');
  $effect(() => {
    if (!open || read) return;
    cached(`svc:chg:${svc.key}`, () => api.fleetEntityDetail('service', svc.key, { reached: true }))
      .then((d) => { if (isServiceDetail(d)) { const c = d.service.changes; read = { items: (c.items ?? []) as Ch[], total: c.total, times: c.times, completeness: c.completeness }; } else fail = 'Pacto read no service detail'; }, (e) => { fail = (e as Error)?.message || String(e); });
  });
  const rows = $derived((read?.items ?? []).filter((c) => !kind || kind === 'all' || c.kind === kind));
  const line = (c: Ch) => {
    const what = `${c.kind}${c.subject ? ' ' + c.subject : ''}`;
    if (c.change === 'present') return `${what}: ${c.to || 'declared'}`;
    if (c.change === 'added') return `${what} added${c.to ? ': ' + c.to : ''}`;
    if (c.change === 'removed') return `${what} removed${c.from ? ' (was ' + c.from + ')' : ''}`;
    return c.from || c.to ? `${what}: ${c.from || 'none'} → ${c.to || 'none'}` : `${what} changed${c.fields?.length ? ' (' + c.fields.join(', ') + ')' : ''}`;
  };
</script>

<Fold id="s-chg" title="Contract changes" summary={read ? `${plural(read.total, 'change')}${kind && kind !== 'all' ? ` · showing ${kind}` : ''}${read.completeness === 'partial' ? ' · partial' : ''}` : 'what each revision changed'} open={!!kind} data-tour="service-changes" ontoggle={(e) => { toggled = (e.currentTarget as HTMLDetailsElement).open; }}>
  {#if fail}<p class="more">Pacto could not read the changes of {svc.name}: {fail}</p>
  {:else if !read}<p class="more">Reading the changes of {svc.name}…</p>
  {:else}
    {#if rows.length}<ul class="rows">{#each rows as c, i (i)}<li><span class="t1">{line(c)}</span><span class="s">in {c.revision.version || c.revision.label || c.revision.key}{#each c.reached ?? [] as r (r.stage + r.at)}{' · '}<span data-tour="service-change-reached">reached {r.environment || r.stage} {localStamp(r.at)}</span>{/each}</span></li>{/each}</ul>{:else}<p class="more">No {kind && kind !== 'all' ? kind + ' ' : ''}change declared across the revisions Pacto holds.</p>{/if}
    <p class="more">{read.times === 'read' ? 'Times come from signed delivery records of each Stage you may read.' : read.times === 'not-read' ? 'No delivery record was read, so when a revision reached a Stage is unknown.' : `When a revision reached a Stage is partly unknown: delivery records were ${read.times}.`}{read.completeness === 'partial' ? ' Pacto holds only some revisions, so a change it does not list is unknown.' : ''}</p>
  {/if}
</Fold>
