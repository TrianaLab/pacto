<script lang="ts">
  // The vulnerability exception's create, read, update and delete (#600 M15b), inside Add an exception on the advisory's
  // page. Each revision fleet-affected says an exception covers lists when it expires, its signer and reason. Add, Change expiry
  // and Withdraw each plan one acceptance record on the service's newest published version (POST /api/block/plan with
  // acceptVulnerability, the call pacto_block_plan accept_vulnerability makes) and publish it by its intent digest: signed
  // by a fresh login of a person who owns the service, else saved as a draft that person accepts. The newest record per
  // id wins, so a new expiry supersedes the exception and a withdrawal ends it. pick (update:<service> or withdraw:<service>,
  // from the revision drawer's links) opens the form on that exception.
  import { untrack } from 'svelte';
  import { forget } from '../../data/core.ts';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import ChangeFlow from '../../kit/ChangeFlow.svelte';
  import { DATE_PATTERN } from '../../kit/kit.ts';
  import { revOf, perService, type AffectedItem } from '../../data/api/vulns.ts';
  let { id, items, asOf, pick = '' }: { id: string; items: AffectedItem[]; asOf: string; pick?: string } = $props();
  type Mode = 'add' | 'update' | 'withdraw';
  const day = (d: number) => { const t = new Date(Date.parse(asOf) || Date.now()); /* an unreadable asOf counts from now */ t.setUTCDate(t.getUTCDate() + d); return t.toISOString().slice(0, 10); };
  const covered = $derived(items.filter((it) => it.exception));
  const svcs = $derived(perService(items));
  const open = $derived(svcs.filter((it) => !items.some((x) => x.serviceKey === it.serviceKey && x.exception)));
  let mode = $state<Mode>('add');
  let svc = $state(''), until = $state(''), reason = $state('');
  // the one editing pattern (ChangeFlow, #600 M16 phase 11): the fields, then Review and publish, then the result
  const target = $derived(svc || open[0]?.service || items[0]?.service || '');
  const body = $derived(mode === 'withdraw' ? { id, reason: reason.trim(), withdraw: true } : { id, until, reason: reason.trim() });
  const flow = createBlockFlow(() => (target ? [{ kind: 'service', name: target, acceptVulnerability: $state.snapshot(body) } as never] : { code: 'ParameterRequired', message: 'Pick the service the exception is for.' }));
  const cli = $derived(mode === 'withdraw' ? `pacto block plan service/${target} --withdraw-vulnerability ${id} --reason '${reason.trim() || '<reason>'}'` : `pacto block plan service/${target} --accept-vulnerability ${id} --until ${until || '<date>'} --reason '${reason.trim() || '<reason>'}'`);
  const ready = $derived(!!target && !!reason.trim() && (mode === 'withdraw' || !!until));
  const sentences = $derived(ready ? [{ text: mode === 'withdraw' ? `Withdraw the exception for ${id} on ${target}: ${reason.trim()}` : mode === 'update' ? `Accept ${id} on ${target} until ${until} instead: ${reason.trim()}` : `Accept ${id} on ${target} until ${until}: ${reason.trim()}` }] : []);
  const reset = () => flow.reset();
  function start(m: Mode, it?: AffectedItem) { mode = m; svc = it?.service ?? ''; until = m === 'update' ? (it?.exception?.until ?? '') : m === 'add' ? day(14) : ''; reason = m === 'update' ? (it?.exception?.reason ?? '') : ''; reset(); }
  untrack(() => { const [m, s] = pick.split(':'); const it = covered.find((x) => x.service === s); if ((m === 'update' || m === 'withdraw') && it) start(m, it); else start('add'); });
  // a published exception changes what the advisory page reads: the cached reads go
  $effect(() => { if (flow.published.length) forget(); });
</script>

<h3 class="h4">Exceptions in force <span class="more">{covered.length}</span></h3>
<ul class="rows" aria-label="Exceptions in force">{#each covered as it (it.service + revOf(it))}<li data-excrow={it.service}><span class="t1">{it.service} {revOf(it)}</span><span class="r">expires {it.exception?.until}</span><span class="s">signed by {it.exception?.signer}{it.exception?.reason ? ` · ${it.exception.reason}` : ''}</span><span class="actions"><button type="button" class="btn sm" data-excedit={it.service} onclick={() => start('update', it)}>Change expiry</button><button type="button" class="btn sm" data-excwd={it.service} onclick={() => start('withdraw', it)}>Withdraw</button></span></li>{:else}<li><span class="t1">No exception covers {id} here.</span></li>{/each}</ul>
{#snippet edit()}<h3 class="h4">{mode === 'add' ? 'Add an exception' : mode === 'update' ? `Change the expiry on ${target}` : `Withdraw the exception on ${target}`}{#if mode !== 'add'} <button type="button" class="btn sm" onclick={() => start('add')}>Add one instead</button>{/if}</h3>
<div class="form" data-excform={mode}>
  {#if mode === 'add'}<label class="fld"><span>Service</span><select data-excsvc="1" bind:value={svc} onchange={reset}>{#each svcs as it (it.service)}<option value={it.service}>{it.service}</option>{/each}</select></label>{/if}
  {#if mode !== 'withdraw'}<label class="fld"><span>Expires (at most 30 days ahead)</span><input type="text" inputmode="numeric" pattern={DATE_PATTERN} placeholder="YYYY-MM-DD" data-excuntil="1" bind:value={until} oninput={reset}></label>{/if}
  <label class="fld"><span>{mode === 'withdraw' ? 'Why you withdraw it' : 'Why the vulnerability is accepted'}</span><textarea data-excreason="1" bind:value={reason} oninput={reset} rows="2"></textarea></label>
</div>{/snippet}
<ChangeFlow {flow} kind="service" name={target} home={target ? '#/services/' + encodeURIComponent(target) : '#/'} {sentences} {edit} />
<p class="more mono">{cli}</p>
