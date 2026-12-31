<script module lang="ts">
  // requiredShift (R13-20, RC39): how far a dialog scrolls so its first required control stands inside it, above its sticky
  // foot (a .dlg-foot or a last .actions row), with 12 px to spare; 0 when it already does or there is none
  export const FOOT = ':scope > .dlg-foot, :scope > .actions:last-child:not(.dlg-end)';
  export function requiredShift(el: HTMLElement): number {
    const req = el.querySelector<HTMLElement>('[required], [aria-required="true"]');
    if (!req) return 0;
    const box = el.getBoundingClientRect(), r = req.getBoundingClientRect(), foot = el.querySelector<HTMLElement>(FOOT);
    const bottom = box.bottom - (foot && !foot.contains(req) ? foot.getBoundingClientRect().height : 0);
    return r.bottom > bottom ? Math.min(r.bottom - bottom + 12, Math.max(0, r.top - box.top - 12)) : 0;
  }
</script>

<script lang="ts">
  // openDialog: a backdrop and one modal dialog in #dlg-root. Cold test 14 C4, one rule for every dialog: it opens at its
  // top (scrollTop 0) with its title focused, so the title and what will happen are never above the fold; with no title,
  // focus moves to [autofocus], else the dialog. The Frame traps Tab inside it, closes it on Escape and returns focus to
  // the control that opened it.
  // slide (R12-26, RC50): the side panel every Review and publish opens in (a declaration, a claim), drawn at the right edge
  // as a drawer is (styles .dlg.slide), never a centred modal: the class once named only a width, so a claim was reviewed in
  // the middle of the screen and an exception at its edge
  import type { Snippet } from 'svelte';
  import { modal } from './kit/modal.ts';
  import { dialogGuard, closeDialog } from './ui.svelte.ts';
  let { label, slide = false, children }: { label: string; slide?: boolean; children: Snippet } = $props();
  let el: HTMLDivElement;
  // R12-15 (RC83): what the person typed or picked here makes the dialog dirty (a search box only filters, so it does not);
  // its primary action (Confirm, Publish, Send, a submit) commits it and makes it clean again. A dirty dialog's close asks
  // first (ui.svelte.ts closeDialog), in the bar below, never discarding the input silently.
  const PRIMARY = '.btn.primary, button[type=submit], [data-confirm], [data-cf-publish]';
  $effect(() => {
    const typed = (e: Event) => { const t = e.target as HTMLElement | null; if (t?.matches?.('input, textarea, select') && !t.matches('input[type=search], [data-no-dirty] *, [data-no-dirty]') && !t.closest('[data-dialog-ask]')) dialogGuard.dirty = true; };
    // a pick made with a button (a team chip, Add a contact route) marks itself data-dirties
    const committed = (e: Event) => { const t = e.target as Element | null; if (t?.closest?.(PRIMARY) || e.type === 'submit') { dialogGuard.dirty = false; dialogGuard.asking = false; } else if (t?.closest?.('[data-dirties]')) dialogGuard.dirty = true; };
    el.addEventListener('input', typed); el.addEventListener('change', typed); el.addEventListener('click', committed, true); el.addEventListener('submit', committed, true);
    return () => { el.removeEventListener('input', typed); el.removeEventListener('change', typed); el.removeEventListener('click', committed, true); el.removeEventListener('submit', committed, true); dialogGuard.dirty = false; dialogGuard.asking = false; };
  });
  $effect(() => { if (dialogGuard.asking) queueMicrotask(() => el.querySelector<HTMLElement>('[data-dialog-keep]')?.focus()); });
  $effect(() => {
    (el.querySelector<HTMLElement>('h2') ?? el.querySelector<HTMLElement>('[autofocus]') ?? el).focus({ preventScroll: true });
    el.scrollTop = 0;
    // R13-20 (RC39): the first required control opens in view, above the sticky foot (the Approve tick box sat under it):
    // the dialog scrolls only as far as that control needs, so the title stays as high as it can
    const d = el; requestAnimationFrame(() => { if (d?.isConnected) d.scrollTop += requiredShift(d); });
  });
  // cold test 16 C2: more below the fold casts a shadow over the dialog's foot (styles.css), so a body that scrolls says so
  const below = () => el.toggleAttribute('data-more-below', el.scrollTop + el.clientHeight < el.scrollHeight - 2);
  $effect(() => {
    below();
    const ro = new ResizeObserver(below), mo = new MutationObserver(below);
    ro.observe(el); mo.observe(el, { childList: true, subtree: true });
    el.addEventListener('scroll', below, { passive: true });
    return () => { ro.disconnect(); mo.disconnect(); el.removeEventListener('scroll', below); };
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

<div class="drawer-bg" data-dclose="1"></div><div bind:this={el} class={slide ? 'dlg slide apdrawer' : 'dlg'} role="dialog" aria-modal="true" use:modal aria-label={label} tabindex="-1">{@render children()}{#if dialogGuard.asking}<div class="callout warn dlg-ask" role="alert" data-dialog-ask><p>You entered changes here that Pacto has not kept. Close and discard them?</p><p class="actions"><button type="button" class="btn" data-dialog-keep onclick={() => (dialogGuard.asking = false)}>Keep editing</button><button type="button" class="btn danger" data-dialog-discard onclick={() => closeDialog(true)}>Discard and close</button></p></div>{/if}</div>
