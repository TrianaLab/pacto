<script lang="ts">
  // st(): a status with its glyph slot and label.
  import { toneOf, wordOf } from '../data/states.ts';
  let { s, label }: { s: string; label?: string } = $props();
  const [c, l] = $derived([toneOf('tone.chip', s), wordOf('tone.chip', s) || s]);
</script>

<span class="st {c}"><i></i>{label || l}</span>
