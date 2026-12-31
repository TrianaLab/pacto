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
  // W9: what an approval accepted is the served acceptedSaid (each Unknown by gate and check), read as served, so the
  // Audit log row says what the signed record accepted; what it approved past (each failure by gate and check) is the
  // served approvedPastSaid beside it
  // W9 cold approver B2: the details say what the person signed, as the signed record names it (served to, note, gates,
  // acceptedSaid and approvedPastSaid): the version digest, the reason, each gate as it stood and what was accepted
  const open = (ev: MouseEvent) => { if (!(ev.target as Element).closest('a, button, details')) location.hash = record; };
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<li class="aud-e" data-ev={mini ? undefined : e.digest} data-aev={mini ? e.digest : undefined} onclick={open}><span class="aud-w mono">{#if mini}<Ago at={e.time} />{:else}{audWhen(e.time)}{/if}</span><span class="aud-a"><span class="aud-l1"><b>{actorShort(e.actor)}</b>{#if onBehalf(e.actor)}{' '}<span class="more">on behalf of {onBehalf(e.actor)}</span>{/if} <span class="aud-act">{e.words}</span> <a {href}>{what}</a>{#if e.acceptedSaid}<span class="aud-acc" data-accepted={e.accepted?.length ?? 0}>{', '}{e.acceptedSaid}</span>{/if}{#if e.approvedPastSaid}<span class="aud-acc" data-approved-past={e.approvedPast?.length ?? 0}>{', '}{e.approvedPastSaid}</span>{/if}{#if audOutcome(e)}<span class="aud-out" data-outcome={e.outcome}>{', then '}{audOutcome(e)}</span>{/if}{#if audWhere(e)}<span class="more aud-where">{' · '}{audWhere(e)}</span>{/if}{#if outsidePlan(e.action)}{' '}<span class="tag warn aud-op" title="Written straight to the cluster, not through a published plan">outside a plan</span>{/if}</span><span class="more">{audKind(e)}</span></span><!-- the signature mark is the event's, never the status of the object the event names: the row names the event as its own object --><span class="aud-s" data-ent="event:{e.digest}"><Sw status={sig[0]} word={sig[1]} /></span>
  <details class="aud-g"><summary>Details</summary><dl class="kvg">{#if was && was !== ver}<dt>Before and after</dt><dd>{was} → {ver}</dd>{/if}{#if e.to}<dt>Version signed for</dt><dd data-aud-to><Identifier full={e.to} /></dd>{/if}{#if e.note}<dt>{e.action === 'reject' || e.action === 'rejected' ? 'Why it was rejected' : 'Reason'}</dt><dd data-aud-note>{e.note}</dd>{/if}{#if e.acceptedSaid}<dt>Accepted</dt><dd data-aud-accepted>{e.acceptedSaid[0].toUpperCase()}{e.acceptedSaid.slice(1)}</dd>{/if}{#if e.approvedPastSaid}<dt>Approved past</dt><dd data-aud-past>{e.approvedPastSaid[0].toUpperCase()}{e.approvedPastSaid.slice(1)}</dd>{/if}{#if e.gatesSaid?.length}<dt>Gates when signed</dt><dd data-aud-gates><ul class="rows">{#each e.gatesSaid as g (g)}<li><span class="t1">{g}</span></li>{/each}</ul></dd>{/if}<dt>Record digest</dt><dd class="aud-dig-c"><Identifier full={e.digest} cls="aud-dig" /></dd><dt>Stored in</dt><dd><Identifier full="{e.registry}/{e.repository}" /></dd>{#if e.code}<dt>Why it was refused</dt><dd class="aud-code" data-code={e.code}>{refusalSaid({ code: e.code }).cause}</dd>{/if}</dl><p class="more"><a class="aud-z" href={recordHref(e.digest, undefined, { chain: true })} aria-label="Show signature chain of {what}">Show signature chain</a></p></details></li>
