<script lang="ts">
  // apAll: one prompt to fix every item of a list (fixAllSpec), the biggest payoff first.
  import { openDialog, prompts, apId, type PromptSpec } from '../ui.svelte.ts';
  let { spec, label = 'Ask an agent to fix all of these' }: { spec: PromptSpec; label?: string } = $props();
  const id = apId();
  $effect(() => {
    prompts.set(id, spec);
    return () => prompts.delete(id);
  });
</script>

<span class="ap ap-all"><button type="button" class="btn sm apall" data-ap-prev={id} aria-haspopup="dialog" onclick={(e) => { e.preventDefault(); e.stopPropagation(); openDialog({ kind: 'prompt', spec }); }}><svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="8" y="8" width="13" height="13" rx="2"/><path d="M16 8V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3"/><path d="m12 13 2 2-2 2M16 17h2"/></svg><span>{label}</span></button></span>
