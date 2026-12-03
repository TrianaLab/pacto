<script>
  import IdentityBadge from './IdentityBadge.svelte';
  import ProvenanceMark from './ProvenanceMark.svelte';
  import { publisherSourceLabel } from '../lib/publisherSource.ts';
  import CardList from './CardList.svelte';
  import Copyable from './Copyable.svelte';
  import { formatCount } from '../lib/format.ts';
  import { formatDate } from '../lib/dateFormat.ts';
  import { signatureState } from '../lib/distributions.ts';
  import { fleetEntityUrl } from '../lib/router.ts';
  import { repositoryKeyOf } from '../lib/repositories.ts';

  // The bundle signature check and the OCI referrers of one revision, as the source
  // that read it from a registry reported them. `bundle` is null when no source that
  // read the revision checks signatures. The signer is who signed, read from the
  // verified certificate; "verified" means a publisher rule, pin or policy accepted
  // it. An unverified signer is one none of them covers, beside the expected rule.
  let { bundle = null } = $props();
  const sig = $derived(bundle?.signature ?? null);
  const st = $derived(signatureState(sig));
  const refs = $derived(bundle?.referrers ?? { items: [], count: 0, total: 0 });
  const checked = $derived(publisherSourceLabel(sig?.source));
  // A rule inferred from where the artifact lives is muted: no installation rule was read.
  const checkedTip = $derived([sig?.source === 'inferred' && 'Inferred from where the artifact lives: no installation rule was read, so it is never verified.', sig?.reason].filter(Boolean).join(' ') || 'No publisher rule, pin or policy was applied.');
  const reasonTone = $derived(st.value === 'unverified' ? 'err' : st.value === 'unsigned' ? 'warn' : 'neutral');
</script>

<div class="bp" data-testid="bundle-provenance">
  {#if !bundle}
    <p class="bp-note">Not checked. No source that read this revision checks signatures; Pacto checks them when it reads a revision from a registry. If a registry source could not reach the registry, its limitation is listed on this page.</p>
  {:else}
    <div class="bp-row">
      <span class="bp-k">Signature</span>
      <IdentityBadge label={st.label} tone={st.tone} />
      {#if st.value === 'verified'}<span class="bp-v">Signed by <bdi>{sig.signer}</bdi></span>{/if}
    </div>
    <!-- The repository a verified CI certificate attests opens its page (508-S9). -->
    {#if sig?.signerRepository}<div class="bp-row" data-testid="bundle-repository"><span class="bp-k">Repository</span><a class="bp-v" href={fleetEntityUrl('repository', repositoryKeyOf(sig.signerRepository))} title={sig.signerRepository}><bdi>{repositoryKeyOf(sig.signerRepository)}</bdi></a>{#if sig.signerRef}<span class="bp-note"><bdi title={sig.signerRef}>{sig.signerRef}</bdi></span>{/if}</div>{/if}
    {#if sig}<div class="bp-row" class:bp-muted={sig.source === 'inferred'} data-testid="bundle-checked-against"><span class="bp-k">Checked against</span><span>{checked}</span><ProvenanceMark label="Why this check" text={checkedTip} /></div>{/if}
    <!-- A verified signature names its signer on the Signature row already. -->
    {#if sig?.signer && st.value !== 'verified'}<div class="bp-row"><span class="bp-k">Signer</span><span class="bp-v">{sig.signer}</span></div>{/if}
    {#if sig?.issuer}<div class="bp-row"><span class="bp-k">Issuer</span><span class="bp-v">{sig.issuer}</span></div>{/if}
    {#if sig?.expectedSigner}<div class="bp-row"><span class="bp-k">Expected signer</span><span class="bp-v">{sig.expectedSigner}</span></div>{/if}
    {#if sig?.expectedIssuer}<div class="bp-row"><span class="bp-k">Expected issuer</span><span class="bp-v">{sig.expectedIssuer}</span></div>{/if}
    <!-- A count Pacto never took is not zero. -->
    <div class="bp-row"><span class="bp-k">Signature bundles</span><span>{bundle.referrersUnavailable ? 'Unknown' : formatCount(sig?.bundles ?? 0)}</span></div>
    {#if sig?.reason}<p class="bp-reason tone-{reasonTone}" data-testid="bundle-reason">{sig.reason}</p>{/if}
    {#if bundle.referrersUnavailable}<p class="bp-note">Referrers unavailable: {bundle.referrersUnavailable}</p>{/if}
    {#if (refs.items ?? []).length}
      <!-- The OCI referrers as cards, grouped by artifact type (#600 P20). -->
      <CardList items={refs.items} key={(r) => r.digest} group={(r) => r.artifactType} label="OCI referrers" noun="referrers" testid="bundle-referrers">
        {#snippet card(r)}
          <div class="bp-card"><Copyable value={r.digest} /><span class="bp-note">{r.created ? `Created ${formatDate(r.created)}` : 'Created unknown'}</span></div>
        {/snippet}
      </CardList>
      {#if refs.truncated}<p class="bp-note">Showing {formatCount(refs.count)} of {formatCount(refs.total)} referrers.</p>{/if}
    {:else if !bundle.referrersUnavailable}
      <p class="bp-note">No referrers are attached to this revision.</p>
    {/if}
    <div class="bp-row"><span class="bp-k">Checked by</span><span>{bundle.source}</span>{#if bundle.checkedAt}<span class="bp-note">{formatDate(bundle.checkedAt)}</span>{/if}</div>
  {/if}
</div>

<style>
  .bp { display: flex; flex-direction: column; gap: var(--sp-2); }
  .bp-row { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; min-width: 0; }
  .bp-k { color: var(--c-text-3); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); }
  .bp-card { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  .bp-v { overflow-wrap: anywhere; min-width: 0; }
  .bp-muted { color: var(--c-text-3); }
  .bp-note { margin: 0; font-size: var(--text-sm); color: var(--c-text-3); overflow-wrap: anywhere; }
  .bp-reason { margin: 0; font-size: var(--text-sm); overflow-wrap: anywhere; padding-left: var(--sp-2); border-left: 3px solid var(--tone-c, var(--c-neutral)); color: var(--c-text-2); }
  .tone-err { --tone-c: var(--c-err); }
  .tone-warn { --tone-c: var(--c-warn); }
  .tone-neutral { --tone-c: var(--c-neutral); }
</style>
