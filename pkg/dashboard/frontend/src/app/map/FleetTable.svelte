<script lang="ts">
  // fleetTable() (#600 M16 phase 5): the fleet drawing's Table view, behind its toggle, never the default. The whole fleet
  // reads a server page at a time (fleet-entities: search, scope and the team or domain picked, sorted by name), so it
  // pages at any size; a focused service lists its neighbourhood. Search and the page write the address (?tq, ?tp).
  import { failureOf } from '../data/errors.ts';
  import LoadError from '../kit/LoadError.svelte';
  import Table, { type Col } from '../kit/Table.svelte';
  import { cached } from '../data/core.ts';
  import { api, type ProductEntityList } from '../../lib/api.ts';
  import { pageParam, withQ, pathOf, detailHref, fmt, domainName } from '../kit/kit.ts';
  import type { MapScope } from '../data/api/map.ts';
  type Row = { name: string; kind: string; team: string; domain: string; status: string; version: string; href: string; _muted?: boolean };
  // near: the focused service's neighbourhood (the 3D view), listed as it is; else the fleet, read a page at a time
  let { scope = {}, team = '', domain = '', near = null, q }: { scope?: MapScope; team?: string; domain?: string; near?: Row[] | null; q: URLSearchParams } = $props();
  const PER = 50;
  const text = $derived(q.get('tq') ?? '');
  const page = $derived(pageParam('tp', Infinity, q));
  let ans = $state<ProductEntityList | null | undefined>(undefined);
  $effect(() => {
    if (near) return;
    const query = { kinds: ['service', 'external'] as ('service' | 'external')[], text: text || undefined, owner: team || undefined, domain: domain || undefined, viewScope: scope.scope, teams: scope.teams, sort: 'name' as const, limit: PER, offset: (page - 1) * PER };
    let on = true; ans = undefined;
    void cached(`fleet-table:${JSON.stringify(query)}`, () => api.fleetEntities(query)).then((a) => { if (on) ans = a; }, () => { if (on) ans = null; });
    return () => { on = false; };
  });
  const rowOf = (e: NonNullable<ProductEntityList['entities']>[number]): Row => ({ name: e.label, kind: e.kind === 'external' ? 'External system' : 'Service', team: e.owner ?? '', domain: e.domain ?? '', status: e.status ?? 'Unknown', version: e.version ?? '', href: detailHref(e.kind === 'external' ? 'ext' : 'svc', e.label), _muted: e.declaration === 'inferred' });
  const shown = $derived(near ? near.filter((r) => !text || r.name.toLowerCase().includes(text.toLowerCase())) : (ans?.entities ?? []).map(rowOf));
  const total = $derived(near ? undefined : ans?.total);
  const cols: Col<Row>[] = [{ l: 'Name', w: '30%', cell: nameCell, t: (r) => r.name }, { l: 'Kind', w: '14%', v: (r) => r.kind, hideS: true }, { l: 'Team', w: '18%', v: (r) => r.team || 'unknown' }, { l: 'Domain', w: '16%', v: (r) => domainName(r.domain), hideS: true }, { l: 'Status', w: '12%', v: (r) => r.status }, { l: 'Version', w: '10%', v: (r) => r.version || 'unknown', hideS: true }];
  const search = (v: string) => (location.hash = withQ('#' + pathOf(), { tq: v.trim(), tp: '' }));
</script>

{#snippet nameCell(r: Row)}{#if r.href}<a href={r.href}>{r.name}</a>{:else}{r.name}{/if}{/snippet}
<section class="fleet-table" aria-label="Table view">
  <label class="fld"><span>Search the table</span><input type="search" data-tq value={text} placeholder="a service or external system" autocomplete="off" spellcheck="false" onchange={(e) => search(e.currentTarget.value)}></label>
  {#if !near && ans === undefined}<p class="more" role="status" aria-busy="true">Reading the fleet…</p>
  {:else if !near && ans === null}<div class="empty" role="alert"><b>Pacto could not read the fleet, so the table is unknown.</b> <LoadError f={failureOf(null)} /></div>
  {:else}<p class="more" data-total>{fmt(total ?? shown.length)} {(total ?? shown.length) === 1 ? 'row' : 'rows'}{ans?.hidden ? `, ${fmt(ans.hidden)} outside your view` : ''}</p>
    <Table {cols} rows={shown} {total} page={page} pageKey="tp" per={PER} label="Fleet table" />{/if}
</section>
