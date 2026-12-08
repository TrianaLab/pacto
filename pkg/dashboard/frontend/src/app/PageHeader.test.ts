import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import PageHeader from './PageHeader.svelte';

const html = (s: string) => createRawSnippet(() => ({ render: () => s }));

describe('PageHeader', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

  it('draws every header the pages used to write inline: a lead, a version in the title, a tail after the as-of and a second action group', () => {
    app = mount(PageHeader, { target: document.body, props: {
      title: 'payments', asOf: '2026-12-08T10:00:00Z', hId: 'title', focusable: true,
      lead: html('<span class="av">P</span>'), heading: html('<span class="ver2">2.0.0</span>'), tail: html('<span class="t"> · 3 of 4 sources</span>'),
      actions: html('<a class="btn" href="#/x">X</a>'), actions2: html('<a class="btn" href="#/welcome">W</a>'),
    } });
    flushSync();
    const ph = document.querySelector('.ph')!;
    expect(ph.firstElementChild?.className).toBe('av');
    const h = ph.querySelector('h1')!;
    expect(h.id).toBe('title');
    expect(h.getAttribute('tabindex')).toBe('-1');
    expect(h.querySelector('.ver2')?.textContent).toBe('2.0.0');
    expect(ph.querySelector('.asof .asoflbl')?.textContent).toMatch(/^as of /);
    expect(ph.querySelector('.asof')?.lastElementChild?.className).toBe('t');
    expect([...ph.querySelectorAll('.ph-actions')].map((g) => g.textContent)).toEqual(['X', 'W']);
  });

  it('leaves the title unfocusable and draws no empty action group by default', () => {
    app = mount(PageHeader, { target: document.body, props: { title: 'Home' } });
    flushSync();
    expect(document.querySelector('h1')?.hasAttribute('tabindex')).toBe(false);
    expect(document.querySelector('.ph-actions')).toBeNull();
  });
});
