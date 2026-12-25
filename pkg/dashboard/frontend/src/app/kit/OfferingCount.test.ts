// cold test 15 M15 and 16 M13, R6-04 (RC12): Offerings and the catalog say one count sentence over the served figures, with
// the unit and the scope; under a filter it counts what the filter keeps and names it. Each number is a FactFig.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import OfferingCount from './OfferingCount.svelte';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; });
const F = (total: number) => ({ key: 'offerings.declared', total, known: true, rows: [], unit: 'offering', scope: {}, asOf: '' }) as never;
const said = (props: Record<string, unknown>) => { const d = document.createElement('p'); document.body.append(d); apps.push(mount(OfferingCount, { target: d, props: props as never })); flushSync(); return d.textContent?.replace(/\s+/g, ' ').trim(); };

it('counts every offering and the ones the reader may add, in one sentence both pages show', () => {
  expect(said({ all: F(25), mine: F(18) })).toBe('You can add 18 of the 25 offerings the platform offers to your services; the rest are under Not available to you.');
  expect(said({ all: F(25), mine: F(18), here: false }), 'a page without the fold says where it is').toBe('You can add 18 of the 25 offerings the platform offers to your services; the rest are under Not available to you on Offerings.');
  expect(said({ all: F(2), mine: F(2) })).toBe('You can add all 2 offerings the platform offers to your services.');
  expect(said({ all: F(1), mine: F(1) })).toBe('You can add the one offering the platform offers to your services.');
  expect(said({ all: F(0), mine: F(0) })).toBe('The platform offers nothing to add to a service yet.');
  expect(said({ all: null, mine: F(1) }), 'still read').toBe('…');
});
it('under a filter it says what the filter keeps, and names the filter', () => {
  expect(said({ all: F(2), mine: F(1), label: 'cache' })).toBe('In cache, you can add 1 of the 2 offerings the platform offers; the rest are under Not available to you.');
  expect(said({ all: F(0), mine: F(0), label: 'cache' })).toBe('The platform offers nothing in cache yet.');
});
