import { it } from 'vitest';
import { readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { DERIVE } from './facts.arch.test.ts';
it('why', () => {
  const fs = (process.env.WHY ?? '').split(',');
  const out = fs.map((f) => { const raw = readFileSync(join(__dirname, f), 'utf8'); const c = raw.replace(/\/\/.*$/gm, ''); const hits: string[] = []; DERIVE.forEach((r, i) => { for (const m of c.matchAll(new RegExp(r.source, r.flags + 'g'))) { const line = c.slice(0, m.index).split('\n').length; hits.push(`  L${line} r${i}: ${m[0]}`); } }); const em = [...c.matchAll(/(>|')\s*(No|Nothing) [a-z][^<'{]{3,60}(<|')/g)].map((m) => `  L${c.slice(0, m.index).split('\n').length} empty: ${m[0]}`); return f + '\n' + hits.concat(em).join('\n'); });
  writeFileSync('/tmp/r9s-why.txt', out.join('\n'));
});
