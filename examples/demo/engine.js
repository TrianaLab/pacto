// engine.js — runs the Pacto engine (app.wasm) in a Web Worker.
//
// The engine's boot and its heavier answers take whole seconds of CPU. On the
// page's main thread that froze every animation until it finished, so the engine runs here and boot.js talks to it by message:
//
//   page -> worker  { id, op: "serve" | "persona" | "story", args }
//   worker -> page  { id, result } or { id, error }
//                   { type: "ready", ... }     the values main_wasm.go publishes
//                   { type: "refresh" }        the engine's pacto:refresh event
//                   { type: "failed" }
//
// Sibling assets carry the same cache-busting query this script was loaded with.
// A cluster=observe in it (boot.js passes the page's ?cluster=) is handed to
// the engine as __pactoCluster, the second demo cluster, which runs profile
// observe, and is left out of the sibling URLs so the cached engine is the same
// for every profile; org=, scale= and fleet= ride along the same way. A story=k (the
// story's boot) is handed over as __pactoStoryStart the same way: the engine
// then runs the story's requests only up to k, and op "story" runs the rest as
// the story reaches them (__pactoStory). A start=<ms> (boot.js keptStart) is
// handed over as __pactoStart the same way.
"use strict";

var query = new URLSearchParams(self.location.search);
self.__pactoCluster = query.get("cluster") || "";
self.__pactoOrg = query.get("org") || ""; // ?org=large or flat: the delivery profile (source_delivery_org.go)
self.__pactoScale = query.get("scale") || ""; // ?scale=: the cardinality multiplier (source_scale.go)
self.__pactoFleet = query.get("fleet") || ""; // ?fleet=small: the small team's fleet (source_small.go)
query.delete("scale");
query.delete("cluster");
query.delete("org");
query.delete("fleet");
self.__pactoStoryStart = query.get("story") || "";
query.delete("story");
self.__pactoStart = query.get("start") || ""; // when this browser first opened the demo (boot.js keptStart)
query.delete("start");
// The page's fixed-epoch clock (boot.js): the same shift, before wasm_exec.js and the Go runtime read the time.
var shift = Number(query.get("shift")) || 0;
query.delete("shift");
if (shift) {
  (function (D) {
    self.Date = class extends D {
      constructor() { super(...(arguments.length ? arguments : [D.now() + shift])); }
      static now() { return D.now() + shift; }
    };
  })(self.Date);
}
var v = query.toString() ? "?" + query.toString() : "";
importScripts("wasm_exec.js" + v);

self.__pactoOnReady = function () {
  postMessage({
    type: "ready",
    deliveryKey: self.__pactoDeliveryKey,
    persona: typeof self.__pactoPersona === "function",
  });
};

// main_wasm.go dispatches pacto:refresh on its global, which is this worker.
self.addEventListener("pacto:refresh", function () { postMessage({ type: "refresh" }); });

self.onmessage = function (e) {
  var m = e.data;
  try {
    var fn = { persona: self.__pactoPersona, story: self.__pactoStory, replaying: self.__pactoReplaying }[m.op] || self.__pactoServe;
    postMessage({ id: m.id, result: fn.apply(null, m.args) });
  } catch (err) {
    postMessage({ id: m.id, error: String(err) });
  }
};

// R4-12 (RC23): the download reports its progress to the page (bytes read, of the size the host names) at most four
// times a second, so a slow app.wasm reads as moving while bytes arrive, and only a real failure says it did not load.
function counted(r) {
  if (!r.ok) { throw new Error("app.wasm answered " + r.status); }
  var total = Number(r.headers.get("content-length")) || 0, got = 0, sent = 0;
  if (!r.body || typeof TransformStream !== "function") { return r; }
  var body = r.body.pipeThrough(new TransformStream({
    transform: function (chunk, ctl) {
      got += chunk.byteLength;
      var now = Date.now();
      if (now - sent > 250) { sent = now; postMessage({ type: "progress", got: got, total: total }); }
      ctl.enqueue(chunk);
    },
    flush: function () { postMessage({ type: "progress", got: got, total: total, done: true }); },
  }));
  return new Response(body, { status: r.status, headers: r.headers });
}
// R11-10 (RC23): app.wasm is content-addressed (its ?v= is the hash of its bytes, Makefile inject), so this browser keeps
// one copy in Cache Storage under that hash and a reload or another profile never downloads the engine again, whatever
// cache headers the static host sends. A new build has a new hash; the older copies are dropped.
var ENGINE_CACHE = "pacto-engine";
function engineFetch(url) {
  var bust = query.get("v") || "";
  if (!bust || typeof caches === "undefined") { return fetch(url).then(counted); }
  var key = new URL("app.wasm?v=" + bust, self.location.href).href;
  return caches.open(ENGINE_CACHE).then(function (c) {
    return c.match(key).then(function (hit) {
      if (hit) {
        var n = Number(hit.headers.get("content-length")) || 0;
        postMessage({ type: "progress", got: n, total: n, done: true });
        return hit;
      }
      return fetch(url).then(function (r) {
        if (r.ok) {
          c.put(key, r.clone()).then(function () {
            return c.keys().then(function (ks) { ks.forEach(function (k) { if (k.url !== key) { c.delete(k); } }); });
          }).catch(function () { /* storage full or off: the next load downloads it again */ });
        }
        return counted(r);
      });
    });
  }, function () { return fetch(url).then(counted); });
}
function instantiate(url, importObject) {
  function viaBuffer() {
    return engineFetch(url)
      .then(function (r) { return r.arrayBuffer(); })
      .then(function (buf) { return WebAssembly.instantiate(buf, importObject); });
  }
  if (typeof WebAssembly.instantiateStreaming === "function") {
    // Falls back when the host serves app.wasm with the wrong MIME type.
    return WebAssembly.instantiateStreaming(engineFetch(url), importObject).catch(viaBuffer);
  }
  return viaBuffer();
}

var go = new Go();
instantiate("app.wasm" + v, go.importObject)
  // go.run settles when the Go program ends; the page then starts a new engine on its next request (boot.js).
  .then(function (result) { return go.run(result.instance).then(function () { postMessage({ type: "exited" }); }); })
  .catch(function (err) {
    console.error("Pacto engine failed to load:", err);
    postMessage({ type: "failed" });
  });
