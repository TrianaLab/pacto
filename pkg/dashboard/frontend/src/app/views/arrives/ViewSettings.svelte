<script lang="ts">
  // The mockup's viewSettings() with its exportSection(), agentSection(), breakGlass() and audSection() (#600, build-07):
  // Pacto's chart values in the mockup's groups with Find a setting, Form or Code, History, Export as chart, Agents with
  // break-glass, and the Audit log about the settings declaration. Each value is what the host reads (capabilities)
  // with a discreet mark for where Pacto learned it; a value it does not read is unknown, never a chart default.
  // Changing a setting, a version history, exporting the installation, agent access documents and break-glass grants
  // arrive with the declarative platform update (511-S9): those controls say so and write nothing.
  import { untrack } from 'svelte';
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Pv from '../../kit/Pv.svelte';
  import Arrives from './Arrives.svelte';
  import SelfBanner from './SelfBanner.svelte';
  import AgentLine from './AgentLine.svelte';
  import DelActions from '../offerings/DelActions.svelte';
  import AudSection from '../ops/AudSection.svelte';
  import { plural, withQ, navTo } from '../../kit/kit.ts';
  import { copyText, toast } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { ARRIVES } from '../../data/api/arrives.ts';
  import { SETG, SETI, SET_PERSON, setValuesOf, setShow, setCode, type SetItem } from '../../data/api/settings.ts';
  import type { components } from '../../../lib/generated/schema';
  import type { AuditPage } from '../ops/ops.ts';
  import type { Route } from '../../router.ts';
  import type { VGate } from '../../data/api/vulns.ts';

  type Props = { route: Route; inst?: components['schemas']['Fleet.Installation'] | null; audit?: AuditPage | null; clusters?: string[] | null; gates?: VGate[] | null };
  let { route, inst = null, audit = null, clusters = null, gates = null }: Props = $props();
  const q = $derived(route.query);
  const viewer = $derived(q.get('as') === 'viewer');
  const gitops = $derived(q.get('via') === 'argocd');
  const code = $derived(q.get('code') === '1');
  const here = $derived('#/' + route.seg.join('/'));
  const vals = $derived(setValuesOf(inst));
  const yaml = $derived(setCode(vals));
  const known = $derived(Object.keys(vals).length);
  const SRC = 'Where the current value comes from';
  const spec = promptOf({ kind: 'installation settings', name: 'pacto', goal: 'Explain how this Pacto installation runs', cmd: 'pacto fleet overview', mcp: 'pacto_capabilities', scope: 'read-only',
    steps: ['Read the installation facts with pacto_capabilities.', 'Name each setting Pacto has not read: it is unknown, never a default.'] });
  const codeSpec = $derived({ title: 'values.yaml', ref: 'settings/pacto', cmd: 'pacto fleet overview', mcp: 'pacto_capabilities', files: [{ name: 'values.yaml', kind: 'as the installation reads them', text: yaml }] });
  const reset = [{ key: 'settings:overrides', label: 'Reset overrides to default', verb: 'Reset', kind: 'settings', name: 'overrides', uses: [], usesLabel: 'What goes back to the default' }];

  // Find a setting: the mockup's live filter over each row's label, key and help; a group with no match hides
  // ?q= (the frame's Level link opens #/settings?q=level) starts the filter
  let find = $state(untrack(() => route.query.get('q') ?? ''));
  const hit = (it: SetItem) => { const s = find.trim().toLowerCase(); return !s || (it.label + ' ' + it.key + ' ' + it.help).toLowerCase().includes(s); };
  const matches = $derived(SETI.filter(hit).length);

  // Export as chart: the mockup's form; the chart itself arrives with the declarative platform update
  let xscope = $state('all'), xto = $state('folder'), xrepo = $state(''), xerr = $state<[string, string] | null>(null), xsaid = $state('');
  const XP_RE = /^oci:\/\/[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:\d+)?(\/[a-z0-9]+([._-][a-z0-9]+)*)+$/;
  const xpGo = () => {
    xerr = xto === 'oci' ? (!xrepo ? ['ParameterRequired', 'Type the OCI repository to push to.'] : !XP_RE.test(xrepo) ? ['ArgumentInvalid', 'Use oci://<registry>/<repository> in lowercase, e.g. oci://registry.example.com/platform/pacto-install.'] : null) : null;
    xsaid = xerr ? '' : `${xto === 'oci' ? 'Pushing' : 'Downloading'} the installation as a chart arrives with the declarative platform update: nothing was exported.`;
  };

  // Break-glass: the mockup's request form; requesting a grant arrives with the declarative platform update
  let bgWho = $state(''), bgDur = $state('60'), bgReason = $state(''), bgErr = $state(''), bgSaid = $state('');
  let bgIn = $state<HTMLInputElement>();
  const bgReq = () => {
    if (!bgWho.trim()) { bgErr = 'Name the agent identity the grant is for.'; bgSaid = ''; return; }
    if (!bgReason.trim()) { bgErr = 'Say why: the incident and why Pacto operations are not enough.'; bgSaid = ''; bgIn?.focus(); return; }
    bgErr = ''; bgSaid = `Requesting break-glass for ${bgWho} arrives with the declarative platform update: nothing was requested.`;
  };
  // #/settings#breakglass lands here as ?open=breakglass: the part it names scrolls into view
  $effect(() => { const o = q.get('open'); if (o) document.getElementById(o)?.scrollIntoView?.({ block: 'start' }); });
  const dl = () => { const a = document.createElement('a'); a.href = URL.createObjectURL(new Blob([yaml], { type: 'text/yaml' })); a.download = 'values.yaml'; a.click(); URL.revokeObjectURL(a.href); toast('Downloaded values.yaml'); };
