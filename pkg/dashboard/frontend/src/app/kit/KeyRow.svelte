<script lang="ts">
  // keyRow(): the key of a strip, each state with its glyph, label and count, through the one Legend.
  import Legend from './Legend.svelte';
  import { ORDER, G, STL, fmt, type Counts } from './kit.ts';
  let { c, labels = STL }: { c: Counts; labels?: Record<string, string> } = $props();
</script>

<Legend cls="keys" items={ORDER.filter((k) => c[k] != null)} key={(k) => k}>{#snippet sample(k)}<i class="sw s-{k}"></i>{/snippet}{#snippet label(k)}{G[k]} {labels[k]} <b>{fmt(c[k] || 0)}</b>{/snippet}</Legend>
