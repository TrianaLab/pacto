// The text budget (text diet, maintainer 2026-12-29: "the dashboard abuses text everywhere"): how many words each kind of
// element may show by default, declared once here. Detail a person needs stays reachable on expand, on hover (title and
// the accessible name) or on the object's own page; it is never shown by default. e2e-functional/text-budget.mjs holds
// every route and fixture to it at 1440 and 390, and fails a visible sentence that repeats the page's own heading or scope
// and an absolute timestamp outside a tooltip or a history table.
//   row      a To do or list row: what, plus a state chip or icon, and one short meta line at most
//   card     a card, tile or plate's own words (its rows are rows)
//   chip     a chip, pill or badge: a word or two
//   caption  the line under a drawing (a drawing's how-to-read sits in its Legend, never under it)
export const TEXT_BUDGET = { row: 16, card: 40, chip: 4, caption: 14 } as const;
export type TextKind = keyof typeof TEXT_BUDGET;
// each kind's elements, as the detector finds them
export const TEXT_KINDS: Record<TextKind, string> = {
  row: '.mq-i, main li, #app li',
  card: '.card, .tile, .plate',
  chip: '.chip, .pill, .badge',
  caption: '.iso-note, figcaption, .caption',
};
