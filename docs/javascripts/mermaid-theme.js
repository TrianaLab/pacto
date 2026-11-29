// Material styles subgraphs with `.cluster rect { fill: var(...) }` in the
// themeCSS it hands to Mermaid, but Mermaid prefixes its own theme rules with the
// diagram id, so its light default cluster fill wins in both colour schemes. In
// the dark scheme that paints light node text on a near-white subgraph. Raising
// Material's own rule over Mermaid's is the whole fix: the colours stay Material's.
// Deferred after mermaid.min.js, so it runs before Material calls initialize().
(function () {
  if (typeof mermaid === "undefined") return;
  var initialize = mermaid.initialize.bind(mermaid);
  mermaid.initialize = function (config) {
    var css = (config && config.themeCSS) || "";
    return initialize(Object.assign({}, config, {
      themeCSS: css + ".cluster rect{fill:var(--md-default-fg-color--lightest)!important}",
    }));
  };
})();
