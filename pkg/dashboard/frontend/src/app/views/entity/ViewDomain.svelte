<script lang="ts">
  import { listSaid } from '../../data/facts.registry.ts';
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
  // the services.error and services.warning facts of this domain: the server counts the services whose worst open finding
  // is an error or a warning over the domain's whole attention list, as the map marks them (null: it did not answer)
  const err = $derived(m.sev?.erring ?? []);
  const nErr = $derived(m.sev?.errors ?? 0), warn = $derived(m.sev?.warnings ?? 0);
  // the dn: a link that carries a problem is red and its mark opens the worst service of the domain
  const worst = $derived(err[0]);
  const dn = (x: DomSide) => ({ label: x.name, sub: plural(x.n, 'dependency', 'dependencies'), tone: x.bad ? 'err' : 'none', ent: x.key ? 'dom:' + x.key : undefined, href: x.key ? detailHref('dom', x.key) : undefined, pk: x.bad && worst ? 'checks:' + worst : undefined, edge: { label: `${plural(x.n, 'call')}${x.bad ? ` · ✕ ${x.bad} broken` : ''}`, tone: x.bad ? 'err' : 'none' } });
  // the teams treemap: one tile per team by the domain's services it owns, the unowned ones hatched
  const tiles = $derived(m.teams.map((t) => ({ v: t.n, name: t.name, sub: plural(t.n, 'service'), cls: t.key ? '' : 'unowned', href: t.key ? detailHref('team', t.name) : t.name === 'Owner unknown' ? '#/?group=team' : detailHref('team', ''), ent: t.key ? 'team:' + t.name : undefined, tip: `${t.name}: ${plural(t.n, 'service')} in ${m.name}` })));
  const spec = $derived({ center: { label: m.name, sub: m.sev ? `${plural(m.servicesTotal, 'service')} · ✕ ${nErr} ▲ ${warn}` : plural(m.servicesTotal, 'service'), tone: nErr ? 'err' : 'accent', ent: 'dom:' + m.name }, lt: 'Called by', rt: 'Calls', left: m.calledBy.map(dn), right: m.calls.map(dn) });
</script>

<Crumb parts={[[m.name]]} />
<PageHeader title={m.name} asOf={m.meta.asOf} code={m.code} verdict={m.sev ? problemsSaid(nErr, warn) : 'Pacto could not read its open problems.'}>{#snippet sub()}<span {...figAttrs('domain.services', m.name)}>{plural(m.servicesTotal, 'service')}</span>{#if m.sev} · ✕ <span {...figAttrs('services.error', 'dom:' + m.name)}>{nErr}</span> ▲ <span {...figAttrs('services.warning', 'dom:' + m.name)}>{warn}</span>{/if}{/snippet}{#snippet primary()}<a class="btn primary" href="#/?domain={encodeURIComponent(m.name)}">See each service</a>{/snippet}</PageHeader>
<Fig question="Which domains does {m.name} serve and rely on?" answer="{listSaid(m.calledBy, 'domain calls', 'domains call')} into {m.name}; it calls {listSaid(m.calls, 'domain')}."><Focus {spec} /></Fig>
<div class="folds"><Fold title="Services with errors" summary="{Math.min(12, err.length)} shown of {nErr}" open><div class="chips">{#each err.slice(0, 12) as v (v)}<a class="chipl" href={detailHref('svc', v)} data-ent="svc:{v}"><span class="g g-err" data-drill="gap:{v}">{G.err}</span>{v}</a>{/each}</div></Fold>
<Fold title="Teams that carry it" summary={listSaid(m.teams, 'team')}>{#if tiles.length}<Treemap items={tiles} label="Teams in {m.name}" H={340} />{/if}</Fold></div>
<Metrics services={m.services.map((x) => x.name)} label={m.name} /><AuditSection {...m.aud} ref="domain/{m.name}" />
