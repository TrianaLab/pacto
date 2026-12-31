// audit-test on the real build: the Audit log over get-audit, its filters in the URL, the export compared with the page,
// digest search, Unknown for an unreachable registry, the zoom and the Chain view, read from the page.
import fs from 'fs';
import { pageKit } from './kit.mjs';
const { open, ok, done } = await pageKit();
const p = await open(1440, 900);
const num = (s) => +((s || '').match(/[\d,]+/)?.[0] || 'NaN').replace(/,/g, '');
await p.go('#/'); ok(await p.locator('#side a[data-route="audit"]').count() === 1, 'Audit log is in the sidebar, under Admin');
await p.click('#side a[data-route="audit"]'); await p.settle(); ok(/Audit log/.test(await p.textContent('#app h1')) && await p.locator('#app .aud-strip').count() === 1, 'a timeline strip leads the page');
ok(!(await p.locator('#app table').count()), 'no table by default');
await p.click('details.tl-more > summary'); await p.click('[data-lbx="af-act"] .lbx-btn'); const act = await p.locator('[data-lbx="af-act"] [role=option][data-v]:not([data-every])').first().getAttribute('data-v'); await p.click(`[data-lbx="af-act"] [role=option][data-v="${act}"]`); await p.keyboard.press('Enter'); await p.settle();
ok(new RegExp(`act=${act}`).test(await p.hash()), `the action filter is in the URL (${act})`);
const tags = await p.locator('.aud-e .aud-act').allTextContents(); ok(tags.length > 0 && tags.every((t) => t === act), `every row matches the filter (${tags.length} on the page)`);
await p.click('.aud-x > button'); const cnt = num(await p.textContent('.aud-xb b')); ok(cnt === num(await p.textContent('[data-aud-count]')), `the export shows the row count before downloading (${cnt})`);
const [dl] = await Promise.all([p.waitForEvent('download'), p.click('[data-aud-export="ndjson"]')]); const fn = dl.suggestedFilename(); const body = fs.readFileSync(await dl.path(), 'utf8').trim().split('\n').filter(Boolean);
ok(new RegExp(`^pacto-audit_action-[a-z0-9-]+_\\d{4}-\\d\\d-\\d\\d\\.ndjson$`).test(fn), `the file name carries the filters and the date (${fn})`);
ok(body.length === cnt && body.every((l) => { const o = JSON.parse(l); return /^sha256:[0-9a-f]{64}$/.test(o.digest); }), `NDJSON is exactly the applied filters, each row with its digest (${body.length} rows)`);
const [dl2] = await Promise.all([p.waitForEvent('download'), p.click('[data-aud-export="csv"]')]); ok(/\.csv$/.test(dl2.suggestedFilename()) && /digest/.test(fs.readFileSync(await dl2.path(), 'utf8').split('\n')[0]), 'CSV export too');
ok(/pacto fleet audit verify/.test(await p.textContent('.aud-xm')), /* the open menu floats on its own layer (kit/ovm.ts) */ 'one line says pacto fleet audit verify re-checks the file');
const dig = (await p.locator('.aud-e .aud-dig').first().textContent()).trim(); ok(/^sha256:[0-9a-f]{64}$/.test(dig), 'the digest is whole');
await p.go('#/audit?q=' + dig); ok(await p.locator('.aud-e').count() >= 1 && (await p.locator('.aud-e .aud-dig').allTextContents()).every((d) => d.trim() === dig), 'search by digest finds that event');
await p.go('#/audit'); const down = (await p.textContent('.aud-comp')).match(/([\w.-]+) · Unknown/)?.[1];
if (down) { await p.go('#/audit?reg=' + down); ok(/unknown/i.test(await p.textContent('[data-aud-count]')) && /unreachable/.test(await p.textContent('#app .callout')) && !(await p.locator('.aud-e').count()), `an unreachable registry reads Unknown, never empty (${down})`);
  await p.go('#/audit'); ok((await p.textContent('.aud-comp')).includes(`${down} · Unknown`), 'completeness: per registry, Unknown when unreachable'); }
await p.go('#/audit'); await p.locator('.aud-e .aud-w').first().click(); await p.settle(); ok(/focus=sha256:/.test(await p.hash()) && await p.locator('.aud-zoom .mt-card').count() === 1, 'a row zooms in; the focus is its digest');
if (await p.locator('[data-aud-verify]').count()) { await p.click('[data-aud-verify]'); await p.waitForTimeout(1500); ok(/checked|verified|unsigned|Unknown/i.test(await p.textContent('.aud-zoom .mt-card')), 'Verify again re-checks the signature'); }
await p.keyboard.press('Escape'); await p.settle(); ok(!/focus=/.test(await p.hash()), 'Esc goes back to the log');
await p.click('#app .ph .code-btn'); await p.waitForTimeout(400); ok(/referrers/.test(await p.textContent('#dlg-root')), 'Code shows the referrers query'); await p.keyboard.press('Escape');
await p.click('[data-aud-save]'); await p.waitForTimeout(500); ok(await p.locator('.aud-saved .chip').count() >= 1, 'Save this view keeps the view');
await p.go('#/build/path/sources?focus=src:oci'); ok(/pacto-evidence receives and verifies it and keeps nothing itself/.test(await p.textContent('.src-zoom .mt-card')), 'the registry zoom says evidence lives there as referrers');
ok(!/evidence store/i.test(await p.textContent('#app')), 'no evidence store data source');
await p.go('#/audit'); await p.click('details.tl-more > summary'); await p.click('#app [data-aud-chain]'); await p.settle(); ok(/view=chain/.test(await p.hash()) && await p.locator('.ch-o').count() > 0, 'Chain view under More filters: chains per object');
ok(/each block is addressed by its digest and points to the digest it refers to/i.test(await p.textContent('.ch')) && !/blockchain|consensus/i.test(await p.textContent('#app')), 'the explanation is one honest line; no "blockchain"');
await p.locator('.ch-blk').first().click(); await p.settle(); ok(/view=chain/.test(await p.hash()) && /focus=sha256:/.test(await p.hash()) && await p.locator('.aud-zoom .mt-card').count() === 1, 'a block zooms in the Chain view');
await p.context().close();
for (const [w, h] of [[1440, 900], [390, 844]]) { const q = await open(w, h); for (const r of ['#/audit', '#/audit?range=7d', '#/audit?view=chain']) { await q.go(r); await q.scan(`${w} ${r}`); } await q.context().close(); }
await done('audit log');
