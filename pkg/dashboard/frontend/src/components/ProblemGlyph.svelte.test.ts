// ProblemGlyph (#600 D4): its own target, named from the glyph it shows, opening the drill.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
// @ts-expect-error — Svelte components have no declaration files
import ProblemGlyph from './ProblemGlyph.svelte';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });
const render = (props: Record<string, string>) => {
  app = mount(ProblemGlyph, { target: document.body, props: props as never });
  flushSync();
  return document.body.querySelector('a');
};

describe('ProblemGlyph', () => {
  it('is a link whose accessible name starts with its visible glyph', () => {
    const a = render({ state: 'err', subject: 'billing-gateway-3', reason: 'range ^1.8 excludes 2.7.16', href: '#/fleet/services/x?drill=p1' })!;
    expect(a.textContent).toBe('✕');
    expect(a.getAttribute('aria-label')).toBe('✕ billing-gateway-3 range ^1.8 excludes 2.7.16: explain cause');
    expect(a.getAttribute('href')).toBe('#/fleet/services/x?drill=p1');
    expect(a.getAttribute('title')).toBe('range ^1.8 excludes 2.7.16');
  });

  it('draws ▲ for a warning and ? for anything it cannot judge', () => {
    expect(render({ state: 'warn', subject: 's', reason: 'r', href: '#' })!.textContent).toBe('▲');
    unmount(app!); app = null;
    expect(render({ state: 'whatever', subject: 's', reason: 'r', href: '#' })!.textContent).toBe('?');
  });

  it('draws nothing for ok: there is no problem to explain', () => {
    expect(render({ state: 'ok', subject: 's', reason: 'r', href: '#' })).toBeNull();
  });
});
