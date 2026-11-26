<script>
  import { fleetEntityUrl } from '../lib/router.ts';
  import { formatCount } from '../lib/format.ts';
  import { provisionRows } from '../lib/provision.ts';

  // What a provision plan would change, folded: one row per resource, deletes
  // and destructive changes first with what a person decides. A row opens the
  // offering's page. Nothing renders for a plan without provisioning.
  let { plan = null } = $props();
  const rows = $derived(provisionRows(plan));
  const unknown = $derived(plan?.provision?.unknown ?? []);
</script>

{#if rows.length || unknown.length}
  <details class="disclosure pc" data-testid="provision-changes">
    <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span><strong>Provisioning</strong> <span class="t-meta">{formatCount(rows.length)} resource change{rows.length === 1 ? '' : 's'}{#if plan.provision.environment}{' '}in <bdi>{plan.provision.environment}</bdi>{/if}</span></summary>
    <ul class="pc-list t-body-2">
      {#each rows as r, i (`${r.where}:${i}`)}
        <li class="pc-row" class:pc-hot={r.destructive || r.action === 'delete'} data-testid="provision-change">
          <a class="pc-link" href={fleetEntityUrl('offering', r.offering)} title={`${r.action} ${r.kind} ${r.where}, offering ${r.offering}`}>
            <strong class="pc-action">{r.action}</strong>
            <span class="pc-kind" class:pc-muted={!r.reported}>{r.kind}</span>
            <bdi class="pc-where" title={r.where}>{r.where}</bdi>
            <span class="t-meta">offering <bdi>{r.offering}</bdi>{#if r.class}, class <bdi>{r.class}</bdi>{/if}{#if r.fields}, changes <bdi>{r.fields}</bdi>{/if}</span>
          </a>
          {#if r.question}<p class="pc-question">{r.question}</p>{/if}
        </li>
      {/each}
    </ul>
    {#each unknown as u, i (i)}<p class="t-meta pc-unknown">Not known: <bdi>{u}</bdi></p>{/each}
  </details>
{/if}

<style>
  .pc { container-type: inline-size; min-inline-size: 0; }
  .pc > summary { gap: var(--sp-1) var(--sp-2); flex-wrap: wrap; }
  .pc-list { list-style: none; margin: var(--sp-1) 0 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; }
  .pc-row { display: flex; flex-direction: column; gap: 2px; min-inline-size: 0; }
  .pc-link { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px var(--sp-2); color: inherit; text-decoration: none; min-block-size: 24px; min-inline-size: 0; }
  .pc-link:hover .pc-where, .pc-link:focus-visible .pc-where { color: var(--c-accent); text-decoration: underline; }
  .pc-action { min-inline-size: 7ch; }
  .pc-hot .pc-action { color: var(--c-warn); }
  .pc-where, .pc-kind { overflow-wrap: anywhere; min-inline-size: 0; font-family: var(--font-mono); }
  .pc-kind.pc-muted { color: var(--c-text-3); font-family: inherit; }
  .pc-question, .pc-unknown { margin: 0; overflow-wrap: anywhere; }
  .pc-question { color: var(--c-text-2); }
  @media (pointer: coarse) { .pc-link, .pc > summary { min-block-size: 44px; } }
</style>
