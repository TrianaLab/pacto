// tours.js — the demo's two guided tours as data. tour.js runs them; boot.js offers
// them from the strip it puts beside the dashboard's Start here strip.
//
// Injected as a classic script after tour.js and before boot.js, and shipped with
// the demo and nothing else. It defines one page global, window.__pactoTours.
//
// Every step targets a data-tour anchor the dashboard's components carry (or a
// form control inside one), never a class name or a position, so a restyle of the
// dashboard cannot move the spotlight off its subject. browser-tour.spec.ts walks
// both tours on the built demo at 1440 and 390 pixels wide.
(function () {
  "use strict";

  var q = window.__pactoTour.q;
  var hashPath = window.__pactoTour.hashPath;

  // The fixture disclosure. It is owed on load, before anything is pressed: the fleet
  // is made up, and two of its properties (a config name that appears twice, a history
  // with a gap) read as bugs and are deliberate. The strip shows it at rest and the
  // fleet tour opens on it.
  var NOTICE = "Demo: a made-up fleet of services, running entirely in your browser. Two things that look like bugs are deliberate.";

  // Opt-in, never automatic: nothing below runs until a strip button is pressed, so a
  // visitor who wants to look around is never grabbed and the first paint never
  // navigates.
  //
  // Per step: `title` is the step's heading, what it shows; `text` is one sentence
  // saying what to do or look at; `hash` is the route the step needs (the recap has
  // none); `target` is what the spotlight cuts out, and when it is a list the LAST
  // selector that resolves wins, so the light follows the action from the control to
  // the screen it opened. A step with a `gate` waits for the reader to do the one
  // thing it names and has no forward button; `hold` keeps it on the answer with a
  // Continue instead of moving on, because the answer is the point; `wait` says what
  // an unsatisfied gate waits for; `skip` does the action for a reader who cannot.
  var FLEET_TOUR = [{
    title: "The guided tour",
    text: NOTICE + " The tour asks a dozen questions about this fleet and opens the screen that answers each one, so press Continue to start.",
    hash: "#/",
    target: '[data-tour="home-now"]'
  }, {
    title: "What needs you?",
    text: "Waiting for you lists what your team, payments, has to fix, decide and review, with an agent prompt beside each item.",
    hash: "#/",
    target: '[data-tour="waiting"]'
  }, {
    title: "How does the fleet fit together?",
    text: "The map groups the services by domain and draws who calls whom: a solid line is declared and observed, a dashed one declared only and a dotted one observed but never declared.",
    hash: "#/",
    target: '[data-tour="fleet-map"]'
  }, {
    title: "What state is payments-service in?",
    text: "Needs attention lists what contradicts or weakens its contract, such as a postgresql range that excludes the successor 17.0.0.",
    hash: "#/services/payments-service",
    target: '[data-tour="service-needs"]'
  }, {
    title: "What is around it?",
    text: "The drawing shows who calls payments-service and what it calls, and marks each link whose versions do not fit.",
    hash: "#/services/payments-service",
    target: '[data-tour="service-around"]'
  }, {
    title: "Will this change break anyone?",
    text: "Check a change asks who a revision would break, so type payments-service in the box and press Enter.",
    hash: "#/changes",
    target: ['[data-tour="change-pick"] input', '[data-tour="change-answer"]'],
    wait: "Waiting for the change check of payments-service to open.",
    hold: true,
    gate: function () { return hashPath() === "#/services/payments-service/changes" && !!q('[data-tour="change-answer"]'); },
    skip: function () { window.location.hash = "#/services/payments-service/changes"; }
  }, {
    title: "Who would it break?",
    text: "Bands run from the change to each verdict and are sized by consumers, and a cluster Pacto cannot see right now counts as unknown, never as compatible.",
    hash: "#/services/payments-service/changes",
    target: '[data-tour="change-answer"]'
  }, {
    title: "Which workloads have no contract?",
    text: "legacy-billing runs with no contract, so its page says which sources point at it and what a contract for it would say, and nothing is accepted until a person signs.",
    hash: "#/services/legacy-billing",
    target: '[data-tour="inferred"]'
  }, {
    title: "Who owns Stripe?",
    text: "Services call Stripe and nobody has claimed it, so its changes reach no reviewer until a person takes ownership of it.",
    hash: "#/externals/stripe",
    target: '[data-tour="external"]'
  }, {
    title: "Accept an inferred offering",
    text: "The cluster's operator read s3-bucket from a Crossplane XRD, so it stays an inferred offering nobody can request until a person accepts it.",
    hash: "#/offerings/s3-bucket",
    target: '[data-tour="offering-users"]'
  }, {
    title: "What does a provider promise?",
    text: "inventory-service has callers and dependencies of its own, and each problem or warning mark on the drawing names its cause.",
    hash: "#/services/inventory-service",
    target: '[data-tour="service-around"]'
  }, {
    title: "What can teams ask the platform for?",
    text: "Services request the postgresql offering, and Crossplane's provider creates each resource with its own cloud identity, limited to what the offering allows.",
    hash: "#/offerings/postgresql",
    target: '[data-tour="offering-users"]'
  }, {
    title: "Where do new services start?",
    text: "A golden path such as http-service is a platform team's starting point for a new service, and each path shows how many services were created from it.",
    hash: "#/offerings?tab=golden-paths",
    target: '[data-tour="golden-paths"]'
  }, {
    title: "Which clusters report here?",
    text: "This cluster is a hub: eu-prod and us-west joined it as members, and ap-dev waits until a person approves it.",
    hash: "#/sources",
    target: '[data-tour="sources-clu"]'
  }, {
    title: "Recap",
    text: "You have seen what needs you, how the fleet fits together, what state a service is in, who a change would break, which workloads have no contract, who owns an outside system, which offerings wait for a person, what the platform offers and which clusters report, all from contracts and observations.",
    href: "../examples/demo-tour/",
    linkText: "The same questions from a terminal"
  }];

  // The delivery story: the payments story (examples/story) as the engine plays it in
  // this tab. Unlike the fleet tour this one is simulated, so its first step says so.
  var DELIVERY_TOUR = [{
    title: "The delivery story",
    text: "Delivery here is simulated: there is no cluster and no promoter, records are signed with a key made in this tab and a reload starts over, so press Continue to start.",
    hash: "#/delivery",
    target: '[data-tour="delivery-answer"]'
  }, {
    title: "Environments in promotion order",
    text: "Each ladder draws a service's environments in order, with what runs on each step, what waits at a gate and what is held.",
    hash: "#/delivery",
    target: '[data-tour="ladders"]'
  }, {
    title: "What waits for a person?",
    text: "Needs you lists the changes waiting for a decision, such as a placement to confirm or a promote to approve, each with an agent prompt.",
    hash: "#/delivery",
    target: '[data-tour="needs-you"]'
  }, {
    title: "One decision in full",
    text: "Open the first change in Needs you to see where it is now and what happens when you act.",
    hash: "#/delivery",
    target: ['[data-tour="needs-you"] [data-tour="decision-link"]', '[data-tour="decision"]'],
    wait: "Waiting for a decision page to open.",
    hold: true,
    gate: function () { return hashPath().indexOf("#/delivery/decisions/") === 0 && !!q('[data-tour="decision"]'); },
    skip: function () {
      var a = q('[data-tour="needs-you"] [data-tour="decision-link"]');
      if (a) { a.click(); }
    }
  }, {
    title: "What just happened?",
    text: "Just now shows the newest changes delivery recorded, and each one is a signed record.",
    hash: "#/delivery",
    target: '[data-tour="just-now"]'
  }, {
    title: "Every step is a signed record",
    text: "History lists every promote, rollback and approval day by day, with the artifact each one moved and who signed it.",
    hash: "#/delivery/history",
    target: '[data-tour="history"]'
  }, {
    title: "A Stage on its own page",
    text: "A Stage is one service in one environment, and the page of payments in prod draws what flows into it and where it goes next.",
    hash: "#/stages/payments/prod",
    target: '[data-tour="stage"]'
  }, {
    title: "An AI agent ships like a service",
    text: "pay-agent is an AI agent with a contract like any other service, so it has callers, dependencies and Stages, and its eval suite runs as a check.",
    hash: "#/services/pay-agent",
    target: '[data-tour="service-around"]'
  }, {
    title: "What Pacto caught",
    text: "Metrics draws the demo's run records: breaking changes caught before they reached a consumer, consumers protected and what Pacto cannot judge, which never counts as clear.",
    hash: "#/metrics",
    target: '[data-tour="metrics-tiles"]'
  }, {
    title: "Which repositories run Pacto in CI?",
    text: "Repositories, on Home, lists each repository that publishes contracts and whether its CI runs Pacto.",
    hash: "#/",
    target: '[data-tour="repositories"]'
  }, {
    title: "Recap",
    text: "You saw the ladders each change climbs, the decisions that wait for a person, the signed record of every step, a Stage, an agent shipped like a service and what Pacto caught; the links below explore more.",
    links: [
      ["#/delivery/published", "What was published, and what was refused"],
      ["#/stages/payments/test", "payments in test"]
    ],
    href: "../examples/kubernetes-demo/",
    linkText: "The same story on a real cluster"
  }];

  window.__pactoTours = { notice: NOTICE, fleet: FLEET_TOUR, delivery: DELIVERY_TOUR };
})();
