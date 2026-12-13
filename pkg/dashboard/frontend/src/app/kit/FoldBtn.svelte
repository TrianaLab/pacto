<script lang="ts">
  // A "Show N more" / "Show fewer" toggle that keeps its size: both labels share one grid cell and the one not shown is
  // hidden (visibility, so it is out of the accessible name too), so the button never jumps when the list opens.
  let { open, more, less = 'Show fewer', cls = '', onclick }: { open: boolean; more: string; less?: string; cls?: string; onclick: () => void } = $props();
</script>

<button type="button" class="linkb fold-b {cls}" aria-expanded={open} {onclick}><span class:fold-off={open}>{more}</span><span class:fold-off={!open}>{less}</span></button>
