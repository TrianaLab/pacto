// The crawler's own checks, never a control of the page: a route load, a link target, a copy lint, a layout rule, a demo
// state (?state=) and a sibling gap. crawl.mjs judges each where it records it, so controls-baseline.json holds none of
// them: asym.mjs compares and baseline-from-ci.mjs refreshes controls only (one rule, check-kinds.test.mjs).
export const CHECK_KINDS = new Set(['route', 'link-target', 'lint', 'layout', 'state', 'sibling', 'left']); // left: what the slice's time budget cut (crawl.mjs DEADLINE)

// routeOf(match): the route and width part of a known-defects.yaml crawler match ('^owner@(1440|390) button:…' reads
// '^owner@(1440|390)'): its text up to the first space outside a group, the part a slice's route widths are tested
// against. Tested against the route alone ('owner@'), an entry that names its widths matched no slice, so crawl.mjs never
// said FIXED? of it and a defect gone stayed listed.
export function routeOf(match) {
  let depth = 0;
  for (let i = 0; i < match.length; i++) {
    const c = match[i];
    if (c === '\\') { i++; continue; }
    if (c === '(' || c === '[') depth++; else if (c === ')' || c === ']') depth--; else if (c === ' ' && depth === 0) return match.slice(0, i);
  }
  return match;
}
