<script lang="ts">
  // The mockup's viewDomain: which domains a domain serves and relies on, its services with errors, the teams that carry it.
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus from '../../kit/Focus.svelte';
  import Fold from './Fold.svelte';
  import CodeBtn from './CodeBtn.svelte';
  import AsOf from './AsOf.svelte';
  import AudMini from './AudMini.svelte';
  import { plural, detailHref, G } from '../../kit/kit.ts';
  import type { DomainModel, DomSide } from '../../data/api/entity.ts';
  let { m }: { m: DomainModel } = $props();
  const err = $derived(m.services.filter((s) => s.state === 'err'));
  const warn = $derived(m.services.filter((s) => s.state === 'warn').length);
  // the mockup's dn: a link that carries a problem is red and its mark opens the worst service of the domain
  const worst = $derived(err[0]?.name ?? m.services.find((s) => s.state === 'warn')?.name);
  const dn = (x: DomSide) => ({ label: x.name, sub: plural(x.n, 'dependency', 'dependencies'), tone: x.bad ? 'err' : 'none', ent: x.key ? 'dom:' + x.key : undefined, href: x.key ? detailHref('dom', x.key) : undefined, pk: x.bad && worst ? 'checks:' + worst : undefined, edge: { label: `${plural(x.n, 'call')}${x.bad ? ` · ✕ ${x.bad} broken` : ''}`, tone: x.bad ? 'err' : 'none' } });
  const spec = $derived({ center: { label: m.name, sub: `${m.servicesTotal} services · ✕ ${err.length} ▲ ${warn}`, tone: err.length ? 'err' : 'accent', ent: 'dom:' + m.name }, lt: 'Called by', rt: 'Calls', left: m.calledBy.map(dn), right: m.calls.map(dn) });
</script>

<Crumb parts={[[m.name]]} />
<div class="ph"><h1>{m.name}</h1><span class="asof">{plural(m.servicesTotal, 'service')} · ✕ {err.length}<AsOf asOf={m.meta.asOf} /></span><span class="ph-actions"><a class="btn" href="#/?domain={encodeURIComponent(m.name)}">See each service</a><CodeBtn code={m.code} /></span></div>
<Fig question="Which domains does {m.name} serve and rely on?" answer="{plural(m.calledBy.length, 'domain')} call into {m.name}; it calls {m.calls.length}."><Focus {spec} /></Fig>
<div class="folds"><Fold title="Services with errors" summary="{Math.min(12, err.length)} shown of {err.length}" open><div class="chips">{#each err.slice(0, 12) as v (v.name)}<a class="chipl" href={detailHref('svc', v.name)} data-ent="svc:{v.name}"><span class="g g-err" data-drill="gap:{v.name}">{G.err}</span>{v.name}</a>{/each}</div></Fold>
<Fold title="Teams that carry it" summary={plural(m.owners.length, 'team')}><div class="chips">{#each m.owners as o (o.key)}<a class="chipl" href={detailHref('team', o.name)} data-ent="team:{o.name}">{o.name}</a>{/each}</div></Fold></div>
<AudMini aud={m.aud} ref="domain/{m.name}" />
