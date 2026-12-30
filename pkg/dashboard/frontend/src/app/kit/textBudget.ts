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
  card: '.card:not(figure.fig2, [data-drawing]), .dcard, .tile, .plate, .ffoot, .faside',
  chip: '.chip, .pill, .badge',
  caption: '.iso-note, figcaption .fa, .caption',
};
// each route's own budget (W1, spec #706 section 8): the most words a page shows by default in main, over every fixture and
// width the text-budget job reads, counted as it counts them. Each is the route's measured words after the text diet
// (2026-12-29) with a tenth of headroom, so a page that grows past its diet fails; a route not named here holds to
// ROUTE_WORDS. Lower a budget when a page loses words; raise one only with the words it adds justified.
export const ROUTE_WORDS = 400;
export const ROUTE_BUDGET: Record<string, Partial<Record<Fixture, number>>> = {
  'audit': { default: 440, scale1000: 440, empty: 440, long: 440 },
  'audit-chain': { default: 180, scale1000: 180, empty: 180, long: 180 },
  'build': { default: 180, scale1000: 180, empty: 180, long: 180 },
  'build-advanced': { default: 520, scale1000: 520, empty: 520, long: 520 },
  'build-catalog': { default: 1080, scale1000: 1080, empty: 1080, long: 1080 },
  'build-goal-offer': { default: 140, scale1000: 140, empty: 140, long: 140 },
  'build-golden-path': { default: 280, scale1000: 280, empty: 280, long: 280 },
  'build-offering': { default: 280, scale1000: 280, empty: 280, long: 280 },
  'build-path': { default: 140, scale1000: 140, empty: 140, long: 140 },
  'build-registry': { default: 230, scale1000: 230, empty: 230, long: 230 },
  'build-service': { default: 40, scale1000: 40, empty: 40, long: 40 },
  'build-service-one': { default: 150, scale1000: 150, empty: 150, long: 150 },
  'cluster': { default: 210, scale1000: 210, empty: 210, long: 210 },
  'compare': { default: 190, scale1000: 190, empty: 190, long: 190 },
  'contract': { default: 210, scale1000: 210, empty: 210, long: 210 },
  'delivery': { default: 220, scale1000: 220, empty: 220, long: 220 },
  'delivery-autonomy': { default: 280, scale1000: 280, empty: 280, long: 280 },
  'delivery-decision': { default: 210, scale1000: 210, empty: 210, long: 210 },
  'delivery-history': { default: 360, scale1000: 360, empty: 360, long: 360 },
  'delivery-published': { default: 250, scale1000: 250, empty: 250, long: 250 },
  'delivery-stages': { default: 160, scale1000: 160, empty: 160, long: 160 },
  'domain': { default: 140, scale1000: 140, empty: 140, long: 140 },
  'external': { default: 90, scale1000: 90, empty: 90, long: 90 },
  'external-changes': { default: 60, scale1000: 60, empty: 60, long: 60 },
  'golden-path': { default: 280, scale1000: 280, empty: 280, long: 280 },
  'golden-paths': { default: 200, scale1000: 200, empty: 200, long: 200 },
  'graph': { default: 120, scale1000: 120, empty: 120, long: 120 },
  'home': { default: 170, scale1000: 170, empty: 170, long: 170 },
  'home-drill': { default: 0, scale1000: 0, empty: 0, long: 0 },
  'home-env': { default: 170, scale1000: 170, empty: 170, long: 170 },
  'home-externals': { default: 200, scale1000: 200, empty: 200, long: 200 },
  'home-security': { default: 540, scale1000: 540, empty: 540, long: 540 },
  'home-team': { default: 160, scale1000: 160, empty: 160, long: 160 },
  'metrics': { default: 460, scale1000: 460, empty: 460, long: 460 },
  'metrics-runs': { default: 510, scale1000: 510, empty: 510, long: 510 },
  'offering': { default: 240, scale1000: 240, empty: 240, long: 240 },
  'offering-accept': { default: 100, scale1000: 100, empty: 100, long: 100 },
  'offering-create': { default: 80, scale1000: 80, empty: 80, long: 80 },
  'offerings': { default: 490, scale1000: 490, empty: 490, long: 490 },
  'owner': { default: 180, scale1000: 180, empty: 180, long: 180 },
  'person': { default: 30, scale1000: 30, empty: 30, long: 30 },
  'repository': { default: 80, scale1000: 80, empty: 80, long: 80 },
  'revision': { default: 210, scale1000: 210, empty: 210, long: 210 },
  'service': { default: 240, scale1000: 240, empty: 240, long: 240 },
  'service-changes': { default: 480, scale1000: 480, empty: 480, long: 480 },
  'service-data-box': { default: 180, scale1000: 180, empty: 180, long: 180 },
  'service-declare': { default: 140, scale1000: 140, empty: 140, long: 140 },
  'service-edit': { default: 200, scale1000: 200, empty: 200, long: 200 },
  'service-inferred': { default: 70, scale1000: 70, empty: 70, long: 70 },
  'settings': { default: 100, scale1000: 100, empty: 100, long: 100 },
  'source': { default: 130, scale1000: 130, empty: 130, long: 130 },
  'sources': { default: 150, scale1000: 150, empty: 150, long: 150 },
  'sources-connect': { default: 180, scale1000: 180, empty: 180, long: 180 },
  'stage': { default: 360, scale1000: 360, empty: 360, long: 360 },
  'target': { default: 110, scale1000: 110, empty: 110, long: 110 },
  'vulnerability': { default: 240, scale1000: 240, empty: 240, long: 240 },
  'x-add-cluster': { default: 470, scale1000: 470, empty: 470, long: 470 },
  'x-add-cluster-found': { default: 500, scale1000: 500, empty: 500, long: 500 },
  'x-agent-step1': { default: 100, scale1000: 100, empty: 100, long: 100 },
  'x-audit-chain-all': { default: 190, scale1000: 190, empty: 190, long: 190 },
  'x-build-env': { default: 450, scale1000: 450, empty: 450, long: 450 },
  'x-build-gate': { default: 410, scale1000: 410, empty: 410, long: 410 },
  'x-build-insert': { default: 270, scale1000: 270, empty: 270, long: 270 },
  'x-build-ladder': { default: 220, scale1000: 220, empty: 220, long: 220 },
  'x-build-list': { default: 520, scale1000: 520, empty: 520, long: 520 },
  'x-build-offer-built': { default: 290, scale1000: 290, empty: 290, long: 290 },
  'x-build-offer-history': { default: 170, scale1000: 170, empty: 170, long: 170 },
  'x-build-step': { default: 300, scale1000: 300, empty: 300, long: 300 },
  'x-clusters': { default: 200, scale1000: 200, empty: 200, long: 200 },
  'x-connect-argocd2': { default: 110, scale1000: 110, empty: 110, long: 110 },
  'x-connect-argocd3': { default: 110, scale1000: 110, empty: 110, long: 110 },
  'x-connect-cloud2': { default: 130, scale1000: 130, empty: 130, long: 130 },
  'x-connect-k8s2': { default: 60, scale1000: 60, empty: 60, long: 60 },
  'x-contract-2': { default: 220, scale1000: 220, empty: 220, long: 220 },
  'x-contract-dep': { default: 280, scale1000: 280, empty: 280, long: 280 },
  'x-delivery-env': { default: 350, scale1000: 350, empty: 350, long: 350 },
  'x-gp-step2': { default: 130, scale1000: 130, empty: 130, long: 130 },
  'x-gp-step3': { default: 130, scale1000: 130, empty: 130, long: 130 },
  'x-gp-step4': { default: 130, scale1000: 130, empty: 130, long: 130 },
  'x-home-inferred': { default: 420, scale1000: 420, empty: 420, long: 420 },
  'x-home-scope': { default: 170, scale1000: 170, empty: 170, long: 170 },
  'x-home-scope-team': { default: 160, scale1000: 160, empty: 160, long: 160 },
  'x-metrics-cost': { default: 160, scale1000: 160, empty: 160, long: 160 },
  'x-metrics-runs': { default: 300, scale1000: 300, empty: 300, long: 300 },
  'x-my-requests': { default: 270, scale1000: 270, empty: 270, long: 270 },
  'x-offer-step3': { default: 140, scale1000: 140, empty: 140, long: 140 },
  'x-offer-step4': { default: 140, scale1000: 140, empty: 140, long: 140 },
  'x-offerings-cat': { default: 150, scale1000: 150, empty: 150, long: 150 },
  'x-request-built': { default: 230, scale1000: 230, empty: 230, long: 230 },
  'x-request-result': { default: 70, scale1000: 70, empty: 70, long: 70 },
  'x-service-2': { default: 220, scale1000: 220, empty: 220, long: 220 },
  'x-settings-breakglass': { default: 100, scale1000: 100, empty: 100, long: 100 },
  'x-sources-cluster': { default: 160, scale1000: 160, empty: 160, long: 160 },
  'x-sources-crossplane': { default: 210, scale1000: 210, empty: 210, long: 210 },
  'x-sources-touched': { default: 160, scale1000: 160, empty: 160, long: 160 },
};
export type Fixture = 'default' | 'scale1000' | 'empty' | 'long';
export const routeBudget = (id: string, fx: Fixture): number => ROUTE_BUDGET[id]?.[fx] ?? ROUTE_WORDS;
