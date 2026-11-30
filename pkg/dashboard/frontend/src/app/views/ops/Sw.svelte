<script lang="ts">
  // The mockup's sw(): a status glyph with its word. ponytail: a private copy for the ops area while the entity
  // worktree ports its own (src/app/views/entity/Sw.svelte); M12's dead-code sweep keeps one.
  import { G } from '../../kit/kit.ts';
  let { status, word }: { status: string; word?: string } = $props();
  const T: Record<string, string> = { ok: 'ok', verified: 'ok', done: 'ok', 'in-range': 'ok', warn: 'warn', partial: 'warn', unverified: 'err', err: 'err', 'out-of-range': 'err', 'not-done': 'err', error: 'err', warning: 'warn', unknown: 'unknown', unsigned: 'unknown', unresolved: 'err', deferred: 'unknown', expired: 'warn' };
  const t = $derived(T[status] || 'unknown');
</script>

<span class="stw"><span class="g g-{t}">{G[t]}</span>{word || status}</span>
