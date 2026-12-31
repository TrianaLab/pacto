<script lang="ts">
  // One rule for an action that cannot run (cold test 4 B6 and C18, cold test 5 e): it is disabled, and its reason stands
  // beside it, named by aria-describedby, so no click is ever silent and nothing looks enabled that does nothing. why: the
  // reason, '' when it runs (offWhy picks the first that holds). whyId: the id its reason has; whyShared: another Act with
  // that whyId shows the same reason, so this one points at it instead of repeating it. busy: working for a moment, with no reason: it keeps the click and runs it once free, so it is never drawn as disabled
  // (R9-05: an enabled Review and publish drawn at the disabled opacity). href: a link, inert while blocked.
  import type { Snippet } from 'svelte';
  // action (required, round 3 M2 RC02): what the control does to which owner's object, or 'local' for a step on the page
  // alone. may() answers it: a denied action is disabled up front with who can act and a working ask (WhoCan) beside it.
  // { act, owner, phase, by } (RC02, unified audit round 12): a confirm dialog's action id (approve:<ns>/<name>), answered
  // by actMay (permission and whether it applies to the object's state at all). With no onclick the control carries
  // data-act and the acting kit opens its confirm; an action that does not apply is not drawn. Every control that changes
  // state renders through here (acting.controls.arch.test.ts fails one that does not, or one marked 'local').
  import type { HTMLAnchorAttributes, HTMLButtonAttributes } from 'svelte/elements';
  import { may, actMay, canAct, when, mayAsk, type Want, type ObjRef, type May } from './acting.ts';
  // WhoCan loads with the first denied action (kit/Chunk), so the shell's first load never carries the ask's reads
  import Chunk from './Chunk.svelte';
  import { CHECKING } from './words.ts';
  const whoCan = () => import('./WhoCan.svelte');
  // ref (R11-16, R13-01): the object the action is on (kit/acting.ts ObjRef), required: the server reads its owner, so the
  // page passes none; null says the page names no object, which a shared dashboard offers nobody
  // off: why the object's state turns it off for everyone ('' when it applies), as canAct's off
  type ActWant = { act: string; ref: ObjRef | null | undefined; phase?: string; by?: string; off?: string };
  // { op, ref }: an operation of the one registry (data/flows/ops.ts OPS), answered by canAct (off: why the object's state
  // turns it off; loading until the one permission answer first lands, never refused meanwhile)
  type OpWant = { op: string; ref: ObjRef | null | undefined; what?: string; off?: string; refused?: string; phase?: string; by?: string };
  type Props = Omit<HTMLButtonAttributes, 'disabled' | 'onclick' | 'children'> & { action: Want | ActWant | OpWant; why?: string; whyId?: string; whyShared?: boolean; busy?: boolean; href?: string; onclick?: (e: MouseEvent) => void; children: Snippet };
  let { action, why: given = '', whyId = '', whyShared = false, busy: busyGiven = false, href = '', onclick, children, ...rest }: Props = $props();
  // a field check still running (kit/words CHECKING, alone or as the end of a page's own words) is no refusal: the
  // control is busy for a moment (aria-busy), keeps the click and runs it once the check answers, never disabled with
  // "Pacto is checking these values." as the reason a person reads or a wait that reads as refused
  const checking = $derived(given.endsWith(CHECKING));
  const own0 = $derived(checking ? '' : given);
  const busy = $derived(busyGiven || checking);
  const confirm = $derived(typeof action === 'object' && 'act' in action ? action : null);
  const opw = $derived(typeof action === 'object' && 'op' in action ? action : null);
  const m0 = $derived(confirm ? actMay(confirm.act, confirm.ref, { phase: confirm.phase, by: confirm.by }) : opw ? canAct(opw.ref, opw.op, opw.what, { off: opw.off, refused: opw.refused, state: { phase: opw.phase, by: opw.by } }) : may(action as Want));
  const m = $derived<May>(confirm?.off ? when(m0, { loading: m0, allowed: (a): May => ({ may: 'refused', why: confirm.off!, who: a.who, ask: '' }), refused: m0 }) : m0);
  const owner = $derived(confirm || opw ? m.who : typeof action === 'object' ? (action as Exclude<Want, 'local'>).owner || '' : '');
  const asked = $derived(confirm || opw ? '' : typeof action === 'object' && (action as Exclude<Want, 'local'>).what ? `${(action as Exclude<Want, 'local'>).verb} ${(action as Exclude<Want, 'local'>).what}` : '');
  // the permission comes first: a person who may not act reads who can, never a form reason they cannot use
  // R14-01 (RC85): an answer Pacto could not read (unknown: the engine failed or is starting) is no refusal of a door: a
  // link opens its page, whose own action reads the answer; a control that writes stays off with the reason
  const denied = $derived(action !== 'local' && when(m, { loading: (l) => !(href && l.unknown), allowed: false, refused: true }));
  // R12-01 (RC85): a permission still loading is busy, never a refusal drawn beside the control: the control is inert with
  // the loading words as its accessible description only, and nothing reads view-only or no owner meanwhile
  const loading = $derived(denied && when(m, { loading: true, allowed: false, refused: false }));
  // the refusal itself (its ask and whether the control is drawn at all), null while allowed or loading
  const refusal = $derived(when(m, { loading: null, allowed: null, refused: (r) => r }));
  const why = $derived(denied ? m.why : own0);
  // the acting kit opens a confirm dialog's control by its data-act (kit/acting.ts installActing); one with its own onclick runs that
  // data-may-ask: the person.may object this control's permission is asked by (kit/acting.ts mayAsk)
  const ask = $derived(mayAsk(action) || undefined);
  const da = $derived(confirm && !onclick ? { 'data-act': confirm.act, 'data-act-ref': confirm.ref || undefined, 'data-act-phase': confirm.phase || undefined, 'data-act-by': confirm.by || undefined } : {});
  const own = $props.id();
  // R7-12: a reason shared with another control is pointed at only while that control draws it; otherwise this one says
  // it itself, so aria-describedby never names an element that is not there (a dangling reference reads nothing)
  let there = $state(true);
  $effect(() => { void why; const wid = whyId; if (!whyShared || !wid) return; let on = true; queueMicrotask(() => { if (on) there = !!document.getElementById(wid); }); return () => { on = false; }; });
  // R17-26 (RC63): a reason the page already says (another control's, or the section's own notice of the same restriction)
  // is said once: this control points at that sentence instead of repeating it beside itself
  let said = $state('');
  $effect(() => { const w = why; said = ''; if (!w || (whyShared && there)) return; let on = true; const look = () => { if (!on || said) return; const first = (t: string) => t.replace(/\s+/g, ' ').trim().split(/(?<=[.:;])\s/)[0].toLowerCase(); const mine = first(w);
    // only a sentence said before this control's own: of two controls with one reason, the first says it, the second points;
    // its own sentence is the one it draws: a sharer whose holder drew none (it pointed on) draws it under its own id
    const mySpan = document.getElementById(whyShared && !there ? own : whyId || own); if (mine.length < 30 || !mySpan) return; const el = [...document.querySelectorAll<HTMLElement>('main p, main [data-act-why], aside p, aside [data-act-why]')].find((x) => x !== mySpan && !!(x.compareDocumentPosition(mySpan) & Node.DOCUMENT_POSITION_FOLLOWING) && x.checkVisibility?.() !== false && first(x.textContent ?? '') === mine);
    if (el) { if (!el.id) el.id = `${own}-said`; said = el.id; } };
    // the sentence it repeats may draw after this control (a section whose read lands later): looked for again a moment on
    queueMicrotask(look); const ts = [400, 1500].map((ms) => setTimeout(look, ms)); return () => { on = false; ts.forEach(clearTimeout); }; });
  // a reason said elsewhere (another control's sentence, or the shared whyId) is followed while it stands: that sentence goes
  // when its own control's state changes (its reason lifts, it points on in turn), and this control then says its reason
  // itself, so a disabled control never names a sentence that is gone (a builder Review pointed at a Try's reason that left)
  $effect(() => { const t = said || (whyShared && there ? whyId : ''); if (!t || !why) return;
    const gone = () => { const e = document.getElementById(t); return !e || !!e.closest('[hidden]'); };
    const mo = new MutationObserver(() => { if (!gone()) return; mo.disconnect(); if (said === t) said = ''; else there = false; });
    mo.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['hidden'] }); return () => mo.disconnect(); });
  const shared = $derived((whyShared && there) || !!said);
  const id = $derived(said || (whyShared && !there ? own : whyId || own));
  const by = $derived(why ? id : undefined);
  // R4-13 (RC05), first click acts: a click that lands while the action is busy for a moment (its form re-reading the value
  // the person just typed) is kept and runs once the action is free, never lost under the pointer; a reason appearing drops
  // it. One kept click, kept however long the action stays busy (a slow engine's plan ran past 4 s and a kept click that
  // expired then opened nothing: Review and publish pressed while a new service was planned, r17 M4 on a hosted runner)
  // The kept click runs a task after the action is free, never inside the flush that freed it: the answer that ends the
  // wait also lands what it waited for (a rename the name check passed is an edit, which resets the change flow), so a
  // click run in that flush is undone by the edit it waited for. Busy again by then, it stays kept for the next free.
  // A link keeps its click by the same rule (Connect's Review and publish: the blur of the field it leaves starts a check, so
  // the click landed busy and was dropped): once free, the link is clicked again, which runs its onclick and opens its href.
  // the did-nothing rule (press.silent.arch.test.ts): a kept click says it waits beside the control until it runs or drops
  let kept: { e: MouseEvent; el: HTMLElement } | null = null, waiting = $state(false);
  $effect(() => { if (busy || !kept) return; const k = kept, h = href, run = onclick; kept = null; setTimeout(() => { if (busy) { kept = k; return; } waiting = false; if (why) return; if (h) k.el.click(); else run?.(k.e); }); });
  // a click the browser counts as the second of a double click (MouseEvent.detail > 1) while the action is busy is a repeat:
  // dropped, never kept, so a double click on Extend extends once. Timing is never the test: a single click on a stepper's
  // next Continue, landing while the step its last click opened checks its values, is kept (UC-GP-ACCEPT: a click 130 ms
  // after the one before was dropped as a repeat and the wizard stayed on step 2)
  const press = (e: MouseEvent) => { if (busy) { e.preventDefault(); if (e.detail <= 1) { kept = { e, el: e.currentTarget as HTMLElement }; waiting = true; } return; } onclick?.(e); };
</script>

{#if !refusal?.hidden}{#if href}<a {...rest as HTMLAnchorAttributes} {...da} data-may-ask={ask} {href} aria-disabled={why || busy ? 'true' : undefined} aria-busy={busy || loading ? 'true' : undefined} aria-describedby={by} onclick={(e) => { if (why) e.preventDefault(); else press(e); }}>{@render children()}</a>
{:else}<button type="button" {...rest} {...da} data-may-ask={ask} disabled={!!why} aria-busy={busy || loading ? 'true' : undefined} aria-describedby={by} onclick={press}>{@render children()}</button>{/if}{#if waiting}<span class="more" role="status" data-act-kept>Checking first: it runs once the check answers.</span>{/if}{#if loading && !shared}<span class="visually-hidden" {id} data-act-loading>{why}</span>{:else if why && !shared}<span class="more" {id} data-act-why data-act-denied={refusal ? refusal.ask : undefined}>{why}{#if refusal && owner && refusal.ask}{' '}<Chunk load={whoCan}>{#snippet children(W)}<W.default {owner} what={asked} bare />{/snippet}</Chunk>{/if}</span>{/if}{/if}
