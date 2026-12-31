<script lang="ts">
  // The way back of the one drill-down pattern (kit/drill.ts): a page opened from a figure, an event or a count says
  // where it came from in one quiet line above it, and Escape goes back there when nothing on the page holds Escape
  // itself (a dialog, a drawer, the drill, a field being typed in).
  import { backOf } from './drill.ts';
  let { query }: { query: URLSearchParams } = $props();
  const back = $derived(backOf(query));
  const held = () => !!document.querySelector('[role=dialog], [aria-modal=true], dialog[open]') || !!(document.activeElement as HTMLElement | null)?.closest?.('input, textarea, select, [contenteditable=true]');
  const key = (e: KeyboardEvent) => { if (back && e.key === 'Escape' && !e.defaultPrevented && !held()) { e.preventDefault(); location.hash = back.href; } };
</script>

<svelte:window onkeydown={key} />
{#if back}<nav class="drill-back" aria-label="Back to where you came from" data-drill-back><a href={back.href} aria-keyshortcuts="Escape"><span aria-hidden="true">←</span> Back to <bdi>{back.label}</bdi></a></nav>{/if}
