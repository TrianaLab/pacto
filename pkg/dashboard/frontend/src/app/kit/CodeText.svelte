<script lang="ts">
  // CodeText: a served text whose `backticked` spans are a key, a command, a duration or a placeholder (the operator
  // chart's values.schema.json descriptions): each span draws as code, the rest as words, so copy-lint reads the words
  // as prose and never a chart key as copy (chartDescriptions.copy.test.ts holds every description to that rule)
  let { text }: { text: string } = $props();
  const parts = $derived(text.split(/`([^`]+)`/));
</script>

{#each parts as p, i (i)}{#if i % 2}<code>{p}</code>{:else}{p}{/if}{/each}
