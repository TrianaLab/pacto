// A control drawn disabled says why (Act's why, aria-describedby or a title): the path walk found the Path to production's
// Add… offerings drawn aria-disabled with no reason until clicked (BuildPath, disabled-why). Act carries the rule for every
// action; a control that sets aria-disabled itself names its reason the same way.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';

const APP = join(__dirname, '..');
const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : e.name.endsWith('.svelte') ? [join(dir, e.name)] : []));

it('every control (a button, link, input or select) that sets aria-disabled itself names its reason', () => {
  const bad: string[] = [];
  for (const f of walk(APP)) {
    const rel = relative(APP, f).split('\\').join('/'); if (rel === 'kit/Act.svelte') continue;
    const src = readFileSync(f, 'utf8');
    const visit = (n: unknown): void => {
      if (!n || typeof n !== 'object') return;
      if (Array.isArray(n)) { n.forEach(visit); return; }
      const o = n as { type?: string; name?: string; attributes?: { type: string; name: string }[]; start?: number; [k: string]: unknown };
      if (o.type === 'RegularElement' && /^(button|a|input|select)$/.test(o.name ?? '') && o.attributes?.some((a) => a.type === 'Attribute' && a.name === 'aria-disabled') && !o.attributes.some((a) => a.type === 'Attribute' && (a.name === 'aria-describedby' || a.name === 'title'))) bad.push(`${rel}:${src.slice(0, o.start).split('\n').length} <${o.name}>`);
      for (const [k, v] of Object.entries(o)) if (k !== 'parent' && k !== 'metadata') visit(v);
    };
    visit(parse(src, { modern: true }).fragment);
  }
  expect(bad, 'give the control its reason (aria-describedby or title), or draw it with kit/Act and its why').toEqual([]);
});
