// tours.js — the demo's two guided tours as data, and the simulated delivery world their gates read: the engine's
// answers and the person the tab acts as. tour.js runs them; boot.js offers them from the slots the dashboard's shell
// gives it, and holds the person switch (Switch person) the delivery story uses.
//
// Injected as a classic script after tour.js and before boot.js, and shipped with the demo and nothing else. It
// defines one page global, window.__pactoTours.
//
// Every step targets a data-tour anchor the dashboard's components carry (or a control inside one), never a class
// name or a position, so a restyle of the dashboard cannot move the spotlight off its subject. tour.spec.ts walks both
// tours on the built demo at 1440 and 390 pixels wide, doing each action the way a reader does.
(function () {
  "use strict";

  var q = window.__pactoTour.q;
  var hashPath = window.__pactoTour.hashPath;

  // The fixture disclosure. It is owed on load, before anything is pressed: the fleet is made up, and two of its
  // properties (a config name that appears twice, a history with a gap) read as bugs and are deliberate. The strip
  // shows it at rest and the fleet tour opens on it.
  var NOTICE = "Demo: a made-up fleet of services, running entirely in your browser. Two things that look like bugs are deliberate.";

  // Opt-in, never automatic: nothing below runs until a button is pressed, so a visitor who wants to look around is
  // never grabbed and the first paint never navigates.
  //
  // It is a HARD gate rather than a slideshow: a step that names an action does not move until the app is in the state
  // that proves it was done, and then it moves itself, because a Next button after it would ask the reader to confirm
  // what the tour just watched them do. A step whose result is the point holds on it with a Continue instead, so nobody
  // is moved off a screen they are still reading. Every gated step carries a skip that does the action for a reader
  // who cannot, landing them on the screen a performer reaches.
  //
  // Per step: `title` is the step's heading; `text` is one sentence saying what to do or look at; `hash` is the route
  // the step needs (a function when it depends on what the reader did; the recap has none); `target` is what the
  // spotlight cuts out, and when it is a list the LAST selector that resolves to a drawn element wins, so the light
  // follows the action from the control to the screen it opened; `gate` waits for the one thing the step names;
  // `hold` keeps it on the answer with a Continue; `wait` says what an unsatisfied gate waits for; `skip` does the
  // action; `observe` marks a gate the system clears rather than the reader; `pre` is text the bubble shows below the
  // sentence.

  // Svelte binds on the EVENT, not on the property: assigning .value alone leaves the component's state holding the
  // old value. Both events, because a text input binds on input and a select commits on change.
  function setValue(node, value) {
    node.value = value;
    node.dispatchEvent(new Event("input", { bubbles: true }));
    node.dispatchEvent(new Event("change", { bubbles: true }));
  }
  function enter(node) { node.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true })); }
  function clickOn(sel) { var b = q(sel); if (b) { b.click(); } }
  // A control that renders after a read: a skip pressed while it loads waits for it.
  function clickWhenReady(sel, tries) {
    var b = q(sel);
    if (b) { b.click(); } else if ((tries || 0) < 50) { setTimeout(function () { clickWhenReady(sel, (tries || 0) + 1); }, 200); }
  }
  function query() { return new URLSearchParams(window.location.hash.split("?")[1] || ""); }

  var LIST = '[data-tour="svc-list"]';
  var PAYMENTS_LINK = LIST + ' a[href="#/services/payments-service"]';
  // legacy-billing, the Deployment no contract describes, opened by name as the dashboard links it.
  var BILLING = "#/services/legacy-billing";
  // The story's payments 2.4.2, named by its artifact digest: delivery listed it as failed in test and rolled it back.
  var REGRESSED = "#/services/payments/changes?event=regressed&rev=sha256:8a546c97f01eaf63f347bc82363161ac374198d6fc023845b98278b64027676c";
  // The draft the reader saves is seen once, in the toast that says so; the gate remembers it.
  var draftSaved = false;

  var FLEET_TOUR = [{
    title: "The guided tour",
    text: NOTICE + " The tour asks about thirty questions about this fleet and opens the screen that answers each one, so press Continue to start.",
    hash: "#/",
    target: '[data-tour="home-now"]'
  }, {
    title: "What needs you?",
    text: "Waiting for you lists what your team, payments, has to fix, decide and review, with an agent prompt beside each item.",
    hash: "#/",
    target: '[data-tour="waiting"]'
  }, {
    title: "What is running?",
    text: "The List under the map is every service Pacto found, with its owner and status, so type payments in its search box and press Enter.",
    hash: "#/?fo=list",
    target: LIST + ' input[type="search"]',
    wait: "Waiting for a search that lists payments-service.",
    gate: function () { return /^payments/.test(query().get("q") || "") && !!q(PAYMENTS_LINK); },
    skip: function () {
      var i = q(LIST + ' input[type="search"]');
      if (i) { setValue(i, "payments"); enter(i); } else { window.location.hash = "#/?fo=list&q=payments"; }
    }
  }, {
    title: "What state is it in?",
    text: "Open payments-service from the list to see it in full: Needs attention lists what contradicts or weakens its contract.",
    hash: "#/?fo=list&q=payments",
    target: [PAYMENTS_LINK, '[data-tour="service-needs"]'],
    wait: "Waiting for the payments-service page to open.",
    hold: true,
    gate: function () { return hashPath() === "#/services/payments-service" && !!q('[data-tour="service-needs"]'); },
    skip: function () { var a = q(PAYMENTS_LINK); if (a) { a.click(); } else { window.location.hash = "#/services/payments-service"; } }
  }, {
    title: "What is around it?",
    text: "The drawing shows who calls payments-service and what it calls, and marks each link whose versions do not fit.",
    hash: "#/services/payments-service",
    target: '[data-tour="service-around"]'
  }, {
    title: "Will this change break anyone?",
    text: "Check a change asks who a revision would break, so type payments-service in the box and press Enter.",
    hash: "#/changes",
    target: '[data-tour="change-pick"] input',
    wait: "Waiting for the change check of payments-service to open.",
    gate: function () { return hashPath() === "#/services/payments-service/changes" && !!q('[data-tour="change-answer"]'); },
    skip: function () { window.location.hash = "#/services/payments-service/changes"; }
  }, {
    title: "Will this change break anyone?",
    text: "The page compares what runs with the newest revision, so set From to the oldest one, 1.0.0, and read the verdict: removing an API path is breaking, adding an optional one is not.",
    hash: "#/services/payments-service/changes",
    target: ['[data-tour="change-mode"] [role="combobox"][aria-label="From"]', '[data-tour="change-mode"][data-from="1.0.0"] ~ [data-tour="change-answer"]'],
    wait: "Waiting for 1.0.0 to be chosen as the earlier revision.",
    hold: true,
    gate: function () { return /^1\.0\.0\.\./.test(query().get("compare") || "") && !!q('[data-tour="change-answer"]'); },
    skip: function () {
      var s = q('[data-tour="change-mode"] [data-chg="from"]');
      if (s) { setValue(s, "1.0.0"); } else { window.location.hash = "#/services/payments-service/changes?compare=1.0.0..2.1.3"; }
    }
  }, {
    title: "Who would it break?",
    text: "Bands run from the change to each verdict and are sized by consumers, and a cluster Pacto cannot see right now counts as unknown, never as compatible.",
    hash: "#/services/payments-service/changes",
    target: '[data-tour="change-answer"]'
  }, {
    // The same page asks a second question: not "does this revision break anyone" but "what if this service went
    // away". redis is the demo service with the most dependents, required and optional.
    title: "What if redis went down?",
    text: "A Changes page also asks what happens if a service becomes unavailable, so choose If it becomes unavailable in Mode and read who loses a dependency.",
    hash: "#/services/redis/changes",
    target: ['[data-tour="change-mode"] [role="combobox"][aria-label="Mode"]', '[data-tour="change-mode"][data-mode="unavailable"] ~ [data-tour="change-answer"]'],
    wait: "Waiting for the question about redis to be answered.",
    hold: true,
    gate: function () { return hashPath() === "#/services/redis/changes" && query().get("event") === "unavailable" && !!q('[data-tour="change-answer"]'); },
    skip: function () {
      var s = q('[data-tour="change-mode"] [data-chg="event"]');
      if (s) { setValue(s, "unavailable"); } else { window.location.hash = "#/services/redis/changes?event=unavailable"; }
    }
  }, {
    title: "What if postgresql were removed?",
    text: "A removal also names what each consumer holds on the service, so each consumer that loses postgresql lists its resources with the phase each one is in.",
    hash: "#/services/postgresql/changes?event=removed",
    target: '[data-tour="change-resources"]'
  }, {
    title: "Does a policy change reach anyone?",
    text: "A policy is a contract too, so the Changes page of platform-http-policy asks who its newest revision reaches, and its gate reads Unverified rather than clear.",
    hash: "#/services/platform-http-policy/changes",
    target: '[data-tour="change-answer"]'
  }, {
    // Every policy reference in the demo is unpinned, so the honest answer is partial and names no referrer.
    title: "Why is the policy answer partial?",
    text: "The services that reference the policy do not pin a revision of it, so Pacto cannot tell which one they check against: Incomplete evidence lists this as POLICY_REF_CONSUMERS_UNRESOLVED.",
    hash: "#/services/platform-http-policy/changes",
    target: '[data-tour="change-limits"]'
  }, {
    title: "Did this deployment regress?",
    text: "A regression is your hypothesis about a revision, and because 2.0.1 is a version rather than an artifact digest, Incomplete evidence says to name the digest before Pacto reads what delivery recorded.",
    hash: "#/services/payments-service/changes?event=regressed&rev=2.0.1",
    target: '[data-tour="change-limits"]'
  }, {
    title: "What did delivery record against it?",
    text: "Named by its artifact digest, the payments 2.4.2 the story shipped to test has Delivery evidence: test lists it as failed and rolled it back after its check found a call its contract never declares.",
    hash: REGRESSED,
    target: '[data-tour="change-evidence"]'
  }, {
    title: "Who does a change reach?",
    text: "The fleet map draws every service from what contracts declare and what Pacto observed, so search the map for orders and pick orders-service from the suggestions to focus the map on it.",
    hash: "#/graph",
    target: ['[data-tour="map-find"] input', '[data-tour="map-focus"]'],
    wait: "Waiting for the map to focus orders-service.",
    hold: true,
    gate: function () { var m = q('[data-tour="map-focus"]'); return !!m && !m.hidden && /orders-service/.test(m.textContent); },
    skip: function () {
      var i = q('[data-tour="map-find"] input');
      if (!i) { return; }
      setValue(i, "orders");
      setTimeout(function () {
        var o = [].slice.call(document.querySelectorAll('#q-list [role="option"]')).filter(function (x) { return /orders-service/.test(x.textContent); })[0];
        if (o) { o.dispatchEvent(new MouseEvent("mousedown", { bubbles: true, cancelable: true })); }
      }, 900);
    }
  }, {
    title: "Who owns payments-service now?",
    text: "Contract changes, filtered to the owner, shows 2.1.0 handing payments-service from team/payments to payments-team and 2.1.3 to payments, so a handover reads as a change and never as a dispute.",
    hash: "#/services/payments-service?chg=owner",
    target: '[data-tour="service-changes"]'
  }, {
    title: "When did a change reach production?",
    text: "On the story's payments service each change says when its revision reached a Stage, from signed delivery records: 2.3.0 reached prod and 3.0.0 reached test.",
    hash: "#/services/payments?chg=all",
    target: '[data-tour="service-change-reached"]'
  }, {
    title: "What does a provider promise?",
    text: "inventory-service has callers and dependencies of its own, and each problem or warning mark on the drawing names its cause.",
    hash: "#/services/inventory-service",
    target: '[data-tour="service-around"]'
  }, {
    title: "Which clusters report here?",
    text: "This cluster is a hub: eu-prod and us-west joined it as members once a person approved their keys, and ap-dev waits until a person approves it.",
    hash: "#/sources",
    target: '[data-tour="sources-clu"]'
  }, {
    title: "Where do new services start?",
    text: "A golden path such as http-service is a platform team's starting point for a new service, and each path shows how many services were created from it.",
    hash: "#/offerings?tab=golden-paths",
    target: '[data-tour="golden-paths"]'
  }, {
    title: "Who signed this offering?",
    text: "The tag beside postgresql names its publisher, the publish.yml workflow of trianalab/postgresql, and an offering copied in from another catalog keeps its publisher's signature, so it reads unverified until your publisher rule accepts that signer.",
    hash: "#/offerings/postgresql",
    target: '[data-tour="offering-pub"]'
  }, {
    title: "Is postgresql available where it runs?",
    text: "Resources run in three environments: production reports from both of its targets, test from its one, and staging from none of its one, so availability reads unknown rather than available.",
    hash: "#/offerings/postgresql",
    target: '[data-tour="offering-users"]'
  }, {
    title: "Can its consumers move to 17.0.0?",
    text: "PostgreSQL 16 names 17.0.0 as its successor, and payments-service accepts only ^16.0.0, which excludes it, so its owner widens the range before 16 reaches its sunset.",
    hash: "#/services/payments-service",
    target: '[data-tour="service-needs"]'
  }, {
    title: "What breaks if postgresql goes down?",
    text: "Press What if it becomes unavailable? on the postgresql offering to ask who breaks if every provider of it goes down at once.",
    hash: "#/offerings/postgresql",
    target: ['[data-tour="offering-whatif"]', '[data-tour="change-answer"]'],
    wait: "Waiting for the question about the postgresql offering to be answered.",
    hold: true,
    gate: function () { return hashPath() === "#/changes" && query().get("offering") === "postgresql" && !!q('[data-tour="change-answer"]'); },
    skip: function () { var a = q('[data-tour="offering-whatif"]'); if (a) { a.click(); } else { window.location.hash = "#/changes?offering=postgresql&event=unavailable"; } }
  }, {
    title: "Which workloads have no contract?",
    text: "The List shows the inferred services, workloads Pacto found running with no contract, so open legacy-billing from it.",
    hash: "#/?show=all&lens=inferred",
    target: [LIST + ' a[href*="legacy-billing"]', '[data-tour="inferred"]'],
    wait: "Waiting for the legacy-billing page to open.",
    gate: function () { return /legacy-billing/.test(decodeURIComponent(hashPath())) && !!q('[data-tour="inferred"]'); },
    skip: function () { var a = q(LIST + ' a[href*="legacy-billing"]'); if (a) { a.click(); } else { window.location.hash = BILLING; } }
  }, {
    title: "What would declaring it publish?",
    text: "Press Declare it to read the contract Pacto would publish for it, field by field, with the payments-service range the cluster read proposes.",
    hash: BILLING,
    target: ['[data-tour="declare-it"]', '[data-tour="declare"][open]'],
    wait: "Waiting for the declaration plan to open.",
    gate: function () { return query().get("declare") === "1" && !!q('[data-tour="declare"] .dcard'); },
    skip: function () { window.location.hash = BILLING + "?declare=1"; }
  }, {
    title: "What would declaring it publish?",
    text: "Press Declare to read the plan Pacto would publish for legacy-billing with the fields you keep.",
    hash: BILLING + "?declare=1",
    target: '[data-tour="declare"] [data-declare]',
    wait: "Waiting for the declaration plan.",
    gate: function () { return !!q('[role="dialog"] [data-declare-go]'); },
    skip: function () { clickWhenReady('[data-tour="declare"] [data-declare]'); }
  }, {
    title: "What would declaring it publish?",
    text: "You cannot sign for its owner here, so press Save draft: the draft joins Drafts, where a person who may update legacy-billing accepts it.",
    hash: BILLING + "?declare=1",
    // Save draft until it is pressed, then the answer that replaces it
    target: ['[data-tour="declare-draft"]', '[data-tour="declare-done"]'],
    wait: "Waiting for the draft to be saved.",
    hold: true,
    gate: function () { var t = q("#toast"), d = q('[data-tour="declare-done"]'); if ((t && /Saved/.test(t.textContent)) || (d && /Saved/.test(d.textContent))) { draftSaved = true; } return draftSaved; },
    skip: function () { clickWhenReady('[data-tour="declare-draft"]'); }
  }, {
    title: "Who owns Stripe?",
    text: "Services call Stripe and nobody has claimed it, so attention routes it to the installation's default approvers until a person presses Take ownership of stripe, names the owning team and signs.",
    hash: "#/externals/stripe",
    target: '[data-tour="external-claim"]'
  }, {
    title: "Accept an inferred offering",
    text: "The cluster's operator read s3-bucket from a Crossplane XRD, so it stays an inferred offering nobody can request until a person presses Review and accept, sets its version and owner and signs.",
    hash: "#/offerings/s3-bucket",
    target: '[data-tour="offering-users"]'
  }, {
    title: "Recap",
    text: "You have seen what needs you, what runs, what state a service is in, whether a change breaks anyone, what happens if a service goes away or regresses, who a change reaches, who owns a service and when its changes reached a Stage, which clusters report, where new services start, who signed an offering and whether it is available, how a workload with no contract is declared and who owns an outside system, all from contracts and observations.",
    href: "../examples/demo-tour/",
    linkText: "The same questions from a terminal"
  }];

  // ---- the delivery story -----------------------------------------------------
  //
  // The payments story (examples/story) as the engine plays it in this tab: a contract written for a plain service,
  // changes that ship and roll back by themselves, a breaking change that waits for the teams it breaks, a person who
  // decides, autonomy earned one level at a time, all kept as signed records. Unlike the fleet tour this one is
  // simulated, so its first step says so. Its gates read the engine's own answers rather than the DOM, through the same
  // __pactoServe the dashboard calls, so a gate means the story moved, not that a label rendered.

  function serve(method, path) {
    if (typeof window.__pactoServe !== "function") { return Promise.resolve(null); }
    return Promise.resolve(window.__pactoServe(method, path, null, {})).then(function (r) {
      try { return { status: r.status, body: JSON.parse(r.body) }; } catch (e) { return { status: r.status, body: null }; }
    });
  }
  // The story's Stages, the only ones the delivery story moves; the rest of the demo moves on its own clock.
  var STORY = ["payments", "checkout", "orders", "fraud", "pay-agent"];
  // Only the story's histories, and without any asOf: the clock and the names of who signed in are not records, and
  // with them no two reads a second or a sign-in apart would ever compare equal.
  function world() {
    return serve("GET", "/api/delivery/history?limit=200").then(function (h) {
      var mine = ((h && h.body && h.body.histories) || []).filter(function (x) { return x.stage && STORY.indexOf(x.stage.name) >= 0; });
      return JSON.stringify(mine, function (k, v) { return k === "asOf" ? undefined : v; });
    });
  }
  function setPersona(name, fresh) {
    if (typeof window.__pactoSetPersona !== "function") { return Promise.resolve("the engine is not loaded"); }
    return window.__pactoSetPersona(name, fresh).then(function (err) { resetFacts(); return err; });
  }
  function persona() { return window.__pactoAs || ""; }

  // The facts the gates read. A gate runs every frame and cannot wait, so it reads the last answer while a fresh one
  // is asked for, at most twice a second.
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
  function resetFacts() { facts.at = 0; factsAsked = 0; }
  function row(env, svc) { return fact().rows[env + "/" + svc] || {}; }
  function shipped(version) { return row("prod", "payments").version === version; }
  // The change the breaking-change moments are about: the held one, then the promote that shipped it.
  function changeHash() { var f = fact(); return "#/delivery/decisions/" + (f.held || f.latest); }

  // The controls the delivery steps point at.
  var OPS = '[data-tour="ops"]';
  var PROMOTE = OPS + ' [data-op^="promote|"]';
  var ROLLBACK = OPS + ' [data-op^="rollback|"]';
  var BEHALF = '[data-tour="promote-behalf"]';
  var CONFIRM = '[data-tour="op-confirm"]';
  var REQUESTER = "dana@example.com";
  var ACT = '[data-tour="decision-act"]';
  var APPROVE = ACT + ' [data-act^="approve:"]';
  var ACCEPT = ACT + ' [data-act^="accept:"]';
  var SIGN = '[data-tour="act-confirm"]';
  var RAISE = '[data-tour="stage-autonomy"] [data-act^="raise:"]';
  var CAROL = '[data-tour="persona-carol"]';
  // A dialog is open for this operation: Promote names promote-to, Roll back its own heading.
  function dialogOf(label) { var h = q("#dlg-root h2"); return !!h && h.textContent.indexOf(label) === 0; }
  function behalfText() { var t = q(BEHALF); return t ? t.value.trim() : ""; }
  // The field renders once the dialog read who signs in: a skip pressed while it loads waits for it.
  function fillBehalf(tries) {
    var t = q(BEHALF);
    if (t) { setValue(t, REQUESTER); } else if ((tries || 0) < 50) { setTimeout(function () { fillBehalf((tries || 0) + 1); }, 200); }
  }
  // A decision the reader skips: the button, then the dialog's own confirm once it renders.
  function decideBy(sel) { clickWhenReady(sel); setTimeout(function () { clickWhenReady(SIGN); }, 400); }

  function pactifyText() {
    var p;
    try { p = JSON.parse(window.__pactoPactifyPlan || ""); } catch (e) { return "The recorded plan did not load."; }
    var file = (p.files || []).filter(function (f) { return f.path === "pacto.yaml"; })[0] || {};
    function list(title, xs) { return xs && xs.length ? title + "\n" + xs.map(function (x) { return "  - " + x; }).join("\n") + "\n" : ""; }
    return "Recorded: what `pacto init --plan --owner risk` prints for the plain fraud service. A test keeps it current.\n\n" +
      list("Found:", p.found) + list("Left as Unknown:", p.unknown) + list("Still yours to do:", p.next) +
      "\npacto.yaml (" + (file.action || "add") + "):\n" + (file.content || "");
  }

  var DELIVERY_TOUR = [{
    title: "The delivery story",
    text: "Follow payments and the services around it from a first contract to changes that ship on their own, simulated in your browser by Pacto's own code with nothing sent to a cluster, so press Continue to start.",
    hash: "#/delivery",
    target: '[data-tour="delivery-answer"]'
  }, {
    title: "Adopt one application at a time",
    text: "loyalty-service's Argo CD Application declares pacto.trianalab.io/delivery: oci, so Pacto planned the switch of its source from Git to its signed bundle and waits for a person, while Argo CD keeps applying.",
    hash: "#/delivery/decisions/loyalty-service-test-adopt-f8dc7bf350",
    target: ACT
  }, {
    title: "A contract, written for you",
    text: "pacto init read the files of fraud, a service with no contract yet, and wrote one for it: below is what it found and what is left for its team.",
    hash: "#/stages/fraud/test",
    target: '[data-tour="stage"]',
    pre: pactifyText
  }, {
    title: "A safe change ships by itself",
    text: "pay-agent proposed payments 2.4.0 and it went into prod with no person asked, because checkout and orders, the services that call it, accept any payments 2.x.",
    hash: "#/stages/payments/prod",
    target: '[data-tour="stage-history"]'
  }, {
    title: "A bad release rolls back",
    text: "The health check failed after 2.4.0 went in, so Pacto put 2.3.0 back by itself and will not try 2.4.0 in prod again.",
    hash: "#/delivery/decisions/payments-promote-2",
    target: '[data-tour="decision"]'
  }, {
    title: "A breaking change asks first",
    text: "You are pay-agent, an AI agent that may propose changes but not decide them, so press Promote under Operations to ship payments 3.0.0, a breaking release, to prod.",
    hash: "#/stages/payments/prod",
    target: PROMOTE,
    wait: "Waiting for the plan of payments 3.0.0 to open.",
    gate: function () { return dialogOf("Promote") && !!q('[data-tour="promote-to"]'); },
    skip: function () { clickWhenReady(PROMOTE); }
  }, {
    title: "A breaking change asks first",
    text: "An agent names the person who asked it, so type dana@example.com in Who asked you for this.",
    hash: "#/stages/payments/prod",
    target: BEHALF,
    wait: "Waiting for the person pay-agent acts for.",
    gate: function () { return behalfText().length >= 3 || !!fact().held; },
    skip: function () { fillBehalf(); }
  }, {
    title: "A breaking change asks first",
    text: "Press Request approval: Pacto plans the promote, and because 3.0.0 breaks callers that accept nothing past 2.x, it waits for them.",
    hash: "#/stages/payments/prod",
    target: CONFIRM,
    wait: "Waiting for payments 3.0.0 to be proposed for prod.",
    gate: function () { return !!fact().held; },
    skip: function () { if (!behalfText()) { fillBehalf(); } setTimeout(function () { clickWhenReady(CONFIRM); }, 300); }
  }, {
    title: "Who is asked?",
    text: "The decision asks only checkout and orders, the two callers whose ranges stop at 2.x, and names dana@example.com beside pay-agent as who asked for it.",
    hash: changeHash,
    target: ACT
  }, {
    title: "Update a caller first",
    text: "Updating a caller first takes it off the list, so press Promote under Operations to ship checkout 1.9.0 to prod.",
    hash: "#/stages/checkout/prod",
    target: PROMOTE,
    wait: "Waiting for the plan of checkout 1.9.0 to open.",
    gate: function () { return (dialogOf("Promote") && !!q('[data-tour="promote-to"]')) || row("prod", "checkout").version === "1.9.0"; },
    skip: function () { clickWhenReady(PROMOTE); }
  }, {
    title: "Update a caller first",
    text: "Type dana@example.com again, the person pay-agent acts for.",
    hash: "#/stages/checkout/prod",
    target: BEHALF,
    wait: "Waiting for the person pay-agent acts for.",
    gate: function () { return behalfText().length >= 3 || row("prod", "checkout").version === "1.9.0"; },
    skip: function () { fillBehalf(); }
  }, {
    title: "Update a caller first",
    text: "Press Request approval: checkout 1.9.0 ships with nobody asked, and now only orders is asked about payments 3.0.0, because checkout 1.9 accepts it.",
    hash: "#/stages/checkout/prod",
    target: ['[data-tour="stage"]', CONFIRM],
    wait: "Waiting for checkout 1.9.0 to ship to prod.",
    hold: true,
    gate: function () { return row("prod", "checkout").version === "1.9.0" && fact().question.indexOf("Asked of: orders") >= 0; },
    skip: function () { if (!behalfText()) { fillBehalf(); } setTimeout(function () { clickWhenReady(CONFIRM); }, 300); }
  }, {
    title: "Decide as team orders",
    text: "Only a person on an asked team can decide, so press Switch person at the foot of the sidebar, behind the menu button on a phone.",
    hash: changeHash,
    target: ['[data-tour="menu"]', '[data-tour="switch-person"]'],
    wait: "Waiting for the list of people to open.",
    gate: function () { return !!q(CAROL) || persona() === "carol"; },
    skip: function () { setPersona("carol", false); }
  }, {
    title: "Decide as team orders",
    text: "Pick Carol, who is on team orders.",
    hash: changeHash,
    target: CAROL,
    wait: "Waiting for Carol to be picked.",
    gate: function () { return persona() === "carol"; },
    skip: function () { var b = q(CAROL); if (b) { b.click(); } else { setPersona("carol", false); } }
  }, {
    title: "Decide as team orders",
    text: "As Carol you may decide, so press Confirm placement.",
    hash: changeHash,
    target: APPROVE,
    wait: "Waiting for the decision to open.",
    gate: function () { return !!q(SIGN) || shipped("3.0.0"); },
    skip: function () { clickWhenReady(APPROVE); }
  }, {
    title: "Decide as team orders",
    text: "Press Confirm placement in the dialog, then watch 3.0.0 ship once the 10 seconds to undo the decision end.",
    hash: changeHash,
    target: SIGN,
    wait: "Waiting for 3.0.0 to ship.",
    gate: function () { return shipped("3.0.0"); },
    skip: function () { decideBy(APPROVE); }
  }, {
    title: "When Pacto cannot tell",
    text: "Only 3 traces arrived after 3.0.0 shipped, too few to judge, so the check says Unknown and the change waits for a person again.",
    hash: changeHash,
    target: '[data-tour="decision"]',
    wait: "Waiting for the checks after release to end.",
    hold: true,
    // The system moves here, not the reader, so an Unknown already on screen counts.
    observe: true,
    gate: function () { return !!q(ACCEPT) || (!fact().held && fact().accepted); },
    skip: function () { /* nothing to do: the checks end by themselves */ }
  }, {
    title: "When Pacto cannot tell",
    text: "Press Accept the unknown.",
    hash: changeHash,
    target: ACCEPT,
    wait: "Waiting for the decision to open.",
    gate: function () { return !!q(SIGN) || (!fact().held && fact().accepted); },
    skip: function () { clickWhenReady(ACCEPT); }
  }, {
    title: "When Pacto cannot tell",
    text: "Press Accept the unknown in the dialog to keep 3.0.0: the record says a person accepted it, and the check stays Unknown.",
    hash: changeHash,
    target: SIGN,
    wait: "Waiting for Carol to accept the unknown.",
    gate: function () { var f = fact(); return !f.held && f.accepted; },
    skip: function () { decideBy(ACCEPT); }
  }, {
    title: "Act from what you found",
    text: "On the page of payments in prod, 3.0.0 runs with its check still Unknown, so press Roll back under Operations right here, where you found it: the dialog reads the undo of the change the Stage runs, and nothing is proposed until you confirm.",
    hash: "#/stages/payments/prod",
    target: ROLLBACK,
    wait: "Waiting for the roll back to open.",
    hold: true,
    gate: function () { return dialogOf("Roll back"); },
    skip: function () { clickWhenReady(ROLLBACK); }
  }, {
    title: "Undo it",
    text: "Press Request approval: payments goes back to 2.3.0, and automation holds off because a person chose this.",
    hash: "#/stages/payments/prod",
    target: [ROLLBACK, CONFIRM],
    wait: "Waiting for the roll back to finish.",
    hold: true,
    gate: function () { return !!row("prod", "payments").autoHold && row("prod", "payments").version === "2.3.0"; },
    skip: function () {
      if (!dialogOf("Roll back")) { clickWhenReady(ROLLBACK); }
      setTimeout(function () { clickWhenReady(CONFIRM); }, 600);
    }
  }, {
    title: "Every step is a signed record",
    text: "History reads every step back from records signed in this tab, including a deliberate gap in test and a record signed by a key nobody trusts.",
    hash: "#/delivery/history",
    target: '[data-tour="history"]'
  }, {
    title: "One incident, every change",
    text: "Ticket CHG-2041 gathers the incident in one list: the promote of 2.4.0, the rollback Pacto raised by itself and the step down that followed.",
    hash: "#/delivery/history?correlationID=CHG-2041",
    target: '[data-tour="history"]'
  }, {
    title: "How much runs on its own",
    text: "Each Stage, one service in one environment, has a level for how much ships without a person: fraud is new, so it observes only and ships nothing on its own.",
    hash: "#/stages/fraud/test",
    target: '[data-tour="stage-autonomy"]'
  }, {
    title: "How much runs on its own",
    text: "payments in prod stepped down a level by itself when 2.4.0 failed there, so only non-breaking changes ship there on their own now.",
    hash: "#/stages/payments/prod",
    target: '[data-tour="stage-autonomy"]'
  }, {
    title: "Moving up a level",
    text: "One verified version earned fraud a raise of one level, so press Raise to advise on its row.",
    hash: "#/stages/fraud/test",
    target: RAISE,
    wait: "Waiting for the plan of fraud's raise to open.",
    gate: function () { return !!q(SIGN); },
    skip: function () { clickWhenReady(RAISE); }
  }, {
    title: "Moving up a level",
    text: "The plan says what the raise changes and who decides it: every raise is one level, earned by evidence and confirmed by a person.",
    hash: "#/stages/fraud/test",
    target: SIGN
  }, {
    title: "An AI agent ships like a service",
    text: "pay-agent, the agent you started as, ships like any other service: its eval suite runs as a gate, and 1.1.0 passed only 1 of 2 cases, so it failed in test.",
    hash: "#/delivery/decisions/pay-agent-promote-17",
    target: ACT
  }, {
    title: "What will provisioning do?",
    text: "gift-cards asks the postgresql offering for a database, so its new Stage in test plans to create one and waits for a person, because nothing in this browser checks the offering's signature.",
    hash: "#/delivery/decisions/gift-cards-provision-2e5ee5ceff",
    target: ACT
  }, {
    title: "What Pacto caught",
    text: "Metrics draws the demo's run records: breaking changes caught before they reached a consumer, consumers protected and what Pacto cannot judge, which never counts as clear.",
    hash: "#/metrics",
    target: '[data-tour="metrics-tiles"]'
  }, {
    title: "Which repositories run Pacto in CI?",
    text: "Repositories, on Home, lists each repository that publishes contracts and whether its CI runs Pacto, with pacto ci init as the next step for one that does not.",
    hash: "#/",
    target: '[data-tour="repositories"]'
  }, {
    title: "Recap",
    text: "You saw pacto init write a contract, safe changes ship and roll back by themselves, a breaking change wait for the teams it breaks, a person decide and undo it and autonomy earned one level at a time, all kept as signed records; the links below explore more.",
    links: [
      ["#/delivery/published", "What was published, and what was refused"],
      [REGRESSED, "The claim check that caught payments calling fraud"],
      ["#/delivery/decisions/payments-promote-6", "Why prod held payments 2.4.1"],
      ["#/stages/payments/test", "payments in test"]
    ],
    href: "../examples/kubernetes-demo/",
    linkText: "The same story on a real cluster"
  }];

  window.__pactoTours = { notice: NOTICE, fleet: FLEET_TOUR, delivery: DELIVERY_TOUR, world: world, setPersona: setPersona };
})();
