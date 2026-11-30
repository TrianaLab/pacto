// Apply the saved theme before first paint. A file rather than an inline script
// so the dashboard's Content-Security-Policy can refuse every inline script.
(function () {
  var t = localStorage.getItem('pacto-theme');
  // Dark unless the reader chose light (the approved mockup opens dark).
  document.documentElement.setAttribute('data-theme', t === 'light' ? 'light' : 'dark');
})();
