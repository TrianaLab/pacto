<script lang="ts">
  // The mockup's keyRow(): the key of a strip, each state with its glyph, label and count.
  import { ORDER, G, STL, fmt, type Counts } from './kit.ts';
  let { c, labels = STL }: { c: Counts; labels?: Record<string, string> } = $props();
</script>

<span class="keys">{#each ORDER.filter((k) => c[k] != null) as k (k)}<span><i class="sw s-{k}"></i>{G[k]} {labels[k]} <b>{fmt(c[k] || 0)}</b></span>{/each}</span>
