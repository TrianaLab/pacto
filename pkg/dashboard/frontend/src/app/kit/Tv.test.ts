// tv(): the reader's open table survives a re-read of the page that draws the figure again (#600 M16 phase 13b-1).
import { describe, expect, it } from 'vitest';
import { createRawSnippet, flushSync, mount, unmount } from 'svelte';
import Tv from './Tv.svelte';

const children = createRawSnippet(() => ({ render: () => '<p>rows</p>' }));
const draw = () => {
  const t = document.createElement('div');
  document.body.appendChild(t);
  const c = mount(Tv, { target: t, props: { n: 64, children } });
  flushSync();
  return { t, c, d: t.querySelector('details')! };
};

describe('Tv', () => {
  it('keeps the open state when the page re-reads and draws it again', () => {
    location.hash = '#/offerings/postgresql';
    const a = draw();
    expect(a.d.open).toBe(false);
    a.d.open = true;
    a.d.dispatchEvent(new Event('toggle'));
    flushSync();
    unmount(a.c); a.t.remove();
    const b = draw();
    expect(b.d.open, 'the remount keeps it open').toBe(true);
    unmount(b.c); b.t.remove();
    location.hash = '#/offerings/bucket';
    const c = draw();
    expect(c.d.open, 'another page opens closed').toBe(false);
    unmount(c.c); c.t.remove();
  });
});
