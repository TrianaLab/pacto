import * as ENV from './env.mjs';
// Several ladders on the Delivery map: the filter highlights exactly one path and dims the rest; chips park on their own ladder's
// connection; the live demo change travels along its ladder's path; token and service show which ladder they follow and why.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const b = await chromium.launch(); const fails = []; const ok = (c, w) => { console.log((c ? 'ok   ' : 'FAIL ') + w); if (!c) fails.push(w); };
const noX = (p) => p.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth && ![...document.querySelectorAll('*')].some((el) => /auto|scroll/.test(getComputedStyle(el).overflowX) && el.scrollWidth > el.clientWidth + 1 && el.checkVisibility()));
const CASES = ENV.REAL // the demo's ladders, as the delivery read names them (examples/demo/source_delivery_org.go)
  ? { '': { lad: 'test>prod-us', path: ['test', 'prod-us'] }, large: { lad: 'build>integration>batch-soak>prod', path: ['build', 'integration', 'batch-soak', 'prod'] } }
  : { '': { lad: 'regulated', path: ['dev', 'staging', 'audit', 'production'] }, large: { lad: 'batch', path: ['build', 'integration', 'batch-soak', 'prod'] } };
const TOK = ENV.REAL ? 'checkout@1.9.0' : 'payments@3.4.1'; // the change waiting at a gate
const SVC = ENV.REAL ? 'checkout' : 'invoices';
// a ladder's name: one word on the approved HTML, the stations it joins on the real read
const FOLLOWS = ENV.REAL ? /Follows the .+? ladder \(rule: / : /Follows the \S+ ladder \(rule: /;
const rx = (x) => x.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
for (const org of ['', 'large']) for (const [w, h] of [[1440, 900], [390, 844]]) {
  const BASE = `${ENV.PAGE}?live=0${org ? '&org=' + org : ''}`; const C = CASES[org];
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message)); const tag = `${org || 'default'} ${w}`;
  await p.goto(BASE + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(900);
  ok(await p.locator('#lm-host .lm-n[data-env]').count() === await p.evaluate(() => new Set([...document.querySelectorAll('#lm-host .lm-n[data-env]')].map((x) => x.dataset.env)).size), `${tag} shared environments drawn once`);
  ok(await p.locator('#lm-host .lm-port').count() === await p.evaluate(() => new Set(orgLadder().ladders.flatMap((l) => l.path.slice(1).map((v, i) => `${l.path[i]}>${v}`))).size), `${tag} one gate marker per connection`);
  ok(await noX(p), `${tag} no horizontal scroll`);
  await p.locator(`#lm-host .mt-lb[data-mhl="${C.lad}"]`).click(); await p.waitForTimeout(700);
  ok(new RegExp('focus=' + rx(encodeURIComponent('ladder:' + C.lad))).test(await p.evaluate(() => location.hash)), `${tag} the ${C.lad} legend entry zooms to that ladder`);
  const on = await p.evaluate(() => [...document.querySelectorAll('#lm-host .mt-st[data-env]:not(.off)')].map((x) => x.dataset.env));
  ok(on.sort().join() === [...C.path].sort().join(), `${tag} ladder ${C.lad}: only its environments lit (${on.join(',')})`);
  const steps = await p.$$eval('#lm-host .mt-card .mt-steps li .t1', (x) => x.map((e) => e.firstChild.textContent.trim()));
  ok(steps.join() === C.path.join(), `${tag} the card lists its steps in order (${steps.join(',')})`);
  await p.goto(BASE + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700);
  // chips wait at the gate of their own ladder's connection
  const parks = await p.evaluate(() => { const X = lmModel(); return [...document.querySelectorAll('#lm-host .lm-park [data-tok]')].map((el) => { const env = el.closest('[data-env]').dataset.env; const t = X.toks.find((x) => x.id === el.dataset.tok && X.L.rungs[x.k]?.id === env); /* one version can wait at two gates: the chip in this environment */ const lad = X.L.ladders.find((l) => l.id === t.lad); return [t.id, `${el.dataset.from}>${env}`, !!lad && lad.path.some((v, i) => i && lad.path[i - 1] === el.dataset.from && v === env)]; }); });
  ok(parks.length > 0 && parks.every((x) => x[2]), `${tag} chips wait at their ladder's gates: ${parks.map((x) => x[0] + '@' + x[1]).join(' ')}`);
  // the token panel and the service page say which ladder and why
  await p.goto(BASE + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); if (w < 700) { const env = await p.evaluate((tok) => document.querySelector(`#lm-host [data-tok="${tok}"]`).closest('[data-env]').dataset.env, TOK); await p.goto(BASE + '#/delivery?focus=env:' + env); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); }
  await p.click(w < 700 ? `#lm-host .mt-card [data-tok="${TOK}"]` : `#lm-host [data-tok="${TOK}"]`); await p.waitForTimeout(300); const d = await p.textContent('#dlg-root');
  ok(FOLLOWS.test(d), `${tag} chip panel: ${d.match(/Follows the .+? ladder \([^)]*\)/)?.[0]}`); await p.keyboard.press('Escape');
  // REAL=1: the service page arrives with the entity pages port (M5), which draws Delivery's LadLine there (jobs.yaml arrives)
  if (ENV.REAL) ENV.arrives('Service pages, with the entity pages port (M5)', `${tag} service page says which ladder it follows`); else { await p.goto(BASE + '#/services/' + SVC); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(600); ok(FOLLOWS.test((await p.locator('.lad-line').first().textContent({ timeout: 8000 }).catch(() => '')) || ''), `${tag} service page says which ladder it follows`); }
  // the live demo change follows its ladder's path, one step at a time
  await p.goto(BASE.replace('live=0', 'live=1') + '#/delivery'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700);
  // the real build has no simulation: a change moves when a person decides it. The check approves a change waiting for this
  // person (the demo signs in as alice, of team payments) and follows that change, by its operation, through 24 live ticks
  // (__liveTick lands a new snapshot each time): every place the map draws it must be on its own ladder, and it must pass
  // at least 3 steps there (waiting at the gate, moving through it, verifying inside the environment). The demo's ladders
  // join two environments, so a step here is a position on the ladder, not a third environment; one of them must be past the
  // gate, inside the environment (@n), so a change that only changes state at its gate never passes.
  const seen = ENV.REAL ? await p.evaluate(async () => {
    const where = (X, key) => { const t = X?.toks.find((x) => x.key === key); const env = t && X.L.rungs[t.k]?.id;
      return t && [...document.querySelectorAll(`#lm-host [data-tok="${CSS.escape(t.id)}"]`)].some((el) => el.closest('[data-env]')?.dataset.env === env) ? { env, step: `${t.st}@${t.at}` } : null; };
    const X0 = window.lmModel(); const t0 = X0?.toks.find((t) => t.you && t.st === 'waiting' && t.lad);
    if (!t0) return { path: [], seen: [], steps: ['no change waits for this person'] };
    const lad = X0.L.ladders.find((l) => l.id === t0.lad); const envs = new Set(); const steps = new Set();
    const note = (w) => { if (w) { envs.add(w.env); steps.add(w.step); } };
    note(where(X0, t0.key));
    const r = await fetch(`/api/delivery/operations/${encodeURIComponent(t0.ns)}/${encodeURIComponent(t0.name)}/decision`, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ decision: 'approve' }) });
    if (!r.ok) return { path: lad?.path || [], seen: [], steps: [`approve refused: ${r.status}`] };
    for (let i = 0; i < 24; i++) { window.__liveTick(true); await new Promise((res) => setTimeout(res, 400)); note(where(window.lmModel(), t0.key)); }
    return { path: lad?.path || [], seen: [...envs], steps: [...steps] }; })
    : await p.evaluate(async () => { LIVE.paused = false; Object.assign(DLV_SIM, { k: 0, phase: 'node', wave: 1 }); lmRefresh(); const sim = () => { const t = lmModel().toks.find((x) => x.sim); return t; }; const lad = orgLadder().ladders.find((l) => l.id === sim().lad); const out = []; for (let i = 0; i < 24; i++) { lmTick(); const t = sim(); const el = document.querySelector(`[data-tok="${t.id}"]`); out.push(el?.closest('[data-env]')?.dataset.env); } return { path: lad.path, seen: [...new Set(out)] }; });
  ok(seen.seen.length > 0 && seen.seen.every((e) => seen.path.includes(e)) && (ENV.REAL ? seen.steps.length >= 3 && seen.steps.some((x) => x.endsWith('@n')) : seen.seen.length >= 3), `${tag} live change stays on its ladder ${seen.path.join('→')}: visited ${seen.seen.join(',')}${ENV.REAL ? ' through ' + seen.steps.join(',') : ''}`);
  ok(!errs.length, `${tag} no page errors ${errs.join('|')}`);
}
console.log(fails.length ? `FAILS ${fails.length}` : 'ALL PASS'); await b.close();
