<script lang="ts">
import { changeTone } from '../../data/facts.ts';
import { is, wordOf } from '../../data/states.ts';
  // aggDiff(): what changed from A to B, every change by section with the revision it landed in (added, removed or changed in), then
  // the same changes as a table. One fleet-compare answer; a change no compared step shows is listed as not comparable.
  import Fig from '../../kit/Fig.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table, { type Col } from '../../kit/Table.svelte';
  import { plural } from '../../kit/kit.ts';
  import { pathWords, fieldSplit, stepTag } from './changes.ts';
  import type { RevisionCompare } from '../../../lib/api.ts';

  let { name, cmp, page = 1 }: { name: string; cmp: RevisionCompare; page?: number } = $props();
  type C = NonNullable<RevisionCompare['changes']>[number];
  type Row = { ver: string; t: string; _muted?: boolean };

  // R7-06 (RC22, RC56): a change's path reads in words (openapi.paths[/status] is the /status endpoint) through the one
  // humanizer; the contract's own key stays in its title and behind Code
  const pw = pathWords;
  const text = (c: C) => (c.type === 'modified' && (c.from || c.to) ? `${pw(c.path)}: ${c.from || 'not set'} → ${c.to || 'removed'}` : `${c.type === 'added' ? 'adds' : c.type === 'removed' ? 'removes' : 'changes'} ${pw(c.path)}${named(c) ? `: ${named(c)}` : ''}`);
  // R11-31 (RC56): an added or removed list names what it adds or removes ('adds dependencies: payments, ledger'), never the bare list
  const named = (c: C) => (c.type === 'added' ? c.to : c.type === 'removed' ? c.from : '') || '';
  const all = $derived(cmp.changes ?? []);
  // a section shows eight changes; +N more opens the rest of the section in place, never a table
  let wide = $state<Record<string, boolean>>({});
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
  // overall: a breaking change is breaking; otherwise a partial compare reads unknown, else the class's word (pkg/facts States)
  const partial = $derived(is('change.classification', cmp.classification, 'breaks') ? '' : wordOf('compare.completeness', cmp.completeness));
  const verdict = $derived(partial || wordOf('change.classification', cmp.classification, 'compatible'));
  const a = $derived(cmp.a.version || cmp.a.key), b = $derived(cmp.b.version || cmp.b.key);
  const vHref = (v: string) => `#/services/${encodeURIComponent(name)}/v/${v}`;
  const rows = $derived<Row[]>(all.map((c) => ({ ver: c.introducedBy?.version ? stepTag(c.type, c.introducedBy.version) : '', t: text(c) })));
  const cols: Col<Row>[] = [{ l: 'In revision', w: '11rem', v: (r) => r.ver || 'unknown' }, { l: 'Change', w: '70%', v: (r) => r.t }];
</script>

<!-- a change's path reads in words, its contract key kept in the title; its values are the contract's own, shown as code -->
{#snippet pathSaid(path: string)}{@const [w, f] = fieldSplit(pw(path))}{w}{#if f}<span class="mono">{f}</span>{/if}{/snippet}
{#snippet said(c: C)}{#if c.type === 'modified' && (c.from || c.to)}<span title={c.path} data-path={c.path}>{@render pathSaid(c.path)}</span>: {#if c.from}<span class="mono">{c.from}</span>{:else}not set{/if} → {#if c.to}<span class="mono">{c.to}</span>{:else}removed{/if}{:else}{c.type === 'added' ? 'adds' : c.type === 'removed' ? 'removes' : 'changes'} <span title={c.path} data-path={c.path}>{@render pathSaid(c.path)}</span>{#if named(c)}: <span class="mono" data-diff-named>{named(c)}</span>{/if}{/if}{/snippet}
{#snippet answer()}<b>{plural(cmp.steps, 'revision')}</b> between them; overall <b>{verdict}</b>: the operations removed and added and the dependency ranges changed are drawn below{all.some((c) => !c.introducedBy) ? `; some sections Pacto could not compare${cmp.completenessReason ? ` (${cmp.completenessReason})` : ''}` : ''}. Each change names the revision it landed in.{/snippet}
<Fig question="What changed from {a} to {b}?" {answer} long>
  <div class="vdiff">{#each shown as [h, arr, cls, glyph, drill] (h)}<section><h3>{h}</h3>{#each arr.slice(0, wide[h] ? undefined : 8) as c, i (i)}<span class="dchip {changeTone(c, cls)}" data-tone={c.classification}>{#if glyph}<span class="g g-{cls === 'del' ? 'err' : 'unknown'}" data-drill={drill || undefined}>{glyph}</span>{:else if cls === 'add'}+ {/if}{@render said(c)}{#if c.introducedBy?.version}<a class="more" href={vHref(c.introducedBy.version)}>{stepTag(c.type, c.introducedBy.version)}</a>{/if}</span>{/each}{#if arr.length > 8}<button type="button" class="linkb" aria-expanded={!!wide[h]} onclick={() => (wide[h] = !wide[h])}>{wide[h] ? 'Show fewer' : `+${arr.length - 8} more`}</button>{/if}</section>{/each}</div>
  {#if empty.length}<p class="more" data-diff-empty>No change in {empty.join(', ').toLowerCase()}.</p>{/if}
</Fig>
<Tv id="diff"><Table {cols} {rows} {page} label="Changes in range" /></Tv>
