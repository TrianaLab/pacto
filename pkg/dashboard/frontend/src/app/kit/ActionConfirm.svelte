<script lang="ts">
  // The confirm dialog for an action (its data-act handler): what will happen, the impact, why you may do it
  // and whether it signs a record, all from the server's plan. What Confirm signs and the undo window sit in the sticky
  // footer with the buttons, so a long plan never hides them at 1280x800 (r4 M6).
  import Dialog from '../Dialog.svelte';
  import Checklist from './Checklist.svelte';
  import Deltas from './Deltas.svelte';
  import { confirmAct } from './acting.ts';
  import { promptCtx, acceptLine, type ActionPlan } from './prompts.ts';
  let { id, plan: sp }: { id: string; plan: ActionPlan } = $props();
  // cold test 7 C1: a gate Pacto cannot tell or that fails is listed under the gates, and the person ticks each before
  // the change moves; cold test 15 M6: the gates come right after What will happen, above the facts, so they are never
  // below the fold behind the sticky footer; cold test 8 C2: in the dialog's own flow, never in the sticky foot's small scroll (a person's approval the change waits for is this decision itself)
  const doubt = $derived(id.startsWith('approve:') ? (sp.checks ?? []).filter((c) => !c.wait && c.tri !== 'OK') : []);
  let ok = $state<Record<string, boolean>>({});
  const accepted = $derived(doubt.every((c) => ok[c.gate]));
</script>

<Dialog label={sp.title}><h2 tabindex="-1">{sp.title}</h2>{#if sp.deltas?.length}<h3 class="h4">What changes</h3><Deltas d={sp.deltas} />{/if}{#if sp.code}<details class="md" data-confirm-code><summary>Code</summary><pre class="code">{sp.code}</pre></details>{/if}<h3 class="h4">What will happen</h3><ul class="rows">{#each sp.plan as x, i (i)}<li><span class="t1">{x}</span></li>{/each}</ul>{#if sp.checks?.length}<h3 class="h4">Gates</h3><Checklist checks={sp.checks} />{/if}{#if sp.impact}<p><b>Impact.</b> {sp.impact}</p>{/if}{#if sp.prereqs?.length}<div class="callout warn" role="note" data-confirm-prereqs={sp.prereqs.length}><p class="h4">Needs something Pacto does not make</p><ul>{#each sp.prereqs as x (x.code + x.text)}<li data-code={x.code}>{x.text} {x.fix}</li>{/each}</ul></div>{/if}{#if sp.facts}<dl class="kvg dlg-facts">{#each sp.facts as [k, v], i (i)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>{/if}{#if sp.warns?.length}<div class="callout warn" role="note" data-confirm-warns><b>Before you approve.</b><ul class="rows">{#each sp.warns as w (w.text)}<li><span class="t1">{w.text} <a href={w.href} data-dclose="1">Add a backup</a></span></li>{/each}</ul></div>{/if}{#if sp.refused}<div class="callout warn" role="note">{sp.refused}</div>{/if}{#if doubt.length && !sp.refused}<fieldset class="fld dlg-accept" data-accept><legend class="h4">Before you approve, tick each gate you accept</legend>{#each doubt as c (c.gate)}<label class="chk"><input type="checkbox" bind:checked={ok[c.gate]} data-accept-gate={c.gate} /> <span><b>{c.label}.</b> {acceptLine(c)}</span></label>{/each}</fieldset>{/if}<div class="dlg-foot">{#if sp.why}<p class="more">Why you can do this: {sp.why}</p>{/if}<p class="more">{sp.signed ? `This signs a record as ${promptCtx.actor || 'you'}. You have 10 seconds to undo before it is signed, even if you leave this page; after that it cannot be undone, only superseded by a new decision.` : 'You can undo this.'}</p><div class="actions"><button type="button" class="btn primary" data-confirm={id} disabled={!!sp.refused || !accepted} title={!sp.refused && !accepted ? 'Tick each gate you accept first' : undefined} onclick={() => confirmAct(id, sp)}>{sp.go ?? sp.title.split(':')[0]}</button><button type="button" class="btn" data-dclose="1">Cancel</button></div></div></Dialog>
