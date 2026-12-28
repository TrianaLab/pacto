<script lang="ts">
  // a page header that owns its owner line and carries a DelMenu (PageHeader.test.ts); inMore hands the items to the
  // header's More (PageHeader dels)
  import PageHeader from '../PageHeader.svelte';
  import DelMenu from '../kit/DelMenu.svelte';
  import { delOwner, type DelItem } from '../kit/del.ts';
  let { items, owner, inMore = false }: { items: DelItem[]; owner?: string; inMore?: boolean } = $props();
</script>

{#snippet more()}<a class="ovm-i" href="#/a">Open it</a>{/snippet}
{#if inMore}<PageHeader title="go-http" verdict="Two services use it." {owner} {more} dels={items} />
{:else}<PageHeader title="go-http" verdict="Two services use it." {owner}>{#snippet actions()}<DelMenu {items} owner={delOwner(items)} />{/snippet}</PageHeader>{/if}
