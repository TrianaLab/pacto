<script lang="ts">
  // The mockup's dlvHead(): Delivery's header, its purpose and its tabs (Now, History, Published).
  import PageHeader from '../../PageHeader.svelte';
  import Tabs from '../../kit/Tabs.svelte';
  import { dlvTabs } from './delivery.ts';
  let { cur, purpose, asOf }: { cur: string; purpose: string; asOf?: string } = $props();
</script>

<PageHeader title="Delivery" {asOf} /><p class="purpose">{purpose}</p><Tabs items={dlvTabs} {cur} />
