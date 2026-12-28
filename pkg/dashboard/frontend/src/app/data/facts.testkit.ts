// The facts client's test seam: serveFacts answers GET /api/facts (api.facts) from a table of the server's answers keyed by
// key and scope (or by the bare key, for every scope), as the Go handler answers them (data/testdata/facts-demo.json is the demo's, written by examples/demo
// TestFactsGolden from the real handler). settle waits until every fact a mounted component asked for has answered.
import { vi } from 'vitest';
import { flushSync } from 'svelte';
import { api } from '../../lib/api.ts';
import { forget } from './core.ts';
import { dropFacts, fromWire, type Wire } from './fact.svelte.ts';
import { factsBusy } from './fact.svelte.ts';

export type Served = Record<string, Omit<Wire, 'key' | 'scope' | 'asOf'> & { key?: string }>;
// scopeKey: a table key, key|team|domain|env|cluster|object (empty fields kept), as factsGolden writes it
export const scopeKey = (key: string, q: { team?: string; domain?: string; env?: string; cluster?: string; object?: string }) => [key, q.team ?? '', q.domain ?? '', q.env ?? '', q.cluster ?? '', q.object ?? ''].join('|');

export function serveFacts(table: Served) {
  forget();
  dropFacts();
  return vi.spyOn(api, 'facts').mockImplementation(async (q) => ({
    facts: (q.keys ?? '').split(',').filter(Boolean).map((k) => {
      // a key|team|domain|env|cluster|object|service entry answers one service's slice; a bare key answers every scope
      const f = (q.service ? table[`${scopeKey(k, q)}|${q.service}`] : undefined) ?? table[scopeKey(k, q)] ?? table[k];
      // one page of the rows, as the handler pages them (offset, rows)
      const off = q.offset ?? 0, all = f?.rows ?? [];
      const rows = q.rows != null && q.rows >= 0 ? all.slice(off, off + q.rows) : all.slice(off);
      return f ? { ...f, key: k, rows, more: off + rows.length < f.total, scope: {}, asOf: '' } : { key: k, total: 0, known: false, rows: [], unit: '', scope: {}, asOf: '' };
    }),
  }) as never);
}

// A read lands after turns of the event loop (the request batch, the request, its answer), never after a count of
// microtasks: a test that counts them races the client (facts.settle.arch.test.ts holds every facts test to this one).
// Under fake timers a turn is advancing them by 0, which runs the due timers and the microtasks between them.
// factsIdle: for a test that must not yield to the event loop (a hashchange it set would land mid-test): microtasks
// until no fact read is queued or on its way, by the client's own count, never a guessed number of them
export async function factsIdle() {
  await Promise.resolve();
  for (let i = 0; i < 100_000 && factsBusy(); i++) await Promise.resolve();
  flushSync();
}
export async function settle() {
  for (let i = 0; i < 4; i++) { await Promise.resolve(); if (vi.isFakeTimers()) await vi.advanceTimersByTimeAsync(0); else await new Promise((r) => setTimeout(r, 0)); flushSync(); }
}

// asRows: a test's rows as the server's fact rows, through the client's one adapter (fromWire): opaque to every page, read by
// data/factRows.ts
export const asRows = (...xs: string[]) => { const f = fromWire({ key: 'test', known: true, total: xs.length, rows: xs } as Wire); return f.state === 'known' ? f.rows : []; };
