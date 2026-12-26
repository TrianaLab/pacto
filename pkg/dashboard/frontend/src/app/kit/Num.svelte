<script lang="ts">
  // Num (flow audit B1, B8): the one way a page shows a count or a figure. It cannot render without a target: a count
  // opens the list it counts, a figure its run records (drill.ts figHref), an event its Audit log record (eventHref).
  //   n     the count, or better the list itself: pass the same scoped query result that draws the list, so the number
  //         is that list's length and can never disagree with it (B1)
  //   one   what it counts, singular ('service'); many: the plural when it is not one + 's'
  //   to    the address it opens (required; an empty one throws, so a dead count fails its test instead of shipping)
  //   from  the label of the way back (drill.ts); without it the link carries only the scope
  //   bare  the number without the noun, when the words beside it already say what it counts
  //   partial  some data sources did not answer, so the count is a floor: it reads "at least N" (U13: a count over
  //         partial sources says so)
  //   fact  (round 10, S0) the registry key it shows (data/facts.registry.ts), drawn as data-fact so every surface of one
  //         fact is held to one number (of: the object it counts, for a fact scoped to one object); a served Fact passed as n
  //         (fact(key, scope), data/fact.svelte.ts) carries its key and total itself
  import { plural, fmt } from './kit.ts';
  import { drill } from './drill.ts';
  import { scoped } from './scope.ts';
  import type { FactKey, Fact } from '../data/facts.registry.ts';
  type Props = { n: number | readonly unknown[] | Fact; one: string; many?: string; to: string; from?: string; bare?: boolean; cls?: string; partial?: boolean; fact?: FactKey; of?: string };
  let { n, one, many, to, from, bare = false, cls = '', partial = false, fact, of = '' }: Props = $props();
  const count = $derived(typeof n === 'number' ? n : Array.isArray(n) ? n.length : (n as Fact).total);
  const key = $derived(fact ?? (typeof n === 'object' && !Array.isArray(n) ? ((n as Fact).key as FactKey) : undefined));
  const href = $derived.by(() => {
    if (!to) throw new Error(`Num: a count of ${one} needs a target (B8)`);
    return from ? drill(to, { label: from }) : scoped(to);
  });
</script>

<a class="num {cls}" {href} data-num={one} data-fact={key} data-fact-value={key ? count : undefined} data-fact-of={key && of ? of : undefined} data-partial={partial ? '' : undefined} title={partial ? 'Some data sources did not answer, so there may be more' : undefined}>{partial ? 'at least ' : ''}{bare ? fmt(count) : plural(count, one, many)}</a>
