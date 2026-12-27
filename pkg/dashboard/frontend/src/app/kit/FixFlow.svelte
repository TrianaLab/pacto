<script lang="ts">
  // Fix (#600 M16 phase 6): a finding's one primary action, on Home and in the Why? drawer. It opens the ChangeFlow on the
  // exact contract line the finding is about (data/fix.ts): the line as it reads now, the range that fixes it, then Review
  // and publish, signed as you. A finding with no line Pacto changes from here gets no Fix: the dashboard offers only what
  // it can carry out, and the finding's Why? names the next step and the Agent prompt.
  import AgentPrompt from '../AgentPrompt.svelte';
  import ChangeFlow, { type Sentence } from './ChangeFlow.svelte';
  import { openDialog } from '../ui.svelte.ts';
  import { createBlockFlow } from '../data/blockFlow.svelte.ts';
  import { FieldCheck } from './fieldCheck.svelte.ts';
  import { validation, form } from './validation.ts';
  import { fixLineOf, lineText } from '../data/fix.ts';
  import { svcOf, itemPk, problemsOf, planChange, type ProductAttentionList } from '../data/flows/reads.ts';
  import { probSpec, promptOf } from './prompts.ts';
  import Act from './Act.svelte';
  import { may, when } from '../data/flows/perm.ts';
  import { teamKey } from '../data/shell/identity.ts';
  type AttRaw = NonNullable<ProductAttentionList['items']>[number];
  let { it, primary = true }: { it: AttRaw; primary?: boolean } = $props();
  const line = $derived(fixLineOf(it));
  const svc = $derived(svcOf(it) ?? '');
  let to = $state('');
  // R6-12 (RC50, RC02): the service's owner, as the attention row names it, decides the one outcome: a person off its team
  // sends the fix to that team as a draft (Send to team X for review), never Review and publish for a draft
  // R9-05 (RC38): the owner by its one key, whatever spelling the row carries ('team orders' is team orders)
  const owner = $derived(teamKey(it.owner ?? ''));
  const change = () => (line ? [{ kind: 'service', name: line.svc, edit: { [line.path]: to.trim() } }] : []);
  const flow = createBlockFlow(change, { owner: () => owner });
  // R15-forms (H4): the range typed is judged by the plan of the same change as it is typed (the server's answer at the
  // field), never by a rule here
  const fc = new FieldCheck(() => (line && to.trim() && to.trim() !== line.from ? () => Promise.all(change().map((c) => planChange(c as never))).then((ps) => ps.flatMap((p) => p.refusals ?? [])) : null), () => 'to');
  const sentences = $derived<Sentence[]>(line && to.trim() && to.trim() !== line.from ? [{ text: `${line.dep}: accept ${line.from || 'any version'} → ${to.trim()}`, remove: () => (to = line!.from) }] : []);
  const spec = $derived(promptOf(probSpec(problemsOf([{ ...it, severity: it.severity === 'info' ? 'warning' : it.severity }])[0])));
  // R10 R9-05 (RC02): the one permission result decides the button before the flow opens: a person who publishes gets the
  // filled Fix, one whose change goes to the owning team as a draft an unfilled one, and one who may change nothing a
  // disabled one with why, who can and the ask beside it (kit/Act), never a primary that refuses only at publish
  const d = $derived(may({ owner, verb: 'publish', what: svc }));
  // RC85: viewonly (the access request) draws no Fix at all; loading is busy, never denied
  const mode = $derived(when(d, { loading: 'loading', allowed: 'publish', refused: (r) => (r.ask === 'draft' ? 'draft' : r.ask === 'access-request' ? 'viewonly' : 'denied') }));
  function open() { to = line?.to ?? ''; flow.reset(); openDialog({ kind: 'custom', label: `Fix ${svc}`, body: dlg, slide: true }); }
</script>

{#snippet fields()}<div class="form" use:form={validation([...fc.rules])}>
  <p class="more">The contract line</p>
  <pre class="code" data-fix-line>{lineText(line!)}</pre>
  <label class="fld"><span>Versions of {line!.dep} {svc} accepts</span><input data-fix-to bind:value={to} oninput={() => flow.reset()} autocomplete="off" spellcheck="false" aria-invalid={fc.invalid('to')} aria-describedby="fix-to-e"></label><p class="ferr" id="fix-to-e" hidden={!fc.of('to')} data-code={fc.at('to')[0]?.code}>{fc.of('to')}</p></div>
{/snippet}
{#snippet dlg()}
  <!-- R13-23 (RC50): a side panel's heading carries its close control -->
  <header class="dlg-head"><h2 tabindex="-1">Fix {svc}</h2><button type="button" class="icon-btn" aria-label="Close" data-dclose="1">✕</button></header>
  <p>{it.reason || it.summary || it.label}</p>
  <ChangeFlow {flow} {owner} kind="service" name={line!.svc} home="#/services/{encodeURIComponent(line!.svc)}" {sentences} edit={fields} blocked={validation([...fc.refused]).why} />
  <div class="actions"><AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

<!-- cold test 17 C3: the button says what it fixes (never a tooltip only: the row says the finding) -->
<!-- R9-05 (Val): a person who may change nothing gets no Fix: the page's one view-only line says so, never a lone disabled Fix -->
{#if line && mode !== 'viewonly'}<Act action={mode === 'publish' || mode === 'draft' ? 'local' : { owner, verb: 'publish', what: svc }} class="btn sm{primary && mode === 'publish' ? ' primary' : ''}" data-fix={itemPk(it)} data-fix-mode={mode} onclick={open}>Fix the range of {line.dep}</Act>{/if}
