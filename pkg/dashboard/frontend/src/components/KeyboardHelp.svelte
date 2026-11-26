<script lang="ts">
  // The keyboard shortcuts ("?"). A modal dialog keeps focus inside it, and closing it
  // (Escape, Close or a click on the backdrop) returns focus to where it was.
  import { glossaryUrl } from '../lib/router.ts';

  let { open = false, onClose = () => {} }: { open?: boolean; onClose?: () => void } = $props();

  const isMac = typeof navigator !== 'undefined' && navigator.platform?.includes('Mac');
  const KEYS: [string, string][] = [
    [`${isMac ? '⌘' : 'Ctrl'} + K, or /`, 'Search and commands'],
    ['?', 'This list'],
    ['g then m', 'Home, showing your teams'],
    ['g then o', 'Home, showing everything'],
    ['[', 'Collapse or expand the sidebar'],
    ['Enter or Space', 'Open the selected map node'],
    ['Esc', 'Close a dialog, or step back on the map'],
  ];

  let dialog = $state<HTMLDialogElement | null>(null);
  let opener: Element | null = null;

  $effect(() => {
    if (!dialog) return;
    if (open && !dialog.open) {
      opener = document.activeElement;
      if (typeof dialog.showModal === 'function') dialog.showModal();
      else dialog.setAttribute('open', '');
      dialog.querySelector<HTMLElement>('[data-autofocus]')?.focus();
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

<dialog class="kh" bind:this={dialog} aria-labelledby="kh-title" onclose={closed} data-testid="keyboard-help"
  onclick={(e) => { if (e.target === e.currentTarget) onClose(); }}>
  <h2 id="kh-title" class="t-section-title">Keyboard shortcuts</h2>
  <dl>
    {#each KEYS as [k, what] (k)}<dt><kbd>{k}</kbd></dt><dd>{what}</dd>{/each}
  </dl>
  <p class="t-meta">Words you do not know are in the <a href={glossaryUrl()} onclick={onClose}>glossary</a>.</p>
  <button type="button" class="btn" data-autofocus onclick={onClose}>Close</button>
</dialog>

<style>
  .kh {
    inline-size: min(28rem, calc(100vw - 2 * var(--sp-3))); padding: var(--sp-4);
    border: 1px solid var(--c-border); border-radius: var(--radius-md);
    background: var(--c-surface-raised); color: var(--c-text); box-shadow: var(--shadow-md);
  }
  .kh::backdrop { background: rgb(0 0 0 / 40%); }
  .kh h2 { margin: 0 0 var(--sp-3); }
  .kh dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--sp-2) var(--sp-3); margin: 0 0 var(--sp-3); }
  .kh dt, .kh dd { margin: 0; overflow-wrap: anywhere; }
  .kh kbd { font: var(--text-xs) var(--font-mono); border: 1px solid var(--c-border); border-radius: 4px; padding: 1px 6px; }
</style>
