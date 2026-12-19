import * as ENV from './env.mjs';
// offcard-layout: on Offerings (390, 1024, 1440), every offering card keeps its text inside the card. A parameter name
// wraps only at its dots, a segment too long for the column ends in an ellipsis, the whole name in its tooltip, the declared chip and the source line
// end inside the card, and a card that counts services that use it draws their squares. Preview 2026-12-01: names
// wrapped mid-word ("backups.rete ntionDays"), the publisher chip was clipped and the cards drew no squares.
const { memServe } = await import('./serve-mem.mjs');
const { chromium } = await import(ENV.NM + 'playwright/index.mjs');
const BASE = process.env.BASE || ENV.PAGE + '?live=0';
const W = (process.env.W || '390,1024,1440').split(',').map(Number);
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
for (const w of W) { const c = await b.newContext({ viewport: { width: w, height: w < 700 ? 844 : 900 } }); await memServe(c); const p = await c.newPage();
  for (let i = 0; i < 4; i++) { try { await p.goto(`${BASE}&n=${Math.random()}#/offerings`); break; } catch { await p.waitForTimeout(400); } }
  await ENV.loaded(p).catch(() => {}); await p.waitForSelector('.offcards .dcard', { timeout: 20000 }).catch(() => {}); await p.waitForTimeout(800);
  const r = await p.evaluate(() => { const bad = []; const cards = [...document.querySelectorAll('.offcards .dcard')];
    for (const card of cards) { const cr = card.getBoundingClientRect(); const n = card.querySelector('h3 a')?.textContent.trim() || '?';
      for (const k of card.querySelectorAll('.tn .tnk')) {
        // a dotted name may wrap at its dots (catalog-08); a segment between them never breaks mid-word
        for (const t of k.childNodes) { if (t.nodeType !== 3 || !t.textContent.replace(/^\./, '')) continue; const sr = document.createRange(); sr.selectNodeContents(t); if (new Set([...sr.getClientRects()].map((x) => Math.round(x.top))).size > 1) bad.push(`${n}: parameter ${k.textContent} wraps mid-word`); }
        if (k.scrollWidth > k.clientWidth + 1 && getComputedStyle(k).textOverflow !== 'ellipsis') bad.push(`${n}: parameter ${k.textContent} is clipped with no ellipsis`);
        if (!k.title.includes(k.textContent)) bad.push(`${n}: parameter ${k.textContent} has no tooltip`); }
      for (const t of card.querySelectorAll('p .tag, p .more')) { const tr = t.getBoundingClientRect();
        if (tr.right > cr.right + 1) bad.push(`${n}: "${t.textContent.slice(0, 30)}" runs out of the card`);
        if (t.scrollWidth > t.clientWidth + 1 && getComputedStyle(t).textOverflow !== 'ellipsis') bad.push(`${n}: "${t.textContent.slice(0, 30)}" is clipped with no ellipsis`); }
      const used = /(\d+) services? use it/.exec(card.querySelector('.users')?.textContent || ''); const sq = card.querySelectorAll('.users .tkids .sq').length;
      if (used && +used[1] > 0 && !sq) bad.push(`${n}: ${used[1]} services use it, no square drawn`); }
    return { n: cards.length, bad }; });
  ok(r.n > 0, `${w} #/offerings: ${r.n} offering cards`);
  ok(!r.bad.length, `${w} #/offerings: every card keeps its text inside${r.bad.length ? ' — ' + r.bad.slice(0, 4).join('; ') : ''}`);
  await c.close(); }
await b.close(); const f = out.filter((x) => x.startsWith('FAIL')); console.log(out.join('\n')); console.log(f.length ? `OFFCARD-LAYOUT FAILS ${f.length}` : 'offcard-layout: ALL PASS'); process.exit(f.length ? 1 : 0);
