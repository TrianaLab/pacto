<script lang="ts">
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import { W } from '../../kit/words.ts';
  import { gateName } from '../../kit/vocab.ts';
  // viewService: summary, origin and offering, the status strip and what needs attention, the neighbourhood
  // with every dependency's range, then where it runs, completeness, evidence and limits, folded. One truth: the strip,
  // the figure's answer and the problem rows read the same statusOf answer. Its claims, what Pacto did for it, its
  // security and its Audit log keep the frame; what the API does not answer yet (recent runs, the observed
  // runtime, vulnerability matching, cost) says unknown or when it arrives.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Strip4 from '../../kit/Strip4.svelte';
  import ProbRows from '../../kit/ProbRows.svelte';
  import ApAll from '../../kit/ApAll.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus, { type FocusNode } from '../../kit/Focus.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table from '../../kit/Table.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Term from '../../kit/Term.svelte';
  import LadLine from '../delivery/LadLine.svelte';
  import SvcLadder from './SvcLadder.svelte';
  import Fold from '../../kit/Fold.svelte';
  import Sw from '../../kit/Sw.svelte';
  import Fsegs from './Fsegs.svelte';
  import PagedList from '../../kit/PagedList.svelte';
  import Ring from './Ring.svelte';
  import Copyable from '../../kit/Copyable.svelte';
  import Pmk from './Pmk.svelte';
  import CostSection from './CostSection.svelte';
  import OpsGroup from './OpsGroup.svelte';
  import SvcChangeLog from './SvcChangeLog.svelte';
  import Infra from './Infra.svelte';
  import Wins from './Wins.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import SecSection from './SecSection.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import { svcDelItems } from '../../kit/del.ts';
  import OwnerEdit from './OwnerEdit.svelte';
  import ContactLinks from '../../kit/ContactLinks.svelte';
  import { G, STL, ORDER, plural, detailHref, q, withQ, asOfText, complianceTone as TT, complianceWord, contactLink } from '../../kit/kit.ts';
  import { useOfferingHref } from '../../data/api/offerings.ts';
  import { fixAllSpec, promptOf } from '../../kit/prompts.ts';
  import { type ServiceModel, envCounts } from '../../data/api/entity.ts';
  import { neighbourhood } from '../../iso/scenes.ts';
  let { m }: { m: ServiceModel } = $props();

  const p = $derived(q());
  const tf = $derived(p.get('tgf') || ''), tc = $derived(p.get('tgc') || '');
  const Ts = $derived(m.targets.filter((t) => (!tf || t.comp === tf) && (!tc || t.cluster === tc)).sort((a, b) => (ORDER as readonly string[]).indexOf(TT(a.comp)) - (ORDER as readonly string[]).indexOf(TT(b.comp))));
  const clusters = $derived([...new Set(m.targets.map((t) => t.cluster))]);
  // where a target runs, in its words: its Stage when a Stage delivers its environment, else the environment it
  // reports, else (no source reports one) its namespace
  const placeOf = (t: ServiceModel['targets'][number]) => (t.env ? `${m.stages?.includes(t.env) ? 'Stage' : 'Environment'} ${t.env}` : `Namespace ${t.ns}`);
  // each place opens its Stage; with no Stage of it there, its (first) target
  type T = ServiceModel['targets'][number];
  const tHref = (t: T) => `#/targets/${t.key.split('/').map(encodeURIComponent).join('/')}`;
  const stageHref = (t: T) => (t.env && m.stages?.includes(t.env) ? `#/stages/${encodeURIComponent(m.name)}/${encodeURIComponent(t.env)}` : '');
  const byStage = $derived.by(() => { const g = new Map<string, { place: string; cluster: string; href: string; n: number; c: Record<string, number> }>(); for (const t of m.targets) { const place = placeOf(t), k = `${place} · ${t.cluster}`; const x = g.get(k) || { place, cluster: t.cluster, href: stageHref(t) || tHref(t), n: 0, c: {} }; x.n++; x.c[t.comp] = (x.c[t.comp] || 0) + 1; g.set(k, x); } return [...g]; });
  // the environments its targets report, each opening its Stage or its target, each with its worst target's state (the
  // Map keeps the last one set: best first, worst last)
  const rank = (t: T) => (ORDER as readonly string[]).indexOf(TT(t.comp));
  const observedEnvs = $derived([...new Map(m.targets.filter((t) => t.env).sort((a, b) => rank(b) - rank(a)).map((t) => [t.env, t] as const)).values()]);
  // the service's cost row in each currency its OpenCost sources report; Unknown when no source reads it or no row names it
  const costRows = $derived.by(() => {
    const why = 'pods labelled pacto.trianalab.io/service=' + m.name, c = m.cost;
    const row = (c?.items ?? []).find((r) => !r.unknown && (r.key === m.key || r.key.replace(/^service:/, '').split('/').pop() === m.name));
    const am = row?.amounts ?? [];
    if (!am.length) return [[`Workloads of ${m.name}`, null, why]] as [string, number | null, string, string?, string?][];
    const srcOf = (cur: string) => (c?.sources ?? []).filter((x) => x.currencies?.includes(cur)).map((x) => x.id.replace(/^opencost:/, '')).join(' and ');
    return am.map((a) => [`Workloads of ${m.name}${am.length > 1 ? ' in ' + a.currency : ''}`, a.amount, why, a.currency, srcOf(a.currency)]) as [string, number | null, string, string?, string?][];
  });
  const nComp = (c: string) => m.targets.filter((t) => t.comp === c).length;
  const declared = $derived(m.completeness.filter(([, s]) => s === 'declared').length);
  // one drill per cause: every gap opens the same story, so only the first gap's glyph carries it (two 24 px marks in a row overlap)
  const firstGap = $derived(m.completeness.find(([, s]) => s !== 'declared')?.[0]);
  const depNode = (d: ServiceModel['deps'][number]): FocusNode => d.unresolved
    ? { label: d.name, sub: 'unresolved', tone: 'err', edge: { label: 'unresolved', style: 'dash', tone: 'err' } }
    : d.ext ? { label: d.name, sub: 'external system', tone: 'reference', ent: 'ext:' + d.name, href: detailHref('ext', d.name), edge: { label: d.required ? 'calls out' : 'optional', style: d.required ? 'solid' : 'dash' } }
    : { label: d.name, sub: d.owner != null ? `${d.owner || 'no owner'} · ${d.version || 'no version'}` : STL[d.status ? TT(d.status) : 'unknown'] ?? 'Unknown', tone: d.status ? TT(d.status) : 'unknown', ent: 'svc:' + d.name, href: detailHref('svc', d.name), edge: { label: `${d.required ? '' : 'optional · '}${d.compatibility ? 'accepts ' + d.compatibility : 'declared'}`, style: d.required ? (d.recon === 'declared' ? 'dash' : d.recon === 'observed' ? 'dot' : 'solid') : 'dash', tone: d.rangeStatus === 'out-of-range' || d.recon === 'observed' ? 'warn' : 'none', pk: d.rangeStatus === 'out-of-range' ? `range:${m.name}:${d.name}` : d.recon === 'observed' ? `undecl:${m.name}:${d.name}` : undefined } };
  const spec = $derived({
    center: { label: m.name, sub: `contract v${m.version || '?'} · ${STL[m.state] ?? 'Unknown'}`, tone: m.state, ent: 'svc:' + m.name },
    lt: `Calls ${m.name}`, rt: `${m.name} calls`,
    left: m.consumers.map((c): FocusNode => ({ label: c.name, sub: STL[c.state] ?? 'Unknown', tone: c.state, ent: 'svc:' + c.name, href: detailHref('svc', c.name), edge: { label: 'calls' } })),
    right: m.deps.map(depNode),
  });
  // Use an offering: the one picker, carrying this service (#600 M15l D5)
  const useHref = $derived(useOfferingHref(m.name));
  const dels = $derived(svcDelItems(m.name, m.version, m.consumers.length, m.claims.map((c) => ({ offering: c.offering, dep: c.provider }))));
  const answer = $derived(`${plural(m.consumers.length, 'caller')}${m.hiddenConsumers ? ` (${m.hiddenConsumers} more hidden by your permissions)` : ''}, ${plural(m.deps.length, 'dependency', 'dependencies')}. ${m.status?.wd ? `${m.status.headline}. Select ✕ or ▲ for the cause.` : 'Every dimension checks out.'}`);
