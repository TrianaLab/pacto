<script lang="ts">
  // The side drawer (#600 P37a, the approved mockup's "apdrawer"): a modal dialog on the
  // right edge that keeps focus inside and gives it back to its opener on close (Escape,
  // Close or a click on the backdrop). Agent prompt, Code and Agents on this page open in it.
  import type { Snippet } from 'svelte';
  import Button from '../lib/primitives/Button.svelte';

  let { open = false, title, label = '', onClose = () => {}, testid = '', children }:
    { open?: boolean; title: Snippet | string; label?: string; onClose?: () => void; testid?: string; children?: Snippet } = $props();

  let dialog = $state<HTMLDialogElement | null>(null);
  let opener: Element | null = null;

  $effect(() => {
    if (!dialog) return;
    if (open && !dialog.open) {
      opener = document.activeElement;
      if (typeof dialog.showModal === 'function') dialog.showModal();
      else dialog.setAttribute('open', '');
      dialog.querySelector<HTMLElement>('h2')?.focus();
    } else if (!open && dialog.open) {
      if (typeof dialog.close === 'function') dialog.close();
      else { dialog.removeAttribute('open'); closed(); }
    }
  });

  function closed() {
    if (open) onClose();
    (opener as HTMLElement | null)?.focus?.();
    opener = null;
  }
</script>

<dialog class="drawer" bind:this={dialog} aria-label={label || (typeof title === 'string' ? title : undefined)} onclose={closed} data-testid={testid || undefined}
  onclick={(e) => { if (e.target === e.currentTarget) onClose(); }}>
  <h2 class="t-section-title" tabindex="-1">{#if typeof title === 'string'}{title}{:else}{@render title()}{/if}</h2>
  {@render children?.()}
  <div><Button onclick={onClose}>Close</Button></div>
</dialog>

<style>
  .drawer {
    position: fixed; inset: 0 0 0 auto; margin: 0; block-size: 100dvh; max-block-size: 100dvh;
    inline-size: min(36rem, 100vw); padding: var(--sp-4); overflow: hidden auto;
    border: 0; border-left: 1px solid var(--c-border);
    background: var(--c-surface-raised); color: var(--c-text); box-shadow: var(--shadow-md);
    display: none; flex-direction: column; gap: var(--sp-3);
  }
  .drawer[open] { display: flex; }
  .drawer h2 { margin: 0; overflow-wrap: anywhere; }
  .drawer h2:focus { outline: none; }
  .drawer :global(p) { margin: 0; overflow-wrap: anywhere; }
</style>
