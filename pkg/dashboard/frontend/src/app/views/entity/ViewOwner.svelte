<script lang="ts">
  import type { FactRow } from '../../data/fact.svelte.ts';
  import { externalVendor, isTeamKey, teamOwnerKey } from '../../../lib/team.ts';
  import { toneWord } from '../../data/states.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { stageOfRow, decisionOfRow, findingOfRow, svcKeyOfRow } from '../../data/factRows.ts';
  import Calm from '../../kit/Calm.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import { serviceMarks } from '../../data/facts.ts';
  // viewOwner (#600 M16 phase 11): the team page is its members, one contact line, its to do rail (the attention
  // model with this team as the scope, the number Home shows for it) beside the 2D drawing of what it runs; who relies on
  // it, its folds and its Audit log sit under More details; every service it owns is on the page.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import FactList from '../../kit/FactList.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus from '../../kit/Focus.svelte';
  import TeamCard from './TeamCard.svelte';
  import SvcCard from './SvcCard.svelte';
  import Fold from '../../kit/Fold.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import Metrics from '../../kit/Metrics.svelte';
  import FleetMap from '../../map/FleetMap.svelte';
  import TodoRail from '../../kit/TodoRail.svelte';
  import { keptFold } from '../../kit/keep.ts';
  import { plural, problemsSaid, detailHref, q, withQ, pathOf, ORDER, decisionHref } from '../../kit/kit.ts';
  import { type OwnerModel } from '../../data/shell/entity.ts';
  import Empty from '../../kit/Empty.svelte';
  import { W as WORDS } from '../../kit/words.ts';
  import { listState, filtered } from '../../kit/readState.ts';
  import { BUILD_GOALS } from '../../kit/vocab.ts';
  import { att as attStore, attentionOf, readInput, teamLabel, type AttInput } from '../../data/attention.svelte.ts';
  import { ownerKey } from '../../kit/scope.ts';
  import { live } from '../../../lib/live.svelte.ts';
  let { m }: { m: OwnerModel } = $props();
  // the outside system an owner external/<identity> is the vendor of (fleet ExternalVendor, U43)
  const vendorOf = $derived(externalVendor(m.name));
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
  // the Delivery and Repositories folds: the team's Stages (delivery.stages in the team's scope, the one key of the Stages),
  // the changes waiting on them and its repositories, served (pkg/facts) and listed by FactList, so a fold's count and its
  // chips are one answer
  const OS = $derived(fact('delivery.stages', { team: tk }));
  const OW = $derived(fact('todo.decide', { team: tk }));
  const OR = $derived(fact('repositories.inScope', { team: tk }));
  const sev = $derived(E.state === 'known' && W.state === 'known' ? { err: E.total, warn: W.total } : null);
  // the verdict while a part is read, and when Pacto cannot tell one, in words (never a 0)
  const sevSaid = $derived(sev ? problemsSaid(sev.err, sev.warn) : E.state === 'loading' || W.state === 'loading' ? 'Reading its open problems…' : 'Pacto cannot tell its open problems');
  // the Problems fold counts and lists the team's open findings the server answers (findings.open over this team, pkg/facts),
  // the rows `pacto fleet facts --team` prints, paged by FactList
  const P = $derived(fact('findings.open', { team: tk }));
  const p = $derived(q());
  const sq = $derived((p.get('tq') || '').toLowerCase()), sf = $derived(p.get('ts') || ''), grp = $derived(p.get('tg') || 'domain');
  // R11-01 (RC12): the list, its Show filter, its search and its pager are one served answer, services in the team's scope
  // narrowed and paged on the server: the Show filter is the key the list reads (services, services.problem,
  // services.inferred: one key per population) and the search its object (pkg/facts named; kit/FactList); the page's own
  // service models only dress its rows
  const LK = $derived(sf === 'problems' ? 'services.problem' : sf === 'inferred' ? 'services.inferred' : 'services');
  const listAt = $derived(sq ? { team: tk, object: sq } : { team: tk });
  // the heading counts the very answer the list pages: under a filter, what the filter keeps
  const LS = $derived(fact(LK, listAt));
  const byName = $derived(new Map(m.services.map((v) => [v.name, v])));
  // each row's status is the service's one status over the team (data/facts serviceMarks), the rule the header's ✕ ▲ count by
  const marks = $derived(serviceMarks({ team: tk }));
  const per = 24;
  // one page of the answer's rows, grouped: a row the page's models do not hold is drawn by its name (Domain not declared)
  const groupsOf = (rows: readonly FactRow[]) => {
    const list = rows.map(svcKeyOfRow).map(({ name }) => byName.get(name) ?? { name, state: 'unknown', domain: '' } as (typeof m.services)[number]).map((v) => ({ ...v, state: marks ? marks(v.name, v.state) : 'unknown' }));
    const s = list.slice().sort((a, b) => (grp === 'state' ? ORDER.indexOf(a.state as never) - ORDER.indexOf(b.state as never) : a.domain.localeCompare(b.domain)));
    const g = new Map<string, typeof list>(); for (const v of s) { const k = grp === 'state' ? toneWord(v.state) : v.domain || 'Domain not declared'; (g.get(k) || g.set(k, []).get(k)!).push(v); } return [...g];
  };
  const rel = $derived(m.team?.relations);
  const tn = (l: { owner?: string; label?: string; dependencies?: number }) => {
    const ext = !!l.owner && isTeamKey(l.owner) && !!externalVendor(l.owner);
    const name = l.label || l.owner || '';
    return ext ? { label: externalVendor(name), sub: 'external system', tone: 'reference', href: detailHref('ext', externalVendor(name)), edge: { label: plural(l.dependencies ?? 0, 'call') } }
      : { label: name, sub: l.owner ? 'team' : 'owner unknown', tone: l.owner ? 'none' : 'unknown', ent: l.owner ? teamOwnerKey(name) : undefined, href: l.owner ? detailHref('team', name) : undefined, edge: { label: plural(l.dependencies ?? 0, 'call') } };
  };
  // one unknown bucket per side (#600 M16 phase 11): every caller or callee with no owner is one 'Owner unknown' node
  type Rl = { owner?: string; label?: string; dependencies?: number };
  // the Owner unknown node's calls: the served team.unknownDependencies on that side (pkg/facts, the edges the relations sum)
  const UC = $derived(fact('team.unknownDependencies', { object: `${tk}|callers` })), UE = $derived(fact('team.unknownDependencies', { object: `${tk}|callees` }));
  const merged = (L: Rl[], U: typeof UC) => [...L.filter((l) => l.owner).map(tn), ...(L.some((l) => !l.owner) ? [{ label: WORDS.ownerUnknown, sub: 'no owner declared', tone: 'unknown', edge: { label: factSaid(U) } }] : [])];
  const spec = $derived({ center: { label: m.name, sub: sev ? `${factSaid(S)} · ✕ ${sev.err} ▲ ${sev.warn}` : factSaid(S), tone: !sev ? 'unknown' : sev.err ? 'err' : 'accent', ent: teamOwnerKey(m.name) }, lt: 'Teams that call it', rt: 'It depends on', left: merged(rel?.callers ?? [], UC).slice(0, 6), right: merged(rel?.callees ?? [], UE).slice(0, 6) });
