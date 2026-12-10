// The focus diagram measures (#600, phase M2): labels fit their box by the width the label's CSS font draws,
// cut with an ellipsis or wrapped onto two lines at a word boundary. Same names and bodies.
export type Tone = 'ok' | 'warn' | 'err' | 'unknown' | 'inferred' | 'reference' | 'accent' | 'none';
export const TONE: Record<string, string> = { ok: 'var(--c-ok)', warn: 'var(--c-warn)', err: 'var(--c-err)', unknown: 'var(--c-neutral)', inferred: 'var(--c-neutral)', reference: 'var(--c-info)', accent: 'var(--c-accent)', none: 'var(--c-edge)' };
export const GL: Record<string, string> = { ok: '✓', warn: '▲', err: '✕', unknown: '?', inferred: '◌', reference: 'i', accent: '', none: '' };

// The third argument names the label's CSS font by its old per-character width: 7.4 .fn-l, 6.2 .fn-s/.fc-s, 6.4 .fe-l, 8.6 .fc-l
const FIT_FONT: Record<string, [string, string]> = { 7.4: ['600 13px', '--font-sans'], 6.2: ['400 11px', '--font-sans'], 6.4: ['500 11px', '--font-sans'], 8.6: ['700 16px', '--font-display'] };
// How wide a text draws in a CSS font. A canvas measures it in the browser; a test may replace it.
export const measure = {
  ctx: null as CanvasRenderingContext2D | null,
  width(text: string, font: string) { const c = (this.ctx ??= document.createElement('canvas').getContext('2d')); if (!c) return text.length * 7; c.font = font; return c.measureText(text).width; },
};
const fontOf = (cw: number) => { const [f, v] = FIT_FONT[cw] || ['400 12px', '--font-sans']; return `${f} ${getComputedStyle(document.documentElement).getPropertyValue(v).trim() || 'system-ui'}`; };
export const fitW = (t: string, cw: number) => measure.width(t, fontOf(cw));
export const fitTxt = (s0: unknown, px: number, cw = 7) => {
  const s = String(s0 ?? ''); const f = fontOf(cw); if (measure.width(s, f) <= px) return s;
  let n = s.length; while (n > 3 && measure.width(s.slice(0, n - 1) + '…', f) > px) n--; return s.slice(0, n - 1) + '…';
};
export type Lines = string[] & { small?: boolean };
export const wrapAt = (t: string, px: number, cw: number): Lines => {
  if (fitW(t, cw) <= px) return [t]; let k = t.length - 1; while (k > 1 && fitW(t.slice(0, k), cw) > px) k--;
  const cut = Math.max(...[' ', '-', '_', '/', ':', '.'].map((c) => t.lastIndexOf(c, k - 1))); const at = cut > k / 2 ? cut + 1 : k;
  // the first line keeps one space it broke at, so the label reads as one phrase to a screen reader and a text copy
  return [t.slice(0, at).replace(/\s+$/, ' '), fitTxt(t.slice(at).trimStart(), px, cw)];
};
// Two lines at most; when the second still needs an ellipsis, the label steps down one font size first.
export const wrap2 = (t0: unknown, px: number, cw: number): Lines => {
  const t = String(t0 ?? ''); if (fitW(t, cw) <= px) return [t]; const W2 = wrapAt(t, px, cw);
  return W2[1].endsWith('…') && FIT_FONT[cw === 8.6 ? 7.4 : 6.4] ? Object.assign(wrapAt(t, px, cw === 8.6 ? 7.4 : 6.4), { small: true }) : W2;
};
// Every line it takes, never cut: a drill's failing node keeps its whole cause (#600 M15o2); breaks at a space, else mid-word.
export const wrapAll = (t0: unknown, px: number, cw: number): string[] => {
  const out: string[] = []; let t = String(t0 ?? '').trim();
  while (t && out.length < 12) {
    if (fitW(t, cw) <= px) { out.push(t); break; }
    let k = t.length - 1; while (k > 1 && fitW(t.slice(0, k), cw) > px) k--;
    const cut = t.lastIndexOf(' ', k); const at = cut > 0 ? cut + 1 : k;
    out.push(t.slice(0, at).trimEnd()); t = t.slice(at).trimStart();
  }
  return out;
};
