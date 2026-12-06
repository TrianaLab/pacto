<script lang="ts">
  // Edit owner (#600 M13c2): the service's next version reassigns its owner (team, dri) and adds, changes or removes its
  // contact routes, planned through POST /api/block/plan as service.owner.* edit paths (pacto block plan --set, the same
  // call pacto_block_plan makes). The form starts from the owner and contact routes the service declares; the plan's
  // declarations are the next contract, which a person publishes from the service's folder (pacto publish).
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { api, ApiError, type BlockPlan } from '../../../lib/api.ts';
  type Contact = { type: string; value: string; purpose: string };
  let { svc, team, contacts, truncated = false }: { svc: string; team: string; contacts: Contact[]; truncated?: boolean } = $props();
  const TYPES = ['email', 'url', 'group', 'oncall', 'chat', 'other'];
  const PURPOSES = ['', 'ownership', 'support', 'escalation', 'oncall', 'notifications'];
  let t = $state(''), dri = $state('');
  let cs = $state<Contact[]>([]);
  let plan = $state<BlockPlan | null>(null);
  let refused = $state<{ code: string; message: string } | null>(null);
  let busy = $state(false);
  const clean = (l: Contact[]) => l.filter((c) => c.value.trim()).map((c) => ({ type: c.type, value: c.value.trim(), ...(c.purpose ? { purpose: c.purpose } : {}) }));
  // only what changed is set: a team or dri typed, the contact list when it differs (empty drops it)
  const edit = $derived.by(() => {
    const e: Record<string, unknown> = {};
    if (t.trim() && t.trim() !== team) e['service.owner.team'] = t.trim();
    if (dri.trim()) e['service.owner.dri'] = dri.trim();
    if (!truncated && JSON.stringify(clean(cs)) !== JSON.stringify(clean(contacts))) e['service.owner.contacts'] = clean(cs).length ? clean(cs) : null;
    return e;
  });
  const cli = $derived(`pacto block plan service/${svc}${Object.entries(edit).map(([k, v]) => ` --set '${k}=${JSON.stringify(v)}'`).join('')}`);
  function open() {
    t = team; dri = ''; cs = contacts.map((c) => ({ ...c })); plan = null; refused = null;
    openDialog({ kind: 'custom', label: `Edit owner of ${svc}`, body: dlg });
  }
  async function preview() {
    busy = true; plan = null; refused = null;
    try { plan = await api.blockPlan({ kind: 'service', name: svc, edit: $state.snapshot(edit) }); const r = plan.refusals?.[0]; if (r) refused = { code: r.code, message: r.message }; }
    catch (e) { refused = e instanceof ApiError ? { code: e.code || String(e.status), message: e.message } : { code: 'Unknown', message: 'Pacto did not answer' }; }
    finally { busy = false; }
  }
  const spec = $derived(promptOf({ kind: 'service', name: svc, goal: `Change the owner and contact routes of ${svc}`, cmd: cli, mcp: 'pacto_block_plan, then pacto_edit in the folder', steps: ['Plan the next version with pacto_block_plan (service.owner.* edit paths).', 'Apply the declarations in the service folder with pacto_edit and review them.', 'A person publishes the next version with pacto publish.'] }));
</script>

{#snippet dlg()}
  <h2 tabindex="-1">Edit owner <span class="more">{svc}</span></h2>
  <div class="form"><label class="fld"><span>Team</span><input data-owf="team" bind:value={t} oninput={() => (plan = null)} autocomplete="off" spellcheck="false"></label>
    <label class="fld"><span>Directly responsible person (optional)</span><input data-owf="dri" bind:value={dri} oninput={() => (plan = null)} placeholder="unchanged" autocomplete="off" spellcheck="false"></label></div>
  <h3 class="h4">Contact routes <span class="more">{truncated ? 'Pacto does not list them all here: change them in the contract' : cs.length}</span></h3>
  {#if !truncated}<ul class="rows" aria-label="Contact routes">{#each cs as c, i (i)}<li><select data-owc="type:{i}" aria-label="Contact {i + 1} kind" bind:value={c.type} onchange={() => (plan = null)}>{#each TYPES as x (x)}<option value={x}>{x}</option>{/each}</select><input data-owc="value:{i}" aria-label="Contact {i + 1} value" bind:value={c.value} oninput={() => (plan = null)} autocomplete="off" spellcheck="false"><select data-owc="purpose:{i}" aria-label="Contact {i + 1} purpose" bind:value={c.purpose} onchange={() => (plan = null)}>{#each PURPOSES as x (x)}<option value={x}>{x || 'any purpose'}</option>{/each}</select><button type="button" class="btn sm" data-owrm={i} aria-label="Remove contact {i + 1}" onclick={() => { cs.splice(i, 1); plan = null; }}>Remove</button></li>{/each}</ul>
    <button type="button" class="btn sm" data-owadd="1" onclick={() => { cs.push({ type: 'chat', value: '', purpose: '' }); plan = null; }}>+ Add a contact route</button>{/if}
  {#if refused}<div class="callout err" role="alert"><b class="mono">{refused.code}</b> {refused.message}</div>{:else if plan}<details class="md" open><summary>The next version</summary><pre class="code">{plan.declarations}</pre></details><p class="more">A person publishes it from the service's folder: apply these declarations there (pacto edit), review them, then run pacto publish.</p>{/if}
  <p class="more mono">{cli}</p>
  <div class="actions"><button type="button" class="btn primary" data-owplan="1" disabled={busy || !Object.keys(edit).length} onclick={preview}>{Object.keys(edit).length ? 'Plan the change' : 'No change yet'}</button><AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

<button type="button" class="btn" data-owedit={svc} onclick={open}>Edit owner</button>
