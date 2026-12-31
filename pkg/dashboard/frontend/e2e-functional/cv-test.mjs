// cv-test (#600 M15f, M16 phase 9): Path to production (#/build/path) as a metro map, read through the page. Each environment is
// one station with its counts; each ladder one line with one dash pattern, highlighted from its legend chip; a station, a gate
// and a ladder zoom with the focus in the address, and every way out of a zoom works (Esc, the corner button, the breadcrumb,
// Back); Build > Advanced searches the blocks and its Code is refused a step twice; axe and detectors at 1440, 1024 and 390
// in both themes.
import * as ENV from './env.mjs';
import { pageKit } from './kit.mjs';
const AxeBuilder = (await import(ENV.NM + '@axe-core/playwright/dist/index.mjs')).default;
const { open, ok, done } = await pageKit();
const p = await open(1440, 1000);
// the words a person reads plus the codes kept for tools on data-code (flow audit B6)
const text = (s) => p.locator(s).first().evaluate((e) => e.textContent + ' ' + [e, ...e.querySelectorAll('[data-code]')].map((x) => x.getAttribute('data-code') || '').join(' ')).then((t) => (t || '').replace(/\s+/g, ' ').trim());
const zoomed = async () => /focus=/.test(await p.hash());
const PATH = '#/build/path';

await p.go(PATH);
ok(/Environments are where services run/.test(await text('#app [data-bk-def]')), 'Path to production opens on its definition line');
const st = await p.$$eval('.mt-map [data-mst]', (S) => S.map((e) => [e.dataset.mst, e.textContent.replace(/\s+/g, ' ').trim()]));
ok(st.length > 1 && new Set(st.map((x) => x[0])).size === st.length && !(await p.locator('.mt-st .mp-tile').count()), `each environment is one station; stations show no tile lists (${st.length})`);
// one figure, one place (5409cbe9a1): a station names itself and the ladders it is on in words; its Stages are counted only
// at their home, never on the map
ok(st.every(([id, t]) => t.startsWith(id) && !/\b\d+ (ladders?|Stages?)\b/.test(t)), `a station shows its name and its ladders, never a count (${st.map((x) => x[1]).join(', ')})`);
const dash = await p.$$eval('.mt-l', (L) => L.map((l) => [...new Set([...l.querySelectorAll('.mt-p')].map((e) => e.getAttribute('stroke-dasharray') || ''))]));
ok(dash.length >= 2 && dash.every((d) => d.length === 1) && dash.length === (await p.locator('.mt-leg .mt-lb').count()), `each ladder is one line with one pattern, one legend chip each (${dash.length})`);
await p.hover('.mt-leg .mt-lb >> nth=0'); await p.waitForTimeout(200);
ok((await p.locator('.mt-l.dim').count()) === dash.length - 1 && (await p.locator('.mt-l.hl').count()) === 1, 'hovering a ladder chip highlights its line, no click needed'); await p.mouse.move(5, 5);
ok(!(await p.locator('.mt-leg [data-mlad], .mt-leg .mt-ovm, .mt-leg .mt-acts').count()), 'the legend has no Open link and no single-item ⋯');

