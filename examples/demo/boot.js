// boot.js — loads the Pacto engine (app.wasm) and routes the dashboard's API
// calls into it, so the whole dashboard runs client-side with no backend.
//
// Injected as a classic script BEFORE the app's ES module, so the fetch shim is
// installed before the dashboard issues its first request. Loaded after
// wasm_exec.js (which defines the global `Go`).
(function () {
  "use strict";


  // bootParam reads a boot switch (scale, org, fleet, cluster, as, live) through the one reader of the host switches, the page's
  // public/host.js (__pactoHostParam, loaded before this script): the address's query or the hash's query, so both forms
  // open the same demo (unified audit round 1, U01). This script parses no address key itself.
  var bootParam = window.__pactoHostParam;

  // Story mode: ?story (the demo menu, or one demo with ?story=<id>), a ?frame deep link, or a bare URL in a tab a
  // story was running in (it resumes that frame) opens the demo story (story.js mounts it) as alice. Any other bare URL
  // opens the dashboard itself, signed in as alice (cold test C9: a signed-in person lands on the dashboard, never on a
  // menu of demos). Its engine boots before the agent's requests and runs them once the reader leaves the story. Any
  // hash route is a deep link into the full dashboard and keeps its behaviour, even mid-story: the whole world, no
  // story chrome, the default person.
  // RC23: the switches that pick a fleet, read here and nowhere else: the page reads the fleet this tab runs from
  // window.__pactoFixture. Every key this script reads is a host key no page writes (data/urlParams.ts HOST_KEYS), and
  // data/fixture.boot.test.ts holds both, by reading every key this script's code reads, in whatever callback it is read.
  var FIXTURE_KEYS = ["scale", "fixture", "state", "demo", "empty", "fail", "names", "long", "cluster", "org", "fleet"];
  var storyMode = (function () {
    var h = window.location.hash;
    var resumed = false;
    try { resumed = !!window.sessionStorage.getItem("pacto-demo-story"); } catch (e) { /* private mode: no story to resume */ }
    // R7-32 (RC72): a fleet switch on the address (?state=, ?empty=1, ?fail=1, ?fixture=, ?demo=, ?scale=, ?cluster=)
    // opens that fleet of the full dashboard, never a story the tab resumed
    var asked = FIXTURE_KEYS.some(function (k) { return bootParam(k) !== null; });
    return !asked && (bootParam("frame") !== null || bootParam("story") !== null || (resumed && (h === "" || h === "#")));
  })();
  // A page's "Show me how" (PageHeader.svelte) opens the demo of its user story: the bare address with ?story, which the
  // story starts at its first step (#600 M16 phase 12b). A page opened with live reads paused (?live=0, the functional
  // suites' fixed capture) offers none, so no control there leaves the page it is checking.
  if (bootParam("live") !== "0") {
    window.__pactoShowMe = function (id) { window.location.assign(window.location.pathname + "?story=" + encodeURIComponent(id)); };
  }
  // story.js reads it: the dashboard lands a bare address on #/ before the story mounts.
  window.__pactoStoryMode = storyMode;

  // One fixed epoch (C5): the tab's clock starts at the demo seed's instant when this browser first opens this build of
  // the demo and runs on from there, so "as of", "3 min ago" and the Audit log agree. It keeps running across reloads
  // (cold test 12 M4, round 11 C9): the real time of that first open is kept beside the writes (KEPT, below), so a reload
  // resumes the clock where it is now, never at the epoch again, and a write replayed with its own time is never later
  // than now. The story starts over by design, at the epoch. The engine worker runs on the same shifted clock (engine.js
  // reads ?shift=), and so does the Go runtime inside it, which reads Date.now before it starts. The instant is the one the
  // docs screenshots are taken at (e2e-screenshots/capture.spec.ts), which open a fresh browser each time.
  var EPOCH = Date.parse("2026-11-09T12:00:00Z");
  var KEPT = "pacto.demo.writes";
  var realNow = Date.now();
  var firstOpen = (function () {
    if (storyMode) { return realNow; }
    try {
      var src = (document.currentScript && document.currentScript.src) || window.location.href;
      var v = JSON.parse(window.localStorage.getItem(KEPT) || "null");
      return v && v.build === new URL(src).search && v.real > 0 && v.real <= realNow ? v.real : realNow;
    } catch (e) { return realNow; }
  })();
  var shift = EPOCH - firstOpen;
  (function (D) {
    window.Date = class extends D {
      constructor() { super(...(arguments.length ? arguments : [D.now() + shift])); }
      static now() { return D.now() + shift; }
    };
  })(window.Date);

  // The demo's reader last opened the dashboard ten days ago, before the newest version
  // of each service (published a week before the demo loads): the line Home, the feed and the contract history's "Since
  // my last visit" draw at (lib/lastVisit.ts reads it once, then stores now).
  try { window.localStorage.setItem("pacto.lastVisit", new Date(Date.now() - 10 * 864e5).toISOString()); } catch (e) { /* private mode: a first visit */ }

  // The browser's own writes (cold test 1 C8, cold test 3 B1): every write the dashboard made that the engine took is
  // kept in this browser (localStorage) and replayed into each new engine before the page reads, so a reload, a second
  // tab or an engine that stopped and started again keeps the work published here. Another browser sees none of it: the
  // demo has no server to share it through. The writes are kept under the build's cache-busting query, so a rebuilt demo
  // with a different seed drops them instead of replaying them into a world they do not fit. The story keeps none: it
  // starts over by design. Only the routes that change something are kept: a plan, an impact analysis or a check sent as
  // a POST changes nothing.
  var WRITES = /^\/api\/(block\/(publish(\/set)?|preview(\/discard|\/extend)?|drafts\/(ask|publish|withdraw))|delivery\/(ladder\/confirmation|operations(\/.*)?)|fleet\/(accept\/execute|declare\/accept|services\/accept|clusters\/[^/]+\/approval))$/;
  // __pactoIsWrite(method, path) is this rule for whoever needs to tell a write from a read (the path-graph walker resets a
  // page softly only while it made no write): one rule, so a read sent as a POST (a field check) never counts as a write
  window.__pactoIsWrite = function (method, path) { return !/^(GET|HEAD)$/i.test(method || "GET") && WRITES.test(String(path).split("?")[0]); };
  function keptBuild() { return new URL(scriptURL).search; }
  // ?reset (round 2 housekeeping, before round 3): the demo starts over in this browser: every kept write (a publish, an
  // approver, a draft, a backup or restore request, an autonomy hold) and the kept start are dropped, then the page loads
  // again without the switch, so a tester's leftovers never reach the next round
  if (bootParam("reset") !== null) {
    try { window.localStorage.removeItem(KEPT); window.localStorage.removeItem("pacto-todos-shown"); window.sessionStorage.clear(); } catch (e) { /* storage off: nothing was kept */ }
    var ru = new URL(window.location.href); ru.searchParams.delete("reset");
    var rh = ru.hash.split("?"); var rq = new URLSearchParams(rh[1] || ""); rq.delete("reset"); ru.hash = rq.toString() ? rh[0] + "?" + rq : rh[0];
    window.location.replace(ru.toString());
    return;
  }
  function kept() {
    try {
      var v = JSON.parse(window.localStorage.getItem(KEPT) || "null");
      return v && v.build === keptBuild() ? v : null;
    } catch (e) { return null; }
  }
  function keptWrites() { var v = kept(); return v && Array.isArray(v.writes) ? v.writes : []; }
  // keptStart is when this browser first opened this build of the demo, kept beside the writes (cold test 5 B3): the
  // engine stamps the ends of its environments and its seeded records from it, so a reload never moves an end.
  function keptStart() {
    var v = kept();
    if (v && v.start > 0) { return v.start; }
    var start = Date.now();
    try { window.localStorage.setItem(KEPT, JSON.stringify({ build: keptBuild(), start: start, real: firstOpen, writes: keptWrites() })); } catch (e) { /* storage off: this load's start */ }
    return start;
  }
  // A write is kept as it is sent and settled once the engine answers (cold test 9 B5): a person who leaves the tab while
  // a write is on its way, or inside its Undo window, finds it again after the reload: a held write replayed after its
  // window runs at once (dashboard.Holding reads x-pacto-at), so closing the tab never drops it (cold test 13 B1). The
  // answer adds what names it (x-pacto-name); a refused write is taken out again. keepWrite returns the kept write's id.
  var keptSeq = 0;
  // R4-02 (RC59): every write is one change against the writes this tab's engine holds (its base): the kept writes it
  // replayed at boot plus the ones it made. A write from a tab whose base is stale (another tab of this browser kept a
  // write since) is never sent: it is refused with StaleTab and the page offers Reload, so no tab writes over another's
  // work or plans against a store it has not read. The storage event tells an open tab at once (pacto:stale).
  var based = {};
  function baseNow() { keptWrites().forEach(function (x) { if (x.id) { based[x.id] = true; } }); }
  function staleTab() { return !storyMode && keptWrites().some(function (x) { return x.id && !based[x.id]; }); }
  window.__pactoStaleTab = staleTab;
  window.addEventListener("storage", function (e) {
    if (e.key === KEPT && staleTab()) { window.dispatchEvent(new CustomEvent("pacto:stale")); }
  });
  var STALE = { status: 409, code: "StaleTab", message: "Another tab or window of this browser changed the demo since this tab loaded, so this tab does not show it yet: reload this tab to see it, then make the change again." };
  function keepWrite(w) {
    if (storyMode || !WRITES.test(w.path.split("?")[0])) { return null; }
    w.id = String(Date.now()) + "-" + (++keptSeq);
    based[w.id] = true;
    try { var v = keptWrites(); v.push(w); window.localStorage.setItem(KEPT, JSON.stringify({ build: keptBuild(), start: keptStart(), real: firstOpen, writes: v })); } catch (e) { /* storage off or full: a reload starts over */ }
    return w.id;
  }
  function settleWrite(id, w) {
    if (!id) { return; }
    try {
      var v = keptWrites().flatMap(function (x) { return x.id !== id ? [x] : w ? [Object.assign(w, { id: id })] : []; });
      window.localStorage.setItem(KEPT, JSON.stringify({ build: keptBuild(), start: keptStart(), real: firstOpen, writes: v }));
    } catch (e) { /* storage off or full: a reload starts over */ }
  }
  // settleHold follows a held write kept here (cold test 13 B1): Undo inside its window (DELETE, 200) takes it out; once
  // sent, a refusal takes it out and an operation it proposed names its replay (x-pacto-name), as settleWrite does.
  function settleHold(id, method, res) {
    var h = null;
    try { h = JSON.parse(res.body); } catch (e) { return; }
    var gone = method === "DELETE" ? res.status === 200 : h && h.state === "sent" && !(h.status >= 200 && h.status < 300);
    var op = null;
    try { op = h.state === "sent" && JSON.parse(h.body).operation.metadata.name; } catch (e) { /* no operation in the answer */ }
    if (!gone && !op) { return; }
    try {
      var v = keptWrites().flatMap(function (x) {
        if (!x.headers || x.headers["x-pacto-hold-id"] !== id) { return [x]; }
        if (gone) { return []; }
        x.headers["x-pacto-name"] = op;
        return [x];
      });
      window.localStorage.setItem(KEPT, JSON.stringify({ build: keptBuild(), start: keptStart(), real: firstOpen, writes: v }));
    } catch (e) { /* storage off or full: a reload starts over */ }
  }
  // The dashboard says it beside every publish (kit/ChangeFlow.svelte): the one place this copy lives.
  window.__pactoKeepsWrites = storyMode ? "" : "This demo keeps your changes in this browser.";
  // replay runs the kept writes in order, each as the person who made it, then signs the tab back in as as. A write the
  // new engine refuses is left out; the ones after it still run. Meanwhile the engine's promoter takes each step at once
  // (op replaying), so a promote it held after a replayed publish is there when the approval of it replays.
  function replay(as) {
    var kept = storyMode ? [] : keptWrites();
    baseNow(); // what this engine replays is its base
    if (!kept.length) { return Promise.resolve(); }
    var who = as;
    var done = function () { return call("replaying", [false]); };
    return kept.reduce(function (p, w) {
      return p.then(function () {
        var sw = w.as && w.as !== who ? Promise.resolve(call("persona", [w.as, false])).then(function () { who = w.as; }) : Promise.resolve();
        return sw.then(function () { return call("serve", [w.method, w.path, w.body, w.headers || {}]); });
      }).catch(function () { /* refused now: left out */ });
    }, call("replaying", [true])).then(function () { return who !== as ? call("persona", [as, false]) : null; }).then(done, done);
  }

  // Capture the real fetch before we shadow window.fetch below.
  var realFetch = window.fetch.bind(window);

  // Resolve sibling assets (app.wasm) relative to THIS script's URL so it works
  // under any base path and from the 404.html SPA fallback at a deep link.
  var scriptURL = (document.currentScript && document.currentScript.src) || window.location.href;

  // Readiness gate: resolved once the engine in the worker is up and
  // __pactoServe is installed. API calls made before then queue on this promise.
  var resolveReady, rejectReady;
  window.__pactoReady = new Promise(function (resolve, reject) { resolveReady = resolve; rejectReady = reject; });

  // The engine runs in a Web Worker (engine.js), so its boot and its heavier
  // answers never stall the page. Calls go over postMessage and come back as promises; the worker
  // gets this script's own cache-busting query.
  var engineURL = new URL("engine.js" + new URL(scriptURL).search, scriptURL);
  engineURL.searchParams.set("shift", String(shift)); // the worker runs on the tab's fixed-epoch clock
  // The page's ?cluster=observe opens the second demo cluster, which runs profile observe.
  var cluster = bootParam("cluster");
  if (cluster) { engineURL.searchParams.set("cluster", cluster); }
  var org = bootParam("org"); // large or flat: Delivery's organization profile
  if (org) { engineURL.searchParams.set("org", org); }
  var fleet = bootParam("fleet"); // small: the small team's fleet beside the enterprise one (source_small.go)
  if (fleet) { engineURL.searchParams.set("fleet", fleet); }
  // demoState (R6-39, RC72): the one switch that opens every state the audit plan names, ?state=<name> on any route:
  // empty, loading, error, large, long (63-character names), restricted (view only) and stopped (a decision that stopped
  // waiting). The older spellings land on the same state: ?demo=<name>, ?empty=1, ?fail=1 and ?fixture=long. The page reads
  // the state this function decided from window.__pactoFixture (data/bootParam.ts fixture), never parsing it again.
  function demoState() {
    var s = bootParam("state") || bootParam("demo");
    if (s === "fail") { return "error"; }
    if (s === "expired") { return "stopped"; }
    if (s) { return s; }
    if (bootParam("empty") !== null || /(^|,)[a-zA-Z]+:0(,|$)/.test(bootParam("scale") || "")) { return "empty"; } // R14-09: ?scale=offerings:0
    if (bootParam("fail") !== null) { return "error"; }
    // R13-12, R14-09: ?names=long, ?long=1 and the plan's fixture name ?fixture=P4 open the long-names fixture too
    if (["long", "P4", "p4"].indexOf(bootParam("fixture")) >= 0 || bootParam("names") === "long" || bootParam("long") !== null) { return "long"; }
    return "";
  }
  var DEMO_STATE = demoState();
  // ?state=stopped opens the decision that stopped waiting (source_expired.go) when no page is asked for
  var STOPPED_DECISION = "#/delivery/decisions/prod-eu/pay-agent-promote-expired";
  if (DEMO_STATE === "stopped" && /^(#\/?)?(\?.*)?$/.test(window.location.hash)) { window.history.replaceState(window.history.state, "", window.location.pathname + window.location.search + STOPPED_DECISION); }
  // ?state=long opens the long-names fixture: a generated fleet whose names reach the schema's 63 characters (the
  // audit's long-names state, source_scale.go names), the same as ?scale=services:40,names:120,offerings:3 (63-character offering names too, plan fixture P4); ?state=large is ?scale=1000
  var FIXTURES = { long: "services:40,names:120,offerings:3", large: "1000" };
  // scaleOf: the one fleet the address asks for. A scale that empties a collection (?scale=services:0) is the empty state,
  // never a scale of its own; the boot and a hash change read it alike, so a fixture builds once and is kept across routes
  function scaleOf() { var st = demoState(); return (st === "empty" ? "" : bootParam("scale")) || FIXTURES[st] || ""; }
  var scale = scaleOf() || null; // the cardinality multiplier (source_scale.go)
  if (scale) { engineURL.searchParams.set("scale", scale); }
  // RC23: the address decides the fleet, and this script is the one place that reads it. The switches that pick a fleet
  // (FIXTURE_KEYS, above) live in the address's query: one put after the hash moves there (R4-12), where the page's own links,
  // which write only the hash and never a host key (urlParams.ts withQ), keep it, so navigating never changes the fleet
  // and never rebuilds the engine. The page reads the fixture this tab runs from window.__pactoFixture, never from the
  // address: id files its drafts per fleet (draftStore fleetId), state is the demo state it opened, scale names the large fleet its loading notice waits for
  // and usual is the address of the usual fleet it offers instead (kit/Waiting.svelte).
  // movedFixture: the address with every fixture switch after the hash moved into the query ("" when the hash has none)
  function movedFixture() {
    var h = window.location.hash, i = h.indexOf("?");
    if (i < 0) { return ""; }
    // each switch as the one reader reads it from the hash alone; the hash's own query only loses it
    var inHash = { search: "", hash: h }, hq = new URLSearchParams(h.slice(i + 1)), q = new URLSearchParams(window.location.search), moved = false;
    FIXTURE_KEYS.forEach(function (k) { var v = bootParam(k, inHash); if (v !== null) { q.set(k, v); hq.delete(k); moved = true; } });
    if (!moved) { return ""; }
    var rest = hq.toString(), qs = q.toString();
    return window.location.pathname + (qs ? "?" + qs : "") + h.slice(0, i) + (rest ? "?" + rest : "");
  }
  var movedAtBoot = movedFixture();
  if (movedAtBoot) { window.history.replaceState(window.history.state, "", movedAtBoot); }
  var usual = new URLSearchParams(window.location.search);
  FIXTURE_KEYS.forEach(function (k) { usual.delete(k); });
  window.__pactoFixture = Object.freeze({
    id: [["scale", scale || ""], ["state", DEMO_STATE], ["cluster", cluster || ""], ["org", org || ""], ["fleet", fleet || ""], ["story", storyMode ? "1" : ""]].filter(function (p) { return p[1]; }).map(function (p) { return p[0] + "=" + p[1]; }).join("&"),
    scale: scale || "",
    state: DEMO_STATE,
    usual: usual.toString() ? "?" + usual.toString() : "",
  });
  // V33, R8-31: a fixture switch typed into a running tab's hash (#/?show=payments&scale=1000) is a new address, not a
  // navigation: it moves into the query, and only an address whose query changed opens anew at that fleet. A hash with no
  // fixture switch (every link the page writes) leaves the engine as it is.
  window.addEventListener("hashchange", function () {
    var to = movedFixture();
    if (!to) { return; }
    var search = to.slice(window.location.pathname.length).split("#")[0];
    if (search === window.location.search) { window.history.replaceState(window.history.state, "", to); return; }
    window.location.replace(to);
  });
  // The story boots the engine before the agent's requests (engine.js, __pactoStoryStart); it starts over by design, so
  // only the dashboard hands over the kept start (engine.js, __pactoStart).
  if (storyMode) { engineURL.searchParams.set("story", "0"); } else { engineURL.searchParams.set("start", String(keptStart())); }
  var worker;
  var down = false;
  var calls = {};
  var nextCall = 0;
  function call(op, args) {
    return new Promise(function (resolve, reject) {
      var id = ++nextCall;
      calls[id] = { resolve: resolve, reject: reject };
      worker.postMessage({ id: id, op: op, args: args });
    });
  }
  // The engine stopped (it did not load, or the Go program ended): every call waiting on it fails with a reason the
  // page shows beside its Try again, and the next request starts a new engine (startEngine below).
  var STOPPED = "the Pacto engine in this tab stopped. Try again starts it again.";
  function engineDown(why) {
    if (down) { return; }
    down = true;
    console.error("Pacto engine stopped:", why);
    if (worker) { worker.terminate(); }
    var waiting = calls;
    calls = {};
    Object.keys(waiting).forEach(function (id) { waiting[id].reject(new Error(STOPPED)); });
    window.__pactoReady.catch(function () {});
    rejectReady(new Error(STOPPED));
  }
  // R8-34 (RC74): a started-again engine holds the person again once it is ready; the page re-reads its session record
  // (who, teams, the header) instead of drawing the engine's answers as nobody (data/live.svelte.ts pacto:recovered)
  var starts = 0;
  function recovered() { if (starts > 1) { window.dispatchEvent(new Event("pacto:recovered")); } }
  function startEngine() {
    starts++;
    down = false;
    worker = new Worker(engineURL);
    worker.onmessage = function (e) {
      var m = e.data;
      if (m.id) {
        var c = calls[m.id];
        delete calls[m.id];
        if (!c) { return; }
        if ("error" in m) {
          c.reject(new Error(m.error));
          if (/already exited/.test(m.error)) { engineDown(m.error); }
        } else { c.resolve(m.result); }
      } else if (m.type === "refresh") {
        // the engine's own move (the promoter's next step): detail.host, so it waits while the reader types in a field
        window.dispatchEvent(new CustomEvent("pacto:refresh", { detail: { host: true } }));
      } else if (m.type === "ready") {
        window.__pactoDeliveryKey = m.deliveryKey;
        // __pactoPersona(name, fresh) resolves to "" or the reason it was refused.
        if (m.persona) { window.__pactoPersona = function (name, fresh) { return call("persona", [name, !!fresh]); }; }
        // __pactoServe(method, path, body?, headers?) resolves to { status, body,
        // contentType }. A test may wrap it; the fetch shim reads it at call time.
        window.__pactoServe = function (method, path, body, headers) { return call("serve", [method, path, body, headers || {}]); };
        // __pactoStoryWorld(k) runs the agent's requests 1..k the engine has not run
        // (story.js calls it when the reader leaves the story); it resolves to "" or an error.
        window.__pactoStoryWorld = function (k) { return call("story", [k]); };
        // The story's timing budget (e2e/story-timing.spec.ts) reads this mark.
        if (window.performance && performance.mark) { performance.mark("pacto:engine-ready"); }
        // The dashboard signs in as a person: alice of the payments team, who may approve. An agent in the user
        // chip is never the demo default (?as=pay-agent or carol picks another persona). In story mode the visitor
        // is alice too: she fixes payments-service and approves it into prod as a person of payments-leads.
        if (m.persona) {
          // The person a reader picked stays picked across reloads (pacto.as); ?as= and the story pick their own.
          // The people of the demo: each is already signed in, so Switch person picks one instead of leaving for a login.
          // [id, name, role, email, teams] (role: a short phrase the User menu shows on one line, what sets the person apart): the approvers a request names come from this same list (cold test 11 B4).
          var PEOPLE = [
            ["alice", "Alice", "payments lead; approves into prod", "alice@example.com", ["payments", "payments-leads"]],
            ["sam", "Sam", "payments; the second pair of eyes", "sam@example.com", ["payments"]],
            ["lena", "Lena", "billing; approves billing restores", "lena@example.com", ["billing"]],
            ["carol", "Carol", "orders and commerce; asked when orders break", "carol@example.com", ["orders", "commerce"]],
            ["pat", "Pat", "platform; owns offerings and clusters", "pat@example.com", ["platform"]],
            ["pay-agent", "pay-agent", "agent; proposes, never decides", "", []],
            ["val", "Val", "view only; on no team", "val@example.com", []]
          ];
          var PERSON_IDS = PEOPLE.map(function (p) { return p[0]; });
          var kept = null;
          try { kept = window.localStorage.getItem("pacto.as"); } catch (e) { /* private mode: alice */ }
          // ?as= is the one global identity key (RC52): it picks a person only when it names one of PEOPLE above, so a
          // page's own ?as= (Argo CD's Read as, Settings' viewer view) never changes who the tab acts as.
          var asked = bootParam("as") || (DEMO_STATE === "restricted" ? "val" : null);
          if (asked && !PERSON_IDS.includes(asked)) { window.__pactoAsIgnored = asked; asked = null; }
          // the small fleet (?fleet=small) is one team's, the platform team's (source_small.go): it opens as pat of that team
          var as = storyMode ? "alice" : asked || (bootParam("fleet") === "small" ? "pat" : kept) || "alice";
          // __pactoSetPersona(name, fresh) switches who the tab acts as and resolves to "" or the reason the engine
          // refused; the page reads again as that person (pacto:identity). __pactoAs names who it acts as now.
          window.__pactoAs = as;
          window.__pactoSetPersona = function (name, fresh) {
            return Promise.resolve(call("persona", [name, !!fresh])).then(function (err) {
              if (!err) {
                window.__pactoAs = name;
                try { window.localStorage.setItem("pacto.as", name); } catch (e) { /* private mode: kept for this tab only */ }
                window.dispatchEvent(new Event("pacto:identity"));
              }
              return err;
            }, function (e) { return String(e && e.message || e); });
          };
          // The User menu lists them under Switch person, so switching is one click from the menu.
          window.__pactoPeople = PEOPLE;
          // The simulated sign-in the dashboard opens instead of leaving for /auth/login (signIn in lib/session.svelte.ts):
          // leaving would reload the page and lose the tab's whole simulation. The dashboard draws it in its own dialog
          // (pacto:signin): a write that asks for a fresh sign-in signs the same person in again, Switch person picks
          // another person's existing session through __pactoSetPersona.
          window.__pactoSignIn = function (hash, fresh) {
            window.dispatchEvent(new CustomEvent("pacto:signin", { detail: { hash: hash || "", fresh: !!fresh } }));
          };
          // A person the engine refuses (a kept one it no longer knows) falls back to alice: the tab never stays on the
          // engine's default persona (pay-agent) because a name was refused.
          call("persona", [as, false]).then(function (err) {
            if (err && as !== "alice") { window.__pactoAs = "alice"; return call("persona", ["alice", false]).then(function () { return "alice"; }); }
            return as;
          }).then(function (who) { return replay(who); }).then(resolveReady, resolveReady).then(recovered);
        } else {
          replay("").then(resolveReady, resolveReady).then(recovered);
        }
      } else if (m.type === "progress") {
        // the engine's download as it arrives (engine.js counted): the loading notice reads it (kit/Waiting.svelte)
        window.__pactoLoad = { got: m.got, total: m.total, done: !!m.done };
        window.dispatchEvent(new Event("pacto:load-progress"));
      } else if (m.type === "failed") {
        engineDown("it did not load");
      } else if (m.type === "exited") {
        engineDown("the Go program ended");
      }
    };
    worker.onerror = function (e) {
      console.error("Pacto engine failed to load:", e.message);
      engineDown(e.message);
    };
  }
  startEngine();
  // A request after the engine stopped starts a new one; the requests behind it wait for it as at load.
  function restartEngine() {
    window.__pactoReady = new Promise(function (resolve, reject) { resolveReady = resolve; rejectReady = reject; });
    startEngine();
  }

  // Only the dashboard's own endpoints are served by wasm; all other requests
  // (assets, lazy chunks) go to the network as usual.
  function isApiPath(pathname) {
    return pathname.indexOf("/api/") === 0 || pathname === "/health" || pathname === "/metrics";
  }

  // The audit's loading and error states on any route (unified audit round 1, U44): ?state=loading holds every read for
  // ?delay= ms (15000 by default, past the page's load bound) and ?state=error fails every read as a dropped connection.
  // A narrower ?statepath= (a regular expression over the API path) plays the state on the reads it matches only.
  // ?state=empty answers every read as an organization with nothing in it yet: each list in the answer empty and each
  // count zero, so every route draws its empty state; who is looking, the session and the engine's health stay as they are.
  var playState = ["empty", "loading", "error", "partial"].indexOf(DEMO_STATE) >= 0 ? DEMO_STATE : "";
  var statePath = new RegExp(bootParam("statepath") || (playState === "empty" ? "^/api/(?!me$|session|auth|capabilities|health)" : "^/api/"));
  function emptied(v) {
    if (Array.isArray(v)) { return []; }
    if (typeof v === "number") { return 0; }
    // a share of nothing is unknown, never 0%: a percent, ratio or rate over no records reads null. Every source of an
    // organization with nothing in it answered, so no answer is partial: its completeness is complete and no part hidden
    if (v && typeof v === "object") {
      var o = {};
      Object.keys(v).forEach(function (k) {
        var x = v[k];
        o[k] = typeof x === "number" && /percent|ratio|rate/i.test(k) ? null : k === "completeness" && typeof x === "string" ? "complete" : typeof x === "boolean" && /^(partial|\w*Partial)$/.test(k) ? false : emptied(x);
      });
      return o;
    }
    return v;
  }
  // an empty organization's facts are each answered, known as the server knows it, with nothing in it: zero rows and no
  // value (emptied alone would empty the answer's facts list itself, and a fact the answer leaves out is unknown).
  // R14-01 (RC85): who may act is the person's, not the fleet's: person.may and object.owner stay as the engine reads
  // them, so an empty Home never reads Alice as view-only or loading forever
  function emptiedFacts(v) {
    if (!v || !Array.isArray(v.facts)) { return emptied(v); }
    return Object.assign({}, v, { facts: v.facts.map(function (f) {
      if (f.key === "person.may" || f.key === "object.owner") { return f; }
      // the hub is the Pacto this organization runs on, there with nothing in it (pkg/dashboard facts_live lists it first)
      var keep = f.key === "clusters.listed" && f.known && f.rows && f.rows.length ? f.rows.slice(0, 1) : [];
      var o = Object.assign({}, f, { total: keep.length, rows: keep, more: false }); delete o.value; return o;
    }) });
  }
  function partialed(v) {
    if (Array.isArray(v)) { return v.map(partialed); }
    if (v && typeof v === "object") { var o = {}; Object.keys(v).forEach(function (k) { o[k] = k === "completeness" && typeof v[k] === "string" ? "partial" : partialed(v[k]); }); return o; }
    return v;
  }
  function played(path, serve, method) {
    if (!playState || !statePath.test(path) || ((playState === "empty" || playState === "partial") && method !== "GET")) { return Promise.resolve(serve()); }
    if (playState === "error") { return Promise.reject(new TypeError("Failed to fetch")); }
    // ?state=partial answers every read as one some data sources did not answer: its completeness partial, so every
    // page says a missing row is unknown
    if (playState === "partial") {
      return Promise.resolve(serve()).then(function (res) {
        if (!res || !/json/.test(res.contentType || "application/json")) { return res; }
        try { return Object.assign({}, res, { body: JSON.stringify(partialed(JSON.parse(res.body))) }); } catch (e) { return res; }
      });
    }
    if (playState === "empty") {
      return Promise.resolve(serve()).then(function (res) {
        if (!res || !/json/.test(res.contentType || "application/json")) { return res; }
        try { return Object.assign({}, res, { body: JSON.stringify((path === "/api/facts" ? emptiedFacts : emptied)(JSON.parse(res.body))) }); } catch (e) { return res; }
      });
    }
    var ms = Number(bootParam("delay")) || 15000;
    return new Promise(function (r) { setTimeout(r, ms); }).then(serve);
  }

  window.fetch = function (input, init) {
    init = init || {};
    var isRequest = typeof Request !== "undefined" && input instanceof Request;
    var rawURL = typeof input === "string" ? input : input.url;
    var u = new URL(rawURL, window.location.href);
    if (!isApiPath(u.pathname)) {
      return realFetch(input, init);
    }
    var method = (init.method || (isRequest ? input.method : "GET") || "GET").toUpperCase();
    // The body may be carried on init.body (a string) OR on a Request object -- the
    // generated openapi-fetch client passes a Request whose body is NOT on init, so a
    // POST body must be read from the Request itself (its text() is async). Reading it
    // here is what lets POST operations (e.g. the product Impact analysis) work in the
    // in-browser demo, not only query-param GETs.
    // The dashboard's own Request carries its body as text too (sentBody, lib/transport.ts), so a write is known, and kept,
    // the moment it is sent (cold test 12 C14): a person who closes the tab right after an Undo window ends still finds it.
    var bodyPromise, known = false;
    if (init.body != null) {
      bodyPromise = Promise.resolve(String(init.body)); known = true;
    } else if (isRequest && typeof input.sentBody === "string") {
      bodyPromise = Promise.resolve(input.sentBody); known = true;
    } else if (isRequest && method !== "GET" && method !== "HEAD") {
      bodyPromise = input.clone().text();
    } else {
      bodyPromise = Promise.resolve(null);
    }
    // The request headers (names lowercased) ride along as a fourth argument.
    // The engine ignores them; a test that wraps __pactoServe reads them.
    var headers = {};
    new Headers(isRequest ? input.headers : undefined).forEach(function (v, k) { headers[k] = v; });
    new Headers(init.headers || {}).forEach(function (v, k) { headers[k] = v; });
    // x-pacto-at: when the person made a write, kept with it, so its replay leaves the same stamps (cold test 5 B3, M10)
    if (method !== "GET" && method !== "HEAD") { headers["x-pacto-at"] = String(Date.now()); }
    if (down) { restartEngine(); }
    var write = method !== "GET" && method !== "HEAD";
    if (write && WRITES.test(u.pathname) && staleTab()) {
      window.dispatchEvent(new CustomEvent("pacto:stale"));
      return Promise.resolve(new Response(JSON.stringify(STALE), { status: 409, headers: { "Content-Type": "application/problem+json" } }));
    }
    var keep = function (body) { return write ? keepWrite({ as: window.__pactoAs || "", method: method, path: u.pathname + u.search, body: body && body.length ? body : null, headers: Object.assign({}, headers) }) : null; };
    var keptNow = known ? keep(isRequest && typeof input.sentBody === "string" ? input.sentBody : init.body != null ? String(init.body) : null) : null;
    return window.__pactoReady
      .then(function () { return bodyPromise; })
      .then(function (body) {
        var b = body && body.length ? body : null;
        var keptId = known ? keptNow : keep(b);
        return played(u.pathname, function () { return window.__pactoServe(method, u.pathname + u.search, b, headers); }, method).then(function (res) {
          var hold = /^\/api\/holds\/([^/]+)$/.exec(u.pathname);
          if (hold && res) { settleHold(decodeURIComponent(hold[1]), method, res); return res; }
          if (write && res && res.status === 202 && headers["x-pacto-hold"]) {
            // held by the Undo window (dashboard.Holding): kept with its hold id, so Undo can take it out again
            try { headers["x-pacto-hold-id"] = JSON.parse(res.body).hold.id; } catch (e) { /* no hold in the answer */ }
            settleWrite(keptId, { as: window.__pactoAs || "", method: method, path: u.pathname + u.search, body: b, headers: headers });
          } else if (write && res && res.status >= 200 && res.status < 300) {
            // x-pacto-name: the operation it proposed, so its replay names it the same (cold test 7 B1: a link to it, its
            // decision and the address a person reloads keep working)
            var op = null;
            try { op = /^\/api\/delivery\/operations$/.test(u.pathname) && JSON.parse(res.body).operation.metadata.name; } catch (e) { /* no operation in the answer */ }
            if (op) { headers["x-pacto-name"] = op; }
            settleWrite(keptId, { as: window.__pactoAs || "", method: method, path: u.pathname + u.search, body: b, headers: headers });
          } else if (write) {
            settleWrite(keptId, null);
          }
          return res;
        }, function (e) { settleWrite(keptId, null); throw e; });
      })
      .then(function (res) {
        return new Response(res.body, {
          status: res.status,
          headers: { "Content-Type": res.contentType || "application/json" },
        });
      });
  };
})();
