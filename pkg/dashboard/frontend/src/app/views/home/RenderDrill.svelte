<script lang="ts">
  // The mockup's renderDrill()/drillModel(): ?drill=checks:<service>:<dimension> opens the drill over the page. Levels
  // are the drill path (dp): the fleet, the service in context (its callers on the left, its failing findings on the
  // right), then Explain cause (each finding's reason, check, code and next step from fleet-attention) or Show impact (who
  // calls it and who owns it, from fleet-neighborhood). A drill key Pacto cannot match says so; it never invents a cause.
  import Focus, { type FocusNode, type FocusSpec } from '../../kit/Focus.svelte';
  import { withQ, pathOf, G, plural, asOfText, compact } from '../../kit/kit.ts';
  import { svcLink } from '../../kit/selection.ts';
  import { drillItems, drillNeighborhood, drillAttention, drillFindings, drillDomains, drillStages, type DrillFinding } from '../../data/api/home.ts';
  import { nav, ui } from '../../ui.svelte.ts';
  import type { ProductAttentionList, ProductNeighborhood } from '../../../lib/api.ts';
  type Item = NonNullable<ProductAttentionList['items']>[number];
  // Home passes the fleet's attention list; any other page leaves it out and the drill reads its service's findings
  let { items: fleet }: { items?: Item[] } = $props();

  const p = $derived((nav.hash, new URLSearchParams(location.hash.split('?')[1] || '')));
  const key = $derived(p.get('drill') || '');
  // the service's own findings once read; until then (or if the read fails) the page's
  let own = $state<{ svc: string; items: Item[] } | null>(null);
  let finds = $state<DrillFinding[]>([]);
  const svc0 = $derived(key.split(':')[1] || '');
  $effect(() => {
    const s = svc0;
    own = null; finds = [];
    if (s) drillAttention(s).then(async (r) => { if (svc0 !== s) return; own = { svc: s, items: r.items ?? [] }; const f = await drillFindings(own.items); if (svc0 === s) finds = f; }).catch(() => {});
  });
  const items = $derived(own?.svc === svc0 ? own.items : (fleet ?? []));
  const M = $derived(key ? drillItems(key, items) : null);
  const FT: Record<string, string> = { error: 'err', warning: 'warn' };
  let nb = $state<ProductNeighborhood | null>(null);
  let nbErr = $state(false);
  $effect(() => {
    const s = M?.svc;
    nb = null; nbErr = false;
    if (s) drillNeighborhood(s).then((r) => { if (M?.svc === s) nb = r; }).catch(() => (nbErr = true));
  });

  // the fleet level's domains and Show impact's Stages; a read that fails says unknown, never none
  type Dom = { key: string; name: string; n: number; err: number };
  let doms = $state<Dom[] | null>(null);
  let stages = $state<{ label: string; sub: string; href: string }[] | null>(null);
  let stErr = $state(false);
  $effect(() => { if (key) drillDomains().then((a) => (doms = (a.groups ?? []).filter((g) => g.kind !== 'external' && g.services > 0).map((g) => ({ key: g.key, name: g.label || g.key, n: g.services, err: g.attention.errors })))).catch(() => (doms = [])); });
  $effect(() => {
    const s = M?.svc;
    stages = null; stErr = false;
    if (s) drillStages(s).then((r) => { if (M?.svc === s) stages = (r.environments ?? []).filter((e) => e.service === s).map((e) => ({ label: `Stage ${e.namespace}/${e.stage}`, sub: [e.environment, e.version].filter(Boolean).join(' · '), href: `#/stages/${encodeURIComponent(s)}/${encodeURIComponent(e.environment)}` })); }).catch(() => (stErr = true));
  });
  const domHi = $derived(nb?.focusService ? (nb.focusService.businessDomain || (nb.focusService.businessDomainUnknown ? '(unknown)' : '(none)')) : '');
  const bubMax = $derived(Math.max(1, ...(doms ?? []).map((d) => d.n)));
  const TONE: Record<string, string> = { error: 'err', warning: 'warn', info: 'unknown' };
  const worst = $derived(M?.items.some((i) => i.severity === 'error') ? 'err' : M?.items.length ? 'warn' : 'unknown');
  const title = $derived(M ? (M.items.length ? `Why does ${M.svc} show ${G[worst]} on ${M.label}?` : `Pacto has no open finding for ${M.svc} on ${M.label}`) : 'Pacto cannot read this drill');
  const callers = $derived((nb?.edges ?? []).filter((e) => e.to?.label === M?.svc && e.relation === 'dependency').map((e) => e.from));
  const owner = $derived(nb?.focusService?.owner || M?.items[0]?.entity?.owner || '');
  const LEVELS: Record<string, { crumb: string; dir?: 'in' | 'out' }> = { fleet: { crumb: 'fleet' }, svc: { crumb: '' }, finding: { crumb: 'the cause', dir: 'in' }, reach: { crumb: 'what it affects', dir: 'out' } };
  const dp = $derived(((p.get('dp') || 'fleet,svc').split(',').filter((x) => LEVELS[x])));
  const cur = $derived(dp[dp.length - 1] || 'svc');
  const crumbOf = (id: string) => (id === 'svc' ? M?.svc ?? '' : LEVELS[id].crumb);
  const dpHref = (arr: string[]) => withQ(pathOf(), { dp: arr.join(',') });
  const close = $derived(withQ(pathOf(), { drill: '', dp: '' }));
  const node = (r: { label: string; href?: string; owner?: string }, edge: FocusNode['edge'], tone = 'none'): FocusNode => ({ label: r.label, sub: r.owner ? `owner ${r.owner}` : undefined, href: svcLink({ name: r.label }), tone, edge });
  const spec = $derived.by((): FocusSpec | null => {
    if (!M) return null;
    const center = { label: M.svc, sub: `${M.label}: ${M.items.length ? 'no' : 'unknown'}`, tone: worst, href: svcLink({ name: M.svc }) };
    if (cur === 'fleet') return { center: { label: 'Fleet', sub: fleet ? plural(items.filter((i) => i.severity === 'error').length, 'error') : 'Home shows every error', href: fleet ? undefined : '#/', tone: 'accent' }, rt: 'Where the problem is', right: [{ label: M.svc, sub: M.label, tone: worst, drill: 'svc', edge: { label: 'needs someone', tone: worst } }] };
    // the mockup's checks story: Show impact is who calls it; the service level names its owner and the failing checks
    if (cur === 'reach') return { center: { ...center, sub: M.items[0]?.summary || center.sub }, rt: 'Reaches', left: [], right: (callers.length ? callers.slice(0, 7).map((c) => node(c, { label: 'calls it' })) : [{ label: nbErr ? 'callers unknown' : 'no caller', sub: nbErr ? 'Pacto could not read who calls it' : 'nothing Pacto sees calls it', tone: 'unknown' }] as FocusNode[]).concat(stErr ? [{ label: 'Stages unknown', sub: 'Pacto could not read its delivery', tone: 'unknown', edge: { label: 'unknown', style: 'dash' } }] : (stages ?? []).slice(0, 4).map((st) => ({ label: st.label, sub: st.sub, tone: 'none', href: st.href, edge: { label: 'delivers it' } }))) };
    const ownedBy: FocusNode = owner ? { label: owner, sub: 'team', tone: 'none', href: `#/owners/${encodeURIComponent(owner)}`, edge: { label: 'owns' } } : { label: 'no owner', sub: 'nobody is asked to fix it', tone: 'unknown', edge: { label: 'unowned', style: 'dash' } };
    return { center, lt: 'Owned by', rt: M.dim === 'runtime' ? 'Failing checks' : 'Failing', left: [ownedBy], right: M.dim === 'runtime' && finds.length ? finds.map((f) => ({ label: `${f.code} in ${f.env}`, sub: f.message, tone: FT[f.severity] ?? 'warn', drill: 'finding', mark: true, edge: { label: f.path || f.severity, tone: FT[f.severity] ?? 'warn' } })) : M.items.map((it) => ({ label: it.code || it.check || it.label, sub: it.summary, tone: TONE[it.severity], drill: 'finding', mark: true, edge: { label: it.entity?.environment ? `in ${it.entity.environment}` : it.severity, tone: TONE[it.severity] } })) };
  });
  const hub = $derived(dp.includes('svc') ? dp.slice(0, dp.indexOf('svc') + 1) : ['fleet', 'svc']);
  const zin = $derived(cur === 'fleet' ? dp.concat('svc') : cur === 'svc' ? dp.concat('finding') : dp);
  // the mockup's renderDrill: the page behind is inert while the drill is open, so its controls leave the tab order and
  // the accessibility tree; the drill lives outside #shell-wrap (on body) to stay usable
  $effect(() => { document.body.classList.toggle('drilling', !!key); ui.drill = !!key; return () => { document.body.classList.remove('drilling'); ui.drill = false; }; });
  const onBody = (n: HTMLElement) => { document.body.append(n); return { destroy: () => n.remove() }; };
  let h2 = $state<HTMLElement>();
  $effect(() => { void cur; void key; h2?.focus(); });
  const esc = (e: KeyboardEvent) => { if (e.key === 'Escape' && key) { e.preventDefault(); location.hash = dp.length > 2 ? dpHref(dp.slice(0, -1)) : close; } };
