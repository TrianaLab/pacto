// Apply the theme before first paint. A file rather than an inline script
// so the dashboard's Content-Security-Policy can refuse every inline script.
// The same rule as themeOf in src/app/ui.svelte.ts: the saved choice, else the
// system's light or dark setting.
(function () {
  var t = localStorage.getItem('pacto-theme');
  var q = new URLSearchParams(location.search).get('theme');
  if (q === 'light' || q === 'dark') { t = q; localStorage.setItem('pacto-theme', q); }
  var dark = t === 'dark' || (t !== 'light' && window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches);
  document.documentElement.setAttribute('data-theme', dark ? 'dark' : 'light');
})();
