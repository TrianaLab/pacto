// cv-test on the real build (#600 M15f): Build's platform map as a metro map, read through the page instead of the mockup's
// model (mGet, M_SEL, cvRender). Each environment is one station with its counts; each ladder one line with one dash
// pattern, highlighted from its legend chip; a station, a gate and a ladder zoom with the focus in the address, and every way
// out of a zoom works (Esc, the corner button, the breadcrumb, Back); List searches the blocks; Code marks the focused item
// and the kernel refuses a step twice; axe and detectors at 1440, 1024 and 390 in both themes. Drag and drop and the
// mockup's seed (staging, regulated, public-web) are the approved HTML's, checked there only.
import * as ENV from './env.mjs';
import { realKit } from './real.mjs';
const AxeBuilder = (await import(ENV.NM + '@axe-core/playwright/dist/index.mjs')).default;
const { open, ok, done } = await realKit();
const p = await open(1440, 1000);
const text = (s) => p.locator(s).first().textContent().then((t) => (t || '').replace(/\s+/g, ' ').trim());
const zoomed = async () => /focus=/.test(await p.hash());

await p.go('#/build');
ok(!(await p.locator('#app .bgrid, #app .reg-card').count()) && /How it works/.test(await text('#app .bk-how')) && (await p.locator('.selfm.compact').count()) === 1, 'less on screen: no Published blocks grid, no registry cards, self-governance in one line');
const st = await p.$$eval('.mt-map [data-mst]', (S) => S.map((e) => [e.dataset.mst, e.textContent.replace(/\s+/g, ' ').trim()]));
ok(st.length > 1 && new Set(st.map((x) => x[0])).size === st.length && !(await p.locator('.mt-st .mp-tile').count()), `each environment is one station; stations show no tile lists (${st.length})`);
ok(st.every(([, t]) => /\d+ offerings? · \d+ ladders?$/.test(t)), `a station shows only its name and counts (${st[0]?.[1]})`);
const dash = await p.$$eval('.mt-l', (L) => L.map((l) => [...new Set([...l.querySelectorAll('.mt-p')].map((e) => e.getAttribute('stroke-dasharray') || ''))]));
ok(dash.length >= 2 && dash.every((d) => d.length === 1) && dash.length === (await p.locator('.mt-leg .mt-lb').count()), `each ladder is one line with one pattern, one legend chip each (${dash.length})`);
ok(!(await p.locator('#cvb .cv-side:visible').count()) && (await p.locator('.cvp-d[open]').count()) === 2, 'no right sidebar until something is selected; palette groups collapsed except two');
await p.hover('.mt-leg .mt-lb >> nth=0'); await p.waitForTimeout(200);
ok((await p.locator('.mt-l.dim').count()) === dash.length - 1 && (await p.locator('.mt-l.hl').count()) === 1, 'hovering a ladder chip highlights its line, no click needed'); await p.mouse.move(5, 5);
ok(!(await p.locator('.mt-leg [data-mlad], .mt-leg .mt-ovm, .mt-leg .mt-acts').count()), 'the legend has no Open link and no single-item ⋯');

// a station zooms; every way out
const env = st.at(-1)[0];
await p.evaluate(() => localStorage.removeItem('pacto-zoom-hint'));
await p.click(`.mt-map [data-mst="${env}"]`); await p.waitForTimeout(700);
ok((await p.hash()).endsWith(`focus=env:${env}`) && (await p.evaluate(() => document.activeElement?.id)) === 'mtc-h', `click a station: zoom, the URL says focus=env:${env} and focus lands on its heading`);
const c1 = await text('.mt-card');
ok(/Available here/.test(c1) && /Ladders through it/.test(c1) && /Gates on the way in/.test(c1) && (await p.locator('.mt-map.z').count()) === 1 && (await p.locator('.mt-map .mt-st.off').count()) >= 1, 'the zoom shows what is available, the ladders and gates, the other stations dimmed');
ok(new RegExp(`Platform\\s*›\\s*${env}`).test(await text('.mt-crumb')), `breadcrumb: Platform › ${env}`);
ok(/Click outside or press Esc/.test(await text('.mt-bar')), 'a hint under the breadcrumb on first zoom');
await p.click('.mt-card .mt-close'); await p.waitForTimeout(600); ok(!(await zoomed()), 'the corner button zooms out');
await p.click(`.mt-map [data-mst="${env}"]`); await p.waitForTimeout(700); ok(!(await p.locator('.mt-hint').count()), 'the hint is gone after the first use');
await p.keyboard.press('Escape'); await p.waitForTimeout(600); ok(!(await zoomed()), 'Esc zooms out');
await p.click(`.mt-map [data-mst="${env}"]`); await p.waitForTimeout(700); await p.click('.mt-crumb a:has-text("Platform")'); await p.waitForTimeout(600);
ok(!(await zoomed()) && (await p.locator('.mt-map:not(.z)').count()) === 1, 'the breadcrumb zooms back to the whole map');
await p.click(`.mt-map [data-mst="${env}"]`); await p.waitForTimeout(700); await p.goBack(); await p.waitForTimeout(700); ok(!(await zoomed()), 'browser Back zooms out');
await p.locator(`.mt-map [data-mst="${st[0][0]}"]`).focus(); await p.keyboard.press('Enter'); await p.waitForTimeout(600);
ok((await p.hash()).endsWith(`focus=env:${st[0][0]}`) && (await p.evaluate(() => document.activeElement?.id)) === 'mtc-h', 'keyboard: Enter on a station zooms and lands on its heading'); await p.keyboard.press('Escape'); await p.waitForTimeout(500);
await p.click('.mt-gate >> nth=0'); await p.waitForTimeout(700);
ok(/would hold \d+/.test(await text('.mt-card')) && /\/gate:/.test(await p.hash()), "a gate marker zooms to the gate's settings");
await p.go('#/build'); await p.click('.mt-leg .mt-lb >> nth=0'); await p.waitForTimeout(700);
{ const lt = await text('.mt-card'); ok(/focus=ladder:/.test(await p.hash()) && /Steps, in order/.test(lt) && /Gates on the way in/.test(lt) && /Who follows it/.test(lt) && (await p.locator('.mt-card .btn', { hasText: 'Retire' }).count()) === 1 && (await p.locator('.mt-card .btn', { hasText: 'Delete' }).count()) >= 1, 'a ladder chip zooms to the ladder: steps, gates, who follows it, Retire and Delete'); }
const lad = decodeURIComponent((await p.hash()).split('focus=')[1]);

