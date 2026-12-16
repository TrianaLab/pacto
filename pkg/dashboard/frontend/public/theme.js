// Apply the saved theme before first paint. A file rather than an inline script
// so the dashboard's Content-Security-Policy can refuse every inline script.
(function () {
  var t = localStorage.getItem('pacto-theme');
  // Light unless the reader chose dark.
  document.documentElement.setAttribute('data-theme', t === 'dark' ? 'dark' : 'light');
})();
