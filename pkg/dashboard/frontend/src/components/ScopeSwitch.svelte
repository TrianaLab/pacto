<script lang="ts">
  // The scope switch (Decision 8): Me, My teams or Fleet, kept in this browser. Me needs
  // a signed-in person; My teams needs a team that is theirs or one the reader chooses
  // here. Chosen teams are labelled "chosen by you" and only ever filter, never identify.
  import { api } from '../lib/api.ts';
  import { scope, setScope, setChosenTeams, canScope, type Scope } from '../lib/scope.svelte.ts';

  let { idPrefix = 'scope' }: { idPrefix?: string } = $props();

  const signedIn = $derived(!!scope.me?.signedIn);
  const derivedTeams = $derived(scope.me?.teams ?? []);
  // With no team of their own, My teams opens the chooser instead of a dead filter.
  const chooser = $derived(derivedTeams.length === 0);
  const popId = $derived(`${idPrefix}-teams`);

  let text = $state('');
  let owners = $state<{ key: string; label: string }[]>([]);
  let loadError = $state('');
  let popEl = $state<HTMLElement | null>(null);

  async function loadOwners() {
    try {
      const r = await api.fleetEntities({ kinds: ['owner'], text: text || undefined, limit: 50 });
      owners = (r.entities ?? []).map((e) => ({ key: e.key, label: e.label || e.key }));
      loadError = '';
    } catch (e) {
      loadError = e instanceof Error ? e.message : String(e);
    }
  }

  function toggle(key: string, on: boolean) {
    setChosenTeams(on ? [...scope.chosen, key] : scope.chosen.filter((k) => k !== key));
  }

  function pick(v: Scope) {
    if (canScope(v)) setScope(v);
  }

  function done() {
    if (scope.chosen.length) setScope('teams');
    popEl?.hidePopover?.();
  }

  const meTip = $derived(signedIn ? 'The services where you are the DRI or a contact' : 'Sign in to see your own services');
  const teamsTip = $derived(chooser
    ? (scope.chosen.length ? `Teams chosen by you: ${scope.chosen.join(', ')}` : 'Choose your teams')
    : `Your teams: ${derivedTeams.map((t) => t.label).join(', ')}`);
</script>

<div class="scope" role="group" aria-labelledby="{idPrefix}-l" data-testid="scope-switch">
  <span class="scope-l" id="{idPrefix}-l">Scope</span>
  <button type="button" class="seg" aria-pressed={scope.value === 'me'} aria-disabled={!canScope('me')}
    title={meTip} onclick={() => pick('me')}>Me</button>
  {#if chooser}
    <button type="button" class="seg" aria-pressed={scope.value === 'teams' && canScope('teams')} title={teamsTip}
      popovertarget={popId} onclick={() => { if (!owners.length) loadOwners(); }}>My teams</button>
  {:else}
    <button type="button" class="seg" aria-pressed={scope.value === 'teams'} title={teamsTip} onclick={() => pick('teams')}>My teams</button>
  {/if}
  <button type="button" class="seg" aria-pressed={scope.value === 'fleet'} title="Every service" onclick={() => pick('fleet')}>Fleet</button>
</div>

{#if chooser}
  <div id={popId} class="scope-pop" popover bind:this={popEl} aria-labelledby="{popId}-h" data-testid="scope-teams">
    <h2 class="t-label" id="{popId}-h">Choose your teams</h2>
    <p class="t-meta">{signedIn ? 'No contract or owner policy names you yet.' : 'Nobody is signed in.'} The teams you choose stay in this browser, chosen by you.</p>
    <input class="input" type="search" placeholder="Search teams" aria-label="Search teams" bind:value={text} oninput={loadOwners} />
    {#if loadError}<p class="t-meta" role="alert">Can’t list the teams: {loadError}</p>{/if}
    <ul>
      {#each owners as o (o.key)}
        <li><label><input type="checkbox" checked={scope.chosen.includes(o.key)} onchange={(e) => toggle(o.key, e.currentTarget.checked)} /> <bdi>{o.label}</bdi></label></li>
      {/each}
    </ul>
    <button type="button" class="btn" onclick={done}>Done</button>
  </div>
{/if}

<style>
  .scope { display: inline-flex; align-items: center; gap: 2px; flex-wrap: wrap; }
  .scope-l { font-size: var(--text-xs); color: var(--c-text-3); margin-right: var(--sp-1); }
  .seg {
    min-height: 32px; padding: 0 var(--sp-2); border: 1px solid var(--c-border); background: var(--c-surface);
    color: var(--c-text-2); font: inherit; font-size: var(--text-sm); cursor: pointer; white-space: nowrap;
  }
  .seg:first-of-type { border-radius: var(--radius-sm) 0 0 var(--radius-sm); }
  .seg:last-of-type { border-radius: 0 var(--radius-sm) var(--radius-sm) 0; }
  .seg[aria-pressed='true'] { background: var(--c-accent-bg); color: var(--c-text); border-color: var(--c-accent); }
  .seg[aria-disabled='true'] { color: var(--c-text-3); cursor: not-allowed; }
  @media (pointer: coarse) { .seg { min-height: 44px; } }
  .scope-pop {
    inline-size: min(22rem, calc(100vw - 2 * var(--sp-3))); max-block-size: 70vh; overflow: auto;
    padding: var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-sm);
    background: var(--c-surface-raised); color: var(--c-text); box-shadow: var(--shadow-md);
  }
  .scope-pop h2 { margin: 0 0 var(--sp-1); }
  .scope-pop p { margin: 0 0 var(--sp-2); }
  .scope-pop ul { list-style: none; margin: var(--sp-2) 0; padding: 0; }
  .scope-pop li label { display: flex; gap: var(--sp-2); align-items: center; min-height: 32px; overflow-wrap: anywhere; }
</style>
