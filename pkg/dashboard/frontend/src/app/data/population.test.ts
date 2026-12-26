// The class (stress: a picker's total no label states): a read of services by declaration that kept the golden paths
// answered a total the served services.declared does not, so the figure the page draws for it never matched. Every read
// of services by declaration takes its population from servicesQ (pkg/fleet ServicesFilter), never kinds and a
// declaration of its own.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { servicesQ } from './population.ts';

const APP = join(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.(ts|svelte)$/.test(f) && !f.includes('.test.') ? [p] : []; });

it('servicesQ is the facts population: services, golden paths left out', () => {
  expect(servicesQ('declared')).toEqual({ kinds: ['service'], template: 'exclude', declaration: 'declared' });
});

it('every read of services by declaration goes through servicesQ', () => {
  const bad: string[] = [];
  let seen = 0;
  for (const f of walk(APP)) readFileSync(f, 'utf8').split('\n').forEach((l, i) => {
    if (/servicesQ\('(declared|inferred)'\)/.test(l)) seen++;
    if (l.includes("kinds: ['service']")) for (const m of l.matchAll(/\{[^{}]*\}/g)) if (/kinds: \['service'\]/.test(m[0]) && /declaration: '(declared|inferred)'/.test(m[0])) bad.push(`${relative(APP, f)}:${i + 1}`);
  });
  expect(seen, 'servicesQ readers found').toBeGreaterThan(4);
  expect(bad, 'reads of services by declaration with their own kinds: spread servicesQ(declaration)').toEqual([]);
}, 60_000);
