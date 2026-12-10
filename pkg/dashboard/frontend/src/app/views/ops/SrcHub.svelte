<script lang="ts">
  // srcHub(): one page around one diagram, Pacto in the middle and what it reads or applies around it, by
  // role. A node is a kind of source; one click zooms to its instances. Every state is the snapshot's: a kind no read
  // answers is not connected and an unreachable one is Unknown as of its last read. Touched by Pacto lists the objects
  // Pacto manages, adopts, wraps or observes (TouchedLens). The Provisioning card lists the producers Pacto installs (Producers).
  // Approve signs the join approval as you (POST fleet-cluster-approve), under the key you checked; a host that signs
  // nothing as you answers PersonSigningUnavailable and the command to run instead.
  import Tabs from '../../kit/Tabs.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import Drawer from '../../kit/Drawer.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Sw from '../../kit/Sw.svelte';
  import Copyable from '../../kit/Copyable.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  import TouchedLens from './TouchedLens.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import { memberDel, sourceDel, sourceOf, sourceEditHref } from './ops.ts';
  import AuditSection from '../../kit/AuditSection.svelte';
  import { loadCluster, type Aud } from '../../data/api/entity.ts';
  import Producers from './Producers.svelte';
  import { frame } from '../../data/frame.svelte.ts';
  import { withQ, detailHref, plural, fmt } from '../../kit/kit.ts';
  import { api } from '../../../lib/api.ts';
  import { reasonWords } from '../../data/api/vulns.ts';
  import { approveCommand } from '../../../lib/clusters.ts';
  import { forget } from '../../data/core.ts';
  import { zoomUnder, zoomOutKey, SRC_GROUPS, srcModel, srcAgg, srcConnected, srcTitle, srcSt, ago, type SrcKind } from './ops.ts';
  import type { readSources, readEvidence } from '../../data/api/ops.ts';
  import type { Route } from '../../router.ts';

  let { src, route }: { src: Awaited<ReturnType<typeof readSources>> & { evidence?: Awaited<ReturnType<typeof readEvidence>> }; route: Route } = $props();
  const wq = $derived.by(() => { void route; return (b: string, o: Record<string, string>) => withQ(b, o); });
  const p = $derived(route.query);
  const lens = $derived(p.get('lens') === 'touched' || route.seg[1] === 'touched' ? 'touched' : 'sources');
  const f = $derived((p.get('focus') || '').startsWith('src:') ? p.get('focus')!.slice(4) : '');
  const K = $derived(srcModel(src));
  // the zoom's instance list: six rows, then a search narrows the rest
  let iq = $state('');
  $effect(() => { void f; iq = ''; });
  const instHits = (k: SrcKind) => { const q = iq.trim().toLowerCase(); return q ? k.I.filter((x) => `${x.n} ${x.ep} ${x.scope.join(' ')}`.toLowerCase().includes(q)) : k.I; };
  const editOf = (id: string) => { const o = sourceOf(src, id); return o ? sourceEditHref(o.s) : ''; };
  const delOf = (id: string) => sourceDel(id, sourceOf(src, id)?.s.kind);
  const byId = $derived(Object.fromEntries(K.map((k) => [k.id, k])));
  const conn = $derived(srcConnected(K));
  const CL = $derived(src.clusters);
  const members = $derived((CL?.clusters ?? []).filter((c) => c.state !== 'removed'));
  const clName = (c: { name?: string; uid: string }) => c.name || c.uid;
  // a member reads live only while its channel to the hub is up (the fleet's cluster link); a fresh snapshot alone is not
  const chan = (uid: string) => (src.providers.meta.clusters ?? []).find((x) => x.id === uid)?.link?.channel;
  const clSub = (c: (typeof members)[number]) => (c.state === 'pending' ? 'pending approval' : c.status !== 'available' ? `member · ${c.status || 'Unknown'}` : chan(c.uid) === 'live' ? 'member · live' : 'member · no live channel');
  const approving = $derived(p.get('approve') ? members.find((c) => clName(c) === p.get('approve') && c.state === 'pending') : undefined);
  const cands = $derived((CL?.candidates ?? []).filter((c) => c.match === 'unmatched'));
  // a federated installation's name, without the source kind its instance carries
  const fedName = (n: string) => n.replace(/^pacto-installation:/, '');
  const name = (x: string) => (x === 'core' ? 'Pacto' : x.startsWith('cl:') ? x.slice(3) : x.startsWith('fed:') ? x.slice(4) : byId[x]?.t || x);
  const close = $derived(wq('#/sources', { approve: '' }));
  let apBusy = $state(false);
  let apErr = $state<{ code: string; message: string } | null>(null);
  async function approve(c: NonNullable<typeof approving>) {
    apBusy = true; apErr = null;
    try { await api.fleetClusterApprove(c.uid, 'sha256:' + c.keyID); forget(); location.hash = '#/sources/add-cluster?cl=' + encodeURIComponent(clName(c)); }
    catch (e) { const x = e as Error & { code?: string }; apErr = { code: x.code || 'Unknown', message: x.message }; } finally { apBusy = false; }
  }
  // the joined clusters (the hub too) no Crossplane instance Pacto reads covers: where its inspector offers Install it.
  // With no instance read at all, where Crossplane runs is unknown, so no cluster is named
  const xpBare = $derived.by(() => { const I = byId.crossplane?.I ?? []; if (!I.length) return []; return [CL?.hub.name, ...members.filter((c) => c.state === 'approved').map(clName)].filter((n): n is string => !!n && !I.some((x) => x.scope.includes(n) || x.scope.includes(`cluster ${n}`))); }); // a detected engine's scope reads 'cluster <name>'
  const go = (id: string) => (location.hash = withQ('#/sources', { focus: 'src:' + id, lens: p.get('lens') || '' }));
  const zoomed = $derived(!!f);
  // the touched lens (and its tab) counts what Pacto manages and observes on each cluster the inventory names, by its id (the
  // node sub); an object whose cluster the inventory could not read lives on the cluster it reads, the hub. A
  // cluster no object names holds none only when the page was read whole; otherwise its count is unknown and not drawn
  // ponytail: cluster is read through a cast until the regenerated SDK names it (pkg/block TouchedObject.Cluster)
  type TN = { m: number; o: number };
  let touched = $state<{ all: TN; by: Record<string, TN>; whole: boolean } | null>(null);
  $effect(() => { void api.blockList({ touched: true }).then((p) => {
    const by: Record<string, TN> = {}, all = { m: 0, o: 0 };
    for (const x of p.objects ?? []) { const k = (x as { cluster?: string }).cluster || ''; const t = (by[k] ||= { m: 0, o: 0 }); if (x.relation === 'observed') { t.o++; all.o++; } else { t.m++; all.m++; } }
    touched = { all, by, whole: !p.partial && !p.nextCursor };
  }, () => (touched = null)); });
  const touchedN = $derived(touched?.all ?? null);
  const tnOf = (uid: string, hub = false): TN | null => { if (!touched) return null; const a = touched.by[uid], b = hub ? touched.by[''] : undefined; return a || b ? { m: (a?.m ?? 0) + (b?.m ?? 0), o: (a?.o ?? 0) + (b?.o ?? 0) } : touched.whole ? { m: 0, o: 0 } : null; };
  // a zoomed cluster's Audit log: the events about the services it runs, as its page reads them
  let clAud = $state<Aud | null>(null);
  $effect(() => {
    const n = f.startsWith('cl:') ? f.slice(3) : '';
    clAud = null;
    if (n) void loadCluster(n).then((r) => { if (f === 'cl:' + n && 'model' in r && r.model) clAud = r.model.aud; }, () => {});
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

{#snippet actions()}<a class="btn primary" href="#/sources/connect?step=1">Connect a data source</a><a class="btn" href="#/sources/add-cluster">Add a cluster</a>{/snippet}
{#snippet node(k: SrcKind)}{@const A = srcAgg(k)}{@const st = A.n ? [A.worst, A.text] : srcSt('none')}<button type="button" tabindex={zoomed ? -1 : undefined} class="src-c src-{A.n ? (A.worst === 'warn' ? 'partial' : A.worst) : 'none'}{f === k.id ? ' on' : ''}" data-srcz={k.id} onclick={() => !zoomed && go(k.id)}><b>{srcTitle(k)}</b><span class="src-st"><Sw status={st[0]} word={st[1]} /></span><span class="more">{A.read ? `last read ${ago(A.read)}` : k.g}</span></button>{/snippet}
{#snippet tn(t: TN | null)}{#if t}<span class="more">{fmt(t.m)} managed · {fmt(t.o)} observed</span>{:else if touched}<span class="more">not read by the inventory</span>{/if}{/snippet}
{#snippet grp(gid: string)}{@const G = SRC_GROUPS.find((x) => x[0] === gid)!}<section class="sg sg-{gid}" data-tour="sources-{gid}" aria-labelledby="sg-{gid}"><h2 class="h4" id="sg-{gid}">{G[1]}</h2><div class="sg-n">{#each G[2] as id (id)}{#if byId[id]}{@render node(byId[id])}{/if}{/each}{#if gid === 'clu'}{#if CL}<button type="button" tabindex={zoomed ? -1 : undefined} class="src-n src-cl{f === 'cl:' + CL.hub.name ? ' on' : ''}" data-srcz="cl:{CL.hub.name}" onclick={() => !zoomed && go('cl:' + CL.hub.name)}><b>{CL.hub.name || 'hub'}</b><span class="more">control plane</span>{#if lens === 'touched'}{@render tn(tnOf(CL.hub.uid, true))}{/if}</button>{#each members as c (c.uid)}<button type="button" tabindex={zoomed ? -1 : undefined} class="src-n src-cl{f === 'cl:' + clName(c) ? ' on' : ''}" data-srcz="cl:{clName(c)}" onclick={() => !zoomed && go('cl:' + clName(c))}><b>{clName(c)}</b><span class="more">{clSub(c)}</span>{#if lens === 'touched'}{@render tn(tnOf(c.uid))}{/if}</button>{/each}{/if}{/if}{#if gid === 'ins'}<!-- each federated installation's state; the Pacto installation node above opens them all -->{#each byId.pacto?.I ?? [] as x (x.n)}{@const ok = x.st === 'ok'}{@const nm = fedName(x.n)}<button type="button" tabindex={zoomed ? -1 : undefined} class="src-n src-fed{ok ? '' : ' unk'}{f === 'fed:' + nm ? ' on' : ''}" data-srcz="fed:{nm}" onclick={() => !zoomed && go('fed:' + nm)}><b>{nm}</b><span class="src-st">{#if ok}<Sw status="ok" word="read-only, federated" />{:else}<Sw status="unknown" word="Unknown · as of {ago(x.read)}" />{/if}</span></button>{/each}{/if}</div></section>{/snippet}
{#snippet map(under: boolean)}<div class="srcmap" id={under ? undefined : 'src-cards'} role="group" aria-label="What Pacto reads and applies, by role" aria-hidden={under ? 'true' : undefined} data-vqa-overlay={under ? '1' : undefined}><div class="sm-col">{#each ['clu', 'dlv', 'prv'] as g (g)}{@render grp(g)}{/each}</div><div class="sm-col sm-mid">{@render grp('reg')}<button type="button" tabindex={zoomed ? -1 : undefined} class="sm-core{f === 'core' ? ' on' : ''}" data-srcz="core" onclick={() => !zoomed && go('core')}><b>Pacto</b><span class="more">hub {CL?.hub.name || ''} · reads {conn} of {plural(K.length, 'kind')}</span></button>{@render grp('ci')}</div><div class="sm-col">{#each ['por', 'inv', 'obs', 'ins'] as g (g)}{@render grp(g)}{/each}</div><svg class="sm-lines" aria-hidden="true"></svg></div>{/snippet}
{#snippet card()}
  <section class="mt-card" aria-labelledby="mtc-h"><a class="btn sm mt-close" href={wq('#/sources', { focus: '' })} data-mup="1" aria-label="Back to Pacto">← Pacto</a>
    {#if f.startsWith('cl:')}{@const c = members.find((x) => clName(x) === f.slice(3))}{@const hub = !c}
      <h2 class="h4 mt-ch" id="mtc-h" tabindex="-1">{f.slice(3)} <span class="more">{c ? clSub(c) : 'control plane'}</span></h2>
      <dl class="kv">{#if c}<dt>state</dt><dd>{c.state}{c.reason ? `: ${c.reason}` : ''}</dd><dt>last snapshot</dt><dd>{c.snapshotAsOf ? ago(c.snapshotAsOf) : 'Unknown'}</dd><dt>environments</dt><dd>{(c.environments ?? []).map((e) => e.name).join(', ') || 'none advertised'}</dd>{#if c.approver}<dt>approved by</dt><dd>{c.approver}</dd>{/if}{:else}<dt>members</dt><dd>{plural(members.length, 'cluster')}</dd><dt>join requests</dt><dd class="mono">{CL?.repository}</dd>{/if}</dl>
      {#if c?.state === 'pending' && CL?.canApprove}<div class="actions"><a class="btn primary" href={wq('#/sources', { approve: f.slice(3), focus: '' })}>Approve</a></div>{:else}<div class="actions"><a class="btn" href={detailHref('cl', f.slice(3))}>Services in {f.slice(3)}</a><a class="btn" href="#/sources/add-cluster">Add a cluster</a>{#if c}<DelMenu items={[memberDel(f.slice(3), (c.environments ?? []).map((e) => e.name ?? ''))]} />{/if}</div>{/if}
      {#if hub}<p class="more">The hub runs Pacto itself; it leaves the fleet only when Pacto is uninstalled.</p>{/if}
      {#if clAud}<AuditSection {...clAud} ref="cluster/{f.slice(3)}" fold />{/if}
    {:else if f.startsWith('fed:')}{@const x = (byId.pacto?.I ?? []).find((y) => fedName(y.n) === f.slice(4))}
      <!-- the child installation card: what the hub reads of it, read-only; what it did not read is Unknown -->
      <h2 class="h4 mt-ch" id="mtc-h" tabindex="-1">{f.slice(4)} <span class="more">child installation, read-only</span></h2>
      {#if x}<dl class="kv"><dt>state</dt><dd><Sw status={x.st === 'ok' ? 'ok' : 'unknown'} word={x.st === 'ok' ? 'read-only, federated' : 'Unknown'} /></dd>{#if x.ep}<dt>endpoint</dt><dd class="mono">{x.ep}</dd>{/if}<dt>last read</dt><dd>{x.read ? ago(x.read) : 'Unknown'}</dd>{#if x.why}<dt>why</dt><dd>{x.why}</dd>{/if}</dl>
      {:else}<p class="more">Pacto reads no installation called {f.slice(4)}.</p>{/if}
      <!-- one card per child installation: Edit and Disconnect replan or delete its own source block, as its row does -->
      {@const ed = x?.src ? editOf(x.src) : ''}<div class="actions">{#if ed}<a class="btn" data-fededit="1" href={ed}>Fix the connection</a>{/if}{#if x?.src}<DelMenu items={[delOf(x.src)]} />{:else}<a class="btn" href="#/sources/connect?kind=pacto&step=2">Connect it</a>{/if}</div>
    {:else if f === 'core'}
      <h2 class="h4 mt-ch" id="mtc-h" tabindex="-1">Pacto <span class="more">hub {CL?.hub.name || ''}</span></h2><p class="more">pacto-evidence receives and verifies evidence and keeps nothing itself; the registry stores it as referrers.</p>
    {:else if byId[f]}{@const k = byId[f]}{@const A = srcAgg(k)}
      <h2 class="h4 mt-ch" id="mtc-h" tabindex="-1">{srcTitle(k)} <span class="more">{k.g}</span></h2>
      <p class="src-st"><Sw status={A.n ? A.worst : 'unknown'} word={A.text || 'not connected'} />{#if A.read}{' · '}newest read {ago(A.read)}{/if}</p>
        {#if ['argocd', 'flux', 'crossplane', 'backstage', 'cloud'].includes(k.id)}<p class="more" data-srcset={k.id}>Pacto's controller reads it while its switch in Settings is on. <a href="#/settings?open=integrations">Integrations in Settings</a></p>{/if}
        {#if k.id === 'ci'}<p class="more" data-srcset="ci">A repository writes its CI step with <span class="mono">pacto ci init</span>; the publishers Pacto trusts for blocks and producers are Settings values. <a href="#/settings?q=publishers">Trusted publishers in Settings</a></p>{/if}
        {#if k.id === 'oci'}<p class="more">Evidence is stored here as referrers; pacto-evidence receives and verifies it and keeps nothing itself. <a href="#/audit">Open the audit log</a></p>{/if}
        <h3 class="h4">Instances <span class="more">{A.n}{A.text ? ` · ${A.text}` : ''}</span></h3>
        {#if A.n}{@const H = instHits(k)}{#if A.n > 6}<label class="fld src-q"><span>Find an instance</span><input type="search" data-srcq="1" autocomplete="off" spellcheck="false" aria-describedby="src-qn" bind:value={iq}></label>{/if}<ul class="rows src-insts">{#each H.slice(0, 6) as x, i (x.n + i)}{@const s = srcSt(x.st, x.miss)}<li class="src-i" data-i={i}><span class="t1">{#if x.src}<a href="#/sources/{encodeURIComponent(x.src)}"><b>{x.n}</b></a>{:else}<b>{x.n}</b>{/if}{#if x.ep}{' '}<span class="mono more">{x.ep}</span>{/if}</span><span class="more"><span title={x.why}>covers {x.scope.join(', ')}</span> · <Sw status={s[0]} word={s[1]} />{#if x.prov}{' · '}{x.prov}{/if}{#if x.read}{' · '}last read {ago(x.read)}{/if}</span>{#if x.src}{@const ed = editOf(x.src)}<span class="actions">{#if ed}<a class="btn sm" href={ed}>Fix</a>{/if}<DelMenu items={[delOf(x.src)]} sm /></span>{/if}</li>{/each}</ul>{#if A.n > 6}<p class="more" id="src-qn" role="status">{H.length > 6 ? `+${H.length - 6} more; narrow the search` : `${plural(H.length, 'instance')}${iq.trim() ? ` match "${iq.trim()}"` : ''}`}</p>{/if}{:else}<p class="more">None connected yet. Connect one and Pacto reads {k.g} from it.</p>{/if}
        <div class="actions"><a class="btn" href="#/sources/connect?kind={k.id}&step=2">{A.n ? 'Connect another' : 'Connect it'}</a></div>
        {#if k.id === 'crossplane'}<Producers bare={xpBare} />{/if}
    {/if}
  </section>
{/snippet}

<svelte:window onresize={lines} onkeydown={(e) => zoomOutKey(e, zoomed)} />
<!-- the second action group: What Pacto found at install sits on its own line -->
<PageHeader title="Data sources" n="{conn} of {plural(K.length, 'kind')} connected{frame.sources ? ` · ${frame.sources.current} of ${frame.sources.total} sources current` : ''}" asOf={src.providers.meta.asOf} {actions} purpose="Where this knowledge comes from.">{#snippet actions2()}<a class="btn" href="#/welcome">What Pacto found at install</a>{/snippet}</PageHeader>
<PendingDrafts page="#/sources" />
<Tabs items={[['Sources', wq('#/sources', { lens: '', focus: '' }), conn, 'sources'], ['Touched by Pacto', wq('#/sources', { lens: 'touched', focus: '' }), touchedN ? touchedN.m + touchedN.o : null, 'touched']]} cur={lens} />
<!-- one suggestion: the first cluster Pacto found, and the rest counted in Add a cluster's list -->
{#if lens === 'sources' && cands.length}{@const c = cands[0]}<p class="callout info src-sug"><span>Pacto found cluster {c.displayName || c.name} in {c.source}{c.reason ? `: ${c.reason}` : ''}.{#if cands.length > 1}{' '}<a href="#/sources/add-cluster">{plural(cands.length - 1, 'more cluster')} found</a>{/if}</span> <a class="btn sm" href={wq('#/sources/add-cluster', { cl: c.displayName || c.name, from: c.source === 'flux' ? 'flux' : '' })}>Connect it</a></p>{/if}
{#if f}<nav class="mt-crumb src-crumb" aria-label="Map focus"><a href={wq('#/sources', { focus: '' })}>Pacto</a> <span aria-hidden="true">›</span> <span aria-current="page">{name(f)}</span></nav><div class="mt-wrap zoomed src-zoom"><div class="mt-zoomc">{@render map(true)}{@render card()}</div></div>{:else}{@render map(false)}{/if}
{#if lens === 'sources'}{@const ev = src.evidence}{@const n = ev?.revisions ?? 0}<section class="cost-src" id="src-evidence" aria-labelledby="sb-h"><h3 class="h4" id="sb-h">SBOMs and scans <span class="more">signed evidence attached to each image</span></h3>{#if ev}<ul class="rows"><li><span class="t1">Revisions with a signed SBOM and scan</span><span class="r"><Sw status={ev.unknown ? 'warn' : 'ok'} word="{fmt(ev.scanned)} of {fmt(n)}" /></span><span class="s">read from the referrers of each image</span></li><li><span class="t1">Unknown</span><span class="r"><Sw status="unknown" word={plural(ev.unknown, 'revision')} /></span><span class="s">{#each Object.entries(ev.unknownByReason ?? {}) as [r, k], i (r)}{i ? ', ' : ''}<a href="#/?show=all&lens=security" data-srcunk={r}>{fmt(k)} {reasonWords(r)}</a>{:else}none{/each}: no advisory can be matched, never safe</span></li></ul>{:else}<p class="more">Pacto could not read the vulnerability evidence, so every image is unknown.</p>{/if}</section>{/if}
{#if lens === 'touched'}<TouchedLens {route} />{/if}
{#if lens === 'touched'}<Cli s="pacto block list --touched --relation managed,adopted,wrapped,observed" mcp="pacto_block_list" />{:else}<Cli s="pacto fleet status" mcp="pacto_fleet_status" />{/if}
{#if approving}
  <Drawer title="Approve {clName(approving)}" closeHref={close}><p class="lede">Approving signs a record as you. Before you approve, check that the key matches the member's own snapshotKeyID. Or run the command yourself.</p><dl class="kv"><dt>Key</dt><dd class="mono">sha256:{approving.keyID}</dd><dt>Command</dt><dd><Copyable full={approveCommand(approving.uid, '', approving.keyID || '', CL?.repository || '')} /></dd></dl>{#if apErr}<p class="callout err" role="alert"><b class="mono">{apErr.code}</b> {apErr.message}</p>{/if}{#snippet foot()}<button type="button" class="btn primary" disabled={apBusy} onclick={() => approve(approving!)}>Approve and sign</button><a class="btn" href="#/sources/add-cluster?cl={encodeURIComponent(clName(approving))}" onclick={() => forget()}>I ran it: check again</a><a class="btn" href={close}>Cancel</a><AgentPrompt spec={promptOf({ kind: 'cluster join', name: clName(approving), goal: `Prepare the approval of the member cluster ${clName(approving)}`, payoff: 'its workloads and environments show up in Pacto', ev: [`cluster ${approving.uid}`, `key sha256:${approving.keyID}`], cmd: approveCommand(approving.uid, '', approving.keyID || '', CL?.repository || ''), mcp: 'pacto_fleet_clusters', steps: ['Read the pending member with pacto_fleet_clusters.', "Ask the member's admin for its snapshotKeyID and compare it with the key above.", 'Hand the person the approve command; they sign it as themselves.'], person: true, personAct: 'approve the member' })} />{/snippet}</Drawer>
{/if}
