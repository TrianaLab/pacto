<script lang="ts">
  // A stand-in page for RenderView's refresh test (R17-11): a drawer the person opened, a sign-in typed into, and a check
  // derived from the page's data, each counting how often it mounts or re-runs.
  import { onMount } from 'svelte';
  import { modal } from '../kit/modal.ts';
  let { src, n }: { src: { fields: string[] }; n: number } = $props();
  export const runs = { mounts: 0, checks: 0 };
  (globalThis as { __drawerProbe?: typeof runs }).__drawerProbe ??= runs;
  const count = (globalThis as { __drawerProbe?: typeof runs }).__drawerProbe!;
  onMount(() => { count.mounts++; });
  let open = $state(true);
  $effect(() => { void src.fields; count.checks++; });
</script>

<h1 class="probe">{n}</h1>
{#if open}<div role="dialog" class="drawer" aria-modal="true" use:modal aria-label="Review and publish"><form><input name="signin" aria-label="Sign in" /></form><button type="button" onclick={() => (open = false)}>Close</button></div>{/if}
