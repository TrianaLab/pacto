<script lang="ts">
  // The producers Pacto installs (#600 M13c2), inside the Provisioning card of Data sources: one page of GET
  // /api/block/list?kind=producer. Install a producer and Edit open one form: the values you set (type, package,
  // dependencies, install, identity, hosted) as JSON, planned over the newest declaration (POST /api/block/plan, the same
  // call pacto block plan and pacto_block_plan make) and published by the plan's intent digest as you, or saved as a draft
  // a person accepts. Edit shows the declaration as published: only the fields you set change. Remove plans the delete,
  // which the kernel refuses while an offering renders through it. A read that fails is unknown, never "no producer".
  import AgentPrompt from '../../AgentPrompt.svelte';
  import DelActions from '../offerings/DelActions.svelte';
  import { openDialog, toast } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { forget } from '../../data/core.ts';
  import { api, ApiError, type BlockList, type BlockPlan } from '../../../lib/api.ts';

  let page = $state<BlockList | null | undefined>(undefined);
  let err = $state('');
  $effect(() => { api.blockList({ kind: 'producer' }).then((p) => (page = p), (e) => { page = null; err = (e as Error)?.message || 'Pacto did not answer'; }); });

  let cur = $state<{ name: string; ref: string } | null>(null);
  let name = $state(''), values = $state('');
  let published = $state<string | null>(null);
  let plan = $state<BlockPlan | null>(null);
  let refused = $state<{ code: string; message: string } | null>(null);
  let busy = $state(false);
  let done = $state<{ ref: string; draft: boolean } | null>(null);
  const why = (e: unknown) => (e instanceof ApiError ? { code: e.code || String(e.status), message: e.message } : { code: 'Unknown', message: (e as Error)?.message || 'Pacto did not answer' });
  const parsed = $derived.by(() => { try { const v = JSON.parse(values || '{}'); return v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, unknown>) : null; } catch { return null; } });
  const change = $derived({ kind: 'producer', name: name.trim(), values: parsed ?? {} });
  const cli = $derived(`pacto block plan producer/${name.trim() || '<name>'} --values values.json`);
  function open(x: { name: string; ref: string } | null) {
    cur = x; name = x?.name ?? ''; published = null; plan = null; refused = null; done = null;
    values = x ? '{\n  \n}' : '{\n  "type": "provider",\n  "package": ""\n}';
    openDialog({ kind: 'custom', label: x ? `Edit producer ${x.name}` : 'Install a producer', body: dlg });
    if (x?.ref) api.blockGet({ ref: x.ref, detail: 'code' }).then((d) => (published = d.declarations ?? ''), () => (published = ''));
  }
  async function preview() {
    busy = true; plan = null; refused = null;
    try { const p = await api.blockPlan($state.snapshot(change)); const r = p.refusals?.[0]; if (r) refused = { code: r.code, message: r.message }; else plan = p; } catch (e) { refused = why(e); } finally { busy = false; }
  }
  async function publish() {
    if (!plan?.intentDigest) return;
    busy = true;
    try { done = await api.blockPublish({ ...$state.snapshot(change), intentDigest: plan.intentDigest }); forget(); toast(done.draft ? `Saved ${done.ref} as a draft: a person accepts it with their own signature.` : `Published ${done.ref}.`); } catch (e) { refused = why(e); plan = null; } finally { busy = false; }
  }
  const spec = $derived(promptOf({ kind: 'producer', name: name.trim() || 'a producer', goal: cur ? `Change the producer ${cur.name}` : 'Install a producer', cmd: cli, mcp: 'pacto_block_plan, then pacto_block_publish', person: true, personAct: 'publish the producer', steps: ['Plan the producer with pacto_block_plan (kind producer, the values you set).', 'Show the plan and its refusals to a person.', 'A person publishes the plan you reviewed by its intent digest.'] }));
</script>

{#snippet dlg()}
  <h2 tabindex="-1">{cur ? 'Edit producer' : 'Install a producer'} {#if cur}<span class="more">{cur.name}</span>{/if}</h2>
  <div class="form">{#if !cur}<label class="fld"><span>Name</span><input data-prf="name" bind:value={name} oninput={() => (plan = null)} placeholder="crossplane-aws" autocomplete="off" spellcheck="false"></label>{/if}
    <label class="fld"><span>Values to set, JSON <span class="more">type, package, dependencies, install, identity or hosted</span></span><textarea class="code" data-prf="values" rows="6" spellcheck="false" autocomplete="off" bind:value={values} oninput={() => { plan = null; refused = null; }} aria-invalid={parsed ? undefined : 'true'}></textarea></label></div>
  {#if !parsed}<p class="more" role="alert">The values are one JSON object.</p>{/if}
  {#if cur}<details class="md"><summary>As published</summary><pre class="code">{published ?? 'Pacto is reading the published declaration…'}{#if published === ''}Pacto could not read the published declaration, so it is unknown here.{/if}</pre></details><p class="more">Only the fields you set change; everything else stays as published.</p>{/if}
  {#if refused}<div class="callout err" role="alert"><b class="mono">{refused.code}</b> {refused.message}</div>{/if}
  {#if done}<p class="callout ok" role="status"><span class="g g-ok" aria-hidden="true">✓</span> {done.draft ? `Saved ${done.ref} as a draft: a person accepts it with their own signature.` : `Published ${done.ref}.`}</p>
  {:else if plan}<details class="md" open><summary>The plan{plan.needsPerson?.length ? `: a person clears ${plan.needsPerson.join(', ')}` : ''}</summary><pre class="code">{plan.declarations}</pre></details>{/if}
  <p class="more mono">{cli}</p>
  <div class="actions">{#if plan && !done}<button type="button" class="btn primary" data-prpub="1" disabled={busy || !plan.intentDigest} onclick={publish}>Publish</button>{:else if !done}<button type="button" class="btn primary" data-prplan="1" disabled={busy || !parsed || !name.trim()} onclick={preview}>Plan the change</button>{/if}<AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

<h3 class="h4">Producers <span class="more">{page ? (page.blocks?.length ?? 0) + (page.hidden ? `, and ${page.hidden} you cannot see` : '') : ''}</span></h3>
{#if page === undefined}<p class="more" role="status">Pacto is reading the producers it installs…</p>
{:else if page === null}<p class="more" role="status">The producers Pacto installs are unknown: {err}.</p>
{:else if page.blocks?.length}<ul class="rows">{#each page.blocks as b (b.ref)}<li><span class="t1"><b>{b.name}</b> <span class="mono more">{b.ref}</span></span><span class="actions"><button type="button" class="btn sm" data-predit={b.name} onclick={() => open({ name: b.name, ref: b.ref })}>Edit</button><DelActions items={[{ key: `producer:${b.name}`, label: 'Remove producer', verb: 'Delete', kind: 'producer', name: b.name, uses: [], usesLabel: 'Offerings that render through it' }]} /></span></li>{/each}</ul>{#if page.nextCursor}<p class="more">More producers than one page: an unlisted one is unknown here (pacto block list --kind producer).</p>{/if}
{:else}<p class="more">Pacto installs no producer yet.</p>{/if}
<div class="actions"><button type="button" class="btn" data-prinstall="1" onclick={() => open(null)}>Install a producer</button></div>
