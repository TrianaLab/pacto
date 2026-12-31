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
// each route's own budget per fixture (W1, spec #706 section 8): the most words a page shows by default in main under that
// fixture, at its widest width, counted as the text-budget job counts them (a disclosure's summary and a disabled control's
// why included). Each is the route's measured words (2026-12-30) with a tenth of headroom, so a page that grows past its
// diet fails under every fixture, never only under the busiest one; a route or fixture not named here holds to
// ROUTE_WORDS. Lower a budget when a page loses words; raise one only with the words it adds justified.
// W5 P2 (#706 D13): a part of Build > The platform (Data sources, its connect and source pages, Add a cluster) draws the
// scene's parts bar, "Data sources Clusters Agent access Safety rules" (7 words), so each of those routes' budgets that
// the bar tipped over is raised by one step of ten, the words it adds; Data sources' empty fixture by two, as it also
// draws the folded switches of Pacto's own reads that moved there from Settings ("What Pacto reads ...", 9 words).
export const ROUTE_WORDS = 400;
export const ROUTE_BUDGET: Record<string, Partial<Record<Fixture, number>>> = {
  'audit': { default: 490, scale1000: 490, empty: 100, long: 490 },
  'audit-chain': { default: 200, scale1000: 200, empty: 120, long: 200 },
  'build': { default: 190, scale1000: 190, empty: 190, long: 190 },
  'build-advanced': { default: 520, scale1000: 460, empty: 160, long: 500 },
  'build-catalog': { default: 1090, scale1000: 1000, empty: 440, long: 1070 },
  'build-goal-offer': { default: 150, scale1000: 170, empty: 150, long: 150 },
  'build-golden-path': { default: 310, scale1000: 310, empty: 40, long: 310 },
  'build-offering': { default: 300, scale1000: 250, empty: 40, long: 250 },
  'build-path': { default: 150, scale1000: 160, empty: 110, long: 150 },
  'build-registry': { default: 240, scale1000: 240, empty: 70, long: 240 },
  'build-service': { default: 40, scale1000: 40, empty: 30, long: 40 },
  'build-service-one': { default: 140, scale1000: 140, empty: 50, long: 140 },
  'cluster': { default: 230, scale1000: 230, empty: 30, long: 230 },
  'compare': { default: 200, scale1000: 200, empty: 50, long: 200 },
  'contract': { default: 340, scale1000: 340, empty: 30, long: 340 },
  'delivery': { default: 240, scale1000: 240, empty: 120, long: 240 },
  'delivery-autonomy': { default: 290, scale1000: 290, empty: 220, long: 290 },
  'delivery-decision': { default: 210, scale1000: 210, empty: 30, long: 210 },
  'delivery-history': { default: 410, scale1000: 410, empty: 70, long: 410 },
  'delivery-published': { default: 260, scale1000: 270, empty: 70, long: 260 },
  'delivery-stages': { default: 170, scale1000: 170, empty: 120, long: 170 },
  'domain': { default: 150, scale1000: 170, empty: 30, long: 150 },
  'external': { default: 110, scale1000: 110, empty: 100, long: 110 },
  'external-changes': { default: 60, scale1000: 60, empty: 40, long: 60 },
  'golden-path': { default: 300, scale1000: 300, empty: 40, long: 300 },
  'golden-paths': { default: 200, scale1000: 200, empty: 120, long: 200 },
  'graph': { default: 120, scale1000: 120, empty: 50, long: 120 },
  'home': { default: 210, scale1000: 210, empty: 140, long: 210 },
  'home-drill': { default: 10, scale1000: 10, empty: 10, long: 10 },
  'home-env': { default: 210, scale1000: 210, empty: 130, long: 210 },
  'home-externals': { default: 230, scale1000: 230, empty: 160, long: 230 },
  'home-security': { default: 620, scale1000: 600, empty: 350, long: 620 },
  'home-team': { default: 200, scale1000: 200, empty: 120, long: 200 },
  'metrics': { default: 390, scale1000: 390, empty: 540, long: 390 },
  'metrics-runs': { default: 510, scale1000: 510, empty: 110, long: 510 },
  'offering': { default: 260, scale1000: 220, empty: 30, long: 220 },
  'offering-accept': { default: 110, scale1000: 120, empty: 40, long: 110 },
  'offering-create': { default: 80, scale1000: 80, empty: 60, long: 80 },
  'offerings': { default: 590, scale1000: 590, empty: 90, long: 590 },
  'owner': { default: 200, scale1000: 200, empty: 30, long: 200 },
  'person': { default: 30, scale1000: 30, empty: 30, long: 30 },
  'repository': { default: 120, scale1000: 120, empty: 30, long: 120 },
  'revision': { default: 340, scale1000: 340, empty: 30, long: 340 },
  'service': { default: 270, scale1000: 270, empty: 30, long: 270 },
  'service-changes': { default: 510, scale1000: 440, empty: 50, long: 510 },
  'service-data-box': { default: 170, scale1000: 170, empty: 40, long: 170 },
  'service-declare': { default: 100, scale1000: 150, empty: 30, long: 100 },
  'service-edit': { default: 190, scale1000: 180, empty: 30, long: 190 },
  'service-inferred': { default: 90, scale1000: 90, empty: 30, long: 90 },
  'settings': { default: 120, scale1000: 120, empty: 130, long: 120 },
  'source': { default: 160, scale1000: 170, empty: 30, long: 160 },
  'sources': { default: 160, scale1000: 170, empty: 170, long: 160 },
  'sources-connect': { default: 180, scale1000: 180, empty: 180, long: 180 },
  'stage': { default: 410, scale1000: 410, empty: 30, long: 410 },
  'target': { default: 120, scale1000: 120, empty: 60, long: 120 },
  'vulnerability': { default: 260, scale1000: 260, empty: 40, long: 260 },
  'x-add-cluster': { default: 190, scale1000: 510, empty: 150, long: 190 },
  'x-add-cluster-found': { default: 220, scale1000: 540, empty: 180, long: 220 },
  'x-agent-step1': { default: 100, scale1000: 100, empty: 100, long: 100 },
  'x-audit-chain-all': { default: 210, scale1000: 210, empty: 150, long: 210 },
  'x-build-env': { default: 420, scale1000: 520, empty: 140, long: 420 },
  'x-build-gate': { default: 300, scale1000: 430, empty: 140, long: 300 },
  'x-build-insert': { default: 290, scale1000: 290, empty: 140, long: 290 },
  'x-build-ladder': { default: 240, scale1000: 240, empty: 140, long: 240 },
  'x-build-list': { default: 520, scale1000: 450, empty: 160, long: 500 },
  'x-build-offer-built': { default: 360, scale1000: 360, empty: 40, long: 360 },
  'x-build-offer-history': { default: 180, scale1000: 180, empty: 40, long: 180 },
  'x-build-step': { default: 380, scale1000: 380, empty: 140, long: 380 },
  'x-clusters': { default: 180, scale1000: 210, empty: 150, long: 180 },
  'x-connect-argocd2': { default: 90, scale1000: 90, empty: 130, long: 90 },
  'x-connect-argocd3': { default: 50, scale1000: 50, empty: 130, long: 50 },
  'x-connect-cloud2': { default: 110, scale1000: 110, empty: 120, long: 110 },
  'x-connect-k8s2': { default: 70, scale1000: 70, empty: 80, long: 70 },
  'x-contract-2': { default: 350, scale1000: 350, empty: 30, long: 350 },
  'x-contract-dep': { default: 410, scale1000: 410, empty: 30, long: 410 },
  'x-delivery-env': { default: 340, scale1000: 380, empty: 150, long: 340 },
  'x-gp-step2': { default: 120, scale1000: 120, empty: 130, long: 120 },
  'x-gp-step3': { default: 120, scale1000: 120, empty: 130, long: 120 },
  'x-gp-step4': { default: 120, scale1000: 120, empty: 130, long: 120 },
  'x-home-inferred': { default: 500, scale1000: 480, empty: 270, long: 500 },
  'x-home-scope': { default: 210, scale1000: 210, empty: 140, long: 210 },
  'x-home-scope-team': { default: 200, scale1000: 200, empty: 120, long: 200 },
  'x-metrics-cost': { default: 170, scale1000: 170, empty: 80, long: 170 },
  'x-metrics-runs': { default: 310, scale1000: 310, empty: 90, long: 310 },
  'x-my-requests': { default: 270, scale1000: 270, empty: 40, long: 270 },
  'x-offer-step3': { default: 150, scale1000: 160, empty: 150, long: 150 },
  'x-offer-step4': { default: 150, scale1000: 160, empty: 150, long: 150 },
  'x-offerings-cat': { default: 150, scale1000: 140, empty: 80, long: 140 },
  'x-request-built': { default: 290, scale1000: 290, empty: 30, long: 290 },
  'x-request-result': { default: 70, scale1000: 70, empty: 30, long: 70 },
  'x-service-2': { default: 240, scale1000: 240, empty: 30, long: 240 },
  'x-settings-breakglass': { default: 120, scale1000: 120, empty: 130, long: 120 },
  'x-sources-cluster': { default: 170, scale1000: 180, empty: 180, long: 170 },
  'x-sources-crossplane': { default: 220, scale1000: 230, empty: 230, long: 220 },
  'x-sources-touched': { default: 130, scale1000: 140, empty: 180, long: 130 },
};
export type Fixture = 'default' | 'scale1000' | 'empty' | 'long';
export const routeBudget = (id: string, fx: Fixture): number => ROUTE_BUDGET[id]?.[fx] ?? ROUTE_WORDS;
