<script lang="ts">
  // prose(): a server message with its commands and codes set as code, so a person reads the words and copies the rest
  // ('approve or remove it (pacto cluster list)'; 'CONSUMER_EVIDENCE_STALE').
  let { s }: { s: string } = $props();
  const parts = $derived(s.split(/(\bpacto [a-z][a-z-]+(?: [a-z][\w./:<>-]*)*|\b[A-Z][A-Z0-9]*_[A-Z0-9_]*[A-Z0-9]\b)/));
</script>

{#each parts as p, i (i)}{#if i % 2}<code>{p}</code>{:else}{p}{/if}{/each}
