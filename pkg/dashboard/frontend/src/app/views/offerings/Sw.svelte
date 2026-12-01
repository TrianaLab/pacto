<script lang="ts">
  // The mockup's sw(): a status glyph with its word. ponytail: a private copy for the catalog area while the entity and
  // ops worktrees port their own; M12's dead-code sweep keeps one.
  import { G } from '../../kit/kit.ts';
  let { status, word }: { status: string; word?: string } = $props();
  const T: Record<string, string> = { ok: 'ok', warn: 'warn', err: 'err', unknown: 'unknown' };
  const t = $derived(T[status] || 'unknown');
</script>

<span class="stw"><span class="g g-{t}">{G[t]}</span>{word || status}</span>
