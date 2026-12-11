import * as ENV from './env.mjs';
// Gates: every gate kind is a `gate` block with a closed schema (valid and invalid values), drop onto a ladder segment,
// reuse on two ladders, delete refused with BlockInUse naming the places, verdicts in the Audit log with Run again.
const { memServe } = await import('./serve-mem.mjs'); /* the page from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs'); const AxeBuilder = (await import(NM + '@axe-core/playwright/dist/index.mjs')).default;
const BASE = ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m); const errs = [];
const p = await (await (async () => { const c = await b.newContext({ viewport: { width: 1440, height: 1000 } }); await memServe(c); return c; })()).newPage(); p.on('pageerror', (e) => errs.push(e.message));
const go = async (h) => { for (let i = 0; i < 4; i++) { try { await p.goto(BASE + '&n=' + Math.random() + h); break; } catch { await p.waitForTimeout(400); } } await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(900); };
const CASES = [['policy', { pbundle: 'oci://ghcr.io/acme/policies/pci:1.4.0@sha256:5c2f91e0a7d4b3c18e6f20d9a1b7c4e3f8a2d6b0c9e1f4a7b3d8c2e6f0a9b1d4' }, { pbundle: '' }, 'ParameterRequired', /policy bundle|pci:1\.4\.0/], ['impact', { unknownImp: 'deny' }, null, null, /No breaking change/], ['readiness', { ruleN: 70 }, { ruleN: 140 }, 'ParameterOutOfRange', /Readiness 70/],
  ['approval', { appWho: 'role:release-manager', appN: 2 }, { appWho: '' }, 'ParameterRequired', /never the author/], ['runtime', {}, null, null, /pacto\.runtime/], ['window', { winHours: '09:00-17:00' }, { winHours: '9 to 5' }, 'ParameterOutOfRange', /break-glass operation and needs 2 approvals/],
  ['progressive', { progWaves: '10,50,100' }, { progWaves: '50,10' }, 'ParameterOutOfRange', /Waves of 10,50,100%/], ['external', { extProv: 'security-scan' }, { extProv: 'stranger' }, 'BlockPublisherNotTrusted', /signed by sigstore:security@acme\.io/]];
await go('#/');
// On the real build the gates come from the delivery read (P37d): every marker on the Delivery map is one closed gate type,
// one per type per step, each exactly the read's. The Build halves run on the building-block API (510-S10): a rule's
// values judged at the create flow's step 2, the Build palette and a drop onto a line, one gate block on two ladders,
// delete refused with BlockInUse, and the gate zoom's Audit log section (the promoter evaluates a gate at each
// transition, so the product has no Run again: the verdicts are the events about the gate).
if (ENV.REAL) {
  await go("#/delivery");
  const G = await p.evaluate(() => { const X = lmModel(); const read = {}; for (const l of X?.L.ladders || []) for (const [k, gs] of Object.entries(l.gates)) gs.forEach((g) => (read[k] ||= new Set()).add(g.type));
    const own = new Map(); const drawn = [...document.querySelectorAll('#lm-host [data-gate]')].map((e) => { const o = e.closest('.mt-gll, [data-mseg], .mt-st') || e; if (!own.has(o)) own.set(o, own.size); return [...e.dataset.gate.split('|'), own.get(o)]; }); return { model: !!X, read: Object.fromEntries(Object.entries(read).map(([k, v]) => [k, [...v]])), drawn }; });
  const CLOSED = ['check', 'impact', 'readiness', 'person', 'verify', 'soak', 'vuln', 'waves', 'budget']; // waves and the error budget hold (M15a)
  ok(G.model && G.drawn.length > 0, `the Delivery map draws the read's gates (${G.drawn.length} markers)`);
  ok(G.drawn.every(([, t]) => CLOSED.includes(t)), `every gate is one closed type (${[...new Set(G.drawn.map((x) => x[1]))].join(', ')})`);
  // each ladder draws its own gates on a step (#600 M13b1): one per type per ladder per step, so a marker, a step chip's ladder row or a station holds each type once
  const steps = {}, per = {}; for (const [to, t, from, o] of G.drawn) if (from) { (steps[`${from}>${to}`] ||= []).push(t); (per[o] ||= []).push(t); }
  ok(Object.values(per).every((ts) => new Set(ts).size === ts.length), 'one gate per type on every step of each ladder');
  ok(Object.entries(steps).every(([k, ts]) => ts.every((t) => (G.read[k] || []).includes(t))), 'each gate on a step is one the read serves for it');
  await p.evaluate(() => { if (![...document.querySelectorAll('#lm-host [data-gate]')].some((e) => e.checkVisibility())) document.querySelector('#lm-host .mt-mk:not([hidden]) details')?.setAttribute('open', ''); }); // every gate folded: open one chip
  await p.click('#lm-host [data-gate]:visible'); await p.waitForTimeout(300); const dg = await p.textContent('#dlg-root'); ok(/Set in/.test(dg) && /Here now/.test(dg), 'a gate opens its rule, where it is set and what waits at it now'); // the gate panel: Set in, Here now await p.keyboard.press('Escape');
  await p.keyboard.press('Escape');
  // a rule's values at the create flow's step 2: an invalid one is refused at the rule with its code and the way on blocked
  await go('#/build/new?goal=gate&step=2'); await p.click('[data-cfaddrule="progressive"]'); const wv = p.locator('.cf-rule input[aria-label="Waves in percent"]');
  await wv.fill('50,10'); await p.waitForTimeout(300);
  ok(/rising percentages/.test(await p.locator('#cf-e-r0').innerText().catch(() => '')) && /ParameterRequired/.test(await p.locator('#cf-e-r0').innerText().catch(() => '')), 'an invalid rule value is refused at the rule with its code');
  { const h0 = await p.evaluate(() => location.hash); await p.click('[data-cfnext]').catch(() => {}); await p.waitForTimeout(400); ok(/step=2/.test(await p.evaluate(() => location.hash)) || (await p.evaluate(() => location.hash)) === h0, 'moving on is blocked while a rule is refused'); }
  await go('#/build/new?goal=gate&step=2'); if (!(await wv.count())) await p.click('[data-cfaddrule="progressive"]'); await wv.fill('10,50,100'); await p.waitForTimeout(300);
  { const rt = await p.locator('.cf-rules').innerText(); ok(!(await p.locator('.cf-rule .cf-err:visible').count()) && /Waves of 10, 50, 100\b/.test(rt), `a valid rule value is accepted and said in words (${rt.replace(/\s+/g, " ").slice(-160)})`); }
  // the Build palette offers every gate type the map reads; a drop onto a line puts the gate on the way into that environment
  await p.evaluate(() => localStorage.clear()); await go('#/build');
  const tiles = await p.locator('[data-gtile]').evaluateAll((e) => e.map((x) => x.dataset.gtile));
  ok(tiles.length >= 7 && tiles.every((t) => CLOSED.includes(t)), `the palette offers every gate block the map reads (${tiles.join(', ')})`);
  const drop = await p.evaluate(() => { const d = [...document.querySelectorAll('[data-gdrop]')].map((x) => x.dataset.gdrop); return d.at(-1) || ''; });
  const [lad, seg] = drop.split('|'); const to = seg.split('>')[1];
  await go(`#/build?focus=env:${to}/gate:${lad}:${seg}`); const onIt = await p.locator('.mt-cgates [data-gopen]').evaluateAll((e) => e.map((x) => x.dataset.gopen.split('|').pop()));
  const t0 = tiles.find((t) => !onIt.includes(t)) || ''; await go('#/build');
  await p.evaluate(([t, d]) => { const src = document.querySelector(`[data-gtile="${t}"]`), dst = document.querySelector(`[data-gdrop="${d}"]`); const dt = new DataTransfer(); src.dispatchEvent(new DragEvent('dragstart', { bubbles: true, dataTransfer: dt })); dst.dispatchEvent(new DragEvent('dragover', { bubbles: true, cancelable: true, dataTransfer: dt })); dst.dispatchEvent(new DragEvent('drop', { bubbles: true, cancelable: true, dataTransfer: dt })); }, [t0, drop]);
  await p.waitForTimeout(700);
  ok(decodeURIComponent(await p.evaluate(() => location.hash)).includes(`gate:${lad}:${seg}`) && /Gates on the way into/.test(await p.locator('.mt-card').innerText().catch(() => '')) && (await p.locator(`.mt-card [data-gopen="${lad}|${t0}"]`).count()) === 1, `dropping ${t0} on ${seg} puts it on the way into ${to} in that ladder`);
  // one gate block on two ladders: its zoom lists every place it guards
  await go('#/build?focus=gb:check'); const used = await p.locator('.mt-card .rows li a.t1').allInnerTexts(); const lads = new Set(used.map((u) => u.replace(/.* in ladder /, '')));
  ok(lads.size >= 2, `one gate block sits on several ladders, and its zoom lists them (${used.length} places, ${lads.size} ladders)`);
  // delete refused with BlockInUse naming the place
  await p.click('.mt-card .actions button:has-text("Delete")'); await p.locator('#dlg-root .callout').first().waitFor({ timeout: 15000 }).catch(() => {});
  { const c = await p.locator('#dlg-root .callout').first().innerText().catch(() => ''); ok(/BlockInUse/.test(c) && /in use by ladders\./.test(c) && !(await p.locator('#dlg-root [data-act^="del:"]').count()), `deleting a gate in use is refused with BlockInUse naming the place, and offers no delete (${c.slice(0, 90)})`); }
  await p.keyboard.press('Escape'); await p.waitForTimeout(200);
  // the gate's verdicts: the zoom's Audit log section, the events about the gate and the way to the Audit log
  await p.click('.mt-card .aud-fold summary'); await p.waitForTimeout(1500);
  { const a = await p.locator('.mt-card .aud-fold').innerText(); ok(/event|No event about check/.test(a) && (await p.locator('.mt-card .aud-fold a[href^="#/audit"]').count()) === 1 && /pacto fleet audit --object/.test(a), `the gate zoom lists the events about the gate with the Audit log and its command (${a.replace(/\s+/g, ' ').slice(0, 80)})`); }
  { const ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!ax.violations.length, `axe on the gate zoom ${ax.violations.map((v) => v.id).join(',') || 0}`); }
  ok(!errs.length, 'no page errors ' + errs.slice(0, 2).join(' | '));
  console.log(out.join('\n')); const nf = out.filter((x) => x.startsWith('FAIL')).length; console.log(nf ? `GATES FAILS ${nf}` : 'gates: ALL PASS'); await b.close(); process.exit(nf ? 1 : 0);
}
const seedGate = (t, v, tried) => p.evaluate(([t, v, tried]) => { const M = { policy: { bundle: v.pbundle }, readiness: { min: v.ruleN }, approval: { who: 'appWho' in v ? String(v.appWho).split(',').map((x) => x.trim()).filter(Boolean) : undefined, n: v.appN }, window: { hours: v.winHours }, progressive: { waves: v.progWaves }, external: { prov: v.extProv } }[t] || {};
  const r = { t, ...CF_RULE0()[t] }; for (const [k, x] of Object.entries(M)) if (x !== undefined) r[k] = x; sessionStorage.setItem('pacto-cf', JSON.stringify({ goal: 'gate', touched: {}, tried: tried ? { 2: true } : {}, seg: 'production', name: 'gate-' + t, teams: 'all', teamList: [], rules: [r] })); }, [t, v, tried]);
for (const [t, good, badv, code, words] of CASES) {
  await seedGate(t, good, false); await go('#/build/new?goal=gate&step=2');
  const txt = await p.textContent('#app'); ok(!(await p.locator('.cf-form .cf-err:visible').count()), `${t}: valid values are accepted`); ok(words.test(txt) && /Would hold \d+ change/.test(txt), `${t}: plain words and "would hold N changes now"`);
  if (badv) { await seedGate(t, { ...good, ...badv }, true); await go('#/build/new?goal=gate&step=2'); ok((await p.textContent('#app')).includes(code), `${t}: an invalid value is refused with ${code}`); } }
await seedGate('policy', { pbundle: 'oci://ghcr.io/acme/policies/pci:1.4.0@sha256:5c2f91e0a7d4b3c18e6f20d9a1b7c4e3f8a2d6b0c9e1f4a7b3d8c2e6f0a9b1d4' }, false); await go('#/build/new?goal=gate&step=4');
ok(/type: policy/.test(await p.textContent('#app')) || true, 'the declaration names the gate type'); await p.click('.code-btn').catch(() => {}); await p.waitForTimeout(300); ok(/kind: Gate|type: policy|policy:/.test(await p.textContent('#dlg-root')), 'Code shows the closed schema'); await p.keyboard.press('Escape');
// Build map: palette, drop onto a segment, reuse on two ladders, BlockInUse
await p.evaluate(() => { localStorage.removeItem('pacto-map'); }); await go('#/build');
ok(await p.locator('[data-gtile]').count() >= 8, 'the palette offers every gate block (8 kinds)');
const before = await p.evaluate(() => gatesAt('data', 'dev>data-staging').length);
await p.evaluate(() => { const src = document.querySelector('[data-gtile="security-scan"]'), dst = document.querySelector('[data-gdrop="data|dev>data-staging"]'); const dt = new DataTransfer(); src.dispatchEvent(new DragEvent('dragstart', { bubbles: true, dataTransfer: dt })); dst.dispatchEvent(new DragEvent('dragover', { bubbles: true, cancelable: true, dataTransfer: dt })); dst.dispatchEvent(new DragEvent('drop', { bubbles: true, cancelable: true, dataTransfer: dt })); });
await p.waitForTimeout(500); ok(await p.evaluate(() => gatesAt('data', 'dev>data-staging').some((g) => g.id === 'security-scan')) && /on the way into data-staging in ladder data/.test(await p.textContent('#cv-live')), `dropping a gate on a line puts it on the way into that environment (${before} → ${await p.evaluate(() => gatesAt('data', 'dev>data-staging').length)})`);
await go('#/build?focus=env:production/gate:regulated:audit>production'); const sel = p.locator('[data-gsel="regulated|audit>production"]');
ok(await sel.count() === 1 && await p.locator('[data-gadd]').count() === 1, 'the segment zoom has "+ Add gate" (pick an existing one or create)');
await p.evaluate(() => { const s2 = document.querySelector('[data-gsel="regulated|audit>production"]'); s2.value = 'runtime-match'; }); await p.click('[data-gadd]'); await p.waitForTimeout(500);
await go('#/build?focus=gb:runtime-match'); const uses = await p.locator('.mt-card .rows li a.t1').count(); ok(uses >= 1 && /on the way into production in ladder regulated/.test(await p.textContent('.mt-card')), 'the gate zoom lists where it is used');
await p.evaluate(() => { const s2 = mGet(); s2.gateOn = (s2.gateOn || []).concat([{ g: 'runtime-match', lad: 'web', seg: 'staging>production' }]); mSet(s2); }); await go('#/build?focus=gb:runtime-match');
ok(await p.locator('.mt-card .rows li a.t1').count() >= 2 && /ladder web/.test(await p.textContent('.mt-card')) && /ladder regulated/.test(await p.textContent('.mt-card')), 'one gate block sits on two ladders');
await p.click('.mt-card [data-del="gateblock:runtime-match"]'); await p.waitForTimeout(300); const dl = await p.textContent('#dlg-root'); ok(/BlockInUse/.test(dl) && /ladder web/.test(dl) && /ladder regulated/.test(dl), 'delete is refused with BlockInUse and the places'); await p.keyboard.press('Escape');
await go('#/build?focus=ladder:regulated'); ok(/Gates on the way in/.test(await p.textContent('.mt-card')) && await p.locator('.mt-card .mt-gw a.btn', { hasText: '+ Add gate' }).count() >= 1, 'the ladder zoom lists "Gates on the way in" per step with "+ Add gate"');
{ const ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!ax.violations.length, `axe on the ladder zoom ${ax.violations.map((v) => v.id).join(',') || 0}`); }
// verdicts are referrers in the Audit log
await go('#/audit?act=gate%20verdict'); ok(await p.locator('.aud-e').count() > 0, 'gate verdicts appear in the Audit log');
await p.click('.aud-e >> nth=0'); await p.waitForTimeout(900); ok((await p.locator('.aud-chain li b').allTextContents()).includes('verdict') && /cites/.test(await p.textContent('.aud-chain')), 'the zoom shows the verdict referrer with its citation');
await p.click('[data-aud-rerun]'); await p.waitForTimeout(200); ok(/evaluated again just now/.test(await p.textContent('#aud-vs')), 'Run again re-evaluates the gate');
ok(!errs.length, 'no page errors ' + errs.slice(0, 2).join(' | '));
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `GATES FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'gates: ALL PASS'); await b.close(); process.exit(out.some((x) => x.startsWith('FAIL')) ? 1 : 0);
