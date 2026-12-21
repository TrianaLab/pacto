// U28 (unified audit round 1): every builder box names its level and steps down to how it is made, with the way back.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import StepDown from './StepDown.svelte';
import { stepDownHref, stepDownCrumb } from '../../kit/kit.ts';
import { BUILD_LEVELS } from '../../kit/vocab.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

it('a box names its level, the step down and what the level below changes, from the one level table', () => {
  const href = stepDownHref('postgresql', '#/services/pay?edit=1&env=test', 'pay');
  app = mount(StepDown, { target: document.body, props: { n: 1, what: 'postgresql', href } }); flushSync();
  const p = document.querySelector('[data-cb-stepdown="1"]')!;
  expect(p.textContent).toBe(`Level 1: service. How is postgresql made? One level down, the offering: ${BUILD_LEVELS[1][1]}.`);
  const a = p.querySelector<HTMLAnchorElement>('[data-cb-stepdown-go]')!;
  expect(a.getAttribute('href')).toBe('#/build/offer/postgresql?tab=built&back=%23%2Fservices%2Fpay%3Fedit%3D1%26env%3Dtest&from=pay');
});

it('the page one level down draws the breadcrumb back to the builder, and only to an address inside the app', () => {
  const q = new URLSearchParams(stepDownHref('postgresql', '#/services/pay?edit=1', 'pay').split('?')[1]);
  expect(stepDownCrumb(q)).toEqual([['A service', '#/build/service'], ['pay', '#/services/pay?edit=1']]);
  expect(stepDownCrumb(new URLSearchParams('back=https://evil.example&from=pay'))).toEqual([['The catalog', '#/build/catalog']]);
  expect(stepDownCrumb(new URLSearchParams(''))).toEqual([['The catalog', '#/build/catalog']]);
});

it('a service box says where to step down from, with no link of its own', () => {
  app = mount(StepDown, { target: document.body, props: { n: 1, what: 'pay' } }); flushSync();
  expect(document.querySelector('[data-cb-stepdown]')!.textContent).toBe('Level 1: service. Select a block pay uses to see how it is made.');
  expect(document.querySelector('[data-cb-stepdown-go]')).toBeNull();
});
