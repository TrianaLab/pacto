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
// each route's own budget (W1, spec #706 section 8): the most words a page shows by default in main, over every fixture and
// width the text-budget job reads, counted as it counts them. Each is the route's measured words after the text diet
// (2026-12-29) with a tenth of headroom, so a page that grows past its diet fails; a route not named here holds to
// ROUTE_WORDS. Lower a budget when a page loses words; raise one only with the words it adds justified.
export const ROUTE_WORDS = 400;
export const ROUTE_BUDGET: Record<string, number> = {
  'audit': 440,
  'audit-chain': 180,
  'build': 180,
  'build-advanced': 520,
  'build-catalog': 1080,
  'build-goal-offer': 140,
  'build-golden-path': 280,
  'build-offering': 280,
  'build-path': 140,
  'build-registry': 230,
  'build-service': 40,
  'build-service-one': 150,
  'cluster': 210,
  'compare': 190,
  'contract': 210,
  'delivery': 220,
  'delivery-autonomy': 280,
  'delivery-decision': 210,
  'delivery-history': 360,
  'delivery-published': 250,
  'delivery-stages': 160,
  'domain': 140,
  'external': 90,
  'external-changes': 60,
  'golden-path': 280,
  'golden-paths': 200,
  'graph': 120,
  'home': 170,
  'home-drill': 0,
  'home-env': 170,
  'home-externals': 200,
  'home-security': 540,
  'home-team': 160,
  'metrics': 460,
  'metrics-runs': 510,
  'offering': 240,
  'offering-accept': 100,
  'offering-create': 80,
  'offerings': 490,
  'owner': 180,
  'person': 30,
  'repository': 80,
  'revision': 210,
  'service': 240,
  'service-changes': 480,
  'service-data-box': 180,
  'service-declare': 140,
  'service-edit': 200,
  'service-inferred': 70,
  'settings': 100,
  'source': 130,
  'sources': 150,
  'sources-connect': 180,
  'stage': 360,
  'target': 110,
  'vulnerability': 240,
  'x-add-cluster': 470,
  'x-add-cluster-found': 500,
  'x-agent-step1': 100,
  'x-audit-chain-all': 190,
  'x-build-env': 450,
  'x-build-gate': 410,
  'x-build-insert': 270,
  'x-build-ladder': 220,
  'x-build-list': 520,
  'x-build-offer-built': 290,
  'x-build-offer-history': 170,
  'x-build-step': 300,
  'x-clusters': 200,
  'x-connect-argocd2': 110,
  'x-connect-argocd3': 110,
  'x-connect-cloud2': 130,
  'x-connect-k8s2': 60,
  'x-contract-2': 220,
  'x-contract-dep': 280,
  'x-delivery-env': 350,
  'x-gp-step2': 130,
  'x-gp-step3': 130,
  'x-gp-step4': 130,
  'x-home-inferred': 420,
  'x-home-scope': 170,
  'x-home-scope-team': 160,
  'x-metrics-cost': 160,
  'x-metrics-runs': 300,
  'x-my-requests': 270,
  'x-offer-step3': 140,
  'x-offer-step4': 140,
  'x-offerings-cat': 150,
  'x-request-built': 230,
  'x-request-result': 70,
  'x-service-2': 220,
  'x-settings-breakglass': 100,
  'x-sources-cluster': 160,
  'x-sources-crossplane': 210,
  'x-sources-touched': 160,
};
export const routeBudget = (id: string): number => ROUTE_BUDGET[id] ?? ROUTE_WORDS;
