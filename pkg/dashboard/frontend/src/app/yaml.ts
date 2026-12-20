// yhl() YAML highlighter as segments instead of an HTML string, so Svelte escapes every character:
// a comment line, a key, a double-quoted value and a trailing comment each get their class (c, yk, a).
export type Seg = { t: string; c?: 'c' | 'yk' | 'a' };

export function yamlLine(line: string): Seg[] {
  if (/^\s*#/.test(line)) return [{ t: line, c: 'c' }];
  const out: Seg[] = [];
  let rest = line;
  const k = /^(\s*-?\s*)([\w.\-/[\]]+)(:)(?=\s|$)/.exec(rest);
  if (k) {
    if (k[1]) out.push({ t: k[1] });
    out.push({ t: k[2], c: 'yk' }, { t: ':' });
    rest = rest.slice(k[0].length);
  }
  const cm = /\s#\s.*$/.exec(rest);
  const tail = cm ? rest.slice(cm.index) : '';
  if (cm) rest = rest.slice(0, cm.index);
  for (const part of rest.split(/("[^"&<>']*")/)) if (part) out.push(/^".*"$/.test(part) ? { t: part, c: 'a' } : { t: part });
  if (tail) out.push({ t: tail, c: 'c' });
  return out;
}

// parseYaml reads the block YAML the Code views write (toYaml: block maps and lists, plain or double-quoted scalars,
// [] and {}), plus comments, single quotes and flow lists of scalars, so an edited Code view plans as what it shows.
// A line it cannot read throws YamlError with its 1-based line.
// ponytail: the block subset and one-line flow lists and maps (no anchors or multi-line scalars); a YAML library when a view needs more.
export class YamlError extends Error {
  constructor(public line: number, msg: string) { super(`line ${line}: ${msg}`); }
}
type YLine = { n: number; ind: number; t: string };
const uncomment = (s: string) => { let q = ''; for (let i = 0; i < s.length; i++) { const c = s[i]; if (q) { if (c === '\\' && q === '"') i++; else if (c === q) q = ''; } else if (c === '"' || c === "'") q = c; else if (c === '#' && (i === 0 || /\s/.test(s[i - 1]))) return s.slice(0, i); } return s; };
function scalar(s: string, n: number): unknown {
  const v = s.trim();
  if (v === '' || v === '~' || v === 'null') return null;
  if (v === '[]') return [];
  if (v === '{}') return {};
  if (v === 'true' || v === 'false') return v === 'true';
  if (v.startsWith('"')) { try { return JSON.parse(v); } catch { throw new YamlError(n, `unterminated or invalid quoted value ${v}`); } }
  if (v.startsWith("'")) { if (!/^'(?:[^']|'')*'$/.test(v)) throw new YamlError(n, `unterminated quoted value ${v}`); return v.slice(1, -1).replace(/''/g, "'"); }
  if (v.startsWith('[') || v.startsWith('{')) return flow(v, n);
  if (/^[-+]?(\d+\.?\d*|\.\d+)([eE][-+]?\d+)?$/.test(v)) return Number(v);
  return v;
}
// A flow list or map on one line, nested as YAML writes it ({expose: true, hosts: [a, b]}): what a golden path's contract
// holds. Each scalar inside reads as scalar() reads one.
function flow(v: string, n: number): unknown {
  let i = 0;
  const ws = () => { while (v[i] === ' ') i++; };
  const text = (stop: string) => { const s = i; let q = ''; for (; i < v.length; i++) { const c = v[i]; if (q) { if (c === '\\' && q === '"') i++; else if (c === q) q = ''; } else if (c === '"' || c === "'") q = c; else if (stop.includes(c)) break; } return v.slice(s, i); };
  const item = (stop: string): unknown => { ws(); return v[i] === '[' || v[i] === '{' ? node() : scalar(text(stop), n); };
  const node = (): unknown => {
    const list = v[i++] === '[', close = list ? ']' : '}', out: unknown[] | Record<string, unknown> = list ? [] : {};
    ws();
    while (i < v.length && v[i] !== close) {
      if (Array.isArray(out)) out.push(item(',]'));
      else { ws(); const k = String(scalar(text(':,}'), n)); if (v[i] !== ':') throw new YamlError(n, `a key with no value in ${v}`); i++; out[k] = item(',}'); }
      ws(); if (v[i] === ',') i++; ws();
    }
    if (v[i] !== close) throw new YamlError(n, `unterminated ${list ? 'list' : 'map'} ${v}`);
    i++; return out;
  };
  const out = node(); ws();
  if (i < v.length) throw new YamlError(n, `text after the ${Array.isArray(out) ? 'list' : 'map'} in ${v}`);
  return out;
}
const KEY = /^("(?:[^"\\]|\\.)*"|[^\s:"'][^:]*?):(?:\s+(.*))?$/;
export function parseYaml(src: string): unknown {
  const L: YLine[] = [];
  src.split('\n').forEach((raw, i) => { if (/\t/.test(raw.match(/^\s*/)![0])) throw new YamlError(i + 1, 'indent with spaces, not tabs'); const t = uncomment(raw).trimEnd(); if (t.trim()) L.push({ n: i + 1, ind: t.length - t.trimStart().length, t: t.trimStart() }); });
  let i = 0;
  const block = (ind: number): unknown => {
    const seq = L[i].t === '-' || L[i].t.startsWith('- ');
    if (seq) {
      const out: unknown[] = [];
      while (i < L.length && L[i].ind === ind && (L[i].t === '-' || L[i].t.startsWith('- '))) {
        const l = L[i]; const rest = l.t.slice(1).trimStart(); const at = ind + (l.t.length - rest.length);
        if (!rest) { i++; out.push(i < L.length && L[i].ind > ind ? block(L[i].ind) : null); }
        else if (KEY.test(rest) && !/^["[{]/.test(rest) || /^"(?:[^"\\]|\\.)*":(\s|$)/.test(rest)) { L[i] = { n: l.n, ind: at, t: rest }; out.push(block(at)); }
        else { i++; out.push(scalar(rest, l.n)); }
      }
      return out;
    }
    const out: Record<string, unknown> = {};
    while (i < L.length && L[i].ind === ind) {
      const l = L[i]; const m = KEY.exec(l.t);
      if (!m) throw new YamlError(l.n, `expected key: value, read ${l.t}`);
      const k = m[1].startsWith('"') ? (JSON.parse(m[1]) as string) : m[1].trim();
      if (k in out) throw new YamlError(l.n, `key ${k} appears twice`);
      i++;
      if (m[2] !== undefined && m[2].trim()) out[k] = scalar(m[2], l.n);
      else if (i < L.length && (L[i].ind > ind || (L[i].ind === ind && (L[i].t === '-' || L[i].t.startsWith('- '))))) out[k] = block(L[i].ind);
      else out[k] = null;
    }
    return out;
  };
  if (!L.length) return null;
  if (L.length === 1 && !KEY.test(L[0].t) && !L[0].t.startsWith('- ')) return scalar(L[0].t, L[0].n);
  const v = block(L[0].ind);
  if (i < L.length) throw new YamlError(L[i].n, `unexpected indentation at ${L[i].t}`);
  return v;
}
