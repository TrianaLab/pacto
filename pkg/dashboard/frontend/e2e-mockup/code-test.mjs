import * as ENV from './env.mjs';
import { realGate } from './real.mjs';
await realGate('code-test');
// Code in every builder path. Create flow (a Composition found, an offering found, a starter, a running release): Form → Code
// (the declaration), the field editor's YAML → Form, invalid value → refusal code at its line and the way forward blocked;
// highlighting, wrap, focusable scroll, copy. Build › Environments and Settings keep the Form | Code switch.
// Migrated to the goal flow (#/build/new?goal=offer&use=…&step=2); backup in code-test.pre-goalflow.mjs.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const AxeBuilder = (await import(NM + '@axe-core/playwright/dist/index.mjs')).default;
const BASE = `${ENV.PAGE}?live=0`;
const RETRY = /ERR_CONNECTION|ERR_EMPTY_RESPONSE|ERR_ABORTED|ECONNRESET|page.goto: Timeout/;
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m); const errs = [];
const go = async (p, h) => { for (let i = 0; ; i++) { try { await p.goto(BASE + '&n=' + Math.random() + h, { timeout: 20000 }); break; } catch (e) { if (i === 3 || !RETRY.test(e.message)) throw e; await p.waitForTimeout(500); } } await p.waitForTimeout(700); };
const why = (e) => e.message.split('\n')[0] + ' ' + ((e.message.match(/waiting for (locator\([^)]*\))/) || [])[1] || '');
const sel = async (p, s, v) => { await p.evaluate(([s, v]) => { const e = document.querySelector(s); e.value = v; e.dispatchEvent(new Event('change', { bubbles: true })); }, [s, v]); await p.waitForTimeout(450); };

