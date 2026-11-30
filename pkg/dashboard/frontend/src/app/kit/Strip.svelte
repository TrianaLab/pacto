<script lang="ts">
  // The mockup's strip(): the states of a set as one proportional bar, worst first.
  import { ORDER, type Counts } from './kit.ts';
  let { c }: { c: Counts } = $props();
</script>

<span class="strip" aria-hidden="true">{#each ORDER.filter((k) => c[k]) as k (k)}<i class="s-{k}" style="flex:{c[k]}"></i>{/each}</span>
