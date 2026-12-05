<script lang="ts">
  // The mockup's viewAddCluster(): a member joins through the registry and a person approves it. The clusters Pacto
  // found come from the hub's candidates (Argo CD, Flux, CAPI…), the install comes from the server
  // (get-fleet-clusters-install, applied with Argo CD or Flux), and the join lifecycle is the member's real state.
  import PageHeader from '../../PageHeader.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Sw from './Sw.svelte';
  import DelActions from '../offerings/DelActions.svelte';
  import { memberDel } from './ops.ts';
  import { withQ, pathOf, detailHref } from '../../kit/kit.ts';
  import type { readSources } from '../../data/api/ops.ts';
  import type { Route } from '../../router.ts';

  let { src, install, installErr = '', route }: { src: Awaited<ReturnType<typeof readSources>>; install: string | null; installErr?: string; route: Route } = $props();
  const wq = $derived.by(() => { void route; return (b: string, o: Record<string, string>) => withQ(b, o); });
  const p = $derived(route.query);
  const from = $derived(p.get('gitops') === 'flux' ? 'flux' : 'argocd');
  const CL = $derived(src.clusters);
  const members = $derived((CL?.clusters ?? []).filter((c) => c.state !== 'removed'));
  const cands = $derived((CL?.candidates ?? []).filter((c) => c.match === 'unmatched'));
  const clName = (c: { name?: string; uid: string }) => c.name || c.uid;
  const name = $derived(p.get('cl') || '');
  const m = $derived(name ? members.find((c) => clName(c) === name) : undefined);
  // the join lifecycle: requested (the member published its join request), approved by a person, joined once it reads
  const JOIN = ['Requested', 'Member installed', 'Approved', 'Joined'];
  // a cluster you asked to join that has not called home yet has its request made: Requested is done
  const st = $derived(!m ? (name ? 1 : 0) : m.state === 'pending' ? 2 : m.status === 'available' ? 4 : 3);
  const cand = $derived(cands.find((c) => (c.displayName || c.name) === name));
</script>

<Crumb parts={[['Data sources', '#/sources'], ['Add a cluster']]} /><PageHeader title="Add a cluster" purpose="A member joins through the registry; a person approves it." />
{#if name}<ol class="del-steps join-life" aria-label="Join lifecycle">{#each JOIN as l, i (l)}<li aria-current={i + 1 === st ? 'step' : undefined}>{i + 1 <= st ? '✓ ' : ''}{l}</li>{/each}</ol>
  {#if !m}<p class="join-st" role="status"><Sw status="unknown" word="waiting for {name} to call home{cand ? ` (found in ${cand.source})` : ''}" /> <a class="btn primary sm" href={wq(pathOf(), { cl: name })}>Check again</a></p>
  {:else if m.state === 'pending'}<p class="join-st" role="status"><Sw status="warn" word="member installed: waiting for your approval" /> <a class="btn primary sm" href={wq('#/sources', { approve: name })}>Approve</a></p>
  {:else}<p class="join-st" role="status"><Sw status="ok" word="joined · {(m.environments ?? []).length} environments advertised" /> <a href={detailHref('cl', name)}>Open {name}</a></p>{/if}
{/if}
<div class="grid g2">
  <section class="card" aria-labelledby="ac-a"><h2 class="h4" id="ac-a">Clusters Pacto found</h2>{#if cands.length}<ul class="rows">{#each cands as c (c.source + c.name)}<li><span class="t1">{c.displayName || c.name}</span><span class="r"><a class="btn sm" href={wq(pathOf(), { gitops: c.source === 'flux' ? 'flux' : 'argocd', cl: c.displayName || c.name })} aria-label="Join {c.displayName || c.name}">Join</a><span class="visually-hidden"> {c.displayName || c.name} to the fleet</span></span><span class="s">{c.source}{c.reason ? `: ${c.reason}` : ''}</span></li>{/each}</ul>{:else}<p class="more">Pacto found no cluster outside the fleet in Argo CD, Flux or the cluster APIs it reads.</p>{/if}<p class="more">Join: install the Pacto chart in the member through Argo CD or Flux, then you approve.</p></section>
  <section class="card" aria-labelledby="ac-b"><h2 class="h4" id="ac-b">Any other cluster</h2><p class="more">Apply this in the hub; it installs the Pacto chart on every member {from === 'flux' ? 'Flux' : 'Argo CD'} manages. Each member then calls home and waits for your approval.</p><div class="bar"><span class="seg" role="group" aria-label="Install through"><a class="segb" href={wq(pathOf(), { gitops: '' })} aria-current={from === 'argocd' ? 'true' : undefined}>Argo CD</a><a class="segb" href={wq(pathOf(), { gitops: 'flux' })} aria-current={from === 'flux' ? 'true' : undefined}>Flux</a></span></div>{#if install}<!-- svelte-ignore a11y_no_noninteractive_tabindex --><pre class="code" tabindex="0" aria-label="Member install manifest">{install}</pre>{:else}<p class="empty" role="status">Pacto did not answer the member install{installErr ? `: ${installErr}` : ''}.</p>{/if}</section>
</div>
<section class="card" aria-labelledby="ac-f"><h2 class="h4" id="ac-f">In the fleet</h2><ul class="rows src-insts">{#if CL}<li class="src-i"><span class="t1"><b>{CL.hub.name || 'hub'}</b></span><span class="more">control plane</span></li>{/if}{#each members as c (c.uid)}<li class="src-i"><span class="t1"><b>{clName(c)}</b></span><span class="more">{c.state === 'pending' ? 'pending approval' : `member · ${c.status || 'Unknown'}`}{(c.environments ?? []).length ? ` · environments ${(c.environments ?? []).map((e) => e.name).join(', ')}` : ''}</span><span class="actions"><DelActions items={[memberDel(clName(c), (c.environments ?? []).map((e) => e.name ?? ''))]} /></span></li>{/each}</ul><p class="more">A member with environments placed on it stays until they move.</p></section>
<Cli s="pacto cluster list" />
