import * as ENV from './env.mjs';
// Several ladders on the Delivery map: the filter highlights exactly one path and dims the rest; chips park on their own ladder's
// connection; the live demo change travels along its ladder's path; token and service show which ladder they follow and why.
const { memServe } = await import('./serve-mem.mjs'); /* the page from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const b = await chromium.launch(); const fails = []; const ok = (c, w) => { console.log((c ? 'ok   ' : 'FAIL ') + w); if (!c) fails.push(w); };
const noX = (p) => p.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth && ![...document.querySelectorAll('*')].some((el) => /auto|scroll/.test(getComputedStyle(el).overflowX) && el.scrollWidth > el.clientWidth + 1 && el.checkVisibility()));
const CASES = ENV.REAL // the demo's ladders, as the delivery read names them (examples/demo/source_delivery_org.go)
  ? { '': { lad: 'test>prod-us', path: ['test', 'prod-us'] }, large: { lad: 'build>integration>pre-prod>prod-canary>prod', path: ['build', 'integration', 'pre-prod', 'prod-canary', 'prod'] } }
  : { '': { lad: 'regulated', path: ['dev', 'staging', 'audit', 'production'] }, large: { lad: 'batch', path: ['build', 'integration', 'batch-soak', 'prod'] } };
const TOK = ENV.REAL ? 'payments-worker@1.3.0' : 'payments@3.4.1'; // the change waiting at a gate
const SVC = ENV.REAL ? 'payments-worker' : 'invoices';
// the real build's Delivery shows the reader's team by default (Showing); the ladders and search-indexer's live climb are
// the whole organization's, so the real build reads Showing everything
const DLV = ENV.REAL ? '#/delivery?show=all' : '#/delivery';
// a ladder's name: the stations it joins on the read
const FOLLOWS = ENV.REAL ? /Follows the .+? ladder \((rule: |declared |the upstream links)/ : /Follows the \S+ ladder \(rule: /;
const rx = (x) => x.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
for (const org of ['', 'large']) for (const [w, h] of [[1440, 900], [390, 844]]) {
  const BASE = `${ENV.PAGE}?live=0${org ? '&org=' + org : ''}`; const C = CASES[org];
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message)); const tag = `${org || 'default'} ${w}`;
  await p.goto(BASE + DLV); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(900);
  ok(await p.locator('#lm-host .lm-n[data-env]').count() === await p.evaluate(() => new Set([...document.querySelectorAll('#lm-host .lm-n[data-env]')].map((x) => x.dataset.env)).size), `${tag} shared environments drawn once`);
  ok(await p.evaluate(() => new Set([...document.querySelectorAll('#lm-host .lm-port')].map((e) => e.dataset.edge)).size) === await p.evaluate(() => new Set(orgLadder().ladders.flatMap((l) => l.path.slice(1).map((v, i) => `${l.path[i]}>${v}`))).size), `${tag} every connection draws its gates (one marker per ladder on it, one chip per step)`);
  ok(await noX(p), `${tag} no horizontal scroll`);
  await p.locator(`#lm-host .mt-lb[data-mhl="${C.lad}"]`).click(); await p.waitForTimeout(700);
  ok(new RegExp('focus=' + rx(encodeURIComponent('ladder:' + C.lad))).test(await p.evaluate(() => location.hash)), `${tag} the ${C.lad} legend entry zooms to that ladder`);
  const on = await p.evaluate(() => [...document.querySelectorAll('#lm-host .mt-st[data-env]:not(.off)')].map((x) => x.dataset.env));
  ok(on.sort().join() === [...C.path].sort().join(), `${tag} ladder ${C.lad}: only its environments lit (${on.join(',')})`);
  const steps = await p.$$eval('#lm-host .mt-card .mt-steps li .t1', (x) => x.map((e) => e.firstChild.textContent.trim()));
  ok(steps.join() === C.path.join(), `${tag} the card lists its steps in order (${steps.join(',')})`);
  await p.goto(BASE + DLV); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700);
  // chips wait at the gate of their own ladder's connection
  const parks = await p.evaluate(() => { const X = lmModel(); return [...document.querySelectorAll('#lm-host .lm-park [data-tok]')].map((el) => { const env = el.closest('[data-env]').dataset.env; const t = X.toks.find((x) => x.id === el.dataset.tok && X.L.rungs[x.k]?.id === env); /* one version can wait at two gates: the chip in this environment */ const lad = X.L.ladders.find((l) => l.id === t.lad); return [t.id, `${el.dataset.from}>${env}`, !!lad && lad.path.some((v, i) => i && lad.path[i - 1] === el.dataset.from && v === env)]; }); });
  ok(parks.length > 0 && parks.every((x) => x[2]), `${tag} chips wait at their ladder's gates: ${parks.map((x) => x[0] + '@' + x[1]).join(' ')}`);
  // the token panel and the service page say which ladder and why
  await p.goto(BASE + DLV); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); /* a parked chip the map has no room for (a narrow screen, org=large) is reached on its environment's zoom */ const zoom = w < 700 || !(await p.locator(`#lm-host [data-tok="${TOK}"]`).first().isVisible()); if (zoom) { const env = await p.evaluate((tok) => document.querySelector(`#lm-host [data-tok="${tok}"]`).closest('[data-env]').dataset.env, TOK); await p.goto(BASE + '#/delivery?focus=env:' + env); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); }
  await p.click(zoom ? `#lm-host .mt-card [data-tok="${TOK}"]` : `#lm-host [data-tok="${TOK}"]`); await p.waitForTimeout(300); const d = await p.textContent('#dlg-root');
  ok(FOLLOWS.test(d), `${tag} chip panel: ${d.match(/Follows the .+? ladder \([^)]*\)/)?.[0]}`); await p.keyboard.press('Escape');
  { await p.goto(BASE + '#/services/' + SVC); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(600); ok(!!((await p.locator('.svc-lad [data-svc-scene] .mt-lb b').first().textContent({ timeout: 8000 }).catch(() => '')) || '').trim(), `${tag} service page draws the ladder it follows on the shared scene (#706 4.1)`); }
  // the live demo change follows its ladder's path, one step at a time
  await p.goto(BASE.replace('live=0', 'live=1') + DLV); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700);
  // the real build: each live tick lands a new snapshot (__liveTick) and the changes are where the read puts them; the demo's
  // search-indexer climbs test, prod-eu and prod-us on its own (examples/demo/source_delivery_rollout.go)
  const seen = ENV.REAL ? await p.evaluate(async () => { const out = new Map(); for (let i = 0; i < 24; i++) { window.__liveTick(true); await new Promise((r) => setTimeout(r, 400)); const X = window.lmModel(); for (const t of X?.toks || []) { const el = document.querySelector(`[data-tok="${CSS.escape(t.id)}"]`); const e = el?.closest('[data-env]')?.dataset.env; if (e) (out.get(t.id) || out.set(t.id, { lad: t.lad, envs: new Set() }).get(t.id)).envs.add(e); } }
    const X = window.lmModel(); const best = [...out.values()].sort((a, b) => b.envs.size - a.envs.size)[0]; const lad = best && X.L.ladders.find((l) => l.id === best.lad); return { path: lad?.path || [], seen: best ? [...best.envs] : [] }; })
    : await p.evaluate(async () => { LIVE.paused = false; Object.assign(DLV_SIM, { k: 0, phase: 'node', wave: 1 }); lmRefresh(); const sim = () => { const t = lmModel().toks.find((x) => x.sim); return t; }; const lad = orgLadder().ladders.find((l) => l.id === sim().lad); const out = []; for (let i = 0; i < 24; i++) { lmTick(); const t = sim(); const el = document.querySelector(`[data-tok="${t.id}"]`); out.push(el?.closest('[data-env]')?.dataset.env); } return { path: lad.path, seen: [...new Set(out)] }; });
  ok(seen.seen.every((e) => seen.path.includes(e)) && seen.seen.length >= 3, `${tag} live change stays on its ladder ${seen.path.join('→')}: visited ${seen.seen.join(',')}`);
  ok(!errs.length, `${tag} no page errors ${errs.join('|')}`);
}
console.log(fails.length ? `FAILS ${fails.length}` : 'ALL PASS'); await b.close();
