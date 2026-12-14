<script lang="ts">
  // A "Show N more" / "Show fewer" toggle that keeps its size: the label not shown is drawn as hidden generated content in
  // the same grid cell (never in the text or the accessible name), so the button never jumps when the list opens.
  let { open, more, less = 'Show fewer', cls = '', onclick }: { open: boolean; more: string; less?: string; cls?: string; onclick: () => void } = $props();
</script>

<button type="button" class="linkb fold-b {cls}" aria-expanded={open} style:--fold-alt={JSON.stringify(open ? more : less)} {onclick}><span>{open ? less : more}</span></button>
