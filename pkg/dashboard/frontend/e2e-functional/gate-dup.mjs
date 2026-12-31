import * as ENV from './env.mjs';
// gate-dup: a gate type appears at most once per promotion step (maintainer 2026-11-29, binding).
// Every Delivery route and ladder variant (default, large and flat orgs): no step holds two gates of one type, in the
// Delivery map and in the platform map; the Build picker disables types already on the step; the create flow disables
// their rules and refuses a duplicate with GateAlreadyOnStep; attaching a duplicate by any other path is refused.
const { memServe } = await import('./serve-mem.mjs');
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const BASE = process.env.BASE || ENV.PAGE + '?live=0';
const R = { '': ['', 'web', 'data', 'regulated', 'edge'], large: ['', 'standard', 'batch', 'partner'], flat: [''] };
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
const c = await b.newContext({ viewport: { width: 1440, height: 900 } }); await memServe(c); const p = await c.newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
const go = async (u) => { for (let i = 0; i < 4; i++) { try { await p.goto(u); break; } catch { await p.waitForTimeout(400); } } await ENV.loaded(p).catch(() => {}); await p.waitForTimeout(700); };
// On the real build the ladders are the delivery read's (P37d): each org's ladder ids come from the model the map drew, and
// every step's gates are checked in the model and in the drawn markers. The Build picker, gateAttach and the create flow
// arrive with the building-block API.
if (ENV.REAL) {
  for (const org of Object.keys(R)) {
    await go(`${BASE}${org ? '&org=' + org : ''}&n=${Math.random()}#/delivery`); await ENV.loaded(p).catch(() => {});
    await p.waitForFunction(() => window.lmModel?.(), null, { timeout: 30000 }).catch(() => {});
    const lads = ['', ...(await p.evaluate(() => (window.lmModel?.()?.L.ladders || []).map((l) => l.id)))];
    for (const lad of lads) {
      if (lad) { await go(`${BASE}${org ? '&org=' + org : ''}&n=${Math.random()}#/delivery?ladder=${encodeURIComponent(lad)}`); await ENV.loaded(p).catch(() => {}); await p.waitForFunction(() => window.lmModel?.(), null, { timeout: 30000 }).catch(() => {}); }
      // a served ladder carries no gates (e4ec1199ef): a step's gates are read once, from the platform map (MapLadder.gates)
      const dup = await p.evaluate(async () => { const X = window.lmModel?.(); if (!X) return ['no model']; const bad = []; const map = await window.platformMap?.().catch(() => null); if (!map) return ['no platform map'];
        for (const l of map.ladders) l.path.forEach((b2, i) => { if (!i) return; const t = (l.gates?.[`${l.path[i - 1]}>${b2}`] || []).map((g) => g.type); if (new Set(t).size !== t.length) bad.push(`delivery ${l.id} ${l.path[i - 1]}>${b2}: ${t.join(',')}`); });
        const drawn = {}; for (const e of document.querySelectorAll('#lm-host [data-gate]')) { if (!e.checkVisibility()) continue; const [to, t, from] = e.dataset.gate.split('|'); const k = `${from}>${to}|${e.closest('.mt-gll')?.querySelector('b')?.textContent || e.closest('[data-mseg]')?.dataset.mseg || e.closest('[data-edge], [data-env]')?.dataset.edge || e.closest('[data-env]')?.dataset.env || ''}`; /* per ladder: each ladder draws its own gates on a shared step */ (drawn[k] ||= []).push(t); }
        for (const [k, t] of Object.entries(drawn)) if (new Set(t).size !== t.length) bad.push(`drawn ${k}: ${t.join(',')}`);
        return bad; });
      ok(!dup.length, `${org || 'default'} #/delivery${lad ? '?ladder=' + lad : ''}: no step holds two gates of one type${dup.length ? ' — ' + dup.slice(0, 3).join('; ') : ''}`);
    }
  }
  for (const w of ['the platform map: no step holds two gates of one type', 'the Build picker disables types already on the step', 'attaching a duplicate is refused with GateAlreadyOnStep', 'the create flow disables rules already on the step and refuses a duplicate', 'the gate Code states the rule']) ENV.arrives('Build, with the building-block API (510-S10)', w);
  ok(!errs.length, `no page errors${errs.length ? ' — ' + [...new Set(errs)].slice(0, 2).join(' | ') : ''}`);
  await b.close(); const f = out.filter((x) => x.startsWith('FAIL')); console.log(out.join('\n')); console.log(f.length ? `GATE-DUP FAILS ${f.length}` : 'gate-dup: ALL PASS'); process.exit(f.length ? 1 : 0);
}
for (const [org, lads] of Object.entries(R)) for (const lad of lads) {
  await go(`${BASE}${org ? '&org=' + org : ''}&n=${Math.random()}#/delivery${lad ? '?ladder=' + lad : ''}`);
  const dup = await p.evaluate(() => { const bad = []; const X = lmModel(); const rid = (id) => X.L.rungs.find((r) => r.id === id);
    for (const l of X.L.ladders || []) l.path.forEach((b2, i) => { if (!i) return; const r = rid(b2); if (!r) return; const t = gatesOf({ gate: edgeGate(l, l.path[i - 1], r) }).map((x) => x[0]); if (new Set(t).size !== t.length) bad.push(`delivery ${l.id} ${l.path[i - 1]}>${b2}: ${t.join(',')}`); });
    for (const l of mGraph().lads) l.path.forEach((b2, i) => { if (!i) return; const t = gatesAt(l.id, `${l.path[i - 1]}>${b2}`).map((g) => g.gtype); if (new Set(t).size !== t.length) bad.push(`platform map ${l.id} ${l.path[i - 1]}>${b2}: ${t.join(',')}`); });
    return bad; });
  ok(!dup.length, `${org || 'default'} #/delivery${lad ? '?ladder=' + lad : ''}: no step holds two gates of one type${dup.length ? ' — ' + dup.slice(0, 3).join('; ') : ''}`);
}
// the Build picker on a step that already has gates
await go(`${BASE}&n=${Math.random()}#/build?focus=env:production/gate:regulated:audit>production`);
const pk = await p.evaluate(() => { const on = gatesAt('regulated', 'audit>production').map((g) => g.gtype); const sel = document.querySelector('select[data-gsel]'); if (!sel) return { err: 'no picker' };
  const bad = [...sel.options].filter((o) => on.includes(gateBlock(o.value)?.gtype) && !o.disabled).map((o) => o.value); return { on, bad, why: !!document.querySelector('.mt-onstep') }; });
