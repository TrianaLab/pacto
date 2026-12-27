<script lang="ts">
  import { kindWord, actionWords, AUD_SIGS, type AuditEvent, type AuditPage, AUD_RANGES } from '../data/ax/reads.ts';
  import { regsDown } from '../data/facts.ts';
  import type { Snippet } from 'svelte';
  // timelineFilters() (#600 M16 phase 5): the Timeline's filter row. Who | Where | When (with Yesterday) and Search, with
  // registry, signature, object and action folded under More filters. Every filter writes the address, as the server reads
  // it (data/api/ops.ts auditQuery), so a list with the same address reads the same events.
  import Lbx from './Lbx.svelte';
  import LbxChips from './LbxChips.svelte';
  import { fmt, withQ, pathOf } from './kit.ts';
  import { identity } from './human.ts';
  // events: the ones read, whose environments Where offers; pageKey: the list's page, reset by a new filter
  // extra: what the page adds under More filters (the Audit log's Chain view link)
  let { page, q, events, pageKey = 'ap', extra }: { page: AuditPage; q: URLSearchParams; events: AuditEvent[]; pageKey?: string; extra?: Snippet } = $props();
  type Opt = [string, string, string];
  const F = $derived(page.facets);
  const opts = (L: { value: string; count: number }[] | null | undefined, l = (v: string) => v): Opt[] => (L ?? []).map((x) => [x.value, l(x.value), fmt(x.count)]);
  const group = (a: string) => (a.startsWith('agent:') ? 'Agents' : /^(repo|project_path):/.test(a) ? 'CI identities' : a.includes('@') ? 'People' : 'Other identities');
  const who = $derived(['People', 'Agents', 'CI identities', 'Other identities'].map((g): [string, Opt[]] => [g, opts((F?.actors ?? []).filter((x) => group(x.value) === g), identity)]));
  // Where (round 3 W10, RC33): the environments every event that passes the other filters names, as the server counts them
  // (facets.environments), with their counts; the events read and the address's choice fill in when the host counts none
  const where = $derived.by((): Opt[] => { const sel = (q.get('env') || '').split(',').filter(Boolean); const f = opts(F?.environments); return [...f, ...[...new Set([...events.map((e) => e.environment ?? '').filter(Boolean), ...sel])].filter((v) => !f.some((x) => x[0] === v)).map((v): Opt => [v, v, ''])]; });
  const down = $derived(regsDown(page.registries));
  const regOpts = $derived<Opt[]>([...opts(F?.registries), ...down.filter((d) => !F?.registries?.some((x) => x.value === d.registry)).map((d): Opt => [d.registry, d.registry, 'Unknown'])]);
  const sigOpts = $derived(AUD_SIGS.map(([v, l]): Opt => [v, l, v === 'unknown' && down.length ? 'Unknown' : fmt(F?.verdicts?.find((x) => x.value === v)?.count ?? 0)]));
  const range = $derived(q.get('range') || '');
  // R10-36: a filter with one value to choose filters nothing: it is offered once it has two, or while it is set
  const many = (o: Opt[], k: string) => o.length > 1 || !!q.get(k);
  const kindOpts = $derived(opts(F?.kinds, kindWord)), actOpts = $derived(opts(F?.actions, actionWords(page))), objOpts = $derived(opts(F?.objects));
  const more = $derived(['reg', 'sig', 'type', 'act', 'obj'].some((k) => !!q.get(k)));
  // R6-09 (RC52): the search writes its own page's address only: a pause that ends after the person left (Audit, then
  // Metrics) never carries q onto the page they went to
  const home = pathOf();
  const search = (v: string) => { clearTimeout(typing); if (pathOf() !== home) return; const h = withQ('#' + home, { q: v.trim(), [pageKey]: '', focus: '' }); if (h !== location.hash) location.hash = h; };
  // the search filters as you type, once the typing pauses (cold test 2, C9); Enter or leaving the box applies it at once
  let typing: ReturnType<typeof setTimeout> | undefined;
  const typed = (v: string) => { clearTimeout(typing); typing = setTimeout(() => search(v), 400); };
  $effect(() => () => clearTimeout(typing));
</script>

<div class="aud-f tl-f" role="search" aria-label="Filter the events">
  <Lbx id="af-actor" key="actor" label="Who" multi ph="Find a person, agent or CI identity" groups={who} />
  <Lbx id="af-env" key="env" label="Where" multi ph="Find an environment" groups={[['', where]]} />
  <Lbx id="af-time" key="range" label="When" all="Any time" ph="Find a range" sel={range ? [range] : []} groups={[['', AUD_RANGES.map(([v, l]): [string, string] => [v, l])]]} />
  <!-- R6-40: the search names itself inside its box, as Who, Where and When do, so the four controls share one line -->
  <label class="fld aud-q"><span class="visually-hidden">Search</span><input type="search" data-f="q" value={q.get('q') || ''} placeholder="Search: a name, name@version or digest" autocomplete="off" spellcheck="false" oninput={(e) => typed(e.currentTarget.value)} onchange={(e) => search(e.currentTarget.value)}></label>
  <details class="md tl-more" open={more}><summary>More filters</summary><div class="aud-f">
    {#if many(regOpts, 'reg')}<Lbx id="af-reg" key="reg" label="Registry" multi ph="Find a registry" groups={[['', regOpts]]} />{/if}
    <Lbx id="af-sig" key="sig" label="Signature" multi ph="Find a signature state" groups={[['', sigOpts]]} />
    {#if many(kindOpts, 'type')}<Lbx id="af-type" key="type" label="Object" multi ph="Find an object type" groups={[['', kindOpts]]} />{/if}
    {#if many(actOpts, 'act')}<Lbx id="af-act" key="act" label="Action" multi ph="Find an action" groups={[['', actOpts]]} />{/if}
    {#if many(objOpts, 'obj')}<Lbx id="af-obj" key="obj" label="Service or block" multi ph="Find a service or block" groups={[['', objOpts]]} />{/if}
  </div>{@render extra?.()}</details></div><LbxChips items={[['actor', 'who', identity], ['env', 'where'], ['reg', 'registry'], ['sig', 'signature'], ['type', 'object', kindWord], ['act', 'action', actionWords(page)], ['did', 'who'], ['obj', 'service or block']]} />
