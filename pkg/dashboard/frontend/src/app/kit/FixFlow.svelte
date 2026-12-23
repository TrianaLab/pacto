<script lang="ts">
  // Fix (#600 M16 phase 6): a finding's one primary action, on Home and in the Why? drawer. It opens the ChangeFlow on the
  // exact contract line the finding is about (data/fix.ts): the line as it reads now, the range that fixes it, then Review
  // and publish, signed as you. A finding with no line Pacto changes from here gets no Fix: the dashboard offers only what
  // it can carry out, and the finding's Why? names the next step and the Agent prompt.
  import AgentPrompt from '../AgentPrompt.svelte';
  import ChangeFlow, { type Sentence } from './ChangeFlow.svelte';
  import { openDialog } from '../ui.svelte.ts';
  import { createBlockFlow } from '../data/blockFlow.svelte.ts';
  import { fixLineOf, lineText } from '../data/fix.ts';
  import { svcOf, itemPk, problemsOf, type ProductAttentionList } from '../data/flows/reads.ts';
  import { probSpec, promptOf } from './prompts.ts';
  type AttRaw = NonNullable<ProductAttentionList['items']>[number];
  let { it, primary = true }: { it: AttRaw; primary?: boolean } = $props();
  const line = $derived(fixLineOf(it));
  const svc = $derived(svcOf(it) ?? '');
  let to = $state('');
  // R6-12 (RC50, RC02): the service's owner, as the attention row names it, decides the one outcome: a person off its team
  // sends the fix to that team as a draft (Send to team X for review), never Review and publish for a draft
  const owner = $derived(it.owner && !/\s/.test(it.owner) ? it.owner : '');
  const flow = createBlockFlow(() => (line ? [{ kind: 'service', name: line.svc, edit: { [line.path]: to.trim() } }] : []), { owner: () => owner });
  const sentences = $derived<Sentence[]>(line && to.trim() && to.trim() !== line.from ? [{ text: `${line.dep}: accept ${line.from || 'any version'} → ${to.trim()}`, remove: () => (to = line!.from) }] : []);
  const spec = $derived(promptOf(probSpec(problemsOf([{ ...it, severity: it.severity === 'info' ? 'warning' : it.severity }])[0])));
  function open() { to = line?.to ?? ''; flow.reset(); openDialog({ kind: 'custom', label: `Fix ${svc}`, body: dlg, slide: true }); }
</script>

{#snippet form()}
  <p class="more">The contract line</p>
  <pre class="code" data-fix-line>{lineText(line!)}</pre>
  <label class="fld"><span>Versions of {line!.dep} {svc} accepts</span><input data-fix-to bind:value={to} oninput={() => flow.reset()} autocomplete="off" spellcheck="false"></label>
{/snippet}
{#snippet dlg()}
  <h2 tabindex="-1">Fix {svc}</h2>
  <p>{it.reason || it.summary || it.label}</p>
  <ChangeFlow {flow} kind="service" name={line!.svc} home="#/services/{encodeURIComponent(line!.svc)}" {sentences} edit={form} />
  <div class="actions"><AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

<!-- cold test 17 C3: the button says what it fixes (never a tooltip only: the row says the finding) -->
{#if line}<button type="button" class="btn sm{primary ? ' primary' : ''}" data-fix={itemPk(it)} onclick={open}>Fix the range of {line.dep}</button>{/if}
