// The parsed-code rules' reader (auditLinks.arch.test.ts, data/fixture.boot.test.ts): what of a source the TypeScript
// compiler parses. A module is read whole; a component is its scripts plus every expression of its markup (svelte/compiler)
// and every attribute written as text (as a template string), each as a statement, so a rule judges an expression wherever
// it is written.
import { parse } from 'svelte/compiler';

// an attribute written as text, with or without expressions inside it (href="#/audit?q={q}"), is one value the browser
// reads whole: it reaches a rule as the template string it is, so text and expressions are judged together
type AttrPart = { type: string; raw?: string; start: number; end: number; expression?: { start: number; end: number } };
const attrText = (parts: AttrPart[], src: string) => parts.map((p) => (p.type === 'Text' ? (p.raw ?? '').replace(/[`\\]|\$\{/g, (c) => '\\' + c) : '${' + src.slice(p.expression!.start, p.expression!.end) + '}')).join('');

// codeOf: a module whole; a component's scripts and every expression of its markup, each as a statement
export function codeOf(file: string, src: string): string {
  if (!file.endsWith('.svelte')) return src;
  const ast = parse(src, { modern: true }) as unknown as { module?: { content: { start: number; end: number } }; instance?: { content: { start: number; end: number } }; fragment: unknown };
  const parts = [ast.module, ast.instance].filter(Boolean).map((s) => src.slice(s!.content.start, s!.content.end));
  const exprs: string[] = [];
  const seen = (n: unknown): void => {
    if (Array.isArray(n)) { n.forEach(seen); return; }
    if (!n || typeof n !== 'object') return;
    for (const [k, v] of Object.entries(n)) {
      const x = v as { start?: number; end?: number; type?: string } | null;
      if (k === 'expression' && x && typeof x.start === 'number' && typeof x.end === 'number') exprs.push(`void (${src.slice(x.start, x.end)});`);
      else if (k === 'value' && Array.isArray(v) && v.some((p) => (p as { type?: string }).type === 'Text')) { exprs.push(`void (\`${attrText(v as AttrPart[], src)}\`);`); seen(v); }
      else if (k !== 'parent') seen(v);
    }
  };
  seen(ast.fragment);
  return [...parts, ...exprs].join('\n');
}
