<script lang="ts">
  // The mockup's viewOwner: the team itself beside who relies on it, what needs attention, then every service it owns as
  // cards, grouped and searchable, with the folds and the table view.
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus from '../../kit/Focus.svelte';
  import ProbRows from '../../kit/ProbRows.svelte';
  import ApAll from '../../kit/ApAll.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table from '../../kit/Table.svelte';
  import TeamCard from './TeamCard.svelte';
  import SvcCard from './SvcCard.svelte';
  import Fold from './Fold.svelte';
  import CodeBtn from './CodeBtn.svelte';
  import AsOf from './AsOf.svelte';
  import AudMini from './AudMini.svelte';
  import Wins from './Wins.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import ContactLinks from '../../kit/ContactLinks.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { contactLink } from '../../kit/kit.ts';
  import { plural, detailHref, q, withQ, pathOf, STL, ORDER } from '../../kit/kit.ts';
  import { fixAllSpec, promptOf } from '../../kit/prompts.ts';
  import type { OwnerModel } from '../../data/api/entity.ts';
  import { decisionAction } from '../../data/api/home.ts';
  let { m }: { m: OwnerModel } = $props();
  const p = $derived(q());
  const sq = $derived((p.get('tq') || '').toLowerCase()), sf = $derived(p.get('ts') || ''), grp = $derived(p.get('tg') || 'domain');
  const list = $derived(m.services.filter((v) => (!sq || v.name.includes(sq)) && (!sf || (sf === 'problems' ? v.state === 'err' || v.state === 'warn' : v.state === sf))));
  const per = 24;
  const page = $derived(+(p.get('wpage') || 1)), pages = $derived(Math.max(1, Math.ceil(list.length / per)));
  const groups = $derived.by(() => {
    const s = list.slice().sort((a, b) => (grp === 'state' ? ORDER.indexOf(a.state as never) - ORDER.indexOf(b.state as never) : a.domain.localeCompare(b.domain)));
    const g = new Map<string, typeof list>(); for (const v of s.slice((page - 1) * per, page * per)) { const k = grp === 'state' ? STL[v.state] ?? 'Unknown' : v.domain || 'No domain declared'; (g.get(k) || g.set(k, []).get(k)!).push(v); } return [...g];
  });
  const rel = $derived(m.team?.relations);
  const tn = (l: { owner?: string; label?: string; dependencies?: number }) => {
    const ext = l.owner?.startsWith('team:external/');
    const name = l.label || l.owner || '';
    return ext ? { label: name.replace(/^external\//, ''), sub: 'external system', tone: 'reference', href: detailHref('ext', name.replace(/^external\//, '')), edge: { label: `${l.dependencies ?? 0} calls` } }
      : { label: name, sub: l.owner ? 'team' : 'owner unknown', tone: l.owner ? 'none' : 'unknown', ent: l.owner ? 'team:' + name : undefined, href: l.owner ? detailHref('team', name) : undefined, edge: { label: `${l.dependencies ?? 0} calls` } };
  };
  const spec = $derived({ center: { label: m.name, sub: `${m.servicesTotal} services · ✕ ${m.err} ▲ ${m.warn}`, tone: m.err ? 'err' : 'accent', ent: 'team:' + m.name }, lt: 'Teams that call it', rt: 'It depends on', left: (rel?.callers ?? []).slice(0, 6).map(tn), right: (rel?.callees ?? []).slice(0, 6).map(tn) });
  const pending = $derived(m.team?.pending ?? []);
  // the mockup's decisionCard: a change held on a Stage waits on this team. Approve (or Confirm placement for a
  // production placement) is the delivery decision, planned and signed by the person; Details opens it.
  const decHref = (x: (typeof pending)[number]) => withQ('#/delivery/stages', { stage: x.stage, ns: x.namespace });
  const outcome = (x: (typeof pending)[number]) => decisionAction(x.type);
  const decSpec = (x: (typeof pending)[number]) => promptOf({ kind: 'decision', name: `${x.name} on ${x.stage}`, goal: `Prepare the decision: ${outcome(x).toLowerCase()} ${x.name} on Stage ${x.stage}`, person: true, personAct: `${outcome(x).toLowerCase()} ${x.name}`, ev: [x.decision ? `waits for ${x.decision}` : 'waits on this team'], codes: [], cmd: 'pacto delivery inbox', mcp: 'pacto_delivery_inbox', steps: ['Read the change and its gate verdicts.', 'Stop: a person of this team decides.'] });
  // Message owner: the team's declared contact points and its members' addresses, as real links; none is said so
  const contacts = $derived((m.team?.contacts ?? []).map(contactLink).filter((l) => l.href));
  const mails = $derived((m.team?.members ?? []).filter((x) => x.email));
  const message = () => openDialog({ kind: 'custom', label: `Message ${m.name}`, body: msgDlg });
  const SEVR: Record<string, number> = { err: 3, warn: 2, unknown: 1 };
  const att = $derived(m.problems.slice().sort((a, b) => (SEVR[b.sev] ?? 0) - (SEVR[a.sev] ?? 0)).slice(0, 8));
</script>

{#snippet msgDlg()}<h2 tabindex="-1">Message {m.name}</h2>
  {#if contacts.length}<h3 class="h4">Contact points</h3><div class="chips"><ContactLinks links={contacts} /></div>{:else}<p class="more">{m.name} declares no contact point. Declare one under service.owner in a contract it owns.</p>{/if}
  {#if mails.length}<h3 class="h4">Members</h3><ul class="rows">{#each mails as x (x.identity)}<li><a class="t1" href="mailto:{x.email}">{x.identity}</a><span class="s">{x.role}</span></li>{/each}</ul>{:else if !contacts.length}<p class="more">Pacto knows no member address for {m.name}: membership is unknown.</p>{/if}
  <div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>{/snippet}
<Crumb parts={[[m.name]]} />
<div class="ph"><h1>{m.name}</h1><span class="asof">{plural(m.servicesTotal, 'service')} · ✕ {m.err} ▲ {m.warn}{#each m.domains as d, i (d)}{i ? ', ' : ' · '}<a href={detailHref('dom', d)}>{d}</a>{/each}<AsOf asOf={m.meta.asOf} /></span><span class="ph-actions"><button type="button" class="btn" onclick={message}>Message owner</button><CodeBtn code={m.code} /></span></div>
<div class="ownergrid"><TeamCard team={m.name} ans={m.team} />
  <Fig question="Who relies on {m.name}, and whom does it rely on?" answer="Arrows carry the number of dependencies between teams. Select a team to open it."><Focus {spec} /></Fig></div>
<Wins W={m.wins} id="own" of={m.name} /><section class="sec needs" aria-labelledby="o-needs"><h2 id="o-needs">Needs attention <span class="more">{m.problems.length}</span></h2>{#if m.problems.length}<div class="ap-allrow"><ApAll spec={promptOf(fixAllSpec('owner ' + m.name, m.problems))} /></div>{/if}<ProbRows list={m.problems} opts={{ label: 'Problems of ' + m.name, max: 7, empty: 'Nothing this team owns is broken.' }} /></section>
<section class="sec" aria-labelledby="o-wait"><h2 id="o-wait">Waiting on this team</h2><div class="cards">{#each pending.slice(0, 2) as x, i (i)}<article class="dcard" data-card="approve:{x.namespace}/{x.stage}"><h3><a href={decHref(x)}>{x.name}</a></h3><p>Stage {x.stage} in namespace {x.namespace}</p><p class="more">{x.decision ? `It waits for ${x.decision}.` : 'It waits on this team.'}</p><div class="actions"><button type="button" class="btn primary big" data-act="approve:{x.namespace}/{x.stage}" title="{outcome(x)}: {x.name} on Stage {x.stage}">{outcome(x)}</button><a class="btn" href={decHref(x)}>Details</a><AgentPrompt spec={decSpec(x)} /></div></article>{:else}<p class="calm">Nothing waits on this team.</p>{/each}</div></section>
<section class="sec"><h2>Every service it owns</h2>
  <div class="bar"><input class="tsearch" type="search" placeholder="Find among {m.servicesTotal} services" value={p.get('tq') || ''} data-f="tq" aria-label="Find a service of {m.name}" onchange={(e) => (location.hash = withQ(pathOf(), { tq: e.currentTarget.value, wpage: '' }))}>
    <span class="seg" role="group" aria-label="Show">{#each [['', 'All'], ['problems', 'Needs someone'], ['inferred', 'Inferred']] as [v2, l] (v2)}<a class="segb" href={withQ(pathOf(), { ts: v2, wpage: '' })} aria-current={sf === v2 ? 'true' : undefined}>{l}</a>{/each}</span>
    <span class="seg" role="group" aria-label="Group by">{#each [['domain', 'By domain'], ['state', 'By state']] as [v2, l] (v2)}<a class="segb" href={withQ(pathOf(), { tg: v2, wpage: '' })} aria-current={grp === v2 ? 'true' : undefined}>{l}</a>{/each}</span></div>
  {#each groups as [k, a] (k)}<div class="sgroup"><h3>{k} <span class="more">{a.length}{pages > 1 ? ' on this page' : ''}</span></h3><div class="scards">{#each a as v (v.name)}<SvcCard {v} />{/each}</div></div>{:else}<div class="empty"><b>No service matches</b>Clear the search or the filter.</div>{/each}
  {#if pages > 1}<div class="pager" data-key="wpage"><span>{(page - 1) * per + 1}–{Math.min(list.length, page * per)} of {list.length}</span><span class="sp"><button type="button" data-page={page - 1} disabled={page === 1} aria-label="Previous page" onclick={() => (location.hash = withQ(pathOf(), { wpage: page - 1 }))}>‹</button><span>{page} of {pages}</span><button type="button" data-page={page + 1} disabled={page === pages} aria-label="Next page" onclick={() => (location.hash = withQ(pathOf(), { wpage: page + 1 }))}>›</button></span></div>{/if}
  {#if m.servicesTotal > m.services.length}<p class="more">{m.servicesTotal - m.services.length} more services are not on this page of the answer.</p>{/if}</section>
<div class="folds">
  <Fold title="Attention" summary="{att.length} items, worst first" open><ul class="rows">{#each att as it, i (i)}<li data-ent="svc:{it.v.name}"><span class="g g-{it.sev === 'err' ? 'err' : it.sev === 'warn' ? 'warn' : 'unknown'}" data-drill={it.pk}>{it.sev === 'err' ? '✕' : it.sev === 'warn' ? '▲' : '?'}</span><a class="t1" href={detailHref('svc', it.v.name)}>{it.v.name}</a><span class="s">{it.text}</span></li>{:else}<li class="more">Nothing this team owns needs attention.</li>{/each}</ul></Fold>
  <Fold title="Repositories" summary="unknown"><p class="more">Pacto does not read repositories yet: they arrive with the repository kind. A contract's repo metadata shows on its contract page.</p></Fold>
  <Fold title="Offerings it uses" summary={(rel?.offerings ?? []).map((o) => `${o.offering} ${o.services}`).join(' · ') || 'none'}><div class="chips">{#each rel?.offerings ?? [] as o (o.offering)}<a class="chipl" href={detailHref('off', o.offering ?? '')} data-ent="off:{o.offering}">{o.offering} · {o.services} services</a>{/each}</div></Fold>
  <Fold title="Delivery" summary="{m.stages ? plural(m.stages.length, 'Stage') : 'Stages unknown'} · {pending.length} held"><div class="chips">{#each pending as x, i (i)}<a class="chipl" href="#/delivery/stages" title="Stage {x.stage} in namespace {x.namespace}"><span class="g g-err">✕</span>{x.name} · {x.stage}</a>{/each}{#each (m.stages ?? []).slice(0, 24) as x (x.svc + '/' + x.env)}<a class="chipl" href="#/stages/{encodeURIComponent(x.svc)}/{encodeURIComponent(x.env)}">{x.svc} · {x.env}</a>{/each}{#if (m.stages?.length ?? 0) > 24}<a class="chipl" href="#/delivery/stages">{m.stages!.length - 24} more Stages</a>{/if}{#if !pending.length && !m.stages?.length}<span class="more">{m.stages ? 'No Stage you may read delivers a service of this team.' : 'Pacto could not read the Stages, so what this team delivers is unknown.'}</span>{/if}</div></Fold>
</div>
<Tv n="{m.services.length} rows"><Table cols={[{ l: 'Service', w: '40%', v: (v) => v.name }, { l: 'State', w: '30%', v: (v) => STL[v.state] ?? 'Unknown' }, { l: 'Domain', w: '30%', v: (v) => v.domain }]} rows={m.services} label="Services of {m.name}" page={+(p.get('page') || 1)} /></Tv>
<AudMini aud={m.aud} ref="team/{m.name}" />
