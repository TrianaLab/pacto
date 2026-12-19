<script lang="ts">
  // openDialog: a backdrop and one modal dialog in #dlg-root. Focus moves to [autofocus], else the h2, else the
  // dialog; the Frame traps Tab inside it, closes it on Escape and returns focus to the control that opened it.
  import type { Snippet } from 'svelte';
  let { label, slide = false, children }: { label: string; slide?: boolean; children: Snippet } = $props();
  let el: HTMLDivElement;
  $effect(() => {
    if (el.contains(document.activeElement)) return; // Svelte already focused the autofocus control
    (el.querySelector<HTMLElement>('[autofocus]') ?? el.querySelector<HTMLElement>('h2') ?? el).focus();
  });
  // cold test 12 C21: a result that appears (a plan's answer, a refusal, a done line: role status or alert) scrolls into
  // view, so it never lands below the fold of a dialog taller than the window; the actions stay at its foot (styles.css)
  $effect(() => {
    const seen = (n: Node): HTMLElement | null => (n instanceof HTMLElement ? (n.matches('[role=status],[role=alert]') ? n : n.querySelector<HTMLElement>('[role=status],[role=alert]')) : null);
    const mo = new MutationObserver((ms) => { for (const m of ms) for (const n of m.addedNodes) { const r = seen(n); if (r) { r.scrollIntoView?.({ block: 'nearest' }); return; } } });
    mo.observe(el, { childList: true, subtree: true });
    return () => mo.disconnect();
  });
</script>

<div class="drawer-bg" data-dclose="1"></div><div bind:this={el} class={slide ? 'dlg apdrawer' : 'dlg'} role="dialog" aria-modal="true" aria-label={label} tabindex="-1">{@render children()}</div>
