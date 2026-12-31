<script lang="ts">
  import Ago from './Ago.svelte';
  import { audWhen, actorShort, onBehalf, audKind, audObjHref, audSigOf, proposalHref, type AuditEvent, audVer, audWhere, outsidePlan, audObject, audOutcome } from '../data/ax/reads.ts';
  // audRow(): one Timeline row (#600 M16 phase 5), a sentence: who did what to which object, where and when ("alice
  // approved payments-service 2.2.0 · prod"), with its signature. The row expands to before and after (the version this
  // object had before, from the same list), the digest to copy, the code a refusal cites and the signature chain. mini:
  // inside an entity's Audit log section the row carries data-aev instead of data-ev.
  import Sw from './Sw.svelte';
  import Identifier from './Identifier.svelte';
  import { recordHref } from '../data/ax/events.ts';
  import { samePage } from '../router.ts';
  import { refusalSaid } from '../data/refusal.ts';
  // home: where the object lives when the caller knows it (an entity page's Audit log: every event is about that entity)
  // prev: the event before this one on the same object, for before and after
  // back: the object a per-object section is about: the row then opens its own record, isolated, with "Back to <back>"
  // subj: the artifact a referrer (an approval, a signature) refers to, from the same list: its version names the row
  let { e, mini = false, home = '', back = '', prev = null, subj = null }: { e: AuditEvent; mini?: boolean; home?: string; back?: string; prev?: AuditEvent | null; subj?: AuditEvent | null } = $props();
  const record = $derived(recordHref(e.digest, back ? { label: back } : undefined));
  const sig = $derived(audSigOf(e));
  const ver = $derived(audVer(e) || (subj ? audVer(subj) : ''));
  const was = $derived(prev ? audVer(prev) : '');
  // the object's page, unless it is the page this row is on (an entity's own Audit log section): then the event itself,
  // in the Audit log, so the link never points at the page it is on (D-168); a proposal opens its impact against what runs
  const obj = $derived(proposalHref(e) || home || audObjHref(e));
  // R16-11 (RC52): an object's name opens the object, in a per-view log (a team's, a domain's) as in the global one; only
  // a name whose page is the page the row is on opens its own record instead, so the link never points at the page it is
  // on (D-168)
  const href = $derived(samePage(obj) ? record : obj);
  const what = $derived(`${audObject(e)}${ver ? ' ' + ver : ''}`);
  const open = (ev: MouseEvent) => { if (!(ev.target as Element).closest('a, button, details')) location.hash = record; };
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<!-- a section's row (mini) is who did what to what and when; on whose behalf and the record's kind are its tooltip and its Details -->
<li class="aud-e" title={mini ? [onBehalf(e.actor) ? `on behalf of ${onBehalf(e.actor)}` : '', audKind(e)].filter(Boolean).join(' · ') || undefined : undefined} data-ev={mini ? undefined : e.digest} data-aev={mini ? e.digest : undefined} onclick={open}><span class="aud-w mono">{#if mini}<Ago at={e.time} />{:else}{audWhen(e.time)}{/if}</span><span class="aud-a"><span class="aud-l1"><b>{actorShort(e.actor)}</b>{#if onBehalf(e.actor) && !mini}{' '}<span class="more">on behalf of {onBehalf(e.actor)}</span>{/if} <span class="aud-act">{e.words}</span> <a {href}>{what}</a>{#if audOutcome(e)}<span class="aud-out" data-outcome={e.outcome}>{', then '}{audOutcome(e)}</span>{/if}{#if audWhere(e)}<span class="more aud-where">{' · '}{audWhere(e)}</span>{/if}{#if outsidePlan(e.action)}{' '}<span class="tag warn aud-op" title="Written straight to the cluster, not through a published plan">outside a plan</span>{/if}</span>{#if !mini}<span class="more">{audKind(e)}</span>{/if}</span><!-- the signature mark is the event's, never the status of the object the event names: the row names the event as its own object --><span class="aud-s" data-ent="event:{e.digest}"><Sw status={sig[0]} word={sig[1]} /></span>
  <details class="aud-g"><summary>Details</summary><dl class="kvg">{#if was && was !== ver}<dt>Before and after</dt><dd>{was} → {ver}</dd>{/if}<dt>Digest</dt><dd class="aud-dig-c"><Identifier full={e.digest} cls="aud-dig" /></dd><dt>Stored in</dt><dd><Identifier full="{e.registry}/{e.repository}" /></dd>{#if e.code}<dt>Why it was refused</dt><dd class="aud-code" data-code={e.code}>{refusalSaid({ code: e.code }).cause}</dd>{/if}</dl><p class="more"><a class="aud-z" href={recordHref(e.digest, undefined, { chain: true })} aria-label="Show signature chain of {what}">Show signature chain</a></p></details></li>
