// CardList (#600 Decision 18): real items as cards, grouped, paged on the server,
// filtered through the URL and virtualized past 200 cards.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
// @ts-expect-error — Svelte components have no declaration files
import CardList from './CardList.svelte';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });
type Item = { name: string; domain: string };
const card = createRawSnippet((it: () => Item) => ({ render: () => `<a href="#/fleet/services/${it().name}">${it().name}</a>` }));
const items = (n: number, domains = ['billing', 'orders']): Item[] => Array.from({ length: n }, (_, i) => ({ name: `svc-${i}`, domain: domains[i % domains.length] }));
const render = (props: Record<string, unknown>) => {
  app = mount(CardList, { target: document.body, props: { key: (x: Item) => x.name, card, label: 'Services', noun: 'services', ...props } as never });
  flushSync();
  return document.body.querySelector('[data-testid="card-list"]') as HTMLElement;
};

describe('CardList', () => {
  it('draws one card per item, grouped by the facet chosen, each group counted', () => {
    const el = render({ items: items(5), group: (x: Item) => x.domain });
    const groups = [...el.querySelectorAll('section')];
    expect(groups.map((g) => g.querySelector('h3')?.textContent?.replace(/\s+/g, ' ').trim())).toEqual(['billing 3', 'orders 2']);
    expect(groups[0].querySelectorAll('li a').length).toBe(3);
    expect(el.querySelectorAll('li.cl-card').length).toBe(5);
  });

  it('pages on the server through the shared pager, the page in the URL', () => {
    const href = (o: number, l: number) => `#/fleet/services?offset=${o}&limit=${l}`;
    const el = render({ items: items(24), page: { total: 3000, offset: 24, limit: 24 }, href });
    expect(el.querySelector('[data-testid="card-list-pager-range"]')?.textContent).toContain('Showing 25–48 of 3,000 services');
    expect(el.querySelector('[data-testid="card-list-pager-next"]')?.getAttribute('href')).toBe(href(48, 24));
  });

  it('narrows through a URL key with the shared filter', () => {
    const el = render({ items: items(2), filter: { value: 'svc', href: (q: string) => `#/fleet/services?text=${q}`, label: 'Filter services' } });
    const form = el.querySelector('[data-testid="card-list-filter"]') as HTMLFormElement;
    expect(form.querySelector('input')?.getAttribute('aria-label')).toBe('Filter services');
    (form.querySelector('input') as HTMLInputElement).value = 'orders';
    form.querySelector('input')!.dispatchEvent(new Event('input'));
    form.requestSubmit();
    expect(location.hash).toBe('#/fleet/services?text=orders');
    expect(el.querySelector('.lf-clear')?.getAttribute('href')).toBe('#/fleet/services?text=');
  });

  it('virtualizes a page past 200 cards and keeps every card in the page', () => {
    expect(render({ items: items(200) }).hasAttribute('data-virtual')).toBe(false);
    unmount(app!); app = null; document.body.innerHTML = '';
    const el = render({ items: items(201) });
    expect(el.hasAttribute('data-virtual')).toBe(true);
    expect(el.querySelectorAll('li.cl-card').length).toBe(201);
  });

  it('says so when there is nothing to show', () => {
    expect(render({ items: [], empty: 'No services match.' }).textContent).toContain('No services match.');
  });
});
