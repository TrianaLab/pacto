<script lang="ts">
  import { toneWord, glyphOf } from '../data/states.ts';
  // waffle(): a unit chart grouped by state, one square per service, labelled groups, paged past 400.
  // A square opens its service; the squares are hidden from assistive tech (the table view carries the list).
  // RC12: the squares are the rows of the served fact k (golden.services) in at, paged on the server (kit/FactList), so
  // the figure and its squares are one answer; dress only colours a row (by its service name) by the state the page read for it
  import { ORDER, detailHref, navTo } from './kit.ts';
  import FactList from './FactList.svelte';
  import type { FactScope, FactRow } from '../data/fact.svelte.ts';
  import { svcKeyOfRow } from '../data/factRows.ts';
  type Unit = { name: string; state: string; items: number };
  let { k, at, dress, label, per = 400 }: { k: string; at: FactScope; dress: ReadonlyMap<string, Unit>; label: string; per?: number } = $props();
  const groupsOf = (rows: readonly FactRow[]) => {
    const sorted = rows.map(svcKeyOfRow).map(({ name }) => dress.get(name) ?? { name, state: 'unknown', items: 1 }).sort((a, b) => ORDER.indexOf(a.state as never) - ORDER.indexOf(b.state as never) || b.items - a.items);
    return ORDER.map((s) => [s, sorted.filter((v) => v.state === s)] as const).filter(([, a]) => a.length);
  };
</script>

<FactList {k} {at} {per} page="wpage" {label}>{#snippet list(rows)}<div class="waffle">{#each groupsOf(rows) as [s, a] (s)}<div class="wg"><span class="wl"><span class="g g-{s}">{glyphOf(s)}</span>{toneWord(s)}</span><span class="wsq">{#each a as v, i (i)}<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions --><span class="sq s-{s}" data-href={detailHref('svc', v.name)} data-ent="svc:{v.name}" title="{v.name}: {toneWord(s)}" aria-hidden="true" onclick={() => navTo(detailHref('svc', v.name))}></span>{/each}</span></div>{/each}</div>{/snippet}</FactList>
