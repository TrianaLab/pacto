/**
 * The CSS budget (#600 P22b, amendment 26f): over the built bundle (pkg/dashboard/ui,
 * the cold build ci-ui-drift keeps current), the unique colors, font families, sizes and
 * weights, radii, shadows and z-indexes stay within what tokens.css defines. A value a
 * rule writes directly, neither a token reference nor a keyword, is an offender; the
 * offenders still tolerated per metric are CSS_BUDGET_OVER (cohesionAllowlist.ts), which
 * only shrinks. The numbers go to views.yaml numbers.after.cssBudget.
 */
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { analyze } from '@projectwallace/css-analyzer';
import { colors, font_families, font_sizes, border_radiuses, box_shadows, z_indexes } from '@projectwallace/css-analyzer/collectors';
import { CSS_BUDGET_OVER } from './cohesionAllowlist.ts';

const DIR = join(process.cwd(), '../ui/assets');
// The port's global stylesheet (next-*.css) is the approved mockup's CSS, kept verbatim with its own tokens (#600); the
// budget holds the Svelte frontend's CSS to tokens.css.
const bundle = readdirSync(DIR).filter((f) => f.endsWith('.css') && !f.startsWith('next-')).sort().map((f) => readFileSync(join(DIR, f), 'utf8')).join('\n');

// Custom property declarations are the tokens; everything else is what rules write.
const CUSTOM = /(?<=[{;])\s*--[\w-]+\s*:[^;}]*;?/g;
const tokenDecls = bundle.match(CUSTOM) ?? [];
// @font-face names a face and its weight range: it defines a font, it does not use one.
const rules = bundle.replace(/@font-face\s*{[^}]*}/g, '').replace(CUSTOM, '');
const KEYWORDS = new Set(['currentcolor', 'transparent', 'inherit', 'initial', 'unset', 'none', '0', 'auto', 'normal']);
const isTokenRef = (v: string) => /^var\(--[\w-]+(,.*)?\)$/.test(v.trim());
/** A value made only of token references and keywords (a radius per corner) uses tokens. */
const usesTokens = (v: string) => v.split(/\s+(?![^(]*\))/).every((p) => isTokenRef(p) || KEYWORDS.has(p.toLowerCase()));
const refName = (v: string) => /^var\((--[\w-]+)/.exec(v.trim())?.[1];

const tokenNames = [...new Set(tokenDecls.map((d) => d.trim().split(':')[0]))];
const named = (re: RegExp) => tokenNames.filter((n) => re.test(n)).length;

type Metric = { unique: string[]; tokens: number };
function measure(): Record<string, Metric> {
  const r = analyze(rules, { colors: colors(), families: font_families(), sizes: font_sizes(), radii: border_radiuses(), shadows: box_shadows(), z: z_indexes() });
  // The analyzer reads no color in a custom property, so each token value is read as a background.
  const t = analyze(`a{${tokenDecls.map((d) => `background:${d.slice(d.indexOf(':') + 1).replace(/;$/, '')}`).join(';')}}`, { colors: colors() });
  const weights = [...new Set([...rules.matchAll(/font-weight\s*:\s*([^;}!]+)/g)].map((m) => m[1].trim()))];
  const keys = (m: { unique: Map<string, unknown> }) => [...m.unique.keys()];
  return {
    colors: { unique: keys(r.colors), tokens: t.colors.total_unique },
    fontFamilies: { unique: keys(r.families), tokens: named(/^--(font-|role-.*-family$)/) },
    fontSizes: { unique: keys(r.sizes), tokens: named(/^--(text-|role-.*-size$)/) },
    fontWeights: { unique: weights, tokens: named(/^--(weight-|role-.*-weight$)/) },
    radii: { unique: keys(r.radii), tokens: named(/^--(radius|chart-radius)/) },
    shadows: { unique: keys(r.shadows), tokens: named(/^--(shadow|motion-alarm-ring)/) },
    zIndexes: { unique: keys(r.z), tokens: named(/^--z-/) },
  };
}
const offenders = (m: Metric) => m.unique.filter((v) => !usesTokens(v));

describe('CSS budget over the built bundle', () => {
  const metrics = measure();

  it('reads the bundle and its tokens', () => {
    expect(rules.length).toBeGreaterThan(10_000);
    expect(metrics.zIndexes.tokens).toBe(5);
    expect(metrics.colors.tokens).toBeGreaterThan(20);
  });

  for (const name of Object.keys(metrics)) {
    it(`${name}: no value outside the tokens beyond the ratchet`, () => {
      const m = metrics[name];
      const off = offenders(m);
      const over = CSS_BUDGET_OVER[name] ?? 0;
      expect(off.length, `${name}: ${off.length} values outside the tokens, ${over} tolerated: ${off.join(' | ')}`).toBeLessThanOrEqual(over);
      expect(off.length, `${name}: down to ${off.length}, lower CSS_BUDGET_OVER.${name}`).toBe(over);
      const refs = new Set(m.unique.filter(isTokenRef).map(refName));
      expect(refs.size, `${name}: references more tokens than it defines: ${[...refs].join(' ')}`).toBeLessThanOrEqual(m.tokens);
    });
  }

  it('records its numbers in views.yaml', () => {
    if (process.env.CSS_BUDGET_PRINT) console.log(Object.entries(metrics).map(([n, m]) => `      ${n}: { unique: ${m.unique.length}, tokens: ${m.tokens}, offenders: ${offenders(m).length} }`).join('\n'));
    const yaml = readFileSync(join(process.cwd(), 'views.yaml'), 'utf8');
    for (const [name, m] of Object.entries(metrics)) {
      expect(yaml, `views.yaml numbers.after.cssBudget.${name}`).toMatch(new RegExp(`\\n\\s+${name}: \\{ unique: ${m.unique.length}, tokens: ${m.tokens}, offenders: ${offenders(m).length} \\}`));
    }
  });
});
