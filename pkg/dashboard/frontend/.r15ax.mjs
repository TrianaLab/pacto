import { chromium } from 'playwright';
const b = await chromium.launch();
const p = await (await b.newContext({ viewport: { width: 1440, height: 900 } })).newPage();
await p.goto('http://127.0.0.1:8156/index.html' + process.argv[2], { waitUntil: 'load', timeout: 60000 });
await p.waitForSelector('main', { timeout: 60000 }); await p.waitForTimeout(9000);
const sel = process.argv[3];
console.log(await p.locator(sel).first().ariaSnapshot().catch((e) => 'ERR ' + e));
console.log(await p.locator(sel).first().evaluate((e) => e.outerHTML.slice(0, 3000)).catch((e) => 'ERR ' + e));
await b.close();