ok(!pk.err && !pk.bad.length && pk.why, `Build picker on regulated audit → production disables types already there (${(pk.on || []).join(', ')})${pk.err ? ' — ' + pk.err : pk.bad.length ? ' — enabled: ' + pk.bad.join(', ') : ''}${pk.why ? '' : ' — no reason shown'}`);
// attaching a duplicate through any other path is refused and lands on the existing gate
await p.evaluate(() => { localStorage.setItem('pacto-gate-blocks', JSON.stringify([{ id: 'readiness-90', gtype: 'readiness', ruleN: 90 }])); });
await go(`${BASE}&n=${Math.random()}#/build`);
const at = await p.evaluate(() => { gateAttach('readiness-90', 'regulated', 'audit>production'); const t = gatesAt('regulated', 'audit>production').map((g) => g.gtype); return { t, toast: document.querySelector('#toast')?.textContent || '' }; });
ok(at.t.filter((x) => x === 'readiness').length <= 1 && /GateAlreadyOnStep/.test(at.toast), `attaching a second readiness gate to regulated audit → production is refused with GateAlreadyOnStep (${at.t.join(', ')})`);
await p.evaluate(() => localStorage.removeItem('pacto-gate-blocks'));
// the create flow on that step
await go(`${BASE}&n=${Math.random()}#/`);
await p.evaluate(() => { sessionStorage.clear(); CFset({ goal: 'gate', touched: {}, tried: {}, ...JSON.parse(JSON.stringify(CF_DEF.gate)), s1: true, name: 'g1', segLad: 'regulated', seg: 'production', rules: [{ t: 'readiness', min: 70 }] }); });
await go(`${BASE}&n=${Math.random()}#/build/new?goal=gate&step=2`);
const cf = await p.evaluate(() => { const on = gatesAt('regulated', 'audit>production').map((g) => g.gtype); const btn = (t) => document.querySelector(`[data-cfaddrule="${t}"]`);
  const notDis = on.concat('readiness').filter((t) => btn(t) && !btn(t).disabled); const free = GATE_TYPES.map((x) => x[0]).filter((t) => !on.includes(t) && t !== 'readiness' && btn(t)?.disabled);
  const d = CFd(); const e1 = cfErrs({ ...d, rules: [{ t: 'window', days: ['Fri'] }, { t: 'window', days: ['Sat'] }] }).map((x) => x.code); const e2 = cfErrs({ ...d, rules: [{ t: 'impact' }] }).map((x) => x.code);
  return { on, notDis, free, dupDraft: e1.includes('GateAlreadyOnStep'), dupStep: e2.includes('GateAlreadyOnStep'), yaml: /GateAlreadyOnStep/.test(cfYaml(d)) }; });
ok(!cf.notDis.length && !cf.free.length, `create flow step 2 disables the rules already on the step or in the draft${cf.notDis.length ? ' — still enabled: ' + cf.notDis.join(', ') : ''}${cf.free.length ? ' — wrongly disabled: ' + cf.free.join(', ') : ''}`);
ok(cf.dupDraft && cf.dupStep, `a duplicate rule (twice in the draft, or a type already on the step) is refused with GateAlreadyOnStep (draft ${cf.dupDraft}, step ${cf.dupStep})`);
ok(cf.yaml, 'the gate Code (YAML preview) states the rule');
ok(!errs.length, `no page errors${errs.length ? ' — ' + [...new Set(errs)].slice(0, 2).join(' | ') : ''}`);
await b.close(); const f = out.filter((x) => x.startsWith('FAIL')); console.log(out.join('\n')); console.log(f.length ? `GATE-DUP FAILS ${f.length}` : 'gate-dup: ALL PASS'); process.exit(f.length ? 1 : 0);
