<script lang="ts">
  // The vulnerability exception's create, read, update and delete (#600 M15b), inside Add an exception on the advisory's
  // page. Each revision fleet-affected says an exception covers lists when it expires, its signer and reason. Add, Change expiry
  // and Withdraw each plan one acceptance record on the service's newest published version (POST /api/block/plan with
  // acceptVulnerability, the call pacto_block_plan accept_vulnerability makes) and publish it by its intent digest: signed
  // by a fresh login of a person who owns the service, else saved as a draft that person accepts. The newest record per
  // id wins, so a new expiry supersedes the exception and a withdrawal ends it. pick (update:<service> or withdraw:<service>,
  // from the revision drawer's links) opens the form on that exception.
  import Cli from '../../kit/Cli.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import { untrack } from 'svelte';
  import { forget } from '../../data/core.ts';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import ChangeFlow from '../../kit/ChangeFlow.svelte';
  import { teamKey } from '../../data/facts.ts';
  import { revOf, perService, type AffectedItem } from '../../data/flows/reads.ts';
  import { exceptionsInForce } from '../../data/flows/vuln.ts';
  import { validation, form, required } from '../../kit/validation.ts';
  import { FieldCheck } from '../../kit/fieldCheck.svelte.ts';
  import { planChange } from '../../data/flows/reads.ts';
  import { fieldRules } from '../../data/fieldRules.svelte.ts';
  // the bounds a native hint states (GET /api/field-rules): absent until they land
  const RULES = $derived(fieldRules());
  let { id, items, asOf, pick = '' }: { id: string; items: AffectedItem[]; asOf: string; pick?: string } = $props();
  type Mode = 'add' | 'update' | 'withdraw';
  const day = (d: number) => { const t = new Date(Date.parse(asOf) || Date.now()); /* an unreadable asOf counts from now */ t.setUTCDate(t.getUTCDate() + d); return t.toISOString().slice(0, 10); };
  // one exception record per service (R5-04): it covers every revision of the service the advisory lists, so Exceptions in
  // force has one row per record, naming the revisions it covers, never one row per revision
  const inForce = $derived(exceptionsInForce(items));
  const covered = $derived(inForce.rows);
  const svcs = $derived(perService(items));
  const open = $derived(svcs.filter((it) => !items.some((x) => x.serviceKey === it.serviceKey && x.exception)));
  let mode = $state<Mode>('add');
  let svc = $state(''), until = $state(''), reason = $state('');
  // the one editing pattern (ChangeFlow, #600 M16 phase 11): the fields, then Review and publish, then the result
  const target = $derived(svc || open[0]?.service || items[0]?.service || '');
  const body = $derived(mode === 'withdraw' ? { id, reason: reason.trim(), withdraw: true } : { id, until, reason: reason.trim() });
  // the team that owns the service the record is published on: who signs it, else whom the draft goes to
  const owner = $derived(teamKey(items.find((x) => x.service === target)?.owner ?? ''));
  // R15-fields: no service picked is required()'s (v below, ChangeFlow blocked); the flow plans nothing then
  const flow = createBlockFlow(() => (target ? [{ kind: 'service', name: target, acceptVulnerability: $state.snapshot(body) } as never] : []));
  const cli = $derived(mode === 'withdraw' ? `pacto block plan service/${target} --withdraw-vulnerability ${id} --reason '${reason.trim() || '<reason>'}'` : `pacto block plan service/${target} --accept-vulnerability ${id} --until ${until || '<date>'} --reason '${reason.trim() || '<reason>'}'`);
  // one validation result (round 3 W04, R15-forms, RC05): the exception's own check (the plan pacto block plan
  // --accept-vulnerability runs: the date after today and at most delivery.MaxExceptionDays ahead, the one reason rule) as
  // the fields are typed, not first at Review; each refusal shows at the field its flag names, and it drives Review
  // (ChangeFlow blocked)
  // R16-14: a refusal names a field by its flag (--reason) or by its body key (acceptVulnerability.reason): both show at
  // that field, never as a form-wide raw key. An empty reason is required()'s, said in words as the action's reason, and
  // the check runs once there is a reason to judge, so no validator message shows before the person typed one
  const AT: Record<string, string> = { '--until': 'until', '--reason': 'reason', until: 'until', reason: 'reason' };
  const fc = new FieldCheck(() => { if (!target || !reason.trim()) return null; const c = { kind: 'service', name: target, acceptVulnerability: $state.snapshot(body) }; return () => planChange(c as never).then((r) => r.refusals ?? []); }, (path) => AT[path] ?? AT[path.split('.').pop() ?? ''] ?? '');
  const v = $derived(validation([required('svc', target, 'the service the exception is for'), required('reason', reason, mode === 'withdraw' ? 'the reason you withdraw it' : 'the reason it is accepted'), ...fc.rules]));
  // R6-12 (RC50): the record covers every revision of the service the advisory lists, and the review names each one, so
  // the scope it publishes is the scope it says
  const revs = $derived([...new Set(items.filter((x) => x.service === target).map(revOf))]);
  // R8-22 (RC58): the record covers every revision of the service the advisory lists, as the intro says: the summary names
  // them all, never one pinned version, and What changes says what the production gate then does
  const scope = $derived(revs.length ? `${target} (${revs.length === 1 ? 'revision' : 'revisions'} ${revs.join(', ')})` : `every revision of ${target} the advisory lists`);
  const gateSaid = $derived(target ? (mode === 'withdraw' ? `The production gate refuses ${target} for ${id} again from the moment it is withdrawn.` : `The production gate lets ${scope} pass despite ${id} until ${until}; then it refuses it again.`) : '');
  const sentences = $derived(target ? [{ text: mode === 'withdraw' ? `Withdraw the exception for ${id} on ${scope}: ${reason.trim()}` : mode === 'update' ? `Accept ${id} on ${scope} until ${until} instead: ${reason.trim()}` : `Accept ${id} on ${scope} until ${until}: ${reason.trim()}` }] : []);
  const reset = () => flow.reset();
  function start(m: Mode, it?: AffectedItem) { mode = m; svc = it?.service ?? open[0]?.service ?? items[0]?.service ?? ''; /* R5-04: the service is chosen once, never re-read from the list a publish changes */ until = m === 'update' ? (it?.exception?.until ?? '') : m === 'add' ? day(14) : ''; reason = m === 'update' ? (it?.exception?.reason ?? '') : ''; reset(); }
  untrack(() => { const [m, s] = pick.split(':'); const it = covered.find((x) => x.service === s); if ((m === 'update' || m === 'withdraw') && it) start(m, it); else start('add'); });
  // a published exception changes what the advisory page reads: the cached reads go
  $effect(() => { if (flow.published.length) forget(); });
