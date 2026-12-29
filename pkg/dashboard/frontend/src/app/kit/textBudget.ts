// The text budget (text diet, maintainer 2026-12-29: "the dashboard abuses text everywhere"): how many words each kind of
// element may show by default, declared once here. Detail a person needs stays reachable on expand, on hover (title and
// the accessible name) or on the object's own page; it is never shown by default. e2e-functional/text-budget.mjs holds
// every route and fixture to it at 1440 and 390, and fails a visible sentence that repeats the page's own heading or scope
// and an absolute timestamp outside a tooltip or a history table.
//   row      a To do or list row: what, plus a state chip or icon, and one short meta line at most
//   card     a card, tile or plate's own words (its rows are rows; a drawing, kit/Fig or a [data-drawing] map, is held to
//            its caption)
//   chip     a chip, pill or badge: a word or two
//   caption  the line under a drawing, its answer (its question is its heading; a longer answer and the drawing's
//            how-to-read sit in How to read it, kit/Fig.svelte, which reads this budget)
export const TEXT_BUDGET = { row: 16, card: 40, chip: 4, caption: 12 } as const;
export type TextKind = keyof typeof TEXT_BUDGET;
// each kind's elements, as the detector finds them
export const TEXT_KINDS: Record<TextKind, string> = {
  row: '.mq-i, main li:not(.dcard, .card), #app li:not(.dcard, .card)',
  card: '.card:not(figure.fig2, [data-drawing]), .dcard, .tile, .plate',
  chip: '.chip, .pill, .badge',
  caption: '.iso-note, figcaption .fa, .caption',
};
// each route's own budget (W1, spec 2026-12-29 section 8): the words a page shows by default in main, at its widest
// fixture and width, counted as the text-budget job counts them. A route not named here holds to ROUTE_WORDS.
export const ROUTE_WORDS = Infinity;
export const ROUTE_BUDGET: Record<string, number> = {};
export const routeBudget = (id: string): number => ROUTE_BUDGET[id] ?? ROUTE_WORDS;
