<script>
  // The refusal at the top of Change analysis (#640): what a blocked answer refuses, in
  // the codes pacto ci and the PR comment give (impact's one emitter, Result.Refusals).
  // A proposal names who proposed it, read from the Audit log, and nothing was applied.
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { refOf } from '../lib/audit.ts';
  import { countOf } from '../lib/format.ts';
  import ActorLine from './ActorLine.svelte';

  /** @type {{ refusals: { code: string, subject?: string, message: string, cli: string }[], total?: number, service: string, version?: string, object?: string, proposal?: string }} */
  let { refusals, total = refusals.length, service, version = '', object = '', proposal = '' } = $props();
  const loader = createProductLoader(async () => api.audit({ object: [object], action: ['proposed'], limit: 10 }));
  $effect(() => { if (object && proposal) loader.sync(`${object}|${proposal}`); });
  onDestroy(() => loader.destroy());
  const proposed = $derived(proposal ? (loader.data?.events ?? []).find((e) => refOf(e) === proposal) ?? null : null);
  const nexts = $derived([...new Set(refusals.map((r) => r.cli).filter(Boolean))]);
</script>

<section class="refusal-header" role="alert" data-testid="refusal-header" aria-labelledby="refusal-header-h">
  <h2 id="refusal-header-h" class="t-subsection-title">Refused: <bdi>{service}</bdi>{#if version}{' '}<bdi>{version}</bdi>{/if}</h2>
  <p class="t-body-2">{#if proposed}<ActorLine event={proposed} />{' '}{/if}Nothing applied.</p>
  <ul class="rh-list">
    {#each refusals as r, i (i)}
      <li data-testid="refusal-row"><code class="rh-code" data-testid="refusal-code">{r.code}</code> <span>{r.message}</span></li>
    {/each}
  </ul>
  {#if total > refusals.length}<p class="t-meta">{countOf(total - refusals.length, 'more refusal')} not shown.</p>{/if}
  {#each nexts as n (n)}<p class="t-body-2 rh-next">Next: <code>{n}</code></p>{/each}
</section>

<style>
  .refusal-header { display: flex; flex-direction: column; gap: var(--sp-1); padding: var(--sp-2) var(--sp-3); border-inline-start: 3px solid var(--c-err); background: var(--c-surface-inset); overflow-wrap: anywhere; min-inline-size: 0; }
  .refusal-header h2, .refusal-header p { margin: 0; }
  .rh-list { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: var(--sp-1); }
  .rh-code { font-weight: var(--weight-medium); }
</style>
