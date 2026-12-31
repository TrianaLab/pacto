<script lang="ts">
  import { drillKey } from '../../data/shell/home.ts';
  import { rowText } from '../../data/factRows.ts';
  import { teamOwnerKey } from '../../../lib/team.ts';
  import { glyphOf } from '../../data/states.ts';
  import { agree } from '../../../lib/format.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { figAttrs } from '../../data/figures.ts';
  // viewDomain: which domains a domain serves and relies on, its services with errors, the teams that carry it.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus from '../../kit/Focus.svelte';
  import Fold from '../../kit/Fold.svelte';
  import Treemap from '../../kit/Treemap.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import Metrics from '../../kit/Metrics.svelte';
  import FactList from '../../kit/FactList.svelte';
  import { plural, problemsSaid, detailHref } from '../../kit/kit.ts';
  import type { DomainModel, DomSide } from '../../data/shell/entity.ts';
  let { m }: { m: DomainModel } = $props();
  // R11-01 (RC12): the domain's services with an error and with a warning at worst, and its services, are the served facts
  // of this domain (pkg/facts): the rows the fold lists are the fact's rows, so the header, the fold, the drawing's centre,
  // the team page and Home count one service once, by one rule
  const E = $derived(fact('services.error', { domain: m.name }));
  const W = $derived(fact('services.warning', { domain: m.name }));
  const D = $derived(fact('services', { domain: m.name }));
  // the dn: a link that carries a problem is red and its mark opens the worst service of the domain
  const worst = $derived((E.state === 'known' ? E.rows[0] : undefined) ?? (W.state === 'known' ? W.rows[0] : undefined));
  // the drawing's domains are the served domain.calledBy and domain.calls rows (FactList pages them), the ones its answer
  // counts; the page's relations read only dresses each with its calls and broken calls
  const CB = $derived(fact('domain.calledBy', { object: m.name })), CL = $derived(fact('domain.calls', { object: m.name }));
  const sideOf = (rows: readonly string[], all: DomSide[]) => rows.map((name) => all.find((x) => x.name === name) ?? { name, key: '', n: 0, bad: 0 });
  // the teams that carry it are the served teams.attention in the domain's scope (pkg/facts, one key per population): the
  // fold's count and its tiles are one answer; the page's teams read only sizes each tile by its services
  const TA = $derived(fact('teams.attention', { domain: m.name }));
  // a drawing labels its nodes and edges by name and state; how many calls is the domain page's figure, said above it
  const dn = (x: DomSide) => ({ label: x.name, sub: x.bad ? 'broken calls' : 'calls', tone: x.bad ? 'err' : 'none', ent: x.key ? 'dom:' + x.key : undefined, href: x.key ? detailHref('dom', x.key) : undefined, pk: x.bad && worst ? drillKey(rowText(worst)) : undefined, edge: { label: x.bad ? '✕ broken' : '', tone: x.bad ? 'err' : 'none' } });
  // the teams treemap: one tile per team by the domain's services it owns, the unowned ones hatched
  const tilesOf = (rows: readonly string[]) => rows.map((name) => m.teams.find((t) => t.name === name) ?? { name, key: name, n: 1 }).map((t) => ({ v: Math.max(1, t.n), name: t.name, sub: '', cls: t.key ? '' : 'unowned', href: t.key ? detailHref('team', t.name) : t.name === 'Owner unknown' ? '#/?group=team' : detailHref('team', ''), ent: t.key ? teamOwnerKey(t.name) : undefined, tip: `${t.name}: ${plural(t.n, 'service')} in ${m.name}` }));
  const specOf = (L: readonly string[], R: readonly string[]) => ({ center: { label: m.name, sub: `${factSaid(D)} · ✕ ${factSaid(E)} ▲ ${factSaid(W)}`, tone: E.state !== 'known' ? 'unknown' : E.total ? 'err' : 'accent', ent: 'dom:' + m.name }, lt: 'Called by', rt: 'Calls', left: sideOf(L, m.calledBy).map(dn), right: sideOf(R, m.calls).map(dn) });
</script>

<Crumb parts={[[m.name]]} />
<PageHeader title={m.name} asOf={m.meta.asOf} code={m.code} verdict={E.state === 'known' && W.state === 'known' ? problemsSaid(E.total, W.total) : E.state === 'loading' || W.state === 'loading' ? 'Reading its open problems…' : 'Pacto cannot tell its open problems'}>{#snippet sub()}<span {...figAttrs('services', m.name)}><FactFig f={D} /></span> · ✕ <span {...figAttrs('services.error', 'dom:' + m.name)}><FactFig f={E} bare /></span> ▲ <span {...figAttrs('services.warning', 'dom:' + m.name)}><FactFig f={W} bare /></span>{/snippet}{#snippet primary()}<a class="btn primary" href="#/?domain={encodeURIComponent(m.name)}">See each service</a>{/snippet}</PageHeader>
{#snippet drawing(L: readonly string[])}<FactList k="domain.calls" at={{ object: m.name }} per={12} page="dcp" label="the domains {m.name} calls">{#snippet list(R)}<Focus spec={specOf(L, R.map(rowText))} />{/snippet}{#snippet none()}<Focus spec={specOf(L, [])} />{/snippet}</FactList>{/snippet}
<Fig question="Which domains does it serve and rely on?" answer="{factSaid(CB)} {agree(CB.state === 'known' ? CB.total : null, 'calls', 'call')} into it; it calls {factSaid(CL)}."><FactList k="domain.calledBy" at={{ object: m.name }} per={12} page="dbp" label="the domains that call {m.name}">{#snippet list(L)}{@render drawing(L.map(rowText))}{/snippet}{#snippet none()}{@render drawing([])}{/snippet}</FactList></Fig>
<div class="folds"><Fold title="Services with errors" summary={factSaid(E)} open><FactList k="services.error" at={{ domain: m.name }} page="dep" label="the services of {m.name} with an error" tag="div" cls="chips">{#snippet row(r)}{@const v = rowText(r)}<span class="chipl" data-ent="svc:{v}"><span class="g g-err" data-drill="gap:{v}">{glyphOf('err')}</span><a href={detailHref('svc', v)}>{v}</a></span>{/snippet}</FactList></Fold>
<Fold title="Teams that carry it" summary={factSaid(TA)}><FactList k="teams.attention" at={{ domain: m.name }} page="dtp" label="the teams that carry {m.name}">{#snippet list(rows)}<Treemap items={tilesOf(rows.map(rowText))} label="Teams in {m.name}" H={340} />{/snippet}</FactList></Fold></div>
<Metrics domain={m.name} label={m.name} /><AuditSection {...m.aud} ref="domain/{m.name}" />
