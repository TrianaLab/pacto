// The shell lane's facts-gate allowlist (facts.arch.test.ts; unified audit round 7, lane shell): every shell file that still
// re-derives a fact, with why. Empty: the frame, palette, Home, map and entity pages read every fact through data/ selectors.
// A new entry fails review; move the file onto its selector instead.
export const SHELL_ALLOW: Record<string, ['shell', string, ('raw' | 'perm' | 'draft' | 'tally' | 'count' | 'derive' | 'await')[]]> = {};
