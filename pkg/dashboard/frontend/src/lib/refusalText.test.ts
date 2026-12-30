// The class test of the one person form (r5-c copy-lint, the cli-text and snake-enum classes): every refusal an answer
// carries, at any depth and in a refused call's body too, reaches the page through lib/api.ts unwrap with no command and no
// snake_case key, judged by the journeys' own copy-lint rules. The corpus is every refusal of the catalog
// (docs/refusal-reference.md) with its CLI next step and the parameters hint (refusal.ParamsHint) in its message.
import { describe, it, expect, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { lint } from '../../e2e-functional/copy-lint.mjs';
import { personMessage } from './refusalText.ts';

const mockFetch = vi.fn();
vi.stubGlobal('fetch', mockFetch);
const { api } = await import('./api.ts');

const CLASSES = new Set(['cli-text', 'snake-enum']);
const hits = (t: string) => lint({ text: t }).filter((h: { rule: string }) => CLASSES.has(h.rule));
const doc = readFileSync(join(__dirname, '..', '..', '..', '..', '..', 'docs', 'refusal-reference.md'), 'utf8');
const rows = [...doc.matchAll(/^\| `([A-Za-z0-9_]+)` \| ([^|]+) \| ([^|]+) \|/gm)].map((m) => ({ code: m[1], message: `${m[2].trim()}. Next: ${m[3].replace(/`/g, '').trim()}; pacto block get oci://ghcr.io/acme/http-route@sha256:a69eb5bd5f921d18cb68 --detail input_schema lists the parameters; fix the values of configuration 1 and plan again` }));
const json = (data: unknown, status = 200) => new Response(JSON.stringify(data), { status, headers: { 'content-type': 'application/json' } });
const messages = (v: unknown): string[] => (!v || typeof v !== 'object' ? [] : Array.isArray(v) ? v.flatMap(messages) : [...(typeof (v as { code?: unknown }).code === 'string' && typeof (v as { message?: unknown }).message === 'string' ? [(v as { message: string }).message] : []), ...Object.values(v).flatMap(messages)]);

describe('a served refusal reads with no command and no snake_case key', () => {
  it('reads the catalog, and the corpus trips copy-lint as served', () => {
    expect(rows.length).toBeGreaterThan(100);
    expect(rows.every((r) => hits(r.message).length)).toBe(true);
  });
  it.each(rows)('$code', ({ message }) => expect(hits(personMessage(message))).toEqual([]));
  it('keeps the step a person takes', () => {
    expect(personMessage('host has no value. Next: set it; pacto block get oci://r/x:1 --detail input_schema lists the parameters; fix the values of configuration 1 and plan again'))
      .toBe('host has no value. Next: set it; fix the values of configuration 1 and plan again');
    expect(personMessage('see pacto.yaml at ghcr.io/trianalab/pacto/catalog')).toBe('see pacto.yaml at ghcr.io/trianalab/pacto/catalog');
  });
});

describe('every answer goes through it (lib/api.ts unwrap)', () => {
  const nested = () => ({ refusals: [{ code: rows[0].code, message: rows[0].message }], plans: [{ refused: { code: rows[1].code, message: rows[1].message } }], deep: { x: [{ y: { code: 'Any', message: rows[2].message } }] } });
  it('an answer, at any depth', async () => {
    mockFetch.mockResolvedValue(json(nested()));
    const got = await api.health();
    expect(messages(got)).toHaveLength(3);
    for (const m of messages(got)) expect(hits(m)).toEqual([]);
  });
  it('a refused call: its message and every refusal its body carries', async () => {
    mockFetch.mockResolvedValue(json({ status: 422, code: rows[3].code, detail: rows[3].message, message: rows[3].message, ...nested() }, 422));
    const e = await api.service('x').catch((x) => x);
    expect(hits(e.message)).toEqual([]);
  });
});
