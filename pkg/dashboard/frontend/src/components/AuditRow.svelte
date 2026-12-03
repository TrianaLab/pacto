<script>
  // One Audit log event as a row: when, who (and on whose behalf), what was done to which
  // object at which version, its digest and signature verdict, and its details. The Audit
  // log page's stream and the Audit log section of every entity view draw this one row
  // (#600 P31b, amendment 2026-11-29).
  import { fleetSourcesUrl } from '../lib/router.ts';
  import { formatDateTime } from '../lib/dateFormat.ts';
  import { VERDICT, kindLabel, versionOf, actorLabel } from '../lib/audit.ts';
  import DigestText from './DigestText.svelte';
  import Button from '../lib/primitives/Button.svelte';

  /** @type {{ event: any, details: string }} */
  let { event: e, details } = $props();
  const a = $derived(actorLabel(e.actor));
  const v = $derived(e.dangling ? VERDICT.dangling : VERDICT[e.verdict] ?? VERDICT.unknown);
  const href = $derived(e.object ? `#/fleet/services/${encodeURIComponent(e.object)}` : fleetSourcesUrl());
</script>

<li class="aud-e" data-testid="audit-event">
  <span class="mono more">{formatDateTime(e.time)}</span>
  <span><b title={a.title}>{a.who}</b>{#if a.onBehalfOf}{' '}<span class="more">on behalf of {a.onBehalfOf}</span>{/if}
    <span class="tag">{e.action || kindLabel(e.kind)}</span>
    <a {href}><bdi>{e.object || e.repository}@{versionOf(e)}</bdi></a>
    <span class="more">{kindLabel(e.kind)} · <bdi>{e.registry}</bdi></span>
    {#if e.action === 'refused' && e.code}<code class="aud-rcode" data-testid="audit-event-code">{e.code}</code>{/if}</span>
  <span class="aud-dig"><DigestText text={e.digest} /></span>
  <span class="t-{v.tone}"><span aria-hidden="true">{v.glyph}</span> {v.label}</span>
  <Button size="sm" href={details} aria-label="Details and referrers of {e.object || e.repository}@{versionOf(e)}">Details</Button>
</li>

<style>
  .aud-e { display: grid; grid-template-columns: minmax(0, 9rem) minmax(0, 1fr); gap: var(--sp-1) var(--sp-3); padding-block: var(--sp-2, 8px); border-bottom: 1px solid var(--c-border); }
  .aud-e > :nth-child(n + 3) { grid-column: 2; }
  .aud-dig { overflow-wrap: anywhere; min-width: 0; }
  .aud-rcode { display: block; font-size: var(--text-xs); color: var(--c-err); overflow-wrap: anywhere; }
  .aud-e > *, .aud-e bdi, .aud-e b { overflow-wrap: anywhere; min-width: 0; }
</style>
