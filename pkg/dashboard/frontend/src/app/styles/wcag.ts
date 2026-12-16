// The colour maths behind contrast.test.ts: reads tokens.css into one map per theme, resolves var() chains and
// color-mix() and applies the WCAG 2.2 relative-luminance formula. Test-only; nothing in the app imports it.

export type Theme = 'light' | 'dark';
export type Tokens = Record<string, string>;
type RGBA = [number, number, number, number]; // sRGB 0-1, opacity 0-1

/** The custom properties of each theme. Light is `:root` plus `[data-theme="light"]`; dark overlays `[data-theme="dark"]`.
 *  @font-face and @media blocks are skipped: they hold no theme value. */
export function themeMaps(css: string): Record<Theme, Tokens> {
  const flat = css.replace(/\/\*[\s\S]*?\*\//g, '').replace(/@(font-face|media)[^{]*\{(?:[^{}]*\{[^{}]*\})*[^{}]*\}/g, '');
  const light: Tokens = {}, darkOnly: Tokens = {};
  for (const [, sel, body] of flat.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    const into = sel.includes('[data-theme="dark"]') ? darkOnly : light;
    for (const d of body.split(';')) {
      const i = d.indexOf(':');
      const name = d.slice(0, i).trim();
      if (name.startsWith('--')) into[name] = d.slice(i + 1).trim();
    }
  }
  return { light, dark: { ...light, ...darkOnly } };
}

/** Replaces every var() in a value with its token, following chains; an undefined token takes its fallback. */
export function resolve(t: Tokens, v: string, depth = 0): string {
  if (depth > 20) throw new Error(`var() cycle in ${v}`);
  const at = v.indexOf('var(');
  if (at < 0) return v;
  let i = at + 4, open = 1;
  while (open) { if (v[i] === '(') open++; else if (v[i] === ')') open--; i++; }
  const inner = v.slice(at + 4, i - 1), comma = inner.indexOf(',');
  const name = (comma < 0 ? inner : inner.slice(0, comma)).trim();
  const sub = t[name] ?? (comma < 0 ? '' : inner.slice(comma + 1).trim());
  return resolve(t, v.slice(0, at) + resolve(t, sub, depth + 1) + v.slice(i), depth + 1);
}

const lin = (c: number) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
const gam = (c: number) => (c <= 0.0031308 ? 12.92 * c : 1.055 * c ** (1 / 2.4) - 0.055);
const clamp = (c: number) => Math.min(1, Math.max(0, c));

function toOklab([r, g, b]: RGBA): [number, number, number] {
  const [R, G, B] = [r, g, b].map(lin);
  const l = Math.cbrt(0.4122214708 * R + 0.5363325363 * G + 0.0514459929 * B);
  const m = Math.cbrt(0.2119034982 * R + 0.6806995451 * G + 0.1073969566 * B);
  const s = Math.cbrt(0.0883024619 * R + 0.2817188376 * G + 0.6299787005 * B);
  return [0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s, 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s, 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s];
}
function fromOklab([L, A, B]: [number, number, number], opacity: number): RGBA {
  const l = (L + 0.3963377774 * A + 0.2158037573 * B) ** 3, m = (L - 0.1055613458 * A - 0.0638541728 * B) ** 3, s = (L - 0.0894841775 * A - 1.291485548 * B) ** 3;
  const rgb = [4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s, -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s, -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s];
  const [r, g, b] = rgb.map((c) => clamp(gam(c)));
  return [r, g, b, opacity];
}

/** Splits a function's arguments on top-level commas. */
function args(s: string): string[] {
  const out: string[] = [];
  let depth = 0, from = 0;
  for (let i = 0; i < s.length; i++) {
    if (s[i] === '(') depth++; else if (s[i] === ')') depth--; else if (s[i] === ',' && !depth) { out.push(s.slice(from, i).trim()); from = i + 1; }
  }
  return [...out, s.slice(from).trim()];
}

/** Parses a resolved colour: hex, rgb(), rgba(), transparent and color-mix(in oklab|srgb, …). Null when it is no colour. */
export function parse(v: string): RGBA | null {
  v = v.trim();
  if (v === 'transparent') return [0, 0, 0, 0];
  let m = /^#([0-9a-f]{3,8})$/i.exec(v);
  if (m) {
    const h = m[1].length <= 4 ? [...m[1]].map((c) => c + c).join('') : m[1];
    const n = [0, 2, 4, 6].map((i) => parseInt(h.slice(i, i + 2) || 'ff', 16) / 255);
    return [n[0], n[1], n[2], n[3]];
  }
  m = /^rgba?\(([^)]*)\)$/.exec(v);
  if (m) {
    const [r, g, b, a = '1'] = m[1].split(/[\s,/]+/).filter(Boolean);
    return [+r / 255, +g / 255, +b / 255, a.endsWith('%') ? parseFloat(a) / 100 : +a];
  }
  m = /^color-mix\((.*)\)$/.exec(v);
  if (!m) return null;
  const [space, ...parts] = args(m[1]);
  const stops = parts.map((p) => { const pm = /^(.*?)\s+([\d.]+)%$/.exec(p); return { c: parse(pm ? pm[1] : p), p: pm ? +pm[2] / 100 : null }; });
  if (stops.length !== 2 || stops.some((s) => !s.c)) return null;
  const [a, b] = stops;
  const pa = a.p ?? (b.p === null ? 0.5 : 1 - b.p), pb = b.p ?? 1 - pa;
  const sum = pa + pb, wa = pa / sum, wb = pb / sum, ca = a.c!, cb = b.c!;
  const opacity = ca[3] * wa + cb[3] * wb;
  if (!opacity) return [0, 0, 0, 0];
  // premultiplied interpolation (CSS Color 4)
  if (/oklab/.test(space)) {
    const la = toOklab(ca), lb = toOklab(cb);
    return fromOklab(la.map((x, i) => (x * ca[3] * wa + lb[i] * cb[3] * wb) / opacity) as [number, number, number], opacity);
  }
  const [r, g, bl] = [0, 1, 2].map((i) => (ca[i] * ca[3] * wa + cb[i] * cb[3] * wb) / opacity);
  return [r, g, bl, opacity];
}

/** The colour a token resolves to in a theme, or null when it is no colour (a length, a font, a gradient). */
export function colour(t: Tokens, name: string): RGBA | null {
  return t[name] === undefined ? null : parse(resolve(t, t[name]));
}

/** A colour with opacity laid over an opaque ground. */
export function over(fg: RGBA, bg: RGBA): RGBA {
  return [0, 1, 2].map((i) => fg[i] * fg[3] + bg[i] * (1 - fg[3])).concat(1) as RGBA;
}

const luminance = ([r, g, b]: RGBA) => 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);

/** The WCAG contrast ratio of two colours; a translucent one is first laid over the other. */
export function contrast(a: RGBA, b: RGBA): number {
  const B = b[3] < 1 ? over(b, [1, 1, 1, 1]) : b, A = a[3] < 1 ? over(a, B) : a;
  const x = luminance(A), y = luminance(B);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}
