// U28 (unified audit round 1): every builder box and every level of an offering's How it is built says what its level
// changes in plain words and steps down one level in place, with the way back on the breadcrumb.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import StepDown, { stepDownSaid } from './StepDown.svelte';
import BuildLevel from './BuildLevel.svelte';
import { stepDownHref, stepDownCrumb, levelOfPath, levelName } from './kit.ts';
import { BUILD_LEVELS } from './vocab.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

it('a box says what its level changes, offers How is this made? and what the level below changes, with no level number', () => {
  const href = stepDownHref('postgresql', '#/services/pay?edit=1&env=test', 'pay');
  app = mount(StepDown, { target: document.body, props: { n: 1, what: 'postgresql', href } }); flushSync();
  const p = document.querySelector('[data-cb-stepdown="1"]')!;
  expect(p.textContent).toBe(`The service: ${BUILD_LEVELS[0][1]}. How is this made? One level down, the offering: ${BUILD_LEVELS[1][1]}. Open the offering`);
  expect(p.lastElementChild!.matches('[data-cb-stepdown-go]'), 'R18-16: the button follows the sentence, never inside it').toBe(true);
  expect(p.textContent).not.toMatch(/Level \d/);
  const a = p.querySelector<HTMLAnchorElement>('[data-cb-stepdown-go]')!;
  expect(a.getAttribute('href')).toBe('#/build/offer/postgresql?tab=built&back=%23%2Fservices%2Fpay%3Fedit%3D1%26env%3Dtest&from=pay');
  expect(a.getAttribute('aria-describedby')).toBe('cb-stepdown-1');
});

it('each level below the offering is a screen of its own, its address naming it, and the deepest has no step down (W3 P3)', () => {
  const pathOf = (h: string) => h.slice(1).split('?')[0];
  for (const [n, tail] of [[3, '/interface'], [4, '/adapter'], [5, '/producer']] as const) {
    const h = stepDownHref('pg', '#/services/pay?edit=1', 'pay', n);
    expect(pathOf(h), `level ${n}`).toBe(`/build/offer/pg${tail}`);
    expect(levelOfPath(pathOf(h)).lv).toBe(n);
  }
  expect(levelOfPath(pathOf(stepDownHref('pg', '', '', 4, 'cloudnativepg')))).toEqual({ lv: 4, adapter: 'cloudnativepg' });
  expect(stepDownHref('pg', '', '', 9)).toBe('#/build/offer/pg/producer');
  expect(levelOfPath('/build/offer/pg')).toEqual({ lv: 2, adapter: '' });
  expect(levelOfPath('/build/offer/pg/nope')).toEqual({ lv: 2, adapter: '' });
  app = mount(StepDown, { target: document.body, props: { n: 5, what: '' } }); flushSync();
  expect(document.querySelector('[data-cb-stepdown="5"]')!.textContent).toBe(`The producer and scope: ${BUILD_LEVELS[4][1]}. The deepest level.`);
  expect(document.querySelector('[data-cb-stepdown-go]')).toBeNull();
});

it('the trail runs from the service stepped down from, through the offering, to the level shown, each earlier level a link back', () => {
  const q = (n: number) => new URLSearchParams(stepDownHref('postgresql', '#/services/pay?edit=1', 'pay', n).split('?')[1]);
  expect(stepDownCrumb(q(2))).toEqual([['pay', '#/services/pay'], ['Edit', '#/services/pay?edit=1']]);
  expect(stepDownCrumb(q(2), 'postgresql')).toEqual([['pay', '#/services/pay'], ['Edit', '#/services/pay?edit=1'], ['postgresql', '']]);
  expect(stepDownCrumb(q(4), 'postgresql', 4, 'cloudnativepg').at(-1), 'an adapter screen ends on the adapter it shows').toEqual(['cloudnativepg', '']);
  expect(stepDownCrumb(q(5), 'postgresql', 5)).toEqual([['pay', '#/services/pay'], ['Edit', '#/services/pay?edit=1'],
    ['postgresql', stepDownHref('postgresql', '#/services/pay?edit=1', 'pay', 2)], [levelName(3), stepDownHref('postgresql', '#/services/pay?edit=1', 'pay', 3)],
    [levelName(4), stepDownHref('postgresql', '#/services/pay?edit=1', 'pay', 4)], ['Producer and scope', '']]);
  // R5-26: from the new service's builder the trail is that builder, named after the service
  expect(stepDownCrumb(new URLSearchParams(stepDownHref('pg', '#/build/service?gp=x', 'pay').split('?')[1]))).toEqual([['pay', '#/build/service?gp=x']]);
  // only an address inside the app leads back, and a page reached from the catalog leads back there
  expect(stepDownCrumb(new URLSearchParams('back=https://evil.example&from=pay'))).toEqual([['The catalog', '#/build/catalog']]);
  expect(stepDownCrumb(new URLSearchParams('back=https://evil.example&from=pay'), 'pg', 3)).toEqual([['The catalog', '#/build/catalog'], ['pg', '#/build/offer/pg?tab=built'], ['Interface', '']]);
  expect(stepDownCrumb(new URLSearchParams(''))).toEqual([['The catalog', '#/build/catalog']]);
});

