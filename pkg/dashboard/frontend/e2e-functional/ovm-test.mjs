import * as ENV from './env.mjs';
import { chromium } from 'playwright';
const b = await chromium.launch(); const p = await b.newPage({viewport:{width:1440,height:900}});
await p.goto(ENV.PAGE + '?live=0#/offerings/postgresql'); await p.locator('details.ovm summary').first().waitFor({ timeout: 30000 }); /* a page header with its More menu */
const n = async()=> p.locator('details.ovm[open]').count();
const s = p.locator('details.ovm summary').first(); await s.click(); console.log('open after click', await n());
await p.mouse.click(10, 880); console.log('after outside click', await n());
await s.click(); await p.keyboard.press('Escape'); console.log('after escape', await n());
await s.click(); const second = p.locator('details.ovm summary').nth(1); if (await second.count()) { await second.click(); console.log('after opening another', await n()); }
await b.close();
