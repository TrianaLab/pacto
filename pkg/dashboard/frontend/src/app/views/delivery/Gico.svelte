<script lang="ts">
  // The mockup's gico(): a gate type's icon (GI). A type the map has no icon for draws the contract check's.
  let { k }: { k: string } = $props();
</script>

<svg class="gi" viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" aria-hidden="true">{#if k === 'person'}<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>{:else if k === 'readiness'}<path d="M3 17a9 9 0 0 1 18 0"/><path d="M12 17l5-6"/>{:else if k === 'impact'}<circle cx="12" cy="12" r="8"/><circle cx="12" cy="12" r="3"/>{:else if k === 'soak'}<path d="M7 3h10M7 21h10M8 3c0 6 8 6 8 9s-8 3-8 9M16 3c0 6-8 6-8 9s8 3 8 9"/>{:else if k === 'budget'}<path d="M5 19L19 5"/><circle cx="7" cy="7" r="2.5"/><circle cx="17" cy="17" r="2.5"/>{:else if k === 'waves'}<path d="M2 9c3-3 6 3 10 0s7 3 10 0M2 15c3-3 6 3 10 0s7 3 10 0"/>{:else if k === 'auto'}<path d="M3 6l8 6-8 6zM12 6l8 6-8 6z"/>{:else if k === 'vuln'}<path d="M12 3l7 3v5c0 4.5-3 8-7 10-4-2-7-5.5-7-10V6z"/><path d="M9 12l2 2 4-4"/>{:else}<path d="M4 12l5 5L20 6"/>{/if}</svg>
