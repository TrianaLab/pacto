// The demo app page a preview's route opens (source_preview.go demoAppURL): it names the service, the version that
// answers, the preview environment and the route a live preview serves, from its query.
const q = new URLSearchParams(location.search);
for (const k of ['service', 'version', 'environment', 'route']) {
  const el = document.querySelector(`[data-pa-${k}]`);
  if (el && q.get(k)) el.textContent = q.get(k);
}
if (q.get('service')) document.title = `${q.get('service')} preview`;
// R11-11 (RC60): the way back is a link into the service's builder (where Publish and Discard are), never a sentence alone
const back = document.querySelector('[data-pa-back]');
if (back && q.get('service')) back.setAttribute('href', `index.html#/services/${encodeURIComponent(q.get('service'))}?edit=1`);
