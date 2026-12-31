import { describe, it, expect } from 'vitest';
import { onTheme, setTheme, themeNow, token } from './theme';

describe('theme store', () => {
  it('a theme change notifies every subscriber once, and an unsubscribed one no more', () => {
    setTheme('light');
    const a: string[] = [], b: string[] = [];
    const offA = onTheme((t) => a.push(t));
    const offB = onTheme((t) => b.push(t));
    setTheme('dark');
    expect(document.documentElement.dataset.theme).toBe('dark');
    expect(themeNow()).toBe('dark');
    setTheme('dark'); // no change, no call
    offB();
    setTheme('light');
    offA();
    setTheme('dark');
    expect(a).toEqual(['dark', 'light']);
    expect(b).toEqual(['dark']);
  });

  it('token reads the value the page resolves now, so a repaint after the switch gets the new theme', () => {
    const st = document.createElement('style');
    st.textContent = ':root { --c-probe: #fff; } [data-theme="dark"] { --c-probe: #000; }';
    document.head.append(st);
    setTheme('light');
    expect(token('--c-probe')).toBe('#fff');
    let seen = '';
    const off = onTheme(() => (seen = token('--c-probe')));
    setTheme('dark');
    expect(seen).toBe('#000');
    off();
    st.remove();
  });
});
