import * as ENV from './env.mjs';
// Every entry of route-map.yaml on the built dashboard. Per route at 1440x900: the visible h1/h2 headings of main are
// exactly the map's landmarks (count, document order, above the fold or not), each "a left-of b" relation holds and every
// action is a visible button; once: the sidebar links in order. Gaps are waived per route in waivers.yaml.
// Usage: node landmarks.mjs [route-id,...]
import fs from 'fs';
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const yaml = await import(NM + 'js-yaml/dist/js-yaml.mjs');
const { memServe } = await import('./serve-mem.mjs');
const map = yaml.load(fs.readFileSync(new URL('./route-map.yaml', import.meta.url).pathname, 'utf8'));
const BASE = `${ENV.PAGE}?live=0`;
const only = process.argv[2] ? process.argv[2].split(',') : null;
const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
// {mon} and {ymon} in a heading are today's and yesterday's month (UTC, as History groups days)
const MON = (d) => d.toLocaleString('en-US', { month: 'short', timeZone: 'UTC' });
// on the demo's clock: the tab runs on a fixed epoch (examples/demo/boot.js), read from the page below
let NOW = Date.now();
const fill = (k) => k.replace('{mon}', MON(new Date(NOW))).replace('{ymon}', MON(new Date(NOW - 864e5)));
// a landmark reads as the page's headings are read (probe's norm): a word holding a digit (a count, s3-bucket, a CVE id) is
// dropped on both sides, so a name with a digit compares as the heading does
const nw = (w) => (w.startsWith('h2:') ? 'h2:' + w.slice(3).split(' ').filter((t) => t && !/\d/.test(t)).join(' ') : w);
const same = (key, want) => { const w = nw(want); return w.endsWith('…') ? key.startsWith(w.slice(0, -1)) : key === w; };
const ids = map.routes.map((r) => r.id);
ok(new Set(ids).size === ids.length, 'route ids are unique');

const probe = (W) => {
  const vis = (e) => { const r = e.getBoundingClientRect(); const s = getComputedStyle(e); return r.width > 0 && r.height > 0 && s.visibility !== 'hidden' && s.display !== 'none'; };
  // a folded heading (inside a closed <details>, whose content keeps a hidden box in Chrome) sits where the reader finds it:
  // at the summary of its outermost closed fold, never at the top its hidden box happens to have
  const shown = (h) => { let at = h; for (let d = h.closest('details:not([open])'); d; d = d.parentElement?.closest('details:not([open])')) at = d.querySelector(':scope > summary') || d; return at; };
  const txt = (e) => (e.textContent || '').replace(/\s+/g, ' ').trim();
  const norm = (s) => s.split(' ').filter((t) => t && !/\d/.test(t)).join(' ');
  const m = document.querySelector('main');
  const hs = [...m.querySelectorAll('h1, h2')].filter(vis).filter((h) => !h.closest('dialog, [role=dialog]'))
    // a visually hidden heading sits at its positioned ancestor's top (styles/shell.css .visually-hidden): its section is where it is
    .map((h) => { const r = shown(h.classList.contains('visually-hidden') ? h.parentElement : h).getBoundingClientRect(); return { key: h.tagName === 'H1' ? 'h1' : `h2:${norm(txt(h))}`, top: r.top + scrollY, left: r.left }; });
  const btn = [...m.querySelectorAll('button, [role=button], a.btn, a.card[href]')].filter(vis).map((e) => (e.getAttribute('aria-label') || txt(e)));
  return { hs, btn, H: innerHeight, W };
};

const b = await chromium.launch();
const ctx = async () => { const c = await b.newContext({ viewport: map.viewport }); await memServe(c); return c; };
{ const c = await ctx(); const p = await c.newPage(); await p.goto(BASE + '#/'); await ENV.booted(p); await p.waitForTimeout(1000);
  NOW = await p.evaluate(() => Date.now());
  const side = await p.$$eval('.side a[data-route]', (a) => a.map((x) => (x.querySelector('.nl')?.textContent || '').trim()));
  ok(side.join('|') === map.sidebar.join('|'), `sidebar ${side.join(', ')}`); await c.close(); }

