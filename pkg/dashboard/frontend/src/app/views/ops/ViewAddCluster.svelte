<script lang="ts">
  import { afterPress } from '../../../lib/afterPress.ts';
  import { clusterJoinHref } from '../../kit/doors.ts';
  import WhoCan from '../../kit/WhoCan.svelte';
  // viewAddCluster(): a member joins through the registry and a person approves it. The clusters Pacto
  // found come from the hub's candidates (Argo CD, Flux, CAPI…), the install comes from the server
  // (get-fleet-clusters-install, applied with Argo CD or Flux), and the join lifecycle is the member's real state.
  import { docsAt } from '../../kit/docs.ts';
  import { clusterStep, clusterPending } from '../../data/flows/states.ts';
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Term from '../../kit/Term.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  import Sw from '../../kit/Sw.svelte';
  import { withQ, pathOf, detailHref, plural } from '../../kit/kit.ts';
  import { copyText } from '../../ui.svelte.ts';
  import Act from '../../kit/Act.svelte';
  // home: approve-pending-member (R7-16, R17-12: a pending member is approved where it joins; its cluster page links here)
  import MemberActs from './MemberActs.svelte';
  import { joinDoor } from './ops.ts';
  import { validation, shellArg, shown, form } from '../../kit/validation.ts';
  const sameName = (a: string, b: string) => !!a && a.trim().toLowerCase() === b.trim().toLowerCase();
  import { FieldCheck, ruleCheck } from '../../kit/fieldCheck.svelte.ts';
  import { foundClusters, clusterMembers, clusterName as clName, type readSources } from '../../data/flows/reads.ts';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import { may, canAct, objRef, when } from '../../data/flows/perm.ts';
  import { sourceAnswers } from '../../data/sources.ts';
  import type { Route } from '../../router.ts';

  let { src, install, installErr = '', route }: { src: Awaited<ReturnType<typeof readSources>>; install: { argocd: string | null; flux: string | null }; installErr?: string; route: Route } = $props();
  const wq = $derived.by(() => { void route; return (b: string, o: Record<string, string>) => withQ(b, o); });
  const p = $derived(route.query);
  const CL = $derived(src.clusters);
  const members = $derived(clusterMembers(CL));
  // each cluster once (U42, round 3 W35, RC37): the one selector the Data sources banner reads too
  const cands = $derived(foundClusters(CL));
  const name = $derived(p.get('cl') || '');
  const m = $derived(name ? members.find((c) => clName(c) === name) : undefined);
  // the join lifecycle: requested (the member published its join request), approved by a person, joined once it reads
  const JOIN = ['Requested', 'Member installed', 'Approved', 'Joined'];
  // R13-03 (RC02): a step is done only on a served record (the member's join request the hub read), never on the address:
  // ?cl=<name> alone (even a name no cluster has) shows nothing done, and the page says it waits for the cluster to call home
  const st = $derived(clusterStep(m, false));
  const cand = $derived(cands.find((c) => (c.displayName || c.name) === name));
  // Any other cluster: the name a person approves the member as (pacto cluster approve --name), checked as the
  // cluster-member block's schema checks it
  // the name follows each key typed (flow audit C14): the commands below name the cluster as it is typed
  // A name that arrives by the address (nm= or cl=, a hash change too) replaces what was typed (round 3 W05). Nothing is
  // prefilled: eu-staging is a placeholder, never a value a command copies (round 3 W04).
  let typed = $state<string | null>(null);
  let touched = $state(false);
  const fromAddr = $derived(`${p.get('nm') ?? ''}|${p.get('cl') ?? ''}`);
  let seen = '';
  $effect.pre(() => { if (fromAddr !== seen) { seen = fromAddr; typed = null; touched = false; } });
  // R6-27 (RC37): a cluster already in the fleet is not offered its install again: the name field starts empty for it
  const nm = $derived((typed ?? (p.get('nm') || (m ? '' : name))).trim());
  // one validation result (RC05): the field's message, Copy, I ran it and the agent prompt all read it
  // R15-forms (RC05): the name is judged by the server's name rule (POST /api/field-check), the rule pacto cluster approve
  // --name applies, as it is typed: a name the hub or one of its members holds is refused there as taken (NameTaken)
  // the name the page fills in from the cluster it waits on (?cl=) is that cluster's, never a new one: its own join holds
  // it, so it is checked by the name rule alone, never refused as taken by itself before the person typed anything (rule 7
  // pristine); a name typed is checked whole
  const fc = new FieldCheck(() => ruleCheck('name', 'cluster', nm, 'nm', { new: typed !== null || !sameName(nm, name) }));
  const v = $derived(validation([...fc.rules]));
  const bad = $derived(!v.ok);
  const registry = $derived((CL?.repository || '<registry>/pacto-targets').replace(/\/pacto-targets$/, ''));
  // R11-30 (RC05): the name Pacto gives the member and the kubeconfig context helm installs into are two fields (a context is
  // often arn:aws:eks:... or kind-eu); the context is a local aid, kept out of the address (data-cl-ctx, never data-f)
  let ctxTyped = $state('');
  const ctx = $derived(ctxTyped.trim() || nm);
  const helm = $derived(`helm install pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator \\\n  --kube-context ${shellArg(ctx || 'CLUSTER')} --namespace pacto --create-namespace \\\n  --set registry=${registry}`);
  const flat = (t: string) => t.replace(/\\\n\s*/g, '');
  // the approve command is complete or absent: it names the member's uid and key once the member called home, never a
  // placeholder a person must fill (U42)
  // R6-27: the approve command belongs to the member that called home (the cluster the page is about), beside its state
  const pend = $derived(clusterPending(m) ? m : undefined);
  const approve = $derived(pend?.uid && pend.keyID ? `pacto cluster approve ${pend.uid} --key sha256:${pend.keyID} --name ${shellArg(name)} --registry ${registry}` : '');
  // the Code view: the cluster-member declaration (pkg/block member.go) and the digest of its text
  const doc = $derived(`kind: cluster-member\nname: ${nm}\nvalues:\n  name: ${nm}${m?.uid ? `\n  uid: ${m.uid}` : ''}${m?.keyID ? `\n  keyID: sha256:${m.keyID}` : ''}\n  approval: required`);
  let digest = $state('');
  $effect(() => { const t = doc; digest = ''; crypto.subtle?.digest('SHA-256', new TextEncoder().encode(t)).then((b) => { if (t === doc) digest = 'sha256:' + [...new Uint8Array(b)].map((x) => x.toString(16).padStart(2, '0')).join(''); }); });
  const code = $derived({ title: 'cluster member', ref: CL?.repository || 'the hub registry', digest: digest || undefined, cmd: `pacto cluster list --registry ${registry}`, mcp: 'pacto_fleet_clusters', files: [{ name: 'member.yaml', kind: 'declaration', text: doc }] });
  const spec = $derived(promptOf({ kind: 'cluster join', name: nm, goal: `Join the cluster ${nm} to Pacto as a member`, payoff: 'its workloads and environments show up in Pacto', ev: [`cluster ${nm}`, `join requests in ${CL?.repository || 'the hub registry'}`], codes: bad ? ['NameInvalid'] : [], cmd: flat(helm), mcp: 'pacto_fleet_clusters', steps: ['Install the Pacto operator in the cluster with the command, registry set and nothing else.', 'Watch the member call home with pacto_fleet_clusters: it shows as pending.', approve ? `A person checks its key and approves it: ${approve}.` : `Once it calls home, a person checks its key and approves it with pacto cluster approve, which pacto cluster list --registry ${registry} prints in full.`], person: true, personAct: 'approve the member' }));
  // R4-13 (RC05): the typed name is kept in the address without navigating, so nothing re-renders under the pointer
  const setName = (e: Event) => { const v = (e.target as HTMLInputElement).value.trim(); typed = v; history.replaceState(history.state, '', wq(pathOf(), { nm: v })); };
  // R4-04 (RC02): who approves the member, from the one decision: the reader, or team platform
  // RC85: while the answer loads it is an approval, never yours nor team platform's yet
  const approver = $derived(when(may({ owner: PLATFORM, verb: 'publish' }), { loading: 'approval', allowed: 'your approval', refused: 'approval by a person on team platform' }));
  const joinMay = $derived(canAct(objRef('cluster', name || 'new'), 'fleetClusterApprove', name || 'a cluster'));
  // the refusal to join (who runs the commands instead), and the words Pacto says while it reads the answer
  const joinNo = $derived(when(joinMay, { loading: null, allowed: null, refused: (r) => r }));
  const joinReading = $derived(when(joinMay, { loading: (l) => l.why, allowed: '', refused: '' }));
