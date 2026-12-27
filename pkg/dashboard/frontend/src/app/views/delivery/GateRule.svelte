<script lang="ts">
  import { teamSaid } from '../../data/shell/identity.ts';
  import { isTeamKey, sameTeam, teamOwnerKey } from '../../../lib/team.ts';
  // One check's rule (#600 M16 phase 9), the fields of its kind: who approves (picked from the real teams, plus a role or a
  // person typed), a readiness minimum, the days and hours of a window, the waves of a progressive rollout, a policy bundle
  // or the provider of an external verdict. The gate panel owns the rule and puts it in the draft; this only draws it.
  import { readTeams } from '../../data/delivery.ts';
  import { ruleErr } from '../../data/delivery.ts';
  import type { EditRule } from '../../data/api/arrives.ts';
  import { guarded } from '../../kit/keep.ts';
  let { r = $bindable(), id }: { r: EditRule; id: string } = $props();
  let teams = $state<string[] | null>([]);
  void readTeams().then((t) => (teams = t));
  const who = $derived((r.who ?? '').split(/[\s,]+/).filter(Boolean));
  const setWho = (w: string[]) => (r.who = [...new Set(w)].join(', '));
  let typed = $state('');
  const DAYS = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'];
  const bad = $derived(ruleErr(r));
</script>

<!-- R13-13 (RC83): the rule being set holds the one dirty-form guard until Add to draft or Cancel closes it -->
<div class="gr-f" data-grule={r.t} use:guarded={'The gate check you are setting up'}>
  {#if r.t === 'approval'}
    <ul class="pe-chips" aria-label="Who approves">{#each who as w (w)}<li class="pe-chip">{isTeamKey(w) ? teamSaid(w) : w}<button type="button" aria-label="Remove {w}" data-appr-rm={w} onclick={() => setWho(who.filter((x) => x !== w))}>×</button></li>{:else}<li class="more">Nobody yet.</li>{/each}</ul>
    <label class="fld"><span>Add a team</span><select data-appr-pick={id} value="" onchange={(e) => { const v = e.currentTarget.value; if (v) setWho([...who, teamOwnerKey(v)]); e.currentTarget.value = ''; }}><option value="">Pick a team</option>{#each teams ?? [] as t (t)}<option value={t} disabled={who.some((w) => isTeamKey(w) && sameTeam(w, t))}>{t}</option>{/each}</select>{#if !teams}<small>Pacto could not read the teams: type one below.</small>{/if}</label>
    <label class="fld"><span>Or a role or a person</span><input data-appr-typed={id} bind:value={typed} autocomplete="off" spellcheck="false" onkeydown={(e) => { if (e.key === 'Enter' && typed.trim()) { e.preventDefault(); setWho([...who, typed.trim()]); typed = ''; } }}><small>A role such as role:release-manager or a person by email, then Enter. Never the author.</small></label>
    <label class="fld"><span>Approvals needed</span><input type="number" bind:value={r.n}></label>
  {:else if r.t === 'readiness'}<label class="fld"><span>Readiness at least</span><input type="number" data-grmin={id} bind:value={r.min}></label>
  {:else if r.t === 'window'}<p class="more" data-grule-says>Change window: promotions through this step wait on the days and hours you block here, in your time zone, and go on at any other time.</p><fieldset class="chips"><legend>Blocked on</legend>{#each DAYS as x (x)}<label class="chk"><input type="checkbox" checked={r.days?.includes(x)} onchange={(e) => (r.days = e.currentTarget.checked ? [...(r.days ?? []), x] : (r.days ?? []).filter((y) => y !== x))}> {x}</label>{/each}</fieldset><label class="fld"><span>Blocked hours (optional)</span><input bind:value={r.hours} autocomplete="off"><small>Promotions wait during these hours, such as 09:00-17:00</small></label>
  {:else if r.t === 'policy'}<label class="fld"><span>Policy bundle</span><input bind:value={r.bundle} autocomplete="off" spellcheck="false"><small>An oci:// address pinned by its digest</small></label>
  {:else if r.t === 'progressive'}<label class="fld"><span>Waves, in percent</span><input bind:value={r.waves} autocomplete="off"><small>Rising, ending at 100, such as 10,50,100</small></label><label class="fld"><span>Wait between waves (optional)</span><input bind:value={r.wait} autocomplete="off" spellcheck="false"><small>Such as 10m</small></label><label class="fld"><span>Error budget that must remain, percent (optional)</span><input type="number" bind:value={r.budget}></label>
  {:else if r.t === 'external'}<label class="fld"><span>Who signs the verdict</span><input bind:value={r.prov} autocomplete="off" spellcheck="false"><small>A provider of Settings, such as security-scan</small></label>
  {:else}<p class="more">This gate takes no setting: it runs on every promotion through this step.</p>{/if}
  {#if bad}<p class="more" role="status" data-grule-need={id}>{bad}</p>{/if}
</div>
