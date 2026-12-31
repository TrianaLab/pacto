<script lang="ts">
  import { untrack } from 'svelte';
  import { atHomeOf } from '../../data/facts.registry.ts';
  import { clusterJoinHref, DOOR_TITLE } from '../../kit/doors.ts';
  import Identifier from '../../kit/Identifier.svelte';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { fact, factSaid, factMore } from '../../data/facts.registry.ts';
import { clusterPending } from '../../data/facts.ts';
  import { actorShort, loadCluster, type Aud, reasonWords, srcGap, foundClusters, clusterMembers, crossplaneBare, foundOf } from '../../data/ax/reads.ts';
  // srcHub(): one page around one diagram, Pacto in the middle and what it reads or applies around it, by
  // role. A node is a kind of source; one click zooms to its instances. Every state is the snapshot's: a kind no read
  // answers is not connected and an unreachable one is Unknown as of its last read. Touched by Pacto lists the objects
  // Pacto manages, adopts, wraps or observes (TouchedLens). The Provisioning card lists the producers Pacto installs (Producers).
  // Approve signs the join approval as you (POST fleet-cluster-approve), under the key you checked; a host that signs
  // nothing as you answers PersonSigningUnavailable and the command to run instead.
  import Tabs from '../../kit/Tabs.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import ViewSettings from '../arrives/ViewSettings.svelte';
  import { doorOf, PLATFORM_PARTS } from '../../kit/vocab.ts';
  import PageHeader from '../../PageHeader.svelte';
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Sw from '../../kit/Sw.svelte';
  import TouchedLens from './TouchedLens.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import { sourceDel, sourceOf, sourceEditHref, joinDoor } from './ops.ts';
  import Act from '../../kit/Act.svelte';
  import { objRef, may, when } from '../../kit/acting.ts';
  import WhoCan from '../../kit/WhoCan.svelte';
  // home: approve-joined-member (W5 P2, #706 C2: a joined member's re-approval and removal are offered on the platform's
  // Clusters part, its one owner surface; its cluster page links here)
  import MemberActs from './MemberActs.svelte';
  import { envHref } from '../../kit/kit.ts';
  import AuditSection from '../../kit/AuditSection.svelte';
  import type { CodeSpec } from '../../ui.svelte.ts';
  import { nav } from '../../ui.svelte.ts';
  import { withQ, detailHref, plural, fmt } from '../../kit/kit.ts';
  import { zoomUnder, zoomOutKey, SRC_GROUPS, srcModel, srcSt, ago, type SrcKind } from './ops.ts';
  import { figAttrs } from '../../data/figures.ts';
  import PagedList from '../../kit/PagedList.svelte';
  import { clusterRows, sourceAnswers, memberPending } from '../../data/sources.ts';
  import SrcRepos from './SrcRepos.svelte';
  import type { readSources, readEvidence } from '../../data/api/ops.ts';
  import type { Route } from '../../router.ts';

  // the producers' declarations, once the Crossplane panel reads them: the header's Code button shows them
  // set: the settings page's reads, for the switches of Pacto's own reads (the integrations group) that live here (D13)
  let { src, route, set = null }: { src: Awaited<ReturnType<typeof readSources>> & { evidence?: Awaited<ReturnType<typeof readEvidence>> }; route: Route; set?: Record<string, any> | null } = $props();
  const wq = $derived.by(() => { void route; return (b: string, o: Record<string, string>) => withQ(b, o); });
  const p = $derived(route.query);
  // the tabs (#600 M16 phase 11): Sources | Clusters | Repositories | Touched by Pacto, by address (#/build/path/clusters)
  const lens = $derived((['touched', 'clusters', 'repositories'] as const).find((t) => p.get('lens') === t || route.seg[3] === t || route.seg[2] === t) ?? 'sources');
  const f = $derived((p.get('focus') || '').startsWith('src:') ? p.get('focus')!.slice(4) : '');
  const K = $derived(srcModel(src));
  // the zoom's instance list: six rows, then a search narrows the rest
  let iq = $state('');
  $effect(() => { void f; iq = ''; });
  const instHits = (k: SrcKind) => { const q = iq.trim().toLowerCase(); return q ? k.I.filter((x) => `${x.n} ${x.ep} ${x.scope.join(' ')}`.toLowerCase().includes(q)) : k.I; };
  const editOf = (id: string) => { const o = sourceOf(src, id); return o ? sourceEditHref(o.s) : ''; };
  const delOf = (id: string) => sourceDel(id, sourceOf(src, id)?.s.kind);
  const byId = $derived(Object.fromEntries(K.map((k) => [k.id, k])));
  // R8-01 (RC12): the Sources tab, the core node and Home count source instances from one selector; the Clusters tab,
  // its heading, its list, the Kubernetes card and the found banner count clusters from another
  // the data sources Pacto reads and those that answered: the served sources.fleet and sources.connected
  const SF = $derived(fact('sources.fleet', {})), SC = $derived(fact('sources.connected', {}));
  const CL = $derived(src.clusters);
  const members = $derived(clusterMembers(CL));
  const clName = (c: { name?: string; uid: string }) => c.name || c.uid;
  // a member reads live only while its channel to the hub is up (the fleet's cluster link); a fresh snapshot alone is not
  const chan = (uid: string) => (src.providers.meta.clusters ?? []).find((x) => x.id === uid)?.link?.channel;
  const clSub = (c: (typeof members)[number]) => (clusterPending(c) ? 'pending approval' : !sourceAnswers(c) ? `member · ${c.status || 'Unknown'}` : chan(c.uid) === 'live' ? 'member · live' : 'member · no live channel');
  // an old ?approve=<name> link opens that member's page (R4-33), which links to its lifecycle here (Clusters) or where it joins
  $effect(() => { const a = p.get('approve'); if (a) location.replace(detailHref('cl', a)); });
  const cands = $derived(foundClusters(CL));
  // W35 RC37: each found cluster once, with its one home and verb (data/api/sources.ts foundOf)
  const found = $derived(foundOf(CL));
  // R4-08/R4-33 (RC37): the Clusters tab lists and counts every cluster once, found ones too, from one selector
  // the list draws the one clusters read's rows; every figure of it is the server's (pkg/facts clusters.listed and its
  // parts, over the same read), never a count of the rows here
  const CR = $derived(clusterRows(CL, (n) => detailHref('cl', n)));
  // the Clusters tab, its heading, the Kubernetes card and the found banner read the served clusters.* facts (pkg/facts, over
  // the one clusters read, classified once on the server); CR is only the rows the list draws
  const CF = $derived(CL ? { all: fact('clusters.listed'), pending: fact('clusters.pending'), found: fact('clusters.found'), joined: fact('clusters.joined') } : null);
  const foundCL = $derived((CR ?? []).filter((r) => r.kind === 'found'));
  // the cluster parts said only when every one is known (a part read or unknown is never a 0)
  const CK = $derived(CF && CF.all.state === 'known' && CF.pending.state === 'known' && CF.found.state === 'known' && CF.joined.state === 'known' ? { pending: CF.pending, found: CF.found, joined: CF.joined } : null);
  const clParts = $derived(CK ? [`${factSaid(CK.joined)} joined`, CK.pending.total ? `${factSaid(CK.pending)} pending approval` : '', CK.found.total ? `${factSaid(CK.found)} found and not joined yet` : ''].filter(Boolean) : []);
  // the map's node says the clusters' state in words; how many of each is Clusters' figure (one figure, one place)
  const K8 = $derived(CK ? { word: CK.pending.total ? 'some pending approval' : CK.found.total ? 'some found, not connected' : 'every one joined', tone: CK.pending.total > 0 ? 'warn' : CK.joined.total > 0 ? 'ok' : 'unknown' } : null);
  // a kind's instances in one line, its worst state and its newest read (the cards of the map), held by this page
  // the states a kind's instances are in, in words (no figure: Pacto serves no count of a kind's instances, so the card says
  // which states it holds and lists the instances themselves)
  const has = (k: SrcKind, ...st: string[]) => k.I.some((x) => st.includes(x.st));
  const agg = (k: SrcKind) => {
    // R17-02 (one status per object): a kind whose instances are in several states says its worst one and that it holds
    // for some of them, never a list of states that reads as one card with several statuses ("installed · missing",
    // "connected · partial · Unknown")
    const states = ([['ok', 'connected'], ['partial', 'partial'], ['unknown', 'Unknown'], ['none|found', 'not connected']] as const).filter(([st]) => has(k, ...st.split('|')));
    const mixed = states.length > 1;
    const words: [boolean, string][] = k.pc
      ? [[has(k, 'none'), has(k, 'ok', 'partial', 'unknown') ? 'missing on some clusters' : 'missing'], [!has(k, 'none') && has(k, 'ok', 'partial', 'unknown'), 'installed']]
      : [[states.length > 0, mixed ? `${(states.find(([st]) => st === 'partial') ?? states.find(([st]) => st === 'unknown') ?? states.find(([st]) => st !== 'ok') ?? states[0])[1]} for some` : states[0]?.[1] ?? '']];
    const worst = has(k, 'partial') || (k.pc && has(k, 'none')) ? 'warn' : has(k, 'unknown') ? 'unknown' : has(k, 'ok') ? 'ok' : 'unknown';
    return { n: k.I.length > 0, many: k.I.length > 6, text: words.filter(([v]) => v).map(([, w]) => w).join(' · '), worst, read: k.I.map((x) => x.read).filter((x): x is string => !!x).sort().at(-1) };
  };
  const title = (k: SrcKind) => (k.pc ? `${k.t} · on your clusters` : k.t);
  // R8-13: a long cluster list pages, and a search narrows it (103 clusters drew 6,862 px)
  const CL_PER = 25;
  // R12-19 (RC23): the map draws its first clusters and points to the paged Clusters list for the rest (a large fleet drew
  // about a hundred pending clusters down the page)
  const MAP_CL = 6;
  // ?q= (a cluster page's link to its lifecycle here) starts the search narrowed to that cluster
  let clq = $state(untrack(() => route.query.get('q') ?? ''));
  // a federated installation's name, without the source kind its instance carries
  const fedName = (n: string) => n.replace(/^pacto-installation:/, '');
  const name = (x: string) => (x === 'core' ? 'Pacto' : x.startsWith('cl:') ? x.slice(3) : x.startsWith('fed:') ? x.slice(4) : byId[x]?.t || x);
  // the joined clusters (the hub too) no Crossplane instance Pacto reads covers: where its inspector offers Install it.
  // With no instance read at all, where Crossplane runs is unknown, so no cluster is named
  const xpBare = $derived(crossplaneBare(src));
  const go = (id: string) => (location.hash = withQ('#/build/path/sources', { focus: 'src:' + id, lens: p.get('lens') || '' }));
  const zoomed = $derived(!!f);
  // the touched lens (and its tab) and each cluster card's managed and observed: the served touched.byRelation (pkg/facts,
  // over the same touched read), by relation and cluster id; the hub's card adds the objects whose cluster was not read
  type TN = { n: ReturnType<typeof fact>; m: ReturnType<typeof fact>; o: ReturnType<typeof fact> };
  const tnOf = (uid: string, hub = false): TN => { const at = hub ? `${uid},` : uid; return { n: fact('touched.byRelation', { object: `@${at}` }), m: fact('touched.byRelation', { object: `written@${at}` }), o: fact('touched.byRelation', { object: `observed@${at}` }) }; };
  // a zoomed cluster's Audit log: the events about the services it runs, as its page reads them
  let clAud = $state<Aud | null>(null);
  let clReading = $state(false);
  $effect(() => {
    const n = f.startsWith('cl:') ? f.slice(3) : '';
    clAud = null; clReading = !!n;
    if (n) void loadCluster(n).then((r) => { if (f === 'cl:' + n && 'model' in r && r.model) clAud = r.model.aud; }, () => {}).finally(() => { if (f === 'cl:' + n) clReading = false; });
  });
  // srcLines(): a line from Pacto to each group, drawn after layout and again when the page resizes
  function lines() {
    zoomUnder();
    for (const m of document.querySelectorAll<HTMLElement>('#app .srcmap')) {
      const svg = m.querySelector('.sm-lines'), core = m.querySelector('.sm-core');
      if (!svg || !core) continue;
      const R = m.getBoundingClientRect(), c = core.getBoundingClientRect();
      svg.setAttribute('viewBox', `0 0 ${Math.round(R.width)} ${Math.round(R.height)}`);
      const cx = c.left + c.width / 2 - R.left, cy = c.top + c.height / 2 - R.top;
      svg.replaceChildren(...[...m.querySelectorAll('.sg')].map((g) => { const b = g.getBoundingClientRect(); const l = document.createElementNS('http://www.w3.org/2000/svg', 'line'); l.setAttribute('x1', String(cx)); l.setAttribute('y1', String(cy)); l.setAttribute('x2', String(b.left + b.width / 2 - R.left)); l.setAttribute('y2', String(b.top + b.height / 2 - R.top)); return l; }));
    }
  }
  let focused = '';
  $effect(() => {
    void K; void f;
    requestAnimationFrame(lines);
    // the card's heading takes focus when the card opens or changes, never on a live tick that only brings new data
    if (f && f !== focused) requestAnimationFrame(() => document.querySelector<HTMLElement>('#app #mtc-h')?.focus({ preventScroll: true }));
    focused = f;
    // the Z_RO: the card and the nodes settle after fonts and data, so what the card covers is measured again
    if (typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(() => lines());
    requestAnimationFrame(() => document.querySelectorAll('#app .src-zoom .mt-card, #app .srcmap .src-c, #app .srcmap .src-n, #app .srcmap .sm-core').forEach((x) => ro.observe(x)));
    return () => ro.disconnect();
  });
</script>

{#snippet actions()}<a class="btn primary" href="#/build/path/sources/connect?step=1">Connect a data source</a>{/snippet}
{#snippet node(k: SrcKind)}{@const A = agg(k)}{@const kc = k.id === 'k8s' ? K8 : null}{@const st = kc ? [kc.tone, kc.word] : A.n ? [A.worst, A.text] : srcSt('none')}<button type="button" tabindex={zoomed ? -1 : undefined} class="src-c src-{A.n ? (A.worst === 'warn' ? 'partial' : A.worst) : 'none'}{f === k.id ? ' on' : ''}" data-srcz={k.id} onclick={() => !zoomed && go(k.id)}>{#if kc}<b>Kubernetes clusters</b>{:else}<b>{title(k)}</b>{/if}<span class="src-st"><Sw status={st[0]} word={st[1]} /></span><span class="more">{A.read ? `last read ${ago(A.read)}` : k.g}</span></button>{/snippet}
<!-- R11-10 (RC12): a cluster line names its unit, objects Pacto touches, all three figures served (touched.byRelation by cluster) -->
{#snippet tn(t: TN)}{#if t.n.state === 'known' && t.m.state === 'known' && t.o.state === 'known'}<span class="more" {...figAttrs('touched.byRelation', 'cluster')} data-cl-touched>{#if t.n.total}<FactFig f={t.n} /> Pacto touches: <FactFig f={t.m} bare /> managed · <FactFig f={t.o} bare /> observed{:else}Pacto touches no object here{/if}</span>{:else if t.m.state !== 'known' && t.m.state !== 'loading'}<span class="more">not read by the inventory</span>{/if}{/snippet}
{#snippet grp(gid: string)}{@const G = SRC_GROUPS.find((x) => x[0] === gid)!}<section class="sg sg-{gid}" aria-labelledby="sg-{gid}"><h2 class="h4" id="sg-{gid}">{G[1]}</h2><div class="sg-n">{#each G[2] as id (id)}{#if byId[id]}{@render node(byId[id])}{/if}{/each}{#if gid === 'clu'}{#if CL}<button type="button" tabindex={zoomed ? -1 : undefined} class="src-n src-cl{f === 'cl:' + CL.hub.name ? ' on' : ''}" data-srcz="cl:{CL.hub.name}" onclick={() => !zoomed && go('cl:' + CL.hub.name)}><b>{CL.hub.name || 'hub'}</b><span class="more">control plane</span>{#if lens === 'touched'}{@render tn(tnOf(CL.hub.uid, true))}{/if}</button>{#each members.slice(0, MAP_CL) as c (c.uid)}<button type="button" tabindex={zoomed ? -1 : undefined} class="src-n src-cl{f === 'cl:' + clName(c) ? ' on' : ''}" data-srcz="cl:{clName(c)}" onclick={() => !zoomed && go('cl:' + clName(c))}><b>{clName(c)}</b><span class="more">{clSub(c)}</span>{#if lens === 'touched'}{@render tn(tnOf(c.uid))}{/if}</button>{/each}{#if members.length > MAP_CL}<a class="src-n src-cl" href="#/build/path/clusters" tabindex={zoomed ? -1 : undefined} data-src-more-clusters><b>Every cluster</b><span class="more">the rest, paged and searchable in Clusters</span></a>{/if}{/if}{/if}{#if gid === 'ins'}<!-- each federated installation's state; the Pacto installation node above opens them all -->{#each byId.pacto?.I ?? [] as x (x.n)}{@const ok = x.st === 'ok'}{@const nm = fedName(x.n)}<button type="button" tabindex={zoomed ? -1 : undefined} class="src-n src-fed{ok ? '' : ' unk'}{f === 'fed:' + nm ? ' on' : ''}" data-srcz="fed:{nm}" onclick={() => !zoomed && go('fed:' + nm)}><b>{nm}</b><span class="src-st">{#if ok}<Sw status="ok" word="read-only, federated" />{:else}<Sw status="unknown" word="Unknown · as of {ago(x.read)}" />{/if}</span></button>{/each}{/if}</div></section>{/snippet}
{#snippet map(under: boolean)}<div class="srcmap" id={under ? undefined : 'src-cards'} role="group" aria-label="What Pacto reads and applies, by role" aria-hidden={under ? 'true' : undefined} data-vqa-overlay={under ? '1' : undefined}><div class="sm-col">{#each ['clu', 'dlv', 'prv'] as g (g)}{@render grp(g)}{/each}</div><div class="sm-col sm-mid">{@render grp('reg')}<button type="button" tabindex={zoomed ? -1 : undefined} class="sm-core{f === 'core' ? ' on' : ''}" data-srcz="core" onclick={() => !zoomed && go('core')}><b>Pacto</b><span class="more" {...figAttrs('sources.fleet')} data-fig-value={SF.state === 'known' ? SF.total : undefined}>hub {CL?.hub.name || ''} · reads <FactFig f={SC} bare /> of <FactFig f={SF} /></span></button>{@render grp('ci')}</div><div class="sm-col">{#each ['por', 'inv', 'obs', 'ins'] as g (g)}{@render grp(g)}{/each}</div><svg class="sm-lines" aria-hidden="true"></svg></div>{/snippet}
{#snippet card()}
  <section class="mt-card" aria-labelledby="mtc-h"><a class="btn sm mt-close" href={wq('#/build/path/sources', { focus: '' })} data-mup="1" aria-label="Back to Pacto">← Pacto</a>
    {#if f.startsWith('cl:')}{@const c = members.find((x) => clName(x) === f.slice(3))}{@const hub = !c}
      <h2 class="h4 mt-ch" id="mtc-h" tabindex="-1">{f.slice(3)} <span class="more">{c ? clSub(c) : 'control plane'}</span></h2>
      <dl class="kv">{#if c}<dt>state</dt><dd>{c.state}{c.reason ? `: ${c.reason}` : ''}</dd><dt>last snapshot</dt><dd>{c.snapshotAsOf ? ago(c.snapshotAsOf) : 'Unknown'}</dd><dt>environments</dt><dd>{#each (c.environments ?? []).filter((e) => e.name) as e, i (e.name)}{#if i}, {/if}<a href={envHref(e.name!)}>{e.name}</a>{:else}none advertised{/each}</dd>{#if c.approver}<dt>approved by</dt><dd>{actorShort(c.approver)}</dd>{/if}{:else}<dt>members</dt><dd><a href="#/build/path/clusters">See them in Clusters</a></dd><dt>join requests</dt><dd>{#if CL?.repository}<Identifier full={CL.repository} />{:else}unknown{/if}</dd>{/if}</dl>
      <!-- R4-33 (RC37): a cluster's page is its one home: approve, remove and its services live there; this card links to it -->
      <div class="actions"><a class="btn{clusterPending(c) ? ' primary' : ''}" href={clusterPending(c) ? clusterJoinHref(f.slice(3)) : detailHref('cl', f.slice(3))} data-cluster-home={f.slice(3)}>{clusterPending(c) ? `Approve ${f.slice(3)} where it joins` : `Open ${f.slice(3)}`}</a>{#if !memberPending(c)}<a class="btn" href="#/build/path/clusters/add">Add a cluster</a>{/if}</div>
      {#if hub}<p class="more">The hub runs Pacto itself; it leaves the fleet only when Pacto is uninstalled.</p>{/if}
      {#if clAud}<AuditSection {...clAud} ref="cluster/{f.slice(3)}" fold />{:else if clReading}<p class="more" aria-busy="true">Reading the Audit log…</p>{/if}
    {:else if f.startsWith('fed:')}{@const x = (byId.pacto?.I ?? []).find((y) => fedName(y.n) === f.slice(4))}
      <!-- the child installation card: what the hub reads of it, read-only; what it did not read is Unknown -->
      <h2 class="h4 mt-ch" id="mtc-h" tabindex="-1">{f.slice(4)} <span class="more">child installation, read-only</span></h2>
      {#if x}<dl class="kv"><dt>state</dt><dd><Sw status={x.st === 'ok' ? 'ok' : 'unknown'} word={x.st === 'ok' ? 'read-only, federated' : 'Unknown'} /></dd>{#if x.ep}<dt>endpoint</dt><dd class="mono">{x.ep}</dd>{/if}<dt>last read</dt><dd>{x.read ? ago(x.read) : 'Unknown'}</dd>{#if x.why}<dt>why</dt><dd>{x.why}</dd>{/if}</dl>
      {:else}<p class="more">Pacto reads no installation called {f.slice(4)}.</p>{/if}
      <!-- one card per child installation: Edit and Disconnect replan or delete its own source block, as its row does -->
      {@const ed = x?.src ? editOf(x.src) : ''}<div class="actions">{#if ed}<a class="btn" data-fededit="1" href={ed}>Fix the connection</a>{/if}{#if x?.src}<DelMenu items={[delOf(x.src)]} owner={PLATFORM} />{:else}<a class="btn" href="#/build/path/sources/connect?kind=pacto&step=2">Connect it</a>{/if}</div>
    {:else if f === 'core'}
      <h2 class="h4 mt-ch" id="mtc-h" tabindex="-1">Pacto <span class="more">hub {CL?.hub.name || ''}</span></h2><p class="more">pacto-evidence receives and verifies evidence and keeps nothing itself; the registry stores it attached to each artifact.</p>
    {:else if byId[f]}{@const k = byId[f]}{@const A = agg(k)}
      <h2 class="h4 mt-ch" id="mtc-h" tabindex="-1">{title(k)} <span class="more">{k.g}</span></h2>
      <p class="src-st"><Sw status={A.n ? A.worst : 'unknown'} word={A.text || 'not connected'} />{#if A.read}{' · '}newest read {ago(A.read)}{/if}</p>
        {#if ['argocd', 'flux', 'crossplane', 'backstage', 'cloud'].includes(k.id)}<p class="more" data-srcset={k.id}>Pacto's controller reads it while its switch is on. <a href="#/build/path/sources?open=integrations">Its switch, below</a></p>{/if}
        {#if k.id === 'ci'}<p class="more" data-srcset="ci">A repository writes its CI step with Pacto's CI init command (Ask an agent has it); the publishers Pacto trusts for blocks and producers are Settings values. <a href="#/settings?q=publishers">Trusted publishers in Settings</a></p>{/if}
        {#if k.id === 'oci'}<p class="more">Evidence is stored here, attached to each artifact; pacto-evidence receives and verifies it and keeps nothing itself. <a href="#/audit">Open the audit log</a></p>{/if}
        <h3 class="h4">Instances <span class="more">{k.id === 'k8s' ? 'sources reading the clusters' : 'data sources'}{A.text ? ` · ${A.text}` : ''}</span></h3>
        {#if A.n}{@const H = instHits(k)}{#if A.many}<label class="fld src-q"><span>Find an instance</span><input type="search" data-srcq="1" autocomplete="off" spellcheck="false" aria-describedby="src-qn" bind:value={iq}></label>{/if}<ul class="rows src-insts">{#each H.slice(0, 6) as x, i (x.n + i)}{@const s = srcSt(x.st, x.miss)}<li class="src-i" data-i={i}><span class="t1">{#if x.src}<a href="#/build/path/sources/{encodeURIComponent(x.src)}"><b>{x.n}</b></a>{:else}<b>{x.n}</b>{/if}{#if x.ep}{' '}<span class="mono more">{x.ep}</span>{/if}</span><span class="more"><span title={x.why}>covers {x.scope.join(', ')}</span> · <Sw status={s[0]} word={s[1]} />{#if x.prov}{' · '}{x.prov}{/if}{#if x.read}{' · '}last read {ago(x.read)}{/if}</span>{#if x.src}{@const ed = editOf(x.src)}<span class="actions">{#if ed}<a class="btn sm" href={ed}>Fix</a>{/if}<DelMenu items={[delOf(x.src)]} owner={PLATFORM} sm /></span>{/if}</li>{/each}</ul>{#if A.many}<p class="more" id="src-qn" role="status">{H.length > 6 ? 'More match than these; narrow the search' : iq.trim() ? `Every instance that matches "${iq.trim()}" is listed` : 'Every instance is listed'}</p>{/if}{:else}<p class="more">None connected yet. Connect one and Pacto reads {k.g} from it.</p>{/if}
        <div class="actions"><a class="btn" href="#/build/path/sources/connect?kind={k.id}&step=2">{A.n ? 'Connect another' : 'Connect it'}</a></div>
        <!-- R4-32 (RC26): producers and the clusters they act on have one home, Build > The catalog -->
        {#if k.id === 'crossplane'}<p class="more" data-producers-home>{#if xpBare.length}Crossplane is not seen on {xpBare.join(', ')}. {/if}The producers Crossplane runs, and the clusters and cloud accounts each may act on, live in Build › {DOOR_TITLE.catalog}. <a href="#/build/catalog?open=producers">Open the producers</a></p>{/if}
    {/if}
  </section>
{/snippet}

<svelte:window onresize={lines} onkeydown={(e) => zoomOutKey(e, zoomed)} />
<!-- the second action group: What Pacto found at install sits on its own line -->
<!-- W5 P2 (#706 D13): Data sources and Clusters are parts of Build > The platform, each its own panel over the scene -->
<Crumb parts={[['Build', '#/build'], [doorOf('platform').t, '#/build/path'], [lens === 'clusters' ? PLATFORM_PARTS.clusters : PLATFORM_PARTS.sources]]} level="platform" />
<!-- the Clusters part's figure sits in its header, beside its name (clusters.listed is counted here, its home) -->
{#snippet clFig()}{#if lens === 'clusters' && atHomeOf('clusters.listed', (nav.hash, location.hash || '#/'))}<p class="more" id="scl-h" {...figAttrs('clusters.listed')} data-fig-value={CF?.all.state === 'known' ? CF.all.total : undefined}>{#if CF}<FactFig f={CF.all} />{#if clParts.length > 1}: {clParts.join(', ')}{/if}{:else}unknown{/if}</p>{/if}{/snippet}
<PageHeader title={lens === 'clusters' ? PLATFORM_PARTS.clusters : PLATFORM_PARTS.sources} asOf={src.providers.meta.asOf} purpose={lens === 'clusters' ? undefined : 'Where Pacto reads from, and what it cannot see yet.'} {actions} mid={clFig} />
<!-- the gap summary: what you cannot see without the sources nothing connects, and which did not answer -->
<p class="purpose src-gap" data-src-gap="1">{srcGap(K)}</p>
<PendingDrafts page="#/build/path/sources" />
{#if lens !== 'clusters'}<Tabs items={[['Sources', wq('#/build/path/sources', { lens: '', focus: '' }), null, 'sources'], ['Repositories', wq('#/build/path/sources/repositories', { lens: '', focus: '' }), null, 'repositories'], ['Touched by Pacto', wq('#/build/path/sources', { lens: 'touched', focus: '' }), null, 'touched']]} cur={lens} />{/if}
<!-- one suggestion: the first cluster Pacto found, and the rest counted in Add a cluster's list -->
{#if lens === 'sources' && foundCL.length}{@const r = foundCL[0]}{@const c = cands.find((x) => (x.displayName || x.name) === r.name)}<p class="callout info src-sug"><span>Pacto found cluster {r.name} in {r.source}{c?.reason ? `: ${c.reason}` : ''}.{' '}<a href={wq('#/build/path/clusters', { lens: '', focus: '' })} data-found-list>See it in Clusters</a></span> <Act action={joinDoor(r.name)} class="btn sm" href={r.home} data-found-home="cluster:{r.name}">Join {r.name}</Act></p>{/if}
{#if lens === 'clusters'}<section class="sec" id="src-clusters" aria-label={PLATFORM_PARTS.clusters}><p class="actions"><a class="btn" href="#/build/path/clusters/add">Add a cluster</a></p>{#if when(may({ owner: PLATFORM, verb: 'decide' }), { loading: false, allowed: false, refused: true })}<!-- the rows' Approve share this one reason, never a sentence per row --><p class="more" id="cl-acts-why"><WhoCan owner={PLATFORM} what="approve a member cluster" /></p>{/if}{#if CL && CF && CR}{@const H = clq.trim() ? CR.filter((r) => `${r.name} ${r.source}`.toLowerCase().includes(clq.trim().toLowerCase())) : CR}{#if (CF.all.state === 'known' && CF.all.total > CL_PER) || clq}<label class="fld src-q"><span>Find a cluster</span><input type="search" data-clq="1" autocomplete="off" spellcheck="false" bind:value={clq}></label>{#if clq.trim()}<p class="more" role="status" data-clq-n>{H.length ? 'The clusters below match' : 'none of them match'} "{clq.trim()}"</p>{/if}{/if}<PagedList items={[...H]} key="clp" per={CL_PER} label="clusters" cls="rows">{#snippet row(r)}{#if r.kind === 'hub'}<li><a class="t1" href={r.home}><bdi>{r.name}</bdi></a><span class="s">control plane: runs Pacto itself</span></li>{:else if r.kind === 'member'}{@const c = members.find((x) => x.uid === r.uid)}{@const envs = (c?.environments ?? []).map((e) => e.name).filter((e): e is string => !!e)}<li data-cl-row={r.name}><a class="t1" href={r.home}><bdi>{r.name}</bdi></a><span class="s">{c ? clSub(c) : 'member'}{envs.length ? ` · ${envs.join(', ')}` : ''}</span>{#if c && clusterPending(c)}<span class="r"><Act action={{ ref: objRef('cluster', r.name), verb: 'decide', what: `the join of ${r.name}` }} whyId="cl-acts-why" whyShared class="btn sm" data-cl-approve-at aria-label="Approve {r.name} where it joins" href={clusterJoinHref(r.name)}>Approve</Act></span>{:else if c?.keyID}<span class="r"><MemberActs name={r.name} uid={c.uid} keyID={c.keyID} repo={CL?.repository ?? ''} pending={false} canApprove={!!CL?.canApprove} {envs} brief /></span>{/if}</li>{:else}<li data-found-cluster={r.name}><span class="t1"><bdi>{r.name}</bdi></span><span class="s">found in {r.source}, not joined yet</span><span class="r"><Act action={joinDoor(r.name)} class="btn sm" href={r.home} data-found-home="cluster:{r.name}">Join {r.name}</Act></span></li>{/if}{/snippet}</PagedList>{:else}<p class="more">This Pacto reads no cluster joins, so which clusters belong to the fleet is unknown.</p>{/if}</section>
{:else if lens === 'repositories'}<SrcRepos hash={route.path + '?' + p.toString()} />
{:else if f}<nav class="mt-crumb src-crumb" aria-label="Map focus"><a href={wq('#/build/path/sources', { focus: '' })}>Pacto</a> <span aria-hidden="true">›</span> <span aria-current="page">{name(f)}</span></nav><div class="mt-wrap zoomed src-zoom"><div class="mt-zoomc">{@render map(true)}{@render card()}</div></div>{:else}{@render map(false)}{/if}
{#if lens === 'sources'}{@const ev = src.evidence}<section class="cost-src" id="src-evidence" aria-labelledby="sb-h"><!-- how many revisions lack evidence is the Security lens's figure (one figure, one place): this panel says whether, and links there -->
<h3 class="h4" id="sb-h">SBOMs and scans <span class="more">signed evidence attached to each image</span></h3>{#if ev}<ul class="rows"><li><span class="t1">Revisions with a signed SBOM and scan</span><span class="r"><Sw status={ev.unknown ? 'warn' : 'ok'} word={ev.unknown ? 'some' : 'every one'} /></span></li>{#if ev.unknown}<li><span class="t1">Unknown</span><span class="r"><Sw status="unknown" word="some revisions" /></span><span class="s">{#each Object.entries(ev.unknownByReason ?? {}) as [r, k], i (r)}{i ? ', ' : ''}<a href="#/?show=all&lens=security" data-srcunk={r} data-srcunk-n={k}>{reasonWords(r)}</a>{:else}none{/each}: no advisory can be matched, never safe</span></li>{/if}</ul>{:else}<p class="more">Pacto could not read the vulnerability evidence, so every image is unknown.</p>{/if}</section>{/if}
{#if lens === 'touched'}<TouchedLens {route} />{/if}
{#if lens === 'sources' && set}<!-- the switches of Pacto's own reads, folded under the diagram (D13) --><ViewSettings {route} {...set} home="platform/sources" />{/if}
{#if lens === 'touched'}<Cli s="pacto block list --touched --relation managed,adopted,wrapped,observed" mcp="pacto_block_list" />{:else}<Cli s="pacto fleet status" mcp="pacto_fleet_status" />{/if}
