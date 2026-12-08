<script lang="ts">
  // The mockup's delMenu and delDialog (frontend-06): one lifecycle for everything a person can remove, beside the header
  // actions and never the primary. Opening the dialog plans the change through the kernel (data/blockFlow); its refusals
  // (VersionInUse, a person needed, a change the kind does not take) show with their code, and a plan with no refusal
  // publishes the plan you reviewed by its intent digest, signed as you or saved as a draft a person accepts. Then the
  // page reads again, so what was removed leaves it at once. Nothing is pretended: what the server answers is what the
  // dialog says. extra: more menu items (Copy reference, Show in Audit log) folded into the same "⋯".
  import type { Snippet } from 'svelte';
  import AgentPrompt from '../AgentPrompt.svelte';
  import Term from './Term.svelte';
  import { openDialog } from '../ui.svelte.ts';
  import { promptOf } from './prompts.ts';
  import { ApiError, type BlockPublished } from '../../lib/api.ts';
  import { forget } from '../data/core.ts';
  import { createBlockFlow } from '../data/blockFlow.svelte.ts';
  import { refusalOf, type Refusal } from '../data/errors.ts';
  import { cliOf, type DelItem } from './del.ts';

  let { items, extra, sm = false }: { items: DelItem[]; extra?: Snippet; sm?: boolean } = $props();
  let x = $state<DelItem | null>(null);
  const flow = createBlockFlow(() => (x?.change ? [x.change] : []));
  const after = createBlockFlow(() => (x?.then ? [x.then] : []), { named: true });
  let actErr = $state<Refusal | null>(null);
  let acting = $state(false);
  let done = $state('');
  // the kernel checks what uses a removed block before anything else it refuses: a plan refused for another reason found
  // nothing that relies on it (0), and only an in-use refusal with no list, or no plan at all, leaves the count unknown
  let counted = $state(false);
  // functions, never $derived: the dialog lives in the Frame and outlives a DelMenu that sat in another dialog (a gate's)
  const refused = () => actErr ?? flow.errs[0] ?? after.errs[0] ?? null;
  // a refused plan answered as an error still carries its draft and intent digest
  const plan = () => { const f = flow.plans[0]; return f?.plan ?? (f?.error instanceof ApiError ? f.error.blockPlan : undefined) ?? null; };
  const busy = () => flow.busy || after.busy || acting;
  // a refusal for something in use lists every place the kernel counts (VersionInUse names the consumers), so the list
  // and the refusal agree
  const usesFrom = (e: unknown, alt?: string[]) => {
    const u = e instanceof ApiError && e.impact.length ? e.impact : alt;
    if (u?.length && x) x = { ...x, uses: u };
  };
  // open is also the page's own trigger (a × on a chip, a map node's ⋯ item): bind:this and call it
  export async function open(i: DelItem) {
    x = i; actErr = null; done = ''; counted = false; flow.reset(); after.reset();
    openDialog({ kind: 'custom', label: `${i.heading ?? i.label} ${i.name}`, body: dlg });
    if (!i.change) return;
    await flow.preview();
    const p = flow.plans[0], r = flow.errs[0];
    usesFrom(p?.error, p?.plan?.refusals?.length ? p.plan.impact?.map((a) => a.service) : undefined);
    counted = !p?.error && !(r && /InUse$/.test(r.code));
  }
  const said = (p: BlockPublished) => (p.draft ? `Saved ${p.ref} as a draft: a person accepts it with their own signature.` : `Published ${p.ref}.`);
  async function confirm(i: DelItem) {
    acting = true; actErr = null;
    try {
      if (i.act) { done = await i.act(); forget(); window.dispatchEvent(new Event('pacto:refresh')); return; }
      if (!(await flow.publish())) { usesFrom(flow.error); return; }
      const msg = said(flow.published[0]);
      if (i.then) {
        await after.preview();
        if (after.errs.length || !(await after.publish())) return;
        done = `${msg} ${i.then.kind} ${i.then.name}: ${said(after.published[0])}`;
      } else done = msg;
    } catch (e) { actErr = refusalOf(e); } finally { acting = false; }
  }
  const btnLabel = (i: DelItem) => (i.sensitive ? `Request: ${i.kind === 'claim' ? 'remove' : i.verb.toLowerCase()}` : i.label);
  const decl = (i: DelItem) => `# ${i.verb.toLowerCase()} ${i.kind} ${i.name}\n${i.change ? cliOf(i.change) : ''}`;
  const spec = (i: DelItem) => promptOf({ kind: 'deletion', name: `${i.kind} ${i.name}`, goal: `Prepare this deletion: ${i.what ?? i.label.toLowerCase()} (${i.kind} ${i.name})`, person: true, personAct: `${i.label.toLowerCase()} ${i.name}`, ev: i.uses.length ? i.uses : ['nothing uses it'], codes: refused() ? [refused()!.code] : [], cmd: i.change ? cliOf(i.change) : `pacto fleet get service:${i.name.split(' ')[0]}`, mcp: 'pacto_block_plan', steps: ['List everything that uses it and check the list is current.', refused() ? `Resolve ${refused()!.code} first: ${refused()!.message}` : 'Draft the declaration change.', 'Stop before publishing: a person confirms the deletion.'] });
  const stepAt = () => (done ? 3 : refused() ? 1 : 0);
  const pick = (e: Event, i: DelItem) => { (e.currentTarget as Element).closest('details')?.removeAttribute('open'); void open(i); };
  const fold = $derived(items.length >= 3 || (!!extra && items.length > 0));
