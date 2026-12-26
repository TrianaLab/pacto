import { chromium } from 'playwright';
const routes = process.argv.slice(2);
const b = await chromium.launch();
const p = await (await b.newContext({ viewport: { width: 1440, height: 900 } })).newPage(); const log = []; await p.addInitScript(() => { Error.stackTraceLimit = 80; });
p.on('console', m => { if (m.type() === 'error' || m.type() === 'warning') log.push(m.type() + ': ' + m.text().slice(0, 6000)); });
p.on('pageerror', e => log.push('PAGEERROR: ' + String(e.stack || e).slice(0, 800)));
await p.goto('http://127.0.0.1:8156/index.html', { waitUntil: 'load', timeout: 60000 });
await p.waitForSelector('main', { timeout: 60000 }); await p.waitForTimeout(8000);
let i = 0;
for (const r of routes) {
  await p.evaluate((h) => { location.hash = h; }, r); await p.waitForTimeout(5000);
  const t = await p.evaluate(() => document.querySelector('main')?.innerText.slice(0, 1200));
  await p.screenshot({ path: `/tmp/r15v/${i++}.png`, fullPage: false });
  console.log('=== ' + r + '\n' + t);
}
console.log(log.slice(-20).join('\n'));
await b.close();
