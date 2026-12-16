<script lang="ts">
  // A service's Changes, or Check a change's picker when the name is no service or names several (what load read).
  import type { ComponentProps } from 'svelte';
  import ViewCheckChange from './ViewCheckChange.svelte';
  import ViewChanges from './ViewChanges.svelte';
  let { changes, pick }: { changes?: ComponentProps<typeof ViewChanges>; pick?: ComponentProps<typeof ViewCheckChange> } = $props();
</script>

{#if changes}<ViewChanges {...changes} />{:else}<ViewCheckChange {...pick} />{/if}
