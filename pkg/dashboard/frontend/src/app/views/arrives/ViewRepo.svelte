<script lang="ts">
  import { figAttrs } from '../../data/figures.ts';
  import { listOf } from '../../data/facts.registry.ts';
  import Cli from '../../kit/Cli.svelte';
  // viewRepo() (#600, M10c) on the repository answer (508-S9): what a repository publishes and for whom,
  // whether its CI calls Pacto, its publish and CI runs, its README badges and how to connect its CI. Run records are
  // unsigned statistics, so a plan Pacto could not read stays unknown, never checked.
  import NotFound from '../../kit/NotFound.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus from '../../kit/Focus.svelte';
  import Fold from '../../kit/Fold.svelte';
  import Sw from '../../kit/Sw.svelte';
  import Pmk from '../entity/Pmk.svelte';
  import Copyable from '../../kit/Copyable.svelte';
  import PagedList from '../../kit/PagedList.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  import { plural, detailHref, q, asOfText, complianceTone, toneGlyph } from '../../kit/kit.ts';
  import { callerWord, planWord, repoRows, badgeLine, CALLER_NEXT, type RepositoryEntityDetail } from '../../data/flows/reads.ts';
  import { runStripSaid } from '../../data/builder/reads.ts';
  import { CI_STEP, CI_STEP_SAID } from '../../kit/vocab.ts';
  let { path, repo }: { path: string; repo: RepositoryEntityDetail | null } = $props();
  const key = $derived(repo?.entity.key ?? path);
  const name = $derived(key.split('/').slice(-1)[0] || key);
  const r = $derived(repo?.repository);
  const f = $derived(r?.facts);
  const plan = $derived(f?.plan.state ?? 'unknown');
  const pw = $derived(planWord(plan));
  const rows = $derived(r ? repoRows(r) : []);
  const badges = $derived(r?.badges ?? []);
  const base = $derived(typeof location === 'undefined' ? '' : location.origin + '/');
  const provTip = $derived(f?.provenance === 'attested' ? 'Attested: a verified CI certificate names this repository as the source of a published version.' : 'Inferred: only a pacto.inferred.yaml names this repository. Inferred never clears a gate.');
  const spec = $derived(r && f ? {
    center: { label: name, sub: `${callerWord(f.caller)} · ${pw}`, tone: plan === 'blocked' ? 'err' : f.caller === 'none' ? 'warn' : 'accent' },
    lt: 'Owned by', rt: 'Publishes',
    left: (r.owners ?? []).map((o) => ({ label: o.label, sub: 'team', tone: 'none', ent: 'team:' + o.label, href: detailHref('team', o.label), edge: { label: 'owns' } })),
    right: (r.services ?? []).map((s) => ({ label: s.label, sub: s.version ? `contract ${s.version}` : 'service', tone: complianceTone(s.status), ent: 'svc:' + s.label, href: detailHref('svc', s.label), edge: { label: 'publishes' } })),
  } : null);
  const ap = $derived(promptOf({ kind: 'repository', name: key, goal: f?.caller === 'old' ? `Move the Pacto CI step in ${key} to trianalab/pacto@v5` : f?.caller === 'workflow' ? `Find the services whose contract comes from ${key}` : `Add the Pacto CI step to ${key}`,
    ev: f ? [`${key}: ${callerWord(f.caller)}`] : [], codes: [], cmd: 'pacto ci init', mcp: 'pacto_fleet_search, pacto_check', scope: 'read-only',
    steps: f?.caller === 'workflow' ? ['Search the fleet for services whose contract names this repository.', 'List them with their owners; change nothing.'] : [`Open a pull request that does this: ${CI_STEP}.`, 'Verify with pacto_check that the contract validates before the first run.', 'Merging is for the repository owners.'] }));
</script>

