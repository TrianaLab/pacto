<script module lang="ts">
  // One thing a person can remove or retire from this page, and what uses it (the impact the dialog shows).
  // what: the deletion in words when the label does not name the item ("remove eu-prod from the fleet")
  export type DelItem = { key: string; label: string; verb: string; kind: string; name: string; uses: string[]; usesLabel: string; stateful?: boolean; version?: string; what?: string; heading?: string };
</script>

<script lang="ts">
  // The mockup's delMenu() and delDialog() on the catalog's pages: Retire and Delete sit beside the header actions, never
  // as the primary one; with an offering's Copy reference and Show in Audit log they fold into one "⋯" menu. The dialog
  // shows the steps and what uses the item, read from the fleet. Its button plans the retire or delete through the
  // kernel (POST /api/block/plan with the action) as it opens, as the entity DelMenu does: a refusal shows its code; on a
  // clean plan the dialog's Retire or Delete publishes the plan you reviewed by its intent digest, signed as you or saved
  // as a draft a person accepts.
  import { openDialog, copyText, toast } from '../../ui.svelte.ts';
  import { api, ApiError, type BlockPlan } from '../../../lib/api.ts';
  import { forget } from '../../data/core.ts';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  // story, by and hint: a write this page cannot plan yet names what brings it and what to do until then
  // sm: the small buttons of a row's actions (a page header keeps the full size)
  let { items, copyRef = '', auditHref = '', story = '', by = '', hint = '', sm = false }: { items: DelItem[]; copyRef?: string; auditHref?: string; story?: string; by?: string; hint?: string; sm?: boolean } = $props();
  const extra = $derived(!!(copyRef || auditHref));
  const n = $derived(items.length + (extra ? 2 : 0));
  let cur = $state<DelItem | null>(null);
  const cmd = (x: DelItem) => `pacto block plan --${/retire/i.test(x.verb) ? 'retire' : 'delete'} '${x.kind.replace(/ /g, '-')}/${x.name}'`;
  const kindOf = (x: DelItem) => x.kind.replace(/ /g, '-');
  // a retire names the version it retires (the kernel refuses one with none, VersionRequired)
  const change = (x: DelItem) => ({ kind: kindOf(x), name: x.name, ...(x.version && /retire/i.test(x.verb) ? { version: x.version } : {}), action: (/retire/i.test(x.verb) ? 'retire' : 'delete') as 'retire' | 'delete' });
  let plan = $state<BlockPlan | null>(null);
  let refusal = $state<{ code: string; message: string } | null>(null);
  let busy = $state(false);
  let done = $state<{ ref: string; draft: boolean } | null>(null);
  const why = (e: unknown) => (e instanceof ApiError ? { code: e.code || String(e.status), message: e.message } : { code: 'Unknown', message: (e as Error)?.message || 'Pacto did not answer' });
  async function planIt(x: DelItem) {
    busy = true; refusal = null; plan = null;
    try { const p = await api.blockPlan(change(x)); const r = p.refusals?.[0]; if (r) refusal = { code: r.code, message: r.message }; else plan = p; } catch (e) { refusal = why(e); } finally { busy = false; }
  }
  async function publish(x: DelItem) {
    if (!plan?.intentDigest) return;
    busy = true;
    try { done = await api.blockPublish({ ...change(x), intentDigest: plan.intentDigest }); forget(); toast(done.draft ? `Saved ${done.ref} as a draft: a person accepts it with their own signature.` : `Published ${done.ref}.`); } catch (e) { refusal = why(e); plan = null; } finally { busy = false; }
  }
  const stepAt = $derived(done ? 3 : plan ? 2 : refusal ? 1 : 0);
  const open = (x: DelItem, e: Event) => { (e.currentTarget as Element).closest('details')?.removeAttribute('open'); cur = x; plan = null; refusal = null; done = null; openDialog({ kind: 'custom', label: `${x.heading ?? x.label} ${x.name}`, body: dlg }); if (!story) void planIt(x); };
  // the dialog's agent path (the mockup's delSpecAP): an agent prepares the same plan and stops before publishing
  const spec = (x: DelItem) => promptOf({ kind: 'deletion', name: `${x.kind} ${x.name}`, goal: `Prepare this deletion: ${x.what ?? x.label.toLowerCase()} (${x.kind} ${x.name})`, person: true, personAct: `${x.label.toLowerCase()} ${x.name}`, ev: x.uses.length ? x.uses : ['nothing uses it'], codes: refusal ? [refusal.code] : [], cmd: cmd(x), mcp: 'pacto_block_plan', steps: ['List everything that uses it and check the list is current.', refusal ? `Resolve ${refusal.code} first: ${refusal.message}` : 'Draft the declaration change.', 'Stop before publishing: a person confirms the deletion.'] });
  const copy = (e: Event) => { (e.currentTarget as Element).closest('details')?.removeAttribute('open'); copyText(copyRef, 'Reference copied'); };
