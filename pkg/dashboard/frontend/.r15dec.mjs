import { chromium } from 'playwright';
const b = await chromium.launch();
const p = await (await b.newContext({ viewport: { width: 1440, height: 900 } })).newPage(); const log = [];
p.on('pageerror', e => log.push('PAGEERROR: ' + String(e).slice(0, 300)));
await p.goto('http://127.0.0.1:8156/index.html#/delivery', { waitUntil: 'load', timeout: 60000 });
await p.waitForSelector('main', { timeout: 60000 }); await p.waitForTimeout(9000);
const hrefs = await p.evaluate(() => [...new Set([...document.querySelectorAll('a[href^="#/delivery/decisions/"]')].map((a) => a.getAttribute('href')))]);
console.log('decisions', hrefs.slice(0, 8));
let done = null;
for (const h of hrefs) {
  await p.evaluate((x) => { location.hash = x; }, h); await p.waitForTimeout(4000);
  const btn = p.locator('main .view.on button', { hasText: /^Approve$/ }).first();
  if (await btn.count() && await btn.isEnabled()) {
    await btn.click(); await p.waitForTimeout(1500);
    const conf = p.locator('dialog[open] button, [role=dialog] button', { hasText: /Approve|Sign|Confirm/ }).last();
    if (await conf.count()) { await conf.click().catch(() => {}); }
    await p.waitForTimeout(6000); done = h; break;
  }
}
console.log('approved', done);
if (done) {
  for (const w of [0, 20000]) {
    await p.waitForTimeout(w);
    await p.evaluate(() => { location.hash = '#/delivery'; }); await p.waitForTimeout(2000);
    await p.evaluate((x) => { location.hash = x; }, done); await p.waitForTimeout(6000);
    console.log('=== after', w, '\n' + (await p.evaluate(() => document.querySelector('main .view.on')?.innerText.slice(0, 600))));
  }
  await p.screenshot({ path: '/tmp/r15v/dec.png' });
}
console.log(log.join('\n'));
await b.close();
