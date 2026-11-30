// Records what the approved mockup's own builders return (#600, phase M2): for every case in a fixtures file, open the
// mockup at the case's hash, evaluate its call in the page and store the markup. The kit's tests mount the Svelte
// component with the same inputs and compare it with this markup.
//
//   node scripts/mockup-fixtures.mjs <approved mockup html> [src/app/kit/kit.fixtures.json]
//
// Run it under the shared browser lock (/tmp/pacto-browser.lock); it opens one Chromium page.
import { readFileSync, writeFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
import { chromium } from 'playwright';

const [mockup, file = 'src/app/kit/kit.fixtures.json'] = process.argv.slice(2);
if (!mockup) throw new Error('usage: node scripts/mockup-fixtures.mjs <approved mockup html> [fixtures json]');
const cases = JSON.parse(readFileSync(file, 'utf8'));
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
const url = pathToFileURL(mockup).href + '?live=0';
await page.goto(url + '#/');
for (const [id, c] of Object.entries(cases)) {
  await page.evaluate((h) => { history.replaceState(null, '', h); }, c.hash ?? '#/');
  c.html = await page.evaluate(c.call);
  if (typeof c.html !== 'string') throw new Error(`${id}: the call returned ${typeof c.html}`);
}
await browser.close();
writeFileSync(file, JSON.stringify(cases, null, 1) + '\n');
console.log(`${Object.keys(cases).length} fixtures recorded`);
