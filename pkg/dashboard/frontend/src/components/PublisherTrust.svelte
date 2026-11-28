<script>
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api.ts';
  import { createProductLoader } from '../lib/productLoader.svelte.ts';
  import { deliveryChangeUrl } from '../lib/router.ts';
  import { shortDigest, timeLabel, sentence } from '../lib/delivery.ts';
  import { formatCount } from '../lib/format.ts';
  import { publisherSourceLabel } from '../lib/publisherSource.ts';
  import { df } from '../lib/serviceCore.ts';
  import Person from './Person.svelte';
  import ListingNote from './ListingNote.svelte';
  import RefusalNotice from './RefusalNotice.svelte';

  // Publisher trust on Published (#600 P35): what every version is judged against (the
  // installation's rule, the signed policy, none or unknown), then per service of the
  // page the signers a person pinned and the CI signers waiting for a person to confirm
  // them, each from GET /api/delivery/trust as the caller. Folded unless a signer waits.
  // `query` is the page's own: the same services, the same page.
  let { query = {}, refreshTick = 0 } = $props();
  const T = 'TrustOutputBody';
  const S = (...f) => df(T, ...f.map((x) => `services[].${x}`));

  const loader = createProductLoader(() => api.deliveryTrust(query));
  const key = $derived(JSON.stringify(query));
  $effect(() => { loader.sync(`${key}@@${refreshTick}`, key); });
  onDestroy(() => loader.destroy());
  const data = $derived(loader.data);
  const services = $derived(data?.services ?? []);
  const pending = $derived(services.reduce((n, s) => n + (s.pending?.length ?? 0), 0));
  const SOURCE = {
    rule: 'the installation’s publisher rule',
    policy: 'the signed delivery policy',
    none: 'no rule or policy: only a pinned signer is accepted',
    unknown: 'unknown: Pacto could not read the publisher trust settings',
  };
  const newest = (s) => (s.verdicts ?? [])[0];
  const svcName = (r) => (r?.domain ? `${r.domain}/${r.name}` : r?.name ?? '');
</script>

{#if data || loader.error}
  <details class="disclosure pt" open={pending > 0} data-testid="publisher-trust">
    <summary>
      <span class="disclosure-caret" data-motion aria-hidden="true"></span>
      <h2 class="t-section-title">Publisher trust</h2>
      {#if pending}<span class="badge badge-warn">{formatCount(pending)} waiting for a person</span>{/if}
    </summary>
    <div class="pt-body">
      {#if !data}
        <RefusalNotice error={loader.error} />
      {:else}
        <p class="t-body-2" data-testid="trust-rule" data-field={df(T, 'ruleSource', 'noRule', 'rule.issuer', 'rule.name', 'rule.ref', 'rule.repository', 'rule.services', 'rule.subject', 'policy.at', 'policy.digest', 'policy.ref')}>
          Every version is judged against {SOURCE[data.ruleSource] ?? SOURCE.unknown}.
          {#if data.rule}Issuer <bdi>{data.rule.issuer}</bdi>, subject <bdi>{data.rule.subject}</bdi>, repository <bdi>{data.rule.repository}</bdi>{#if data.rule.name}{' '}(rule <bdi>{data.rule.name}</bdi>{#if data.rule.ref}{' '}at <bdi>{data.rule.ref}</bdi>{/if}){/if}{#if data.rule.services?.length}, for <bdi>{data.rule.services.join(', ')}</bdi>{/if}.{/if}
          {#if data.policy}Policy <bdi>{data.policy.ref}</bdi>{#if data.policy.digest}{' '}at <code class="pt-mono" title={data.policy.digest}>{shortDigest(data.policy.digest)}</code>{/if}{#if data.policy.at}, signed {timeLabel(data.policy.at)}{/if}.{/if}
          {#if data.noRule}{sentence(data.noRule)}{/if}
        </p>
        <ListingNote listing={data} payload={T} />
        {#if !services.length}
          <p class="t-body-2" data-field={df(T, 'page.total')}>No service on this page has a Stage that watches the registry.</p>
        {:else}
          <ul class="pt-list">
            {#each services as s (svcName(s.service))}
              {@const v = newest(s)}
              <li class="pt-row" data-field={S('service')}>
                <strong><bdi>{svcName(s.service)}</bdi></strong>
                {#if v}<span class="t-meta" data-field={S('verdicts')}>Newest check: {v.verdict.replace('-', ' ')}{v.verdict === 'accepted' ? ` by ${publisherSourceLabel(v.source)}` : ''}, <bdi>{v.version || shortDigest(v.digest)}</bdi>{v.at ? `, ${timeLabel(v.at)}` : ''}</span>{/if}
                {#if s.pins?.length}
                  <ul class="pt-sub t-body-2" data-field={S('pins')}>
                    {#each s.pins as p, i (i)}<li>Pinned <bdi>{p.subject}</bdi> by <Person user={p.approver} />, {timeLabel(p.at)} <span class="t-meta">(<a href={deliveryChangeUrl(p.namespace, p.operation)}>the decision</a>)</span></li>{/each}
                  </ul>
                {:else}<span class="t-meta" data-field={S('pins')}>No signer pinned.</span>{/if}
                {#if s.pending?.length}
                  <ul class="pt-sub t-body-2" data-field={S('pending')}>
                    {#each s.pending as w, i (i)}<li>New signer <bdi>{w.identity.subject}</bdi> on <bdi>{w.namespace}/{w.stage}</bdi>: {sentence(w.reason)}{#if w.operation}{' '}<a href={deliveryChangeUrl(w.namespace, w.operation)}>Confirm or refuse it</a>{/if}</li>{/each}
                  </ul>
                {/if}
              </li>
            {/each}
          </ul>
        {/if}
        <p class="t-meta" data-field={df(T, 'page.total', 'page.offset', 'page.limit', 'page.nextOffset', 'asOf')}>
          {formatCount(data.page.total)} {data.page.total === 1 ? 'service watches' : 'services watch'} the registry{#if data.page.nextOffset}; the next page of versions shows more{/if}. As of {timeLabel(data.asOf)}.
        </p>
      {/if}
    </div>
  </details>
{/if}

<style>
  .pt > summary h2 { margin: 0; }
  .pt-body { display: flex; flex-direction: column; gap: var(--sp-2); margin-block-start: var(--sp-2); min-inline-size: 0; overflow-wrap: anywhere; }
  .pt-body p { margin: 0; }
  .pt-list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .pt-row { display: flex; flex-direction: column; gap: var(--sp-1); padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-border); border-radius: var(--radius-sm); min-inline-size: 0; }
  .pt-sub { margin: 0; padding-inline-start: var(--sp-5); }
  .pt-sub a { color: var(--c-accent); text-decoration: underline; }
  .pt-mono { font-family: var(--font-mono); }
</style>
