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
  import { showCur } from '../../kit/scope.ts';
  // teams: the Showing filter's teams on Now (null on the Stages and autonomy tabs: every Stage). History and Published keep
  // the teams Now shows and name them (shown), as the mockup's tabs draw no filter of their own
  let { cur, purpose, asOf, code = null, teams = null, shown = false }: { cur: string; purpose: string; asOf?: string; code?: CodeSpec | null; teams?: string[] | null; shown?: boolean } = $props();
  const items = $derived.by(() => { void nav.hash; const s = lbxSel('show').join(','); return dlvTabs.map(([l, h, n, k]) => [l, s ? `${h}?show=${encodeURIComponent(s)}` : h, n, k] as [string, string, null, string]); });
</script>

{#snippet show()}{#if teams}<ShowChip {teams} row={false} />{:else}<span class="more">Showing: <b>{(nav.hash, showCur())}</b></span>{/if}{/snippet}
<PageHeader title="Delivery" {asOf} {code} mid={teams || shown ? show : undefined} /><p class="purpose">{purpose}</p><Tabs {items} {cur} />