</script>

<Crumb parts={[[m.name]]} />
<!-- an owner team external/<identity> is the vendor of an outside system, no team here (U43): it names the system and is no
     owner a change goes to -->
<PageHeader title={vendorOf ? m.name : `Team ${m.name}`} asOf={m.meta.asOf} code={m.code} verdict={sevSaid}>{#snippet sub()}<span {...figAttrs('services', m.name)}><FactFig f={S} /></span>{#if sev} · ✕ <span {...figAttrs('services.error', teamOwnerKey(m.name))}><FactFig f={E} /></span> with an error · ▲ <span {...figAttrs('services.warning', teamOwnerKey(m.name))}><FactFig f={W} /></span> with a warning{/if}{#each m.domains as d, i (d)}{i ? ', ' : ' · '}<a href={detailHref('dom', d)}>{d}</a>{/each}{/snippet}</PageHeader>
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
  <FactList k={LK} at={listAt} {per} page="wpage" label="services of {m.name}">{#snippet list(rows)}{#each groupsOf(rows) as [k, a] (k)}<div class="sgroup"><h3>{k}</h3><div class="scards">{#each a as v (v.name)}<SvcCard {v} />{/each}</div></div>{/each}{/snippet}{#snippet none()}{#if listState({ rows: 0, filtered: filtered(p, ['tq', 'ts']) }) === 'empty'}<!-- R11-11 (RC60): a team that owns nothing is no match --><Empty title="No service yet" why="the team owns no service Pacto reads." act={{ label: 'Start a new service', href: BUILD_GOALS.service[1] }} />{:else}<Empty title="No service matches" why="the search or the Show filter leaves none of its services." act={{ label: 'Clear the search and the filter', href: withQ(pathOf(), { tq: '', ts: '', wpage: '' }) }} />{/if}{/snippet}</FactList></section>
<details class="fold" id="o-more" use:keptFold={{ key: 'o-more', open: p.get('more') === '1' }}><summary><b>More details</b><span class="more">who relies on it, repositories, offerings, Stages and its Audit log</span></summary><div class="fold-b">
<Fig question="Who relies on {m.name}, and whom does it rely on?" answer="Arrows carry the number of dependencies between teams. Select a team to open it."><Focus {spec} /></Fig>
<div class="folds">
  <!-- R17-01: each figure names its unit: services with a problem in the header, things you can fix in the To do, open findings here -->
  <Fold title="Open findings" summary="{factSaid(P)} open, worst first" open><FactList k="findings.open" at={{ team: tk }} per={7} page="opp" label="open findings of {m.name}">{#snippet row(r)}{@const x = findingOfRow(r)}<li><a class="t1" href={x.href}>{x.name}</a>{#if x.why}<span class="s">{x.why}</span>{/if}</li>{/snippet}{#snippet none()}<Calm>Every service this team owns is free of problems.</Calm>{/snippet}</FactList></Fold>
  <Fold title="Repositories" summary={factSaid(OR, 'repositories')}><FactList k="repositories.inScope" at={{ team: tk }} page="orp" label="the repositories that publish the contracts of {m.name}" tag="div" cls="chips">{#snippet row(k)}<a class="chipl" href="#/repositories/{k}">{k}</a>{/snippet}</FactList></Fold>
  <Fold title="Offerings it uses" summary={(rel?.offerings ?? []).map((o) => o.offering).join(' · ') || 'none'}><div class="chips">{#each rel?.offerings ?? [] as o (o.offering)}<a class="chipl" href={detailHref('off', o.offering ?? '')} data-ent="off:{o.offering}" >{o.offering}</a>{/each}</div></Fold>
  <Fold title="Delivery" summary="{factSaid(OS)} · {factSaid(OW)} waiting"><FactList k="todo.decide" at={{ team: tk }} page="odp" label="the decisions waiting on {m.name}" tag="div" cls="chips">{#snippet row(r)}{@const d = decisionOfRow(r)}<a class="chipl" href={decisionHref(d.ns, d.name)} title="Stage {d.svc} in {d.env}"><span class="g g-err">✕</span>{d.svc} {d.ver} · {d.env}</a>{/snippet}</FactList><FactList k="delivery.stages" at={{ team: tk }} page="osp" label="the Stages that deliver the services of {m.name}" tag="div" cls="chips">{#snippet row(r)}{@const x = stageOfRow(r)}<a class="chipl" href="#/stages/{encodeURIComponent(x.svc)}/{encodeURIComponent(x.env)}">{x.svc} · {x.env}</a>{/snippet}{#snippet none()}<span class="more">No Stage you may read delivers a service of this team.</span>{/snippet}</FactList></Fold>
</div>
<Metrics team={tk} label={m.name} /><AuditSection {...m.aud} ref="team/{m.name}" />
</div></details>
