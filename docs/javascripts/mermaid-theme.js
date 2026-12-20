// Material renders each diagram into a closed shadow root and styles it with a
// themeCSS string of its own, written over its --md-mermaid-* variables, which
// stylesheets/extra.css maps onto the shared tokens. That string covers nodes,
// edges, labels and sequence diagrams; its node edge and subgraph rules lose to
// Mermaid's default theme, which outlines nodes in purple, paints every cluster
// pale pink with a magenta edge and, in the dark scheme, leaves the cluster title
// unreadable. This appends the
// missing rules to whatever themeCSS Material passes, so clusters and every other
// diagram part take the tokens too. Loaded after the Mermaid runtime and before
// Material mounts the diagrams, at DOMContentLoaded.
(function () {
  if (typeof mermaid === "undefined" || !mermaid.initialize) return;
  var extra =
    ".node :is(rect,polygon,circle,ellipse,path){stroke:var(--c-edge)!important;stroke-width:1px!important}" +
    ".cluster rect{fill:var(--c-surface)!important;stroke:var(--c-border-strong)!important}" +
    ".cluster-label,.cluster-label span,.cluster text{color:var(--c-text-2)!important;fill:var(--c-text-2)!important}";
  var initialize = mermaid.initialize.bind(mermaid);
  mermaid.initialize = function (config) {
    config = config || {};
    return initialize(Object.assign({}, config, { themeCSS: (config.themeCSS || "") + extra }));
  };
})();
