<script module lang="ts">
  import { G } from '../../kit/kit.ts';
  const T: Record<string, string> = { ok: 'ok', verified: 'ok', done: 'ok', 'in-range': 'ok', warn: 'warn', partial: 'warn', unverified: 'err', err: 'err', 'out-of-range': 'err', 'not-done': 'err', error: 'err', warning: 'warn', unknown: 'unknown', unsigned: 'unknown', unresolved: 'err', deferred: 'unknown', expired: 'warn', pass: 'ok', fail: 'err', skip: 'unknown' };
  export const swTone = (s: string) => T[s] || 'unknown';
  export { G };
</script>

<script lang="ts">
  // The mockup's sw(): a status word with its glyph; anything it does not know reads unknown.
  let { status, word }: { status: string; word?: string } = $props();
  const t = $derived(swTone(status));
</script>

<span class="stw"><span class="g g-{t}">{G[t]}</span>{word || status}</span>
