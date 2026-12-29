<script lang="ts" module>
  import { agree } from '../../../lib/format.ts';
  import { sameOwner } from '../../../lib/team.ts';
  import { type RowClass } from '../../data/facts.registry.ts';
  import { factSaid, type Fact } from '../../data/fact.svelte.ts';
  // the drill's four-state tally, served per drill key (pkg/facts drill.error, drill.warning, drill.unknown, drill.ok: the
  // distinct findings of the drill's subject by the state each draws), never a tally of the rows drawn here
  export const DRILL_TALLY = ['drill.error', 'drill.warning', 'drill.unknown', 'drill.ok'] as const;
  // drillSaid: the drill's one figure, held here: a runtime drill's conformance checks worded by class from the rows it
  // draws (drillRows, the same classification its labels read), any other drill's findings by its served tally: each part
  // Pacto counts some of, or cannot tell, in its unit; '…' while a part is read
  export function drillSaid(tally: readonly (Fact | null)[], rows: readonly { cls: RowClass }[], runtime: boolean): string {
    if (!runtime) return tally.some((f) => !f || f.state === 'loading') ? '…' : tally.filter((f) => f && (f.state !== 'known' || f.total)).map((f) => factSaid(f!)).join(', ') || 'no open finding';
    const k = (c: RowClass) => rows.some((r) => r.cls === c);
    return `conformance checks: ${[k('err') ? 'some fail' : '', k('warn') ? 'some warn' : '', k('unknown') ? "Pacto can't tell for some" : ''].filter(Boolean).join(', ')}`.replace(/: $/, '');
  }
</script>

