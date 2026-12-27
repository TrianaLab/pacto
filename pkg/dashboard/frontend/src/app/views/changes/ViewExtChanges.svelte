<script lang="ts">
  import { hrefFor } from '../../router.ts';
  import Empty from '../../kit/Empty.svelte';
  // viewChanges() for an external system: who a change to it reaches. The change is the newest step of its
  // inferred contract that fleet-impact reads (event changed); each consumer needs attention or stays unknown, never fine.
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Stamp from '../../kit/Stamp.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table, { type Col } from '../../kit/Table.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Sankey from './Sankey.svelte';
  import { detailHref } from '../../kit/kit.ts';
  import type { ProductImpact } from '../../../lib/api.ts';
  import type { Svc, Consumer } from '../../data/api/changes.ts';
  import { impactGate } from './changes.ts';
  import { is, wordOf } from '../../data/states.ts';

  let { name, ext, imp, page }: { name: string; ext: Svc | null; imp: ProductImpact | null; page: number } = $props();

  const items = $derived(imp?.consumers.items ?? []);
  // what an event does to a consumer is the server's (pkg/facts States consumer.effect): the effects a reader acts on are
  // its hits, every other is not known to reach the consumer
  const hits = (effect?: string) => is('consumer.effect', effect, 'hits');
  const outcomes = $derived(imp?.consumers.byOutcome ?? []);
  const n = $derived({ att: outcomes.filter((b) => hits(b.key)).reduce((t, b) => t + b.count, 0), unk: outcomes.filter((b) => !hits(b.key)).reduce((t, b) => t + b.count, 0) });
  const ch = $derived(imp?.external?.change);
  const moved = $derived(!ch ? 'no change read' : ch.openapiTo ? 'OpenAPI document moved' : ch.engineTo ? 'observed engines moved' : `${(ch.added?.length ?? 0) + (ch.removed?.length ?? 0)} surface values changed`);
  const gate = $derived(impactGate(imp?.gate ?? ''));
  const answer = $derived(!ch ? `Pacto has read no change of ${name}: its inferred contract has one revision. The gate reads ${gate[0]}.` : `${name} moved ${ch.from} → ${ch.to}, ${ch.checked ? 'checked: this installation signed both revisions' : 'unchecked: no source checked these revisions'}. The gate reads ${gate[0]}.`);
  const muted = (c: Consumer) => !hits(c.effect);
  const cols: Col<Consumer & { _muted?: boolean }>[] = [
    { l: 'Consumer', w: '45%', v: (c) => c.service.label },
    { l: 'Verdict', w: '35%', v: (c) => wordOf('consumer.effect', c.effect) },
    { l: 'Confidence', w: '20%', v: (c) => c.confidence },
  ];
</script>

<Crumb parts={[['External systems', '#/?fold=externals'], [name, '#/externals/' + encodeURIComponent(name)], ['Changes']]} /><PageHeader title="{name} · Changes" asOf={imp?.meta.asOf} purpose="Who a change to {name} reaches." />
{#if ext && imp}
  <Fig question="Who does a change to {name} reach?" {answer}>
    {#snippet aside()}<Stamp txt={gate[0]} tone={gate[1]} /><div class="chips">{#each items as c (c.service.key)}<a class="chipl {muted(c) ? 'muted' : ''}" href={detailHref('svc', c.service.label)} data-ent="svc:{c.service.label}" title="{c.service.label}: {muted(c) ? 'unknown' : 'affected'}" aria-label="{c.service.label}: {muted(c) ? 'unknown' : 'affected'}">{c.service.label}</a>{/each}</div>{/snippet}
    <Sankey left={{ label: `${name} ${ch?.to ?? ''}`.trim() }} mids={[{ k: 'm', label: moved, tone: 'info' }]} rights={[{ k: 'att', label: 'need attention', tone: 'info', glyph: 'i' }, { k: 'unk', label: 'unknown', tone: 'unknown', glyph: '?' }]} flows={[{ from: 'm', to: 'att', n: n.att }, { from: 'm', to: 'unk', n: n.unk }]} />
    <!-- R7-06: the partial note says what it hides, and never sits beside a count that says nothing is unknown -->
    {#if imp.meta.completeness === 'partial'}<p class="more" data-ext-partial>{n.unk ? `Partial answer: ${n.unk} ${n.unk === 1 ? 'consumer is' : 'consumers are'} unknown, and a consumer Pacto cannot see is not counted.` : 'Partial answer: every consumer Pacto sees is counted; one it cannot see is not.'}</p>{/if}
  </Fig>
  <Tv><Table {cols} rows={items.map((c) => ({ ...c, _muted: muted(c) }))} {page} total={imp.consumers.matching ?? imp.consumers.total} label="Affected consumers" /></Tv>
{:else}
  <Empty title="No external system named" {name} why="Open the external systems on Home and pick one." act={{ label: 'Open Home', href: hrefFor('/') }} />
{/if}
