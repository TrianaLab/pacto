// R11-13 (RC67): the slots a golden path leaves open are the declared ones the draft has not filled; and a drawing of the
// services it created counts the rows the read did not send into its one +N more, in 3D and in 2D alike
import { it, expect } from 'vitest';
import { openSlots, slotName } from './catalog.ts';
import { focusScene } from '../../iso/scenes.ts';

it('open slots skip what the draft holds, by name, offering or policy reference', () => {
  expect(slotName('oci://ghcr.io/acme/policies/http-standards:1.2@sha256:ab')).toBe('http-standards');
  const filled = [{ name: 'database', offering: 'postgresql' }, { name: 'http-standards', policy: 'oci://r/p/http-standards:1' }];
  expect(openSlots(['database', 'http-standards'], filled)).toEqual([]);
  expect(openSlots(['database', 'cache'], filled)).toEqual(['cache']);
  expect(openSlots(['cache', 'cache'], [])).toEqual(['cache']);
});

it('a side of 7 drawn with 23 more unsent reads +24 more beside six', () => {
  const right = [...Array.from({ length: 7 }, (_, i) => ({ label: `svc-${i}` })), { label: '+23 more', more: true }];
  const s = focusScene({ center: { label: 'http-service' }, right, rt: 'Created from it' } as never);
  const more = s.nodes.filter((n) => /^\+\d+ more$/.test(n.name));
  expect(more.map((n) => n.name)).toEqual(['+24 more']);
  expect(s.nodes.filter((n) => n.name.startsWith('svc-'))).toHaveLength(6);
});

// R11-36: a plate's short line cut to fit says so with an ellipsis
import { klOf } from '../../iso/scenes.ts';
it('a cut plate line ends with an ellipsis; a short one is whole', () => {
  expect(klOf('exception · never safe to deploy before the vendor patch lands')).toMatch(/…$/);
  expect(klOf('exception · never safe to deploy before the vendor patch lands').length).toBeLessThanOrEqual(30);
  expect(klOf('team payments')).toBe('team payments');
});
