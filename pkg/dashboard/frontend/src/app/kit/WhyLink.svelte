<script lang="ts" module>
  // RC40 (audit r3 W32, B6): one Why? per subject per page. The first Why? drawn for a subject (a finding's drawer, or
  // the page that explains it) is the one; another for the same subject on the same page draws nothing, so a page never
  // offers two Why? controls that open the same answer. A figure's reading key is "How to read it" (Fig), never a Why?.
  import { SvelteMap } from 'svelte/reactivity';
  const shown = new SvelteMap<string, symbol>();
  export const whyShown = () => [...shown.keys()];
</script>

<script lang="ts">
  // Why? (#600 M16 phase 13d): the one way to open why something is so, the drawer of a finding (pk) or the page that
  // explains it (href), from the rail, a list of problems, a cause or a change on the ladders.
  import { untrack } from 'svelte';
  import { withQ, pathOf } from './kit.ts';
  let { pk = '', href = '', sm = true, title }: { pk?: string; href?: string; sm?: boolean; title?: string } = $props();
  const token = Symbol('why');
  const subject = $derived(pk || href);
  $effect(() => { const s = subject; if (!s) return; untrack(() => { if (!shown.has(s)) shown.set(s, token); }); return () => untrack(() => { if (shown.get(s) === token) shown.delete(s); }); });
  const mine = $derived(!subject || !shown.has(subject) || shown.get(subject) === token);
</script>

{#if mine}<a class="btn" class:sm href={href || withQ(pathOf(), { drill: pk, dp: '', df: '' })} {title} data-why>Why?</a>{/if}
