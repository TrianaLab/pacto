<script lang="ts">
  // Edit (#600 M13c2, M15b): the next version of a published offering, golden path, interface or adapter sets its summary and owner team, planned
  // through POST /api/block/plan as service.summary and service.owner.team edit paths (pacto block plan --set, the same
  // call pacto_block_plan makes). The form starts from what the block declares; the plan keeps every other file of its
  // bundle, and a person publishes the next version from the block's folder (pacto publish).
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { api, ApiError, type BlockPlan } from '../../../lib/api.ts';
  let { kind, name, summary = '', team = '' }: { kind: 'offering' | 'golden-path' | 'interface' | 'adapter'; name: string; summary?: string; team?: string } = $props();
  const what = $derived(kind === 'golden-path' ? 'golden path' : kind);
  // the owner the list labels (fleet ownerLabel): a sentence, never a team, when several claim it or only contacts name it
  const owner = $derived(/^\d+ owners claim it$|^declared by contacts only$/.test(team) ? '' : team);
  let s = $state(''), t = $state('');
  let plan = $state<BlockPlan | null>(null);
  let refused = $state<{ code: string; message: string } | null>(null);
  let busy = $state(false);
  // only what changed is set: an emptied summary drops it
  const edit = $derived.by(() => {
    const e: Record<string, unknown> = {};
    if (s.trim() !== summary) e['service.summary'] = s.trim() || null;
    if (t.trim() && t.trim() !== owner) e['service.owner.team'] = t.trim();
    return e;
  });
  const cli = $derived(`pacto block plan ${kind}/${name}${Object.entries(edit).map(([k, v]) => ` --set '${k}=${JSON.stringify(v)}'`).join('')}`);
  function open() {
    s = summary; t = owner; plan = null; refused = null;
    openDialog({ kind: 'custom', label: `Edit ${what} ${name}`, body: dlg });
  }
  async function preview() {
    busy = true; plan = null; refused = null;
    try { plan = await api.blockPlan({ kind, name, edit: $state.snapshot(edit) }); const r = plan.refusals?.[0]; if (r) refused = { code: r.code, message: r.message }; }
    catch (e) { refused = e instanceof ApiError ? { code: e.code || String(e.status), message: e.message } : { code: 'Unknown', message: 'Pacto did not answer' }; }
    finally { busy = false; }
  }
  const spec = $derived(promptOf({ kind: what, name, goal: `Change the summary or owner of the ${what} ${name}`, cmd: cli, mcp: 'pacto_block_plan, then pacto_edit in the folder', steps: ['Plan the next version with pacto_block_plan (service.summary and service.owner.team edit paths).', `Apply the declarations in the ${what}'s folder with pacto_edit and review them.`, 'A person publishes the next version with pacto publish.'] }));
</script>

{#snippet dlg()}
  <h2 tabindex="-1">Edit {what} <span class="more">{name}</span></h2>
  <div class="form"><label class="fld"><span>Summary</span><input data-cef="summary" bind:value={s} oninput={() => (plan = null)} maxlength="200" placeholder="one line that says what it is for" autocomplete="off"></label>
    <label class="fld"><span>Owner team</span><input data-cef="team" bind:value={t} oninput={() => (plan = null)} placeholder="unchanged" autocomplete="off" spellcheck="false"></label></div>
  {#if refused}<div class="callout err" role="alert"><b class="mono">{refused.code}</b> {refused.message}</div>{:else if plan}<details class="md" open><summary>The next version</summary><pre class="code">{plan.declarations}</pre></details><p class="more">A person publishes it from the {what}'s folder: apply these declarations there (pacto edit), review them, then run pacto publish.</p>{/if}
  <p class="more mono">{cli}</p>
  <div class="actions"><button type="button" class="btn primary" data-ceplan="1" disabled={busy || !Object.keys(edit).length} onclick={preview}>{Object.keys(edit).length ? 'Plan the change' : 'No change yet'}</button><AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

<button type="button" class="btn" data-ceedit="{kind}:{name}" onclick={open}>Edit</button>
