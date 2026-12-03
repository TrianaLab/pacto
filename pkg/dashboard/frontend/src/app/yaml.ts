// The mockup's yhl() YAML highlighter as segments instead of an HTML string, so Svelte escapes every character:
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