</script>

<Crumb parts={[['Data sources', '#/sources'], ['Add a cluster']]} /><PageHeader title="Add a cluster" code={code} ask={spec} /><p class="purpose">A member joins through the registry; a person approves it.</p>
<!-- R7-12 (RC02): what this person may do here is the one permission answer (canAct), the words the cluster pages say too -->
{#if joinReading}<p class="more" role="status" data-reading>{joinReading}</p>{:else if joinNo}<p class="callout warn" data-view-only data-access={joinNo.ask || 'view'}>{joinNo.why} {v.ok && !pend ? 'The install command below is the one a person on team platform runs.' : pend ? `A person on team platform approves it${approve ? ' here, or runs the approve command below' : ''}.` : 'A person on team platform runs its install and approve commands.'} <WhoCan owner={PLATFORM} what="add the cluster {name || 'I need'}" bare /></p>{/if}
<p class="more schema-src"><Term k="schema" /> from the cluster-member block schema · read from the installed chart, by <Term k="digest" text="digest" /> · <a href={docsAt('multi-cluster.md', 'member-clusters')} target="_blank" rel="noopener">Reference</a></p>
{#if name}<ol class="del-steps join-life" aria-label="Join lifecycle of {name}">{#each JOIN as l, i (l)}<!-- R9-05: the current step is the first not done (a pending member waits at Approved), never one already ticked --><li aria-current={i === Math.min(st, JOIN.length - 1) ? 'step' : undefined}>{i + 1 <= st ? '✓ ' : ''}{l}</li>{/each}</ol>
  {#if !m}<p class="join-st" role="status"><Sw status="unknown" word="waiting for {name} to call home{cand ? ` (found in ${cand.source})` : ''}" /> <a class="btn primary sm" href={wq(pathOf(), { cl: name })}>Check again</a></p>
  <!-- R7-16 (RC37): a pending member is approved here, its one home: the same Approve (key check, sign, the command as the
       second way inside it) the member's lifecycle draws; the cluster page links here -->
  {:else if clusterPending(m)}<p class="join-st" role="status"><Sw status="warn" word="{name}: member installed, waiting for {approver}" /> {#if m.uid && m.keyID}<MemberActs {name} uid={m.uid} keyID={m.keyID} repo={CL?.repository ?? ''} pending canApprove={!!CL?.canApprove} />{/if}</p>{#if joinNo && approve}<pre class="code" data-approve-cmd>{approve}</pre>{/if}
  {:else}<p class="join-st" role="status"><Sw status="ok" word="{name} joined · {plural((m.environments ?? []).length, 'environment')} advertised" /> <a href={detailHref('cl', name)}>Open {name}</a></p>{/if}
{/if}
<div class="grid g2">
  <section class="card" aria-labelledby="ac-a"><h2 class="h4" id="ac-a">Clusters Pacto found</h2>{#if cands.length}<ul class="rows">{#each cands as c (c.source + c.name)}<li><span class="t1">{c.displayName || c.name}</span><span class="r"><Act action={joinDoor(c.displayName || c.name)} class="btn sm" href={wq(pathOf(), { cl: c.displayName || c.name })} aria-label="Join {c.displayName || c.name}">Join</Act><span class="visually-hidden"> {c.displayName || c.name} to the fleet</span></span><span class="s">{c.source}{c.reason ? `: ${c.reason}` : ''}</span></li>{/each}</ul>{:else}<p class="more" title="Pacto reads Argo CD, Flux and the cluster APIs">Pacto found no cluster outside the fleet.</p>{/if}<p class="more" title="Install the Pacto chart in the member through Argo CD or Flux, then {approver === 'your approval' ? 'you approve it' : approver === 'approval' ? 'a person approves it' : 'a person on team platform approves it'}.">Join installs the Pacto chart in the member.</p></section>
  <section class="card" aria-labelledby="ac-b" use:form={v}><h2 class="h4" id="ac-b">Any other cluster</h2><label class="fld"><span>Cluster name</span><input data-f="nm" value={nm} placeholder="eu-staging" autocomplete="off" spellcheck="false" aria-describedby="cl-e" aria-invalid={v.invalid('nm', touched || !!nm)} oninput={(e) => (typed = e.currentTarget.value)} onblur={() => afterPress(() => (touched = true))} onchange={setName} onkeydown={(e) => e.key === 'Enter' && setName(e)}><p class="ferr" id="cl-e" hidden={!shown(v.of('nm'), { touched: touched || !!nm })}>{shown(v.of('nm'), { touched: touched || !!nm })}</p></label><label class="fld"><span>Kubeconfig context (optional)</span><input data-cl-ctx data-field="ctx" bind:value={ctxTyped} placeholder={nm || 'the context your kubeconfig gives the cluster'} autocomplete="off" spellcheck="false"><small>The context helm installs into, such as kind-eu or arn:aws:eks:…; empty uses the cluster name.</small></label>
   <!-- R5-12 (RC05): the one validation result gates the command itself: a name the cluster cannot carry draws no command to
        copy and names no cluster calling home; the reason stands once, at the field -->
   <!-- R17-04 (RC02): the card says what the banner says, from the one join answer (joinMay): who runs the command, never "your own terminal" to a person the join refuses -->{#if v.ok}<p class="more">{joinNo ? 'A person on team platform runs this from their terminal' : 'Run this from your own terminal'}:</p><!-- svelte-ignore a11y_no_noninteractive_tabindex --><pre class="code" tabindex="0" aria-label="Member install command" data-install-cmd>{helm}</pre><p class="actions"><Act action="local" class="btn sm" data-form-uses data-copy-install onclick={() => copyText(flat(helm), `Copied the install command for ${nm}`)}>Copy</Act></p>{:else}<p class="more" data-install-wait>The install command shows once the cluster has a name it can carry.</p>{/if}{#if v.ok}<!-- text diet: what follows the install sits in the title, one hover away --><p class="more" data-approve-later title="Once {nm} calls home it shows below as pending approval, with its key and the complete approve command.">The command installs into the kubeconfig context {ctx}; Pacto names the member {nm} when it is approved.</p>{/if}<details class="bmore"><summary>Or declare it with Argo CD or Flux</summary><p class="more">Apply one in the hub; it installs the Pacto chart on every member Argo CD or Flux manages.</p>{#each [['Argo CD', install.argocd], ['Flux', install.flux]] as [l, y] (l)}{#if y}<!-- svelte-ignore a11y_no_noninteractive_tabindex --><pre class="code" tabindex="0" aria-label="{l} member install">{y}</pre>{/if}{/each}{#each [['Argo CD', 'argocd', install.argocd], ['Flux', 'flux', install.flux]] as [l, k, y] (k)}{#if !y}<p class="empty" role="status">No {l} member install: {installErr || 'Pacto did not answer'}. <a href="#/sources/connect?kind={k}&step=2">Connect {l}</a></p>{/if}{/each}</details>
   <div class="actions">{#if st < 1}<Act action={{ op: 'fleetClusterApprove', ref: objRef('cluster', name || 'new'), what: name || 'a cluster', off: v.ok ? '' : 'Name the cluster first.' }} class="btn" href={wq(pathOf(), { cl: nm })}>I ran it</Act>{/if}</div></section>
</div>
<section class="card" aria-labelledby="ac-f"><h2 class="h4" id="ac-f">In the fleet</h2><ul class="rows src-insts">{#if CL}<li class="src-i"><span class="t1"><b>{CL.hub.name || 'hub'}</b></span><span class="more">control plane</span></li>{/if}{#each members as c (c.uid)}<li class="src-i"><span class="t1"><b>{clName(c)}</b></span><span class="more">{clusterPending(c) ? 'pending approval' : !sourceAnswers(c) ? `member · ${c.status || 'Unknown'}` : (src.providers.meta.clusters ?? []).find((x) => x.id === c.uid)?.link?.channel === 'live' ? 'member · live' : 'member · no live channel'}{(c.environments ?? []).length ? ` · environments ${(c.environments ?? []).map((e) => e.name).join(', ')}` : ''}</span><span class="actions">{#if clusterPending(c) && clName(c) === name}<span class="more" data-cl-approve-here={clName(c)}>approve it above</span>{:else if clusterPending(c)}<a class="btn sm" href={clusterJoinHref(clName(c))} data-cl-approve-here={clName(c)}>Open {clName(c)} to approve it</a>{:else}<a class="btn sm" href={detailHref('cl', clName(c))}>Open {clName(c)}</a>{/if}</span></li>{/each}</ul><p class="more">A member with environments placed on it stays until they move.</p></section>
<Cli s="pacto cluster list --registry {registry}" mcp="pacto_fleet_clusters" />
