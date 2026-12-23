<script lang="ts">
  // viewAddCluster(): a member joins through the registry and a person approves it. The clusters Pacto
  // found come from the hub's candidates (Argo CD, Flux, CAPI…), the install comes from the server
  // (get-fleet-clusters-install, applied with Argo CD or Flux), and the join lifecycle is the member's real state.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Term from '../../kit/Term.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  import Sw from '../../kit/Sw.svelte';
  import { withQ, pathOf, detailHref, plural } from '../../kit/kit.ts';
  import { copyText } from '../../ui.svelte.ts';
  import { canChange, PLATFORM } from '../../../lib/session.svelte.ts';
  import type { readSources } from '../../data/api/ops.ts';
  import type { Route } from '../../router.ts';

  let { src, install, installErr = '', route }: { src: Awaited<ReturnType<typeof readSources>>; install: { argocd: string | null; flux: string | null }; installErr?: string; route: Route } = $props();
  const wq = $derived.by(() => { void route; return (b: string, o: Record<string, string>) => withQ(b, o); });
  const p = $derived(route.query);
  const CL = $derived(src.clusters);
  const members = $derived((CL?.clusters ?? []).filter((c) => c.state !== 'removed'));
  const clName = (c: { name?: string; uid: string }) => c.name || c.uid;
  // each cluster once (unified audit round 1, U42, RC37): a found cluster that already called home is listed as a member only
  const cands = $derived((CL?.candidates ?? []).filter((c) => c.match === 'unmatched' && !members.some((x) => clName(x) === (c.displayName || c.name) || x.name === c.name)));
  const name = $derived(p.get('cl') || '');
  const m = $derived(name ? members.find((c) => clName(c) === name) : undefined);
  // the join lifecycle: requested (the member published its join request), approved by a person, joined once it reads
  const JOIN = ['Requested', 'Member installed', 'Approved', 'Joined'];
  // a cluster you asked to join that has not called home yet has its request made: Requested is done
  const st = $derived(!m ? (name ? 1 : 0) : m.state === 'pending' ? 2 : m.status === 'available' ? 4 : 3);
  const cand = $derived(cands.find((c) => (c.displayName || c.name) === name));
  // Any other cluster: the name a person approves the member as (pacto cluster approve --name), checked as the
  // cluster-member block's schema checks it
  // the name follows each key typed (flow audit C14): the commands below name the cluster as it is typed
  let typed = $state<string | null>(null);
  // a name that arrives by address (?nm=, ?cl=) replaces the one typed (W05, RC52): the page re-reads its address on every change
  $effect(() => { void p.get('nm'); void name; typed = null; });
  const nm = $derived((typed ?? (p.get('nm') || name || 'eu-staging')).trim());
  const bad = $derived(!/^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$/.test(nm));
  const registry = $derived((CL?.repository || '<registry>/pacto-targets').replace(/\/pacto-targets$/, ''));
  const helm = $derived(`helm install pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator \\\n  --kube-context ${nm} --namespace pacto --create-namespace \\\n  --set registry=${registry}`);
  const flat = (t: string) => t.replace(/\\\n\s*/g, '');
  // the approve command is complete or absent: it names the member's uid and key once the member called home, never a
  // placeholder a person must fill (U42)
  const pend = $derived(members.find((c) => c.state === 'pending' && (clName(c) === nm || clName(c) === name)));
  const approve = $derived(pend?.uid && pend.keyID ? `pacto cluster approve ${pend.uid} --key sha256:${pend.keyID} --name ${nm} --registry ${registry}` : '');
  // the Code view: the cluster-member declaration (pkg/block member.go) and the digest of its text
  const doc = $derived(`kind: cluster-member\nname: ${nm}\nvalues:\n  name: ${nm}${m?.uid ? `\n  uid: ${m.uid}` : ''}${m?.keyID ? `\n  keyID: sha256:${m.keyID}` : ''}\n  approval: required`);
  let digest = $state('');
  $effect(() => { const t = doc; digest = ''; crypto.subtle?.digest('SHA-256', new TextEncoder().encode(t)).then((b) => { if (t === doc) digest = 'sha256:' + [...new Uint8Array(b)].map((x) => x.toString(16).padStart(2, '0')).join(''); }); });
  const code = $derived({ title: 'cluster member', ref: CL?.repository || 'the hub registry', digest: digest || undefined, cmd: `pacto cluster list --registry ${registry}`, mcp: 'pacto_fleet_clusters', files: [{ name: 'member.yaml', kind: 'declaration', text: doc }] });
  const spec = $derived(promptOf({ kind: 'cluster join', name: nm, goal: `Join the cluster ${nm} to Pacto as a member`, payoff: 'its workloads and environments show up in Pacto', ev: [`cluster ${nm}`, `join requests in ${CL?.repository || 'the hub registry'}`], codes: bad ? ['NameInvalid'] : [], cmd: flat(helm), mcp: 'pacto_fleet_clusters', steps: ['Install the Pacto operator in the cluster with the command, registry set and nothing else.', 'Watch the member call home with pacto_fleet_clusters: it shows as pending.', approve ? `A person checks its key and approves it: ${approve}.` : `Once it calls home, a person checks its key and approves it with pacto cluster approve, which pacto cluster list --registry ${registry} prints in full.`], person: true, personAct: 'approve the member' }));
  const setName = (e: Event) => { const v = (e.target as HTMLInputElement).value.trim(); location.hash = wq(pathOf(), { nm: v }); };
