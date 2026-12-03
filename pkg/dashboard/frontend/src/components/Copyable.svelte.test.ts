// Copyable (#600 P11, audit N5): the whole value, and a button named for it.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
// @ts-expect-error — Svelte components have no declaration files
import Copyable from './Copyable.svelte';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });
const DIGEST = `sha256:${'ab'.repeat(32)}`;
const render = (props: Record<string, unknown>) => {
  app = mount(Copyable, { target: document.body, props: props as never });
  flushSync();
  return document.body;
};

describe('Copyable', () => {
  it('shows a digest whole and names its button Copy <value>', () => {
    const b = render({ value: DIGEST });
    expect(b.querySelector('code')?.textContent).toBe(DIGEST);
    expect(b.querySelector('button')?.getAttribute('aria-label')).toBe(`Copy ${DIGEST}`);
    expect(b.querySelector('.copyable')?.getAttribute('title')).toBe(DIGEST);
  });

  it('says what the value is when a label names it, and can show the button only', () => {
    const b = render({ value: 'pacto fleet status', label: 'command', iconOnly: true });
    expect(b.querySelector('code')).toBeNull();
    expect(b.querySelector('button')?.getAttribute('aria-label')).toBe('Copy command: pacto fleet status');
  });

  it('copies the value and says so', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    const b = render({ value: 'orders' });
    b.querySelector('button')!.click();
    await tick(); await Promise.resolve(); flushSync();
    expect(writeText).toHaveBeenCalledWith('orders');
    expect(b.querySelector('button')?.getAttribute('aria-label')).toBe('Copied');
  });

  it('renders nothing for an empty value', () => {
    expect(render({ value: '' }).querySelector('.copyable')).toBeNull();
  });
});
