<script module lang="ts">
  // The mockup's delItems for a service page and its contract: retire the current version, deprecate the service (its
  // next version sets service.lifecycle.deprecated), delete each claim (its next version drops the dependency). Pacto cannot tell which offering is stateful, so a claim's impact names the default deletionPolicy Orphan.
  // change is the kernel change the dialog plans (POST /api/block/plan, the same call pacto_block_plan makes); an item
  // with none removes through its own call (act). then is the change planned and published once change is published,
  // for a removal the kernel only takes after it (a gate block once the platform map no longer names it).
  import type { BlockChangeBody } from '../../../lib/api.ts';
  // short: the mockup's ovmDel button on a list row, its text (the row names what it removes; aria names both)
  export type DelItem = { key: string; label: string; verb: string; kind: string; name: string; uses: string[]; usesLabel: string; sensitive?: boolean; change?: BlockChangeBody; act?: () => Promise<string>; short?: string; then?: BlockChangeBody };
  export function svcDelItems(name: string, version: string, consumers: number, claims: { offering: string; dep: string }[], today = new Date().toISOString().slice(0, 10)): DelItem[] {
    const it: DelItem[] = [];
    // what uses a version is the kernel's answer (VersionInUse names the consumers whose range accepts no other running
    // version), never a count of every consumer
    if (version) it.push({ key: `retire:${name}@${version}`, label: `Retire version ${version}`, verb: 'Retire', kind: 'contract version', name: `${name} ${version}`, uses: [], usesLabel: 'Consumers', change: { kind: 'service', name, action: 'retire', version } });
    it.push({ key: `deprecate:${name}`, label: 'Deprecate service', verb: 'Deprecate', kind: 'service', name, uses: [`${consumers === 1 ? '1 consumer sees' : consumers + ' consumers see'} a deprecation warning`, 'history and records stay; nothing is hard-deleted'], usesLabel: 'Impact', change: { kind: 'service', name, edit: { 'service.lifecycle.deprecated': today } } });
    for (const { offering: o, dep } of claims) it.push({ key: `claim:${name}:${o}`, label: `Delete claim ${o}`, verb: 'Delete', kind: 'claim', name: `${o} of ${name}`, uses: ['the request leaves the contract', 'deletionPolicy: Orphan (default): a stateful resource keeps its data'], usesLabel: 'Impact', sensitive: true, change: { kind: 'service', name, edit: { [`dependencies.${dep}`]: null } } });
    return it;
  }
</script>

<script lang="ts">
  // The mockup's delMenu and delDialog: one lifecycle for everything a person can remove, beside the header actions and
  // never the primary. Opening the dialog plans the change through the kernel; its refusals (VersionInUse, a person
  // needed, a change the kind does not take) show with their code, and a plan with no refusal publishes on the confirm
  // button. Nothing is pretended: what the server answers is what the dialog says.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Term from '../../kit/Term.svelte';
  import { openDialog, closeDialog, toast } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { api, ApiError, type BlockPlan } from '../../../lib/api.ts';
  import { forget } from '../../data/core.ts';
  let { items }: { items: DelItem[] } = $props();
  let x = $state<DelItem | null>(null);
  let plan = $state<BlockPlan | null>(null);
  let refused = $state<{ code: string; message: string; cli?: string } | null>(null);
  let busy = $state(false);
  // the kernel checks what uses a removed block before anything else it refuses: a plan refused for another reason found
  // nothing that relies on it (0), and only an in-use refusal with no list, or no plan at all, leaves the count unknown
  let counted = $state(false);
  // a refusal for something in use lists every place the kernel counts (VersionInUse names the consumers), so the list
  // and the refusal agree
  const why = (e: unknown) => {
    if (e instanceof ApiError && e.impact.length && x) x = { ...x, uses: e.impact };
    return e instanceof ApiError ? { code: e.code || String(e.status), message: e.message } : { code: 'Unknown', message: 'Pacto did not answer' };
  };
  // open is also the page's own trigger (a × on a chip, a map node's ⋯ item): bind:this and call it
  export async function open(i: DelItem) {
    x = i; plan = null; refused = null; counted = false;
    openDialog({ kind: 'custom', label: `${i.label} ${i.name}`, body: dlg });
    if (!i.change) return;
    busy = true;
    try {
      plan = await api.blockPlan(i.change);
      const r = plan.refusals?.[0];
      // a refused delete or retire lists every use the kernel counted (impact), as the error answer does
      if (r) { refused = { code: r.code, message: r.message, cli: r.cli }; if (plan.impact?.length && x) x = { ...x, uses: plan.impact.map((a) => a.service) }; }
      counted = !r || !/InUse$/.test(r.code);
    } catch (e) { refused = why(e); if (e instanceof ApiError && e.blockPlan) plan = e.blockPlan; } finally { busy = false; }
  }
  async function confirm(i: DelItem) {
    busy = true;
    try {
      if (i.act) toast(await i.act());
      else if (i.change && plan?.intentDigest) {
        const p = await api.blockPublish({ ...i.change, intentDigest: plan.intentDigest });
        toast(`${i.label}: ${p.draft ? 'requested, waits for a person to sign' : 'done'} · ${p.ref}`);
        if (i.then) {
          const t = await api.blockPlan(i.then);
          const r = t.refusals?.[0];
          if (r) { refused = { code: r.code, message: `${i.then.kind} ${i.then.name}: ${r.message}`, cli: r.cli }; return; }
          const q = await api.blockPublish({ ...i.then, intentDigest: t.intentDigest ?? '' });
          toast(`${i.then.kind} ${i.then.name}: ${q.draft ? 'requested, waits for a person to sign' : 'removed'} · ${q.ref}`);
        }
      }
      forget();
      closeDialog();
      // the page reads again now (the live poll's own refresh), so what was removed leaves it
      window.dispatchEvent(new Event('pacto:refresh'));
    } catch (e) { refused = why(e); } finally { busy = false; }
  }
  const btnLabel = (i: DelItem) => (i.sensitive ? `Request: ${i.kind === 'claim' ? 'remove' : i.verb.toLowerCase()}` : i.label);
  // the same change as pacto block plan takes it (--action, --version, --set path=value with null dropping a path)
  const cli = (c: BlockChangeBody) => c.values ? `pacto block plan ${c.kind} --values ${c.kind}.yaml` : `pacto block plan ${c.kind}/${c.name}${c.action && c.action !== 'edit' ? ` --action ${c.action}` : ''}${c.version ? ` --version ${c.version}` : ''}${Object.entries(c.edit ?? {}).map(([k, v]) => ` --set ${k}=${v === null ? 'null' : String(v)}`).join('')}`;
  const decl = (i: DelItem) => `# ${i.verb.toLowerCase()} ${i.kind} ${i.name}\n${i.change ? cli(i.change) : ''}`;
  const spec = (i: DelItem) => promptOf({ kind: 'deletion', name: `${i.kind} ${i.name}`, goal: `Prepare this deletion: ${i.label.toLowerCase()} (${i.kind} ${i.name})`, person: true, personAct: `${i.label.toLowerCase()} ${i.name}`, ev: i.uses.length ? i.uses : ['nothing uses it'], codes: refused ? [refused.code] : [], cmd: i.change ? cli(i.change) : `pacto fleet get service:${i.name.split(' ')[0]}`, mcp: 'pacto_block_plan', steps: ['List everything that uses it and check the list is current.', refused ? `Resolve ${refused.code} first: ${refused.message}` : 'Draft the declaration change.', 'Stop before publishing: a person confirms the deletion.'] });
