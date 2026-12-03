<script lang="ts">
  // The changes area's page: Check a change, a service's Changes or an external system's Changes, by what load read.
  import ViewCheckChange from './ViewCheckChange.svelte';
  import ViewChanges from './ViewChanges.svelte';
  import ViewExtChanges from './ViewExtChanges.svelte';
  let p: any = $props();
</script>

{#if p.kind === 'svc'}<ViewChanges {...p} />{:else if p.kind === 'ext'}<ViewExtChanges {...p} />{:else}<ViewCheckChange miss={p.miss} several={p.several} list={p.list} pool={p.pool} />{/if}
