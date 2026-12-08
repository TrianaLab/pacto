<script lang="ts">
  // The mockup's viewRepo() (#600, M10c) on the repository answer (508-S9): what a repository publishes and for whom,
  // whether its CI calls Pacto, its publish and CI runs, its README badges and how to connect its CI. Run records are
  // unsigned statistics, so a plan Pacto could not read stays unknown, never checked.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus from '../../kit/Focus.svelte';
  import Sec from '../entity/Sec.svelte';
  import Sw from '../entity/Sw.svelte';
  import Pmk from '../entity/Pmk.svelte';
  import Copyable from '../entity/Copyable.svelte';
  import PagedList from '../entity/PagedList.svelte';
  import AsOf from '../entity/AsOf.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  import { plural, detailHref, withQ, pathOf, q, asOfText } from '../../kit/kit.ts';
  import { stateOf } from '../../data/api/entity.ts';
  import { callerWord, planWord, repoRows, badgeLine, CALLER_NEXT } from '../../data/api/arrives.ts';
  import type { RepositoryEntityDetail } from '../../../lib/api.ts';
  let { path, repo }: { path: string; repo: RepositoryEntityDetail | null } = $props();
  const key = $derived(repo?.entity.key ?? path);
  const name = $derived(key.split('/').slice(-1)[0] || key);
  const r = $derived(repo?.repository);
  const f = $derived(r?.facts);
  const plan = $derived(f?.plan.state ?? 'unknown');
  const pw = $derived(planWord(plan));
  const rows = $derived(r ? repoRows(r) : []);
  const badges = $derived(r?.badges ?? []);
  // the badges fold follows the address (?badges=on|off); unset, it is on when the installation serves its badges
  const on = $derived(q().get('badges') ? q().get('badges') === 'on' : badges.length > 0);
  const base = $derived(typeof location === 'undefined' ? '' : location.origin + '/');
  const provTip = $derived(f?.provenance === 'attested' ? 'Attested: a verified CI certificate names this repository as the source of a published version.' : 'Inferred: only a pacto.inferred.yaml names this repository. Inferred never clears a gate.');
  const spec = $derived(r && f ? {
    center: { label: name, sub: `${callerWord(f.caller)} · ${pw}`, tone: plan === 'blocked' ? 'err' : f.caller === 'none' ? 'warn' : 'accent' },
    lt: 'Owned by', rt: 'Publishes',
    left: (r.owners ?? []).map((o) => ({ label: o.label, sub: 'team', tone: 'none', ent: 'team:' + o.label, href: detailHref('team', o.label), edge: { label: 'owns' } })),
    right: (r.services ?? []).map((s) => ({ label: s.label, sub: s.version ? `contract ${s.version}` : 'service', tone: stateOf(s.status), ent: 'svc:' + s.label, href: detailHref('svc', s.label), edge: { label: 'publishes' } })),
  } : null);
  const ap = $derived(promptOf({ kind: 'repository', name: key, goal: f?.caller === 'old' ? `Move the Pacto CI step in ${key} to trianalab/pacto@v5` : f?.caller === 'workflow' ? `Find the services whose contract comes from ${key}` : `Add the Pacto CI step to ${key}`,
    ev: f ? [`${key}: ${callerWord(f.caller)}`] : [], codes: [], cmd: 'pacto ci init', mcp: 'pacto_fleet_search, pacto_check', scope: 'read-only',
    steps: f?.caller === 'workflow' ? ['Search the fleet for services whose contract names this repository.', 'List them with their owners; change nothing.'] : ['Open a pull request that runs pacto ci init in the repository to write the CI step.', 'Verify with pacto_check that the contract validates before the first run.', 'Merging is for the repository owners.'] }));
</script>