</script>

{#snippet dlg()}{#if cur}{@const x = cur}<h2 tabindex="-1">{x.heading ?? x.label} <span class="more">{x.name}</span></h2><ol class="del-steps">{#each ['Plan', 'Impact', 'Confirm', 'Publish'] as s, i (s)}<li aria-current={i === stepAt ? 'step' : undefined}>{s}</li>{/each}</ol>
  <h3 class="h4">{x.usesLabel} <span class="more">{x.uses.length}</span></h3>{#if x.uses.length}<ul class="rows del-uses">{#each x.uses.slice(0, 8) as u, i (i)}<li><span class="t1">{u}</span></li>{/each}{#if x.uses.length > 8}<li class="more">and {x.uses.length - 8} more</li>{/if}</ul>{:else}<p class="more">Nothing uses it that you can see.</p>{/if}
  {#if x.stateful}<p class="more"><span class="g g-ok" aria-hidden="true">✓</span> deletionPolicy Orphan: the data stays.</p>{/if}
  {#if story}<p class="more" data-arrives={story}><span class="g g-wait" aria-hidden="true">⧗</span> {x.verb} from this page arrives with {by}. {hint}</p>
  <div class="actions"><AgentPrompt spec={spec(x)} /><button type="button" class="btn" data-dclose="1">Close</button></div>
  {:else}
  {#if refusal}<div class="callout err" role="alert"><b class="mono">{refusal.code}</b> {refusal.message}</div>{/if}
  {#if done}<p class="callout ok" role="status"><span class="g g-ok" aria-hidden="true">✓</span> {done.draft ? `Saved ${done.ref} as a draft: a person accepts it with their own signature.` : `Published ${done.ref}.`}</p>
  {:else if plan}<p class="more" role="status">Pacto planned it with no refusal{plan.needsPerson?.length ? `; a person clears ${plan.needsPerson.join(', ')}` : ''}. Publishing writes it as you.</p>{/if}
  <details class="md"><summary>Code</summary><pre class="code">{plan?.declarations || cmd(x)}</pre></details>
  <div class="actions">{#if !done && !refusal}<button type="button" class="btn" data-act-del={x.key} disabled={busy || !plan?.intentDigest} onclick={() => publish(x)}>{x.label}</button>{/if}<AgentPrompt spec={spec(x)} /><button type="button" class="btn" data-dclose="1">Close</button></div>{/if}{/if}{/snippet}

{#if n < 3}{#each items as x (x.key)}<button type="button" class="btn ph-del{sm ? ' sm' : ''}" data-del={x.key} onclick={(e) => open(x, e)}>{x.label}</button>{/each}
{:else}<details class="ovm"><summary class="btn" aria-label="More actions">⋯</summary><div class="ovm-l">{#if copyRef}<button type="button" class="ovm-i" data-copyref={copyRef} onclick={copy}>Copy reference</button>{/if}{#if auditHref}<a class="ovm-i" href={auditHref}>Show in Audit log</a>{/if}{#each items as x (x.key)}<button type="button" class="ovm-i" data-del={x.key} onclick={(e) => open(x, e)}>{x.label}</button>{/each}</div></details>{/if}
