<script lang="ts">
  import { W } from '../../kit/words.ts';
  // svcInfra(): what the service claims from the platform's offerings and the phase its provider reports.
  // A phase no provider reported is unknown, never ready.
  import Sw from '../../kit/Sw.svelte';
  import Term from '../../kit/Term.svelte';
  import { detailHref } from '../../kit/kit.ts';
  import type { Claim } from '../../data/api/entity.ts';
  let { claims }: { claims: Claim[] } = $props();
  const PH: Record<string, [string, string]> = { ready: ['ok', 'ready'], provisioning: ['warn', 'provisioning'], requested: ['warn', 'requested'], failed: ['err', 'failed'], deleting: ['warn', 'deleting'], unknown: ['unknown', 'phase unknown'] };
</script>

<section class="sec" id="svc-infra" aria-labelledby="si-h"><h2 id="si-h">Infrastructure <span class="more">{claims.length} <Term k="claim" text={claims.length === 1 ? 'claim' : 'claims'} /></span></h2><p class="more">A <dfn>claim</dfn> adds an offering to this service's contract, pinned by digest, and goes through the same lifecycle.</p>
  {#if claims.length}<ul class="rows">{#each claims as c (c.offering + c.provider)}{@const ph = PH[c.phase] ?? PH.unknown}<li><a class="t1" href={detailHref('off', c.offering)}>{c.offering}</a><span class="r"><Sw status={ph[0]} word={ph[1]} /></span><span class="s mono" title="Provided by {c.provider}{c.compatibility ? ', accepts ' + c.compatibility : ''}">{#if c.version && c.digest}{c.provider}:{c.version} @ {c.digest.slice(0, 19)}…{:else}{c.provider}{c.compatibility ? ' ' + c.compatibility : ''}{/if}</span></li>{/each}</ul>{:else}<p class="more">It claims no offering yet.</p>{/if}
  <p class="more">{claims.length ? 'To request another, use' : 'To request one, use'} "{W.requestOffering}" at the top of this page.</p></section>