</script>

<h3 class="h4">Exceptions in force</h3>
<ul class="rows" aria-label="Exceptions in force">{#each covered as it (it.serviceKey)}<li data-excrow={it.service}><span class="t1">{it.service} {it.revs.join(', ')}</span><span class="r">expires {it.exception?.until}</span><span class="s">signed by {it.exception?.signer}{it.exception?.reason ? ` · ${it.exception.reason}` : ''}</span><span class="actions"><button type="button" class="btn sm" data-excedit={it.service} onclick={() => start('update', it)}>Change expiry</button><button type="button" class="btn sm" data-excwd={it.service} onclick={() => start('withdraw', it)}>Withdraw</button></span></li>{:else}<li><span class="t1">No exception covers {id} here.</span></li>{/each}</ul>
{#snippet edit()}<h3 class="h4">{mode === 'add' ? 'Add an exception' : mode === 'update' ? `Change the expiry on ${target}` : `Withdraw the exception on ${target}`}{#if mode !== 'add'}{' '}<button type="button" class="btn sm" onclick={() => start('add')}>Add one instead</button>{/if}</h3>
<div class="form" data-excform={mode} use:form={v}>
  {#if mode === 'add'}<label class="fld"><span>Service</span><select data-field="svc" data-excsvc="1" value={target} onchange={(e) => { svc = e.currentTarget.value; reset(); }}>{#each svcs as it (it.service)}<option value={it.service} selected={it.service === target}>{it.service}</option>{/each}</select></label>{/if}
  {#if mode !== 'withdraw'}<label class="fld"><span>Expires{#if RULES} (at most {RULES.exceptionDays} days ahead){/if}</span><input type="date" min={day(1)} max={RULES ? day(RULES.exceptionDays) : undefined} data-excuntil="1" bind:value={until} oninput={reset} aria-invalid={v.invalid('until', !!until.trim())} aria-describedby="exc-until-h exc-until-e"><small id="exc-until-h" data-exc-iso>{`A day from ${day(1)}${RULES ? ` to ${day(RULES.exceptionDays)}` : ''}`}</small><p class="ferr" id="exc-until-e" hidden={!(v.of('until') && until.trim())}>{until.trim() ? v.of('until') : ''}</p></label>{/if}
  <label class="fld"><span>{mode === 'withdraw' ? 'Why you withdraw it' : 'Why the vulnerability is accepted'}</span><textarea data-field="reason" data-excreason="1" bind:value={reason} oninput={reset} rows="2" maxlength={RULES?.reasonMax} aria-describedby="exc-reason-e" aria-invalid={v.invalid('reason', !!reason.trim())}></textarea><p class="ferr" id="exc-reason-e" hidden={!(v.of('reason') && reason.trim())}>{reason.trim() ? v.of('reason') : ''}</p></label>
</div>{/snippet}
<!-- R4-01 (RC03): the result is ChangeFlow's, from the write's read-back of the advisory's own list: said done only once
     Exceptions in force reads it, else not confirmed -->
<ChangeFlow {flow} {owner} kind="service" name={target} holds={gateSaid} home={target ? '#/services/' + encodeURIComponent(target) : '#/'} {sentences} {edit} blocked={v.why} done={mode === 'withdraw' ? `The exception for ${id} on ${scope} is withdrawn: Exceptions in force no longer lists it.` : `${id} is accepted on ${scope} until ${until}: Exceptions in force lists it, and the gate lets it through.`} />
<Cli s={cli} mcp="pacto_block_plan" />
