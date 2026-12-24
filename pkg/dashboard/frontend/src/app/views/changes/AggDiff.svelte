<script lang="ts">
  import { listSaid, moreSaid } from '../../data/facts.registry.ts';
  import { rowCount } from '../../data/ax/counts.ts';
import { changeTone } from '../../data/facts.ts';
  // aggDiff(): what changed from A to B, every change by section with the revision that introduced it, then
  // the same changes as a table. One fleet-compare answer; a change no compared step shows is listed as not comparable.
  import Fig from '../../kit/Fig.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table, { type Col } from '../../kit/Table.svelte';
  import { plural } from '../../kit/kit.ts';
  import { pathWords, fieldSplit, entryNames } from './changes.ts';
  import type { RevisionCompare } from '../../../lib/api.ts';

  let { name, cmp, page = 1 }: { name: string; cmp: RevisionCompare; page?: number } = $props();
  type C = NonNullable<RevisionCompare['changes']>[number];
  type Row = { ver: string; t: string; _muted?: boolean };

  // R7-06 (RC22, RC56): a change's path reads in words (openapi.paths[/status] is the /status endpoint) through the one
  // humanizer; the contract's own key stays in its title and behind Code
  const pw = pathWords;
  const text = (c: C) => (c.type === 'modified' && (c.from || c.to) ? `${pw(c.path)}: ${c.from || 'not set'} → ${c.to || 'removed'}` : `${c.type === 'added' ? 'adds' : c.type === 'removed' ? 'removes' : 'changes'} ${pw(c.path)}`);
  const all = $derived(cmp.changes ?? []);
  // a section shows eight changes; +N more opens the rest of the section in place, never a table
  let wide = $state<Record<string, boolean>>({});
  // R11-31 (RC56): an added or removed entry is named (the dependency the compare adds), never "adds dependencies" alone
  const entrySaid = (c: C) => { const v = c.type === 'added' ? c.to : c.type === 'removed' ? c.from : ''; return v ? entryNames(v) || (/^\s*[[{]/.test(v) ? '' : v) : ''; };
  const known = $derived(all.filter((c) => c.introducedBy));
  const of = (cat: string, type?: string) => known.filter((c) => c.category === cat && (!type || c.type === type));
  // [heading, changes, chip class, glyph, drill]: the eleven sections, then policies and other when they hold any
  const sections = $derived.by(() => {
    const s: [string, C[], string, string, string][] = [
      ['Operations removed', of('operations', 'removed'), 'del', '✕', `held:${name}`],
      ['Operations added', of('operations', 'added'), 'add', '', ''],
      ['Accepted ranges', of('dependencies', 'modified'), 'chg', '', ''],
      ['Not comparable', all.filter((c) => !c.introducedBy), 'unk', '?', `gap:${name}`],
      ['Configuration', of('configuration'), 'add', '', ''],
      ['Dependencies', known.filter((c) => c.category === 'dependencies' && c.type !== 'modified'), 'add', '', ''],
      ['Guarantees', of('guarantees'), 'chg', '', ''],
      ['Lifecycle', of('lifecycle'), 'chg', '', ''],
      ['State', of('state'), 'chg', '', ''],
      ['Workload', of('workload'), 'chg', '', ''],
      ['Environments', of('environments'), 'add', '', ''],
    ];
    for (const [h, cat] of [['Policies', 'policies'], ['Other', 'other']]) if (of(cat).length) s.push([h, of(cat), 'chg', '', '']);
    return s;
  });
  // R7-06: the sections with a change show; the empty ones fold into one line, never ten "none" boxes
  const shown = $derived(sections.filter(([, arr]) => arr.length));
  // a zero of Not comparable is no category: every change was compared (R8-18)
  const empty = $derived(sections.filter(([h, arr]) => !arr.length && h !== 'Not comparable').map(([h]) => h));
  const verdict = $derived(cmp.classification === 'BREAKING' ? 'breaking' : cmp.completeness === 'partial' ? 'unknown' : cmp.classification === 'POTENTIAL_BREAKING' ? 'potentially breaking' : 'compatible');
  const a = $derived(cmp.a.version || cmp.a.key), b = $derived(cmp.b.version || cmp.b.key);
  const vHref = (v: string) => `#/services/${encodeURIComponent(name)}/v/${v}`;
  const rows = $derived<Row[]>(all.map((c) => ({ ver: c.introducedBy?.version || '', t: text(c) })));
  const cols: Col<Row>[] = [{ l: 'Introduced in', w: '9rem', v: (r) => r.ver || 'unknown' }, { l: 'Change', w: '70%', v: (r) => r.t }];
</script>

<!-- a change's path reads in words, its contract key kept in the title; its values are the contract's own, shown as code -->
{#snippet pathSaid(path: string)}{@const [w, f] = fieldSplit(pw(path))}{w}{#if f}<span class="mono">{f}</span>{/if}{/snippet}
{#snippet said(c: C)}{#if c.type === 'modified' && (c.from || c.to)}<span title={c.path} data-path={c.path}>{@render pathSaid(c.path)}</span>: {#if c.from}<span class="mono">{c.from}</span>{:else}not set{/if} → {#if c.to}<span class="mono">{c.to}</span>{:else}removed{/if}{:else}{c.type === 'added' ? 'adds' : c.type === 'removed' ? 'removes' : 'changes'} <span title={c.path} data-path={c.path}>{@render pathSaid(c.path)}</span>{#if entrySaid(c)}: <span class="mono" data-entry>{entrySaid(c)}</span>{/if}{/if}{/snippet}
{#snippet answer()}<b>{plural(cmp.steps, 'revision')}</b> between them; overall <b>{verdict}</b>: {listSaid(of('operations', 'removed'), 'removed operation')}, {rowCount(of('operations', 'added'))} added, {listSaid(of('dependencies', 'modified'), 'range change')}, {moreSaid(all, rowCount(known), 'section') || '0 sections'} Pacto could not compare{cmp.completenessReason ? ` (${cmp.completenessReason})` : ''}. Each change names the revision that introduced it.{/snippet}
<Fig question="What changed from {a} to {b}?" {answer} long>
  <div class="vdiff">{#each shown as [h, arr, cls, glyph, drill] (h)}<section><h3>{h}</h3>{#each arr.slice(0, wide[h] ? undefined : 8) as c, i (i)}<span class="dchip {changeTone(c, cls)}" data-tone={c.classification}>{#if glyph}<span class="g g-{cls === 'del' ? 'err' : 'unknown'}" data-drill={drill || undefined}>{glyph}</span>{:else if cls === 'add'}+ {/if}{@render said(c)}{#if c.introducedBy?.version}<a class="more" href={vHref(c.introducedBy.version)}>introduced in {c.introducedBy.version}</a>{/if}</span>{/each}{#if arr.length > 8}<button type="button" class="linkb" aria-expanded={!!wide[h]} onclick={() => (wide[h] = !wide[h])}>{wide[h] ? 'Show fewer' : `+${arr.length - 8} more`}</button>{/if}</section>{/each}</div>
  {#if empty.length}<p class="more" data-diff-empty>No change in {empty.join(', ').toLowerCase()}.</p>{/if}
</Fig>
<Tv n={listSaid(rows, 'change')}><Table {cols} {rows} {page} label="Changes in range" /></Tv>
