// The mockup's code-editor helpers for the builder paths (#600, M12d).

// fcSize: the editor's textarea grows with its text, so the highlighted layer under it never scrolls apart from it.
export const fcSize = (t: HTMLTextAreaElement | null) => { if (!t) return; t.style.blockSize = 'auto'; t.style.blockSize = Math.max(240, t.scrollHeight + 2) + 'px'; };