// Create flow: [path, use (null = pick the Composition s3-bucket), the row to fix in the form, valid YAML (field, value), invalid YAML (field, value)]
const CF = [
  ['Composition found', null, 'region', ['retentionDays', 60], ['region', 'mars-1']],
  ['offering found', 'kafka-topic', 'partitions', ['partitions', 12], ['retentionHours', 99999]],
  ['starter', 'cache', 'replicas', ['replicas', 3], ['eviction', 'sometimes']],
  ['running release', 'run:postgres-legacy', 'memory', ['memory', 4], ['memory', 999999]],
];
for (const [w, h] of [[1440, 900], [390, 844]]) for (const [name, use, row, [vk, vv], [ik, iv]] of CF) {
  const c = await b.newContext({ viewport: { width: w, height: h }, permissions: ['clipboard-read', 'clipboard-write'] }); await memServe(c); const p = await c.newPage(); p.setDefaultTimeout(6000); p.on('pageerror', (e) => errs.push(`${name}: ${e.message}`));
  try {
    await go(p, '#/build/new?goal=offer&step=1'); await p.evaluate(() => sessionStorage.clear());
    if (use) await go(p, `#/build/new?goal=offer&use=${use}&step=2`); else { await go(p, '#/build/new?goal=offer&step=1'); await p.click('[data-cfpick="xrd|s3-bucket"]'); await p.waitForTimeout(500); await go(p, '#/build/new?goal=offer&step=2'); }
    ok((await p.locator('#app [data-code]').filter({ visible: true }).count()) >= 1 && (await p.locator('.cf-fed .cf-src').count()) === 1, `${w} ${name}: Code and the YAML field editor are on the step`);
    /* Form → Code: fixing a choice in the form changes the declaration */
    await sel(p, `[data-cfrow="${row}"]`, 'hidden');
    await p.locator('#app [data-code]').filter({ visible: true }).first().click(); await p.waitForTimeout(400);
    const code = await p.locator('#dlg-root pre.codeview').first(); const ctext = await code.textContent();
    { const blk = (ctext.match(new RegExp(`- name: ${row}\\n([\\s\\S]*?)(?=\\n\\s*- name:|\\n  \\w|$)`)) || [])[1] || ''; ok(/expose: false/.test(blk), `${w} ${name}: Form → Code (hiding ${row} writes expose: false)`); }
    ok((await code.locator('.yk').count()) > 0 && (await code.getAttribute('tabindex')) === '0', `${w} ${name}: Code is highlighted and focusable`);
    await p.click('#dlg-root [data-codecopy]'); await p.waitForTimeout(200); { const clip = await p.evaluate(() => navigator.clipboard.readText().catch(() => '')); ok(clip.trim() === ctext.trim(), `${w} ${name}: Copy copies exactly the YAML`); }
    await p.keyboard.press('Escape'); await p.waitForTimeout(200); await sel(p, `[data-cfrow="${row}"]`, 'teams');
    /* the field editor: highlighted, wraps, scrolls in its container */
    await p.click('.cf-fed > summary'); await p.waitForTimeout(200); const ta = p.locator('.cf-src'); const src = await ta.inputValue(); const line = (k) => src.split('\n').find((l) => l.startsWith(k + ':'));
    ok((await p.locator('.cf-ed .cv-hl .yk').count()) > 0, `${w} ${name}: the YAML is highlighted`);
    const sc = await p.evaluate(() => { const e = document.querySelector('.cf-ed'); const s = getComputedStyle(e); return { ox: e.scrollWidth > e.clientWidth + 1, oy: s.overflowY, h: document.documentElement.scrollWidth > innerWidth + 1 }; });
    ok(!sc.ox && !sc.h && sc.oy === 'auto', `${w} ${name}: wraps without horizontal scroll, scrolls vertically in its container (${JSON.stringify(sc)})`);
    /* YAML → Form */
    await ta.fill(src.replace(line(vk), `${vk}: ${vv}`)); await ta.blur(); await p.waitForTimeout(500);
    { const t = await p.textContent('#cf-src-errs'); ok(/Valid/.test(t) && !/Line \d+/.test(t), `${w} ${name}: valid YAML validates live (${t.trim().slice(0, 50)})`); }
    { const y = await p.evaluate((k) => cfYaml(CFd()).match(new RegExp(`- name: ${k}[\\s\\S]*?default: ([^\\n]*)`))?.[1], vk); const shown = await p.evaluate((g) => [...document.querySelectorAll('.cf-row, .cf-szl li')].some((r) => new RegExp(`default ${g}\\b`).test(r.querySelector('.cf-row-l')?.innerText || r.innerText)), vv);
      ok(String(y).trim() === String(vv) && shown, `${w} ${name}: YAML → Form (draft default ${y}; the choices show ${vk} ${vv}: ${shown})`); }
    /* invalid value: refused at its line, the line marked, the way forward blocked with the reason */
    await ta.fill(src.replace(line(ik), `${ik}: ${iv}`)); await p.waitForTimeout(400);
    const et = await p.textContent('#cf-src-errs'); ok(/Line \d+: .*(ParameterOutOfRange)/.test(et), `${w} ${name}: invalid value refused at its line (${et.trim().slice(0, 70)})`);
    ok((await p.locator('.cf-ed .cv-hl .cl.bad').count()) >= 1, `${w} ${name}: the refused line is marked`);
    await p.click('#cf-h'); await p.waitForTimeout(150); { const ac = await p.evaluate(() => !!document.getElementById('schema-ac')?.checkVisibility()); ok(!ac, `${w} ${name}: the completion list closes when you click outside the YAML`); if (ac) { await ta.focus(); await p.keyboard.press('Escape'); await ta.blur(); await p.waitForTimeout(150); } } const h0 = await p.evaluate(() => location.hash); await p.locator('[data-cfnext]').scrollIntoViewIfNeeded(); await p.click('[data-cfnext]'); await p.waitForTimeout(450); const h1 = await p.evaluate(() => location.hash);
    const reason = await p.evaluate(() => [...document.querySelectorAll('.cf-wrap *')].some((e) => e.children.length === 0 && e.checkVisibility() && /ParameterOutOfRange/.test(e.textContent))); const blocked = (h1 === h0 || /step=2/.test(h1)) && reason;
    ok(blocked, `${w} ${name}: moving on is blocked with the reason while the YAML is refused (went ${h0.replace(/.*step=/, 'step ')} → ${h1.replace(/.*step=/, 'step ')}, reason visible: ${reason})`);
    if (w === 1440) { if (h1 !== h0) await go(p, '#/build/new?goal=offer&step=2'); const ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!ax.violations.length, `${w} ${name}: axe ${ax.violations.map((v) => v.id).join(',') || 0}`); }
  } catch (e) { ok(false, `${w} ${name}: ${why(e)}`); }
  await c.close(); }