</script>

{#snippet row(it: SetItem)}{@const x = vals[it.key]}{@const id = 'set-' + it.key.replace(/\W+/g, '-')}
  <div class="set-row" data-skey={it.key} hidden={!hit(it)}><div class="set-l"><b>{it.label}</b>{#if it.sens}{' '}<span class="tag dash" title="A second person approves a change to this setting">needs a second approver</span>{/if}{#if SET_PERSON.has(it.key)}{' '}<span class="tag dash" title="An agent that proposes this setting gets SettingNeedsPerson">a person proposes it</span>{/if}{#if it.secret}{' '}<span class="tag">Secret reference</span>{/if}<span class="set-help" id="{id}-h">{it.help}{#if it.key === 'breakGlass.enabled'}{' '}<a href="#/settings#breakglass">The operation and its open grants</a>{/if}</span><span class="set-meta"><span class="mono">{it.key}</span> · <span title={SRC}>{x ? x.prov : 'not read'}</span>{#if x}{' '}<Pv kind={x.prov} tip={x.tip} />{/if}</span></div>
    <div class="set-c"><span class="set-ro" id={id} aria-describedby="{id}-h">{setShow(it, x?.v ?? null)}</span></div></div>
{/snippet}

<PageHeader title="Settings" n="{plural(SETI.length, 'setting')} · version unknown" code={codeSpec}>{#snippet actions()}<AgentPrompt {spec} /><DelActions items={reset} story="511-S9" by="the declarative platform update" hint="Until then, you reset a chart value of your Pacto installation with Helm." />{/snippet}</PageHeader><p class="purpose">Pacto's chart values: preview, apply, roll back.</p>
<p class="more schema-src">Values from the installation facts Pacto reads: {known} of {SETI.length} read · <a href="https://pacto.run/latest/installation/" target="_blank" rel="noopener">Reference</a></p>
<div class="set-ctx">
  {#if gitops}<p class="callout info">When Argo CD manages this installation (the release carries <span class="mono">app.kubernetes.io/managed-by: argocd</span>), the dashboard does not apply changes here: it gives you the change as code to commit to your Git repository. <a href={withQ(here, { via: '' })}>Back to the Helm installation</a></p>
  {:else}<p class="more">Helm release <span class="mono">pacto</span> · <a href={withQ(here, { via: 'argocd' })}>With Argo CD</a></p>{/if}
  {#if viewer}<p class="callout warn">You can read every setting and its code. Changing them needs the platform-admin role on this installation. <a href={withQ(here, { as: '' })}>Back to the platform-admin view</a></p>
  {:else}<p class="more">{ARRIVES.settings.text}. <a href={withQ(here, { as: 'viewer' })}>See the page as a reader</a></p>{/if}
</div>
<SelfBanner settings />
<div class="fc-bar"><span class="seg fc-sw" role="group" aria-label="Show as"><button type="button" data-fc="form" aria-pressed={!code} onclick={() => navTo(withQ(here, { code: '' }))}>Form</button><button type="button" data-fc="code" aria-pressed={code} onclick={() => navTo(withQ(here, { code: '1' }))}><span aria-hidden="true">{'{ }'}</span> Code</button></span><span class="more">{code ? 'the values Pacto reads as YAML' : 'the same values as YAML'}</span></div>
{#if code}<div class="fc-code"><!-- svelte-ignore a11y_no_noninteractive_tabindex --><pre class="code" tabindex="0" aria-label="values.yaml">{yaml}</pre><div class="actions"><button type="button" class="btn sm" onclick={() => copyText(yaml, 'values.yaml copied')}>Copy</button><button type="button" class="btn sm" onclick={dl}>Download</button></div></div>
{:else}
  <div class="set-find"><label class="fld"><span>Find a setting</span><input type="search" id="set-q" bind:value={find} placeholder="e.g. OIDC, replicas, log level" autocomplete="off" aria-describedby="set-qn"></label><span class="more" id="set-qn" role="status">{find.trim() ? `${plural(matches, 'setting')} match` : `${plural(SETI.length, 'setting')} in ${SETG.length} groups`}</span></div>
  {#each SETG as g, gi (g.k)}{@const any = g.items.some(hit)}
    <details class="fold set-g" data-sg={g.k} open={gi === 0 || q.get('open') === g.k || (!!find.trim() && any)} hidden={!any}><summary><b>{g.t}</b><span class="more">{g.q} · {plural(g.items.length, 'setting')}</span></summary><div class="fold-b">{#if g.own}<p class="more set-own">{g.own.text} <a href={g.own.href}>{g.own.link}</a></p>{/if}{#each g.items as it (it.key)}{@render row(it)}{/each}</div></details>
  {/each}
{/if}
<details class="fold" id="set-security" open={q.get('open') === 'security'}><summary><b>Security</b><span class="more">Which vulnerabilities count and how fresh a scan must be · {gates ? plural(gates.length, 'environment') + ' gated' : 'unknown'} · default scan age 168h</span></summary><div class="fold-b">
  {#if gates}<ul class="rows">{#each gates as g (g.into)}<li><span class="t1">Into {g.into}</span><span class="r">{g.min} or above refuses</span><span class="s">scans no older than {g.age} · {g.rule}</span></li>{:else}<li><span class="t1">No Stage declares a vulnerability gate</span><span class="s">a promote is not judged on vulnerabilities until a Stage sets gates.vulnerabilities</span></li>{/each}</ul>{:else}<p class="more">Pacto could not read the Stages, so which gates judge vulnerabilities is unknown.</p>{/if}
  <p class="more">Each Stage sets its own gate in <span class="mono">spec.gates.vulnerabilities</span> (minSeverity, maxScanAge). A scan older than its maxScanAge, 168h when unset, reads Unknown and waits for a person.</p></div></details>
<details class="fold"><summary><b>History</b><span class="more">version unknown · the versions of the settings declaration</span></summary><div class="fold-b"><p class="more" data-arrives="511-S9">The settings declaration and its versions arrive with the declarative platform update. Until then, <span class="mono">helm history pacto</span> lists the release's revisions.</p></div></details>
<AgentLine tools={['pacto_capabilities']} note="reads the same installation facts" />

<section class="card set-export" id="set-export" aria-labelledby="sx-h"><h2 id="sx-h" class="h4">Installation <span class="more">Helm release pacto · revision unknown</span></h2>
  <h3 class="h4" id="xp-h">Export as chart</h3><p class="more">Renders everything Pacto installed and governs as a Helm chart you can install again. A Pacto that starts against a cluster installed from it adopts those objects, so its diff is empty.</p>
  <div class="form xp-f" role="group" aria-labelledby="xp-h"><label class="fld"><span>Scope</span><select bind:value={xscope}><option value="all">Whole installation</option>{#each clusters ?? [] as c (c)}<option value={c}>Cluster {c}</option>{/each}</select></label>
    <fieldset class="fld"><legend>Target</legend><label class="chk"><input type="radio" name="xp-to" bind:group={xto} value="folder"> Download a folder</label><label class="chk"><input type="radio" name="xp-to" bind:group={xto} value="oci"> Push to an OCI repository</label></fieldset>
    {#if xto === 'oci'}<label class="fld xp-repo"><span>OCI repository</span><input bind:value={xrepo} placeholder="oci://registry.example.com/platform/pacto-install" autocomplete="off" spellcheck="false" aria-invalid={xerr ? 'true' : undefined} aria-describedby="xp-repo-h xp-repo-e"><small id="xp-repo-h">Signed like every Pacto artifact, versioned by the installation revision and recorded in the Audit log</small>{#if xerr}<p class="ferr" id="xp-repo-e"><b>{xerr[0]}</b> {xerr[1]}</p>{/if}</label>{/if}</div>
  <h4 class="h4">What the chart holds</h4><p class="more">Which objects carry Pacto's ownership labels in {xscope === 'all' ? 'the installation' : xscope} is unknown until the export reads them.</p>
  <p class="callout info">Secrets are exported as references, never values: each one becomes a secret store path or a value the installer supplies.</p>
  <div class="actions"><button type="button" class="btn primary" data-xp-go="1" onclick={xpGo}>{xto === 'oci' ? 'Push the chart' : 'Download the chart'}</button></div>{#if xsaid}<p class="more" role="status" data-arrives="511-S9">{xsaid}</p>{/if}
</section>

<section class="card set-agents" id="set-agents" aria-labelledby="sa-h"><h2 id="sa-h" class="h4">Agents <span class="more">agent access, one document per set of agent identities</span></h2><Arrives a="agents" /><a class="btn" href="#/build/new?goal=agent&step=1"><span aria-hidden="true">+</span> New agent access</a>
  <section class="card bg" id="breakglass" aria-labelledby="bg-h"><h3 class="h4" id="bg-h">Break-glass <span class="more">elevated cluster access, time-boxed</span></h3><p class="more">Agents operate through Pacto. When nothing else works, request elevated access: a person approves it, it revokes itself and every step lands in the Audit log.</p>
    <div class="form bg-f"><label class="fld"><span>Agent identity</span><input bind:value={bgWho} autocomplete="off" spellcheck="false" placeholder="system:serviceaccount:agents:reviewer"></label><label class="fld"><span>For</span><select bind:value={bgDur}><option value="15">15 min</option><option value="60">1 hour</option><option value="240">4 hours</option></select></label><label class="fld bg-r"><span>Reason</span><input bind:this={bgIn} bind:value={bgReason} autocomplete="off" placeholder="the incident and why Pacto operations are not enough" aria-invalid={bgErr ? 'true' : undefined} aria-describedby="bg-err"></label></div><div class="actions"><button type="button" class="btn" data-bg-req="1" onclick={bgReq}>Request break-glass</button></div>{#if bgErr}<p class="ferr" id="bg-err"><b>ParameterRequired</b> {bgErr}</p>{/if}{#if bgSaid}<p class="more" role="status" data-arrives="511-S9">{bgSaid}</p>{/if}
    <h4 class="h4">Open grants <span class="more">unknown</span></h4><p class="more">Pacto does not read break-glass grants yet, so whether one is open is unknown.</p></section>
</section>
<AudSection page={audit} objs={['pacto-settings']} label="the installation settings" />