<script lang="ts">
  import Waiting from '../../kit/Waiting.svelte';
  import { drillRows, fact } from '../../data/facts.registry.ts';
  import { teamHref, teamKey } from '../../data/shell/identity.ts';
  import { human } from '../../kit/human.ts';
  // renderDrill()/drillModel(): ?drill=checks:<service>:<dimension> opens the drill over the page. Levels
  // are the drill path (dp): the fleet, the service in context (its callers on the left, its failing findings on the
  // right), then Why? (each finding's reason, check, code and next step from fleet-attention) or Show impact (who
  // calls it and who owns it, from fleet-neighborhood). A drill key Pacto cannot match says so; it never invents a cause.
  // The service level answers on open (#600 M15o): the worst finding's cause sits beside the drawing, in words, with its
  // evidence, next step, fix and Agent prompt; selecting another finding (?df=) opens its cause instead. The drill is a
  // panel sized to its content; full screen is a choice.
  import Focus, { type FocusNode, type FocusSpec } from '../../kit/Focus.svelte';
  import { withQ, pathOf, plural, compact, detailHref, fmt } from '../../kit/kit.ts';
  import { factAttrs } from '../../kit/FactFig.svelte';
  import { drillSet, subjectOf, worstFirst } from '../../data/shell/drill.ts';
  import { toneOf } from '../../data/states.ts';
  import { drillNeighborhood, drillAttention, drillEntAttention, drillFindings, drillDomains, drillStages } from '../../data/shell/home.ts';
  import { findingKey, findingName, readinessScore, itemPk, homeScope } from '../../data/shell/home.ts';
  import { attention } from '../../data/attention.svelte.ts';
  import DrillCause from './DrillCause.svelte';
  import { callersOf } from '../../data/factRows.ts';
  import { causeOf, distinctFindings, restates, byVerdict } from './cause.ts';
  import { nav, ui, navKey, SECTION_LABEL } from '../../ui.svelte.ts';
  import { latest } from '../../kit/resource.svelte.ts';
  import type { ProductAttentionList } from '../../data/shell/types.ts';
  import { sevPhrase } from '../../data/verdict.ts';
  type Item = NonNullable<ProductAttentionList['items']>[number];
  // Home passes the fleet's attention list; any other page leaves it out and the drill reads its service's findings
  let { items: fleet }: { items?: Item[] } = $props();

  const p = $derived((nav.hash, new URLSearchParams(location.hash.split('?')[1] || '')));
  const key = $derived(p.get('drill') || '');
  // the service's own findings once read; until then (or if the read fails) the page's
  // an entity that is no service (ent:<kind>:<key>) reads its own findings by kind and key
  const ent0 = $derived(subjectOf(key).ent);
  const svc0 = $derived(subjectOf(key).svc);
  const ownL = latest(() => { if (ent0) { const [, k, x] = ent0.split(':'); return x ? drillEntAttention(k, decodeURIComponent(x)) : null; } return svc0 ? drillAttention(svc0) : null; }, () => ent0 || svc0);
  const own = $derived(ownL.value ? ownL.value.items ?? [] : null);
  const findsR = latest(() => (own ? drillFindings(own) : null), () => own);
  const finds = $derived(findsR.value ?? []);
  // busy until every read the drawing draws has answered, a findings read not yet asked included, so the drill never
  // grows after it reads as drawn
  const busy = $derived(ownL.loading || findsR.loading || (!!own && findsR.value === undefined && findsR.error === undefined));
  // a negative claim waits for the reads (flow audit B3): "no open finding" once showed over a known failing check
  const reading = $derived(busy || (!!key && !ent0 && !!svc0 && ownL.value === undefined && ownL.error === undefined));
  // R10-05 (RC21): the one finding set of the drill's subject (data/shell/drill.ts drillSet), whichever door opened it: the
  // page's own list never stands in for the subject's read, so Home and the service page explain one finding alike
  const M = $derived(drillSet(key, own, fleet));
  const asOf = $derived(ownL.value?.meta?.asOf ?? '');
  const partial = $derived(ownL.value?.meta?.completeness === 'partial' || !!ownL.value?.truncated);
  // the finding whose cause is open: ?df=, else the worst
  // a Why? that names its finding (?dk=, findingKey) opens that one until another is selected
  const dk = $derived(p.get('dk') || '');
  const df = $derived(p.get('df') != null || !dk ? Math.max(0, +(p.get('df') || 0) || 0) : Math.max(0, (M?.items ?? []).findIndex((it) => findingKey(it) === dk)));
  let full = $state(false);
  // an external system's callers come from its neighbourhood; a source has none to read
  const nbR = latest(() => (M?.ent ? (M.ent.kind === 'external' ? drillNeighborhood(M.ent.key, 'external') : null) : M?.svc ? drillNeighborhood(M.svc) : null), () => (M?.ent ? M.ent.kind + M.ent.key : M?.svc));
  const nb = $derived(nbR.value ?? null);
  const nbErr = $derived(nbR.error !== undefined);

  // the fleet level's domains and Show impact's Stages; a read that fails says unknown, never none
  type Dom = { key: string; name: string; n: number };
  const domsR = latest(() => (key ? drillDomains().then((a) => (a.groups ?? []).filter((g) => g.kind !== 'external' && g.services > 0).map((g): Dom => ({ key: g.key, name: g.label || g.key, n: g.services }))) : null), () => !!key);
  const doms = $derived(domsR.error !== undefined ? [] : (domsR.value ?? null));
  const stR = latest(() => {
    const s = M?.ent ? '' : M?.svc;
    return s ? drillStages(s).then((r) => (r.environments ?? []).filter((e) => e.service === s).map((e) => ({ label: `Stage ${e.namespace}/${e.stage}`, sub: [e.environment, e.version].filter(Boolean).join(' · '), href: `#/stages/${encodeURIComponent(s)}/${encodeURIComponent(e.environment)}` }))) : null;
  }, () => (M?.ent ? '' : M?.svc));
  const stages = $derived(stR.value ?? null);
  const stErr = $derived(stR.error !== undefined);
  const domHi = $derived(nb?.focusService ? (nb.focusService.businessDomain || (nb.focusService.businessDomainUnknown ? '(unknown)' : '(none)')) : '');
  const bubMax = $derived(Math.max(1, ...(doms ?? []).map((d) => d.n)));
  const worst = $derived((M?.items.length ? toneOf('severity.rank', worstFirst(M.items)[0].severity) : 'unknown') as 'unknown' | 'ok' | 'warn' | 'err');
  // R5-15: a finding that keeps a release waiting is a hold, and the drill says so (never "a warning"); its label follows
  const held = $derived(!!M?.items.some((i) => attention()?.fix.find((x) => x.finding?.pk === itemPk(i))?.finding?.waits));
  const score = $derived(M?.items.map(readinessScore).find(Boolean) ?? null);
  const title = $derived(M ? (M.ent ? (M.items.length ? `Why does ${M.svc} need attention?` : reading ? `Why does ${M.svc} need attention?` : `Pacto has no open finding for ${M.svc}`) : M.items.length ? (held && worst !== 'err' ? `Why is a release of ${M.svc} held on ${M.label}?` : `Why does ${M.svc} have ${sevPhrase(worst)} on ${M.label}?`) : reading ? `What shows on ${M.label} for ${M.svc}?` : `Pacto has no open finding for ${M.svc} on ${M.label}`) : 'Pacto cannot read this drill');
  // R8-12, RC10: the callers are the served set of the drill's focus (service.callers, or external.callers by an outside
  // system's key), the rows the sentence above them counts, so "no caller Pacto sees" never sits under a sentence naming
  // two callers; a read that fails says unknown
  const CFd = $derived(M?.ent ? (M.ent.kind === 'external' ? fact('external.callers', { object: M.ent.key }) : null) : M?.svc ? fact('service.callers', { object: M.svc }) : null);
  const callers = $derived(callersOf(CFd)?.map((c) => ({ label: c.name, href: detailHref('svc', c.name) })) ?? null);
  const callersErr = $derived(!!CFd && CFd.state !== 'known' && CFd.state !== 'loading');
  // the team asked to fix it: the service's owner, which the neighbourhood's focus node carries when its ref does not
  const owner = $derived(nb?.focusService?.owner || nb?.nodes?.find((n) => n.focus)?.owner || M?.items[0]?.owner || M?.items[0]?.entity?.owner || '');
  // V16: the trail's first part names the page the drill opened on (Delivery, Home), never 'fleet' after coming from Delivery
  const LEVELS: Record<string, { crumb: string; dir?: 'in' | 'out' }> = { fleet: { crumb: 'fleet' }, svc: { crumb: '' }, finding: { crumb: 'the cause', dir: 'in' }, reach: { crumb: 'what it affects', dir: 'out' } };
  const origin = $derived((void nav.hash, SECTION_LABEL[navKey(pathOf())] ?? 'Home'));
  const dp = $derived(((p.get('dp') || 'fleet,svc').split(',').filter((x) => LEVELS[x])));
  const cur = $derived(dp[dp.length - 1] || 'svc');
  const crumbOf = (id: string) => (id === 'svc' ? M?.svc ?? '' : id === 'fleet' ? origin : LEVELS[id].crumb);
  const dpHref = (arr: string[]) => withQ(pathOf(), { dp: arr.join(','), df: '' });
  const dfHref = (i: number) => withQ(pathOf(), { df: String(i) });
  const close = $derived(withQ(pathOf(), { drill: '', dp: '', df: '', dk: '' }));
  // R5-15: the checks open from their drift item wherever the drill opened (a service's runtime strip, its checks, the
  // target itself from the palette): any drill holding a confirmed drift with checks to read is a runtime drill
  const runtime = $derived(finds.length > 0 && (M?.dim === 'runtime' || (!!M?.ent && M.items.some((i) => i.category === 'non-compliant'))));
  // R7-13 (RC21): the one count the node, the lede and the cause list show (drillFig)
  // R8-12: it counts the rows the drawing draws (one per distinct finding), and each row's label is the word it counted
  // the drill's one figure is held here: the rows it draws (one per distinct finding, or per conformance check), counted
  // by class from the same classification the drawing labels them with
  const tally = $derived(DRILL_TALLY.map((k) => (key ? fact(k, { object: key }) : null)));
  const fig = $derived.by(() => {
    if (!M) return null;
    const items = runtime ? M.items : distinctFindings(M.items).map((x) => x.it), rows = drillRows(items, finds, runtime);
    return { rows, said: drillSaid(tally, rows, runtime) };
  });  // the drill reads beside its findings (who calls it, its Stages, the fleet's domains): any on its way keeps it busy
  const dbusy = $derived(busy || nbR.loading || stR.loading || domsR.loading);

  const sel = $derived(M?.items.length ? M.items[runtime ? 0 : Math.min(df, M.items.length - 1)] : null);
  // a runtime drill's selected check is the cause the card explains
  const selFind = $derived(runtime ? finds[Math.min(df, finds.length - 1)] : undefined);
  const ev = $derived(sel ? causeOf(sel, nb?.edges ?? []).evidence : null);
  const node = (r: { label: string; href?: string; owner?: string }, edge: FocusNode['edge'], tone = 'none'): FocusNode => ({ label: r.label, sub: r.owner ? `owner ${r.owner}` : undefined, href: r.href, tone, edge });
  const spec = $derived.by((): FocusSpec | null => {
    if (!M) return null;
    const ENT: Record<string, string> = { external: 'ext', source: 'src', repository: 'src', offering: 'off' };
    const center = M.ent ? { label: M.svc, sub: `${M.ent.kind}: ${fig!.said}`, tone: worst, href: M.ent.kind === 'repository' ? '#/sources/repositories' : detailHref(ENT[M.ent.kind] ?? 'src', M.ent.key) } : { label: M.svc, sub: score ? `${M.label}: ${score[0]} of ${score[1]}` : M.items.length ? `${fig!.said} on ${M.label}` : `${M.label}: ${partial ? 'unknown' : 'no open finding'}`, tone: worst, href: detailHref('svc', M.svc) };
    if (cur === 'fleet') return { center: { label: 'Fleet', sub: fleet ? factSaid(fact('findings.error', homeScope())) : 'Home shows every error', href: fleet ? undefined : '#/', tone: 'accent' }, rt: 'Where the problem is', right: [{ label: M.svc, sub: M.label, tone: worst, drill: 'svc', edge: { label: 'has a problem', tone: worst } }] };
    // the checks story: Show impact is who calls it; the service level names its owner and the failing checks
    if (cur === 'reach') return { center: { ...center, sub: M.items[0]?.summary || center.sub }, rt: 'Reaches', left: [], right: (callers?.length ? callers.slice(0, 7).map((c) => node(c, { label: 'calls it' })) : [{ label: !callers ? (callersErr ? 'callers unknown' : 'reading who calls it') : 'no caller', sub: !callers ? (callersErr ? 'Pacto could not read who calls it' : 'Pacto is reading who calls it') : 'nothing Pacto sees calls it', tone: 'unknown' }] as FocusNode[]).concat(stErr ? [{ label: 'Stages unknown', sub: 'Pacto could not read its delivery', tone: 'unknown', edge: { label: 'unknown', style: 'dash' } }] : (stages ?? []).slice(0, 4).map((st) => ({ label: st.label, sub: st.sub, tone: 'none', href: st.href, edge: { label: 'delivers it' } }))) };
    const ownedBy: FocusNode = owner ? { label: teamKey(owner), sub: 'team', tone: 'none', href: teamHref(owner), edge: { label: 'owns' } } : { label: 'Owner not declared', sub: 'its contract names no owner to ask', tone: 'unknown', edge: { label: 'unowned', style: 'dash' } };
    // R13-16 (RC21): the column groups its rows by verdict (byVerdict), each group labelled, never one "Failing checks"
    // column holding a warning and a can't tell
    return { center, lt: 'Owned by', rt: runtime ? 'Checks' : 'Findings', left: [ownedBy], right: byVerdict(runtime ? finds.map((f, i) => ({ label: f.message || human(f.code), sub: `${human(f.code)} in ${f.env}`, tone: fig!.rows[i].cls, href: dfHref(i), mark: true, muted: i !== Math.min(df, finds.length - 1), edge: { label: fig!.rows[i].word, tone: fig!.rows[i].cls } })) : distinctFindings(M.items).map(({ it, i }, j) => { const r = fig!.rows[j]; return { label: findingName(it), sub: [restates(findingName(it), human(it.code || it.check || '')) ? '' : human(it.code || it.check || ''), it.entity?.environment ? `in ${it.entity.environment}` : ''].filter(Boolean).join(' · ') || undefined, tone: r.cls === 'ok' ? 'none' : r.cls, href: dfHref(i), mark: true, muted: M.items.length > 1 && i !== Math.min(df, M.items.length - 1), edge: { label: held && r.cls === 'warn' ? 'Holds a release' : r.word, tone: r.cls === 'ok' ? 'none' : r.cls } }; }), (_n, j) => fig!.rows[j].cls) }; // the same finding on two resources is one box (cold test 3, C9)
  });
  const hub = $derived(dp.includes('svc') ? dp.slice(0, dp.indexOf('svc') + 1) : ['fleet', 'svc']);
  const zin = $derived(cur === 'fleet' ? dp.concat('svc') : cur === 'svc' ? dp.concat('finding') : dp);
  // renderDrill: the page behind is inert while the drill is open, so its controls leave the tab order and
  // the accessibility tree; the drill lives outside #shell-wrap (on body) to stay usable; a dialog it opens (Fix)
  // makes the drill inert in turn, so only the top dialog is in the tab order and the accessibility tree
  $effect(() => { document.body.classList.toggle('drilling', !!key); ui.drill = !!key; return () => { document.body.classList.remove('drilling'); ui.drill = false; }; });
  const onBody = (n: HTMLElement) => { document.body.append(n); return { destroy: () => n.remove() }; };
  let h2 = $state<HTMLElement>();
  $effect(() => { void cur; void key; h2?.focus(); });
  $effect(() => { if (!key) full = false; });
  // V16: Escape steps back one level until the level the drill opened at, then closes, as its footer says
  let start = $state(0), openedOn = '';
  $effect(() => { if (key && key !== openedOn) { openedOn = key; start = Math.max(2, dp.length); } else if (!key) openedOn = ''; });
  const esc = (e: KeyboardEvent) => { if (e.key === 'Escape' && key && ui.dialog == null) { e.preventDefault(); location.hash = dp.length > start ? dpHref(dp.slice(0, -1)) : close; } };