// List and Code
await p.go('#/build'); await p.click('#cvb [data-mlist="1"]'); await p.waitForTimeout(400); await p.fill('[data-mlq]', 'redis'); await p.waitForTimeout(500);
ok((await p.locator('.mt-listv .rows li').count()) >= 1 && (await p.$$eval('.mt-listv .rows li', (L) => L.every((x) => /redis/.test(x.textContent)))), 'List shows the blocks as a searchable list');
await p.go(`#/build?focus=env:${env}&mode=code`);
ok((await p.locator('.cv-hl .cl.foc').count()) === 2 && new RegExp(`${env} is highlighted`).test(await text('#cvc-h')), 'Code reflects the focused environment');
await p.go(`#/build?focus=${encodeURIComponent(lad)}&mode=code`);
ok((await p.locator('.cv-hl .cl.foc').count()) === 2 && / is highlighted/.test(await text('#cvc-h')), 'Code reflects the focused ladder');
await p.go('#/build?mode=code'); const src = await p.inputValue('#cv-src');
ok(/^environments:\n {2}- name: /.test(src) && /\nladders:\n {2}- name: /.test(src), 'Code shows environments, ladders and offerings');
const P = src.match(/\n {4}path:\n {6}- ([^\n]+)\n {6}- ([^\n]+)\n/); const errs = async (edit) => { await p.fill('#cv-src', edit); await p.waitForTimeout(700); await p.waitForFunction(() => !/Checking/.test(document.querySelector('#cv-errs')?.textContent || ''), null, { timeout: 15000 }).catch(() => {}); return text('#cv-errs'); };
const into = P && (await errs(src.replace(P[0], `\n    path:\n      - ${P[1]}\n      - ${P[1]}\n`)));
ok(/✕ EnvironmentSelfUpstream/.test(into), `Code: a step into itself is EnvironmentSelfUpstream (${into})`);
const back = P && (await errs(src.replace(P[0], `\n    path:\n      - ${P[1]}\n      - ${P[2]}\n      - ${P[1]}\n`)));
ok(/✕ LadderCycle/.test(back), `Code: a step twice is LadderCycle (${back})`);
await p.go('#/build');
ok(!/\b(input|output|connect|wire)s?\b/i.test(await p.evaluate(() => document.querySelector('#cvb').innerText)), 'copy says available in / bundles / needs, never input, output, connect or wire');

// axe and detectors
for (const theme of ['light', 'dark']) for (const [w, h] of [[1440, 1000], [1024, 800], [390, 844]]) {
  const q = await open(w, h, theme);
  for (const [nm, r] of [['map', '#/build'], ['station', `#/build?focus=env:${env}`], ['ladder', `#/build?focus=${encodeURIComponent(lad)}`], ['code', '#/build?mode=code']]) {
    await q.go(r);
    const ax = await new AxeBuilder({ page: q }).include('#cvb').analyze(); ok(!ax.violations.length, `${theme} ${w} ${nm}: axe ${ax.violations.map((v) => v.id + ' ' + v.nodes[0].target).join(',') || 0}`);
    const f = await q.evaluate(() => window.__vqa()); ok(!f.length, `${theme} ${w} ${nm}: detectors ${f.length} ${f.slice(0, 3).map((x) => x.cat + ' ' + x.el + ' ' + (x.msg || '')).join(' | ')}`);
  }
  await q.context().close();
}
await done('cv-test');
