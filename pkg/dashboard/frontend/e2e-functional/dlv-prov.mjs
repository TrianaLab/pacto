import * as ENV from './env.mjs';
// Provenance on the Delivery map at org=large: Why? panels, per-edge gate rules and target reasons. The ladder editor is Path to
// production (#/build/path), walked by crud.spec.ts and platform.spec.ts.
const { memServe } = await import('./serve-mem.mjs'); /* the page from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = ENV.PAGE + '?live=0&org=large';
const b = await chromium.launch(); const pick = (p, sel, v) => p.evaluate(([s, v]) => { const e = document.querySelector(s); e.value = v; e.dispatchEvent(new Event('change', { bubbles: true })); }, [sel, v]); const fails = []; const ok = (c, w) => { console.log((c ? 'ok   ' : 'FAIL ') + w); if (!c) fails.push(w); };
// REAL=1: provenance on the map the delivery read drew at org=large (lmModel from hooks.ts).
// a gate on the map: the first one drawn, opening the folded chip ("4 gates", or the step's chip) that holds it
const gate = async (p, sel) => { await p.evaluate((s) => { const all = [...document.querySelectorAll(s)]; const e = all.find((x) => x.checkVisibility()) || all.find((x) => !x.closest('[hidden]')); if (!e) return; const d = e.closest('details'); if (d) d.open = true; e.scrollIntoView({ block: 'center' }); e.dataset.pick = '1'; }, sel); await p.click('[data-pick="1"]'); await p.evaluate(() => { const e = document.querySelector('[data-pick]'); if (e) delete e.dataset.pick; }); };
const X = (p) => p.evaluate(() => { const X = window.lmModel(); return X && { rungs: X.envs.map((r) => ({ id: r.id, name: r.name, envs: r.envs.map((e) => ({ name: e.name, place: e.place })) })), ladders: X.L.ladders.map((l) => ({ id: l.id, name: l.name, path: l.path, source: l.source, gates: l.gates })) }; });
for (const [w, h] of ENV.REAL ? [[1440, 900], [390, 844]] : []) {
  const p = await (await (async () => { const c = await b.newContext({ viewport: { width: w, height: h } }); await memServe(c); return c; })()).newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  await p.goto(BASE + '#/delivery?show=all'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(900); const M = await X(p);
  const def = await p.textContent('.lm-def'); ok(/Edit ladders in Build/.test(def) && !/sha256:/.test(def) && !/\bv\d+\b/.test(def + (await p.textContent('.lm-card'))), `${w} the map says in plain words what a ladder is and where it is edited: ${def}`);
  ok(!/\brung/i.test(await p.textContent('#app')), `${w} no "rung" on the page`);
  await p.goto(BASE + '#/delivery?show=all&focus=env:integration'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); await p.click('#lm-host .mt-card .lm-why summary'); let d = await p.textContent('#lm-host .mt-card');
  const on = M.ladders.filter((l) => l.path.includes('integration')).map((l) => l.name); ok(on.length === 3 && /Promotes from\s*build/.test(d) && d.includes('On ladders' + on.join(', ')) && /Edited in/.test(d), `${w} Why?: upstreams, ladders (${on.join(' | ')}), where it is edited`);
  const T = M.rungs.find((r) => r.id === 'integration').envs.find((e) => e.place); await p.click(`#lm-host .mt-card [data-envwhy="integration|${T.name}"]`); await p.waitForTimeout(250); d = await p.textContent('#dlg-root');
  ok(d.includes(`Why does integration run on ${T.name}?`) && d.includes(T.place.evidence || `${T.place.provenance}: ${T.place.source}`) && /Decided by/.test(d), `${w} target reason: the placement as read (${T.place.provenance}, ${T.place.source})`); await p.keyboard.press('Escape');
  const rule = M.ladders.find((l) => l.gates['prod-canary>prod']).gates['prod-canary>prod'].find((g) => g.type === 'readiness').rule;
  if (w < 700) { await p.goto(BASE + '#/delivery?show=all&focus=env:prod'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); await p.click('#lm-host .mt-card [data-gate^="prod|readiness"]'); } else {
    await p.goto(BASE + '#/delivery?show=all'); await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); await gate(p, '#lm-host [data-gate^="prod|readiness|prod-canary"]'); }
  await p.waitForTimeout(250); d = await p.textContent('#dlg-root'); ok(d.includes(rule) && /Set in\s*the \d+ Stages? into prod/.test(d), `${w} gate: its rule as read (${rule}) and where it is set`); await p.keyboard.press('Escape');
  if (w > 700) { await gate(p, '#lm-host [data-gate^="integration|check|build"]'); await p.waitForTimeout(250); d = await p.textContent('#dlg-root');
    ok(/Per ladder/.test(d) && on.every((n) => d.includes(n + ': check, impact')), `${w} gate on a shared connection lists each ladder's gates`); await p.keyboard.press('Escape'); }
  ok(!errs.length, `${w} no page errors ${errs.join('|')}`);
}
console.log(fails.length ? `FAILS ${fails.length}` : 'ALL PASS'); await b.close();
