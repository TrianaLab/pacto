<script lang="ts">
  import FactFig from '../../kit/FactFig.svelte';
  import { fact, factSaid, factMore } from '../../data/facts.registry.ts';
  import { figAttrs } from '../../data/figures.ts';
  // viewOwner (#600 M16 phase 11): the team page is its members, one contact line, its to do rail (the attention
  // model with this team as the scope, the number Home shows for it) beside the 2D drawing of what it runs; who relies on
  // it, its folds and its Audit log sit under More details; every service it owns is on the page.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import FactList from '../../kit/FactList.svelte';
  import Fig from '../../kit/Fig.svelte';
  import ProbRows from '../../kit/ProbRows.svelte';
  import Focus from '../../kit/Focus.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table from '../../kit/Table.svelte';
  import TeamCard from './TeamCard.svelte';
  import SvcCard from './SvcCard.svelte';
  import Fold from '../../kit/Fold.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import Metrics from '../../kit/Metrics.svelte';
  import FleetMap from '../../map/FleetMap.svelte';
  import TodoRail from '../../kit/TodoRail.svelte';
  import { keptFold } from '../../kit/keep.ts';
  import { plural, problemsSaid, detailHref, q, withQ, pathOf, STL, ORDER, decisionHref } from '../../kit/kit.ts';
  import { type OwnerModel } from '../../data/shell/entity.ts';
  import { keyName } from '../../data/shell/home.ts';
  import Empty from '../../kit/Empty.svelte';
  import { att as attStore, attentionOf, readInput, teamLabel, type AttInput } from '../../data/attention.svelte.ts';
  import { ownerKey } from '../../kit/scope.ts';
  import { live } from '../../../lib/live.svelte.ts';
  let { m }: { m: OwnerModel } = $props();
  // the outside system an owner external/<identity> is the vendor of (fleet ExternalVendor, U43)
  const vendorOf = $derived(m.name.startsWith('external/') ? m.name.slice('external/'.length) : '');
  // the team's to-do count: the attention query with this team as the scope, the number Home shows with it selected
  let tin = $state<AttInput | null>(null);
  const tk = $derived(m.key.includes(':') ? m.key : ownerKey(m.name));
  $effect(() => { void live.tick; const k = tk; let gone = false; readInput({ scope: 'teams', teams: k }, teamLabel([m.name])).then((i) => { if (!gone) tin = i; }, () => {}); return () => { gone = true; }; });
  const T = $derived(tin && attentionOf({ ...tin, acted: new Set(attStore.acted) }));
  // R4-08, R11-01 (RC12): the verdict and the drawing's centre count services by their worst open finding, as the map marks
  // them: the served facts services.error and services.warning of this team (pkg/facts), the very numbers Home, the domain
  // page, `pacto fleet facts --team` and pacto_fleet_facts read for it
  const E = $derived(fact('services.error', { team: tk }));
  const W = $derived(fact('services.warning', { team: tk }));
  // RC12: the team's services are the one population services in the team's scope, the very number Home shows for it
  const S = $derived(fact('services', { team: tk }));
  // the Delivery and Repositories folds: the team's Stages, the changes waiting on them and its repositories, served (pkg/facts)
  const OS = $derived(fact('owner.stages', { object: tk }));
  const OW = $derived(fact('todo.decide', { team: tk }));
  const OR = $derived(fact('repositories.inScope', { team: tk }));
  const stageChips = $derived((OS.state === 'known' ? OS.rows : []).slice(0, 24).map((r) => { const [svc, env] = r.split(' '); return { svc, env }; }));
  const sev = $derived(E.state === 'known' && W.state === 'known' ? { err: E.total, warn: W.total } : null);
  // the verdict while a part is read, and when Pacto cannot tell one, in words (never a 0)
  const sevSaid = $derived(sev ? problemsSaid(sev.err, sev.warn) : E.state === 'loading' || W.state === 'loading' ? 'Reading its open problems…' : 'Pacto cannot tell its open problems');
  // the Problems fold never repeats a problem the to do rail shows
  const rest = $derived.by(() => { const shown = new Set((T?.fix ?? []).flatMap((x) => (x.finding ? [x.finding.pk] : []))); return m.problems.filter((x) => !shown.has(x.pk)); });
  // the fold's count is the team's open findings the server answers (findings.open over this team, pkg/facts), the number
  // `pacto fleet facts --team` prints; the list leaves out what the to do rail already shows, and says so
  const P = $derived(fact('findings.open', { team: tk }));
  const foldSum = $derived(`${factSaid(P)} in all, worst first${rest.length < m.problems.length ? '; those on the to do list are not repeated' : ''}`);
  const p = $derived(q());
  const sq = $derived((p.get('tq') || '').toLowerCase()), sf = $derived(p.get('ts') || ''), grp = $derived(p.get('tg') || 'domain');
  // R11-01 (RC12): the list, its Show filter, its search and its pager are one served answer, services in the team's scope
  // narrowed and paged on the server (object <show>|<match>, pkg/facts servicesShown; kit/FactList); the page's own
  // service models only dress its rows
  const listAt = $derived(sq || sf ? { team: tk, object: `${sf}|${sq}` } : { team: tk });
  // the heading counts the very answer the list pages: under a filter, what the filter keeps
  const LS = $derived(fact('services', listAt));
  const byName = $derived(new Map(m.services.map((v) => [v.name, v])));
  const per = 24;
  // one page of the answer's rows, grouped: a row the page's models do not hold is drawn by its name (Domain not declared)
  const groupsOf = (rows: readonly string[]) => {
    const list = rows.map((k) => byName.get(keyName(k)) ?? { name: keyName(k), state: 'unknown', domain: '' } as (typeof m.services)[number]);
    const s = list.slice().sort((a, b) => (grp === 'state' ? ORDER.indexOf(a.state as never) - ORDER.indexOf(b.state as never) : a.domain.localeCompare(b.domain)));
    const g = new Map<string, typeof list>(); for (const v of s) { const k = grp === 'state' ? STL[v.state] ?? 'Unknown' : v.domain || 'Domain not declared'; (g.get(k) || g.set(k, []).get(k)!).push(v); } return [...g];
  };
  const rel = $derived(m.team?.relations);
  const tn = (l: { owner?: string; label?: string; dependencies?: number }) => {
    const ext = l.owner?.startsWith('team:external/');
    const name = l.label || l.owner || '';
    return ext ? { label: name.replace(/^external\//, ''), sub: 'external system', tone: 'reference', href: detailHref('ext', name.replace(/^external\//, '')), edge: { label: plural(l.dependencies ?? 0, 'call') } }
      : { label: name, sub: l.owner ? 'team' : 'owner unknown', tone: l.owner ? 'none' : 'unknown', ent: l.owner ? 'team:' + name : undefined, href: l.owner ? detailHref('team', name) : undefined, edge: { label: plural(l.dependencies ?? 0, 'call') } };
  };
  // one unknown bucket per side (#600 M16 phase 11): every caller or callee with no owner is one 'Owner unknown' node
  type Rl = { owner?: string; label?: string; dependencies?: number };
  // the Owner unknown node's calls: the served team.unknownDependencies on that side (pkg/facts, the edges the relations sum)
  const UC = $derived(fact('team.unknownDependencies', { object: `${tk}|callers` })), UE = $derived(fact('team.unknownDependencies', { object: `${tk}|callees` }));
  const merged = (L: Rl[], U: typeof UC) => [...L.filter((l) => l.owner).map(tn), ...(L.some((l) => !l.owner) ? [{ label: 'Owner unknown', sub: 'no owner declared', tone: 'unknown', edge: { label: factSaid(U) } }] : [])];
  const spec = $derived({ center: { label: m.name, sub: sev ? `${factSaid(S)} · ✕ ${sev.err} ▲ ${sev.warn}` : factSaid(S), tone: sev?.err ? 'err' : 'accent', ent: 'team:' + m.name }, lt: 'Teams that call it', rt: 'It depends on', left: merged(rel?.callers ?? [], UC).slice(0, 6), right: merged(rel?.callees ?? [], UE).slice(0, 6) });
  // the inbox order: a raise of autonomy first, then a placement to confirm, then every other held change
  const RANKT = (t: string) => (/\/autonomy(-ramp)?$/.test(t) ? 0 : /\/promote$/.test(t) ? 1 : 2);
  const pending = $derived((m.team?.pending ?? []).slice().sort((a, b) => RANKT(a.type) - RANKT(b.type)));
  const decHref = (x: (typeof pending)[number]) => decisionHref(x.namespace, x.name);
</script>

<Crumb parts={[[m.name]]} />
<!-- an owner team external/<identity> is the vendor of an outside system, no team here (U43): it names the system and is no
     owner a change goes to -->
<PageHeader title={vendorOf ? m.name : `Team ${m.name}`} asOf={m.meta.asOf} code={m.code} verdict={sevSaid}>{#snippet sub()}<span {...figAttrs('services', m.name)}><FactFig f={S} /></span>{#if sev} · ✕ <span {...figAttrs('services.error', 'team:' + m.name)}><FactFig f={E} bare /></span> ▲ <span {...figAttrs('services.warning', 'team:' + m.name)}><FactFig f={W} bare /></span>{/if}{#each m.domains as d, i (d)}{i ? ', ' : ' · '}<a href={detailHref('dom', d)}>{d}</a>{/each}{/snippet}</PageHeader>
<!-- round 3 W03 (RC02): "Ask for access" lands here naming what was asked for and how to ask -->
{#if p.get('ask')}<p class="callout info" role="status" data-team-ask={p.get('ask')}>To use {p.get('ask')}, ask team {m.name} for access: Pacto has sent nothing yet. Its members and contact line are below.</p>{/if}

{#if vendorOf}<p class="notice" data-owner-vendor>{m.name} is the vendor of an outside system, not a team here: nobody in your organization is on it and no change goes to it. <a href={detailHref('ext', vendorOf)}>Open the outside system {vendorOf}</a></p>{/if}
<div class="ownergrid"><TeamCard team={m.name} owner={tk} ans={m.team} /></div>
<!-- the team's slice (U36): the attention query read with this team as its scope, said as what waits on the team -->
<TodoRail model={T} of={{ name: m.name, on: `team ${m.name}`, scope: { team: tk }, keep: () => true }}>{#snippet drawing()}<Fig cls="fig-fleet" question="What does {m.name} run?" answer="Its services and how they call each other; select one to open it."><FleetMap scope={{ scope: 'teams', teams: tk }} queue={false} /></Fig>{/snippet}</TodoRail>
<!-- R6-40: what the team owns is the page's answer, never hidden under More details -->
<section class="sec"><h2>Every service it owns <span class="more"><FactFig f={LS} /></span></h2>
  <!-- the search and filters show only when the list is longer than one page (flow audit C8: no "Find among 1") -->
  {#if S.state === 'known' && S.total > per}  <div class="bar"><input class="tsearch" type="search" placeholder="Find among {factSaid(S)}" value={p.get('tq') || ''} data-f="tq" aria-label="Find a service of {m.name}" onchange={(e) => (location.hash = withQ(pathOf(), { tq: e.currentTarget.value, wpage: '' }))}>
    <span class="seg" role="group" aria-label="Show">{#each [['', 'All'], ['problems', 'Problems'], ['inferred', 'Inferred']] as [v2, l] (v2)}<a class="segb" href={withQ(pathOf(), { ts: v2, wpage: '' })} aria-current={sf === v2 ? 'true' : undefined}>{l}</a>{/each}</span>
    <span class="seg" role="group" aria-label="Group by">{#each [['domain', 'By domain'], ['state', 'By state']] as [v2, l] (v2)}<a class="segb" href={withQ(pathOf(), { tg: v2, wpage: '' })} aria-current={grp === v2 ? 'true' : undefined}>{l}</a>{/each}</span></div>{/if}
  <FactList k="services" at={listAt} {per} page="wpage" label="services of {m.name}">{#snippet list(rows)}{#each groupsOf(rows) as [k, a] (k)}<div class="sgroup"><h3>{k}</h3><div class="scards">{#each a as v (v.name)}<SvcCard {v} />{/each}</div></div>{/each}{/snippet}{#snippet none()}<Empty title="No service matches" why="the search or the Show filter leaves none of its services." act={{ label: 'Clear the search and the filter', href: withQ(pathOf(), { tq: '', ts: '', wpage: '' }) }} />{/snippet}</FactList></section>
<details class="fold" id="o-more" use:keptFold={{ key: 'o-more', open: p.get('more') === '1' }}><summary><b>More details</b><span class="more">who relies on it, repositories, offerings, Stages and its Audit log</span></summary><div class="fold-b">
<Fig question="Who relies on {m.name}, and whom does it rely on?" answer="Arrows carry the number of dependencies between teams. Select a team to open it."><Focus {spec} /></Fig>
<div class="folds">
  <Fold title="Problems" summary={foldSum} open><ProbRows list={rest} opts={{ label: 'Problems of ' + m.name, max: 7, empty: rest.length < m.problems.length ? 'The to do list shows every other problem.' : 'Every service this team owns is free of problems.' }} /></Fold>
  {#if OR.state === 'known' || OR.state === 'loading'}<Fold title="Repositories" summary={factSaid(OR, 'repositories')}><div class="chips">{#each OR.state === 'known' ? OR.rows : [] as k (k)}<a class="chipl" href="#/repositories/{k}">{k}</a>{/each}</div></Fold>{:else}<Fold title="Repositories" summary="unknown"><p class="more">Pacto could not read the repositories that publish this team's contracts, so they are unknown.</p></Fold>{/if}
  <Fold title="Offerings it uses" summary={(rel?.offerings ?? []).map((o) => o.offering).join(' · ') || 'none'}><div class="chips">{#each rel?.offerings ?? [] as o (o.offering)}<a class="chipl" href={detailHref('off', o.offering ?? '')} data-ent="off:{o.offering}" >{o.offering}</a>{/each}</div></Fold>
  <Fold title="Delivery" summary="{factSaid(OS)} · {factSaid(OW)} waiting"><div class="chips">{#each pending as x, i (i)}<a class="chipl" href={decHref(x)} title="Stage {x.stage} in namespace {x.namespace}"><span class="g g-err">✕</span>{x.name} · {x.stage}</a>{/each}{#each stageChips as x (x.svc + '/' + x.env)}<a class="chipl" href="#/stages/{encodeURIComponent(x.svc)}/{encodeURIComponent(x.env)}">{x.svc} · {x.env}</a>{/each}{#if OS.state === 'known' && factMore(OS, 24)}<a class="chipl" href="#/delivery" {...figAttrs('owner.stages', m.name)}>{factMore(OS, 24)} more Stages</a>{/if}{#if OS.state !== 'known' && OS.state !== 'loading'}<span class="more">Pacto could not read the Stages, so what this team delivers is unknown.</span>{:else if OS.state === 'known' && !pending.length && !OS.total}<span class="more">No Stage you may read delivers a service of this team.</span>{/if}</div></Fold>
</div>
<Tv><Table cols={[{ l: 'Service', w: '40%', v: (v) => v.name }, { l: 'State', w: '30%', v: (v) => STL[v.state] ?? 'Unknown' }, { l: 'Domain', w: '30%', v: (v) => v.domain }]} rows={m.services} label="Services of {m.name}" page={+(p.get('page') || 1)} /></Tv>
<Metrics team={tk} services={m.services.map((x) => x.name)} label={m.name} /><AuditSection {...m.aud} ref="team/{m.name}" />
</div></details>
