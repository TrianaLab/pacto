// engine.js — runs the Pacto engine (app.wasm) in a Web Worker.
//
// The engine's boot and its heavier answers take whole seconds of CPU. On the
// page's main thread that froze every animation and the loading counter until
// it finished, so the engine runs here and boot.js talks to it by message:
//
//   page -> worker  { id, op: "serve" | "persona" | "story", args }
//   worker -> page  { id, result } or { id, error }
//                   { type: "size", bytes }    the download's Content-Length
//                   { type: "ready", ... }     the values main_wasm.go publishes
//                   { type: "refresh" }        the engine's pacto:refresh event
//                   { type: "failed" }
//
// Sibling assets carry the same cache-busting query this script was loaded with.
// A fleet=N in it (boot.js passes the page's ?fleet=N) is handed to the engine
// as __pactoFleet, which then builds a generated fleet of N services, and is
// left out of the sibling URLs so the cached engine is the same for every size.
// A cluster=observe rides along the same way as __pactoCluster: the second demo
// cluster, which runs profile observe.
// A story=k (the story's boot) is handed over as __pactoStoryStart the same way:
// the engine then runs the story's requests only up to k, and op "story" runs
// the rest as the story reaches them (__pactoStory).
"use strict";

var query = new URLSearchParams(self.location.search);
self.__pactoFleet = query.get("fleet") || "";
self.__pactoCluster = query.get("cluster") || "";
self.__pactoOrg = query.get("org") || ""; // ?org=large or flat: the delivery profile (source_delivery_org.go)
query.delete("fleet");
query.delete("cluster");
query.delete("org");
self.__pactoStoryStart = query.get("story") || "";
query.delete("story");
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
    var fn = { persona: self.__pactoPersona, story: self.__pactoStory }[m.op] || self.__pactoServe;
    postMessage({ id: m.id, result: fn.apply(null, m.args) });
  } catch (err) {
    postMessage({ id: m.id, error: String(err) });
  }
};

function instantiate(url, importObject) {
  // Fetch first and hand the Response to instantiateStreaming, only so the page
  // can show the real transfer size from Content-Length.
  function announce(r) {
    postMessage({ type: "size", bytes: r.headers.get("content-length") });
    return r;
  }
  function viaBuffer() {
    return fetch(url)
      .then(announce)
      .then(function (r) { return r.arrayBuffer(); })
      .then(function (buf) { return WebAssembly.instantiate(buf, importObject); });
  }
  if (typeof WebAssembly.instantiateStreaming === "function") {
    // Falls back when the host serves app.wasm with the wrong MIME type.
    return WebAssembly.instantiateStreaming(fetch(url).then(announce), importObject).catch(viaBuffer);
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
