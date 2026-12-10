import * as ENV from './env.mjs';
// Click sweep: every clickable thing on each main page; the hash must never become #undefined, #null or #, and no click may land on "Nothing at this address".
const { memServe } = await import('./serve-mem.mjs'); // the mockup from memory: one read per job, no single-threaded server in the loop
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = ENV.PAGE + '?live=0';
const CAP = +process.argv[2] || 90;
const pages0 = ['#/build/new?from=found&step=1', '#/build/new?from=starter&step=1', '#/build/new?from=scratch&step=1', '#/build/new?from=scratch&kind=offering&step=3', '#/build/new?from=scratch&kind=offering&step=6', '#/build/new?from=found&wrap=postgres-legacy&step=3', '#/build/new?from=found&wrap=postgres-legacy&step=6', '#/build/registry', '#/build/registry?repo=contracts', '#/build', '#/build/new?step=1', '#/build/new?block=kafka-topic&step=2', '#/build/new?block=kafka-topic&step=3', '#/build/new?block=prod-gate&step=4', '#/welcome', '#/me?demo=clear', '#/me', '#/', '#/?group=domain', '#/services/invoices', '#/services/invoices/contract', '#/services/legacy-billing', '#/?group=team', null /* first owner */, '#/delivery', '#/delivery/stages', '#/delivery/decisions/promote-billing', '#/delivery/decisions/raise-payments', '#/stages/invoices/production', '#/offerings', '#/offerings/kafka-topic', '#/offerings/postgresql/create?step=1', '#/offerings?tab=golden-paths', '#/golden-paths/go-http-postgres', '#/externals/stripe', '#/?fold=repos&rf=gap', null /* first repo */, '#/metrics', '#/sources', '#/clusters/us-west', '#/feed', '#/glossary', '#/changes', '#/?group=cluster', '#/build?mode=code', '#/domains/shipping', '#/settings'];
const { real } = await import('./names.mjs'); const pages = ENV.REAL ? pages0.map((r) => r && real(r)) : pages0; // the real build opens the demo's names (names.mjs)
const SEL = 'a[href], button, [role=button], [tabindex]:not([tabindex="-1"]), [data-href], [data-drill], [data-ent], .mq-i, .dcard, .scard, .chipl, .tmt, .cdot, .fn, .sq, summary, .drawer-bg';
const b = await chromium.launch(); const errs = []; const SEEN = new Set();
// pages run in parallel workers (P, default 4), each with its own context; same pages, same clicks, same checks as the serial sweep
const isReset = (e) => /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/.test(e.message);
const mk = async () => { const c = await b.newContext({ viewport: { width: 1440, height: 900 }, permissions: ['clipboard-read', 'clipboard-write'] }); await memServe(c);
  await c.route(ENV.NOT_ORIGIN, (r) => r.abort());
  if (process.env.NAVC) await c.addInitScript((v) => localStorage.setItem('pacto-nav', v), process.env.NAVC);
  await c.addInitScript((await import('fs')).readFileSync(ENV.DET, 'utf8'));
  const p = await c.newPage(); p.on('pageerror', (e) => errs.push(e.message)); p.on('popup', (pp) => pp.close());
  const g0 = p.goto.bind(p); p.goto = async (u, o) => { for (let i = 0; ; i++) { try { return await g0(u, { timeout: 20000, ...o }); } catch (e) { if (i === 3 || !isReset(e)) throw e; await new Promise((r) => setTimeout(r, 400)); } } }; // retry a connection reset only
  return p; };
