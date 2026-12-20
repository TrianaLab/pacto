<script lang="ts">
  // ap(): one affordance everywhere, a quiet icon button that opens the prompt to paste into an agent.
  // The prompt text comes from the server's template set; the button only carries it. Cold test 13 M7 and 14 M14: its
  // accessible name is "Agent prompt" alone, so a search for the page's primary action never finds it first; its goal is
  // its description (title).
  import { openDialog, prompts, apId, type PromptSpec } from './ui.svelte.ts';
  let { spec }: { spec: PromptSpec } = $props();
  const l = 'Agent prompt';
  const id = apId();
  $effect(() => {
    prompts.set(id, spec);
    return () => prompts.delete(id);
  });
</script>

<span class="ap ap-text"><button type="button" class="btn apb" data-ap-prev={id} aria-haspopup="dialog" aria-label={l} title="A prompt for your coding agent: {spec.goal}" onclick={(e) => { e.preventDefault(); e.stopPropagation(); openDialog({ kind: 'prompt', spec }); }}><svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="8" y="8" width="13" height="13" rx="2"/><path d="M16 8V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3"/><path d="m12 13 2 2-2 2M16 17h2"/></svg><span class="apl" aria-hidden="true">{l}</span></button></span>