// a station zooms; every way out
const env = st.at(-1)[0];
await p.evaluate(() => localStorage.removeItem('pacto-zoom-hint'));
await p.click(`.mt-map [data-mst="${env}"]`); await p.waitForTimeout(700);
ok((await p.hash()).endsWith(`focus=env:${env}`), `click a station: zoom, the URL says focus=env:${env}`);
const c1 = await text('.mt-card');
ok(/Available here/.test(c1) && /On ladders/.test(c1) && /Gates on the way in/.test(c1) && (await p.locator('.mt-map.z').count()) === 1 && (await p.locator('.mt-map .mt-st.off').count()) >= 1, 'the zoom shows what is available, the ladders and gates, the other stations dimmed');
ok(new RegExp(`Path to production\\s*›\\s*${env}`).test(await text('.mt-crumb')), `breadcrumb: Path to production › ${env}`);
ok(/Click outside or press Esc/.test(await text('.mt-bar')), 'a hint under the breadcrumb on first zoom');
await p.click('.mt-card .mt-close'); await p.waitForTimeout(600); ok(!(await zoomed()), 'the corner button zooms out');
await p.click(`.mt-map [data-mst="${env}"]`); await p.waitForTimeout(700); ok(!(await p.locator('.mt-hint').count()), 'the hint is gone after the first use');
await p.keyboard.press('Escape'); await p.waitForTimeout(600); ok(!(await zoomed()), 'Esc zooms out');
await p.click(`.mt-map [data-mst="${env}"]`); await p.waitForTimeout(700); await p.click('.mt-crumb a:has-text("Path to production")'); await p.waitForTimeout(600);
ok(!(await zoomed()) && (await p.locator('.mt-map:not(.z)').count()) === 1, 'the breadcrumb zooms back to the whole map');
await p.click(`.mt-map [data-mst="${env}"]`); await p.waitForTimeout(700); await p.goBack(); await p.waitForTimeout(700); ok(!(await zoomed()), 'browser Back zooms out');
await p.locator(`.mt-map [data-mst="${st[0][0]}"]`).focus(); await p.keyboard.press('Enter'); await p.waitForTimeout(600);
ok((await p.hash()).endsWith(`focus=env:${st[0][0]}`), 'keyboard: Enter on a station zooms'); await p.keyboard.press('Escape'); await p.waitForTimeout(500);
await p.click('.mt-gate .mt-dia >> nth=0'); await p.waitForTimeout(700);
// what waits at a gate is said in words (changes waiting, nothing waiting): its count lives on its home (one figure, one place)
ok(/changes waiting|nothing waiting/.test(await text('.mt-card')) && /\/gate:/.test(await p.hash()), "a gate marker zooms to the step's gates");
await p.go(PATH); await p.click('.mt-leg .mt-lb >> nth=0'); await p.waitForTimeout(700);
{ const lt = await text('.mt-card'); ok(/focus=ladder:/.test(await p.hash()) && /Steps, in order/.test(lt) && /Gates on the way in/.test(lt) && /Who follows it/.test(lt), 'a ladder chip zooms to the ladder: its steps, gates and who follows it'); }
const lad = decodeURIComponent((await p.hash()).split('focus=')[1]);

// Build > Advanced: the blocks as a searchable list, and the platform map as code
await p.go('#/build/advanced'); await p.fill('[data-mlq]', 'redis'); await p.waitForTimeout(500);
ok((await p.locator('#app .rows li').count()) >= 1 && (await p.$$eval('#app .rows li', (L) => L.every((x) => /redis/i.test(x.textContent)))), 'Advanced lists the blocks, searchable');
await p.go('#/build/advanced'); const src = await p.inputValue('#cv-src');
// the platform map as code, its keys in order (assignments, environments, ladders; a ladder's own keys sorted too)
ok(/(^|\n)environments:\n {2}- name: /.test(src) && /\nladders:\n {2}- [a-z]+:/.test(src), 'Code shows environments and ladders');
const P = src.match(/\n {4}path:\n {6}- ([^\n]+)\n {6}- ([^\n]+)\n/); const errs = async (edit) => { await p.fill('#cv-src', edit); await p.waitForTimeout(700); await p.waitForFunction(() => !/Checking/.test(document.querySelector('#cv-errs')?.textContent || ''), null, { timeout: 15000 }).catch(() => {}); return text('#cv-errs'); };
const into = P && (await errs(src.replace(P[0], `\n    path:\n      - ${P[1]}\n      - ${P[1]}\n`)));
ok(/✕ .*EnvironmentSelfUpstream/.test(into), `Code: a step into itself is EnvironmentSelfUpstream (${into})`);
const back = P && (await errs(src.replace(P[0], `\n    path:\n      - ${P[1]}\n      - ${P[2]}\n      - ${P[1]}\n`)));
ok(/✕ .*LadderCycle/.test(back), `Code: a step twice is LadderCycle (${back})`);
await p.go(PATH);
ok(!/\b(input|output|connect|wire)s?\b/i.test(await p.evaluate(() => document.querySelector('.metro').innerText)), 'copy says available in / bundles / needs, never input, output, connect or wire');

// axe and detectors
for (const theme of ['light', 'dark']) for (const [w, h] of [[1440, 1000], [1024, 800], [390, 844]]) {
  const q = await open(w, h, theme);
  for (const [nm, r] of [['map', PATH], ['station', `${PATH}?focus=env:${env}`], ['ladder', `${PATH}?focus=${encodeURIComponent(lad)}`], ['advanced', '#/build/advanced']]) {
    await q.go(r);
    const ax = await new AxeBuilder({ page: q }).include('main').analyze(); ok(!ax.violations.length, `${theme} ${w} ${nm}: axe ${ax.violations.map((v) => v.id + ' ' + v.nodes[0].target).join(',') || 0}`);
    const f = await q.evaluate(() => window.__vqa()); ok(!f.length, `${theme} ${w} ${nm}: detectors ${f.length} ${f.slice(0, 3).map((x) => x.cat + ' ' + x.el + ' ' + (x.msg || '')).join(' | ')}`);
  }
  await q.context().close();
}
await done('cv-test');
