// The theme as one store. The shell writes it with setTheme (the person's switch, or the system's setting while they
// have picked none); a drawing that paints resolved token values (the canvas fleet map) reads them at paint time with
// token() and repaints on onTheme, so a switch never waits for a reload and no drawing keeps colours of its own.
// SVG drawings fill with var(--c-*) and follow the switch through CSS alone.
export type Theme = 'light' | 'dark';

const subs = new Set<(t: Theme) => void>();

export const themeNow = (): Theme => (document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light');

/** setTheme applies t to the page and tells every subscriber, once per change. */
export function setTheme(t: Theme) {
  const d = document.documentElement.dataset;
  if (d.theme === t) return;
  d.theme = t;
  for (const f of [...subs]) f(t);
}

/** onTheme calls f after every theme change; it returns the unsubscribe, an $effect's cleanup. */
export function onTheme(f: (t: Theme) => void): () => void {
  subs.add(f);
  return () => { subs.delete(f); };
}

/** token reads a design token's value as the page resolves it now. */
export const token = (name: string, el: Element = document.documentElement) => getComputedStyle(el).getPropertyValue(name).trim();