</script>

{#snippet dlg()}{#if x}
  <h2 tabindex="-1">{#if x.kind === 'claim'}{x.label.slice(0, x.label.indexOf('claim'))}<Term k="claim" text="claim" />{x.label.slice(x.label.indexOf('claim') + 5)}{:else}{x.label}{/if} <span class="more">{x.name}</span></h2><ol class="del-steps">{#each ['Plan', 'Impact', x.sensitive ? 'Second person' : 'Confirm', 'Publish'] as s2, i (s2)}<li aria-current={i === (refused ? 1 : 0) ? 'step' : undefined}>{s2}</li>{/each}</ol>
  <h3 class="h4">{x.usesLabel} <span class="more">{refused && !x.uses.length && !counted ? 'unknown' : x.uses.length}</span></h3>{#if x.uses.length}<ul class="rows del-uses">{#each x.uses.slice(0, 8) as u (u)}<li><span class="t1">{u}</span></li>{/each}{#if x.uses.length > 8}<li class="more">and {x.uses.length - 8} more</li>{/if}</ul>{:else if !refused}<p class="more">{busy ? 'Pacto is checking what uses it.' : 'Nothing uses it.'}</p>{/if}
  {#if refused}<div class="callout err" role="alert"><b class="mono">{refused.code}</b> {refused.message}{#if refused.cli}<br><span class="mono">{refused.cli}</span>{/if}</div>{:else if x.sensitive}<p class="more"><span class="g g-wait" aria-hidden="true">⧗</span> Sensitive: a second person approves before it applies.</p>{/if}
  <details class="md"><summary>Code</summary>{#if refused && plan?.intentDigest}<p class="more">The refused draft, intent digest <span class="mono">{plan.intentDigest}</span></p>{/if}<pre class="code">{plan?.declarations || decl(x)}</pre></details>
  <div class="actions">{#if !refused}<button type="button" class="btn" data-act="del:{x.key}" title={x.sensitive ? 'Request: ' + (x.kind === 'claim' ? `remove ${x.name}` : x.label.toLowerCase()) : x.label} disabled={busy || (!x.act && !plan?.intentDigest)} onclick={() => confirm(x!)}>{btnLabel(x)}</button>{/if}<AgentPrompt spec={spec(x)} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/if}{/snippet}

{#if items.length < 3}{#each items as i (i.key)}<button type="button" class="btn {i.short ? 'sm' : 'ph-del'}" data-del={i.key} aria-label={i.short ? `${i.short} ${i.name}` : undefined} onclick={() => open(i)}>{i.short ?? i.label}</button>{/each}
{:else}<details class="ovm"><summary class="btn" aria-label="More actions">⋯</summary><div class="ovm-l">{#each items as i (i.key)}<button type="button" class="ovm-i" data-del={i.key} onclick={(e) => { e.currentTarget.closest('details')?.removeAttribute('open'); open(i); }}>{i.label}</button>{/each}</div></details>{/if}
