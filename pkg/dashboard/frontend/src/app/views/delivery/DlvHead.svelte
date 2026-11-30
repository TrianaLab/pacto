<script lang="ts">
  // The mockup's dlvHead(): Delivery's header, its purpose and its tabs (Now, History, Published).
  import PageHeader from '../../PageHeader.svelte';
  import Tabs from '../../kit/Tabs.svelte';
  import { dlvTabs } from './delivery.ts';
  import type { CodeSpec } from '../../ui.svelte.ts';
  let { cur, purpose, asOf, code = null }: { cur: string; purpose: string; asOf?: string; code?: CodeSpec | null } = $props();
</script>

<PageHeader title="Delivery" {asOf} {code} /><p class="purpose">{purpose}</p><Tabs items={dlvTabs} {cur} />
