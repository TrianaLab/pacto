// The focus diagram measures (#600, phase M2): labels fit their box by the width the label's CSS font draws,
// cut with an ellipsis or wrapped onto two lines at a word boundary. Same names and bodies.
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
// where a line may end at or before k: after the last space, dash, underscore, slash, dot or colon; -1 when the text has
// no such place before k
// audit r3 W31 (RC39): never inside a version: a dot between two digits (^1.2.0) and a dash before a prerelease are no
// place to break, the iso plates' rule (iso/geo.ts tokensOf)
const inVersion = (t: string, i: number) => (t[i] === '.' || t[i] === '-') && /\d/.test(t[i - 1] ?? '') && /[\dA-Za-z]/.test(t[i + 1] ?? '') && (t[i] === '.' ? /\d/.test(t[i + 1] ?? '') : /\d+\.\d+(\.\d+)?$/.test(t.slice(0, i)));
const lastAt = (t: string, x: string, k: number) => { let i = t.lastIndexOf(x, k); while (i > 0 && inVersion(t, i)) i = t.lastIndexOf(x, i - 1); return i; };
const lastBreak = (t: string, k: number) => { const c = Math.max(t.lastIndexOf(' ', k), ...['-', '_', '/', ':', '.'].map((x) => lastAt(t, x, k - 1))); return c > 0 ? c : -1; };
export const wrapAt = (t: string, px: number, cw: number): Lines => {
  if (fitW(t, cw) <= px) return [t]; let k = t.length - 1; while (k > 1 && fitW(t.slice(0, k), cw) > px) k--;
  // a word that has no place to break stays whole, on one line with an ellipsis (the node's title keeps it all)
  const cut = lastBreak(t, k); if (cut < 0) return [fitTxt(t, px, cw)]; const at = cut + 1;
  // the first line keeps one space it broke at, so the label reads as one phrase to a screen reader and a text copy
  return [t.slice(0, at).replace(/\s+$/, ' '), fitTxt(t.slice(at).trimStart(), px, cw)];
};
// Two lines at most; when the second still needs an ellipsis, the label steps down one font size first.
export const wrap2 = (t0: unknown, px: number, cw: number): Lines => {
  const t = String(t0 ?? ''); if (fitW(t, cw) <= px) return [t]; const W2 = wrapAt(t, px, cw);
  return W2[1]?.endsWith('…') && FIT_FONT[cw === 8.6 ? 7.4 : 6.4] ? Object.assign(wrapAt(t, px, cw === 8.6 ? 7.4 : 6.4), { small: true }) : W2;
};
// Every line it takes: a drill's failing node keeps its whole cause (#600 M15o2). It breaks only where a word ends (cold
// test minor 2): a space, a dash, underscore, slash, dot or colon inside a name or a code; a word with none stays on
// one line with an ellipsis, never split in the middle.
export const wrapAll = (t0: unknown, px: number, cw: number): string[] => {
  const out: string[] = []; let t = String(t0 ?? '').trim();
  while (t && out.length < 12) {
    if (fitW(t, cw) <= px) { out.push(t); break; }
    let k = t.length - 1; while (k > 1 && fitW(t.slice(0, k), cw) > px) k--;
    const cut = lastBreak(t, k);
    const at = cut >= 0 ? cut + 1 : (t.indexOf(' ') + 1 || t.length);
    out.push(cut >= 0 ? t.slice(0, at).trimEnd() : fitTxt(t.slice(0, at).trimEnd(), px, cw)); t = t.slice(at).trimStart();
  }
  return out;
};
