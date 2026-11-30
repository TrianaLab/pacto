// Keyboard for the demo story: → next, ← back, Esc leaves. The story never takes
// a key from a control that uses it or has already handled it, nor while a dialog or
// the palette is open.
export type StoryKey = 'next' | 'back' | 'leave';

const OWNS_KEYS = 'input, textarea, select, canvas, [contenteditable]:not([contenteditable="false"]), [role=listbox], [role=grid], [role=tree], [role=slider], [role=application]';

// Focus on an open menu's button, or inside what it opened: Escape closes the menu.
function inOpenMenu(focusEl: Element | null, doc: Document): boolean {
  if (!focusEl) return false;
  if (focusEl.getAttribute('aria-expanded') === 'true') return true;
  return [...doc.querySelectorAll('[aria-expanded="true"][aria-controls]')]
    .some((c) => doc.getElementById(c.getAttribute('aria-controls') ?? '')?.contains(focusEl));
}

export function storyKey(
  e: Pick<KeyboardEvent, 'key' | 'altKey' | 'ctrlKey' | 'metaKey' | 'shiftKey'> & { defaultPrevented?: boolean },
  focusEl: Element | null,
  nextEnabled: boolean,
  doc: Document = document,
): StoryKey | null {
  if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return null;
  if (focusEl?.closest(OWNS_KEYS) || doc.querySelector('[aria-modal="true"], dialog[open]') || inOpenMenu(focusEl, doc)) return null;
  if (e.key === 'ArrowRight') return nextEnabled ? 'next' : null;
  if (e.key === 'ArrowLeft') return 'back';
  if (e.key === 'Escape') return 'leave';
  return null;
}
