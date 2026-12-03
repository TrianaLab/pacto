// tours.js — the demo's two guided tours as data, and the simulated delivery world
// their gates read: the engine's answers, the person signed in and the sign-in
// dialog the dashboard opens instead of leaving for a real login. tour.js runs them;
// boot.js offers them.
//
// Injected as a classic script after tour.js and before boot.js, and shipped with
// the demo and nothing else. It defines one page global, window.__pactoTours.
(function () {
  "use strict";

  var q = window.__pactoTour.q;
  var hashPath = window.__pactoTour.hashPath;
  // legacy-billing's page: the inferred service key, encoded as the services list links it.
  var BILLING = "#/fleet/services/k8s:5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11%252Fshop%252FDeployment%252Flegacy-billing";
  var STRIPE = "#/fleet/externals/stripe";
  var XBUCKET = "#/fleet/services/ghcr.io%252Facme%252Fpacto-inferred%252Fcrossplane-5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11%2Fxbucket";

  var style = document.createElement("style");
  style.textContent =
    "#pacto-signin{max-width:min(92vw,28rem);border:1px solid #475569;border-radius:14px;background:#1e293b;color:#e2e8f0;" +
    "font:400 .875rem/1.45 system-ui,-apple-system,'Segoe UI',sans-serif;padding:1rem 1.1rem}" +
    "#pacto-signin::backdrop{background:rgba(15,23,42,.62)}" +
    "#pacto-signin h2{font-size:1rem;margin:0 0 .5rem}" +
    "#pacto-signin p{margin:.5rem 0}" +
    "#pacto-signin button{appearance:none;cursor:pointer;font:inherit;text-align:left;width:100%;border:1px solid #475569;" +
    "background:none;color:#e2e8f0;border-radius:10px;padding:.45rem .7rem}" +
    "#pacto-signin button[aria-current]{border-color:#a5b4fc}" +
    "#pacto-signin button:hover{background:rgba(148,163,184,.2)}" +
    "#pacto-signin button:focus-visible{outline:2px solid #a5b4fc;outline-offset:2px}";
  document.head.appendChild(style);

  // The fixture disclosure. It is owed on load, before anything is pressed, because
  // the fast path from the home page's primary call to action never passes the
  // explainer: the fleet is fabricated, and two of its properties (a degraded-source
  // banner, a config name that appears twice) read as bugs and are deliberate. This
  // strip is the only place that visitor is ever told, so the notice is the strip's
  // resting state and the tour never takes it away -- it reappears the moment the
  // tour exits.
  var NOTICE = "Demo: a made-up fleet of services, running entirely in your browser. Two things that look like bugs are deliberate.";

  // The walkthrough. A visitor who arrives from the home page's call to action gets a
  // dashboard of a fleet they have never seen, and no amount of labelling tells them
  // what any of it is FOR. So the strip offers a tour: a few questions, one action per step, each driving
  // the real app to the screen that answers it. Nothing is simulated -- every step is a
  // route this dashboard already serves, read against the fixture.
  //
  // It is a HARD gate rather than a slideshow. A stepper whose text advances while the
  // reader watches teaches nothing; each step here names one thing to do and the tour
  // does not move until the app is in the state that proves it was done.
  //
  // And when it IS in that state, the tour moves ITSELF. The gate is an observation, so
  // a Next button after it asks the reader to confirm a thing the tour just watched them
  // do -- the step twice, once for real and once for the stepper. A step with no action
  // to observe (the opening notice, the closing hand-off) keeps a real button, because
  // there is nothing there to watch for and an auto-advance would flash past unread.
  // That is decided by whether the step HAS a gate, never by its number.
  //
  // Except where the gate IS the answer. On three of these steps the thing the reader
  // did produces the screen the step was about -- the service in full, the field-by-field
  // comparison that says Breaking, the neighborhood the change reaches -- and the step
  // after it navigates away. Moving on a second later shows them the breaking change and
  // then takes it away before it can be read, which is the one outcome worse than making
  // them press a button. So those steps HOLD: the tour still detects the action, still
  // says so, and then hands over a Continue the reader presses when they have finished
  // looking. The button is never a confirmation that the step happened -- the tour
  // already knows that -- only a way to say "I have read this".
  //
  // Every gated step still carries `skip`: a gate the reader cannot clear is a trap, so
  // skip performs the same action programmatically, landing them on the screen a
  // performer reaches rather than one behind it.
  //
  // Opt-in, never automatic: nothing below runs until "Take the guided tour" is
  // pressed. A visitor who wants to poke around is never grabbed, and -- because the
  // route change lives behind that press -- the first paint still never navigates.
  //
  // This lives in tours.js, which ships with the demo and nothing else, so a real
  // deployment cannot show it even by mistake -- there is no flag to set wrong.
  //
  // Per step: `title` is the step's heading, what it shows; `text` is one sentence
  // saying what to do or look at; `hash` is the route the step needs (the last has none, it is about where
  // to go next rather than about a screen); `target` is what the spotlight cuts out,
  // and when it is a list the LAST selector that resolves wins, so the light follows
  // the action from a search box to the result it produced; `gate` is the predicate
  // that both proves the step was done and moves the tour on, so a step that HAS one
  // has no forward button at all; `hold` marks the gates whose result is the point, which
  // reveal a Continue instead of moving; `wait` is what an unsatisfied gate is waiting
  // for, because a tour that sits there wanting something it has not named is a wall.
  var FLEET_TOUR = [{
    title: "The guided tour",
    text: NOTICE + " The tour asks twenty questions about this fleet and opens the screen that answers each one, so press Continue to start.",
    hash: "#/fleet",
    target: "#ov-answer"
  }, {
    title: "What is running?",
    text: "This list is every service Pacto found in its contracts, with its owner: type payments in the search box and press Enter.",
    // Home holds the list as its Every service fold (#600 P24).
    hash: "#/fleet?groupBy=domain&showing=all&fold=services",
    target: '[data-testid="svc-search"]',
    wait: "Waiting for a search that narrows the list to payments-service.",
    gate: function () { return /[?&]text=[^&]/.test(window.location.hash) && !!paymentsLink(); },
    skip: function () {
      var i = q('[data-testid="svc-search"]');
      if (!i) { window.location.hash = "#/fleet/services?text=payments"; return; }
      setValue(i, "payments");
      // Blur first: the suggestion popup closes on blur, and left open it covers the
      // very list the next step asks the reader to click in.
      i.blur();
      if (i.form) { i.form.requestSubmit(); }
    }
  }, {
    title: "What state is it in?",
    text: "To see one service in full, open payments-service from the list: what it declares, every revision it has published and what was observed about the targets running it.",
    // The path alone: the reader's own search stays in the query.
    hash: "#/fleet",
    // The link, then -- once it has been followed and the link no longer exists -- the
    // summary it opened. Without the second entry the light goes out at the moment the
    // step asks the reader to look at something.
    target: ['[data-testid="service-list"] a[href$="/fleet/services/payments-service"]', "#sec-operational-summary"],
    wait: "Waiting for the payments-service page to open.",
    hold: true,
    gate: function () { return hashPath() === "#/fleet/services/payments-service"; },
    skip: function () {
      var a = paymentsLink();
      if (a) { a.click(); } else { window.location.hash = "#/fleet/services/payments-service"; }
    }
  }, {
    title: "Will this change break anyone?",
    text: "Change analysis compares two revisions of payments-service field by field, so first set Earlier revision to the oldest one, 1.0.0.",
    hash: "#/fleet/changes/payments-service",
    target: "#impact-old-rev",
    wait: "Waiting for the oldest revision to be chosen as the earlier one.",
    gate: function () { return oldestChosen(); },
    skip: function () {
      // The oldest revision is the last option, and against the newest (already the
      // default on the right-hand selector) it is the pair that actually breaks. The
      // picker is the themed listbox: open it and pick its last option.
      pickLast(q("#impact-old-rev"));
    }
  }, {
    title: "Will this change break anyone?",
    text: "Now press Compare revisions and look for the verdict: removing an API path is breaking, while adding an optional one is not.",
    hash: "#/fleet/changes/payments-service",
    // The button, then the comparison it produced: this is the step the whole tour is
    // for, and leaving the light on the form while the bubble says to read the verdict
    // points at the wrong half of the screen.
    target: ['#sec-revisions button[type=submit]', '[data-testid="changes-answer"]'],
    wait: "Waiting for the comparison to run.",
    hold: true,
    gate: function () { return !!q('[data-testid="changes-answer"]'); },
    skip: function () {
      var f = q("#sec-revisions");
      if (f) { f.requestSubmit(); }
    }
  }, {
    // The same page asks a second question: not "does this revision break anyone" but
    // "what if this service went away". redis is the demo service with both required
    // and optional dependents, so the answer fills the Breaks and May degrade lanes.
    // The event form opens on "becomes unavailable", so pressing Ask is the one action.
    title: "What if redis went down?",
    text: "Change analysis also asks what happens if a service becomes unavailable, so press Ask and read who breaks in the Breaks lane and who may degrade in the May degrade lane.",
    hash: "#/fleet/changes/redis?mode=event",
    target: ['#sec-revisions button[type=submit]', '[data-testid="changes-answer"]'],
    wait: "Waiting for the question about redis to be answered.",
    hold: true,
    // An event answer has no field-level diff, which keeps the comparison the previous
    // step left on screen from passing for this one.
    gate: function () { return hashPath() === "#/fleet/changes/redis" && !!q('[data-testid="changes-answer"]') && !q('[data-testid="changes-what-changed"]'); },
    skip: function () {
      var f = q("#sec-revisions");
      if (f) { f.requestSubmit(); }
    }
  }, {
    // Only something to read: the link answers on load and opens the consumers that
    // break, each with the resources it holds on the offering and their phase.
    title: "What if postgresql were removed?",
    text: "A removal also names what each consumer holds on the service, so each service that breaks without postgresql lists its resources there with the phase each one is in.",
    hash: "#/fleet/changes/postgresql?event=removed&outcome=breaks",
    target: ["#sec-affected-consumers", "#sec-affected-consumers .why-resources"]
  }, {
    // platform-http-policy has two revisions, so the default pair is already 1.0.0 to
    // 1.0.1 and pressing Compare revisions is the one action.
    title: "Does a policy change reach anyone?",
    text: "A policy is a contract too, so press Compare revisions to ask who the change from platform-http-policy 1.0.0 to 1.0.1 reaches.",
    hash: "#/fleet/changes/platform-http-policy",
    target: ['#sec-revisions button[type=submit]', '[data-testid="changes-answer"]'],
    wait: "Waiting for the comparison to run.",
    hold: true,
    gate: function () { return hashPath() === "#/fleet/changes/platform-http-policy" && !!q('[data-testid="changes-what-changed"]'); },
    skip: function () {
      var f = q("#sec-revisions");
      if (f) { f.requestSubmit(); }
    }
  }, {
    // Every policy reference in the demo is unpinned, so the honest answer is partial
    // and names no referrer: a reader should see why rather than an empty "nobody".
    title: "Why is the policy answer partial?",
    text: "The services that reference the policy do not pin a revision of it, so Pacto cannot tell which one they check against: Incomplete evidence lists this as POLICY_REF_CONSUMERS_UNRESOLVED and the gate asks a person to review them.",
    hash: "#/fleet/changes/platform-http-policy",
    target: '[data-testid="changes-limitations"]'
  }, {
    // Only something to read. A version names no single artifact, so the answer says
    // which digest to name instead of reading delivery evidence it cannot identify.
    title: "Did this deployment regress?",
    text: "A regression is your hypothesis about a revision, and because 2.0.1 is a version rather than an artifact digest, the Delivery evidence section says which digest to name before Pacto reads what delivery recorded.",
    hash: "#/fleet/changes/payments-service?event=regressed&rev=2.0.1",
    target: "#sec-delivery-evidence"
  }, {
    // Only something to read. The story's payments 2.4.2 named by its artifact digest:
    // test listed it as failed and rolled it back, and the section cites both.
    title: "What did delivery record against it?",
    text: "Named by its artifact digest, the payments 2.4.2 the story shipped to test has Delivery evidence: test lists it as failed and rolled it back after its check found a call its contract never declares.",
    hash: "#/fleet/changes/registry.example%252Fstory%2Fpayments?event=regressed&rev=sha256:8a546c97f01eaf63f347bc82363161ac374198d6fc023845b98278b64027676c",
    target: "#sec-delivery-evidence"
  }, {
    title: "Who does a change reach?",
    text: "The operational graph is the whole fleet on one map, from what contracts declare and from what Pacto observed, so start by typing orders in the search box and press Enter on orders-service.",
    hash: "#/fleet/graph",
    target: '[data-testid="fleet-map-search"] input[type=search]',
    wait: "Waiting for the map to focus orders-service.",
    gate: function () { return !!q('[data-testid="fleet-map-focus"]'); },
    skip: function () { window.location.hash = "#/fleet/graph/service/orders-service"; }
  }, {
    title: "Who does a change reach?",
    text: "Open orders-service on the map to see what calls it on the left, what it calls on the right and what was only observed.",
    // The search already focused it; a reader who skipped arrives on the same route.
    hash: "#/fleet/graph/service/orders-service",
    target: ['[data-testid="fleet-map"] canvas[role="img"]', '[data-testid="fleet-map-focus"]'],
    wait: "Waiting for the map to focus orders-service.",
    hold: true,
    gate: function () { return !!q('[data-testid="fleet-map-focus"]'); },
    skip: function () { window.location.hash = "#/fleet/graph/service/orders-service"; }
  }, {
    // Only something to read: the Changes section filtered to owner changes, where
    // the 2.1.0 handover reads as a change rather than a dispute.
    title: "Who owns payments-service now?",
    text: "Its 2.1.0 revision handed payments-service from team/payments to payments-team, so the Changes section lists an owner change, the service ranks under payments-team and nothing reads as a dispute.",
    target: "#sec-changes",
    hash: "#/fleet/services/payments-service?changesKind=owner"
  }, {
    // Also only something to read: a change gets a time only from a signed delivery
    // record of its revision reaching a Stage.
    title: "When did a change reach production?",
    text: "On the story's payments service each change says when its revision reached a Stage, from signed delivery records: 2.3.0 reached prod and 3.0.0 reached test.",
    target: '#sec-changes [data-testid="service-change-reached"]',
    hash: "#/fleet/services/registry.example%252Fstory%2Fpayments?section=changes"
  }, {
    // Nothing to do here, only something to read, so it keeps a real button like the
    // opening notice: an auto-advance would flash the rows past unread.
    title: "What does a provider promise?",
    text: "Each service that uses inventory-service shows whether it gets the guarantees it requires (met, refused or not verified), and its stock-feed interface is marked past its sunset.",
    hash: "#/fleet/services/inventory-service",
    target: '[data-testid="service-relationships"]'
  }, {
    // Only something to read: the demo cluster is a hub, and its Clusters block lists
    // the members that joined through the registry, the one waiting for a person and
    // the candidate clusters the hub's Argo CD and Cluster API know.
    title: "Which clusters report here?",
    text: "This cluster is a hub: eu-prod and us-west joined it through the registry once a person approved their keys, and ap-dev waits under Clusters until someone who may approve it runs the command its Approve button shows, while Candidate clusters lists what Argo CD and Cluster API already know and Get ApplicationSet hands you the file that installs Pacto on each one.",
    hash: "#/fleet/sources",
    target: '[data-testid="source-clusters"]'
  }, {
    // Also only something to read: the row says what the path gives and how many
    // services were created from it.
    title: "Where do new services start?",
    text: "http-service is a golden path, a platform team's starting point for a new HTTP API: gift-cards was created from it, and the fleet never counts the path as a running service.",
    hash: "#/fleet/golden-paths",
    target: '[data-testid="golden-path-list"] tbody tr'
  }, {
    // Only something to read: who signed each provider, the same mark for every
    // publisher; a copied catalog keeps its signer (515-S8).
    title: "Who signed this offering?",
    text: "The line under postgresql names who signed its providers, a trianalab workflow and the organization's key, and an offering catalog copied in through the catalog start of pacto block plan keeps its publisher's signature, so it reads unverified until your publisher rule accepts that signer.",
    hash: "#/fleet/offerings",
    target: '[data-testid="offering-list"] tbody tr:has(a[href$="/fleet/offerings/postgresql"]) [data-testid="offering-publisher"]'
  }, {
    // Only something to read: the offering's availability per environment, from
    // the targets of its two providers and what their consumers report.
    title: "Is postgresql available where it runs?",
    text: "Availability says where the postgresql offering answers: production is available because both providers' targets report it, and staging is unknown because the only postgresql evidence there is three days old.",
    hash: "#/fleet/offerings/postgresql",
    target: '[data-testid="availability"]'
  }, {
    // Also only something to read: 16.1.0 names 17.0.0 as its successor and the demo
    // ships it, so each consumer's range is checked against it.
    title: "Can its consumers move to 17.0.0?",
    text: "PostgreSQL 16.1.0 names 17.0.0 as its successor, and each consumer whose range stops at 16 says excludes successor, so its owner widens the range before 16.1.0 reaches its sunset.",
    hash: "#/fleet/offerings/postgresql",
    target: '[data-testid="offering-consumer"]'
  }, {
    // The offering page's own action asks the question for every provider at once, and
    // the answer is the point, so the step holds on it.
    title: "What breaks if postgresql goes down?",
    text: "Press What if it becomes unavailable? to ask who breaks if both providers of postgresql go down at once.",
    hash: "#/fleet/offerings/postgresql",
    target: ['.page-hd-actions a[href*="offering=postgresql"]', '[data-testid="changes-answer"]'],
    wait: "Waiting for the question about the postgresql offering to be answered.",
    hold: true,
    gate: function () { return hashPath() === "#/fleet/changes" && /[?&]offering=postgresql\b/.test(window.location.hash) && !!q('[data-testid="changes-answer"]'); },
    skip: function () {
      var a = q('.page-hd-actions a[href*="offering=postgresql"]');
      if (a) { a.click(); } else { window.location.hash = "#/fleet/changes?offering=postgresql&event=unavailable"; }
    }
  }, {
    // legacy-billing is a Deployment no contract describes: the inferred services list
    // links it, and its page is where a person declares it.
    title: "Which workloads have no contract?",
    text: "Pacto lists the workloads it found running with no contract as inferred services, so open legacy-billing from the list.",
    hash: "#/fleet?groupBy=domain&showing=all&fold=services&declaration=inferred",
    target: ['main a[href*="legacy-billing"]', '[data-testid="inferred-workload"]'],
    wait: "Waiting for the legacy-billing page to open.",
    gate: function () { return hashPath() === BILLING; },
    skip: function () {
      var a = q('main a[href*="legacy-billing"]');
      if (a) { a.click(); } else { window.location.hash = BILLING; }
    }
  }, {
    // The panel asks for the plan only once it opens, read as the person signed in.
    title: "What would declaring it publish?",
    text: "Open Declare this service to read the pacto.yaml that pacto block publish would publish, with the payments-service range the cluster read proposes.",
    hash: BILLING,
    target: ['[data-testid="declare-panel"] > summary', '[data-testid="declare-ranges"]'],
    wait: "Waiting for the declaration plan to load.",
    gate: function () { return hashPath() === BILLING && !!q('[data-testid="declare-ranges"]'); },
    skip: function () {
      var s = q('[data-testid="declare-panel"] > summary');
      if (s) { s.click(); }
    }
  }, {
    // Nobody signs in the demo, so the plan is saved as a draft; the result names the
    // command a person accepts it with, and the draft joins the list below.
    title: "What would declaring it publish?",
    text: "Nobody signs in the demo, so press Save draft and read the command a person who may update legacy-billing accepts draft-1 with.",
    hash: BILLING,
    target: ['[data-testid="declare-save-draft"]', '[data-testid="declare-result"]'],
    wait: "Waiting for the draft to be saved.",
    hold: true,
    gate: function () { return !!q('[data-testid="declare-result"]'); },
    skip: function () {
      var b = q('[data-testid="declare-save-draft"]');
      if (b) { b.click(); }
    }
  }, {
    // An unclaimed external system is routed for routing only; a person's claim
    // publishes the contract that names its owner (517-S5).
    title: "Who owns stripe?",
    text: "stripe has consumers and no owner, so attention routes it to the installation's default approvers until a person presses Claim, names the owning team and signs.",
    hash: STRIPE,
    target: '[data-testid="external-owner"]'
  }, {
    // The cluster's operator maps each XRD to an inferred offering, listed muted and
    // never consumable until a person accepts it as a declared offering (515-S4).
    title: "Accept an inferred offering",
    text: "The cluster's operator read xbucket from a Crossplane XRD, so it stays an inferred offering nobody can consume until a person sets its version and owner under Accept this offering and signs the plan.",
    hash: XBUCKET,
    target: '[data-testid="offering-accept"]'
  }, {
    title: "Recap",
    text: "You have now seen what runs, what state it is in, whether a change breaks anyone, what happens if a service goes away or regresses, who a change reaches, who owns a service and when its changes reached a Stage, what a provider promises, which clusters report here, where new services start, whether a platform offering is available and who can move off it, how a workload with no contract is declared and who owns an external system, all from contracts and observations.",
    href: "../examples/dashboard-demo/#step-3-of-3-ask-the-same-questions-from-a-terminal",
    linkText: "The same questions from a terminal"
  }];


  // ---- the delivery story -----------------------------------------------------
  //
  // A second, opt-in tour: the payments story (examples/story) in two acts --
  // pactify a plain service, then what that unlocks -- as five moments, with the
  // rest under "explore more". Unlike the fleet tour, this one IS simulated: there
  // is no cluster and no promoter, so the strip says so on every delivery screen.
  // Its gates read the engine's own answers rather than the DOM, through the same
  // __pactoServe the dashboard calls, so a gate means the story moved, not that a
  // label rendered. The engine answers from its worker, so every read is a promise.

  function serve(method, path, body) {
    if (typeof window.__pactoServe !== "function") { return Promise.resolve(null); }
    return Promise.resolve(window.__pactoServe(method, path, body ? JSON.stringify(body) : null, {})).then(function (r) {
      try { return { status: r.status, body: JSON.parse(r.body) }; } catch (e) { return { status: r.status, body: null }; }
    });
  }
  function refreshViews() { window.dispatchEvent(new Event("pacto:refresh")); }
  // Only the histories, and without any asOf: the clock and the names of who signed
  // in are not records, and with them no two reads a second or a sign-in apart would
  // ever compare equal.
  function world() {
    return serve("GET", "/api/delivery/history?limit=200").then(function (h) {
      return JSON.stringify(h && h.body && h.body.histories, function (k, v) { return k === "asOf" ? undefined : v; });
    });
  }
  function digestOf(svc, version) {
    return serve("GET", "/api/delivery/environments").then(function (r) {
      var rows = (r && r.body && r.body.environments) || [];
      for (var i = 0; i < rows.length; i++) {
        var row = rows[i];
        if (row.service === svc && row.candidateVersion === version) { return row.candidate; }
      }
      return "";
    });
  }

  // The facts the gates read. A gate runs every frame and cannot wait, so it
  // reads the last answer while a fresh one is asked for, at most twice a second.
  function noFacts() { return { at: 0, rows: {}, held: "", question: "", latest: "", accepted: false }; }
  var facts = noFacts();
  var factsAsked = 0;
  function fact() {
    var now = Date.now();
    if (now - facts.at < 500 || now - factsAsked < 500) { return facts; }
    factsAsked = now;
    var f = noFacts();
    Promise.all([
      serve("GET", "/api/delivery/environments"),
      serve("GET", "/api/delivery/history?namespace=prod&stage=payments")
    ]).then(function (r) {
      var env = r[0], h = r[1];
      ((env && env.body && env.body.environments) || []).forEach(function (row) { f.rows[row.environment + "/" + row.service] = row; });
      var entries = (h && h.body && h.body.histories && h.body.histories[0] && h.body.histories[0].entries) || [];
      // Newest first: the first promote is the latest one.
      entries.forEach(function (e) {
        if (e.type === "delivery.pacto.trianalab.io/promote" && e.operation && !f.latest) { f.latest = e.operation; f.accepted = e.verification === "AcceptedUnknown"; }
        if (e.phase === "Held" && !f.held) { f.held = e.operation; }
      });
      return f.held ? serve("GET", "/api/delivery/operations/prod/" + f.held) : null;
    }).then(function (op) {
      f.question = (op && op.body && op.body.operation && op.body.operation.status.question) || "";
      // A read asked before a reset (factsAsked = 0) must not overwrite a newer one.
      if (factsAsked === now) { f.at = Date.now(); facts = f; }
    }).catch(function () { /* asked again in half a second */ });
    return facts;
  }
  // Forget the facts: the next gate asks again at once.
  function resetFacts() { facts.at = 0; factsAsked = 0; }
  function row(env, svc) { return fact().rows[env + "/" + svc] || {}; }
  // The change the breaking-change moments are about: the held one, then the
  // promote that shipped it.
  function changeHash() {
    var f = fact();
    return "#/delivery/changes/prod/" + (f.held || f.latest);
  }
  function onChange() { return hashPath().indexOf("#/delivery/changes/prod/") === 0; }
  function propose(body) {
    return serve("POST", "/api/delivery/operations", body).then(function (r) { resetFacts(); refreshViews(); return r; });
  }

  // The controls the delivery steps point at.
  var PROPOSE_BTN = '[data-testid="propose-panel"] button[type=submit]';
  // An agent names the person who asked it before it may propose.
  var BEHALF = '[data-testid="propose-panel"] [data-testid="pp-on-behalf-of"]';
  var REQUESTER = "dana@example.com";
  // Switch person sits in the person menu at the top right; it can be lit only
  // while that menu is open.
  var PERSON_MENU = '[data-testid="identity-trigger"]';
  var SWITCH_BTN = '#navbar-identity:popover-open [data-testid="sign-out"]';
  var NOTE = '[data-testid="decision-panel"] textarea';
  var APPROVE = '[data-testid="decide-approve"]';
  // Each decision confirms its plan in a dialog first, then waits ten seconds you can undo.
  var CONFIRM = '[data-testid="confirm-go"]';
  var RAISE_FRAUD = '[aria-label="Propose Advise for fraud in test"]';
  // INCIDENT is the 2.4.0 incident's ticket. Acting from an investigation: the target
  // page of payments in prod, opened under the ticket of the 3.0.0 investigation while
  // 3.0.0 runs with its check Unknown, offers the undo of that promote.
  var INCIDENT = "CHG-2041";
  var INVESTIGATION = "CHG-2077";
  // gift-cards' held provision operation (source_provisioning.go).
  var PROVISION = "#/delivery/changes/test/gift-cards-provision-2e5ee5ceff";
  var PLAN_UNDO = '[data-testid="target-delivery"] [data-testid="service-delivery-offer"][title^="Plan undo"]';
  var PLAN_THIS = '[data-testid="undo-panel"] .btn-primary';
  var TICKET = '[data-testid="propose-panel"] [data-testid="pp-correlation"]';
  // A plan is open for this Stage ("prod/payments"), as Promote opens it.
  function planOpen(stage) { var h = q("#pp-title"); return !!h && h.textContent.indexOf(stage) >= 0; }
  function noteText() { var t = q(NOTE); return t ? t.value.trim() : ""; }
  function behalfText() { var t = q(BEHALF); return t ? t.value.trim() : ""; }
  // The field renders once the plan is in: a skip pressed while it loads waits for it.
  function fillBehalf(tries) {
    var t = q(BEHALF);
    if (t) { setValue(t, REQUESTER); } else if ((tries || 0) < 50) { setTimeout(function () { fillBehalf((tries || 0) + 1); }, 200); }
  }
  function shipped(version) { return row("prod", "payments").version === version; }
  function clickOn(sel) { var b = q(sel); if (b) { b.click(); } }
  // A control that renders after a read: a skip pressed while it loads waits for it.
  function clickWhenReady(sel, tries) {
    var b = q(sel);
    if (b) { b.click(); } else if ((tries || 0) < 50) { setTimeout(function () { clickWhenReady(sel, (tries || 0) + 1); }, 200); }
  }
  // A decision on the held change as Carol: what a skipped approve or accept
  // does in one go.
  function decide(decision, note) {
    var name = fact().held;
    if (!name) { return; }
    setPersona("carol", false).then(function () {
      return serve("POST", "/api/delivery/operations/prod/" + name + "/decision", { decision: decision, note: note });
    }).then(function () { resetFacts(); refreshViews(); });
  }

  function pactifyText() {
    var p;
    try { p = JSON.parse(window.__pactoPactifyPlan || ""); } catch (e) { return "The recorded plan did not load."; }
    var file = (p.files || []).filter(function (f) { return f.path === "pacto.yaml"; })[0] || {};
    function list(title, xs) { return xs && xs.length ? title + "\n" + xs.map(function (x) { return "  - " + x; }).join("\n") + "\n" : ""; }
    return "Recorded: what `pacto init --plan --owner risk` prints for the plain fraud service. A test keeps it current.\n\n" +
      list("Found:", p.found) + list("Left as Unknown:", p.unknown) + list("Still yours to do:", p.next) +
      "\npacto.yaml (" + (file.action || "add") + "):\n" + (file.content || "");
  }

  // Anchored on the end of the href so a same-named service in another domain (this
  // fixture publishes one) cannot satisfy a gate meant for the default-domain service.
  function paymentsLink() { return q('[data-testid="service-list"] a[href$="/fleet/services/payments-service"]'); }
  // The earlier revision is the oldest one, 1.0.0 (the last option, newest first). The
  // picker is the themed listbox: its trigger shows the choice.
  function oldestChosen() {
    var s = q("#impact-old-rev");
    return !!s && /^1\.0\.0 /.test((s.textContent || "").trim());
  }
  // Opens a listbox by its trigger and picks its last option.
  function pickLast(trigger) {
    if (!trigger) return;
    if (trigger.getAttribute("aria-expanded") !== "true") trigger.click();
    setTimeout(function () {
      var box = trigger.closest("[data-listbox]");
      var opts = box ? box.querySelectorAll('[role="option"]') : [];
      if (opts.length > 1) opts[opts.length - 1].click();
    }, 0);
  }

  // Svelte 5 binds on the EVENT, not on the property: assigning .value alone leaves the
  // component's own state holding the old value, so the submit that follows sends the
  // old one and the skip silently does nothing. Both events, because a text input binds
  // on `input` and this app's revision selectors commit on `change`.
  function setValue(node, value) {
    node.value = value;
    node.dispatchEvent(new Event("input", { bubbles: true }));
    node.dispatchEvent(new Event("change", { bubbles: true }));
  }

  // One action per step, and the light on the control that action uses. A moment
  // that needs several actions (promote then propose; switch person, pick Carol,
  // write the note, approve) is several steps, each moving on
  // by itself when the tour sees it done. Only a step whose result is worth reading
  // holds for Continue, so nobody is moved off a screen they are still reading.
  var NOTE_APPROVE = "orders 1.4 is ready for payments 3";
  var NOTE_ACCEPT = "traffic is low at night; the error ratio is watched by hand";
  var DELIVERY_TOUR = [{
    title: "The delivery story",
    text: "Follow payments and the services around it from a first contract to changes that ship on their own, simulated in your browser by Pacto's own code with nothing sent to a cluster.",
    hash: "#/delivery/environments",
    target: '[data-testid="environments-board"]'
  }, {
    title: "Adopt one application at a time",
    text: "loyalty-service's Argo CD Application declares pacto.trianalab.io/delivery: oci, so Pacto planned the switch of its source from Git to its signed bundle and waits for a person, while Argo CD keeps applying; pacto block plan adoption/<app> or pacto_block_plan previews a declaration before you commit it.",
    hash: "#/delivery/environments",
    target: '[data-testid="adoption-figure"]'
  }, {
    title: "A contract, written for you",
    text: "pacto init read the files of fraud, a service with no contract yet, and wrote one for it: below is what it found and what is left for its team.",
    hash: "#/delivery/environments",
    target: ['[data-testid="environments-board"]', '[data-testid="env-row-fraud"]'],
    pre: pactifyText
  }, {
    title: "A safe change ships by itself",
    text: "This history shows payments 2.4.0 reaching prod with nobody involved, because checkout and orders, the services that call it, accept any payments 2.x.",
    hash: "#/delivery/history?namespace=prod&stage=payments",
    target: '[aria-label="History of prod/payments"]'
  }, {
    title: "A bad release rolls back",
    text: "The health check failed after 2.4.0 shipped, so Pacto went back to 2.3.0 by itself and will not try 2.4.0 in prod again.",
    hash: "#/delivery/changes/prod/payments-promote-2",
    target: '[aria-labelledby="cd-actual"]'
  }, {
    title: "A breaking change asks first",
    text: "You are pay-agent, an AI agent that may propose changes but not decide them, so press Promote on payments 3.0.0 in prod, a breaking release.",
    hash: "#/delivery/environments",
    target: '[aria-label="Promote payments in prod to 3.0.0"]',
    wait: "Waiting for the plan of payments 3.0.0 to open.",
    gate: function () { return planOpen("prod/payments"); },
    skip: function () { clickOn('[aria-label="Promote payments in prod to 3.0.0"]'); }
  }, {
    title: "A breaking change asks first",
    text: "An agent names the person who asked it, so type dana@example.com in Who asked you for this.",
    hash: "#/delivery/environments",
    target: BEHALF,
    wait: "Waiting for the person pay-agent acts for.",
    gate: function () { return behalfText().length >= 3 || (!!fact().held && onChange()); },
    skip: function () { fillBehalf(); }
  }, {
    title: "A breaking change asks first",
    text: "The plan asks only checkout and orders, the two callers that accept nothing past 2.x, so press Propose promote.",
    hash: "#/delivery/environments",
    target: [PROPOSE_BTN, '[data-testid="decision-safer"]'],
    wait: "Waiting for payments 3.0.0 to be proposed for prod.",
    hold: true,
    gate: function () { return !!fact().held && onChange(); },
    skip: function () {
      digestOf("payments", "3.0.0").then(function (to) {
        return propose({ namespace: "prod", stage: "payments", to: to, onBehalfOf: REQUESTER });
      }).then(function (r) {
        if (r && r.body && r.body.operation) { window.location.hash = "#/delivery/changes/prod/" + r.body.operation.metadata.name; }
      });
    }
  }, {
    title: "Update a caller first",
    text: "The plan suggested updating a caller first, so press Promote on checkout 1.9.0 in prod.",
    hash: "#/delivery/environments",
    target: '[aria-label="Promote checkout in prod to 1.9.0"]',
    wait: "Waiting for the plan of checkout 1.9.0 to open.",
    gate: function () { return planOpen("prod/checkout"); },
    skip: function () { clickOn('[aria-label="Promote checkout in prod to 1.9.0"]'); }
  }, {
    title: "Update a caller first",
    text: "Type dana@example.com again, the person pay-agent acts for.",
    hash: "#/delivery/environments",
    target: BEHALF,
    wait: "Waiting for the person pay-agent acts for.",
    gate: function () { return behalfText().length >= 3 || row("prod", "checkout").version === "1.9.0"; },
    skip: function () { fillBehalf(); }
  }, {
    title: "Update a caller first",
    text: "Press Propose promote: checkout ships with nobody asked, and now only orders is asked about payments 3.0.0, because checkout 1.9 accepts it.",
    hash: "#/delivery/environments",
    target: [PROPOSE_BTN, ".page-hd-sub"],
    wait: "Waiting for checkout 1.9.0 to ship to prod.",
    hold: true,
    gate: function () { return row("prod", "checkout").version === "1.9.0" && fact().question.indexOf("Asked of: orders") >= 0; },
    skip: function () {
      digestOf("checkout", "1.9.0").then(function (to) { return propose({ namespace: "prod", stage: "checkout", to: to, onBehalfOf: REQUESTER }); });
    }
  }, {
    title: "Decide as team orders",
    text: "Only a person on an asked team can decide, so open the person menu at the top right.",
    hash: changeHash,
    target: PERSON_MENU,
    wait: "Waiting for the person menu to open.",
    gate: function () { return !!q(SWITCH_BTN) || !!q('[data-testid="demo-persona-carol"]') || persona === "carol"; },
    skip: function () { var m = q("#navbar-identity"); if (m && m.showPopover) { m.showPopover(); } }
  }, {
    title: "Decide as team orders",
    text: "Press Switch person.",
    hash: changeHash,
    // Back to the menu button if the menu was closed without a press.
    target: [PERSON_MENU, SWITCH_BTN],
    wait: "Waiting for the list of people to open.",
    gate: function () { return !!q('[data-testid="demo-persona-carol"]') || persona === "carol"; },
    skip: function () { setPersona("carol", false); }
  }, {
    title: "Decide as team orders",
    text: "Pick Carol, who is on team orders.",
    hash: changeHash,
    // Back to the menu if the list was closed without a pick.
    target: [PERSON_MENU, SWITCH_BTN, '[data-testid="demo-persona-carol"]'],
    wait: "Waiting for Carol to be picked.",
    gate: function () { return persona === "carol"; },
    skip: function () {
      var b = q('[data-testid="demo-persona-carol"]');
      if (b) { b.click(); } else { setPersona("carol", false); }
    }
  }, {
    title: "Decide as team orders",
    text: "Write in the note why 3.0.0 should ship, because approving a breaking change needs a reason.",
    hash: changeHash,
    target: NOTE,
    wait: "Waiting for a note.",
    gate: function () { return noteText().length >= 3 || shipped("3.0.0"); },
    skip: function () { var t = q(NOTE); if (t) { setValue(t, NOTE_APPROVE); } }
  }, {
    title: "Decide as team orders",
    text: "Press Approve shipping 3.0.0 and confirm it in the dialog; after ten seconds you could undo, 3.0.0 ships.",
    hash: changeHash,
    target: [APPROVE, CONFIRM],
    wait: "Waiting for 3.0.0 to ship.",
    gate: function () { return shipped("3.0.0"); },
    skip: function () { decide("approve", NOTE_APPROVE); }
  }, {
    title: "When Pacto cannot tell",
    text: "Only 3 traces arrived after 3.0.0 shipped, too few to judge, so the check says Unknown and the change waits for a person.",
    hash: changeHash,
    target: '[data-testid="verdict-unknown"]',
    wait: "Waiting for the checks after release to end.",
    hold: true,
    // The system moves here, not the reader, so an Unknown already on screen counts.
    observe: true,
    gate: function () { return !!q('[data-testid="decision-unknown"]') || (!fact().held && fact().accepted); },
    skip: function () { /* nothing to do: the checks end by themselves */ }
  }, {
    title: "When Pacto cannot tell",
    text: "Write in the note why accepting the unknown is safe.",
    hash: changeHash,
    target: NOTE,
    wait: "Waiting for a note.",
    gate: function () { return noteText().length >= 3 || (!fact().held && fact().accepted); },
    skip: function () { var t = q(NOTE); if (t) { setValue(t, NOTE_ACCEPT); } }
  }, {
    title: "When Pacto cannot tell",
    text: "Press Accept the unknown and keep 3.0.0, and confirm it in the dialog: the record says a person accepted it, and the check stays Unknown.",
    hash: changeHash,
    target: [APPROVE, CONFIRM],
    wait: "Waiting for Carol to accept the unknown.",
    gate: function () { var f = fact(); return !f.held && f.accepted; },
    skip: function accept() {
      // The checks after release end a moment after 3.0.0 ships; ask once it waits.
      if (!fact().held) { setTimeout(accept, 500); return; }
      decide("accept-unknown", NOTE_ACCEPT);
    }
  }, {
    title: "Act from what you found",
    text: "On this page of payments in prod, from ticket CHG-2077, 3.0.0 runs with its check still Unknown, so press Plan undo right here, where you found it.",
    hash: "#/fleet/targets/5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11%2Fprod%2FDeployment%2Fpayments?correlationID=" + INVESTIGATION,
    target: PLAN_UNDO,
    wait: "Waiting for the undo plan to open.",
    gate: function () { return !!q('[data-testid="undo-panel"]'); },
    skip: function () { clickWhenReady(PLAN_UNDO); }
  }, {
    title: "Act from what you found",
    text: "Press Plan this roll back: the plan carries ticket CHG-2077 from the page address and would put back 2.3.0, and nothing is proposed until a person proposes it.",
    hash: "#/fleet/targets/5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11%2Fprod%2FDeployment%2Fpayments?correlationID=" + INVESTIGATION,
    target: [PLAN_THIS, TICKET],
    wait: "Waiting for the plan to carry the ticket.",
    hold: true,
    gate: function () { var t = q(TICKET); return !!t && t.value === INVESTIGATION; },
    skip: function () { clickWhenReady(PLAN_THIS); }
  }, {
    title: "Undo it",
    text: "Changed your mind? As Carol, press Roll back this change.",
    hash: changeHash,
    target: '[data-testid="change-rollback"]',
    wait: "Waiting for the rollback plan to open.",
    gate: function () { return planOpen("Roll back prod/payments"); },
    skip: function () { clickOn('[data-testid="change-rollback"]'); }
  }, {
    title: "Undo it",
    text: "Press Propose roll back: payments goes back to 2.3.0, and automation holds off because a person chose this.",
    hash: changeHash,
    target: [PROPOSE_BTN, ".page-hd-sub"],
    wait: "Waiting for the rollback to finish.",
    hold: true,
    gate: function () { return !!row("prod", "payments").autoHold && row("prod", "payments").version === "2.3.0"; },
    skip: function () {
      var undoes = fact().latest;
      setPersona("carol", false).then(function () {
        return propose({ namespace: "prod", stage: "payments", type: "delivery.pacto.trianalab.io/rollback", undoes: undoes });
      });
      // Proposed through the API, so the plan the reader opened is still on screen with
      // its button live: close it, or "Done" sits next to a form asking to be pressed.
      clickOn('[data-testid="propose-panel"] .pp-btns button[type=button]');
    }
  }, {
    title: "Every step is a signed record",
    text: "History reads every step back from records signed in this tab, including a deliberate gap in test and a record signed by a key nobody trusts.",
    hash: "#/delivery/history",
    target: '[data-stage="prod/payments"]'
  }, {
    title: "One incident, every change",
    text: "Ticket CHG-2041 gathers the incident in one list: the promote of 2.4.0, the rollback Pacto raised by itself and the step down that followed.",
    hash: "#/delivery/history?correlationID=" + INCIDENT,
    target: '[data-stage="prod/payments"]'
  }, {
    title: "How much runs on its own",
    text: "Each Stage, one service in one environment, has a level for how much ships without a person: fraud is new, so it observes, and Pacto only noted it would have shipped 1.0.0 to test.",
    hash: "#/delivery/autonomy",
    target: '[data-testid="autonomy-stages"] [data-stage="test/fraud"]'
  }, {
    title: "How much runs on its own",
    text: "payments in prod stepped down a level by itself when 2.4.0 failed there, so only non-breaking changes ship there on their own now.",
    hash: "#/delivery/autonomy",
    target: '[data-testid="autonomy-stages"] [data-stage="prod/payments"]'
  }, {
    title: "Moving up a level",
    text: "One verified version earned fraud a proposal to move up a level, so press Propose on fraud's row.",
    hash: "#/delivery/autonomy",
    target: RAISE_FRAUD,
    wait: "Waiting for the plan of fraud's raise to open.",
    gate: function () { return planOpen("test/fraud"); },
    skip: function () { clickOn(RAISE_FRAUD); }
  }, {
    title: "Moving up a level",
    text: "The plan asks team risk, which owns fraud: every raise is one level, earned by evidence and confirmed by a person on the service's team.",
    hash: "#/delivery/autonomy",
    target: '[data-testid="propose-panel"]'
  }, {
    title: "An AI agent ships like a service",
    text: "pay-agent, the agent you started as, ships like any other service: its runner ran the eval suite and signed the count, and 1.1.0 passed only 1 of 2, so it rolled back in test.",
    hash: "#/delivery/changes/test/pay-agent-promote-17",
    target: '[data-testid="verdict-runner"]'
  }, {
    title: "What will provisioning do?",
    text: "gift-cards asks the postgresql offering for a database, so its new Stage in test plans to create one and waits for a person, because nothing in this browser checks the offering's signature.",
    hash: PROVISION,
    target: '[data-testid="provision-changes"]'
  }, {
    title: "What Pacto did this month",
    text: "This month Pacto caught 34 breaking changes and blocked 34 changes at a gate, counted from unsigned statistics this demo generated from the story and the teams around it; each number links to the records it counts.",
    hash: "#/metrics",
    target: '[data-testid="metrics-tiles"] .mx-tile:first-child'
  }, {
    title: "Which repositories run Pacto in CI?",
    text: "The same run records give each repository its last CI plan, and a repository a service names as its source with no verified CI publish shows as a gap with pacto ci init as its next step.",
    hash: "#/fleet/services?tab=repos",
    // The segments, not the whole lens: the lens is taller than a laptop screen, so a
    // light on it would be cut at the viewport and frame nothing in particular.
    target: '[data-testid="repository-lens"] [data-testid="repository-segments"]'
  }, {
    title: "Recap",
    text: "You saw pacto init write a contract, safe changes ship and roll back by themselves, a breaking change wait for the teams it breaks and autonomy earned one level at a time, all kept as signed records; the links below explore more.",
    links: [
      ["#/delivery/publish", "The refused 2.4.3 and the bump it needed"],
      ["#/delivery/history?namespace=test&stage=payments", "The claim check that caught payments calling fraud"],
      ["#/delivery/changes/prod/payments-promote-6", "Why prod held payments 2.4.1: it declares no prod environment"],
      ["#/delivery/autonomy", "What stands in the way of each next level"]
    ],
    href: "../examples/kubernetes-demo/",
    linkText: "The same story on a real cluster"
  }];

  // ---- simulated sign-in and persona switch -----------------------------------

  var PERSONAS = [
    ["pay-agent", "pay-agent", "an agent working for a developer; it can propose changes but cannot decide them"],
    ["alice", "Alice", "team payments; changes that break other teams go to those teams"],
    ["carol", "Carol", "team orders; asked when a change breaks orders"]
  ];
  var persona = "pay-agent";
  // Resolves to "" or the reason the engine refused the switch.
  function setPersona(name, fresh) {
    var asked = typeof window.__pactoPersona === "function" ? window.__pactoPersona(name, fresh) : "the engine is not loaded";
    return Promise.resolve(asked).then(function (err) {
      if (!err) { persona = name; resetFacts(); refreshViews(); }
      return err;
    });
  }

  // The dashboard calls this instead of leaving for /auth/login (see signIn in
  // the frontend's lib/session.svelte.ts): leaving would reload the page and lose the tab's
  // whole simulation. fresh is a decision asking for a new login: the same person
  // signs in again. Otherwise it is a switch to another person's existing session.
  window.__pactoSignIn = function (hash, fresh) {
    var dlg = document.createElement("dialog");
    dlg.id = "pacto-signin";
    dlg.setAttribute("data-testid", "demo-signin");
    dlg.setAttribute("aria-labelledby", "pacto-signin-title");
    var who = PERSONAS.filter(function (p) { return p[0] === persona; })[0];
    var html = '<h2 id="pacto-signin-title">' + (fresh ? "Simulated sign-in" : "Switch person") + "</h2>" +
      "<p>" + (fresh
        ? "A real install sends you to your company login, and the cluster reads the sign-in time from it."
        : "Each person here is already signed in, and a person on the asked team decides with that sign-in.") + "</p>";
    if (fresh) {
      html += '<p><button type="submit" value="' + who[0] + '" data-testid="demo-signin-submit">Sign in again as ' + who[1] + "</button></p>";
    } else {
      html += PERSONAS.map(function (p) {
        return '<p><button type="submit" value="' + p[0] + '" data-testid="demo-persona-' + p[0] + '"' + (p[0] === persona ? ' aria-current="true"' : "") +
          "><strong>" + p[1] + "</strong> — " + p[2] + "</button></p>";
      }).join("");
    }
    html += '<p><button type="submit" value="" data-testid="demo-signin-cancel">Cancel</button></p>';
    dlg.innerHTML = '<form method="dialog">' + html + "</form>";
    dlg.addEventListener("close", function () {
      if (dlg.returnValue) { setPersona(dlg.returnValue, !!fresh); }
      dlg.parentNode.removeChild(dlg);
      if (hash && window.location.hash !== hash) { window.location.hash = hash; }
    });
    document.body.appendChild(dlg);
    dlg.showModal();
  };

  window.__pactoTours = { notice: NOTICE, fleet: FLEET_TOUR, delivery: DELIVERY_TOUR, world: world, setPersona: setPersona };
})();