const bad = []; const skipped = []; let clicks = 0;
const bogus = (h) => h === '#' || /^#\/?(undefined|null)(\?|$)/.test(h);
async function check(p, where, what, before) {
  const h = await p.evaluate(() => location.hash); const nf = await p.evaluate(() => /Nothing at this address/.test(document.querySelector('#app')?.textContent || '') && document.querySelector('#v-app').classList.contains('on'));
  const seen = await p.evaluate(() => window.__badHash || ''); if (seen) { await p.evaluate(() => (window.__badHash = '')); bad.push(`${where} :: ${what} -> passed through ${seen}`); }
  if (bogus(h) || nf) bad.push(`${where} :: ${what} -> ${h}${nf ? ' (Nothing at this address)' : ''}`);
  return h !== before;
}
const work = pages.map((pg, i) => [pg, pg ? null : pages[i - 1]]); let wi = 0;
await Promise.all(Array.from({ length: +process.env.P || 8 }, async () => { const p = await mk(); while (wi < work.length) { let [pg, src0] = work[wi++];
  if (!pg) { const src = src0; await p.goto(BASE + src); await ENV.booted(p); await p.waitForTimeout(700); pg = await p.$eval(`.view.on a[href^="${src.includes('repos') ? '#/repositories/' : '#/owners/'}"]`, (a) => a.getAttribute('href')).catch(() => null); if (!pg) { skipped.push(src); continue; } } /* a list that arrives with another story (repositories: 508-S9) has no row to open */
  const url = BASE + pg; await p.goto(url); await p.evaluate(() => window.__settle(150, 2500));
  await p.evaluate(() => { window.__badHash = ''; addEventListener('hashchange', () => { if (location.hash === '' && location.href.endsWith('#') || /^#\/?(undefined|null)(\?|$)/.test(location.hash)) window.__badHash = location.href.split('#')[1] ?? '#'; }); });
  const n = await p.$$eval(SEL, (els) => els.filter((e) => e.closest('.view.on, #me-queue, #me-bar, .topbar, .side, #ctx') && e.getClientRects().length && !/^(https?:|mailto:|slack:)/.test(e.getAttribute('href') || '')).length);
  const step = Math.max(1, Math.ceil(n / CAP)); let done = 0;
  for (let i = 0; i < n; i += step) {
    const loc = p.locator(SEL).filter({ visible: true });
    const info = await p.evaluate(([S, i]) => { const els = [...document.querySelectorAll(S)].filter((e) => e.closest('.view.on, #me-queue, #me-bar, .topbar, .side, #ctx') && e.getClientRects().length && !/^(https?:|mailto:|slack:)/.test(e.getAttribute('href') || '')); const e = els[i]; if (!e) return null; document.querySelectorAll('[data-sweep]').forEach((x) => x.removeAttribute('data-sweep')); e.setAttribute('data-sweep', '1'); return (e.tagName + '.' + (e.className?.baseVal ?? e.className) + ' ' + (e.textContent || '').trim().slice(0, 40)).replace(/\s+/g, ' '); }, [SEL, i]);
    if (!info || /Theme|theme|Switch to|Live|Fleet size|data-n/.test(info)) continue;
    { const key = await p.evaluate((pg) => { const e = document.querySelector('[data-sweep]'); if (!e) return 'gone|' + Math.random(); const chrome = !!e.closest('.topbar, .side, #ctx'); return (chrome ? 'chrome' : (pg.split('#/')[1] || '').split(/[/?]/)[0]) + '|' + e.tagName + '|' + (e.getAttribute('href') || '') + '|' + [...e.attributes].filter((a) => a.name.startsWith('data-') && a.name !== 'data-sweep').map((a) => a.name + '=' + a.value).join(' ') + '|' + (e.textContent || '').trim().slice(0, 40); }, pg); if (SEEN.has(key)) continue; SEEN.add(key); } // dedupe: chrome once per sweep, content once per area
    const before = await p.evaluate(() => location.hash);
    try { await p.locator('[data-sweep]').click({ timeout: 700, position: undefined }); } catch { continue; }
    clicks++; done++; await p.waitForTimeout(220);
    let moved = await check(p, pg, info, before);
    // a dialog, drawer or palette opened: click its backdrop (outside the panel), as a hurried person would
    if (await p.$('#dlg-root .dlg, #search .spal, .drawer')) { const bg = await p.$('#dlg-root .drawer-bg, #search .drawer-bg, .drawer-bg'); if (bg) { await p.mouse.click(30, 450); clicks++; await p.waitForTimeout(200); moved = (await check(p, pg, info + ' > backdrop', before)) || moved; } await p.keyboard.press('Escape'); await p.waitForTimeout(80); if (await p.$('#dlg-root .dlg, #search .spal')) await p.keyboard.press('Escape'); }
    if (await p.$('.drill')) { await p.keyboard.press('Escape'); await p.keyboard.press('Escape'); }
    if (moved || (await p.evaluate(() => location.hash)) !== before) { await p.goto(url); await p.evaluate(() => window.__settle(120, 2000)); await p.evaluate(() => { window.__badHash = ''; addEventListener('hashchange', () => { if (/^#\/?(undefined|null)(\?|$)/.test(location.hash)) window.__badHash = location.hash; }); }); }
  }
  // map nodes and canvas: a grid of clicks on the fleet map where the page has one
  if (await p.isVisible('#cv')) for (let k = 0; k < 16; k++) { const box = await p.locator('#cv').boundingBox(); const before = await p.evaluate(() => location.hash); await p.mouse.click(box.x + box.width * (0.15 + 0.7 * ((k % 4) / 3)), box.y + box.height * (0.15 + 0.7 * (Math.floor(k / 4) / 3))); clicks++; await p.waitForTimeout(250); if (await check(p, pg, `map click ${k}`, before)) { await p.goto(url); await p.waitForTimeout(900); } }
  console.log(pg, 'clicked', done, 'of', n);
} }));
console.log(`\nclicks: ${clicks}\nBAD (${bad.length}):\n${[...new Set(bad)].join('\n') || 'none'}\npage errors: ${[...new Set(errs)].slice(0, 8).join(' | ') || 'none'}${skipped.length ? `\nno row to open on: ${skipped.join(' ')}` : ''}`);
await b.close(); process.exit(bad.length || errs.length ? 1 : 0); /* a page error is a defect too */
