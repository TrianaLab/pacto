// boot.js — loads the Pacto engine (app.wasm) and routes the dashboard's API
// calls into it, so the whole dashboard runs client-side with no backend.
//
// Injected as a classic script BEFORE the app's ES module, so the fetch shim is
// installed before the dashboard issues its first request. Loaded after
// wasm_exec.js (which defines the global `Go`).
(function () {
  "use strict";

  // Story mode: a bare URL (the opening, or the frame a story the tab started was
  // at) or a ?frame deep link opens the demo story (story.js mounts it), which boots
  // the engine at the agent's first request and runs the rest as the story reaches
  // them. Any hash route is a deep link into the full dashboard and keeps its
  // behaviour, even mid-story: the whole world, no story chrome, the default person.
  var storyMode = (function () {
    var h = window.location.hash;
    return new URLSearchParams(window.location.search).has("frame") || h === "" || h === "#";
  })();
  // story.js reads it: the dashboard lands a bare address on #/ before the story mounts.
  window.__pactoStoryMode = storyMode;

  // The demo's reader last opened the dashboard ten days ago, before the newest version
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
  // The story boots the engine at the agent's first request (engine.js, __pactoStoryStart).
  if (storyMode) { engineURL.searchParams.set("story", "1"); }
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
        // The dashboard signs in as a person: alice of the payments team, who may approve. An agent in the user
        // chip is never the demo default (?as=pay-agent or carol picks another persona). In story mode the visitor
        // is alice@acme.io, the person the story's agent works for.
        if (m.persona) {
          var as = storyMode ? "acme-alice" : new URLSearchParams(window.location.search).get("as") || "alice";
          // __pactoSetPersona(name, fresh) switches who the tab acts as and resolves to "" or the reason the engine
          // refused; the page reads again as that person (pacto:identity). __pactoAs names who it acts as now.
          window.__pactoAs = as;
          window.__pactoSetPersona = function (name, fresh) {
            return Promise.resolve(call("persona", [name, !!fresh])).then(function (err) {
              if (!err) { window.__pactoAs = name; window.dispatchEvent(new Event("pacto:identity")); }
              return err;
            }, function (e) { return String(e && e.message || e); });
          };
          // The people of the demo: each is already signed in, so Switch person picks one instead of leaving for a login.
          var PEOPLE = [
            ["alice", "Alice", "team payments; changes that break other teams go to those teams"],
            ["carol", "Carol", "team orders; asked when a change breaks orders"],
            ["pay-agent", "pay-agent", "an agent working for a developer; it can propose changes but cannot decide them"],
            ["acme-alice", "alice@acme.io", "team payments-ops; the person the story's agent works for"]
          ];
          // The User menu lists them under Switch person, so switching is one click from the menu.
          window.__pactoPeople = PEOPLE;
          // The simulated sign-in the dashboard opens instead of leaving for /auth/login (signIn in lib/session.svelte.ts):
          // leaving would reload the page and lose the tab's whole simulation. A write that asks for a fresh sign-in signs
          // the same person in again; Switch person picks another person's existing session.
          window.__pactoSignIn = function (hash, fresh) {
            var dlg = document.createElement("dialog");
            dlg.id = "pacto-signin";
            dlg.setAttribute("data-testid", "demo-signin");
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
            var now = window.__pactoAs;
            el("h2", form, fresh ? "Simulated sign-in" : "Switch person").id = "pacto-signin-title";
            el("p", form, fresh ? "A real install sends you to your company login, and Pacto signs with the identity it returns."
              : "Each person here is already signed in, and a person on the asked team decides with that sign-in.");
            (fresh ? [[now, now, ""]] : PEOPLE).forEach(function (p) {
              var b = el("button", el("p", form), fresh ? "Sign in again as " + p[0] : "", fresh ? "btn primary" : "btn");
              if (!fresh) { el("strong", b, p[1]); b.appendChild(document.createTextNode(" — " + p[2])); }
              if (!fresh && p[0] === now) { b.setAttribute("aria-current", "true"); }
              b.type = "submit";
              b.value = p[0];
              b.setAttribute("data-testid", fresh ? "demo-signin-submit" : "demo-persona-" + p[0]);
            });
            var cancel = el("button", el("p", form), "Cancel", "btn");
            cancel.type = "submit";
            cancel.value = "";
            cancel.setAttribute("data-testid", "demo-signin-cancel");
            dlg.addEventListener("close", function () {
              var go = function () { if (hash && window.location.hash !== hash) { window.location.hash = hash; } };
              if (dlg.returnValue) { window.__pactoSetPersona(dlg.returnValue, !!fresh).then(go, go); } else { go(); }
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
