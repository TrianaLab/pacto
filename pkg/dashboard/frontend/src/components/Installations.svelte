<script>
  // Installations (#600 P37b): the installation this dashboard reads, on top of Home showing
  // everything and of the full-screen map, from /api/capabilities: its profile, how many
  // clusters it reads and how many wait for approval, and whether it delivers. A value the
  // host did not report is unknown, never zero.
  import { formatCount, countOf } from '../lib/format.ts';
  import { fleetEntityUrl, fleetSourcesUrl } from '../lib/router.ts';
  import Fold from './Fold.svelte';

  /** domains: the overview's byDomain rows, for the installation › domain › service fold. */
  /** @type {{ installation?: any, domains?: any[] }} */
  let { installation = null, domains = [] } = $props();
  const named = $derived(domains.filter((d) => d.domain));

  const c = $derived(installation?.clusters ?? null);
  const profile = $derived(installation?.profile?.value?.join(', ') || '');
  const delivers = $derived(installation?.delivery?.enabled);
</script>

<section class="inst" aria-labelledby="inst-h" data-landmark="installations" data-testid="installations">
  <h2 id="inst-h" class="t-label">Installations</h2>
  {#if !installation}
    <p class="t-meta">This host reports no installation, so it is unknown.</p>
  {:else}
    <ul class="inst-l">
      <li class="inst-c">
        <b>This installation</b>
        {#if profile}<span class="t-meta" title={installation.profile.source}>profile {profile}</span>{/if}
        <span title={c?.source ?? ''}>{c?.joined == null ? 'clusters unknown' : countOf(c.joined, 'cluster')}{#if c?.pending}{' · '}<a href={fleetSourcesUrl()}>{formatCount(c.pending)} waiting for approval</a>{/if}</span>
        <span class="t-meta" title={installation.delivery?.source ?? ''}>{delivers === true ? 'delivers' : delivers === false ? 'does not deliver' : 'delivery unknown'}</span>
      </li>
    </ul>
    {#if named.length}
      <Fold title="installation › domain › service" meta="each installation and its domains" level={3} testid="installation-domains">
        <p class="t-body-2"><b>This installation</b>: {#each named as d, i (d.domain)}{i ? ', ' : ''}<a href={fleetEntityUrl('domain', d.domain)}><bdi>{d.domain}</bdi></a> ({formatCount(d.services)}){/each}</p>
      </Fold>
    {/if}
  {/if}
</section>

<style>
  .inst { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; }
  .inst h2, .inst p { margin: 0; }
  .inst-l { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: var(--sp-2); }
  .inst-c { display: inline-flex; flex-wrap: wrap; align-items: baseline; gap: 0 var(--sp-2); padding: var(--sp-1) var(--sp-2); border: 1px solid var(--c-border); border-radius: var(--radius-pill); min-inline-size: 0; overflow-wrap: anywhere; }
</style>
