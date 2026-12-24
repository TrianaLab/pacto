<script lang="ts">
  // Num (flow audit B1, B8; arch lane B, RC12 RC13): the one way a page shows a figure, and only from a fact result.
  //   fact  the fact result (factWords.ts FactResult: {key, rows, total, unit, scope, window, env, asOf}), the same answer
  //         that draws the list it heads, so the number and the rows can never disagree. Num draws its count in its unit
  //         and always its scope and its window or as-of in plain words beside it ("8 services · team payments · prod,
  //         30 days"); a result without a key, a unit, a scope in words or a window or as-of throws (factWords.ts)
  //   to    the address it opens (required; an empty one throws, so a dead count fails its test instead of shipping): a
  //         count opens the list it counts, a figure its run records (drill.ts figHref)
  //   from  the label of the way back (drill.ts); without it the link carries only the scope
  //   of    the object it counts, for a fact scoped to one object
  // The link carries data-fact (the key), data-fact-value and data-fact-label (the context words), which the crawl's
  // fact-figure detector (e2e-functional/vqa-detect.js __vqaFactFigs) requires of every figure on every route.
  import { drill } from './drill.ts';
  import { scoped } from './scope.ts';
  import { factCount, factContext, type FactResult } from './factWords.ts';
  type Props = { fact: FactResult; to: string; from?: string; cls?: string; of?: string };
  let { fact, to, from, cls = '', of = '' }: Props = $props();
  const count = $derived(factCount(fact));
  const context = $derived(factContext(fact));
  const href = $derived.by(() => {
    if (!to) throw new Error(`Num: a count of ${fact.unit} needs a target (B8)`);
    return from ? drill(to, { label: from }) : scoped(to);
  });
</script>

<span class="num-w {cls}"><a class="num" {href} data-num={fact.unit} data-fact={fact.key} data-fact-value={fact.total} data-fact-label={context} data-fact-of={of || undefined} data-partial={fact.partial ? '' : undefined} aria-label="{count} · {context}">{count}</a> <span class="num-ctx">· {context}</span></span>

<style>
  .num-ctx { color: var(--c-text-2); }
</style>
