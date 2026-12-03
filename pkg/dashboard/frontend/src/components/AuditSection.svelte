<script>
  // The Audit log section of an entity view (#600 amendment 2026-11-29): the newest events
  // about the object and its children, in the Audit log page's own rows, read from
  // /api/audit filtered to the objects (the server drops what the viewer may not see), with
  // "Open in Audit log" carrying the filter and the same read for a terminal or an agent.
  // A host that serves no Audit log shows nothing; a failed read says so, never "none".
  import { api, ApiError } from '../lib/api.ts';
  import { auditUrl } from '../lib/router.ts';
  import { countOf } from '../lib/format.ts';
  import { keepEqual } from '../lib/keepEqual.ts';
  import { auditCommand } from '../lib/audit.ts';
  import AuditRow from './AuditRow.svelte';
  import Copyable from './Copyable.svelte';

  /** mark: the page's parity map names this section as a landmark (#600 P37c).
   * @type {{ scope: import('../lib/audit.ts').AuditScope | null, refreshTick?: number, mark?: boolean }} */
  let { scope, refreshTick = 0, mark = false } = $props();
  const SHOWN = 5;

  let page = $state.raw(null);
  let status = $state('loading');
  const question = $derived(scope ? JSON.stringify(scope) : '');
  $effect(() => {
    void refreshTick;
    if (!scope) return;
    const asked = question;
    const ask = { object: scope.objects, ...(scope.match ? { match: scope.match } : {}), limit: SHOWN };
    Promise.resolve().then(() => api.audit(ask))
      .then((p) => { if (asked === question) { page = keepEqual(page, p); status = 'ready'; } },
        (e) => { if (asked === question) status = e instanceof ApiError && e.status === 404 ? 'off' : 'error'; });
  });
  const params = $derived(scope ? { object: scope.objects.join(','), match: scope.match ?? '', range: 'all' } : {});
  const unknown = $derived((page?.registries ?? []).filter((r) => r.state === 'unknown').length);
</script>

{#snippet body()}
  <section class="as" aria-labelledby="as-h" data-testid="audit-section">
    <h2 id="as-h" class="t-section-title">Audit log
      <span class="t-meta">{status === 'ready' && page?.total ? `${countOf(page.total, 'event')} about` : 'about'} <bdi>{scope.label}</bdi>{scope.total > scope.objects.length ? `, its first ${scope.objects.length} of ${scope.total} services` : ''}</span></h2>
    {#if status === 'loading'}
      <p class="t-meta" aria-busy="true">Reading the Audit log…</p>
    {:else if status === 'error'}
      <p class="t-meta" role="alert">The Audit log could not be read, so its events here are unknown.</p>
    {:else if page?.events?.length}
      <ul class="as-list">
        {#each page.events as e (e.digest)}<AuditRow event={e} details={auditUrl({ ...params, focus: e.digest })} />{/each}
      </ul>
    {:else}
      <p class="t-body-2">No event about <bdi>{scope.label}</bdi> in the registries Pacto reads{unknown ? `; ${countOf(unknown, 'registry', 'registries')} could not be read, so an event there is unknown` : ''}.</p>
    {/if}
    <p class="t-body-2"><a href={auditUrl(params)} data-testid="audit-section-open">Open in Audit log</a></p>
    <details class="disclosure">
      <summary><span class="disclosure-caret" data-motion aria-hidden="true"></span>The same read from a terminal or an agent</summary>
      <p><Copyable value={auditCommand(params)} label="command" /></p>
      <p class="t-meta">Agents read it with <code>pacto_fleet_audit</code> and the same object filter.</p>
    </details>
  </section>
{/snippet}

{#if scope && status !== 'off'}
  {#if mark}<div data-landmark="audit-log">{@render body()}</div>{:else}{@render body()}{/if}
{/if}

<style>
  .as { display: flex; flex-direction: column; gap: var(--sp-2); min-inline-size: 0; }
  .as-list { list-style: none; margin: 0; padding: 0; }
</style>
