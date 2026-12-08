import * as ENV from './env.mjs';
import { realGate } from './real.mjs'; await realGate('schema-mirror'); // on the real build: the same behaviours read from the real page (schema-mirror.real.mjs)
import { arrivesGate } from './arrives.mjs'; await arrivesGate('schema-mirror'); // on the real build: the arrives-with expectations of jobs.yaml (M10)
// schema-mirror + cross-item-leakage: what a create step or detail page shows for an item must come from THAT item's own schema.
// The truth is read from the page's own data (STARTER_SCHEMA, PROD_SCHEMA/PROD_XRD, CF_RUNNING, OFFERINGS, CF_GOALS), never hard-coded.
//   schema-mirror        every rendered choice row is a field of the item, every "Teams pick from" value is one of its enum values,
//                        sizes are shown only when the item has a sizing field, and a size's instance class is one of its own values
//   cross-item-leakage   no token that belongs only to OTHER items (their field names, enum values like db.t4g.small) appears in this
//                        item's create steps 2 and 4, its offering page, or (for enum-like tokens) the other create goals
// Usage: node schema-mirror.mjs   [ITEMS="starter|oidc-auth xrd|s3-bucket"] [BASE=...] [P=4]
const NM = ENV.NM;
const fs = await import('fs'); const DET = fs.readFileSync(ENV.DET, 'utf8');
const { chromium } = await import(NM + 'playwright/index.mjs'); const { memServe } = await import('./serve-mem.mjs');
const BASE = process.env.BASE || ENV.PAGE + '?live=0';
const isReset = (e) => /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message);
const b = await chromium.launch(); const bad = []; const seen = new Set();
const flag = (item, where, cat, msg) => { const k = [item, cat, msg].join('|'); if (seen.has(k)) return; seen.add(k); bad.push({ item, where, cat, msg }); };
const page = async () => { const c = await b.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' }); await memServe(c); await c.addInitScript(DET); const p = await c.newPage(); p.setDefaultTimeout(4000); p.perr = []; p.on('pageerror', (e) => p.perr.push(e.message.slice(0, 100))); return p; };
const go = async (p, r) => { for (let i = 0; i < 4; i++) { try { await p.goto(`${BASE}&n=${Math.random()}${r}`, { timeout: 20000 }); await p.evaluate(() => window.__settle(150, 2000)); return true; } catch (e) { if (!isReset(e)) throw e; await p.waitForTimeout(400); } } return false; };
const hash = async (p, h) => { await p.evaluate((h) => { location.hash = h; }, h); await p.evaluate(() => window.__settle(150, 2000)); };
const formText = (p) => p.evaluate(() => (document.querySelector('#app .cf-form') || document.querySelector('#app'))?.innerText || '');
const humanize = (k) => String(k).replace(/([a-z0-9])([A-Z])/g, '$1 $2').replace(/[-_.]+/g, ' ').trim().toLowerCase();
// the items and their own schemas, straight from the page data
const p0 = await page(); await go(p0, '#/build/new?goal=offer&step=1');
const DATA = await p0.evaluate(() => { const norm = (L) => (L || []).map((x) => { const f = pNorm(x); return { n: f.n, values: (f.values || []).map(String), def: f.def == null ? '' : String(f.def), path: f.path || '', type: f.type, desc: String(f.desc || '').replace(/<[^>]+>/g, '').trim() }; });
  const items = []; for (const t of ['found', 'starter']) for (const it of cfItems('offer', t)) { let own = null;
    if (it.src === 'starter') own = STARTER_SCHEMA[it.id] ? norm(STARTER_SCHEMA[it.id]) : null;
    else if (it.src === 'xrd') own = norm(PROD_SCHEMA[PROD_XRD.find((x) => x.id === it.id)?.schema]);
    else if (it.src === 'run') own = (CF_RUNNING.find((w) => w.id === it.id)?.vals || []).map(([k, v]) => ({ n: wrapName(k), values: [], def: String(v), path: k, type: '' }));
    items.push({ key: `${it.src}|${it.id}`, src: it.src, id: it.id, tab: t, own }); }
  const sizeMap = typeof PG_SIZE !== 'undefined' ? PG_SIZE : {}; return { sizeMap, items, offerings: (typeof OFFERINGS !== 'undefined' ? OFFERINGS : []).map((o) => o.n), goals: CF_GOALS.map((g) => g[0]) }; });
await p0.context().close();
const ONLY = process.env.ITEMS ? process.env.ITEMS.split(' ') : null; const items = DATA.items.filter((x) => !ONLY || ONLY.includes(x.key));
const SIZING = /^(size|class|instanceClass|nodeType|skuName|storageGiB|storage|cpu|memory|resources)$/;
const distinctive = (t) => t.length >= 3 && !/^\d+(\.\d+)?(Gi|Mi|Ti|GiB|MiB|m|h|d|s|ms)?$/.test(t) && (/[0-9]/.test(t) && /[a-z]/i.test(t) || /\.[a-z]/i.test(t) || /[a-z][A-Z]/.test(t)) && !/^https?:|[<>]/.test(t);
const derived = (it) => (it.own || []).filter((f) => f.n === 'size').flatMap((f) => f.values.flatMap((v) => Object.values(DATA.sizeMap[v] || {}).map(String)));
const tokensOf = (it) => { const T = new Set(derived(it).filter((t) => distinctive(t))); for (const f of it.own || []) { const h = humanize(f.n); if (h.includes(' ')) T.add(h); for (const v of [...f.values, f.def]) for (const w of String(v).split(/[\s,]+/)) if (distinctive(w)) T.add(w); } return T; };
// walk each item: pick it on step 1, then read steps 2 and 4 (and its offering page)
const views = new Map(); let ii = 0;
await Promise.all(Array.from({ length: +process.env.P || 6 }, async () => { while (ii < items.length) { const it = items[ii++]; const p = await page(); const V = {};
    try { await go(p, '#/build/new?goal=offer&step=1'); await p.click(`#app [data-cftab="${it.tab}"]`).catch(() => {}); await p.evaluate(() => window.__settle(100, 1200));
      await p.click(`#app [data-cfpick="${it.src}|${it.id}"]`); await p.evaluate(() => window.__settle(150, 2000));
      await hash(p, '#/build/new?goal=offer&step=2'); V.step2 = await formText(p);
      await hash(p, '#/build/new?goal=offer&step=4'); { const d = p.locator('#app .cf-checks-d > summary').first(); if (await d.count()) { await d.click().catch(() => {}); await p.waitForTimeout(150); } } V.step4 = await formText(p);
      if (DATA.offerings.includes(it.id)) { await go(p, `#/offerings/${it.id}`); V.offering = await p.evaluate(() => { const a = document.querySelector('#app')?.cloneNode(true); a?.querySelectorAll('.aud-mini').forEach((x) => x.remove()); /* the Audit log section is history (people, digests), not the item's schema */ document.body.append(a); const t = a?.innerText || ''; a?.remove(); return t; }); }
    } catch (e) { flag(it.key, 'walk', 'schema-mirror', `could not walk the item: ${e.message.split('\n')[0].slice(0, 90)}`); }
    if (p.perr.length) flag(it.key, 'walk', 'pageerror', [...new Set(p.perr)].join(' | '));
    views.set(it.key, V); await p.context().close(); } }));
// schema-mirror
for (const it of items) { const V = views.get(it.key); if (!V?.step2) continue; const own = it.own;
  if (!own) { if (/Teams pick from|Teams write it|Sizes teams pick from/.test(V.step2)) flag(it.key, 'step 2', 'schema-mirror', `shows choices but the item has no schema of its own in the page data (STARTER_SCHEMA has no "${it.id}"): they come from a generic template`); continue; }
  const names = new Set(own.flatMap((f) => [humanize(f.n), String(f.n).toLowerCase(), humanize(f.path || ''), (f.desc || '').toLowerCase().replace(/[.]$/, '')]));
  const L = V.step2.split('\n').map((s) => s.trim()).filter(Boolean);
  L.forEach((l, i) => { if (/^(Teams pick from|Teams write it|From .+ to .+|Fixed for everyone)/.test(l) && i > 0) { const title = L[i - 1]; if (!names.has(title.toLowerCase())) flag(it.key, 'step 2', 'schema-mirror', `choice "${title}" is not a field of ${it.id} (its fields: ${own.map((f) => f.n).join(', ') || 'none'})`);
      const m = l.match(/^Teams pick from (.*?)(?: · default .*)?$/); if (m) { const vals = new Set(own.flatMap((f) => f.values)); for (const v of m[1].split(/, /)) if (v && !vals.has(v)) flag(it.key, 'step 2', 'schema-mirror', `"${title}" offers "${v}", which is not one of ${it.id}'s own enum values`); } } });
  const sizing = own.find((f) => SIZING.test(f.n)); const shows = /Sizes teams pick from/.test(V.step2);
  if (shows && !sizing) flag(it.key, 'step 2', 'schema-mirror', `shows sizes but ${it.id} has no sizing field (size, class, instanceClass, storage, cpu, memory…)`);
  if (shows) { const vals = new Set([...own.flatMap((f) => [...f.values, f.def]), ...derived(it)]); for (const cls of V.step2.match(/\b[a-z]+\d*\.[a-z0-9]+\.[a-z0-9]+\b/g) || []) if (!vals.has(cls)) flag(it.key, 'step 2', 'schema-mirror', `a size means "${cls}", which is not a value of any ${it.id} field`); } }
// cross-item-leakage
const T = new Map(items.map((it) => [it.key, tokensOf(it)])); const count = new Map(); for (const s of T.values()) for (const t of s) count.set(t, (count.get(t) || 0) + 1);
const common = (t) => (count.get(t) || 0) > items.length / 2;
const has = (text, t) => t.includes(' ') ? text.split('\n').some((l) => l.trim().toLowerCase() === t) : new RegExp(`(^|[^\\w.-])${t.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}($|[^\\w-])`, t.includes(' ') ? 'i' : '').test(text);
for (const it of items) { const V = views.get(it.key); if (!V) continue; const mine = T.get(it.key); const others = new Map();
  for (const [k, s] of T) if (k !== it.key) for (const t of s) if (!mine.has(t) && !common(t) && !others.has(t)) others.set(t, k);
  for (const [where, text] of Object.entries(V)) if (text) for (const [t, k] of others) if (has(text, t)) flag(it.key, where, 'cross-item-leakage', `"${t}" belongs to ${k.split('|')[1]}, not ${it.id}`); }
// other create goals: no offer item's enum-like tokens (db.t4g.small, 15m…) on their steps
{ const enumT = new Map(); for (const [k, s] of T) for (const t of s) if (!t.includes(' ') && !common(t)) enumT.set(t, k);
  const p = await page(); for (const g of DATA.goals.filter((g) => g !== 'offer')) for (const s of [1, 2, 3, 4]) { await go(p, `#/build/new?goal=${g}&step=${s}`); const text = await formText(p); for (const [t, k] of enumT) if (has(text, t)) flag(`goal ${g}`, `step ${s}`, 'cross-item-leakage', `"${t}" (from ${k.split('|')[1]}) appears in the ${g} flow`); }
  await p.context().close(); }
await b.close();
const by = {}; for (const x of bad) by[x.cat] = (by[x.cat] || 0) + 1;
for (const x of bad) console.log(`${x.item} [${x.where}] ${x.cat}: ${x.msg}`);
console.log(`schema-mirror: ${bad.length ? 'FAILS ' + bad.length + ' ' + JSON.stringify(by) : 'ALL PASS'} (${items.length} items, ${DATA.goals.length - 1} other goals)`); process.exit(bad.length ? 1 : 0);
