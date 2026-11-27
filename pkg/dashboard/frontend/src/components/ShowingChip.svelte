<script>
  // "Showing: <team> ▾" (amendment 26g): the one filter of Home, Delivery and Metrics,
  // kept in the URL key `showing`. Your teams, any other team or everything; "clear"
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
  // A searchable listbox with Everything first (amendment 26h), then your teams and the
  // other teams. The role default is the '' option.
  const options = $derived([
    ...(myTeams() ? [{ value: 'all', label: 'Everything' }, { value: '', label: `Your teams (${scope.me.teams.map((t) => t.label).join(', ')})` }] : [{ value: '', label: 'Everything' }]),
    ...owners,
    ...(value !== 'mine' && value !== 'all' && !owners.some((o) => o.value === value) ? [{ value, label: value }] : []),
  ]);
  const pick = (v) => replaceHashParams({ showing: !v || v === fallback ? null : v });
</script>

<span class="showing" data-testid="showing-chip">
  <span aria-hidden="true">Showing:</span>
  <Listbox label="Showing:" value={value === fallback ? '' : value} {options} searchable onchange={pick} />
  {#if value !== fallback}<button type="button" class="link-btn" data-testid="showing-clear" onclick={() => pick(fallback)}>clear</button>{/if}
</span>

<style>
  .showing { display: inline-flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1); min-inline-size: 0; max-inline-size: 100%; }
  .link-btn { border: 0; background: none; padding: 0; color: var(--c-accent); font: inherit; font-size: var(--text-xs); cursor: pointer; text-decoration: underline; }
  @media (pointer: coarse) { .link-btn { min-block-size: 44px; } }
</style>
