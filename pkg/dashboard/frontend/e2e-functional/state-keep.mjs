import * as ENV from './env.mjs';
// Changing a filter, grouping, scope, tab, toggle or mode keeps the reader's place: scroll (±40px), focus, open folds and
// the other filters, and the URL reflects the change. Overview, Delivery, Offerings, Metrics, Data sources and Build.
const { memServe } = await import('./serve-mem.mjs'); /* the page from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = ENV.PAGE + '?live=0';
const C = [ // route, label, control, URL must match, URL must keep, prep (open fold), fold that must stay open
  ['#/?only=1', 'Overview Group by Team', '#seg-group [data-v="team"]', /group=team/, /only=1/, null, null],
  ['#/?group=team', 'Overview lens Expected', '#seg-lens [data-v="expected"]', /(show|layer)=expected/, /group=team/, null, null],
  ['#/?group=env&show=observed', 'Overview Problems lens', '[data-lens-pick="problems"]', /lens=problems/, /group=env/, null, null],
  ['#/?group=team&only=1&scope=fleet', 'Overview Group by Environment', '#seg-group [data-v="env"]', /group=env/, /only=1/, null, null],
  ['#/?group=team&scope=fleet', 'Overview teams page 2', '#map-list .pager button[aria-label="Next page"]', /olp=2/, /group=team/, null, null],
  ['#/?group=domain&lens=problems&scope=fleet', 'Overview Group by Environment keeps the chip', '#seg-group [data-v="env"]', /group=env/, /lens=problems/, '#ov-ext > summary', '#ov-ext'],
  ['#/?group=team', 'Overview List search', { fill: '#ov-list input[data-f="q"]', text: 'pay' }, /q=pay/, /group=team/, '#ov-list > summary', '#ov-list'],
  ['#/build/path/sources', 'Data sources lens Touched by Pacto', { link: '#app .tabs a', text: 'Touched' }, /lens=touched/, /sources/, null, null],
  ['#/delivery?ladder=web', 'Delivery tab History', { link: '#app .tabs a', text: 'History' }, /delivery\/history/, /delivery/, null, null],
  ['#/offerings', 'Offerings tab Start a new service', { link: '#app .tabs a', text: 'Start a new service' }, /tab=start/, /offerings/, null, null],
  ['#/metrics?window=7', 'Metrics window 90 days', { link: 'a.segb', text: 'Last 90 days' }, /window=90/, /metrics/, null, null],
  ['#/build/advanced', 'Build Advanced Find a block', { fill: '#app input[data-mlq]', text: 'prod' }, /lq=prod/, /build\/advanced/, null, null],
];
const b = await chromium.launch(); const out = []; const errs = [];
await Promise.all([[1440, 900], [390, 844]].map(async ([w, h]) => { /* both widths in parallel */
  const ctx = await b.newContext({ viewport: { width: w, height: h } }); await memServe(ctx); const p = await ctx.newPage(); p.setDefaultTimeout(4000); p.on('pageerror', (e) => errs.push(e.message));
  for (const [r, label, ctl, want, keep, prep, fold] of C) { try {
    await p.goto(BASE + '&n=' + Math.random() + r); await p.evaluate(() => { localStorage.setItem('pacto-hint-scope', '1'); localStorage.setItem('pacto-scope', 'team'); }); await p.reload(); await ENV.booted(p); await p.waitForTimeout(900);
    // the sections draw after their reads: the fold is opened and the place taken once nothing reads and the page stops
    // growing, or a section landing later moves the place or redraws the fold
    await p.waitForFunction(() => !document.querySelector('main [aria-busy="true"]') && ![...document.querySelectorAll('main [role=status]')].some((e) => /^Reading /.test(e.textContent.trim())), null, { timeout: 10000 }).catch(() => {}); await p.waitForTimeout(300);
    for (let i = 0, h = -1, same = 0; i < 40 && same < 4; i++) { const h1 = await p.evaluate(() => document.documentElement.scrollHeight); same = h1 === h ? same + 1 : 0; h = h1; await p.waitForTimeout(250); } // the page stops growing
    if (prep) { const s = p.locator(prep).first(); if (await s.count()) { await s.scrollIntoViewIfNeeded(); await s.click(); await p.waitForTimeout(200); } }
    let el; if (typeof ctl === 'string') el = p.locator(ctl).first(); else if (ctl.fill) el = p.locator(ctl.fill).first(); else el = p.locator(ctl.link).filter({ hasText: ctl.text }).first();
    if (w < 700 && /#scope/.test(typeof ctl === 'string' ? ctl : '')) el = p.locator('.dd-for-scope-sel .dd-btn');
    await el.waitFor({ state: 'attached', timeout: 10000 }).catch(() => {}); // a slow runner draws the map's controls after its read
    if (!(await el.count())) { out.push(`FAIL ${w} ${label}: control not found`); continue; }
    if (ctl === '#show-inf') await p.locator('label.chk:has(#show-inf)').scrollIntoViewIfNeeded(); else await el.scrollIntoViewIfNeeded(); await p.evaluate(() => scrollBy(0, Math.min(260, Math.max(0, document.documentElement.scrollHeight - innerHeight - scrollY)) > 0 ? 0 : 0));
    const box = ctl === '#show-inf' ? await p.locator('label.chk:has(#show-inf)').boundingBox() : await el.boundingBox(); await p.evaluate((y) => scrollBy(0, y - innerHeight / 2), box.y); await p.waitForTimeout(150);
    const y0 = await p.evaluate(() => scrollY); const t0 = (await el.boundingBox())?.y; const u0 = await p.evaluate(() => location.hash);
    const tag = await el.evaluate((x) => x.tagName + '|' + (x.id || x.getAttribute('data-v') || x.getAttribute('data-vc') || x.getAttribute('data-f') || x.textContent.trim().slice(0, 30)));
    if (typeof ctl === 'object' && ctl.fill) { await el.focus(); await el.fill(ctl.text); await el.press('Enter'); }
    else if (w < 700 && /#scope/.test(typeof ctl === 'string' ? ctl : '')) { await el.focus(); await p.keyboard.press('Enter'); await p.waitForTimeout(100); await p.keyboard.press('End'); await p.keyboard.press('Enter'); }
    else { await el.focus(); await p.keyboard.press(tag.startsWith('INPUT') ? 'Space' : 'Enter'); }
    await p.waitForTimeout(700);
    // a slow runner redraws the grouping after its read: the place is measured once nothing reads
    await p.waitForFunction(() => !document.querySelector('main [aria-busy="true"]') && ![...document.querySelectorAll('main [role=status]')].some((e) => /^Reading /.test(e.textContent.trim())), null, { timeout: 10000 }).catch(() => {}); await p.waitForTimeout(200);
    const s = await p.evaluate(() => ({ y: scrollY, u: location.hash, a: document.activeElement ? document.activeElement.tagName + '|' + (document.activeElement.id || document.activeElement.getAttribute('data-v') || document.activeElement.getAttribute('data-vc') || document.activeElement.getAttribute('data-f') || document.activeElement.textContent.trim().slice(0, 30)) : '' }));
    const fails = [];
    const t1 = (await el.count()) && (await el.isVisible()) ? (await el.boundingBox())?.y : null; // the page may grow above (a new chip): the control staying under the eyes counts as kept
    if (Math.abs(s.y - y0) > 40 && !(t1 != null && Math.abs(t1 - t0) <= 40)) fails.push(`scroll ${y0}→${s.y}`);
    const scopeMobile = w < 700 && /#scope/.test(typeof ctl === 'string' ? ctl : '');
    if (!scopeMobile && s.a !== tag && !(ctl === '.show-clear' && /^(BUTTON\|(Your team|Everything|Showing)|SPAN\|dd\d+-cb)/.test(s.a))) fails.push(`focus ${tag} → ${s.a}`);
    if (!want.test(s.u)) fails.push(`URL ${s.u} lacks ${want}`);
    if (!keep.test(s.u)) fails.push(`URL ${s.u} lost ${keep}`);
    if (fold && !(await p.locator(fold).first().evaluate((d) => d.open))) fails.push(`fold ${fold} closed`);
    out.push(`${fails.length ? 'FAIL' : 'ok  '} ${w} ${label}${fails.length ? ': ' + fails.join('; ') : ''}`);
  } catch (e) { out.push(`FAIL ${w} ${label}: ${e.message.split('\n')[0]}`); } }
  await ctx.close();
}));
if (errs.length) out.push('FAIL page errors: ' + [...new Set(errs)].slice(0, 3).join(' | '));
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `STATE FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'state-keep: ALL PASS'); await b.close();