</script>

<svelte:window onkeydown={esc} />
<div id="drill-root" use:onBody inert={ui.dialog != null}>{#if key}<div class="drill-scrim" aria-hidden="true"></div><div class="drill" class:full role="dialog" aria-modal="true" aria-label="Drill: {title}" aria-busy={dbusy ? 'true' : undefined}>
   <div class="drill-head"><nav class="dcrumb" aria-label="Drill path">{#each dp as id, i (id)}{#if i}<span class="sep" aria-hidden="true">›</span>{/if}{#if i === dp.length - 1}<span aria-current="page">{crumbOf(id)}</span>{:else}<a href={dpHref(dp.slice(0, i + 1))}>{crumbOf(id)}</a>{/if}{/each}</nav>
    <span class="dact">{#if M}<a class="btn {LEVELS[cur].dir === 'out' ? '' : 'on'}" href={dpHref(hub.concat('finding'))} title="The contract field, change, evidence or cluster it comes from">The cause</a><a class="btn {LEVELS[cur].dir === 'out' ? 'on' : ''}" href={dpHref(hub.concat('reach'))} title="Consumers, Stages, environments and owners it reaches">Show impact</a>{/if}
    <span class="zbtn"><a class="btn" href={dp.length > 1 ? dpHref(dp.slice(0, -1)) : close} aria-label="Step back">−</a><a class="btn" href={dpHref(zin)} aria-label="Zoom in">+</a></span>
    <button type="button" class="btn drill-fs" aria-pressed={full} onclick={() => (full = !full)}>Full screen</button>
    <a class="icon-btn" href={close} aria-label="Close the drill">✕</a></span></div>
   <div class="drill-body"><div class="dstage"><h2 class="dq" tabindex="-1" bind:this={h2}>{title}</h2>
    <!-- a read still on its way draws through the one loading state (kit/Waiting), naming what it reads -->{#if M && dbusy}<Waiting say={reading ? `Reading the findings of ${M.svc}…` : `Reading what is around ${M.svc}…`} />{/if}
    {#if !M}<p class="lede">The drill key {key} names no service and dimension Pacto knows. <a href={close}>Close the drill</a>.</p>
    {:else if cur === 'finding'}<p class="lede">{M.items.length ? `${fig!.said}, each with its cause, its evidence and the next step.` : reading ? '' : `Pacto reads no open finding here${partial ? '; a source that does not answer stays unknown' : ''}.`}</p>{#if M.items.length}<div class="dcauses">{#if runtime}{#each finds as f, i (i)}<DrillCause it={M.items[0]} {owner} ownerSaid={i === 0} find={f} edges={nb?.edges ?? []} {callers} {nbErr} {asOf} {partial} impactHref={dpHref(hub.concat('reach'))} kind={M.ent?.kind} />{/each}{:else}{#each M.items as it, i (i)}<DrillCause {it} {owner} ownerSaid={i === 0 || !(sameOwner(M.items[i - 1].owner, it.owner) || (!M.items[i - 1].owner && !it.owner))} checks={finds} edges={nb?.edges ?? []} {callers} {nbErr} {asOf} {partial} impactHref={dpHref(hub.concat('reach'))} kind={M.ent?.kind} />{/each}{/if}</div>{/if}
    {:else if cur === 'svc'}<p class="lede">{runtime ? `${fig!.said}.${finds.length > 1 ? ' The first one\'s cause is open; select another check to open its own.' : ''}` : M.items.length ? `${fig!.said}.${M.items.length > 1 ? ' The worst one\'s cause is open; select another to open its own.' : ''}` : reading ? '' : `Pacto reads no open finding${partial ? '; a source that does not answer stays unknown' : ''}.`}{#if nbErr}{' '}Pacto could not read who calls it, so its callers are unknown.{/if}</p>
     <div class="dgrid"><div class="dfig">{#if spec}<Focus {spec} {dp} fit />{/if}{#if ev}<Focus spec={ev} fit />{/if}</div>{#if sel}<DrillCause it={sel} {owner} checks={finds} edges={nb?.edges ?? []} {callers} nbErr={callersErr} find={selFind} {asOf} {partial} impactHref={dpHref(hub.concat('reach'))} kind={M.ent?.kind} drawEvidence={false} />{/if}</div>
    {:else}<p class="lede">{#if cur === 'reach'}{`${factSaid(fact('service.callers', { object: M.svc }))} ${agree(((f) => (f.state === 'known' ? f.total : null))(fact('service.callers', { object: M.svc })), 'calls', 'call')} ${M.svc}${nb?.truncated ? ' (more than shown)' : ''}${stErr ? '; its Stages are unknown' : stages?.length ? `; ${factSaid(fact('service.stages', { object: M.svc }))} ${agree(((f) => (f.state === 'known' ? f.total : null))(fact('service.stages', { object: M.svc })), 'delivers', 'deliver')} it` : stages ? '; Pacto sees no Stage of it' : ''}.`}{:else}{domHi ? `The problem sits in the ${doms?.find((d) => d.key === domHi)?.name ?? domHi} domain. Each disc is a domain sized by its services; ✕ counts its services in error.` : 'Select the service to zoom in.'}{/if}{#if nbErr}{' '}Pacto could not read who calls it, so its callers are unknown.{/if}</p>{#if cur === 'fleet' && doms?.length}<div class="bubs">{#each doms as b (b.key)}{@const hi = b.key === domHi}{#snippet inner()}<span class="disc" style="--s:{(40 + Math.sqrt(b.n / bubMax) * 70).toFixed(0)}px">{compact(b.n)}</span><span class="cn">{b.name}</span>{@const E = fact('services.error', { domain: b.key })}{#if E.state === 'known' && E.total}<span class="pill e" {...factAttrs(E)}>✕ {fmt(E.total)}</span>{/if}{#if hi}<span class="here">the problem is here</span>{/if}{/snippet}{#if hi}<a class="bub hi" href={dpHref(dp.concat('svc'))}>{@render inner()}</a>{:else}<span class="bub">{@render inner()}</span>{/if}{/each}</div>{/if}{#if spec && !(cur === 'fleet' && doms?.length)}<Focus {spec} {dp} fit />{/if}{/if}
    <p class="more dhint">Select a finding to open its cause. + and − move one level; Escape steps back one level to where you opened it, then closes.</p></div></div></div>{/if}</div>
