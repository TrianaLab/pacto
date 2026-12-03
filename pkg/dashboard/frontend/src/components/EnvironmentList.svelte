<script>
  import IdentityBadge from './IdentityBadge.svelte';
  import SeverityBadge from './SeverityBadge.svelte';
  import Copyable from './Copyable.svelte';
  import CappedList from './CappedList.svelte';
  import { formatCount } from '../lib/format.ts';
  import { fleetEntityUrl } from '../lib/router.ts';
  import { environmentBadge, locationText, lifetimeBadge, expiryText, ownerLabel } from '../lib/behavior.ts';

  // Each declared environment, the values file it names and what checking those values
  // against the configuration schemas found. Failed and Not verified are different
  // answers: a failure is a value the schema rejects, located in its file; Not verified
  // means Pacto could not check, and Not checked that the check never ran (the reason
  // says which earlier stage stopped it). Neither of the last two is a pass.
  // An environment with no values file (pactoVersion 2.6) says so, muted, in the file's slot.
  // Each also shows its declared lifetime, expiry and owner. An expiry is inferred against
  // `asOf`, the answer time, when the caller has one; the revision page has no service
  // owner to fall back to, so an absent owner reads No owner declared.
  let { items = [], asOf = '' } = $props();
  // Every message names its environment, which this card already does.
  const message = (env, f) => {
    const prefix = `environment ${env.name}: `;
    return f.message?.startsWith(prefix) ? f.message.slice(prefix.length) : f.message;
  };
</script>

<ul class="env-list">
  {#each items as env, i (`${env.name}:${i}`)}
    {@const badge = environmentBadge(env.status)}
    {@const findings = env.findings?.items ?? []}
    {@const life = lifetimeBadge(env.lifetime)}
    {@const expiry = expiryText(env, asOf)}
    <li class="env" data-testid="environment">
      <div class="env-head">
        <span class="env-name" title={env.name}>{env.name}</span>
        <IdentityBadge label={badge.label} tone={badge.tone} />
        <!-- An environment an offering produces: one discreet mark to its environment page. -->
        {#if env.offering}<a class="env-from" href={fleetEntityUrl('environment', env.name)} title={`Produced by offering ${env.offering}`} data-testid="environment-from-offering">from offering</a>{/if}
        {#if env.file}<span class="env-file"><span class="env-k">File</span><Copyable value={env.file} label="values file" /></span>{:else}<span class="env-nofile" title="This environment declares no values file, so each configuration runs on its defaults">No values file</span>{/if}
      </div>
      <p class="env-decl" data-testid="environment-declared">
        <IdentityBadge label={life.label} tone={life.tone} title={life.title} />
        {#if expiry}<span class:env-expired={env.expired}>{#if env.expired}<span aria-hidden="true">▲ </span>{/if}{expiry}</span>{/if}
        <span>{ownerLabel(env.owner)}</span>
      </p>
      {#if env.owner?.contacts?.length}
        <!-- The environment owner's declared contact points: metadata, copied, never an identity. -->
        <ul class="env-contacts" aria-label={`Contacts of ${env.name}`}>
          {#each env.owner.contacts as c, ci (`${c.type}:${c.value}:${ci}`)}<li><span class="env-k">{c.type || 'contact'}</span><Copyable value={c.value} />{#if c.purpose}<span class="env-note">{c.purpose}</span>{/if}</li>{/each}
        </ul>
      {/if}
      {#if env.status === 'skip' && env.reason}
        <p class="env-note">Not checked: {env.reason}.</p>
      {/if}
      {#if findings.length}
        <CappedList items={findings} max={5} label={`Findings for ${env.name}`}>
          {#snippet item(f)}
            <div class="env-f">
              <SeverityBadge severity={f.severity} />
              <div class="env-fbody">
                <span class="env-msg">{message(env, f)}</span>
                <span class="env-meta">{f.code}{#if locationText(f)}{' · '}<code>{locationText(f)}</code>{/if}</span>
              </div>
            </div>
          {/snippet}
        </CappedList>
        {#if env.findings?.truncated}
          <p class="env-note">Showing {formatCount(env.findings.count)} of {formatCount(env.findings.total)} findings.</p>
        {/if}
      {/if}
    </li>
  {/each}
</ul>

<style>
  .env-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-3); }
  .env { display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-sm); background: var(--c-surface-inset); min-width: 0; }
  .env-head { display: flex; gap: var(--sp-2); align-items: center; flex-wrap: wrap; min-width: 0; }
  .env-name { font-weight: 600; color: var(--c-text); overflow-wrap: anywhere; }
  .env-file { display: inline-flex; gap: var(--sp-2); align-items: center; min-width: 0; max-width: 100%; }
  .env-nofile { color: var(--c-text-3); font-size: var(--text-sm); }
  .env-from { font-size: var(--text-sm); }
  .env-k { color: var(--c-text-3); font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking); }
  .env-decl { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-1) var(--sp-2); margin: 0; font-size: var(--text-sm); color: var(--c-text-2); overflow-wrap: anywhere; min-width: 0; }
  .env-expired { color: var(--c-warn); }
  .env-contacts { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .env-contacts li { display: flex; gap: var(--sp-2); align-items: center; flex-wrap: wrap; min-width: 0; }
  .env-note { margin: 0; font-size: var(--text-sm); color: var(--c-text-3); overflow-wrap: anywhere; }
  .env :global(.cl) { list-style: none; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .env-f { display: flex; gap: var(--sp-2); align-items: flex-start; min-width: 0; }
  .env-fbody { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .env-msg { font-size: var(--text-sm); color: var(--c-text); overflow-wrap: anywhere; min-width: 0; }
  .env-meta { font-size: var(--text-xs); color: var(--c-text-3); overflow-wrap: anywhere; }
  .env-meta code { font-size: inherit; }
</style>
