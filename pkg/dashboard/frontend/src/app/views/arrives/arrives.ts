// The code-editor helpers for the builder paths (#600, M12d).

// fcSize: the editor's textarea grows with its text, so the highlighted layer under it never scrolls apart from it.
export const fcSize = (t: HTMLTextAreaElement | null) => { if (!t) return; t.style.blockSize = 'auto'; t.style.blockSize = Math.max(240, t.scrollHeight + 2) + 'px'; };

// audit r3 W18: the one definition of a golden path, read by every page that names one (the builder's start list, Build's
// catalog, the golden path's own page and Offerings)
export const GP_IS = 'A golden path is a ready template for a new service, with the offerings and policies it needs, kept by your platform team.';
