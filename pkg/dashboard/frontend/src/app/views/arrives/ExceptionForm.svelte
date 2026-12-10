<script lang="ts">
  import { refusalOf } from '../../data/errors.ts';
  // The vulnerability exception's create, read, update and delete (#600 M15b), inside Add an exception on the advisory's
  // page. Each revision fleet-affected says an exception covers lists when it expires, its signer and reason. Add, Change expiry
  // and Withdraw each plan one acceptance record on the service's newest published version (POST /api/block/plan with
  // acceptVulnerability, the call pacto_block_plan accept_vulnerability makes) and publish it by its intent digest: signed
  // by a fresh login of a person who owns the service, else saved as a draft that person accepts. The newest record per
  // id wins, so a new expiry supersedes the exception and a withdrawal ends it. pick (update:<service> or withdraw:<service>,
  // from the revision drawer's links) opens the form on that exception.
  import { untrack } from 'svelte';
  import { toast } from '../../ui.svelte.ts';
  import { forget } from '../../data/core.ts';
  import { api, type BlockPlan } from '../../../lib/api.ts';
  import { revOf, perService, type AffectedItem } from '../../data/api/vulns.ts';
  let { id, items, asOf, pick = '' }: { id: string; items: AffectedItem[]; asOf: string; pick?: string } = $props();
  type Mode = 'add' | 'update' | 'withdraw';
  const day = (d: number) => { const t = new Date(Date.parse(asOf) || Date.now()); /* an unreadable asOf counts from now */ t.setUTCDate(t.getUTCDate() + d); return t.toISOString().slice(0, 10); };
  const covered = $derived(items.filter((it) => it.exception));
  const svcs = $derived(perService(items));
  const open = $derived(svcs.filter((it) => !items.some((x) => x.serviceKey === it.serviceKey && x.exception)));
  let mode = $state<Mode>('add');
  let svc = $state(''), until = $state(''), reason = $state('');
  let plan = $state<BlockPlan | null>(null);
  let refused = $state<{ code: string; message: string } | null>(null);
  let busy = $state(false);
  let done = $state<{ ref: string; draft: boolean } | null>(null);
  const target = $derived(svc || open[0]?.service || items[0]?.service || '');
  const body = $derived(mode === 'withdraw' ? { id, reason: reason.trim(), withdraw: true } : { id, until, reason: reason.trim() });
  const change = $derived({ kind: 'service', name: target, acceptVulnerability: body });
  const cli = $derived(mode === 'withdraw' ? `pacto block plan service/${target} --withdraw-vulnerability ${id} --reason '${reason.trim() || '<reason>'}'` : `pacto block plan service/${target} --accept-vulnerability ${id} --until ${until || '<date>'} --reason '${reason.trim() || '<reason>'}'`);
  const ready = $derived(!!target && !!reason.trim() && (mode === 'withdraw' || !!until));
  const VERB: Record<Mode, string> = { add: 'Plan the exception', update: 'Plan the new expiry', withdraw: 'Plan the withdrawal' };
  const reset = () => { plan = null; refused = null; done = null; };
  function start(m: Mode, it?: AffectedItem) { mode = m; svc = it?.service ?? ''; until = m === 'update' ? (it?.exception?.until ?? '') : m === 'add' ? day(14) : ''; reason = m === 'update' ? (it?.exception?.reason ?? '') : ''; reset(); }
  untrack(() => { const [m, s] = pick.split(':'); const it = covered.find((x) => x.service === s); if ((m === 'update' || m === 'withdraw') && it) start(m, it); else start('add'); });
  async function preview() {
    busy = true; reset();
    try { plan = await api.blockPlan($state.snapshot(change)); const r = plan.refusals?.[0]; if (r) { refused = { code: r.code, message: r.message }; plan = null; } }
    catch (e) { refused = refusalOf(e); } finally { busy = false; }
  }
  async function publish() {
    if (!plan?.intentDigest) return;
    busy = true;
    try { done = await api.blockPublish({ ...$state.snapshot(change), intentDigest: plan.intentDigest }); forget(); toast(done.draft ? `Saved ${done.ref} as a draft: a person who owns ${target} accepts it with their own signature.` : `Published ${done.ref}.`); }
    catch (e) { refused = refusalOf(e); plan = null; } finally { busy = false; }
  }
</script>

<h3 class="h4">Exceptions in force <span class="more">{covered.length}</span></h3>
<ul class="rows" aria-label="Exceptions in force">{#each covered as it (it.service + revOf(it))}<li data-excrow={it.service}><span class="t1">{it.service} {revOf(it)}</span><span class="r">expires {it.exception?.until}</span><span class="s">signed by {it.exception?.signer}{it.exception?.reason ? ` · ${it.exception.reason}` : ''}</span><span class="actions"><button type="button" class="btn sm" data-excedit={it.service} onclick={() => start('update', it)}>Change expiry</button><button type="button" class="btn sm" data-excwd={it.service} onclick={() => start('withdraw', it)}>Withdraw</button></span></li>{:else}<li><span class="t1">No exception covers {id} here.</span></li>{/each}</ul>
<h3 class="h4">{mode === 'add' ? 'Add an exception' : mode === 'update' ? `Change the expiry on ${target}` : `Withdraw the exception on ${target}`}{#if mode !== 'add'} <button type="button" class="btn sm" onclick={() => start('add')}>Add one instead</button>{/if}</h3>
<div class="form" data-excform={mode}>
  {#if mode === 'add'}<label class="fld"><span>Service</span><select data-excsvc="1" bind:value={svc} onchange={reset}>{#each svcs as it (it.service)}<option value={it.service}>{it.service}</option>{/each}</select></label>{/if}
  {#if mode !== 'withdraw'}<label class="fld"><span>Expires (at most 30 days ahead)</span><input type="date" data-excuntil="1" bind:value={until} oninput={reset}></label>{/if}
  <label class="fld"><span>{mode === 'withdraw' ? 'Why you withdraw it' : 'Why the vulnerability is accepted'}</span><textarea data-excreason="1" bind:value={reason} oninput={reset} rows="2"></textarea></label>
</div>
{#if refused}<div class="callout err" role="alert"><b class="mono">{refused.code}</b> {refused.message}</div>{/if}
{#if done}<p class="callout ok" role="status"><span class="g g-ok" aria-hidden="true">✓</span> {done.draft ? `Saved ${done.ref} as a draft: a person who owns ${target} accepts it with their own signature.` : `Published ${done.ref}.`}</p>
{:else if plan}<details class="md" open><summary>The record it signs</summary><pre class="code">{plan.declarations}</pre></details><p class="more" role="status">Pacto planned it with no refusal. Publishing signs it as you when you own {target}; otherwise it saves a draft its owner accepts.</p>{/if}
<p class="more mono">{cli}</p>
<div class="actions">{#if plan?.intentDigest && !done}<button type="button" class="btn primary" data-excpub="1" disabled={busy} onclick={publish}>Publish</button>{:else if !done}<button type="button" class="btn primary" data-excplan="1" disabled={busy || !ready} onclick={preview}>{ready ? VERB[mode] : 'Fill in the fields first'}</button>{/if}</div>