{#if !repo || !r || !f}
  <NotFound kind="Repository" name={path} back={['Data sources', '#/sources']} />
{:else}
  <Crumb parts={[['Data sources', '#/sources'], ['Repositories', '#/sources/repositories'], [name]]} />
  <PageHeader title={name} asOf={repo.meta?.asOf} owner={r.owners?.[0]?.label} ask={ap} verdict="{callerWord(f.caller)}; its last plan: {pw}.">{#snippet status()}{#if plan === 'none'}<span class="more">no CI run</span>{:else}<Sw status={plan === 'clear' ? 'ok' : plan === 'blocked' ? 'err' : 'unknown'} word={pw} />{/if}{/snippet}{#snippet sub()}<Copyable full="https://{key}" /> <!-- R9-31 (RC40): the mark says its word beside it, never a bare letter --><span class="more" data-repo-prov><Pmk prov={f.provenance === 'attested' ? 'attested' : 'inferred'} tip={provTip} /> {f.provenance === 'attested' ? 'attested by a signed report' : 'inferred from what Pacto read'}</span>{/snippet}</PageHeader>
  {#if f.caller === 'none'}<div class="banner"><Sw status="warn" word="adoption gap" /> No CI publish from this repository was verified{f.gap ? ', and a declared service names it as its source' : ''}. To connect it, {CI_STEP}: the steps are under CI connection below.</div>
  {:else if f.caller === 'old'}<div class="banner"><Sw status="warn" word="CI on an old version" /> Its newest verified publish was signed by the retired pacto-actions. {CALLER_NEXT}: the steps are under CI connection below.</div>{/if}
  <Fig question="What does {name} publish, and for whom?" answer="{plural(r.servicesTotal, 'service')} owned by {plural((r.owners ?? []).length, 'team')}; {callerWord(f.caller).toLowerCase()}, last plan {pw}{f.plan.ref ? ' on ' + f.plan.ref : ''}{f.plan.at ? ', ' + asOfText(f.plan.at) : ''}."><Focus spec={spec!} /></Fig>
  <div class="folds">
    <Fold id="r-runs" title="Publish and CI runs" summary={plural(listOf(rows).total, 'run')} open>
      <!-- R5-23 (RC40, dashboard: no tables by default): the runs are drawn first, one mark per run oldest to newest, each
           naming itself; the rows are behind Show as a list -->
      {#if rows.length}<ol class="run-strip" aria-label="Runs, oldest first" data-run-strip>{#each rows.slice(0, 60).reverse() as x, i (i)}<li><a href={x.href} class="g g-{x.tone}" title="{x.kind} {x.svc} {x.rev}: {x.word}{x.at ? ', ' + asOfText(x.at) : ''}" aria-label="{x.kind} {x.svc} {x.rev}: {x.word}">{toneGlyph(x.tone)}</a></li>{/each}</ol><p class="more" data-run-said>{runStripSaid(rows)}</p>{#if rows.length > 60}<p class="more" {...figAttrs('repo.runs', 'repository')} data-fig-value={listOf(rows).total}>The newest 60 of {listOf(rows).total} runs; the list holds them all.</p>{/if}
        <details class="md" data-run-list><summary>Show as a list</summary><PagedList items={rows} key="rrn" per={20} label="runs">{#snippet row(x)}<li><span class="k"><a href={x.href}>{x.kind} {x.svc} {x.rev}</a></span><span><Sw status={x.tone} word={x.word} /></span><span>{x.outcome}{#if x.url}{x.outcome ? ' · ' : ''}<a class="more" href={x.url} rel="noopener noreferrer" target="_blank">CI run</a>{/if}</span><span class="more">{x.at ? asOfText(x.at) : ''}</span></li>{/snippet}</PagedList></details>
        {#if (r.runs ?? []).length}<p class="more">CI runs come from unsigned run records: anyone who can write to the stats repository can change them.</p>{/if}
      {:else if plan === 'none'}<p class="more">Pacto read every run record and none names this repository.</p>
      {:else}<p class="more">Pacto read no publish or CI run of this repository, so its last plan is unknown. To record runs, the plan job runs <code>pacto ci --stats-file runs.json --stats-context repository,run-url,ref</code> and a job with push rights runs <code>pacto stats publish runs.json</code>.</p>{/if}
    </Fold>
    <!-- who may show a badge is the installation's dashboard.badges setting: this fold gives the snippet and links there (#600 M15l) -->
    <Fold id="r-badges" title="Badges" summary={badges.length ? plural(listOf(badges).total, 'service') + ' may show a badge' : 'no badge served'} open={q().has('badges')}>
      <p class="more">Which services may show a badge without sign-in is the installation's <code>dashboard.badges</code> setting. <a href="#/settings?q=dashboard.badges" data-badgeset="1">Change who may show badges</a></p>
      {#if badges.length}{#each badges as svc (svc)}<div class="hchips"><span class="bdg"><span class="bl">Pacto plan</span><span class="bv bv-{plan === 'clear' ? 'ok' : plan === 'blocked' ? 'err' : 'unk'}">{pw}</span></span><span class="more">{svc}</span></div><Copyable full={badgeLine(base, svc, key, badges.length === 1)} shown="{svc}: README Markdown" />{/each}<p class="more">Badges read the same answers as this page; unknown is never green.</p>
      {:else}<p class="more">The installation serves no badges for its services.</p>{/if}
    </Fold>
    <Fold id="r-ci" title="CI connection" summary={callerWord(f.caller)} open={f.caller !== 'workflow'}>
      <p class="more">{callerWord(f.caller)}{f.callerReason ? `: ${f.callerReason}` : ''}.</p>
      <p class="more">{f.caller === 'old' ? `${CALLER_NEXT}: ${CI_STEP_SAID}.` : `To connect it, ${CI_STEP_SAID}.`}</p>
      <Cli s="pacto ci init" />
      <p class="more">Pacto trusts what CI publishes through the CI publisher identity you connect in Data sources. <a href="#/sources/connect?kind=ci&step=2">Connect CI publisher trust</a></p>
    </Fold>
  </div>
{/if}
