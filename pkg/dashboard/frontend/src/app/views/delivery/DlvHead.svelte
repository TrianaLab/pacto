<script lang="ts">
  // The mockup's dlvHead(): Delivery's header, its purpose and its tabs (Now, History, Published). The Showing filter, when
  // the page draws it, sits in the header row (the mockup's showMount); the tabs keep it, so Now shows the same teams after
  // a visit to History or Published.
  import PageHeader from '../../PageHeader.svelte';
  import Tabs from '../../kit/Tabs.svelte';
  import ShowChip from '../home/ShowChip.svelte';
  import { dlvTabs } from './delivery.ts';
  import { lbxSel } from '../../kit/kit.ts';
  import { nav, type CodeSpec } from '../../ui.svelte.ts';
  // teams: the Showing filter's teams on Now, History and Published (null on the Stages and autonomy tabs: every Stage)
  let { cur, purpose, asOf, code = null, teams = null }: { cur: string; purpose: string; asOf?: string; code?: CodeSpec | null; teams?: string[] | null } = $props();
  const items = $derived.by(() => { void nav.hash; const s = lbxSel('show').join(','); return dlvTabs.map(([l, h, n, k]) => [l, s ? `${h}?show=${encodeURIComponent(s)}` : h, n, k] as [string, string, null, string]); });
</script>

{#snippet show()}{#if teams}<ShowChip {teams} row={false} />{/if}{/snippet}
<PageHeader title="Delivery" {asOf} {code} mid={teams ? show : undefined} /><p class="purpose">{purpose}</p><Tabs {items} {cur} />
