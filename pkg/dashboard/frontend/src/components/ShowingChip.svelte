<script>
  // "Showing: <team> ▾" (amendment 26g): the one filter of Home, Delivery and Metrics,
  // kept in the URL key `showing`. Your teams, other teams or everything; "clear"
  // goes back to the role default. A team picked here filters the page, it never says
  // who you are.
  import { api } from '../lib/api.ts';
  import { scope, myTeams, showingOf } from '../lib/scope.svelte.ts';
  import { replaceHashParams } from '../lib/hashQuery.svelte.ts';
  import Listbox from '../lib/primitives/Listbox.svelte';

  let { showing = undefined } = $props();

  const value = $derived(showingOf(showing));
  const fallback = $derived(showingOf(undefined));
  let owners = $state.raw([]);
  $effect(() => {
    api.fleetEntities({ kinds: ['owner'], limit: 200 })
      .then((r) => { owners = (r.entities ?? []).map((e) => ({ value: e.key, label: e.label || e.key })); })
      .catch(() => { owners = []; });
  });
  // A searchable multi-select listbox (amendments 26h, 26i): Everything first (it clears),
  // then your teams and the other teams; several make one comma list in the URL.
  const values = $derived(value === 'all' ? [] : value.split(','));
  const options = $derived([
    ...(myTeams() ? [{ value: 'mine', label: `Your teams (${scope.me.teams.map((t) => t.label).join(', ')})` }] : []),
    ...owners,
    ...values.filter((v) => v !== 'mine' && !owners.some((o) => o.value === v)).map((v) => ({ value: v, label: v })),
  ]);
  const pick = (vs) => {
    const next = vs.length ? vs.join(',') : 'all';
    replaceHashParams({ showing: next === fallback ? null : next });
  };
</script>

<span class="showing" data-testid="showing-chip">
  <span aria-hidden="true">Showing:</span>
  <Listbox label="Showing:" multiple {values} {options} searchable onchangeValues={pick} />
  {#if value !== fallback}<button type="button" class="link-btn" data-testid="showing-clear" onclick={() => replaceHashParams({ showing: null })}>clear</button>{/if}
</span>

<style>
  .showing { display: inline-flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1); min-inline-size: 0; max-inline-size: 100%; }
  .link-btn { border: 0; background: none; padding: 0; color: var(--c-accent); font: inherit; font-size: var(--text-xs); cursor: pointer; text-decoration: underline; }
  @media (pointer: coarse) { .link-btn { min-block-size: 44px; } }
</style>
