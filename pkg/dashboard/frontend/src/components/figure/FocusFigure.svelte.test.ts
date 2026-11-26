// FocusFigure (#600 Decision 17): one entity in context, six a side at most.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
// @ts-expect-error — Svelte components have no declaration files
import FocusFigure from './FocusFigure.svelte';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });
const LONG = 'billing-gateway-reconciliation-worker-eu-west-production-3';
const nodes = (n: number, prefix: string) => Array.from({ length: n }, (_, i) => ({ label: `${prefix}-${i}`, href: `#/fleet/services/${prefix}-${i}` }));
const KEY = [{ glyph: '✕', tone: 'err', label: 'Range excludes the running version' }];
const render = (props: Record<string, unknown>) => {
  app = mount(FocusFigure, {
    target: document.body,
    props: { id: 'svc', question: 'What does invoices depend on?', summary: '9 services call invoices; it calls 2.', key: KEY, center: { label: 'invoices', sub: 'v1.3.10', kind: 'service' }, ...props } as never,
  });
  flushSync();
  return document.body.querySelector('figure') as HTMLElement;
};

describe('FocusFigure', () => {
  it('draws at most six a side plus N more in the table view, linked when the table is', () => {
    const f = render({ left: { title: 'Calls invoices', nodes: nodes(9, 'caller') }, right: { title: 'invoices calls', nodes: nodes(2, 'dep'), total: 2 }, moreHref: '#/fleet/services/invoices?table=1' });
    const l = f.querySelector('.ff-side-l') as HTMLElement;
    expect(l.querySelectorAll('.ff-n').length).toBe(6);
    expect(l.querySelector('.ff-title')?.textContent).toContain('6 of 9 shown');
    const more = l.querySelector('.ff-more a') as HTMLAnchorElement;
    expect(more.textContent).toBe('3 more in the table view');
    expect(more.getAttribute('href')).toBe('#/fleet/services/invoices?table=1');
    expect(f.querySelector('.ff-side-r')?.querySelectorAll('.ff-n').length).toBe(2);
    expect(f.querySelector('.ff-side-r .ff-more')).toBeNull();
  });

  it('counts a capped server list by its total', () => {
    const f = render({ right: { title: 'invoices calls', nodes: nodes(6, 'dep'), total: 40 } });
    expect(f.querySelector('.ff-side-r .ff-more')?.textContent?.trim()).toBe('34 more in the table view');
  });

  it('gives every label its full text as its own title, so a truncated one is never lost', () => {
    const f = render({ left: { title: 'Calls invoices', nodes: [{ label: LONG, sub: 'range ^1.8', href: '#/x' }] }, center: { label: LONG, sub: 'v1.3.10', kind: 'service' } });
    const label = f.querySelector('.ff-n .ff-l') as HTMLElement;
    expect(label.getAttribute('title')).toBe(LONG);
    expect(label.textContent).toBe(LONG);
    expect(f.querySelector('.ff-n .ff-s')?.getAttribute('title')).toBe('range ^1.8');
    expect(f.querySelector('.ff-cl')?.getAttribute('title')).toBe(LONG);
  });

  it('gives a problem glyph its own target of at least 24 by 24, named from its visible text', () => {
    const f = render({ left: { title: 'Calls invoices', nodes: [{ label: 'billing-gateway-3', tone: 'err', href: '#/a', problem: { reason: 'range ^1.8 excludes 2.7.16', href: '#/fleet/services/invoices?drill=p1' } }] } });
    const g = f.querySelector('[data-testid="problem-glyph"]') as HTMLAnchorElement;
    expect(g.textContent).toBe('✕');
    expect(g.getAttribute('aria-label')).toBe('✕ billing-gateway-3 range ^1.8 excludes 2.7.16: explain cause');
    expect(g.getAttribute('aria-label')!.startsWith(g.textContent!)).toBe(true);
    expect(g.getAttribute('href')).toBe('#/fleet/services/invoices?drill=p1');
    // The 24px floor (44px on a coarse pointer) lives in the component's stylesheet: jsdom computes no layout.
    const css = readFileSync(join(process.cwd(), 'src/components/ProblemGlyph.svelte'), 'utf8').match(/\.pg \{[^}]*\}/)?.[0] ?? '';
    expect(css).toMatch(/min-inline-size: 24px; min-block-size: 24px/);
    // Its hit target is its own element, never the card's link.
    expect(g.closest('a.ff-l')).toBeNull();
  });

  it('marks a state with a Node and the word beside it, and unknown with the hatch', () => {
    const f = render({ left: { title: 'Calls invoices', nodes: [{ label: 'orders', tone: 'unknown' }, { label: 'ledger', tone: 'ok' }] } });
    const n = [...f.querySelectorAll('.ff-n')];
    expect(n[0].querySelector('.nd')?.classList.contains('unk')).toBe(true);
    expect(n[1].querySelector('.nd')?.classList.contains('t-ok')).toBe(true);
    expect(n[0].textContent).toContain('orders');
  });

  it('heads with its question, answers in words and carries its key in the figcaption', () => {
    const f = render({});
    expect(f.querySelector('h2')?.textContent).toBe('What does invoices depend on?');
    expect(f.getAttribute('aria-labelledby')).toBe('fig-svc-q');
    expect(f.querySelector('figcaption .ff-sum')?.textContent).toBe('9 services call invoices; it calls 2.');
    expect(f.querySelector('figcaption [data-testid="how-to-read"] li')?.textContent).toContain('Range excludes the running version');
  });

  it('anchors one wire per side node to the subject, ending in an arrow', () => {
    const f = render({ left: { title: 'Calls invoices', nodes: nodes(2, 'c') }, right: { title: 'invoices calls', nodes: nodes(1, 'd') } });
    expect([...f.querySelectorAll('[data-a]')].map((e) => e.getAttribute('data-a'))).toEqual(['svc-l0', 'svc-l1', 'svc-c', 'svc-r0']);
  });
});