// Build › Environments and Settings: the Form | Code switch (unchanged by the create flow)
const P = [ // path, route, form field, form value, YAML find → replace (valid), field after, invalid YAML find → replace, expected code
  ['ladder', '#/build/environments?step=2', '[data-led="name"]', 'devbox', ['name: devbox', 'name: devlab'], 'devlab', [/path: \[/, 'path: [nowhere, '], 'EnvironmentNotDeclared'],
  ['settings', '#/settings', '[data-set="mcp.requestsPerMinute"]', '80', [/requestsPerMinute: \d+/, 'requestsPerMinute: 70'], '70', [/requestsPerMinute: \d+/, 'requestsPerMinute: 5000'], 'ParameterOutOfRange'],
];
for (const [w, h] of [[1440, 900], [390, 844]]) for (const [name, r, fld, fv, [f1, r1], after, [f2, r2], code] of P) {
  const c = await b.newContext({ viewport: { width: w, height: h }, permissions: ['clipboard-read', 'clipboard-write'] }); await memServe(c); const p = await c.newPage(); p.setDefaultTimeout(5000); p.on('pageerror', (e) => errs.push(`${name}: ${e.message}`));
  try {
    await go(p, r); await p.evaluate(() => sessionStorage.clear()); await p.reload(); await p.waitForTimeout(900); await p.evaluate(() => document.querySelectorAll('#app details.set-g').forEach((d) => (d.open = true)));
    ok(await p.isVisible('.fc-sw'), `${w} ${name}: Form | Code switch is shown`);
    if (fld) { const f = p.locator(fld).first(); await f.fill(fv); await f.press('Tab'); await p.waitForTimeout(250); }
    const pre = p.locator('#scr-yaml'); if (await pre.count()) { ok(fld ? (await pre.textContent()).includes(fv) : true, `${w} ${name}: the live preview updates from the form`); ok((await pre.locator('.yk').count()) > 0 && (await pre.getAttribute('tabindex')) === '0', `${w} ${name}: the preview is highlighted and focusable`); }
    await p.click('[data-fc="code"]'); await p.waitForTimeout(400); const ta = p.locator('.fc-src');
    let src = await ta.inputValue(); ok(!fld || src.includes(fv), `${w} ${name}: Form → YAML (${fv || 'loaded'})`);
    ok((await p.locator('.fc-code .cv-hl .yk').count()) > 0, `${w} ${name}: YAML is highlighted`);
    const sc = await p.evaluate(() => { const e = document.querySelector('.fc-code .cv-ed'); const s = getComputedStyle(e); return { ox: e.scrollWidth > e.clientWidth + 1, oy: s.overflowY, h: document.documentElement.scrollWidth > innerWidth + 1 }; });
    ok(!sc.ox && !sc.h && sc.oy === 'auto', `${w} ${name}: wraps without horizontal scroll, scrolls vertically in its container`);
    await ta.fill(src.replace(f1, r1)); await ta.blur(); await p.waitForTimeout(500);
    { const t = await p.textContent('#fc-errs'); ok(!/ContractInvalid/.test(t), `${w} ${name}: valid YAML validates live (${t.trim().slice(0, 50)})`); }
    await p.click('[data-fc="form"]'); await p.waitForTimeout(500); await p.evaluate(() => document.querySelectorAll('#app details.set-g').forEach((d) => (d.open = true)));
    if (after) { const v = await p.locator(fld).first().inputValue(); ok(v === after, `${w} ${name}: YAML → Form (${v})`); }
    await p.click('[data-fc="code"]'); await p.waitForTimeout(400); src = await p.locator('.fc-src').inputValue();
    await p.locator('.fc-src').fill(src.replace(f2, r2)); await p.waitForTimeout(300);
    const et = await p.textContent('#fc-errs'); ok(new RegExp(`Line \\d+: (${code})`).test(et), `${w} ${name}: invalid value refused at its line (${et.trim().slice(0, 70)})`);
    ok((await p.locator('.fc-code .cv-hl .cl.bad').count()) >= 1, `${w} ${name}: the refused line is marked`);
    const gate = await p.evaluate(() => { const g = document.querySelector('.flow-nav [data-next], .flow-nav a.btn.primary, #set-pend a.btn.primary'); const why = document.querySelector('.fc-why'); return { g: g ? g.getAttribute('aria-disabled') : 'none', why: why && !why.hidden ? why.textContent : '' }; });
    ok(/Publish is blocked/.test(gate.why) && (gate.g === 'true' || gate.g === 'none'), `${w} ${name}: Publish blocked with the reason (${gate.why.slice(0, 60)})`);
    await p.click('[data-fccopy]'); await p.waitForTimeout(200); const clip = await p.evaluate(() => navigator.clipboard.readText().catch(() => '')); ok(clip === (await p.locator('.fc-src').inputValue()), `${w} ${name}: Copy copies exactly the YAML`);
    if (w === 1440) { const ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!ax.violations.length, `${w} ${name}: axe ${ax.violations.map((v) => v.id).join(',') || 0}`); }
  } catch (e) { ok(false, `${w} ${name}: ${why(e)}`); }
  await c.close(); }
ok(!errs.length, 'no page errors ' + [...new Set(errs)].slice(0, 3).join(' | '));
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `CODE PATH FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'builder code: ALL PASS'); await b.close(); process.exit(out.some((x) => x.startsWith('FAIL')) ? 1 : 0);
