<script lang="ts">
  // The confirm dialog for an action (its data-act handler): what will happen, the impact, why you may do it
  // and whether it signs a record, all from the server's plan. What Confirm signs and the undo window sit in the sticky
  // footer with the buttons, so a long plan never hides them at 1280x800 (r4 M6).
  import Dialog from '../Dialog.svelte';
  import Checklist from './Checklist.svelte';
  import Deltas from './Deltas.svelte';
  import { confirmAct } from './acting.ts';
  import { promptCtx, type ActionPlan } from './prompts.ts';
  let { id, plan: sp }: { id: string; plan: ActionPlan } = $props();
</script>

<Dialog label={sp.title}><h2 tabindex="-1">{sp.title}</h2>{#if sp.deltas?.length}<h3 class="h4">What changes</h3><Deltas d={sp.deltas} />{/if}<h3 class="h4">What will happen</h3><ul class="rows">{#each sp.plan as x, i (i)}<li><span class="t1">{x}</span></li>{/each}</ul>{#if sp.impact}<p><b>Impact.</b> {sp.impact}</p>{/if}{#if sp.facts}<dl class="kvg dlg-facts">{#each sp.facts as [k, v], i (i)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>{/if}{#if sp.checks?.length}<h3 class="h4">Gates</h3><Checklist checks={sp.checks} />{/if}{#if sp.why}<p class="more">Why you can do this: {sp.why}</p>{/if}{#if sp.refused}<div class="callout warn" role="note">{sp.refused}</div>{/if}<div class="dlg-foot"><p class="more">{sp.signed ? `This signs a record as ${promptCtx.actor || 'you'}. You have 10 seconds to undo before it is signed; after that it cannot be undone, only superseded by a new decision.` : 'You can undo this.'}</p><div class="actions"><!-- svelte-ignore a11y_autofocus --><button type="button" class="btn primary" data-confirm={id} disabled={!!sp.refused} autofocus onclick={() => confirmAct(id, sp)}>{sp.title.split(':')[0]}</button><button type="button" class="btn" data-dclose="1">Cancel</button></div></div></Dialog>
