// The facts client's test seam: serveFacts answers GET /api/facts (api.facts) from a table of the server's answers keyed by
// key and scope (or by the bare key, for every scope), as the Go handler answers them (data/testdata/facts-demo.json is the demo's, written by examples/demo
// TestFactsGolden from the real handler). settle waits until every fact a mounted component asked for has answered.
import { vi } from 'vitest';
import { flushSync } from 'svelte';
import { api } from '../../lib/api.ts';
import { forget } from './core.ts';
import { dropFacts, type Fact } from './fact.svelte.ts';

export type Served = Record<string, Omit<Fact, 'key' | 'scope' | 'asOf'> & { key?: string }>;
// scopeKey: a table key, key|team|domain|env|cluster|object (empty fields kept), as factsGolden writes it
export const scopeKey = (key: string, q: { team?: string; domain?: string; env?: string; cluster?: string; object?: string }) => [key, q.team ?? '', q.domain ?? '', q.env ?? '', q.cluster ?? '', q.object ?? ''].join('|');

export function serveFacts(table: Served) {
  forget();
  dropFacts();
  return vi.spyOn(api, 'facts').mockImplementation(async (q) => ({
    facts: (q.keys ?? '').split(',').filter(Boolean).map((k) => {
      const f = table[scopeKey(k, q)] ?? table[k]; // a bare key answers every scope
      const rows = f ? (q.rows != null && q.rows >= 0 ? (f.rows ?? []).slice(0, q.rows) : f.rows ?? []) : [];
      return f ? { ...f, key: k, rows, more: rows.length < f.total, scope: {}, asOf: '' } : { key: k, total: 0, known: false, rows: [], unit: '', scope: {}, asOf: '' };
    }),
  }) as never);
}

export async function settle() {
  for (let i = 0; i < 4; i++) { await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); flushSync(); }
}
