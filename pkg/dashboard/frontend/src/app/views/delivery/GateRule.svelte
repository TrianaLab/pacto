<script lang="ts">
  import { teamSaid } from '../../data/shell/identity.ts';
  import { isTeamKey, sameTeam, teamOwnerKey, uniqueOwners } from '../../../lib/team.ts';
  // One check's rule (#600 M16 phase 9), the fields of its kind: who approves (picked from the real teams, plus a role or a
  // person typed), a readiness minimum, the days and hours of a window, the waves of a progressive rollout, a policy bundle
  // or the provider of an external verdict. The gate panel owns the rule and puts it in the draft; this draws it and judges
  // it with the one field validator (R15-09): the plan check of the gate block it becomes, as typed, each refusal at its
  // field. result is that one validation result, which the panel's Add to draft waits on.
  import { readTeams, ruleValues, checkBlockName, NEW_RULE } from '../../data/delivery.ts';
  import { planChange, readGateProviders } from '../../data/flows/reads.ts';
  import type { EditRule } from '../../data/api/arrives.ts';
  import { untrack } from 'svelte';
  import { FieldCheck, unchecked } from '../../kit/fieldCheck.svelte.ts';
  import { form, type Validation } from '../../kit/validation.ts';
  let { r = $bindable(), id, name = '', result = $bindable() }: { r: EditRule; id: string; name?: string; result?: Validation } = $props();
  let teams = $state<string[] | null>([]);
  void readTeams().then((t) => (teams = t));
  // the providers Settings lists, said beside the field before anything is typed (the plan check judges by the same list)
  let providers = $state<string[] | null | undefined>(undefined);
  $effect(() => { const rule = r; if (rule.t === 'external') void readGateProviders().then((p) => { providers = p; if (p?.length === 1 && !rule.prov) rule.prov = p[0]; }); });
  // R17-07 (RC05): a field says what the check refuses only once the person changed something here; a rule opens valid (the
  // one provider Settings lists, picked)
  // a rule opened with values of its own (one that exists, or one the address names) is input already: only a new rule as
  // NEW_RULE makes it waits for the person to change something
  let dirty = $state(untrack(() => JSON.stringify(r) !== JSON.stringify(NEW_RULE[r.t])));
  const who = $derived((r.who ?? '').split(/[\s,]+/).filter(Boolean));
  const setWho = (w: string[]) => (r.who = uniqueOwners(w).join(', '));
  let typed = $state('');
  const DAYS = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'];
  // each field is the gate block's key it sets; the waves field sets waves and sizes
  const KEYS = ['approvers', 'count', 'minScore', 'days', 'hours', 'bundle', 'waves', 'wait', 'budget', 'provider'];
  // a refusal at none of the fields drawn here (the gate's type, a budget source) is the form's own ('')
  const keyOf = (path: string) => { const k0 = path.replace(/^values\./, '').split(/[.[]/)[0], k = k0 === 'sizes' ? 'waves' : k0; return KEYS.includes(k) ? k : ''; };
  const fc = new FieldCheck(() => { const values = ruleValues(r); return () => planChange({ kind: 'policy', name: name || checkBlockName(r.t, id), values } as never).then((p) => p.refusals ?? []); }, keyOf);
  $effect(() => { result = fc.result; });
  // a refusal at none of the fields drawn here shows under them all
  const loose = $derived(fc.at(''));
</script>

{#snippet err(k: string)}{#each dirty ? fc.at(k) : [] as x, i (i)}<p class="ferr" role="alert" data-ferr={k} data-code={x.code}>{x.message}</p>{/each}{/snippet}
<!-- R13-13 (RC83): use:form holds the one dirty-form guard until Add to draft or Cancel closes it -->
<div class="gr-f" data-grule={r.t} use:form={fc.result} oninput={() => (dirty = true)} onchange={() => (dirty = true)}>
  {#if r.t === 'approval'}
    <ul class="pe-chips" aria-label="Who approves">{#each who as w (w)}<li class="pe-chip">{isTeamKey(w) ? teamSaid(w) : w}<button type="button" aria-label="Remove {w}" data-appr-rm={w} onclick={() => setWho(who.filter((x) => x !== w))}>×</button></li>{:else}<li class="more">Nobody yet.</li>{/each}</ul>
    <label class="fld"><span>Add a team</span><select data-appr-pick={id} value="" aria-invalid={fc.invalid('approvers')} onchange={(e) => { const v = e.currentTarget.value; if (v) setWho([...who, teamOwnerKey(v)]); e.currentTarget.value = ''; }}><option value="">Pick a team</option>{#each teams ?? [] as t (t)}<option value={t} disabled={who.some((w) => isTeamKey(w) && sameTeam(w, t))}>{t}</option>{/each}</select>{#if !teams}<small>Pacto could not read the teams: type one below.</small>{/if}</label>
    <label class="fld"><span>Or a role or a person</span><input data-appr-typed={id} bind:value={typed} autocomplete="off" spellcheck="false" aria-invalid={fc.invalid('approvers')} onkeydown={(e) => { if (e.key === 'Enter' && typed.trim()) { e.preventDefault(); setWho([...who, typed.trim()]); typed = ''; } }}><small>A role such as role:release-manager or a person by email, then Enter. Never the author.</small></label>{@render err('approvers')}
    <label class="fld"><span>Approvals needed</span><input type="number" bind:value={r.n} aria-invalid={fc.invalid('count')}></label>{@render err('count')}
  {:else if r.t === 'readiness'}<label class="fld"><span>Readiness at least</span><input type="number" data-grmin={id} bind:value={r.min} aria-invalid={fc.invalid('minScore')}></label>{@render err('minScore')}
  {:else if r.t === 'window'}<p class="more" data-grule-says>Change window: promotions through this step go on only on the days and in the hours you open here, in your time zone, and wait at any other time. Open it on some days or some hours, or nothing waits at it.</p><fieldset class="chips"><legend>Open on</legend>{#each DAYS as x (x)}<label class="chk"><input type="checkbox" checked={r.days?.includes(x)} aria-invalid={fc.invalid('days')} onchange={(e) => (r.days = e.currentTarget.checked ? [...(r.days ?? []), x] : (r.days ?? []).filter((y) => y !== x))}> {x}</label>{/each}</fieldset>{@render err('days')}<label class="fld"><span>Open hours (optional)</span><input bind:value={r.hours} autocomplete="off" aria-invalid={fc.invalid('hours')}><small>Promotions go on only during these hours, such as 09:00-17:00</small></label>{@render err('hours')}
  {:else if r.t === 'policy'}<label class="fld"><span>Policy bundle</span><input bind:value={r.bundle} autocomplete="off" spellcheck="false" aria-invalid={fc.invalid('bundle')}><small>An oci:// address pinned by its digest</small></label>{@render err('bundle')}
  {:else if r.t === 'progressive'}<label class="fld"><span>Waves, in percent</span><input bind:value={r.waves} autocomplete="off" aria-invalid={fc.invalid('waves')}><small>Rising, ending at 100, such as 10,50,100</small></label>{@render err('waves')}<label class="fld"><span>Wait between waves (optional)</span><input bind:value={r.wait} autocomplete="off" spellcheck="false" aria-invalid={fc.invalid('wait')}><small>Such as 10m</small></label>{@render err('wait')}<label class="fld"><span>Error budget that must remain, percent (optional)</span><input type="number" bind:value={r.budget} aria-invalid={fc.invalid('budget')}></label>{@render err('budget')}
  {:else if r.t === 'external'}<label class="fld"><span>Who signs the verdict</span>{#if providers?.length}<select bind:value={r.prov} data-grule-provider aria-invalid={fc.invalid('provider', dirty)}>{#if !r.prov}<option value="">Pick a provider</option>{/if}{#each providers as pv (pv)}<option value={pv}>{pv}</option>{/each}</select>{:else}<input bind:value={r.prov} autocomplete="off" spellcheck="false" aria-invalid={fc.invalid('provider', dirty)}>{/if}<small data-grule-providers>{providers === undefined ? 'A provider Settings lists, under delivery.gates.providers' : providers === null ? 'A provider Settings lists: Pacto could not read Settings, so none can be checked yet' : providers.length ? `One of the providers Settings lists: ${providers.join(', ')}` : 'Settings lists no provider yet: a person on team platform adds one in Settings first'}</small></label>{@render err('provider')}
  {:else}<p class="more">This gate takes no setting: it runs on every promotion through this step.</p>{/if}
  {#each dirty ? loose : [] as x, i (i)}<p class="ferr" role="alert" data-ferr="" data-code={x.code}>{x.message}</p>{/each}
  {#if fc.failed}<p class="ferr" role="alert" data-ferr="">{unchecked(fc.failed)}</p>{/if}
</div>
