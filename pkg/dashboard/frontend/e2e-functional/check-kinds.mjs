// The crawler's own checks, never a control of the page: a route load, a link target, a copy lint, a layout rule, a demo
// state (?state=) and a sibling gap. crawl.mjs judges each where it records it, so controls-baseline.json holds none of
// them: asym.mjs compares and baseline-from-ci.mjs refreshes controls only (one rule, check-kinds.test.mjs).
export const CHECK_KINDS = new Set(['route', 'link-target', 'lint', 'layout', 'state', 'sibling']);
