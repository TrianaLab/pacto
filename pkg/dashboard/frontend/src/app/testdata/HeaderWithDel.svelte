<script lang="ts">
  // a page header that owns its owner line and carries a DelMenu (PageHeader.test.ts)
  import PageHeader from '../PageHeader.svelte';
  import DelMenu from '../kit/DelMenu.svelte';
  import type { DelItem } from '../kit/del.ts';
  let { items, owner }: { items: DelItem[]; owner?: string } = $props();
</script>

<PageHeader title="go-http" verdict="Two services use it." {owner}>{#snippet actions()}<DelMenu {items} />{/snippet}</PageHeader>
