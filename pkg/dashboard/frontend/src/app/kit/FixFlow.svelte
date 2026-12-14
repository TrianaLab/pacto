<script lang="ts">
  // Fix (#600 M16 phase 6): a finding's one primary action, on Home and in the Why? drawer. It opens the ChangeFlow on the
  // exact contract line the finding is about (data/fix.ts): the line as it reads now, the range that fixes it, then Review
  // and publish, signed as you. A finding with no line Pacto changes from here says what to do, asks an agent and opens
  // the contract.
  import AgentPrompt from '../AgentPrompt.svelte';
  import ChangeFlow, { type Sentence } from './ChangeFlow.svelte';
  import { openDialog } from '../ui.svelte.ts';
  import { createBlockFlow } from '../data/blockFlow.svelte.ts';
  import { fixLineOf, lineText } from '../data/fix.ts';
  import { svcOf, itemPk } from '../data/api/findings.ts';
  import { problemsOf } from '../data/api/home.ts';
  import { probSpec, promptOf } from './prompts.ts';
  import type { ProductAttentionList } from '../../lib/api.ts';
  type AttRaw = NonNullable<ProductAttentionList['items']>[number];
  let { it, primary = true }: { it: AttRaw; primary?: boolean } = $props();
  const line = $derived(fixLineOf(it));
  const svc = $derived(svcOf(it) ?? '');
  let to = $state('');
  const flow = createBlockFlow(() => (line ? [{ kind: 'service', name: line.svc, edit: { [line.path]: to.trim() } }] : []));
  const sentences = $derived<Sentence[]>(line && to.trim() && to.trim() !== line.from ? [{ text: `${line.dep}: accept ${line.from || 'any version'} → ${to.trim()}`, remove: () => (to = line!.from) }] : []);
  const spec = $derived(promptOf(probSpec(problemsOf([{ ...it, severity: it.severity === 'info' ? 'warning' : it.severity }])[0])));
  function open() { to = line?.to ?? ''; flow.reset(); openDialog({ kind: 'custom', label: line ? `Fix ${svc}` : `What to do about ${svc}`, body: dlg }); }
</script>

{#snippet form()}
  <p class="more">The contract line</p>
  <pre class="code" data-fix-line>{lineText(line!)}</pre>
  <label class="fld"><span>Versions of {line!.dep} {svc} accepts</span><input data-fix-to bind:value={to} oninput={() => flow.reset()} autocomplete="off" spellcheck="false"></label>
{/snippet}
{#snippet dlg()}
  <h2 tabindex="-1">{line ? `Fix ${svc}` : `What to do about ${svc}`}</h2>
  <p>{it.reason || it.summary || it.label}</p>
  {#if line}<ChangeFlow {flow} kind="service" name={line.svc} home="#/services/{encodeURIComponent(line.svc)}" {sentences} edit={form} />
  {:else}<p data-fix-next>{it.nextStep || 'Pacto names no next step for this finding.'}</p>
    <p class="more">Pacto cannot change this part of the contract from the dashboard yet. An agent can, or you can in the repository.</p>
    <p class="actions"><a class="btn" href="#/services/{encodeURIComponent(svc)}/changes">Open the contract</a></p>{/if}
  <div class="actions"><AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

<!-- a finding Pacto cannot change from here is never offered as a Fix: the button says what it opens -->
<button type="button" class="btn sm{primary && line ? ' primary' : ''}" data-fix={itemPk(it)} data-fix-can={line ? '1' : undefined} onclick={open}>{line ? 'Fix' : 'What to do'}</button>
