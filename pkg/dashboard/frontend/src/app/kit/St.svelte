<script lang="ts">
  // The mockup's st(): a status with its glyph slot and label.
  import { ST } from './kit.ts';
  let { s, label }: { s: string; label?: string } = $props();
  const [c, l] = $derived(ST[s] || ['unk', s]);
</script>

<span class="st {c}"><i></i>{label || l}</span>
