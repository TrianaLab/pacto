<script lang="ts">
  // The mockup's dlvEntryS(): one line of Just now, what moved where, when and who signed it.
  import type { HEntry } from '../../data/api/delivery.ts';
  let { h }: { h: HEntry } = $props();
</script>

<li class={h.cls}><span class="t1"><a href={h.href}>{h.text}</a></span><span class="s"><time datetime={h.at.replace(' ', 'T')}>{h.at.slice(11)}</time> · {h.auto ? 'automatic' : h.by || 'signer unknown'}</span></li>