</script>

<svelte:window onkeydown={esc} />
<div id="drill-root" use:onBody>{#if key}<div class="drill" role="dialog" aria-modal="true" aria-label="Drill: {title}">
   <div class="drill-head"><nav class="dcrumb" aria-label="Drill path">{#each dp as id, i (id)}{#if i}<span class="sep" aria-hidden="true">›</span>{/if}{#if i === dp.length - 1}<span aria-current="page">{crumbOf(id)}</span>{:else}<a href={dpHref(dp.slice(0, i + 1))}>{crumbOf(id)}</a>{/if}{/each}</nav>
    <span class="dact">{#if M}<a class="btn {LEVELS[cur].dir === 'out' ? '' : 'on'}" href={dpHref(hub.concat('finding'))} title="The contract field, change, evidence or cluster it comes from">Explain cause</a><a class="btn {LEVELS[cur].dir === 'out' ? 'on' : ''}" href={dpHref(hub.concat('reach'))} title="Consumers, Stages, environments and owners it reaches">Show impact</a>{/if}
    <span class="zbtn"><a class="btn" href={dp.length > 1 ? dpHref(dp.slice(0, -1)) : close} aria-label="Step back">−</a><a class="btn" href={dpHref(zin)} aria-label="Zoom in">+</a></span>
    <a class="icon-btn" href={close} aria-label="Close the drill">✕</a></span></div>
   <div class="drill-body"><div class="dstage"><h2 class="dq" tabindex="-1" bind:this={h2}>{title}</h2>
    {#if !M}<p class="lede">The drill key {key} names no service and dimension Pacto knows. <a href={close}>Close the drill</a>.</p>
    {:else if cur === 'finding'}<p class="lede">{M.items.length ? `${M.items.length} finding${M.items.length === 1 ? '' : 's'}, each with its reason and the next step.` : 'Pacto reads no open finding here; a source that does not answer stays unknown.'}</p><div class="origin">{#each finds as f, i (i)}<dl class="kvg"><dt>Check</dt><dd><b>{f.code}</b> in {f.env}</dd>{#if f.path}<dt>Contract path</dt><dd class="mono">{f.path}</dd>{/if}<dt>Observed</dt><dd>{f.message}</dd><dt>Observed by</dt><dd>{f.by || 'unknown'}{#if f.at}, as of {asOfText(f.at)}{/if}</dd></dl>{/each}<ol class="trace">{#each M.items as it, i (i)}<li class="cur"><b>{it.code || it.check || it.label}</b>{#if it.entity?.environment} in {it.entity.environment}{/if}: {it.reason || it.summary}{#if it.source} <span class="more">· seen by {it.source}</span>{/if}{#if it.nextStep}<br><span class="more">Next: {it.nextStep}</span>{/if}</li>{/each}</ol></div>
    {:else}<p class="lede">{cur === 'reach' ? `${plural(callers.length, 'service')} call${callers.length === 1 ? 's' : ''} ${M.svc}${nb?.truncated ? ' (more than shown)' : ''}${stErr ? '; its Stages are unknown' : stages?.length ? `; ${plural(stages.length, 'Stage')} deliver${stages.length === 1 ? 's' : ''} it` : stages ? '; Pacto sees no Stage of it' : ''}.` : cur === 'fleet' ? (domHi ? `The problem sits in the ${doms?.find((d) => d.key === domHi)?.name ?? domHi} domain. Each disc is a domain sized by its services; ✕ counts its errors.` : 'Select the service to zoom in.') : M.dim === 'runtime' && finds.length ? `${plural(finds.length, 'conformance check')} fail${finds.length === 1 ? 's' : ''}. Select a check to see the contract path, the observed value and who observed it.` : M.items.length ? `${plural(M.items.length, 'finding')} fail${M.items.length === 1 ? 's' : ''}. Select ${M.items.length === 1 ? 'it' : 'one'} to see its reason.` : 'No finding is open.'}{#if nbErr} Pacto could not read who calls it, so its callers are unknown.{/if}</p>{#if cur === 'fleet' && doms?.length}<div class="bubs">{#each doms as b (b.key)}{@const hi = b.key === domHi}{#snippet inner()}<span class="disc" style="--s:{(40 + Math.sqrt(b.n / bubMax) * 70).toFixed(0)}px">{compact(b.n)}</span><span class="cn">{b.name}</span>{#if b.err}<span class="pill e">✕ {b.err}</span>{/if}{#if hi}<span class="here">the problem is here</span>{/if}{/snippet}{#if hi}<a class="bub hi" href={dpHref(dp.concat('svc'))}>{@render inner()}</a>{:else}<span class="bub">{@render inner()}</span>{/if}{/each}</div>{/if}{#if spec && !(cur === 'fleet' && doms?.length)}<Focus {spec} {dp} />{/if}{/if}
    <p class="more dhint">Select a highlighted node to zoom in. + and − move one level; Escape steps back to where you started, then closes.</p></div></div></div>{/if}</div>
