// R7-10 (RC52): every focus token a door writes is a kind its page registers and opens. Both "add a gate" doors (Build's
// goal and the palette's "Add a gate on a step") wrote focus=new:gate, which Path to production read as an environment
// called gate. This walks every door that carries a focus onto a metro page.
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { FOCUS_TOKENS, focusKind, badFocus } from './router.ts';
import { BUILD_GOALS } from './kit/vocab.ts';
import { PAL_ACTIONS } from './palette.ts';
import { ENTITY } from './kit/entities.ts';

const pathOf = (h: string) => h.replace(/^#/, '').split('?')[0];
const focusOf = (h: string) => new URLSearchParams(h.split('?')[1] ?? '').get('focus');
const doors = (): string[] => [...Object.values(BUILD_GOALS).map((g) => g[1]), ...PAL_ACTIONS.map((a) => a.h), ...Object.values(ENTITY).flatMap((e) => (e.create ? [e.create[0]] : []))].filter((h) => h.startsWith('#/'));

describe('R7-10: one focus parser per metro page', () => {
  it('every door that carries a focus onto a metro page writes a kind that page registers', () => {
    const bad = doors().filter((h) => FOCUS_TOKENS[pathOf(h)] && focusOf(h) && !FOCUS_TOKENS[pathOf(h)].includes(focusKind(focusOf(h)!)));
    expect(bad).toEqual([]);
    expect(doors().filter((h) => focusOf(h) === 'new:gate').length, 'the add-a-gate doors are walked').toBeGreaterThan(0);
  });
  it('every new:<kind> form Path to production registers, it opens', () => {
    const src = readFileSync(join(__dirname, 'views/arrives/BuildPath.svelte'), 'utf8');
    for (const k of FOCUS_TOKENS['/build/path'].filter((x) => x.startsWith('new:'))) expect(src, k).toContain(`f.a === '${k}'`);
  });
  it('a token of a kind the page does not open is refused, a registered one is not', () => {
    for (const [path, kinds] of Object.entries(FOCUS_TOKENS)) {
      expect(badFocus(path, new URLSearchParams({ focus: 'bogus:x' })), path).toBe(kinds.join(', '));
      expect(badFocus(path, new URLSearchParams({ focus: 'new:bogus' })), path).not.toBeNull();
      for (const k of kinds) expect(badFocus(path, new URLSearchParams({ focus: k.startsWith('new:') ? k : `${k}:x` })), `${path} ${k}`).toBeNull();
    }
    expect(focusKind('env:prod/gate:a:b>c')).toBe('env');
    expect(badFocus('/sources', new URLSearchParams({ focus: 'src:k8s' })), 'a page with no registry').toBeNull();
  });
});
