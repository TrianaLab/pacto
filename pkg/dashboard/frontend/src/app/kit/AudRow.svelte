<script lang="ts">
  // audRow(): one event of the Audit log, who did what to which object, its signature and, folded under Digest, its digest. Compact
  // (c) leaves out the digest and the Referrers link, as an entity view's Audit log section does; there (mini) the row
  // carries data-aev instead of data-ev.
  import Sw from './Sw.svelte';
  import { copyText } from '../ui.svelte.ts';
  import { withQ } from './kit.ts';
  import { audWhen, actorShort, onBehalf, kindWord, audObjHref, audSigOf, proposalHref, type AuditEvent, actWord } from '../data/api/audit.ts';
  // home: where the object lives when the caller knows it (an entity page's Audit log: every event is about that entity)
  let { e, c = false, mini = false, home = '' }: { e: AuditEvent; c?: boolean; mini?: boolean; home?: string } = $props();
  const sig = $derived(audSigOf(e));
  const ver = $derived(e.tags?.[0] ?? '');
  // the object's page, unless it is the page this row is on (an entity's own Audit log section): then the event itself,
  // in the Audit log, so the link never points at the page it is on (D-168)
  // a proposal opens its impact against what runs, wherever it is listed
  const obj = $derived(proposalHref(e) || home || audObjHref(e));
  const href = $derived(obj.split('?')[0] === location.hash.split('?')[0] ? withQ('#/audit', { focus: e.digest }) : obj);
  const copy = () => { void copyText(e.digest, 'Copied ' + e.digest.slice(0, 57) + '…'); };
  const open = (ev: MouseEvent) => { if (!(ev.target as Element).closest('a, button, details')) location.hash = withQ('#/audit', { focus: e.digest }); };
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<li class="aud-e" data-ev={mini ? undefined : e.digest} data-aev={mini ? e.digest : undefined} onclick={open}><span class="aud-w mono">{audWhen(e.time)}</span><span class="aud-a"><span class="aud-l1"><b>{actorShort(e.actor)}</b>{#if onBehalf(e.actor)}{' '}<span class="more">on behalf of {onBehalf(e.actor)}</span>{/if} <span class="tag">{actWord(e.action)}</span> <a {href}>{e.object || e.repository}{ver ? '@' + ver : ''}</a>{#if e.code}{' '}<span class="mono aud-code" title="The refusal code this event cites">{e.code}</span>{/if}</span><span class="more">{kindWord(e.kind)} · {e.registry}/{e.repository}</span></span>
  {#if !c}<details class="aud-g"><summary>Digest</summary><span class="mono aud-dig">{e.digest}</span> <button type="button" class="btn sm" data-copy={e.digest} aria-label="Copy digest {e.digest.slice(0, 15)}" onclick={copy}>Copy</button></details>{/if}<span class="aud-s"><Sw status={sig[0]} word={sig[1]} /></span>{#if !c}<a class="btn sm aud-z" href={withQ('#/audit', { focus: e.digest })} aria-label="Referrers of {e.object || e.repository}{ver ? '@' + ver : ''}">Referrers</a>{/if}</li>
