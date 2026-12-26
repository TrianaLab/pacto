import { chromium } from 'playwright';
const paths = process.argv.slice(2);
const b = await chromium.launch();
const p = await (await b.newContext()).newPage();
await p.goto('http://127.0.0.1:8156/index.html', { waitUntil: 'load', timeout: 60000 });
await p.waitForSelector('main', { timeout: 60000 }); await p.waitForTimeout(6000);
for (const u of paths) {
  const r = await p.evaluate(async (u) => { const r = await fetch(u); return r.status + ' ' + (await r.text()); }, u);
  console.log('=== ' + u + '\n' + r.slice(0, 6000));
}
await b.close();