// the dated waivers (waivers.yaml) of parts the dashboard cannot draw yet; an expired row fails
const WV = yaml.load(fs.readFileSync(new URL('./waivers.yaml', import.meta.url).pathname, 'utf8')).waivers;
const today = new Date().toISOString().slice(0, 10);
for (const w of WV) ok(String(w.expires instanceof Date ? w.expires.toISOString().slice(0, 10) : w.expires) >= today, `waiver ${w.route} (${w.owner}) has not expired`);
const waived = (id) => WV.find((w) => w.route === id) || {};
const lmId = (x) => (typeof x === 'string' ? x : x.id);
for (const r0 of map.routes) {
  if (only && !only.includes(r0.id)) continue;
  const w = waived(r0.id); const wl = new Map((w.landmarks ?? []).map((x) => [lmId(x), x]));
  const LM = r0.landmarks.flatMap((l) => { const x = wl.get(l.id); if (!x) return [l]; if (typeof x === 'string' || !(x.heading || x.anyFold)) return []; return [{ ...l, heading: x.heading || l.heading, anyFold: !!x.anyFold }]; })
    .map((l) => ({ ...l, heading: fill(l.heading) }));
  const r = { ...r0, relations: (r0.relations ?? []).filter((x) => !(w.relations ?? []).includes(x)), actions: (r0.actions ?? []).filter((x) => !(w.actions ?? []).includes(x)) };
  const c = await ctx(); const p = await c.newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  await p.goto(BASE + r.dashboard); await ENV.booted(p);
  // a page draws its sections as their reads end: wait (up to 20 s) until main shows as many headings as the map requires
  const need = LM.filter((l) => !l.optional).length;
  // a section a page reads when it comes into view (a service's Versions at its foot) is read as a person reaching it reads
  // it: the page is scrolled to its end and back before its headings are counted
  await p.evaluate(async () => { for (let y = 0; y < document.documentElement.scrollHeight; y += innerHeight / 2) { scrollTo(0, y); await new Promise((r) => setTimeout(r, 60)); } scrollTo(0, 0); });
  await p.waitForFunction((n) => [...document.querySelectorAll('main h1, main h2')].filter((h) => h.getBoundingClientRect().width > 0 && !h.closest('dialog, [role=dialog]')).length >= n, need, { timeout: 20000 }).catch(() => {});
  // a section still reading says so (aria-busy, its heading's count still '…' or its blocks still read): its heading is read
  // once it has drawn, so a slow runner never reads the heading of a read in flight (Your platform before its blocks)
  await p.waitForFunction(() => !document.querySelector('main [aria-busy="true"]'), null, { timeout: 20000 }).catch(() => {});
  await p.waitForTimeout(1000);
  const s = await p.evaluate(probe, map.viewport.width);
  // an action a menu holds (More actions, Export) counts as the menu's item: the menu is opened, read and closed
  for (const m of await p.locator('main button:is([aria-label="More actions"], [aria-label="More"], :text-is("More actions"), :text-is("More"), :text-is("Export"))').filter({ visible: true }).all()) {
    if (!(await m.click({ timeout: 3000 }).then(() => true, () => false))) continue;
    await p.waitForTimeout(250);
    s.btn.push(...(await p.$$eval('.ovm-l a, .ovm-l button, [role=menu] [role=menuitem], [role=menu] button', (A) => A.filter((e) => e.checkVisibility()).map((e) => (e.getAttribute('aria-label') || e.textContent || '').replace(/\s+/g, ' ').trim()))));
    await p.keyboard.press('Escape'); await p.waitForTimeout(150);
  }
  const keys = [...new Set(s.hs.map((h) => h.key))];
  const present = LM.filter((l) => !l.optional || keys.some((k) => same(k, l.heading)));
  const inOrder = keys.length === present.length && keys.every((k, i) => same(k, present[i].heading));
  ok(inOrder, `${r.id}: headings in order are exactly the landmarks${inOrder ? '' : ` (page: ${keys.join(' | ')}; map: ${present.map((l) => l.heading).join(' | ')})`}`);
  const at = (id) => { const l = LM.find((x) => x.id === id); return l && s.hs.find((h) => same(h.key, l.heading)); };
  for (const l of present) {
    const hits = s.hs.filter((h) => same(h.key, l.heading));
    ok(hits.length === (l.count ?? 1), `${r.id} ${l.id}: count ${hits.length}`);
    if (hits.length && !l.anyFold && l.aboveFold != null) ok((hits[0].top < s.H) === l.aboveFold, `${r.id} ${l.id}: aboveFold ${l.aboveFold} (top ${Math.round(hits[0].top)})`);
  }
  for (const rel of r.relations) {
    const [a, , z] = rel.split(' '); const A = at(a), Z = at(z);
    ok(!!A && !!Z && Math.abs(A.top - Z.top) < 30 && Z.left - A.left > 150, `${r.id}: ${rel}`);
  }
  for (const a of r.actions) {
    // a menu item disabled for this person reads its reason after it ('Change owner · only team platform …'): the action is there
    const hit = a.endsWith('…') ? s.btn.some((t) => t.startsWith(a.slice(0, -1))) : s.btn.some((t) => t === a || t.startsWith(`${a} · `));
    ok(hit, `${r.id}: action "${a}"`);
  }
  ok(!errs.length, `${r.id}: no page errors ${errs.slice(0, 1).join('')}`);
  await c.close();
}
await b.close();
const nF = out.filter((x) => x.startsWith('FAIL'));
console.log((only ? out : nF.length ? nF : []).join('\n'));
console.log(nF.length ? `LANDMARKS FAILS ${nF.length}` : `landmarks: ALL PASS (${out.length} checks)`);
process.exit(nF.length ? 1 : 0);
