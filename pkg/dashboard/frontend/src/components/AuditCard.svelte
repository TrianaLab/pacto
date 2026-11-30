<script>
  // The Audit log beside the change (#640): the three newest events about one object,
  // read from /api/audit, each with its time, who acted, the action, object@version and,
  // under a refused entry, the code it cites. A published revision links to Change
  // analysis from the revision before it when the service's revisions name both. Rows
  // are keyed by digest, so a new event inserts in place and the others stay mounted.
  // A dashboard that serves no Audit log shows no card; one that could not be read
  // says so, and a partial answer says it may miss events. `events` hands the rows read
  // to a host that names one of them elsewhere (an actor line), so it reads them once.
  import { onDestroy } from 'svelte';
  import { api, ApiError } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { actorLabel, clockOf, versionOf, changedFrom, groupOf, ACTION_GROUPS } from '../lib/audit.ts';
  import { auditUrl, fleetChangesUrl } from '../lib/router.ts';
  import { formatDateTime } from '../lib/dateFormat.ts';
  import IdentityBadge from './IdentityBadge.svelte';

  /** @type {{ object: string, serviceKey?: string, revisions?: { key: string, label?: string }[], refreshTick?: number, events?: import('../lib/audit.ts').AuditEvent[], level?: number }} */
  let { object, serviceKey = '', revisions = [], refreshTick = 0, events = $bindable([]), level = 2 } = $props();
  const loader = createProductLoader(async () => api.audit({ object: [object], limit: 3 }));
  $effect(() => { if (object) loader.sync(`${object}|${refreshTick}`); });
  onDestroy(() => loader.destroy());
  const page = $derived(loader.data);
  $effect(() => { events = page?.events ?? []; });
  const absent = $derived(loader.error instanceof ApiError && loader.error.status === 404);
  const id = $derived(`audit-card-${object.replace(/[^a-zA-Z0-9-]/g, '-')}`);
  /** The Change analysis of a published revision, from the one before it. */
  const changeHref = (e) => {
    if (e.action !== 'published' || !serviceKey) return '';
    const key = `${serviceKey}@${e.digest}`;
    const from = changedFrom(revisions, key);
    return from ? fleetChangesUrl(serviceKey, { old: from, new: key }) : '';
  };
</script>

{#if object && !absent}
  <section class="audit-card inset-card" aria-labelledby={id} data-testid="audit-card">
    <svelte:element this={`h${level}`} id={id} class="ac-h t-subsection-title">Audit log {#if page?.asOf}<span class="t-meta" title={formatDateTime(page.asOf)}>as of {clockOf(page.asOf)}</span>{/if}</svelte:element>
    {#if loader.error}
      <p class="ac-note" data-testid="audit-card-unknown">The Audit log could not be read, so what happened to <bdi>{object}</bdi> is unknown.</p>
    {:else if page}
      {#if (page.events ?? []).length}
        <ol class="ac-rows">
          {#each page.events ?? [] as e (e.digest)}
            {@const a = actorLabel(e.actor ?? '')}
            {@const href = changeHref(e)}
            <li class="ac-row" data-testid="audit-card-row">
              <time class="ac-time" datetime={e.time} title={formatDateTime(e.time)}>{clockOf(e.time)}</time>
              <span class="ac-who"><bdi title={a.title} data-format={a.title !== a.who ? 'described' : undefined}>{a.who}</bdi>{#if a.onBehalfOf}{' '}<span class="ac-muted">on behalf of <bdi>{a.onBehalfOf}</bdi></span>{/if}</span>
              <IdentityBadge label={e.action || 'recorded'} tone={ACTION_GROUPS[groupOf(e.action)].tone} />
              {#if href}<a class="ac-obj" {href} title={`${e.object || e.repository}@${versionOf(e)}`}><bdi>{e.object || e.repository}@{versionOf(e)}</bdi></a>
              {:else}<a class="ac-obj" href={auditUrl({ object, focus: e.digest })} title={`${e.object || e.repository}@${versionOf(e)}`}><bdi>{e.object || e.repository}@{versionOf(e)}</bdi></a>{/if}
              {#if e.action === 'refused' && e.code}<code class="ac-code" data-testid="audit-card-code">{e.code}</code>{/if}
            </li>
          {/each}
        </ol>
      {:else}
        <p class="ac-note">The Audit log holds nothing about <bdi>{object}</bdi> in its window.</p>
      {/if}
      {#if page.completeness && page.completeness !== 'complete'}<p class="ac-note" data-testid="audit-card-partial">Some registries could not be read, so this may miss events.</p>{/if}
    {/if}
    <a class="ac-all" href={auditUrl({ object })}>Open the Audit log</a>
  </section>
{/if}

<style>
  .audit-card { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .ac-h { margin: 0; display: flex; gap: var(--sp-2); align-items: baseline; flex-wrap: wrap; }
  .ac-rows { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .ac-row { display: flex; gap: var(--sp-2); align-items: baseline; flex-wrap: wrap; font-size: var(--text-sm); min-inline-size: 0; }
  .ac-time { font-family: var(--font-mono, monospace); color: var(--c-text-3); }
  .ac-who, .ac-obj { overflow-wrap: anywhere; min-inline-size: 0; }
  .ac-muted, .ac-note { color: var(--c-text-3); }
  .ac-note { margin: 0; font-size: var(--text-sm); overflow-wrap: anywhere; }
  .ac-code { flex-basis: 100%; font-size: var(--text-xs); color: var(--c-err); overflow-wrap: anywhere; }
  .ac-all { font-size: var(--text-sm); align-self: flex-start; }
</style>