it('a block a service uses says what this screen sets, never that it is the service', () => {
  app = mount(StepDown, { target: document.body, props: { n: 1, what: 'postgresql', href: '#/x', lead: 'Here you set how pay uses postgresql.' } }); flushSync();
  expect(document.querySelector('[data-cb-stepdown]')!.textContent).toBe(`Here you set how pay uses postgresql. How is this made? One level down, the offering: ${BUILD_LEVELS[1][1]}. Open the offering`);
});

it('a service box says where to step down from, with no link of its own', () => {
  app = mount(StepDown, { target: document.body, props: { n: 1, what: 'pay' } }); flushSync();
  expect(document.querySelector('[data-cb-stepdown]')!.textContent).toBe(`The service: ${BUILD_LEVELS[0][1]}. How is this made? Select a block pay uses: one level down, the offering: ${BUILD_LEVELS[1][1]}.`);
  expect(document.querySelector('[data-cb-stepdown-go]')).toBeNull();
});

it('the breadcrumb tag names the level in plain words, never a number or What is a level?', () => {
  for (const n of [1, 2, 3, 4, 5] as const) {
    app = mount(BuildLevel, { target: document.body, props: { n } }); flushSync();
    expect(document.querySelector(`[data-bk-level="${n}"]`)!.textContent).toBe(`Here: the ${BUILD_LEVELS[n - 1][0]}`);
    unmount(app); app = undefined;
  }
  app = mount(BuildLevel, { target: document.body, props: { n: 'platform' } }); flushSync();
  expect(document.querySelector('[data-bk-level]')!.textContent).toBe('Here: the platform');
  expect(document.querySelector('details, summary')).toBeNull();
});

// R18-19 detector: a door's own list page (the catalog) names no level: "Here: the offering" only where one object is shown
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
it('no list page of a Build door claims a level of one object', () => {
  const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : p.endsWith('.svelte') ? [p] : []; });
  const bad: string[] = [];
  for (const f of files('src/app')) for (const m of readFileSync(f, 'utf8').matchAll(/<Crumb parts=\{(.*?)\} level=\{(.*?)\} \/>/g)) {
    // the trail ends at the door itself ([door.t]): a list of many objects, so its level is none (or the plane)
    if (/\[door\.t\]\]$/.test(m[1].trim()) && /(?:^|:\s*)[2-5]\s*$/.test(m[2].trim())) bad.push(`${f}: ${m[0].slice(0, 120)}`);
  }
  expect(bad).toEqual([]);
});

// RC26 (audit r3 W22) detector: every screen's level comes from the one level record. A Crumb's level is a level number,
// the platform or a LEVEL_OF kind, and a golden path names itself a golden path, never "the offering".
import { LEVEL_OF } from './BuildLevel.svelte';
it('declares every screen\'s level from the one record, a golden path as a golden path', () => {
  app = mount(BuildLevel, { target: document.body, props: { n: 'golden-path' } }); flushSync();
  expect(document.querySelector('[data-bk-level="2"]')!.textContent).toBe('Here: the golden path');
  const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : p.endsWith('.svelte') ? [p] : []; });
  const bad: string[] = [];
  for (const f of files('src/app')) {
    const src = readFileSync(f, 'utf8');
    for (const m of src.matchAll(/<Crumb [^>]*?level=(?:"([^"]+)"|\{([^}]+)\})/g)) {
      for (const lit of [m[1], ...[...(m[2]?.matchAll(/[?:]\s*'([^']+)'/g) ?? [])].map((x) => x[1])].filter(Boolean) as string[]) if (lit !== 'platform' && !(lit in LEVEL_OF)) bad.push(`${f}: ${lit}`);
      if (/golden/i.test(f) && /level=\{[^}]*\b2\b/.test(m[0])) bad.push(`${f}: a golden path declared as level 2 by number`);
    }
  }
  expect(bad).toEqual([]);
});

// audit r3 W18 detector: one definition of a golden path. No page defines it in its own words: a sentence that starts
// "A golden path is" lives in GP_IS alone.
it('defines a golden path once, in GP_IS', () => {
  const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : /\.(svelte|ts)$/.test(p) && !p.endsWith('.test.ts') ? [p] : []; });
  const bad = files('src/app').filter((f) => !f.endsWith('arrives/arrives.ts') && /['">]A golden path is /.test(readFileSync(f, 'utf8')));
  expect(bad).toEqual([]);
});

// R12-33 (RC90) property: every level says the one How is this made? sentence, naming what the next level changes, with
// or without a link of its own, and the deepest level says it is the deepest; a mounted StepDown draws exactly that
it('every level says How is this made? with what the next level changes, from the one level record', () => {
  for (let n = 1; n <= BUILD_LEVELS.length; n++) for (const link of [true, false]) {
    const said = stepDownSaid(n, 'pay', link);
    if (n === BUILD_LEVELS.length) { expect(said).toBe('The deepest level.'); continue; }
    expect(said, `level ${n}`).toMatch(/^How is this made\? /);
    expect(said, `level ${n} names the next level's change`).toContain(`the ${BUILD_LEVELS[n][0]}: ${BUILD_LEVELS[n][1]}.`);
    app = mount(StepDown, { target: document.body, props: { n, what: 'pay', href: link ? '#/x' : '' } }); flushSync();
    expect(document.querySelectorAll('[data-cb-stepdown]').length).toBe(1);
    expect(document.querySelector('[data-cb-stepdown-said]')!.textContent).toBe(said);
    unmount(app); app = undefined;
  }
});
