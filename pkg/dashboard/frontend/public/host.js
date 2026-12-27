// The host switches, read before anything else on the page (RC23). A file rather than an inline script so the
// dashboard's Content-Security-Policy can refuse every inline script.
//
// __pactoHostParam(name) is the one reader of a host switch (live, as, theme, the browser demo's scale, state and the
// rest: src/app/data/urlParams.ts HOST_KEYS): the address's query or, when a person put it after the hash (#/?live=0),
// the hash's query, so both forms open the same dashboard (unified audit round 1, U01). The page (data/bootParam.ts)
// and the browser demo's boot.js, which loads after this file, both call it and parse nothing themselves.
//
// It then applies the theme before first paint, by the same rule as themeOf in src/app/ui.svelte.ts: the saved choice
// (?theme= is saved), else the system's light or dark setting.
(function () {
  window.__pactoHostParam = function (name, loc) {
    var l = loc || window.location;
    var q = new URLSearchParams(l.search);
    if (q.has(name)) { return q.get(name); }
    var i = l.hash.indexOf('?');
    return i < 0 ? null : new URLSearchParams(l.hash.slice(i + 1)).get(name);
  };
  var t = localStorage.getItem('pacto-theme');
  var asked = window.__pactoHostParam('theme');
  if (asked === 'light' || asked === 'dark') { t = asked; localStorage.setItem('pacto-theme', asked); }
  var dark = t === 'dark' || (t !== 'light' && window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches);
  document.documentElement.setAttribute('data-theme', dark ? 'dark' : 'light');
})();
