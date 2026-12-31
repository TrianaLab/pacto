import { describe, it, expect } from 'vitest';
import { flushSync } from 'svelte';
import { latest } from './resource.svelte.ts';
import { applyUpdates } from '../../lib/live.svelte.ts';

const deferred = <T>() => { let resolve!: (v: T) => void; const p = new Promise<T>((r) => (resolve = r)); return { p, resolve }; };
const tick = () => new Promise((r) => setTimeout(r, 0));

describe('latest (frontend-17)', () => {
  it('drops an answer that lands after a newer read started', async () => {
    const st = $state({ q: 'a' });
    const reads: Record<string, ReturnType<typeof deferred<string>>> = { a: deferred(), b: deferred() };
    let r!: ReturnType<typeof latest<string>>;
    const stop = $effect.root(() => { r = latest(() => reads[st.q].p, () => st.q); });
    flushSync();
    st.q = 'b'; flushSync();
    reads.b.resolve('B'); await tick();
    reads.a.resolve('A'); await tick();
    expect(r.value).toBe('B');
    stop();
  });

  it('keeps the last answer through a refresh of the same key, and clears it for another key', async () => {
    const st = $state({ q: 'a', n: 0 });
    let r!: ReturnType<typeof latest<string>>;
    const stop = $effect.root(() => { r = latest(() => { void st.n; return Promise.resolve(st.q + st.n); }, () => st.q); });
    flushSync(); await tick();
    expect(r.value).toBe('a0');
    st.n = 1; flushSync();
    expect(r.value, 'the old answer stays until the new one lands').toBe('a0');
    await tick();
    expect(r.value).toBe('a1');
    st.q = 'b'; flushSync();
    expect(r.value).toBeUndefined();
    stop();
  });

  // R16-15 (RC99): after Back up now the Backups card listed two backups while Metrics still said one: a section's read
  // (Metrics, Audit) kept its first answer because nothing it read changed. Every landed live tick re-runs it with the page
  it('R16-15: reads again on every landed live tick, keeping the answer on screen until the new one lands', async () => {
    let served = 1, reads = 0;
    let r!: ReturnType<typeof latest<number>>;
    const stop = $effect.root(() => { r = latest(() => { reads++; return Promise.resolve(served); }, () => 'box'); });
    flushSync(); await tick();
    expect(r.value).toBe(1);
    served = 2; applyUpdates(); flushSync();
    expect(r.value, 'the old answer stays until the new one lands').toBe(1);
    expect(r.loading, 'a refresh behind a drawn answer is not loading: no Waiting moves the page').toBe(false);
    await tick();
    expect(r.value).toBe(2);
    expect(reads).toBe(2);
    stop();
  });

  it('keeps a failure as its error', async () => {
    let r!: ReturnType<typeof latest<string>>;
    const stop = $effect.root(() => { r = latest(() => Promise.reject(new Error('down'))); });
    flushSync(); await tick();
    expect((r.error as Error).message).toBe('down');
    expect(r.loading).toBe(false);
    stop();
  });
});
