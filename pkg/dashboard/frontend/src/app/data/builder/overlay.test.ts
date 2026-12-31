// D2 (#706 4.2): the overlay's one shape. Property: for generated narrowings over generated dotted keys, what overlayDoc
// writes narrowsOf reads back, and overlayEdit sets each scope that narrows and drops (null) each one cleared since.
import { it, expect } from 'vitest';
import { overlayDoc, narrowsOf, overlayEdit, overlayAt, typedAs, type Narrows, type OverlaySet } from './overlay.ts';

let seed = 42; const r = () => ((seed = (seed * 1103515245 + 12345) % 2 ** 31) / 2 ** 31);
const pick = <T,>(a: T[]) => a[Math.floor(r() * a.length)];
const gen = (): Narrows => Object.fromEntries(Array.from({ length: 1 + Math.floor(r() * 6) }, (_, i) => {
  const k = r() < 0.3 ? `group${i}.field${i}` : `field${i}`;
  const n = pick([{ default: Math.floor(r() * 100) }, { min: 1, max: 1 + Math.floor(r() * 500) }, { values: ['daily', 'weekly'] }, { longest: 63 }, { default: 'x', hidden: true }]);
  return [k, n];
}));

it('property: overlayDoc and narrowsOf are inverses for every generated set of narrowings', () => {
  for (let i = 0; i < 500; i++) { const n = gen(); expect(narrowsOf(overlayDoc(n)), JSON.stringify(n)).toEqual(n); }
});

it('property: overlayEdit sets every scope that narrows, drops each cleared one and leaves untouched scopes out', () => {
  for (let i = 0; i < 300; i++) {
    const was: OverlaySet = { all: gen(), env: { prod: gen() } }, now: OverlaySet = { all: r() < 0.5 ? {} : gen(), env: r() < 0.5 ? {} : { prod: gen(), dev: gen() } };
    const e = overlayEdit(now, was);
    expect(e.overlay, 'the overlay set once').toEqual(Object.keys(now.all).length ? overlayDoc(now.all) : null);
    expect(e['adapters.prod.overlay']).toEqual(now.env.prod ? overlayDoc(now.env.prod) : null);
    if (now.env.dev) expect(e['adapters.dev.overlay']).toEqual(overlayDoc(now.env.dev));
  }
  expect(overlayEdit({ all: {}, env: {} }), 'a new offering sets nothing it does not narrow').toEqual({});
});

it('writes the schema keywords the plan judges: default, minimum, maximum, maxLength, enum and x-pacto-hidden', () => {
  expect(overlayDoc({ 'backup.retentionDays': { default: 14, max: 35 }, size: { min: 1, longest: 9, values: ['s'], hidden: true } })).toEqual({ properties: {
    backup: { properties: { retentionDays: { default: 14, maximum: 35 } } }, size: { minimum: 1, maxLength: 9, enum: ['s'], 'x-pacto-hidden': true } } });
});

it('names the field and environment of an overlay refusal, and types what a person typed by the field', () => {
  expect(overlayAt('overlay.properties.storageGi.maximum')).toEqual({ env: '', field: 'storageGi' });
  expect(overlayAt('adapters.prod.overlay.properties.backup.properties.retentionDays')).toEqual({ env: 'prod', field: 'backup.retentionDays' });
  expect(overlayAt('adapters.prod.ref')).toBeNull();
  expect(typedAs('integer', '20')).toBe(20);
  expect(typedAs('boolean', 'true')).toBe(true);
  expect(typedAs('string', ' daily ')).toBe('daily');
  expect(typedAs('integer', '')).toBeUndefined();
});
