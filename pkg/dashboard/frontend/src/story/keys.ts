// Keyboard for the demo story: → next, ← back, Esc leaves. The story never takes
// a key from a control that uses it, nor while a dialog or the palette is open.
export type StoryKey = 'next' | 'back' | 'leave';

const OWNS_KEYS = 'input, textarea, select, canvas, [contenteditable]:not([contenteditable="false"]), [role=listbox], [role=grid], [role=tree], [role=slider], [role=application]';

export function storyKey(
  e: Pick<KeyboardEvent, 'key' | 'altKey' | 'ctrlKey' | 'metaKey' | 'shiftKey'>,
  focusEl: Element | null,
  nextEnabled: boolean,
  doc: Document = document,
): StoryKey | null {
  if (e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return null;
  if (focusEl?.closest(OWNS_KEYS) || doc.querySelector('[aria-modal="true"]')) return null;
  if (e.key === 'ArrowRight') return nextEnabled ? 'next' : null;
  if (e.key === 'ArrowLeft') return 'back';
  if (e.key === 'Escape') return 'leave';
  return null;
}
