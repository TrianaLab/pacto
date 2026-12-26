<script lang="ts">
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
  import { plural, problemsSaid, detailHref, G } from '../../kit/kit.ts';
  import type { DomainModel, DomSide } from '../../data/shell/entity.ts';
  let { m }: { m: DomainModel } = $props();
  // R11-01 (RC12): the domain's services with an error and with a warning at worst, and its services, are the served facts
  // of this domain (pkg/facts): the rows the fold lists are the fact's rows, so the header, the fold, the drawing's centre,
  // the team page and Home count one service once, by one rule
  const E = $derived(fact('services.error', { domain: m.name }));
  const W = $derived(fact('services.warning', { domain: m.name }));
  const D = $derived(fact('services', { domain: m.name }));
  const err = $derived(E.state === 'known' ? E.rows : []);
  // the dn: a link that carries a problem is red and its mark opens the worst service of the domain
  const worst = $derived((E.state === 'known' ? E.rows[0] : undefined) ?? (W.state === 'known' ? W.rows[0] : undefined));
  const CB = $derived(fact('domain.calledBy', { object: m.name }));
  const dn = (x: DomSide) => ({ label: x.name, sub: plural(x.n, 'dependency', 'dependencies'), tone: x.bad ? 'err' : 'none', ent: x.key ? 'dom:' + x.key : undefined, href: x.key ? detailHref('dom', x.key) : undefined, pk: x.bad && worst ? 'checks:' + worst : undefined, edge: { label: `${plural(x.n, 'call')}${x.bad ? ` · ✕ ${x.bad} broken` : ''}`, tone: x.bad ? 'err' : 'none' } });
  // the teams treemap: one tile per team by the domain's services it owns, the unowned ones hatched
  const tiles = $derived(m.teams.map((t) => ({ v: t.n, name: t.name, sub: plural(t.n, 'service'), cls: t.key ? '' : 'unowned', href: t.key ? detailHref('team', t.name) : t.name === 'Owner unknown' ? '#/?group=team' : detailHref('team', ''), ent: t.key ? 'team:' + t.name : undefined, tip: `${t.name}: ${plural(t.n, 'service')} in ${m.name}` })));
  const spec = $derived({ center: { label: m.name, sub: `${factSaid(D)} · ✕ ${factSaid(E)} ▲ ${factSaid(W)}`, tone: E.state !== 'known' ? 'unknown' : E.total ? 'err' : 'accent', ent: 'dom:' + m.name }, lt: 'Called by', rt: 'Calls', left: m.calledBy.map(dn), right: m.calls.map(dn) });
</script>

<Crumb parts={[[m.name]]} />
<PageHeader title={m.name} asOf={m.meta.asOf} code={m.code} verdict={E.state === 'known' && W.state === 'known' ? problemsSaid(E.total, W.total) : E.state === 'loading' || W.state === 'loading' ? 'Reading its open problems…' : 'Pacto cannot tell its open problems'}>{#snippet sub()}<span {...figAttrs('services', m.name)}><FactFig f={D} /></span> · ✕ <span {...figAttrs('services.error', 'dom:' + m.name)}><FactFig f={E} bare /></span> ▲ <span {...figAttrs('services.warning', 'dom:' + m.name)}><FactFig f={W} bare /></span>{/snippet}{#snippet primary()}<a class="btn primary" href="#/?domain={encodeURIComponent(m.name)}">See each service</a>{/snippet}</PageHeader>
<Fig question="Which domains does {m.name} serve and rely on?" answer="{factSaid(CB)} {agree(CB.state === 'known' ? CB.total : null, 'calls', 'call')} into {m.name}; it calls {factSaid(fact('domain.calls', { object: m.name }))}."><Focus {spec} /></Fig>
<div class="folds"><Fold title="Services with errors" summary={factSaid(E)} open><div class="chips">{#each err as v (v)}<a class="chipl" href={detailHref('svc', v)} data-ent="svc:{v}"><span class="g g-err" data-drill="gap:{v}">{G.err}</span>{v}</a>{/each}</div></Fold>
<Fold title="Teams that carry it" summary={factSaid(fact('domain.teams', { object: m.name }))}>{#if tiles.length}<Treemap items={tiles} label="Teams in {m.name}" H={340} />{/if}</Fold></div>
<Metrics domain={m.name} services={m.services.map((x) => x.name)} label={m.name} /><AuditSection {...m.aud} ref="domain/{m.name}" />
