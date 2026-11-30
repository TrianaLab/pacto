<script lang="ts">
  // The mockup's showChip(): the Showing filter on Home, one multi listbox over your teams and the other teams, in the
  // address as ?show=. Child installations arrive with federation (515-S14), so their group is not offered yet.
  import Lbx from '../../kit/Lbx.svelte';
  import LbxChips from '../../kit/LbxChips.svelte';
  import { lbxSel, withQ, pathOf } from '../../kit/kit.ts';
  import { scope, showCur } from '../../kit/scope.ts';
  import { nav } from '../../ui.svelte.ts';
  let { teams }: { teams: string[] } = $props();
  const sh = $derived((nav.hash, lbxSel('show')));
  const mine = $derived(scope.teams);
  const cur = $derived(sh.length ? sh : mine.slice(0, 1));
  const groups = $derived([['Your teams', mine.map((t) => [t, t])], ['Other teams', teams.filter((t) => !mine.includes(t)).sort().map((t) => [t, t])]] as [string, [string, string][]][]);
</script>

<div class="show-row" id="show-row"><Lbx id="show" key="show" label="Showing" multi allV="all" sel={cur} {groups} cls="show-f" btnCls="show-btn" popCls="show-pop" qCls="show-q" ph="Find a team or installation">
  {#snippet sum()}Showing: <b>{(nav.hash, showCur())}</b>{/snippet}
  {#snippet after()}{#if sh.length}<a class="show-clear" href={withQ(pathOf(), { show: '' })}>· clear</a>{/if}{#if sh.length > 1}<LbxChips items={[['show', 'showing', (v: string) => v.replace(/^inst:/, '')]]} />{/if}{/snippet}
</Lbx></div>
