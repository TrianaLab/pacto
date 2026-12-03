<script lang="ts">
  // The mockup's openDialog: a backdrop and one modal dialog in #dlg-root. Focus moves to [autofocus], else the h2, else the
  // dialog; the Frame traps Tab inside it, closes it on Escape and returns focus to the control that opened it.
  import type { Snippet } from 'svelte';
  let { label, slide = false, children }: { label: string; slide?: boolean; children: Snippet } = $props();
  let el: HTMLDivElement;
  $effect(() => {
    if (el.contains(document.activeElement)) return; // Svelte already focused the autofocus control
    (el.querySelector<HTMLElement>('[autofocus]') ?? el.querySelector<HTMLElement>('h2') ?? el).focus();
  });
</script>

<div class="drawer-bg" data-dclose="1"></div><div bind:this={el} class={slide ? 'dlg apdrawer' : 'dlg'} role="dialog" aria-modal="true" aria-label={label} tabindex="-1">{@render children()}</div>