</script>

{#snippet dlg()}{#if x}{@const h = x.heading ?? x.label}{@const r = refused()}
  <h2 tabindex="-1">{#if x.kind === 'claim' && !x.heading}{h.slice(0, h.indexOf('claim'))}<Term k="claim" text="claim" />{h.slice(h.indexOf('claim') + 5)}{:else}{h}{/if} <span class="more">{x.name}</span></h2><ol class="del-steps">{#each ['Plan', 'Impact', x.sensitive ? 'Second person' : 'Confirm', 'Publish'] as s2, i (s2)}<li aria-current={i === stepAt() ? 'step' : undefined}>{s2}</li>{/each}</ol>
  <h3 class="h4">{x.usesLabel} <span class="more">{refused() && !x.uses.length && !counted ? 'unknown' : x.uses.length}</span></h3>{#if x.uses.length}<ul class="rows del-uses">{#each x.uses.slice(0, 8) as u, i (i)}<li><span class="t1">{u}</span></li>{/each}{#if x.uses.length > 8}<li class="more">and {x.uses.length - 8} more</li>{/if}</ul>{:else if !refused()}<p class="more">{busy() ? 'Pacto is checking what uses it.' : 'Nothing uses it.'}</p>{/if}
  {#if x.stateful}<p class="more"><span class="g g-ok" aria-hidden="true">✓</span> deletionPolicy Orphan: the data stays.</p>{/if}
  {#if r}<div class="callout err" role="alert"><b class="mono">{r.code}</b> {r.message}{#if r.cli}<br><span class="mono">{r.cli}</span>{/if}</div>{:else if done}<p class="callout ok" role="status"><span class="g g-ok" aria-hidden="true">✓</span> {done}</p>{:else if x.sensitive}<p class="more"><span class="g g-wait" aria-hidden="true">⧗</span> Sensitive: a second person approves before it applies.</p>{:else if flow.plan}<p class="more" role="status">Pacto planned it with no refusal{flow.plan.needsPerson?.length ? `; a person clears ${flow.plan.needsPerson.join(', ')}` : ''}. Publishing writes it as you.</p>{/if}
  <details class="md"><summary>Code</summary>{#if refused() && plan()?.intentDigest}<p class="more">The refused draft, intent digest <span class="mono">{plan()?.intentDigest}</span></p>{/if}<pre class="code">{plan()?.declarations || decl(x)}</pre></details>
  <div class="actions">{#if !refused() && !done}<button type="button" class="btn" data-act="del:{x.key}" data-act-del={x.key} title={x.sensitive ? 'Request: ' + (x.kind === 'claim' ? `remove ${x.name}` : x.label.toLowerCase()) : x.label} disabled={busy() || (!x.act && !flow.ready)} onclick={() => confirm(x!)}>{btnLabel(x)}</button>{/if}<AgentPrompt spec={spec(x)} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/if}{/snippet}

{#if !fold}{#each items as i (i.key)}<button type="button" class="btn {i.short ? 'sm' : sm ? 'ph-del sm' : 'ph-del'}" data-del={i.key} aria-label={i.short ? `${i.short} ${i.name}` : undefined} onclick={() => open(i)}>{i.short ?? i.label}</button>{/each}
{:else}<details class="ovm"><summary class="btn" aria-label="More actions">⋯</summary><div class="ovm-l">{@render extra?.()}{#each items as i (i.key)}<button type="button" class="ovm-i" data-del={i.key} onclick={(e) => pick(e, i)}>{i.label}</button>{/each}</div></details>{/if}
