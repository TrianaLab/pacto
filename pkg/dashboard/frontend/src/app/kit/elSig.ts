// sigOf, apart from the zoom memory (kit/zoom.ts) so the shell's dialogs read it while the zoom memory loads after the
// first paint (TestFirstLoadBudget): a selector for the item, its tag and the attributes that name it (an address, a
// label, its data-* keys)
export function sigOf(el: Element | null): string {
  if (!el || el === document.body || !el.closest('#app, .page')) return '';
  const at = [...el.attributes].filter((a) => a.name === 'href' || a.name === 'aria-label' || (a.name.startsWith('data-') && a.name !== 'data-zt'));
  return at.length ? el.tagName.toLowerCase() + at.map((a) => `[${a.name}="${CSS.escape(a.value)}"]`).join('') : '';
}