</script>

<Crumb parts={[['Data sources', '#/sources'], ['Add a cluster']]} /><PageHeader title="Add a cluster" code={code} ask={spec} /><p class="purpose">A member joins through the registry; a person approves it.</p>
{#if !canChange(PLATFORM)}<p class="callout warn" data-view-only>View only: a person on team platform adds and approves clusters. The commands below show how.</p>{/if}
<p class="more schema-src"><Term k="schema" /> from the cluster-member block schema · read from the chart values.schema.json by <Term k="digest" text="digest" /> · <a href="https://pacto.run/latest/member-clusters/" target="_blank" rel="noopener">Reference</a></p>
{#if name}<ol class="del-steps join-life" aria-label="Join lifecycle of {name}">{#each JOIN as l, i (l)}<li aria-current={i + 1 === st ? 'step' : undefined}>{i + 1 <= st ? '✓ ' : ''}{l}</li>{/each}</ol>
  {#if !m}<p class="join-st" role="status"><Sw status="unknown" word="waiting for {name} to call home{cand ? ` (found in ${cand.source})` : ''}" /> <a class="btn primary sm" href={wq(pathOf(), { cl: name })}>Check again</a></p>
  {:else if m.state === 'pending'}<p class="join-st" role="status"><Sw status="warn" word="{name}: member installed, waiting for your approval" /> <a class="btn primary sm" href={wq('#/sources', { focus: 'src:cl:' + name })}>Approve</a></p>
  {:else}<p class="join-st" role="status"><Sw status="ok" word="{name} joined · {plural((m.environments ?? []).length, 'environment')} advertised" /> <a href={detailHref('cl', name)}>Open {name}</a></p>{/if}
{/if}
<div class="grid g2">
  <section class="card" aria-labelledby="ac-a"><h2 class="h4" id="ac-a">Clusters Pacto found</h2>{#if cands.length}<ul class="rows">{#each cands as c (c.source + c.name)}<li><span class="t1">{c.displayName || c.name}</span>{#if canChange(PLATFORM)}<span class="r"><a class="btn sm" href={wq(pathOf(), { how: 'found', cl: c.displayName || c.name })} aria-label="Join {c.displayName || c.name}">Join</a><span class="visually-hidden"> {c.displayName || c.name} to the fleet</span></span>{/if}<span class="s">{c.source}{c.reason ? `: ${c.reason}` : ''}</span></li>{/each}</ul>{:else}<p class="more">Pacto found no cluster outside the fleet in Argo CD, Flux or the cluster APIs it reads.</p>{/if}<p class="more">Join: install the Pacto chart in the member through Argo CD or Flux, then you approve.</p></section>
  <section class="card" aria-labelledby="ac-b"><h2 class="h4" id="ac-b">Any other cluster</h2><label class="fld"><span>Cluster name</span><input data-f="nm" value={nm} autocomplete="off" spellcheck="false" aria-describedby="cl-e" aria-invalid={bad ? 'true' : undefined} oninput={(e) => (typed = e.currentTarget.value)} onchange={setName} onkeydown={(e) => e.key === 'Enter' && setName(e)}><p class="ferr" id="cl-e" hidden={!bad}>{#if bad}Use lowercase letters, digits and dashes.{/if}</p></label>
   <p class="more">Run this in the cluster (what happens: the member calls home, then waits for your approval):</p><!-- svelte-ignore a11y_no_noninteractive_tabindex --><pre class="code" tabindex="0" aria-label="Member install command">{helm}</pre><p class="actions"><button type="button" class="btn sm" data-copy-install onclick={() => copyText(flat(helm), `Copied the install command for ${nm}`)}>Copy</button></p>{#if approve}<p class="more">Then approve it as {nm}:</p><pre class="code" aria-label="Approve command">{approve}</pre><p class="actions"><button type="button" class="btn sm" data-copy-approve onclick={() => copyText(approve, `Copied the approve command for ${nm}`)}>Copy</button></p>{:else}<p class="more" data-approve-later>Once {nm} calls home it shows below as pending approval, with its key and the complete approve command.</p>{/if}<details class="bmore"><summary>Or declare it with Argo CD or Flux</summary><p class="more">Apply one in the hub; it installs the Pacto chart on every member Argo CD or Flux manages.</p>{#each [['Argo CD', install.argocd], ['Flux', install.flux]] as [l, y] (l)}{#if y}<!-- svelte-ignore a11y_no_noninteractive_tabindex --><pre class="code" tabindex="0" aria-label="{l} member install">{y}</pre>{/if}{/each}{#each [['Argo CD', 'argocd', install.argocd], ['Flux', 'flux', install.flux]] as [l, k, y] (k)}{#if !y}<p class="empty" role="status">No {l} member install: {installErr || 'Pacto did not answer'}. <a href="#/sources/connect?kind={k}&step=2">Connect {l}</a></p>{/if}{/each}</details>
   <div class="actions">{#if !bad && st < 1 && canChange(PLATFORM)}<a class="btn" href={wq(pathOf(), { how: 'other', cl: nm })}>I ran it</a>{/if}</div></section>
</div>
<section class="card" aria-labelledby="ac-f"><h2 class="h4" id="ac-f">In the fleet</h2><ul class="rows src-insts">{#if CL}<li class="src-i"><span class="t1"><b>{CL.hub.name || 'hub'}</b></span><span class="more">control plane</span></li>{/if}{#each members as c (c.uid)}<li class="src-i"><span class="t1"><b>{clName(c)}</b></span><span class="more">{c.state === 'pending' ? 'pending approval' : c.status !== 'available' ? `member · ${c.status || 'Unknown'}` : (src.providers.meta.clusters ?? []).find((x) => x.id === c.uid)?.link?.channel === 'live' ? 'member · live' : 'member · no live channel'}{(c.environments ?? []).length ? ` · environments ${(c.environments ?? []).map((e) => e.name).join(', ')}` : ''}</span><span class="actions">{#if c.state !== 'pending'}<a class="btn sm" href={wq('#/sources', { focus: 'src:cl:' + clName(c) })}>Open in Data sources</a>{/if}</span></li>{/each}</ul><p class="more">A member with environments placed on it stays until they move.</p></section>
<Cli s="pacto cluster list --registry {registry}" mcp="pacto_fleet_clusters" />
