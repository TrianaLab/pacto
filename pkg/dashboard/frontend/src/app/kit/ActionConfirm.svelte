<script lang="ts">
  // The confirm dialog for an action (its data-act handler): what will happen, the impact, why you may do it
  // and whether it signs a record, all from the server's plan. What Confirm signs and the undo window sit in the sticky
  // footer with the buttons, so a long plan never hides them at 1280x800 (r4 M6).
  import Dialog from '../Dialog.svelte';
  import Checklist from './Checklist.svelte';
  import Deltas from './Deltas.svelte';
  import Prereqs from './Prereqs.svelte';
  import { confirmAct, type Want, type ObjRef } from './acting.ts';
  import { actOf } from '../data/flows/ops.ts';
  import Act from './Act.svelte';
  import SignsFor from './SignsFor.svelte';
  import { promptCtx, acceptLine, type ActionPlan } from './prompts.ts';
  import { rejectNotes, acceptedUnknowns } from '../data/delivery.ts';
  import { gateLabel } from '../data/verdict.ts';
  import { gateName } from './vocab.ts';
  import { hrefFor } from '../router.ts';
  import { seg } from '../data/urlParams.ts';
  import { reasonSaid } from '../data/flows/outcome.ts';
  import { form } from './validation.ts';
  import { FieldCheck, ruleCheck } from './fieldCheck.svelte.ts';
  // action (required, round 3 M2 RC02): what Confirm does to whose object (kit/acting.ts wantOf); a denied one is disabled
  // with who can act and a working ask, never a dialog that fails after Confirm
  let { id, plan: sp, action }: { id: string; plan: ActionPlan; action: Want | { act: string; ref: ObjRef; phase?: string; by?: string } } = $props();
  // cold test 7 C1: a gate Pacto cannot tell or that fails is listed under the gates, and the person ticks each before
  // the change moves; W9 cold approver: the tick boxes come first, right under the title and the warnings, so the only
  // thing a disabled Confirm waits for is never below the fold; cold test 8 C2: in the dialog's own flow, never in the sticky foot's small scroll (a person's approval the change waits for is this decision itself)
  // W9 (B5): the gates listed are the ones the server serves with accept (only an Unknown ever asks: a Fail is approved
  // past, never accepted, and Not applicable asks nothing); once each is ticked, the unknowns they stand for (accepts, by
  // gate and check) are what the decision write sends and the signed record names
  const decideKey = $derived(/^(approve|accept):/.test(id) ? id.slice(id.indexOf(':') + 1) : '');
  // W9 cold approver m1: on a decision (approve, accept or reject) whom it affects is its own section, so the facts leave
  // out the Consumers row that would repeat it
  const decision = $derived(/^(approve|accept|hold):/.test(id));
  const facts = $derived((sp.facts ?? []).filter(([k]) => !(decision && sp.impact && k === 'Consumers')));
  const doubt = $derived(decideKey ? (sp.checks ?? []).filter((c) => c.accept) : []);
  // every other Unknown the operation serves (sp.accepts: a check no step gate draws, a raise's evidence) is its own row,
  // so what is ticked and sent is always every unknown the floor asks, never a subset the gates happen to draw
  type UnknownCheck = NonNullable<ActionPlan['accepts']>[number];
  const same = (a: UnknownCheck, b: UnknownCheck) => (a.gate ?? '') === (b.gate ?? '') && a.check === b.check;
  const rest = $derived(decideKey ? (sp.accepts ?? []).filter((u) => !doubt.some((c) => (c.accepts ?? []).some((x) => same(x, u)))) : []);
  const restKey = (u: UnknownCheck) => `unknown:${u.gate ?? ''}/${u.check}`;
  // a warning that asks a decision (an unread vulnerability state no gate judges: its served accept) is said in its
  // accept row, the one place the person decides on it, never again in the warnings above
  const warnOf = (u: UnknownCheck) => (sp.warnings ?? []).find((w) => w.accept && same(w.accept, u));
  const warned = $derived((sp.warnings ?? []).filter((w) => !(decideKey && w.accept)));
  // an unknown no gate stands for reads by what it is: the advisory one (an unread vulnerability state no gate judges) is
  // the open vulnerabilities, never the vulnerability check gate the Stage does not run (W9 cold approver: one gate, one
  // state); any other by its gate's one label
  const unknownLabel = (u: UnknownCheck) => (warnOf(u)?.kind === 'advisory' ? 'Open vulnerabilities' : u.gate ? gateName(u.gate) : gateLabel(u.check));
  // W9 cold approver m1: a decision accepts every unknown or none, so the legend says so and points at Reject
  const acceptHead = (several: boolean) => (several ? 'To approve, accept every unknown below; if you cannot accept one, Reject instead' : 'To approve, accept the unknown below; if you cannot accept it, Reject instead');
  const many = $derived(doubt.length + rest.length > 1);
  let ok = $state<Record<string, boolean>>({});
  const accepted = $derived(doubt.every((c) => ok[c.gate]) && rest.every((u) => ok[restKey(u)]));
  $effect(() => { if (decideKey) acceptedUnknowns.set(decideKey, accepted ? [...doubt.flatMap((c) => c.accepts ?? []), ...rest] : []); });
  // R7-07 (RC50): a Reject's reason is typed in its confirm step, the one place every Reject (the decision page, To decide,
  // the board) passes through, and is written with the decision (rejectNotes, read by the decide write)
  const rejectKey = $derived(id.startsWith('hold:') ? id.slice(5) : '');
  let reason = $state('');
  $effect(() => { reason = rejectKey ? rejectNotes.get(rejectKey) ?? '' : ''; });
  // R6-19, R15-forms (RC05): the reason a record keeps is judged by the server's one reason rule (POST /api/field-check,
  // the rule the decision write applies: delivery.DecisionNoteRefusal), so a Reject is never recorded without why
  const fc = new FieldCheck(() => (rejectKey ? ruleCheck('reason', 'why you reject it', reason, 'reason') : null));
  const rv = $derived(fc.result);
  // the reason's mark shows once the person left the field, never mid-word
  let reasonLeft = $state(false);
  const leftReason = () => (reasonLeft = true);
