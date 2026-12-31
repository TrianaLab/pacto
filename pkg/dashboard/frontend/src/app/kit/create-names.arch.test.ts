// #706 B9: a create refuses a name the registry already holds. Every name check a view runs (ruleCheck('name', ...)) says
// whether the value names a new one (new: <expression>), so the server judges a new name against what it reads of that
// kind (POST /api/field-check new: true) and a form never adopts an existing object by typing its name. The rule is read
// from every call's own arguments, by its role, never by a component's name.
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : /\.(svelte|ts)$/.test(e.name) && !e.name.includes('.test.') ? [join(dir, e.name)] : []));

// the argument list of each ruleCheck('name', ...) call in src, balanced on parentheses
const nameChecks = (src: string): string[] => {
  const out: string[] = [];
  for (let i = src.indexOf("ruleCheck('name'"); i >= 0; i = src.indexOf("ruleCheck('name'", i + 1)) {
    let depth = 0, j = i + 'ruleCheck'.length;
    for (; j < src.length; j++) { if (src[j] === '(') depth++; else if (src[j] === ')' && --depth === 0) break; }
    out.push(src.slice(i, j + 1));
  }
  return out;
};
const saysNew = (call: string) => /[{,]\s*new\s*:/.test(call);
// the kinds whose names the server reads and holds against a new one (pkg/dashboard field_check.go heldService and
// heldNames): a check of one of them never hard-codes that the name is not a new one, so a create form cannot drop the
// registry's refusal by writing new: false
const HELD = ['service', 'cluster', 'environment', 'offering', 'golden-path'];
const dropsHeld = (call: string) => {
  const kind = /^ruleCheck\('name',\s*'([^']+)'/.exec(call)?.[1];
  return !!kind && HELD.includes(kind) && /[{,]\s*new\s*:\s*false\b/.test(call);
};

describe('create names (#706 B9)', () => {
  it('reads a call that says new and one that does not', () => {
    expect(nameChecks("x = ruleCheck('name', 'service', f(a), 'name', { held: g(b), new: isNew(n) }); y = ruleCheck('name', 'ladder', v, 'n')").map(saysNew)).toEqual([true, false]);
  });
  it('reads a held kind hard-coded as not new', () => {
    expect(["ruleCheck('name', 'service', v, 'name', { new: false })", "ruleCheck('name', 'service', v, 'name', { new: isNew(x) })", "ruleCheck('name', 'block', v, 'name', { held, new: false })"].map(dropsHeld)).toEqual([true, false, false]);
  });
  it('no name check of a kind the server holds hard-codes new: false', () => {
    const bad = walk(join(APP, 'views')).flatMap((f) => nameChecks(readFileSync(f, 'utf8')).filter(dropsHeld).map((c) => `${relative(APP, f)}: ${c}`));
    expect(bad, 'say whether the value names a new one; a create passes new: true').toEqual([]);
  });
  it("every name check a view runs says whether the name is a new one", () => {
    const bad = walk(join(APP, 'views')).flatMap((f) => nameChecks(readFileSync(f, 'utf8')).filter((c) => !saysNew(c)).map((c) => `${relative(APP, f)}: ${c}`));
    expect(bad, "pass new: <whether the value names a new one> to ruleCheck('name', ...)").toEqual([]);
  });
});
