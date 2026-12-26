// R13-20 (RC39): a dialog's first required control opens in view, above its sticky foot (the Approve tick box sat under it)
import { it, expect } from 'vitest';
import { requiredShift } from './Dialog.svelte';

const box = (top: number, h: number) => ({ top, bottom: top + h, height: h, left: 0, right: 100, width: 100, x: 0, y: top, toJSON: () => ({}) }) as DOMRect;
function dlg(reqTop: number | null, footH = 60) {
  const el = document.createElement('div');
  el.getBoundingClientRect = () => box(0, 600);
  if (reqTop != null) { const r = document.createElement('input'); r.required = true; r.getBoundingClientRect = () => box(reqTop, 20); el.append(r); }
  const f = document.createElement('p'); f.className = 'actions'; f.getBoundingClientRect = () => box(600 - footH, footH); el.append(f);
  return el;
}
it('scrolls a required control hidden under the sticky foot just into view', () => {
  expect(requiredShift(dlg(560))).toBe(560 + 20 - 540 + 12);
});
it('leaves a dialog whose required control is in view, or that has none, at its top', () => {
  expect(requiredShift(dlg(100))).toBe(0);
  expect(requiredShift(dlg(null))).toBe(0);
});
it('never scrolls the control above the top of the dialog', () => {
  expect(requiredShift(dlg(2000))).toBeLessThanOrEqual(2000 - 12);
});
