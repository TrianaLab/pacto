<script lang="ts">
  // showChip(): the Showing filter on Home, one multi listbox over your teams and the other teams, in the
  // address as ?show=. Child installations are listed under Installations on Home; the map cannot scope to one, so they
  // are not offered here.
  import { inTeamForm, sameTeam } from '../../../lib/team.ts';
  import Lbx from '../../kit/Lbx.svelte';
  import LbxChips from '../../kit/LbxChips.svelte';
  import { lbxSel, withQ, pathOf } from '../../kit/kit.ts';
  import { scope, showCur, LENS_SHOW, homeHref, platformMember } from '../../kit/scope.ts';
  import { nav } from '../../ui.svelte.ts';
  import { teamKey } from '../../data/facts.ts';
  // row: on its own row (Home); false in a page header row, as showMount puts it on Delivery and Metrics
  let { teams, row = true }: { teams: string[]; row?: boolean } = $props();
  const sh = $derived((nav.hash, lbxSel('show').filter((v) => !LENS_SHOW.has(v))));
  const mine = $derived(scope.teams);
  // D12: a member of team platform reads everything by default, so Everything is what the filter shows picked
  const cur = $derived(sh.length ? sh : platformMember() ? ['all'] : mine.slice(0, 1));
  // R4-20, R8-17 (RC32): the one exit back to your own scope changes only the scope through the one page state (homeHref on
  // Home): the lens stays, unless it is a fleet lens whose objects belong to no team; your own team alone is no place to go back from
  // the exit's address, re-read on every change of the address, so it never holds the state it was drawn on
  const exitHref = $derived((nav.hash, pathOf() === '/' ? homeHref({ show: '' }) : withQ(pathOf(), { show: '' })));
  // R6-20 (RC32): a lens never changes the scope (kit/scope.ts lensHref), so only a scope that is not yours is a place to go
  // back from: the lens has its one exit on the lens banner, and "back to your team" never shows while on your team
  // R9-11 (RC32): leaving a scope works under every lens; under a fleet lens (No owner) it leaves that lens too (homeHref)
  const away = $derived(sh.length > 0 && !(sh.length === 1 && mine.includes(sh[0])));
  // showRefocus: the clear link goes away, so focus lands on the filter it reset
  const refocus = () => requestAnimationFrame(() => document.querySelector<HTMLElement>('.show-f .show-btn')?.focus());
  // R5-18: one team is one row under its one name (the identity record's key: checkout, never also checkout-team and
  // team/checkout), and a spelling of one of your teams is no other team
  const one = (ts: string[]) => { const by = new Map<string, string>(); for (const t of ts) { const k = teamKey(t), was = by.get(k); if (!was || inTeamForm(t) || (!inTeamForm(was) && t.length < was.length)) by.set(k, t); } return [...by.values()]; };
  const groups = $derived([['Your teams', mine.map((t, i) => [t, i ? t : `${t} (your team)`])], ['Other teams', one(teams.filter((t) => !mine.some((m) => sameTeam(m, t)))).sort().map((t) => [t, t])]] as [string, [string, string][]][]);
</script>

{#snippet chip()}<Lbx id="show" key="show" label="Showing" multi allV="all" sel={cur} {groups} cls="show-f" btnCls="show-btn" popCls="show-pop" qCls="show-q" ph="Find a team">
  {#snippet sum()}Showing: <b>{(nav.hash, showCur())}</b>{/snippet}
  {#snippet after()}{#if away}<span class="more" aria-hidden="true">{' · '}</span><a class="show-clear" href={exitHref} onclick={refocus} data-scope-exit>{platformMember() ? 'back to everything' : 'back to your team'}</a>{/if}{#if sh.length > 1}<LbxChips items={[['show', 'showing', (v: string) => v.replace(/^inst:/, '')]]} />{/if}{/snippet}
</Lbx>{/snippet}
{#if row}<div class="show-row" id="show-row">{@render chip()}</div>{:else}{@render chip()}{/if}
