// round 3 W11 (RC32) page-state test: scope, lens and filters live in the page's state (kit/scope.ts, the address); the
// reader's own badge never reads it, and no crumb writes it (the CVE "Security" crumb switched the scope to Everything).
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';

const root = join(__dirname, '..');
const files: string[] = [];
const walk = (d: string) => { for (const f of readdirSync(d)) { const p = join(d, f); if (statSync(p).isDirectory()) walk(p); else if (/\.svelte$/.test(f)) files.push(p); } };
walk(root);
// a crumb may name the lens of the page it returns to (Security), never whose work the page shows
const SCOPE_KEYS = /[?&](show|scope|team|teams)=/;

describe('one page state (W11 RC32)', () => {
  it('no crumb writes the scope', () => {
    const bad: string[] = [];
    for (const f of files) {
      const src = readFileSync(f, 'utf8');
      for (const m of src.matchAll(/<Crumb\b([^>]*)>/g)) {
        const attrs = m[1];
        if (SCOPE_KEYS.test(attrs)) bad.push(`${f.slice(root.length)}: ${attrs.trim().slice(0, 80)}`);
        // a constant the crumb names, defined in the same file
        for (const id of attrs.match(/\b[A-Z][A-Z0-9_]+\b/g) ?? []) {
          const def = src.match(new RegExp(`const ${id} = ([^;\\n]+)`));
          if (def && SCOPE_KEYS.test(def[1])) bad.push(`${f.slice(root.length)}: ${id} = ${def[1].slice(0, 80)}`);
        }
      }
    }
    expect(bad).toEqual([]);
  });
  it('the Home badge reads the reader\'s own count, never the page\'s', () => {
    const rootSv = readFileSync(join(root, 'Root.svelte'), 'utf8');
    const m = rootSv.match(/attention=\{([^}]*)\}/);
    expect(m?.[1]).toMatch(/badge\(\)/);
    expect(m?.[1]).not.toMatch(/attention\(\)/);
    // Frame draws the number it is given and reads no page state for it
    const frame = readFileSync(join(root, 'Frame.svelte'), 'utf8');
    const nav = frame.slice(frame.indexOf('id="nav-att"') - 400, frame.indexOf('id="nav-att"') + 200);
    expect(nav).not.toMatch(/showParam|SCOPE\.get|scopeQuery|lens/);
  });
});
