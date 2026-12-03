<script lang="ts">
  // The mockup's filt(): a search box whose text lives in the URL.
  import { q, withQ, pathOf } from '../../kit/kit.ts';
  let { key, ph }: { key: string; ph: string } = $props();
</script>

<input class="tsearch" type="search" data-f={key} value={q().get(key) || ''} placeholder={ph} aria-label={ph} onchange={(e) => (location.hash = withQ(pathOf(), { [key]: e.currentTarget.value, [key.replace(/q$/, 'p')]: '' }))} />
