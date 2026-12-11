// Orphan routes (#600 M15h): every routable page of views.yaml (one route entry per area of src/app/router.ts AREAS,
// #/stages/* included) is reachable by clicking from Home. It boots the app once at 1440x900, then walks the in-page
// links breadth first: each page it opens adds every #/ link on it (sidebar, page body, closed folds), and a link whose
// page shape (area, depth, sub-page) it has opened three times already is skipped. It stops when every area is reached.
// The few areas a control opens rather than a link (CONTROLS) are reached by clicking that control. A page a person can
// only reach by typing its address is an orphan, and the run fails naming it and the pages it read.
//
// Usage (from pkg/dashboard/frontend): BASE=http://127.0.0.1:8026/index.html?live=0 node e2e-functional/orphans.mjs
// MAX (default 250) caps the pages opened.
import fs from 'fs';
import path from 'path';
import { fileURLToPath } from 'url';
import yaml from 'js-yaml';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const { chromium } = await import(path.join(HERE, '..', 'node_modules', 'playwright', 'index.mjs'));
const BASE = process.env.BASE_URL || process.env.BASE || 'http://127.0.0.1:8026/index.html?live=0';
const MAX = +process.env.MAX || 250;
const VIEWS = yaml.load(fs.readFileSync(path.join(HERE, '..', 'views.yaml'), 'utf8')).entries.filter((e) => e.kind === 'route').map((e) => e.view);
const want = new Set(VIEWS);

// the area a link opens, as router.ts route() picks it: a sub-page area (services/*/changes) first, else the first segment
export const areaOf = (hash) => {
  const seg = hash.replace(/^#/, '').split('?')[0].split('/').filter(Boolean).map((x) => { try { return decodeURIComponent(x); } catch { return x; } });
  if (seg.length > 2 && want.has(`${seg[0]}/*/${seg[2]}`)) return `${seg[0]}/*/${seg[2]}`;
  return seg[0] || 'home';
};
const shapeOf = (hash) => { const seg = hash.replace(/^#/, '').split('?')[0].split('/').filter(Boolean); return `${areaOf(hash)}|${seg.length}|${seg[2] ?? ''}`; };

const b = await chromium.launch();
const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } });
await ctx.route(/^https?:\/\/(?!127\.0\.0\.1|localhost)/, (rt) => rt.abort()).catch(() => {});
const p = await ctx.newPage();
const drawn = () => p.waitForFunction(() => { const a = document.querySelector('#app'), v = document.querySelector('main .view.on') || a; return !!v && a?.getAttribute('aria-busy') !== 'true' && !!v.querySelector('h1, h2, .empty'); }, null, { timeout: 60000 });
await p.goto(`${BASE}${BASE.includes('?') ? '&' : '?'}n=${Math.random().toString(36).slice(2)}#/`, { timeout: 30000 });
await drawn();

const reached = new Map([['home', '#/']]); // area -> the first link that opened it
const seen = new Set(['#/']), shapes = new Map(), queue = ['#/'];
let opened = 0;
while (queue.length && opened < MAX && [...want].some((v) => !reached.has(v))) {
  const h = queue.shift();
  try { await p.evaluate((x) => { location.hash = x; }, h.slice(1)); await p.waitForTimeout(150); await drawn(); } catch { continue; }
  opened++;
  const links = await p.evaluate(() => [...new Set([...document.querySelectorAll('a[href^="#/"]')].map((a) => a.getAttribute('href')))]);
  for (const l of links) {
    if (seen.has(l)) continue; seen.add(l);
    const a = areaOf(l); if (!reached.has(a)) reached.set(a, `${l} (on ${h})`);
    const s = shapeOf(l), n = shapes.get(s) || 0;
    if (n < 3) { shapes.set(s, n + 1); queue.push(l); }
  }
}
// the areas a control opens rather than a link: each one is clicked here, never assumed (the full-screen map is a button
// on Home's map, the glossary a palette command and a term tooltip's link)
const CONTROLS = {
  graph: ['the Full screen button on Home', async () => { await p.evaluate(() => { location.hash = '/'; }); await drawn(); await p.locator('#map-fs').click(); }],
  glossary: ['Open the glossary in the command palette', async () => { await p.keyboard.press('Control+k'); await p.locator('#sq').fill('glossary'); await p.locator('[role=option][data-h="#/glossary"]').first().click(); }],
};
for (const [v, [how, go]] of Object.entries(CONTROLS)) {
  if (reached.has(v) || !want.has(v)) continue;
  try { await go(); await p.waitForFunction((a) => location.hash.replace(/^#\/?/, '').split(/[/?]/)[0] === a, v, { timeout: 10000 }); await drawn(); reached.set(v, `by ${how}`); } catch (e) { console.log(`control for ${v} (${how}) failed: ${e.message.split('\n')[0]}`); }
}
await b.close();

const orphans = VIEWS.filter((v) => !reached.has(v));
for (const v of VIEWS) if (reached.has(v)) console.log(`ok ${v}: ${reached.get(v)}`);
for (const v of orphans) console.log(`FAIL orphan route ${v}: no link on the ${opened} pages read opens it`);
console.log(`orphans: ${orphans.length ? 'FAILS ' + orphans.length : 'NONE'} (${VIEWS.length} routable areas, ${opened} pages read, ${seen.size} links)`);
process.exit(orphans.length ? 1 : 0);