</script>

<Dialog label={sp.title}><h2 tabindex="-1">{sp.title}</h2>{#if warned.length}<div class="callout warn" role="note" data-confirm-warnings={warned.length}><ul class="rows">{#each warned as w, i (i)}<li data-dec-warning={w.kind} data-severity={w.severity}><span class="t1">{w.text}.{#if w.ids?.length}{' '}<a href={hrefFor(`/vulnerabilities/${seg(w.ids[0])}`)} data-dclose="1">Open {w.ids[0]}</a>{/if}</span></li>{/each}</ul></div>{/if}{#if (doubt.length || rest.length) && !sp.refused}<fieldset class="fld dlg-accept" data-accept><legend class="h4">{acceptHead(many)}</legend>{#each doubt as c (c.gate)}<label class="chk"><input type="checkbox" bind:checked={ok[c.gate]} data-accept-gate={c.gate} /> <span><b>{c.label}.</b> {#if c.reasons?.length}{acceptLine(c).replace(/\. Tick to accept the risk\.$/, ', because:')}<ul class="rows" data-check-reasons={c.reasons.length}>{#each c.reasons as r (r)}<li><span class="t1">{r}</span></li>{/each}</ul>Tick to accept the risk.{:else}{acceptLine(c)}{/if}</span></label>{/each}{#each rest as u (restKey(u))}<label class="chk"><input type="checkbox" bind:checked={ok[restKey(u)]} data-accept-gate={restKey(u)} /> <span><b>{unknownLabel(u)}.</b> {#if warnOf(u)}Unknown: {warnOf(u)?.text}.{:else}Unknown: Pacto can't tell whether {gateLabel(u.check).toLowerCase()} passes.{/if} Tick to accept the risk.</span></label>{/each}</fieldset>{/if}{#if sp.deltas?.length}<h3 class="h4">What changes</h3><Deltas d={sp.deltas} />{/if}{#if sp.code}<details class="md" data-confirm-code><summary>Code</summary><pre class="code">{sp.code}</pre></details>{/if}{#if sp.change}<h3 class="h4">What changes</h3><p data-confirm-change>{sp.change.said}.{#if sp.change.href}{' '}<a href={sp.change.href} data-dclose="1">Compare the versions and see who breaks</a>{/if}</p>{/if}<h3 class="h4">What will happen</h3><ul class="rows">{#each sp.plan as x, i (i)}<li><span class="t1">{x}</span></li>{/each}</ul>{#if sp.checks?.length}<h3 class="h4">Gates</h3><Checklist checks={sp.checks} />{/if}{#if sp.after}<p class="more" data-confirm-after>{sp.after}.</p>{/if}{#if sp.impact}{#if decision}<h3 class="h4">Who it affects</h3><p data-confirm-impact>{sp.impact}</p>{:else}<p><b>Impact.</b> {sp.impact}</p>{/if}{/if}{#if sp.prereqs?.length}<div class="callout warn" role="note" data-confirm-prereqs={sp.prereqs.length}><p class="h4">Needs something Pacto does not make</p><Prereqs ps={sp.prereqs} /></div>{/if}{#if facts.length}<dl class="kvg dlg-facts">{#each facts as [k, v], i (i)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>{/if}{#if sp.warns?.length}<div class="callout warn" role="note" data-confirm-warns><b>Before you approve.</b><ul class="rows">{#each sp.warns as w (w.text)}<li><span class="t1">{w.text} <a href={w.href} data-dclose="1">Add a backup</a></span></li>{/each}</ul></div>{/if}{#if sp.refused}<div class="callout warn" role="note">{sp.refused}</div>{/if}{#if rejectKey}<div use:form={rv}><label class="fld dec-note"><span>Why you reject it</span><textarea data-field="reason" data-reject-note aria-invalid={rv.invalid('reason', reasonLeft)} onblur={leftReason} rows="2" placeholder="what would have to change" aria-describedby="rej-e" bind:value={reason} oninput={() => rejectNotes.set(rejectKey, reason)}></textarea><small data-reject-said>{reason.trim() ? `${reasonSaid(reason)}. ` : ''}Recorded with the decision: its page, History and the Audit log show it, so whoever asks again reads it.</small></label><p class="ferr" id="rej-e" hidden={!rv.of('reason') || !reason.trim()}>{reason.trim() ? rv.of('reason') : ''}</p></div>{/if}<div class="dlg-foot">{#if sp.why}<p class="more">Why you can do this: {sp.why}</p>{/if}{#if sp.signsFor}<p class="more" data-confirm-signs>It signs for <SignsFor s={sp.signsFor} /></p>{/if}<p class="more">{sp.signed ? `This signs a record as ${sp.signAs || promptCtx.actor || 'you'}. You have 10 seconds to undo before it is signed, even if you leave this page; after that it cannot be undone, only superseded by a new decision.` : 'You can undo this.'}</p><div class="actions"><Act {action} class={actOf(id)?.destroys ? 'btn danger' : 'btn primary'} data-confirm={id} why={sp.refused ? 'Pacto refuses it: the reason is above.' : !accepted ? 'Tick every unknown at the top of this dialog first, or Reject instead.' : rv.ok ? '' : rv.why} onclick={() => confirmAct(id, sp)}>{sp.go ?? sp.title.split(':')[0]}</Act><button type="button" class="btn" data-dclose="1">Cancel</button></div></div></Dialog>
