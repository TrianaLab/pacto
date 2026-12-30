// The operator chart's values.schema.json descriptions are copy the Settings page and every block form draw (kit/CodeText,
// SchemaForm help). A key, a command, a duration or a placeholder in one stands in backticks and draws as code; the words
// around it pass the copy rules the crawl holds every page to (e2e-functional/copy-lint.mjs). 28 descriptions tripped them
// on Settings (camelCase keys, dotted keys, Go durations, pacto commands, a placeholder) before this rule.
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { lint } from '../../../e2e-functional/copy-lint.mjs';

const SCHEMA = join(__dirname, '../../../../../../integrations/kubernetes/charts/pacto-operator/values.schema.json');
type Node = { description?: unknown; [k: string]: unknown };
export function descriptionHits(schema: unknown): string[] {
  const out: string[] = [];
  const walk = (n: unknown, at: string) => {
    if (!n || typeof n !== 'object') return;
    const d = (n as Node).description;
    if (typeof d === 'string') for (const h of lint({ text: d.replace(/`[^`]+`/g, '') })) out.push(`${at}: ${h.rule} [${h.sample}]`);
    for (const [k, v] of Object.entries(n)) walk(v, `${at}.${k}`);
  };
  walk(schema, '');
  return out;
}

it('every operator chart description passes the copy rules once its backticked code spans are left out', () => {
  expect(descriptionHits(JSON.parse(readFileSync(SCHEMA, 'utf8'))), 'put the key, command or duration in backticks, or say it in words').toEqual([]);
});

it('the scan finds a bare key, a command and a duration, and passes them in backticks', () => {
  const bad = { properties: { a: { description: 'Use tokenSignIn.enabled.' }, b: { description: 'Run pacto block plan settings.' }, c: { description: 'Such as 72h.' } } };
  expect(descriptionHits(bad).map((h) => h.split(':')[0])).toEqual(['.properties.a', '.properties.b', '.properties.c']);
  const good = { properties: { a: { description: 'Use `tokenSignIn.enabled`.' }, b: { description: 'Run `pacto block plan settings`.' }, c: { description: 'Such as `72h`.' } } };
  expect(descriptionHits(good)).toEqual([]);
});
