import * as ENV from './env.mjs';
import { chromium } from 'playwright';
import { jobContext } from './serve-mem.mjs';
const b = await chromium.launch(); const c = await b.newContext({ viewport: { width: 1440, height: 900 } }); jobContext(c); const p = await c.newPage();
await p.goto(ENV.PAGE + '?live=0#/offerings/postgresql'); await p.locator('.ovm > button').first().waitFor({ timeout: 30000 }); /* a page header with its More menu */
const n = async()=> p.locator('.ovm[open]').count();
const s = p.locator('.ovm > button').first(); await s.click(); console.log('open after click', await n());
await p.mouse.click(10, 880); console.log('after outside click', await n());
await s.click(); await p.keyboard.press('Escape'); console.log('after escape', await n());
await s.click(); const second = p.locator('.ovm > button').nth(1); if (await second.count()) { await second.click(); console.log('after opening another', await n()); }
await b.close();
