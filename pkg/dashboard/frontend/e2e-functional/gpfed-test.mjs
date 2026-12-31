// gpfed-test on the real build (#600 M15c): a golden path's page (what it builds on, what it created, how a developer
// starts from it and the ladder new services follow), a service behind its golden path (the API's origin.behind: the
// newest revision and the command that plans the upgrade, never a failure) and federation (the Pacto installations Data
// sources reads, a child Unknown with its age, and the Pacto installation kind on Connect). Detectors and axe on each
// route, both themes, 1440 and 390.
import { pageKit } from './kit.mjs';
const { open, ok, done } = await pageKit();
const p = await open(1440, 1000);
const GP = 'http-service';
const detail = (kind, key) => p.evaluate(async ([k, key]) => (await fetch(`/api/fleet/entities/${k}?key=${encodeURIComponent(key)}`)).json(), [kind, key]);

await p.go(`#/golden-paths/${GP}`);
// the isometric figure engraves its platforms' names, shortened to fit, and names each whole in its <title> (M15e)
const t = (await p.locator('#app').innerText()) + '\n' + (await p.locator('#app svg title').allTextContents()).join('\n');
ok(/Builds on/.test(t) && /Created/.test(t) && /Every service it created/.test(t), `${GP}: what it builds on, what it created and every service it created`);
const use = await p.locator('#app .gp-use').innerText().catch(() => '');
ok(/pacto init \S+ --from \S+/.test(use) && /follows ladder|ladder|move through/.test(use), `${GP}: how a developer starts from it (pacto init --from) and the ladder new services follow (${use.split('\n').slice(1, 3).join(' · ').slice(0, 90)})`);

// every service the golden path created: the API's origin.behind is drawn on its page, and only there
const kids = await p.$$eval('#app a[href^="#/services/"]', (A) => [...new Set(A.map((a) => decodeURIComponent(a.getAttribute('href').slice(11)).split(/[/?]/)[0]))]);
let behind = 0; const bad = [];
for (const s of kids.slice(0, 8)) {
  const d = await detail('service', s).catch(() => null); const b = d?.service?.origin?.behind;
  await p.go(`#/services/${encodeURIComponent(s)}`); const n = await p.locator('#app .gp-behind').textContent().catch(() => '') ?? ''; /* under More details, closed */
  if (b) { behind++; if (!n.includes(`(${b.version} → ${b.newest})`) || !n.includes(b.upgrade)) bad.push(`${s}: behind ${b.version} → ${b.newest} but the page says "${n.slice(0, 80)}"`); }
  else if (n) bad.push(`${s}: says it is behind, the answer does not`);
}
ok(kids.length > 0 && !bad.length, `${kids.length} services created from ${GP}: ${behind} behind, each with its newest revision and the upgrade command; the rest say nothing${bad.length ? ': ' + bad.join('; ') : ''}`);

await p.go('#/build/path/sources'); const src = await p.locator('#app').innerText();
ok(/Pacto installation/.test(src) && /Unknown · as of \d+ min ago/.test(src) && /federated/.test(src), 'Data sources: the Pacto installations it federates, a child Unknown with its age');
await p.go('#/build/path/sources/connect?step=1'); ok(/Pacto installation/.test(await p.locator('#app').innerText()), 'Connect a data source offers the Pacto installation kind');

const svc = kids[0];
for (const th of ['light', 'dark']) for (const [w, h] of [[1440, 1000], [390, 844]]) { const q = await open(w, h, th);
  for (const r of [`#/golden-paths/${GP}`, ...(svc ? [`#/services/${encodeURIComponent(svc)}`] : []), '#/build/path/sources']) { await q.go(r); await q.scan(`${th} ${w} ${r}`); } }
await done('gpfed');