{#if !repo || !r || !f}
  <Crumb parts={[['Repositories', '#/?fold=repos'], [name]]} />
  <div class="ph"><h1>Repository not found</h1></div><div class="empty"><b>No repository {path}</b>Pacto has seen no contract published from it.</div>
{:else}
  <Crumb parts={[['Repositories', '#/?fold=repos'], [name]]} />
  <div class="ph"><h1>{name}</h1>{#if plan === 'none'}<span class="more">no CI run</span>{:else}<Sw status={plan === 'clear' ? 'ok' : plan === 'blocked' ? 'err' : 'unknown'} word={pw} />{/if}<span class="asof"><Copyable full="https://{key}" /> <Pmk prov={f.provenance === 'attested' ? 'attested' : 'inferred'} tip={provTip} worded={false} /><AsOf asOf={repo.meta?.asOf} /></span><span class="ph-actions"><AgentPrompt spec={ap} /></span></div>
  {#if f.caller === 'none'}<div class="banner"><Sw status="warn" word="adoption gap" /> No CI publish from this repository was verified{f.gap ? ', and a declared service names it as its source' : ''}. Run <code>pacto ci init</code> in it to add the CI step: the steps are under CI connection below.</div>
  {:else if f.caller === 'old'}<div class="banner"><Sw status="warn" word="CI on an old version" /> Its newest verified publish was signed by the retired pacto-actions. {CALLER_NEXT}: the steps are under CI connection below.</div>{/if}
  <Fig question="What does {name} publish, and for whom?" answer="{plural(r.servicesTotal, 'service')} owned by {plural((r.owners ?? []).length, 'team')}; {callerWord(f.caller).toLowerCase()}, last plan {pw}{f.plan.ref ? ' on ' + f.plan.ref : ''}{f.plan.at ? ', ' + asOfText(f.plan.at) : ''}."><Focus spec={spec!} /></Fig>
  <div class="folds">
    <Sec id="r-runs" title="Publish and CI runs" summary={plural(rows.length, 'run')} open>
      {#if rows.length}<PagedList items={rows} key="rrn" per={20} label="runs">{#snippet row(x)}<li><span class="k"><a href={x.href}>{x.kind} {x.svc} {x.rev}</a></span><span><Sw status={x.tone} word={x.word} /></span><span>{x.outcome}{#if x.url}{x.outcome ? ' · ' : ''}<a class="more" href={x.url} rel="noopener noreferrer" target="_blank">CI run</a>{/if}</span><span class="more">{x.at ? asOfText(x.at) : ''}</span></li>{/snippet}</PagedList>
        {#if (r.runs ?? []).length}<p class="more">CI runs come from unsigned run records: anyone who can write to the stats repository can change them.</p>{/if}
      {:else if plan === 'none'}<p class="more">Pacto read every run record and none names this repository.</p>
      {:else}<p class="more">Pacto read no publish or CI run of this repository, so its last plan is unknown. To record runs, the plan job runs <code>pacto ci --stats-file runs.json --stats-context repository,run-url,ref</code> and a job with push rights runs <code>pacto stats publish runs.json</code>.</p>{/if}
    </Sec>
    <Sec id="r-badges" title="Badges" summary={on ? 'shown in the README' : 'off'} open={q().has('badges')}>
      <p><a class="btn {on ? '' : 'primary'}" href={withQ(pathOf(), { badges: on ? 'off' : 'on' })}>{on ? 'Turn badges off' : 'Turn badges on'}</a> <span class="more">Shows the README badges here; which services may show them is the installation's <code>dashboard.badges</code> setting.</span></p>
      {#if on}
        {#if badges.length}{#each badges as svc (svc)}<div class="hchips"><span class="bdg"><span class="bl">Pacto plan</span><span class="bv bv-{plan === 'clear' ? 'ok' : plan === 'blocked' ? 'err' : 'unk'}">{pw}</span></span><span class="more">{svc}</span></div><Copyable full={badgeLine(base, svc, key, badges.length === 1)} shown="{svc}: README Markdown" />{/each}<p class="more">Badges read the same answers as this page; unknown is never green.</p>
        {:else}<p class="more">The installation serves no badges for its services. A platform admin turns them on by adding the owner to <code>dashboard.badges</code>.</p>{/if}
      {/if}
    </Sec>
    <Sec id="r-ci" title="CI connection" summary={callerWord(f.caller)} open={f.caller !== 'workflow'}>
      <p class="more">{callerWord(f.caller)}{f.callerReason ? `: ${f.callerReason}` : ''}.</p>
      <p class="more">{f.caller === 'old' ? `${CALLER_NEXT}: run this in the repository to rewrite the CI step.` : 'Run this in the repository to write the CI step.'}</p>
      <Copyable full="pacto ci init" />
    </Sec>
  </div>
{/if}