</script>

<Crumb parts={[[m.name]]} />
<PageHeader title={m.name} bdi asOf={m.meta.asOf} code={m.code}>{#snippet sub()}owner {#if m.team}<a href={detailHref('team', m.team)} data-ent="team:{m.team}">{m.team}</a>{:else}none{/if}{#if m.contacts.length} <ContactLinks links={m.contacts.map(contactLink)} />{/if} · domain {#if m.domain}<a href={detailHref('dom', m.domain)}>{m.domain}</a>{:else}unknown{/if}{/snippet}{#snippet actions()}<a class="btn" href={useHref}>{W.requestOffering}</a>{#if m.version}<a class="btn primary" href="#/services/{encodeURIComponent(m.name)}/contract">Open contract v{m.version}</a>{/if}<a class="btn" href="#/services/{encodeURIComponent(m.name)}/changes">Check impact of the next version</a><OwnerEdit name={m.name} team={m.team} contacts={m.contacts} truncated={m.contactsTruncated} /><DelMenu items={dels} />{/snippet}</PageHeader>
<PendingDrafts kind="service" name={m.name} />
{#each m.ladders ?? [] as lad (lad.id)}<LadLine {lad} />{/each}
<SvcLadder {m} />
<Infra claims={m.claims} />
<Strip4 name={m.name} status={m.status} />
{#if m.summary}<p class="lede">{m.summary}</p>{/if}
<Wins W={m.wins} id="svc" max={3} of={m.name} /><section class="sec needs" data-tour="service-needs" aria-labelledby="s-needs"><h2 id="s-needs">Needs attention <span class="more">{m.problemsTotal}</span></h2>{#if m.problems.length}<div class="ap-allrow"><ApAll spec={promptOf(fixAllSpec('service ' + m.name, m.problems))} /></div>{/if}<ProbRows list={m.problems} opts={{ link: false, label: 'Problems of ' + m.name, empty: 'Nothing needs attention: every dimension checks out.' }} /></section>
<div class="hchips">{#if m.origin}<a class="chipl" href="#/golden-paths/{encodeURIComponent(m.origin.path)}">created from {m.origin.path} {m.origin.revision}</a>{#if m.origin.digest}<Copyable full={m.origin.digest} shown={m.origin.digest.slice(0, 15) + '…'} />{/if}{/if}{#if m.offering}<a class="chipl" href={detailHref('off', m.offering)}>provides offering {m.offering}</a>{/if}{#if m.obsUrl}<a class="chipl" href={m.obsUrl} rel="noopener" title="Runtime details live in your observability tool; Pacto checks conformance to the contract">Runtime details in {new URL(m.obsUrl).host}</a>{/if}</div>
{#if m.origin?.behind}<div class="callout info gp-behind"><p>Behind its golden path {m.origin.path} ({m.origin.revision} → {m.origin.behind.newest}). Upgrading is your choice: nothing fails while it waits.</p><Cli s={m.origin.behind.upgrade} /></div>{/if}
<Fig tour="service-around" question="What is around {m.name}, and does every version fit?" {answer} iso={{ label: `Neighbourhood of ${m.name}`, build: () => neighbourhood(m) }}><Focus {spec} /></Fig>
<div class="folds">
  <Fold id="s-where" title="Where it runs" summary="{plural(m.targets.length, 'target')} · {nComp('NonCompliant')} not compliant · {nComp('Unknown')} unknown" open>
    {#if m.stages?.length}<p>{#each m.stages as e, i (e)}{i ? ' · ' : ''}<a href="#/stages/{encodeURIComponent(m.name)}/{encodeURIComponent(e)}">{i ? e : `${e} Stage history: what ran when`}</a>{/each}</p>{/if}
    {#if m.budgets && m.budgets.read !== 'not-read'}<p class="rowlab">{gateName('waves')} <span class="more">the error budget, observed by the promoter{m.budgets.read !== 'read' ? `; ${m.budgets.read}: ${m.budgets.reason || 'some Stages could not be read'}, so a missing Stage is unknown` : ''}</span></p>{#if m.budgets.items?.length}<ul class="rows svc-budget">{#each m.budgets.items as b (b.stage)}<li><a class="t1" href="#/stages/{encodeURIComponent(m.name)}/{encodeURIComponent(b.environment)}">{b.environment}</a><span class="r" title={b.query ? `${b.source || b.sourceType || 'a source'}: ${b.query}` : undefined}><span class="stw">{#if b.completeness === 'complete' && b.remaining != null}<span class="g g-{b.remaining < 0 ? 'err' : b.remaining < 20 ? 'warn' : 'ok'}" aria-hidden="true">{b.remaining < 0 ? '✕' : b.remaining < 20 ? '▲' : '✓'}</span>{b.remaining < 0 ? `overspent by ${-b.remaining}%` : `${b.remaining}% left`}{:else}<span class="g g-unknown" aria-hidden="true">?</span>Unknown{/if}</span></span><span class="s">{b.completeness === 'complete' ? `${b.source || b.sourceType || 'a source'}${b.asOf ? `, as of ${asOfText(b.asOf)}` : ''}` : b.why || 'no source answered'}</span></li>{/each}</ul>{:else if m.budgets.read === 'read'}<p class="more">No Stage of {m.name} reads an error budget.</p>{/if}{/if}
    <p class="rowlab">By Stage and cluster</p><div class="agg">{#each byStage.slice(0, 12) as [k, g] (k)}<a class="aggb" href={g.href}>{g.place} on cluster {g.cluster} <b>{g.n}</b> {#each ['NonCompliant', 'Warning', 'Unknown'].filter((c) => g.c[c]) as c (c)}<span class="g g-{TT(c)}">{G[TT(c)]}</span>{g.c[c]} {/each}</a>{/each}</div>
    <p class="rowlab">By state</p><Fsegs key="tgf" opts={[['NonCompliant', '✕ not compliant', nComp('NonCompliant')], ['Warning', '▲ warnings', nComp('Warning')], ['Unknown', '? unknown', nComp('Unknown')]]} />
    <p class="rowlab">By cluster</p><Fsegs key="tgc" opts={clusters.map((c): [string, string, number] => [c, c, m.targets.filter((t) => t.cluster === c).length])} />
    <PagedList items={Ts} key="tgp" per={12} label="targets">{#snippet row(t)}<li><span class="k"><a href="#/targets/{t.key.split('/').map(encodeURIComponent).join('/')}" title={t.key}>{t.name}</a></span><span>{#if stageHref(t)}<a href={stageHref(t)}>{placeOf(t)}</a>{:else}{placeOf(t)}{/if} on {t.cluster}</span><span><Sw status={TT(t.comp)} word={complianceWord(t.comp)} /></span><span>{#if t.match === 'exact'}{t.version || 'a version you cannot see'} · exact <Term k="digest" text="digest" /> match{:else if t.match}{t.version || 'a version you cannot see'} · matched by tag, not by digest{:else}no revision linked{/if}</span><span class="sub">{t.findings ? `${plural(t.findings, 'finding')}: ${t.first}` : 'no finding'}</span></li>{/snippet}</PagedList>
  </Fold>
  {#if m.envs || observedEnvs.length}{@const E = m.envs ?? []}<Fold id="s-envs" title="Environments" summary={envCounts(m.envs ? m.envTotal : null, m.targets, E.filter((e) => e.expired).length)}>
    {#if observedEnvs.length}<p class="rowlab">Observed <span class="more">where its targets run</span></p><div class="chips">{#each observedEnvs as t (t.env)}<a class="chipl" href={stageHref(t) || tHref(t)} title="{t.env}: {stageHref(t) ? 'open its Stage' : 'no Stage delivers it; open its target'}"><Sw status={TT(t.comp)} word={t.env} /></a>{/each}</div>{/if}
    {#if m.envs}<p class="rowlab">Declared <span class="more">in the contract</span></p><div class="agg"><span class="aggb">persistent <b>{E.filter((e) => e.lifetime === 'persistent').length}</b></span><span class="aggb">temporary <b>{E.filter((e) => e.lifetime === 'temporary').length}</b></span><span class="aggb"><span class="g g-warn">▲</span> expired <b>{E.filter((e) => e.expired).length}</b></span></div><div class="chips">{#each E.slice(0, 8) as e (e.name)}<a class="chipl" href={withQ(`#/services/${encodeURIComponent(m.name)}/contract`, { env: e.name, envf: '', envp: '' })} title="{e.name} · {e.lifetime}{e.expires ? ' · expires ' + e.expires : ''} · owner {e.owner.team || 'none'}"><Sw status={e.expired ? 'warn' : e.status} word={e.name.length > 26 ? e.name.slice(0, 24) + '…' : e.name} /></a>{/each}{#if m.envTotal > 8}<a class="chipl" href="#/services/{encodeURIComponent(m.name)}/contract?envp=1">{m.envTotal - 8} more environments</a>{/if}</div>{#if !E.length}<p class="more">The current contract declares no environment.</p>{/if}{:else}<p class="more"><Sw status="unknown" word="unknown" /> Pacto could not read the current revision, so the environments it declares are unknown.</p>{/if}
  </Fold>{/if}
  <SvcChangeLog svc={m} kind={p.get('chg') || ''} />
  <SecSection name={m.name} sbom={m.sbom} sec={m.security} />
  <Fold id="s-rt" title="Observed runtime" summary="{m.workload || 'no workload'} declared · {m.observed ? m.observed.tkind || 'workload' : 'nothing'} observed"><dl class="kvg"><dt>workload</dt><dd>{m.workload || 'not declared'} <span class="more">declared</span>{#if m.observed}{' · '}{m.observed.tkind || 'unknown kind'} <span class="more">observed</span>{/if}</dd>{#if m.observed}{#each m.observed.runtime as r (r.key)}<dt>{r.key}{#if r.key === 'image'} <Pmk prov="observed" />{/if}</dt><dd>{#if r.key === 'image'}<Copyable full={r.value} shown={r.value.length > 48 ? r.value.slice(0, 48) + '…' : r.value} />{:else}{r.value}{/if}</dd>{/each}<dt>observed</dt><dd>{asOfText(m.observed.evidenceAt)}{m.observed.source ? ` by ${m.observed.source}` : ''} on <a href="#/targets/{m.observed.key.split('/').map(encodeURIComponent).join('/')}">{m.observed.name}</a></dd>{:else}<dt>observed</dt><dd><Sw status="unknown" word="unknown" /> no target of {m.name} reports what it runs</dd>{/if}</dl></Fold>
  <Fold id="s-comp" title="Contract completeness" summary="{declared} of {plural(m.completeness.length, 'section')} declared">
    <p><a href="#/services/{encodeURIComponent(m.name)}/contract">Open the contract</a></p><div class="ringwrap"><Ring parts={m.completeness} /><ul class="rlist">{#each m.completeness as [k, s] (k)}<li><span class="g g-{s === 'missing' ? 'warn' : s === 'declared' ? 'ok' : 'unknown'}" data-drill={k === firstGap ? `gap:${m.name}` : undefined}>{s === 'missing' ? '▲' : s === 'declared' ? '✓' : '?'}</span>{k} <span class="more">{s}</span></li>{/each}</ul></div>
  </Fold>
  <Fold id="s-runs" title="Recent runs" summary={m.runs ? `${m.runs.length} newest` : 'unknown'}>
    <p><a href={withQ('#/metrics/runs', { svc: m.name })}>Every run of {m.name}</a></p>{#if m.runs}<ul class="rows">{#each m.runs as r (r.id)}<li><span class="t1">{r.kind} {r.rev}</span><span class="more">{asOfText(r.at)}</span><span class="r"><Sw status={r.verdict === 'clear' ? 'ok' : r.verdict === 'blocked' ? 'err' : 'unknown'} word={r.verdict} /></span><span class="s">{r.outcome || 'no outcome'} · {r.consumers == null ? 'consumers unknown' : plural(r.consumers, 'consumer')} · <a href={withQ('#/metrics/runs', { svc: m.name, run: r.id })}>record</a></span></li>{:else}<li class="more">No CI gate record of {m.name} in the last 30 days.</li>{/each}</ul>{:else}<p class="more"><Sw status="unknown" word="unknown" /> Pacto read no run records, so the recent runs of {m.name} are unknown.</p>{/if}
  </Fold>
  <Fold id="s-ev" title="Evidence" summary="{plural(m.sources.length, 'source')} · {plural(m.capabilities.length, 'capability', 'capabilities')}">
    <h3 class="h4">Sources <span class="more">{m.sources.length}</span></h3><div class="chips">{#each m.sources as s (s.key)}<a class="chipl" href={detailHref('src', s.key)} data-ent="src:{s.key}"><span class="g g-{s.status === 'available' ? 'ok' : s.status === 'partial' ? 'warn' : 'unknown'}">{s.status === 'available' ? '✓' : s.status === 'partial' ? '▲' : '?'}</span>{s.label}</a>{/each}</div><h3 class="h4">Capabilities <span class="more">{m.capabilities.length}</span></h3><div class="chips">{#each m.capabilities as c (c)}<span class="chipl">{c}</span>{/each}</div>
  </Fold>
  <Fold id="s-lim" title="What Pacto cannot see" summary={plural(m.limitations.length, 'limitation')}>
    <ul class="rows">{#each m.limitations as l, i (i)}<li><span class="t1 mono">{l.code}</span><span class="more">{l.source}</span><span class="s">{l.message}</span></li>{:else}<li class="more">No source names a limitation for {m.name}: what Pacto reads of it, it reads in full.</li>{/each}</ul>
  </Fold>
</div>
<AuditSection {...m.aud} ref="service/{m.name}" />
<Tv n={m.targets.length + m.consumers.length}><Table cols={[{ l: 'Target', w: '40%', v: (t) => t.name }, { l: 'Cluster', w: '20%', v: (t) => t.cluster }, { l: 'Namespace', w: '20%', v: (t) => t.ns }, { l: 'Compliance', w: '20%', v: (t) => t.comp }]} rows={m.targets} label="Targets" page={+(p.get('page') || 1)} /><Table cols={[{ l: 'Consumer', w: '50%', v: (c) => c.name }, { l: 'State', w: '50%', v: (c) => STL[c.state] ?? 'Unknown' }]} rows={m.consumers} label="Consumers" pageKey="cpage" page={+(p.get('cpage') || 1)} /></Tv>
<Cli s="pacto fleet get service:{m.name}" mcp="pacto_fleet_get" />
<CostSection scope={m.name} asOf={m.cost?.meta?.asOf || m.meta.asOf} rows={costRows} unknownWhy={(m.cost?.sources ?? []).length ? '' : 'Every figure stays Unknown until Pacto reads an OpenCost source; Pacto never estimates one.'} />
<OpsGroup svc={m.name} consumers={m.consumers.length} claims={[...new Set(m.claims.map((c) => c.offering))]} ns={m.targets[0]?.ns ?? ''} />
