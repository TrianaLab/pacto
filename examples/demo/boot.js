// boot.js — loads the Pacto engine (app.wasm) and routes the dashboard's API
// calls into it, so the whole dashboard runs client-side with no backend.
//
// Injected as a classic script BEFORE the app's ES module, so the fetch shim is
// installed before the Svelte app issues its first request. Loaded after
// wasm_exec.js (which defines the global `Go`).
(function () {
  "use strict";

  // The ported dashboard (next.html, #600) until it replaces index.html: the engine and its fetch shim only; the status
  // strip and the story drive the current dashboard's markup. It keeps the approved mockup's addresses: Home is #/,
  // and its own router lands the old #/fleet addresses on the new ones.
  var PORT = /\/next(\.html)?$/.test(window.location.pathname);

  // Story mode (plan #640): a bare URL (the opening, or the frame a story the tab
  // started was at) or a ?frame deep link opens the story (story.js mounts it), which
  // boots the engine at the agent's first request and runs the rest as the story
  // reaches them. Any hash route is a deep link into the full dashboard and keeps
  // today's behaviour, even mid-story: the whole world, no story chrome, the default
  // person.
  var storyMode = (function () {
    var h = window.location.hash;
    var q = new URLSearchParams(window.location.search);
    // A generated fleet (?fleet=N) has no story world.
    return !PORT && !q.has("fleet") && (q.has("frame") || h === "" || h === "#");
  })();

  // The legacy home (#/) and the superseded legacy LIST roots map to their product equivalents (the demo is
  // Fleet-capable, so these concepts live in the product IA). Doing it here, before the
  // Svelte app runs, means the demo never even briefly mounts a legacy screen. A
  // replaceState leaves no legacy URL in history and does not reload the document.
  // Name-bearing legacy detail URLs (#/services/<name>, #/owners/<id>) are left for the
  // app to resolve through the Product API; any product or other deep link is preserved.
  (function canonicalizeLegacyRoots() {
    if (PORT) { return; }
    var LEGACY = { "#/": "#/fleet", "#/services": "#/fleet/services", "#/graph": "#/fleet/graph", "#/owners": "#/fleet/owners" };
    var path = window.location.hash.split("?")[0];
    if (LEGACY[path]) { window.history.replaceState(null, "", LEGACY[path]); }
  })();

  // Capture the real fetch before we shadow window.fetch below.
  var realFetch = window.fetch.bind(window);

  // Resolve sibling assets (app.wasm) relative to THIS script's URL so it works
  // under any base path and from the 404.html SPA fallback at a deep link.
  var scriptURL = (document.currentScript && document.currentScript.src) || window.location.href;

  // Readiness gate: resolved once the engine in the worker is up and
  // __pactoServe is installed. API calls made before then queue on this promise.
  var resolveReady, rejectReady;
  window.__pactoReady = new Promise(function (resolve, reject) { resolveReady = resolve; rejectReady = reject; });

  // Status strip, outside story mode (the story's own bar says all of it there). The
  // Svelte shell paints in about a second, but app.wasm is tens of megabytes and every
  // API call queues behind it, so on an ordinary connection a visitor sees a dashboard
  // whose content area is an empty heading for seconds. One strip says why, says the
  // fleet is fabricated and offers a way back to the documentation this demo is linked
  // from. It lives HERE rather than in the dashboard app because none of it is true of
  // a real deployment. A failed engine shows it in story mode too: without it, every
  // panel stays empty and nothing anywhere says why.
  if (!PORT) (function demoStatusStrip() {
    // The explainer, not the docs root: it says why the fixture opens on a
    // degraded-source banner and why one config name appears twice. Relative, so it
    // resolves under both /demo/ and /<version>/demo/.
    var DOCS_HREF = "../examples/dashboard-demo/";

    // The fixture disclosure, owed on load: the fleet is fabricated, and two of its
    // properties read as bugs and are deliberate.
    var NOTICE = "Demo: a made-up fleet of services, running entirely in your browser. Two things that look like bugs are deliberate.";

    var el, label, meter;
    // The strip mounts on DOMContentLoaded, but the engine can resolve or fail
    // before that. Hold the latest message so the outcome is never dropped.
    var pending = "Loading the Pacto engine. The panels fill in when it lands.";
    // A counter is the cheapest honest proof of life during a download this large.
    // The transfer size comes from the response's own Content-Length rather than a
    // number written here. Both live in a span marked aria-hidden: the per-second
    // update is noise to a screen reader, and only `label` carries anything worth
    // announcing.
    var t0 = Date.now();
    var sizeText = "";
    var finished = false;
    var ticker = setInterval(paint, 1000);

    function paint() {
      // `finished` matters because the engine can resolve before DOMContentLoaded.
      if (!meter || finished) { return; }
      meter.textContent = sizeText + Math.round((Date.now() - t0) / 1000) + "s";
    }
    // Called with the wasm response's Content-Length, which may be absent.
    window.__pactoDemoSize = function (bytes) {
      var n = Number(bytes);
      if (n > 0) { sizeText = Math.round(n / 1e6) + " MB · "; paint(); }
    };

    function done() { finished = true; clearInterval(ticker); if (meter) { meter.textContent = ""; } }

    function mount() {
      var style = document.createElement("style");
      style.textContent =
        // A band across the top of the page, in the page's own flow: it never floats, so it
        // can never cover what the dashboard drew.
        "#pacto-demo-strip{position:relative;box-sizing:border-box;width:100%;" +
        "display:flex;gap:.6rem;align-items:center;flex-wrap:wrap;justify-content:center;" +
        "padding:.5rem .9rem;background:#1e293b;color:#e2e8f0;" +
        "font:400 .8125rem/1.4 system-ui,-apple-system,'Segoe UI',sans-serif}" +
        "#pacto-demo-strip a{color:#a5b4fc;text-decoration:underline;white-space:nowrap}" +
        "#pacto-demo-strip>span:first-child{flex:1 1 18rem;min-width:0}" +
        "#pacto-demo-meter{color:#94a3b8;font-variant-numeric:tabular-nums;white-space:nowrap}" +
        // display:flex above beats the hidden attribute, so say so explicitly.
        "#pacto-demo-strip[hidden]{display:none}" +
        "#pacto-demo-close{appearance:none;border:0;background:none;" +
        "color:#94a3b8;font:inherit;line-height:1;cursor:pointer;border-radius:999px;" +
        "padding:.2rem .4rem;margin:-.2rem -.3rem -.2rem 0}" +
        "#pacto-demo-close:hover{color:#e2e8f0;background:rgba(148,163,184,.2)}" +
        "#pacto-demo-strip a:focus-visible,#pacto-demo-close:focus-visible{outline:2px solid #a5b4fc;outline-offset:2px}" +
        "@media (max-width:480px){#pacto-demo-strip{font-size:.75rem;padding:.4rem .7rem}}";
      document.head.appendChild(style);

      el = document.createElement("div");
      el.id = "pacto-demo-strip";
      el.setAttribute("data-testid", "demo-strip");
      // role=status + aria-live so the loading -> ready transition is announced.
      el.setAttribute("role", "status");
      el.setAttribute("aria-live", "polite");
      el.hidden = storyMode;
      label = document.createElement("span");
      meter = document.createElement("span");
      meter.id = "pacto-demo-meter";
      meter.setAttribute("aria-hidden", "true");
      var link = document.createElement("a");
      link.href = DOCS_HREF;
      link.textContent = "About this demo";
      // Dismissed for the tab only: a reload is a fresh visitor as far as this fixture knows.
      var close = document.createElement("button");
      close.id = "pacto-demo-close";
      close.type = "button";
      close.setAttribute("data-testid", "demo-strip-close");
      close.setAttribute("aria-label", "Dismiss this notice");
      close.textContent = "×";
      close.addEventListener("click", function () { el.hidden = true; });
      el.appendChild(label);
      el.appendChild(meter);
      el.appendChild(link);
      el.appendChild(close);
      // First in the body, so it sits above the dashboard rather than over it.
      document.body.insertBefore(el, document.body.firstChild);
      // The dashboard's sidebar runs the window height under its top bar. While this band
      // is on screen the sidebar takes the band's visible height off its own.
      function inset() {
        var b = el.hidden ? 0 : Math.max(0, el.getBoundingClientRect().bottom);
        document.documentElement.style.setProperty("--shell-top-inset", Math.round(b) + "px");
      }
      window.addEventListener("scroll", inset, { passive: true });
      window.addEventListener("resize", inset);
      if (window.ResizeObserver) { new window.ResizeObserver(inset).observe(el); }
      close.addEventListener("click", inset);
      inset();
      label.textContent = pending;
      paint();
    }

    function say(text) { pending = text; if (label) { label.textContent = text; } }

    if (document.readyState === "loading") {
      document.addEventListener("DOMContentLoaded", mount);
    } else {
      mount();
    }
    window.__pactoReady.then(function () { done(); say(NOTICE); });
    window.__pactoDemoFailed = function () {
      done();
      say("The Pacto engine did not load, so every panel will stay empty. Try reloading.");
      if (el) { el.hidden = false; }
    };
  })();

  // ---- simulated sign-in and persona switch -----------------------------------

  var PERSONAS = [
    ["pay-agent", "pay-agent", "an agent working for a developer; it can propose changes but cannot decide them"],
    ["alice", "Alice", "team payments; changes that break other teams go to those teams"],
    ["carol", "Carol", "team orders; asked when a change breaks orders"],
    ["acme-alice", "alice@acme.io", "team payments-ops; the person the story's agent works for"]
  ];
  var persona = "pay-agent";
  // Resolves to "" or the reason the engine refused the switch.
  function setPersona(name, fresh) {
    var asked = typeof window.__pactoPersona === "function" ? window.__pactoPersona(name, fresh) : "the engine is not loaded";
    return Promise.resolve(asked).then(function (err) {
      if (!err) { persona = name; window.dispatchEvent(new Event("pacto:refresh")); }
      return err;
    });
  }
  window.__pactoDemo = { setPersona: setPersona };
  // In story mode the visitor is the person the agent works for.
  if (storyMode) { window.__pactoReady.then(function () { return setPersona("acme-alice", false); }); }

  (function signInDialogStyle() {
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
  })();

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

  // The engine runs in a Web Worker (engine.js), so its boot and its heavier
  // answers never stall the page: the skeletons keep moving and the counter keeps
  // counting. Calls go over postMessage and come back as promises; the worker
  // gets this script's own cache-busting query.
  // The page's ?fleet=N (40, 400, 3000 or 10000) rides along: the engine then serves a
  // generated fleet of N services instead of the narrative one.
  var engineURL = new URL("engine.js" + new URL(scriptURL).search, scriptURL);
  var fleetSize = new URLSearchParams(window.location.search).get("fleet");
  if (fleetSize) { engineURL.searchParams.set("fleet", fleetSize); }
  // The page's ?cluster=observe opens the second demo cluster, which runs profile observe.
  var cluster = new URLSearchParams(window.location.search).get("cluster");
  if (cluster) { engineURL.searchParams.set("cluster", cluster); }
  var org = new URLSearchParams(window.location.search).get("org"); // large or flat: Delivery's organization profile
  if (org) { engineURL.searchParams.set("org", org); }
  var worker;
  var down = false;
  // The story boots the engine at the agent's first request (engine.js, __pactoStoryStart).
  if (storyMode) { engineURL.searchParams.set("story", "1"); }
  var calls = {};
  var nextCall = 0;
  function call(op, args) {
    return new Promise(function (resolve, reject) {
      var id = ++nextCall;
      calls[id] = { resolve: resolve, reject: reject };
      worker.postMessage({ id: id, op: op, args: args });
    });
  }
  function failed() { if (window.__pactoDemoFailed) { window.__pactoDemoFailed(); } }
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
    failed();
  }
  function startEngine() {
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
      } else if (m.type === "size") {
        if (window.__pactoDemoSize) { window.__pactoDemoSize(m.bytes); }
      } else if (m.type === "refresh") {
        window.dispatchEvent(new Event("pacto:refresh"));
      } else if (m.type === "ready") {
        window.__pactoDeliveryKey = m.deliveryKey;
        window.__pactoPactifyPlan = m.pactifyPlan;
        // __pactoPersona(name, fresh) resolves to "" or the reason it was refused.
        if (m.persona) { window.__pactoPersona = function (name, fresh) { return call("persona", [name, !!fresh]); }; }
        // __pactoServe(method, path, body?, headers?) resolves to { status, body,
        // contentType }. A test may wrap it; the fetch shim reads it at call time.
        window.__pactoServe = function (method, path, body, headers) { return call("serve", [method, path, body, headers || {}]); };
        // __pactoStoryWorld(k) runs the agent's requests 1..k the engine has not run
        // (story.js calls it as the story reaches them); it resolves to "" or an error.
        window.__pactoStoryWorld = function (k) { return call("story", [k]); };
        // The story's timing budget (e2e/story-timing.spec.ts) reads this mark.
        if (window.performance && performance.mark) { performance.mark("pacto:engine-ready"); }
        // The ported dashboard signs in as a person: alice of the payments team, who may approve. An agent in the user
        // chip is never the demo default (?as=pay-agent or carol picks another persona).
        if (PORT && m.persona) {
          var as = new URLSearchParams(window.location.search).get("as") || "alice";
          // The simulated sign-in a write asks for (signIn in lib/session.svelte.ts): the person signs in again as
          // themselves, as the current dashboard's tours.js does, so a create, accept or declare reaches its signed end.
          window.__pactoSignIn = function (hash, fresh) {
            var dlg = document.createElement("dialog");
            dlg.id = "pacto-signin";
            dlg.setAttribute("aria-labelledby", "pacto-signin-title");
            dlg.innerHTML = '<form method="dialog"><h2 id="pacto-signin-title">Simulated sign-in</h2>' +
              "<p>A real install sends you to your company login, and Pacto signs with the identity it returns.</p>" +
              '<p><button type="submit" class="btn primary" value="' + as + '">Sign in again as ' + as + "</button></p>" +
              '<p><button type="submit" class="btn" value="">Cancel</button></p></form>';
            dlg.addEventListener("close", function () {
              var go = function () { if (hash && window.location.hash !== hash) { window.location.hash = hash; } };
              if (dlg.returnValue) { Promise.resolve(call("persona", [dlg.returnValue, true])).then(go, go); }
              dlg.parentNode.removeChild(dlg);
            });
            document.body.appendChild(dlg);
            dlg.showModal();
          };
          call("persona", [as, false]).then(resolveReady, resolveReady);
        } else {
          resolveReady();
        }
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
    var bodyPromise;
    if (init.body != null) {
      bodyPromise = Promise.resolve(String(init.body));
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
    if (down && PORT) { restartEngine(); }
    return window.__pactoReady
      .then(function () { return bodyPromise; })
      .then(function (body) {
        return window.__pactoServe(method, u.pathname + u.search, body && body.length ? body : null, headers);
      })
      .then(function (res) {
        return new Response(res.body, {
          status: res.status,
          headers: { "Content-Type": res.contentType || "application/json" },
        });
      });
  };
})();
