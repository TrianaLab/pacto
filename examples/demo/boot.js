// boot.js — loads the Pacto engine (app.wasm) and routes the dashboard's API
// calls into it, so the whole dashboard runs client-side with no backend.
//
// Injected as a classic script BEFORE the app's ES module, so the fetch shim is
// installed before the dashboard issues its first request. Loaded after
// wasm_exec.js (which defines the global `Go`).
(function () {
  "use strict";

  // The demo's reader, like the approved mockup's alice, last opened the dashboard ten days ago, before the newest version
  // of each service (published a week before the demo loads): the line Home, the feed and the contract history's "Since
  // my last visit" draw at (lib/lastVisit.ts reads it once, then stores now).
  try { window.localStorage.setItem("pacto.lastVisit", new Date(Date.now() - 10 * 864e5).toISOString()); } catch (e) { /* private mode: a first visit */ }

  // Capture the real fetch before we shadow window.fetch below.
  var realFetch = window.fetch.bind(window);

  // Resolve sibling assets (app.wasm) relative to THIS script's URL so it works
  // under any base path and from the 404.html SPA fallback at a deep link.
  var scriptURL = (document.currentScript && document.currentScript.src) || window.location.href;

  // Readiness gate: resolved once the engine in the worker is up and
  // __pactoServe is installed. API calls made before then queue on this promise.
  var resolveReady, rejectReady;
  window.__pactoReady = new Promise(function (resolve, reject) { resolveReady = resolve; rejectReady = reject; });

  // The guided tours (tour.js runs them, tours.js holds them). Their buttons sit where the dashboard puts first-visit help:
  // inside the Start here strip while it shows, and in a strip of their own just below its place once a reader has
  // dismissed it, so a returning visitor can still take a tour. Nothing starts until a button is pressed, and the buttons
  // show only once the engine has landed: a tour of an empty dashboard is a dead tour.
  (function demoTour() {
    var T = window.__pactoTour;
    var tours = window.__pactoTours;
    if (!T || !tours) { return; }
    var DOCS_HREF = "../examples/dashboard-demo/";
    var HIDE_KEY = "pacto-demo-tour-hidden";
    function make(tag, parent, text, cls) {
      var n = document.createElement(tag);
      if (text) { n.textContent = text; }
      if (cls) { n.className = cls; }
      if (parent) { parent.appendChild(n); }
      return n;
    }
    // The controls, moved between the two places as the Start here strip shows or hides.
    var ctl = make("span");
    ctl.id = "pacto-demo-tour";
    ctl.hidden = true;
    var fleet = make("button", ctl, "Take the guided tour", "btn sm primary");
    fleet.type = "button";
    fleet.setAttribute("data-testid", "demo-tour-start");
    var delivery = make("button", ctl, "Play the delivery story", "btn sm");
    delivery.type = "button";
    delivery.setAttribute("data-testid", "demo-delivery-start");
    make("a", ctl, "About this demo").href = DOCS_HREF;
    // The strip of their own once Start here is dismissed: the fixture notice and the controls, dismissed for the tab only.
    var band = make("nav", null, "", "hint");
    band.id = "pacto-demo-band";
    band.setAttribute("aria-label", "Demo");
    make("b", band, "Demo");
    make("span", band, tours.notice);
    var hide = make("button", null, "Hide", "btn sm");
    hide.type = "button";
    hide.addEventListener("click", function () {
      try { window.sessionStorage.setItem(HIDE_KEY, "1"); } catch (e) { /* hidden until the next render */ }
      band.remove();
    });

    var last = null;
    function bubbleRoom(bubble) {
      // The bubble floats over the foot of the page, so the page reserves its height while a tour runs.
      document.body.style.paddingBottom = bubble ? bubble.getBoundingClientRect().height + 24 + "px" : "";
    }
    function start(tour, btn) {
      if (T.running()) { return; }
      last = btn;
      T.start(tour, {
        docsHref: DOCS_HREF,
        onStart: bubbleRoom,
        onExit: function () { bubbleRoom(null); if (last && last.isConnected) { last.focus(); } }
      });
    }
    fleet.addEventListener("click", function () { start(tours.fleet, fleet); });
    delivery.addEventListener("click", function () { start(tours.delivery, delivery); });

    // The dashboard mounts after this script and re-renders around the strip, so the controls are placed (and placed
    // again) whenever the page changes: inside #hint before its Got it button, else in the band right after #hint.
    function place() {
      var hint = document.getElementById("hint");
      if (!hint) { return; }
      if (!hint.hidden) {
        if (ctl.parentNode !== hint) { hint.insertBefore(ctl, document.getElementById("hint-x")); }
        if (band.isConnected) { band.remove(); }
        return;
      }
      var hidden = false;
      try { hidden = !!window.sessionStorage.getItem(HIDE_KEY); } catch (e) { /* no storage: show it */ }
      if (hidden) { return; }
      if (ctl.parentNode !== band) { band.appendChild(ctl); band.appendChild(hide); }
      if (band.previousSibling !== hint) { hint.after(band); }
    }
    new MutationObserver(place).observe(document.documentElement, { childList: true, subtree: true, attributes: true, attributeFilter: ["hidden"] });
    window.__pactoReady.then(function () { ctl.hidden = false; place(); }, function () { /* the engine did not load: no tour */ });
  })();

  // The engine runs in a Web Worker (engine.js), so its boot and its heavier
  // answers never stall the page. Calls go over postMessage and come back as promises; the worker
  // gets this script's own cache-busting query.
  var engineURL = new URL("engine.js" + new URL(scriptURL).search, scriptURL);
  // The page's ?cluster=observe opens the second demo cluster, which runs profile observe.
  var cluster = new URLSearchParams(window.location.search).get("cluster");
  if (cluster) { engineURL.searchParams.set("cluster", cluster); }
  var org = new URLSearchParams(window.location.search).get("org"); // large or flat: Delivery's organization profile
  if (org) { engineURL.searchParams.set("org", org); }
  var scale = new URLSearchParams(window.location.search).get("scale"); // the cardinality multiplier (source_scale.go)
  if (scale) { engineURL.searchParams.set("scale", scale); }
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
        // The dashboard signs in as a person: alice of the payments team, who may approve. An agent in the user
        // chip is never the demo default (?as=pay-agent or carol picks another persona).
        if (m.persona) {
          var as = new URLSearchParams(window.location.search).get("as") || "alice";
          // The simulated sign-in a write asks for (signIn in lib/session.svelte.ts): the person signs in again as
          // themselves, so a create, accept or declare reaches its signed end.
          window.__pactoSignIn = function (hash, fresh) {
            var dlg = document.createElement("dialog");
            dlg.id = "pacto-signin";
            dlg.setAttribute("aria-labelledby", "pacto-signin-title");
            // ?as= is untrusted URL input: it only ever reaches the dialog as text and an attribute, never as markup.
            var el = function (tag, parent, text, cls) {
              var n = document.createElement(tag);
              if (text) { n.textContent = text; }
              if (cls) { n.className = cls; }
              parent.appendChild(n);
              return n;
            };
            var form = el("form", dlg);
            form.setAttribute("method", "dialog");
            el("h2", form, "Simulated sign-in").id = "pacto-signin-title";
            el("p", form, "A real install sends you to your company login, and Pacto signs with the identity it returns.");
            var again = el("button", el("p", form), "Sign in again as " + as, "btn primary");
            again.type = "submit";
            again.value = as;
            var cancel = el("button", el("p", form), "Cancel", "btn");
            cancel.type = "submit";
            cancel.value = "";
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
    if (down) { restartEngine(); }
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
