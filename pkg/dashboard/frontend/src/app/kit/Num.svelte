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
  import { plural, fmt } from './kit.ts';
  import { drill } from './drill.ts';
  import { scoped } from './scope.ts';
  type Props = { n: number | readonly unknown[]; one: string; many?: string; to: string; from?: string; bare?: boolean; cls?: string; partial?: boolean };
  let { n, one, many, to, from, bare = false, cls = '', partial = false }: Props = $props();
  const count = $derived(typeof n === 'number' ? n : n.length);
  const href = $derived.by(() => {
    if (!to) throw new Error(`Num: a count of ${one} needs a target (B8)`);
    return from ? drill(to, { label: from }) : scoped(to);
  });
</script>

<a class="num {cls}" {href} data-num={one} data-partial={partial ? '' : undefined} title={partial ? 'Some data sources did not answer, so there may be more' : undefined}>{partial ? 'at least ' : ''}{bare ? fmt(count) : plural(count, one, many)}</a>
