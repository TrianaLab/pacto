<script lang="ts">
  // The mockup's copyable(): a value in mono with its full text in the title and a copy button. ponytail: a private copy
  // for the ops area while the entity worktree ports its own; M12's dead-code sweep keeps one.
  import { toast } from '../../ui.svelte.ts';
  let { full, shown }: { full: string; shown?: string } = $props();
  const copy = (e: Event) => { e.preventDefault(); navigator.clipboard?.writeText(full).catch(() => {}); toast('Copied ' + (full.length > 60 ? full.slice(0, 57) + '…' : full)); };
</script>

<span class="cp"><span class="mono" title={full}>{shown ?? full}</span><button type="button" class="cpb" data-copy={full} aria-label="Copy {full}" onclick={copy}>⧉</button></span>
