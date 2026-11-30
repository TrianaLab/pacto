import * as ENV from './env.mjs';
// Several ladders on the Delivery map: the filter highlights exactly one path and dims the rest; chips park on their own ladder's
// connection; the live demo change travels along its ladder's path; token and service show which ladder they follow and why.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const b = await chromium.launch(); const fails = []; const ok = (c, w) => { console.log((c ? 'ok   ' : 'FAIL ') + w); if (!c) fails.push(w); };
const noX = (p) => p.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth && ![...document.querySelectorAll('*')].some((el) => /auto|scroll/.test(getComputedStyle(el).overflowX) && el.scrollWidth > el.clientWidth + 1 && el.checkVisibility()));
const CASES = { '': { lad: 'regulated', path: ['dev', 'staging', 'audit', 'production'] }, large: { lad: 'batch', path: ['build', 'integration', 'batch-soak', 'prod'] } };
for (const org of ['', 'large']) for (const [w, h] of [[1440, 900], [390, 844]]) {
  const BASE = `${ENV.PAGE}?live=0${org ? '&org=' + org : ''}`; const C = CASES[org];
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message)); const tag = `${org || 'default'} ${w}`;
  await p.goto(BASE + '#/delivery'); await p.waitForTimeout(900);
  ok(await p.locator('#lm-host .lm-n[data-env]').count() === await p.evaluate(() => new Set([...document.querySelectorAll('#lm-host .lm-n[data-env]')].map((x) => x.dataset.env)).size), `${tag} shared environments drawn once`);
  ok(await p.locator('#lm-host .lm-port').count() === await p.evaluate(() => new Set(orgLadder().ladders.flatMap((l) => l.path.slice(1).map((v, i) => `${l.path[i]}>${v}`))).size), `${tag} one gate marker per connection`);
  ok(await noX(p), `${tag} no horizontal scroll`);
  await p.locator(`#lm-host .mt-lb[data-mhl="${C.lad}"]`).click(); await p.waitForTimeout(700);
  ok(new RegExp(`focus=ladder%3A${C.lad}`).test(await p.evaluate(() => location.hash)), `${tag} the ${C.lad} legend entry zooms to that ladder`);
  const on = await p.evaluate(() => [...document.querySelectorAll('#lm-host .mt-st[data-env]:not(.off)')].map((x) => x.dataset.env));
  ok(on.sort().join() === [...C.path].sort().join(), `${tag} ladder ${C.lad}: only its environments lit (${on.join(',')})`);
  const steps = await p.$$eval('#lm-host .mt-card .mt-steps li .t1', (x) => x.map((e) => e.firstChild.textContent.trim()));
  ok(steps.join() === C.path.join(), `${tag} the card lists its steps in order (${steps.join(',')})`);
  await p.goto(BASE + '#/delivery'); await p.waitForTimeout(700);
  // chips wait at the gate of their own ladder's connection
  const parks = await p.evaluate(() => { const X = lmModel(); return [...document.querySelectorAll('#lm-host .lm-park [data-tok]')].map((el) => { const t = X.toks.find((x) => x.id === el.dataset.tok); const lad = X.L.ladders.find((l) => l.id === t.lad); const env = el.closest('[data-env]').dataset.env; return [t.id, `${el.dataset.from}>${env}`, !!lad && lad.path.some((v, i) => i && lad.path[i - 1] === el.dataset.from && v === env)]; }); });
  ok(parks.length > 0 && parks.every((x) => x[2]), `${tag} chips wait at their ladder's gates: ${parks.map((x) => x[0] + '@' + x[1]).join(' ')}`);
  // the token panel and the service page say which ladder and why
  await p.goto(BASE + '#/delivery'); await p.waitForTimeout(700); if (w < 700) { const env = await p.evaluate(() => document.querySelector('#lm-host [data-tok="payments@3.4.1"]').closest('[data-env]').dataset.env); await p.goto(BASE + '#/delivery?focus=env:' + env); await p.waitForTimeout(700); }
  await p.click(w < 700 ? '#lm-host .mt-card [data-tok="payments@3.4.1"]' : '#lm-host [data-tok="payments@3.4.1"]'); await p.waitForTimeout(300); const d = await p.textContent('#dlg-root');
  ok(/Follows the \S+ ladder \(rule: /.test(d), `${tag} chip panel: ${d.match(/Follows the \S+ ladder \(rule: [^)]*\)/)?.[0]}`); await p.keyboard.press('Escape');
  await p.goto(BASE + '#/services/invoices'); await p.waitForTimeout(600); ok(/Follows the \S+ ladder \(rule: /.test(await p.textContent('.lad-line')), `${tag} service page says which ladder it follows`);
  // the live demo change follows its ladder's path, one step at a time
  await p.goto(BASE.replace('live=0', 'live=1') + '#/delivery'); await p.waitForTimeout(700);
  const seen = await p.evaluate(async () => { LIVE.paused = false; Object.assign(DLV_SIM, { k: 0, phase: 'node', wave: 1 }); lmRefresh(); const sim = () => { const t = lmModel().toks.find((x) => x.sim); return t; }; const lad = orgLadder().ladders.find((l) => l.id === sim().lad); const out = []; for (let i = 0; i < 24; i++) { lmTick(); const t = sim(); const el = document.querySelector(`[data-tok="${t.id}"]`); out.push(el?.closest('[data-env]')?.dataset.env); } return { path: lad.path, seen: [...new Set(out)] }; });
  ok(seen.seen.every((e) => seen.path.includes(e)) && seen.seen.length >= 3, `${tag} live change stays on its ladder ${seen.path.join('→')}: visited ${seen.seen.join(',')}`);
  ok(!errs.length, `${tag} no page errors ${errs.join('|')}`);
}
console.log(fails.length ? `FAILS ${fails.length}` : 'ALL PASS'); await b.close();
