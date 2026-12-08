<script lang="ts">
  import Fold from '../../kit/Fold.svelte';
  // The mockup's viewSettings() with its setRow(), setHist(), exportSection(), agentSection(), breakGlass() and
  // audSection() (#600, build-07) on the settings kind (511-S9): Pacto's chart values in the mockup's groups with Find a
  // setting, Form or Code, the pending change, its plan (POST /api/block/plan) and publish (POST /api/block/publish),
  // the History of signed settings declarations with Promote, Export as chart, Agents with break-glass, and the Audit
  // log about the settings declaration. A row reads the newest declaration; with none, what the host reads, else
  // unknown, never a chart default. A caller without settingsWrite reads every value and its code.
  import { untrack } from 'svelte';
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Pv from '../../kit/Pv.svelte';
  import Term from '../../kit/Term.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import type { DelItem } from '../../kit/del.ts';
  import SelfBanner from './SelfBanner.svelte';
  import AgentLine from './AgentLine.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import Sw from '../../kit/Sw.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { plural, withQ, navTo } from '../../kit/kit.ts';
  import { copyText, toast } from '../../ui.svelte.ts';
  import { actionSpec, confirmAct } from '../../kit/acting.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { api, type BlockPlan, type BlockPublished, type DeliveryBreakGlass } from '../../../lib/api.ts';
  import { changes, mergeEdits, parseInput, show, needsPerson, sensitiveKeysFromSchema, type Field, type Values } from '../../../lib/settings.ts';
  import { readSettingsDecl, installSettingsActs, cfHref } from '../../data/api/arrives.ts';
  installSettingsActs();
  import { SETG, SETI, setValuesOf, setShow, setYaml, fieldMap, restOf, versionOf, valueAt, diffOf, type SetItem, type SetDecl, type BlockView } from '../../data/api/settings.ts';
  import type { components } from '../../../lib/generated/schema';
  import type { AuditPage } from '../ops/ops.ts';
  import type { Route } from '../../router.ts';
  import { ageWords, type VGate } from '../../data/api/vulns.ts';

  type Props = { route: Route; inst?: components['schemas']['Fleet.Installation'] | null; audit?: AuditPage | null; clusters?: string[] | null; gates?: VGate[] | null; decl?: SetDecl | null; grants?: DeliveryBreakGlass['grants'] | null };
  let { route, inst = null, audit = null, clusters = null, gates = null, decl = null, grants = null }: Props = $props();
  const left = (g: { until?: string }) => `${Math.max(0, Math.round((Date.parse(g.until ?? '') - Date.now()) / 60000))} min left`;
  const q = $derived(route.query);
  const gitops = $derived(q.get('via') === 'argocd');
  const code = $derived(q.get('code') === '1');
  const here = $derived('#/' + route.seg.join('/'));

  // the settings kind: a publish re-reads it in place
  let fresh = $state<SetDecl | null>(null);
  const D = $derived(fresh ?? decl ?? { schema: null, history: [], write: false, agents: null });
  const fields = $derived(fieldMap(D.schema));
  const sensitive = $derived(D.schema ? sensitiveKeysFromSchema(D.schema) : []);
  const cur = $derived(D.history[0]);
  const ver = $derived(versionOf(cur));
  const viewer = $derived(q.get('as') === 'viewer' || !D.write);
  const host = $derived(setValuesOf(inst));
  const rest = $derived(restOf(D.schema));
  const restN = $derived(rest.reduce((n, g) => n + g.fields.length, 0));
  const item = (f: Field): SetItem => ({ key: f.key, label: f.key, help: f.help });
  const shownItems = $derived(SETI.filter((it) => !D.schema || fields.has(it.key)));
  const SRC = 'Where the current value comes from';

  // the pending change: edits over the current declaration (Promote version N plans an earlier version through its confirm)
  let edits = $state<Values>({});
  let plan = $state<BlockPlan | null>(null), planErr = $state(''), planning = $state(false), confirming = $state(false);
  let published = $state<BlockPublished | null>(null), pubErr = $state('');
  const current = $derived((cur?.values ?? {}) as Values);
  const pending = $derived(changes(current, [...fields.values()], edits));
  const personKeys = $derived(pending.map(([k]) => k).filter((k) => needsPerson(sensitive, k)));
  const values = (): Values => mergeEdits(current, Object.fromEntries(pending.map(([k, , now]) => [k, now])));
  const reset = () => { plan = null; planErr = ''; confirming = false; };
  const set = (f: Field, raw: string | boolean) => { edits = { ...edits, [f.key]: parseInput(f, raw) }; reset(); published = null; };
  // Default approvers are owner-signer rules {name, issuer, subject}: a chip is the person the rule matches, and Add makes
  // the rule for a person who signs in through the installation's OIDC issuer (the subject anchored to that one person)
  const APPROVERS = 'declare.defaultApprovers.bootstrap';
  type Rule = { name: string; issuer: string; subject: string };
  const who = (r: Rule) => r.subject.replace(/^\^|\$$/g, '').replace(/\\(.)/g, '$1');
  let apErr = $state('');
  const setRaw = (f: Field, v: unknown) => { edits = { ...edits, [f.key]: v as Values[string] }; reset(); published = null; };
  const addApprover = (f: Field, L: Rule[], el: HTMLInputElement) => {
    const IK = 'dashboard.auth.oidc.issuerURL', p = el.value.trim(), issuer = String(IK in edits ? edits[IK] : (valueAt(IK, fields.get(IK), cur, host)?.v ?? ''));
    if (!/^[^@\s]+@[^@\s]+$/.test(p)) { apErr = p ? 'ParameterInvalid: name a person by email' : 'ParameterRequired: type the email of the person to add'; el.focus(); return; }
    if (!issuer) { apErr = 'ParameterRequired: set the OIDC issuer first; a rule names the issuer the person signs in through'; return; }
    apErr = '';
    if (!L.some((r) => who(r) === p)) setRaw(f, [...L, { name: p.split('@')[0].toLowerCase().replace(/[^a-z0-9-]+/g, '-'), issuer, subject: '^' + p.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '$' }]);
    el.value = '';
  };
  // Fix re-applies the declaration as the mockup's does, at once: the current version is published again, with Undo
  const fixDrift = async () => { const id = `settings-rollback:${ver}`; await confirmAct(id, await actionSpec(id)); };
  const discard = () => { edits = {}; reset(); toast('The change was discarded; nothing was published'); };
  const errOf = (e: unknown) => { const x = e as { code?: string; message?: string }; return `${x.code ? x.code + ' ' : ''}${x.message ?? String(e)}`; };
  async function preview() {
    planning = true; reset();
    try { plan = await api.blockPlan({ kind: 'settings', values: values() }); } catch (e) { planErr = errOf(e); } finally { planning = false; }
  }
  async function publish() {
    pubErr = '';
    try {
      published = await api.blockPublish({ kind: 'settings', values: values(), intentDigest: plan?.intentDigest ?? '' });
      edits = {}; reset();
      fresh = await readSettingsDecl();
    } catch (e) { pubErr = errOf(e); }
  }

  const yaml = $derived(cur ? `# settings version ${ver}, ${cur.ref}\n${setYaml(current)}` : `# No settings declaration is published yet: what the host reads, every other key unknown\n${setYaml(Object.fromEntries(Object.entries(host).map(([k, x]) => [k, x.v])))}`);
  const spec = promptOf({ kind: 'installation settings', name: 'pacto', goal: 'Explain and change how this Pacto installation runs', cmd: 'pacto block list --kind settings', mcp: 'pacto_block_get {ref: settings}', scope: 'read-only',
    steps: ['Read the newest settings declaration with pacto_block_list (kind settings) and the keys it may carry with pacto_block_get (ref settings, detail input_schema).', 'Plan a change with pacto_block_plan (kind settings); a person publishes it, and a sensitive key needs a second person.'] });
  // the mockup's codeFor('settings'): the values and the snippet for each tool that may apply them, as the CLI's
  // settingsAsCode writes them (pacto block plan settings)
  const ind = (t: string, n: number) => t.split('\n').map((l) => ' '.repeat(n) + l).join('\n');
  const vals = $derived(cur ? setYaml(current) : setYaml(Object.fromEntries(Object.entries(host).map(([k, x]) => [k, x.v]))));
  const codeSpec = $derived({ title: 'installation settings', ref: cur ? `oci://${cur.ref.split('@')[0]}` : 'settings/pacto', digest: cur?.ref.split('@')[1], cmd: 'pacto block list --kind settings', mcp: 'pacto_block_get {ref: settings}',
    files: [{ name: 'settings.yaml', kind: cur ? `settings version ${ver}` : 'as the installation reads them', text: yaml },
      { name: 'helm-upgrade.sh', kind: 'Helm', text: 'helm upgrade pacto oci://ghcr.io/trianalab/charts/pacto-operator --reuse-values -f settings.yaml' },
      { name: 'helmrelease.yaml', kind: 'Flux HelmRelease', text: `# the HelmRelease that applies Pacto's release\nspec:\n  values:\n${ind(vals, 4)}` },
      { name: 'application.yaml', kind: 'Argo CD Application', text: `# the Application that applies Pacto's release\nspec:\n  source:\n    helm:\n      valuesObject:\n${ind(vals, 8)}` }] });
  // the mockup's delItems for settings: Reset overrides to default plans an empty declaration, every key back to the chart
  // default; the dialog shows what the server answers (pacto block plan settings --values settings.yaml)
  const dels = $derived<DelItem[]>(cur && Object.keys(current).length ? [{ key: 'settings:overrides', label: 'Reset overrides to default', verb: 'Reset', kind: 'settings', name: 'overrides',
    uses: diffOf(current, {}).map(([k, a]) => `${k} ${show(a)} → default ${fields.get(k)?.def === undefined ? 'unknown' : show(fields.get(k)?.def)}`), usesLabel: 'What goes back to the default', sensitive: true, change: { kind: 'settings', values: {} } }] : []);
  // the mockup's agent-scope delItems: Revoke plans that agent access without the one identity a row names, or the whole
  // document (pacto block plan agent-access/<name> --action delete, the name an identity it lists or the document's own);
  // a person decides it, and the dialog shows what the kernel answers
  const scopeOf = (g: BlockView) => `${g.name.charAt(0).toUpperCase()}${g.name.slice(1)} scope`;
  const revokeOf = (g: BlockView): DelItem[] => [
    ...(idsOf(g).length > 1 ? idsOf(g).map((id): DelItem => ({ key: `agent-id:${g.name}|${id}`, label: `Revoke ${id.replace(/^agent:/, "")}`, verb: 'Revoke', kind: 'agent access', name: `${id} from ${scopeOf(g)}`, short: 'Revoke', sensitive: true, usesLabel: 'Impact',
      uses: [`${id} loses this scope's tools at its next call; the other identities keep them`, 'drafts it already proposed stay open; a person decides them', 'the Audit log keeps every call it made'], change: { kind: 'agent-access', name: id, action: 'delete' } })) : []),
    { key: 'agent-scope:' + g.name, label: 'Revoke agent access', verb: 'Revoke', kind: 'agent access', name: scopeOf(g), short: 'Revoke', sensitive: true, usesLabel: 'Impact',
      uses: ['agents with this scope lose its tools at their next call', 'drafts it already proposed stay open; a person decides them', 'the Audit log keeps every call it made'], change: { kind: 'agent-access', name: g.name, action: 'delete' } }];
  const applyPrompt = $derived(promptOf({ kind: 'installation settings', name: 'pacto', goal: `Apply ${plural(pending.length, 'settings change')} to the installation`, cmd: 'pacto block plan settings --values settings.yaml && pacto block publish settings', mcp: 'pacto_block_plan {kind: settings}, then pacto_block_publish', scope: 'plan',
    steps: [`Changes: ${pending.map(([k, a, b]) => `${k} ${show(a)} -> ${show(b)}`).join('; ')}`, 'Run pacto_block_plan (kind settings) and show the diff and its impact.', 'Publish with pacto_block_publish only after a person reviewed it; sensitive settings wait for a second person.'] }));

  // Find a setting: the mockup's live filter over each row's label, key and help; a group with no match hides
  // ?q= (the frame's Level link opens #/settings?q=level) starts the filter
  let find = $state(untrack(() => route.query.get('q') ?? ''));
  const hit = (it: SetItem) => { const s = find.trim().toLowerCase(); return !s || (it.label + ' ' + it.key + ' ' + it.help).toLowerCase().includes(s); };
  const matches = $derived(shownItems.filter(hit).length + (find.trim() ? rest.reduce((n, g) => n + g.fields.map(item).filter(hit).length, 0) : 0));
  let restOpen = $state(false);

  // Export as chart: the mockup's form. pacto export helm reads every cluster with the caller's own kubeconfig, which
  // the dashboard does not hold, so the form writes that command (the agent runs the same) instead of a chart
  let xscope = $state('all'), xto = $state('folder'), xrepo = $state(''), xerr = $state<[string, string] | null>(null), xsaid = $state('');
  const xcmd = $derived(`pacto export helm ${xto === 'oci' ? `--push ${xrepo}` : '-o pacto-installation'}${xscope === 'all' ? '' : ` --context ${xscope} --cluster ${xscope}`}`);
  const XP_RE = /^oci:\/\/[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:\d+)?(\/[a-z0-9]+([._-][a-z0-9]+)*)+$/;
  const xpGo = () => {
    xerr = xto === 'oci' ? (!xrepo ? ['ParameterRequired', 'Type the OCI repository to push to.'] : !XP_RE.test(xrepo) ? ['ArgumentInvalid', 'Use oci://<registry>/<repository> in lowercase, e.g. oci://registry.example.com/platform/pacto-install.'] : null) : null;
    xsaid = xerr ? '' : xcmd;
    if (!xerr) copyText(xcmd, 'pacto export helm copied: run it where your kubeconfig reaches the clusters');
  };

  // Break-glass: the mockup's request form; requesting a grant arrives with the declarative platform update
  let bgWho = $state(''), bgDur = $state('60'), bgReason = $state(''), bgErr = $state(''), bgSaid = $state('');
  let bgIn = $state<HTMLInputElement>();
  // the agent identities the agent access documents name: the identities a grant may be for
  // Edit (#600 M13c2): the agent access form prefilled with the document as published, named as it is, so its plan is
  // the next version of the same document
  const editAgent = (g: BlockView) => {
    const v = g.values ?? {}; const tools = Array.isArray(v.tools) ? (v.tools as unknown[]).map(String) : [];
    try { sessionStorage.setItem('pacto-cf-agent', JSON.stringify({ name: g.name, edit: g.name, mode: tools.includes('pacto_block_plan') ? 'propose' : 'read', ids: idsOf(g).join(', '), envs: Array.isArray(v.environments) ? (v.environments as unknown[]).map(String) : [] })); } catch { /* storage off: the form opens empty */ }
    location.hash = cfHref('agent', 1);
  };
  const idsOf = (g: BlockView) => (Array.isArray(g.values?.identities) ? (g.values.identities as unknown[]).map(String) : []);
  const agentIds = $derived([...new Set((D.agents ?? []).flatMap(idsOf))]);
  $effect(() => { if (!bgWho && agentIds.length) bgWho = agentIds[0]; });
  const bgReq = () => {
    if (!bgWho.trim()) { bgErr = 'Name the agent identity the grant is for.'; bgSaid = ''; return; }
    if (!bgReason.trim()) { bgErr = 'Say why: the incident and why Pacto operations are not enough.'; bgSaid = ''; bgIn?.focus(); return; }
    bgErr = ''; bgSaid = `Requesting break-glass for ${bgWho} arrives with the declarative platform update: nothing was requested.`;
  };
  // #/settings#breakglass lands here as ?open=breakglass: the part it names scrolls into view
  $effect(() => { const o = q.get('open'); if (o) document.getElementById(o)?.scrollIntoView?.({ block: 'start' }); });
  const dl = () => { const a = document.createElement('a'); a.href = URL.createObjectURL(new Blob([yaml], { type: 'text/yaml' })); a.download = 'settings.yaml'; a.click(); URL.revokeObjectURL(a.href); toast('Downloaded settings.yaml'); };
</script>

{#snippet ctl(it: SetItem, f: Field | undefined, x: ReturnType<typeof valueAt>, id: string)}{@const v = f && f.key in edits ? edits[f.key] : x?.v}
  {#if viewer || !f || f.readOnly}<span class="set-ro" id={id} aria-describedby="{id}-h">{setShow(it, x)}</span>{#if f?.readOnly}<small>another document holds it</small>{/if}
  {:else if f.control === 'bool'}<label class="chk set-sw"><input type="checkbox" role="switch" id={id} checked={v === true} aria-describedby="{id}-h" onchange={(e) => set(f, e.currentTarget.checked)}> {v === true ? 'On' : 'Off'}</label>
  {:else if f.control === 'enum' || it.options}<select id={id} aria-label={it.label} aria-describedby="{id}-h" onchange={(e) => set(f, e.currentTarget.value)}>{#if v === undefined || v === null || v === ''}<option value="" selected>{x ? 'not set' : 'unknown'}</option>{/if}{#each it.options ?? f.options as o (o)}<option value={o} selected={String(v) === o}>{it.labels?.[o] ?? o}</option>{/each}</select>
  {:else if f.control === 'number'}<span class="set-num"><input type="number" inputmode="numeric" id={id} value={v ?? ''} aria-label="{it.label}{it.unit ? ' in ' + it.unit : ''}" aria-describedby="{id}-h" onchange={(e) => set(f, e.currentTarget.value)}>{#if it.unit}<span aria-hidden="true">{it.unit}</span>{/if}</span><small>the plan refuses a value out of its range</small>
  {:else if f.key === APPROVERS}{@const L = Array.isArray(v) ? (v as Rule[]) : []}<span class="set-chipbox"><ul class="pe-chips" aria-label={it.label}>{#each L as r, j (j)}<li class="pe-chip"><span title="{r.name} · {r.issuer}">{who(r)}</span><button type="button" aria-label="Remove {who(r)}" onclick={() => setRaw(f, L.filter((_, k) => k !== j))}>×</button></li>{/each}</ul><span class="pe-add"><input id={id} aria-label="Add to {it.label}" placeholder="Add" autocomplete="off" spellcheck="false" aria-describedby="{id}-c" onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addApprover(f, L, e.currentTarget); } }}><button type="button" class="btn sm" onclick={(e) => addApprover(f, L, (e.currentTarget.previousElementSibling as HTMLInputElement))}>Add to {it.label.toLowerCase()}</button></span><small id="{id}-c">{apErr || 'a person who signs in through the OIDC issuer, by email'}</small></span>
  {:else if f.control === 'text' || f.control === 'list'}<input type="text" id={id} value={f.control === 'list' ? (Array.isArray(v) ? v.join(', ') : '') : (v ?? '')} aria-label={it.label} aria-describedby="{id}-h" spellcheck="false" autocomplete="off" onchange={(e) => set(f, e.currentTarget.value)}>{#if f.control === 'list'}<small>Separate values with commas</small>{/if}
  {:else}<span class="set-ro" id={id} aria-describedby="{id}-h">{setShow(it, x)}</span><small>change it in the code: <span class="mono">pacto block plan settings --values settings.yaml</span></small>{/if}
{/snippet}
{#snippet row(it: SetItem)}{@const f = fields.get(it.key)}{@const x = valueAt(it.key, f, cur, host)}{@const id = 'set-' + it.key.replace(/\W+/g, '-')}{@const ch = pending.find(([k]) => k === it.key)}{@const lv = cur && !ch ? host[it.key] : undefined}
  <div class="set-row" class:changed={!!ch} data-skey={it.key} hidden={!hit(it)}><div class="set-l"><b>{it.label}</b>{#if needsPerson(sensitive, it.key)}{' '}<span class="tag dash" title="An agent that proposes this setting gets SettingNeedsPerson, and a second person approves it">a person approves it</span>{/if}{#if it.secret}{' '}<span class="tag">Secret reference</span>{/if}{#if ch}{' '}<span class="tag acc">changed</span>{/if}<span class="set-help" id="{id}-h">{it.help}{#if it.key === 'delivery.breakGlass.enabled'}{' '}<a href="#/settings#breakglass">The operation and its open grants</a>{/if}</span><span class="set-meta"><span class="mono">{it.key}</span> · <span title={x ? x.tip : SRC}>{x ? x.src : 'not read'}</span>{#if x?.prov}{' '}<Pv kind={x.prov} tip={x.tip} />{/if}{#if ch}{' · '}was {show(ch[1])}{/if}</span></div>
    <div class="set-c">{@render ctl(it, f, x, id)}{#if lv && x?.src === 'declared' && show(lv.v) !== show(x.v)}<p class="set-live" data-live-k={it.key}><span class="lv-dot" aria-hidden="true"></span><span>live <b>{show(lv.v)}</b></span><span class="more" title={lv.tip}>read from the installation</span><span class="set-drift"><span class="g g-warn" aria-hidden="true">▲</span> drift: declared {show(x.v)}, live {show(lv.v)}</span>{#if !viewer && !gitops}<span class="set-fix"><button type="button" class="btn sm" onclick={() => fixDrift()}>Fix: re-apply {show(x.v)}</button><button type="button" class="btn sm" onclick={() => f && setRaw(f, lv.v)}>Adopt live</button></span>{/if}</p>{/if}</div></div>
{/snippet}

<PageHeader title="Settings" n="{plural(shownItems.length, 'setting')} · {cur ? `version ${ver}` : 'no version published'}" code={codeSpec}>{#snippet actions()}<AgentPrompt {spec} /><DelMenu items={dels} />{/snippet}</PageHeader><p class="purpose">Pacto's chart values: preview, apply, roll back.</p>
<p class="more schema-src"><Term k="schema" /> from Pacto's settings schema · read from the chart values.schema.json by <Term k="digest" text="digest" /> · <a href="https://pacto.run/latest/installation/" target="_blank" rel="noopener">Reference</a></p>
<p class="more">{#if cur}Values from settings version {ver}{cur.signer ? `, signed by ${cur.signer}` : ''} · <span class="mono">{cur.ref}</span>{:else}No settings declaration is published yet: values from the installation facts Pacto reads, {Object.keys(host).length} read, every other one unknown{/if}</p>
<div class="set-ctx">
  {#if gitops}<p class="callout info">When Argo CD manages this installation (the release carries <span class="mono">app.kubernetes.io/managed-by: argocd</span>), the dashboard does not apply changes here: it gives you the change as code to commit to your Git repository. <a href={withQ(here, { via: '' })}>Back to the Helm installation</a></p>
  {:else}<p class="more">Helm release <span class="mono">pacto</span> · <span class="mono" title="oci://…/pacto-settings, a signed declaration the operator reconciles">signed to OCI</span> · <a href={withQ(here, { via: 'argocd' })}>With Argo CD</a></p>{/if}
  {#if !D.write}<p class="callout warn">You can read every setting and its code. Changing them happens on a local dashboard (<span class="mono">pacto dashboard</span>) or with <span class="mono">pacto block plan settings --values settings.yaml</span>.</p>
  {:else if viewer}<p class="callout warn">You can read every setting and its code. Changing them needs the platform-admin role on this installation. <a href={withQ(here, { as: '' })}>Back to the platform-admin view</a></p>
  {:else}<p class="more">You can edit (platform-admin). <a href={withQ(here, { as: 'viewer' })}>See the page as a reader</a></p>{/if}
</div>
{#if pending.length && !viewer}
  <section class="card set-pend" id="set-pend" aria-labelledby="sp-h"><h2 id="sp-h">{plural(pending.length, 'setting')} changed</h2><ul class="rows">{#each pending as [k, was, now] (k)}<li><span class="t1"><span class="mono">{k}</span>: {show(was)} → <b>{show(now)}</b></span></li>{/each}</ul>{#if personKeys.length}<p class="more">Includes a sensitive setting: a second person approves it before it takes effect.</p>{/if}
    <div class="actions"><button type="button" class="btn primary" disabled={planning} onclick={preview}>Preview the impact</button><button type="button" class="btn" data-setdiscard="1" onclick={discard}>Discard the change</button></div>
    {#if planErr}<p class="ferr" role="alert">{planErr}</p>{/if}
    {#if plan}<section class="set-plan" aria-labelledby="pv-h"><h3 class="h4" id="pv-h">What changes when you apply</h3>
      {#each plan.refusals ?? [] as r (r.code + r.path)}<p class="ferr"><b>{r.code}</b> {r.message}</p>{/each}
      {#if plan.changed?.length}<p class="more">The plan changes {plan.changed.join(', ')}.</p>{/if}
      {#if plan.level}<p class="callout info">Pacto's write scale moves from <b>{plan.level.from}</b> to <b>{plan.level.to}</b>.{#each plan.level.adds ?? [] as a (a)} Adds {a}.{/each}{#each plan.level.stops ?? [] as st (st)} Stops {st}.{/each}</p>{/if}
      {#if plan.ownedBy || gitops}<p class="callout info">{plan.ownedBy || 'Argo CD'} applies Pacto's release, so Pacto applies nothing here: commit this change where it reads the release.</p><div class="actions"><button type="button" class="btn primary" onclick={() => copyText(plan?.declarations ?? setYaml(values()), 'settings.yaml copied')}>Copy settings.yaml for your Git repository</button></div>
      {:else if !plan.refusals?.length}
        {#if !confirming}<div class="actions"><button type="button" class="btn primary" onclick={() => (confirming = true)}>{personKeys.length || plan.personKeys?.length ? 'Send for approval' : 'Apply the change'}</button><AgentPrompt spec={applyPrompt} /></div>
        {:else}<div class="callout info" role="group" aria-labelledby="sv-c"><p id="sv-c">Publish {plural(pending.length, 'setting')} as settings version {Number(ver || 0) + 1}, signed; the operator reconciles it and rolls itself when a key needs a restart. It cannot be undone: to go back, promote an earlier version.</p><div class="actions"><button type="button" class="btn primary" onclick={publish}>Confirm and publish</button><button type="button" class="btn" onclick={() => (confirming = false)}>Cancel</button></div>{#if pubErr}<p class="ferr" role="alert">{pubErr}</p>{/if}</div>{/if}
      {/if}
      {#if plan.declarations}<details class="lbl"><summary>Code</summary><pre class="code">{plan.declarations}</pre></details>{/if}</section>{/if}
    <AgentLine tools={['pacto_block_plan', 'pacto_block_publish']} note="the same diff and impact; sensitive changes need a person" /></section>
{/if}
{#if published}<p class="callout info" role="status">{published.draft ? 'Written as a draft a person accepts with their own signature' : 'Published and signed'}: <span class="mono">{published.ref}</span></p>{/if}
<SelfBanner settings version={cur ? ver : ''} {gitops} history={D.history.map((h) => ({ v: versionOf(h), signer: h.signer ?? '' }))} />
<div class="fc-bar"><span class="seg fc-sw" role="group" aria-label={viewer ? 'Show as' : 'Edit as'}><button type="button" data-fc="form" aria-pressed={!code} onclick={() => navTo(withQ(here, { code: '' }))}>Form</button><button type="button" data-fc="code" aria-pressed={code} onclick={() => navTo(withQ(here, { code: '1' }))}><span aria-hidden="true">{'{ }'}</span> Code</button></span><span class="more">{code ? 'the settings declaration as YAML' : 'the same values as YAML'}</span></div>
{#if code}<div class="fc-code"><!-- svelte-ignore a11y_no_noninteractive_tabindex --><pre class="code" tabindex="0" aria-label="settings.yaml">{yaml}</pre><div class="actions"><button type="button" class="btn sm" onclick={() => copyText(yaml, 'settings.yaml copied')}>Copy</button><button type="button" class="btn sm" onclick={dl}>Download</button></div></div>
{:else}
  <div class="set-find"><label class="fld"><span>Find a setting</span><input type="search" id="set-q" bind:value={find} placeholder="e.g. OIDC, replicas, break glass" autocomplete="off" aria-describedby="set-qn"></label><span class="more" id="set-qn" role="status">{find.trim() ? `${plural(matches, 'setting')} match` : `${plural(shownItems.length, 'setting')} in ${plural(SETG.length, 'group')}${restN ? `, ${restN} more under Every chart value` : ''}`}</span></div>
  {#each SETG as g, gi (g.k)}{@const items = g.items.filter((it) => !D.schema || fields.has(it.key))}{@const any = items.some(hit)}{@const n = pending.filter(([k]) => items.some((it) => it.key === k)).length}
    <details class="fold set-g" data-sg={g.k} open={gi === 0 || n > 0 || q.get('open') === g.k || (!!find.trim() && any)} hidden={!any && !(g.k === 'security' && !find.trim())}><summary><b>{g.t}</b><span class="more">{g.q} · {plural(items.length, 'setting')}{n ? ` · ${n} changed` : ''}</span></summary><div class="fold-b">{#if g.own}<p class="more set-own">{g.own.text} <a href={g.own.href}>{g.own.link}</a></p>{/if}{#each items as it (it.key)}{@render row(it)}{/each}{#if g.k === 'security'}<h3 class="h4" id="set-security">Where the gates sit <span class="more">{gates ? plural(gates.length, 'environment') + ' gated' : 'unknown'}</span></h3>{#if gates}<ul class="rows">{#each gates as vg (vg.into)}<li><span class="t1">Into {vg.into}</span><span class="r">{vg.min} or above refuses</span><span class="s">scans no older than {ageWords(vg.age)} · {vg.rule}</span></li>{:else}<li><span class="t1">No Stage declares a vulnerability gate</span><span class="s">a promote is not judged on vulnerabilities until a Stage sets gates.vulnerabilities</span></li>{/each}</ul>{:else}<p class="more">Pacto could not read the Stages, so which gates judge vulnerabilities is unknown.</p>{/if}<p class="more">Each Stage sets its own gate in <span class="mono">spec.gates.vulnerabilities</span> (minSeverity, maxScanAge). A scan older than its maxScanAge, 168h when unset, reads Unknown and waits for a person.</p>{/if}</div></details>
  {/each}
  {#if restN}{@const anyRest = !!find.trim() && rest.some((g) => g.fields.map(item).some(hit))}
    <details class="fold set-g" data-sg="all" open={anyRest || restOpen} hidden={!!find.trim() && !anyRest} ontoggle={(e) => (restOpen = e.currentTarget.open)}><summary><b>Every chart value</b><span class="more">the rest of values.schema.json · {plural(restN, 'setting')}</span></summary><div class="fold-b">{#if anyRest || restOpen}{#each rest as g (g.key)}{@const its = g.fields.map(item).filter(hit)}{#if its.length}<h3 class="h4">{g.title}</h3>{#each its as it (it.key)}{@render row(it)}{/each}{/if}{/each}{/if}</div></details>
  {/if}
  {#if !D.schema}<p class="more">Pacto could not read the settings kind's schema, so which keys this installation carries beyond these groups is unknown.</p>{/if}
{/if}
<Fold data-sg="history" title="History">{#snippet summary()}{cur ? `version ${ver} is current · ${plural(D.history.length, 'version')}` : 'no settings declaration is published yet'}{/snippet}{#if D.history.length}<ul class="rows">{#each D.history as h, i (h.ref)}{@const d = diffOf(D.history[i + 1]?.values as Values | undefined, h.values as Values | undefined)}<li><span class="t1"><b>version {versionOf(h)}</b>{h.signer ? ` · ${h.signer}` : ''}{#if i === 0}{' · '}<span class="tag ok">current</span>{/if}</span>{#if i > 0 && !viewer && !gitops}<span class="r"><button type="button" class="btn sm" data-act="settings-rollback:{versionOf(h)}">Promote version {versionOf(h)}</button></span>{/if}<span class="s">{i === D.history.length - 1 && !D.history[i + 1] ? 'the first version in this history' : d.length ? d.map(([k, a, b]) => `${k}: ${show(a)} → ${show(b)}`).join('; ') : 'no key changed'} · <span class="mono">{h.ref.split('@')[1]?.slice(0, 19) ?? h.ref}</span></span></li>{/each}</ul>{:else}<p class="more">No settings declaration is published yet. The first plan you apply publishes version 1; until then, <span class="mono">helm history pacto</span> lists the release's revisions.</p>{/if}</Fold>
<AgentLine tools={['pacto_block_get', 'pacto_block_plan', 'pacto_block_publish']} note="plan and apply; a person approves sensitive changes" />

<section class="card set-export" id="set-export" aria-labelledby="sx-h"><h2 id="sx-h" class="h4">Installation <span class="more">Helm release pacto · revision unknown</span></h2>
  <h3 class="h4" id="xp-h">Export as chart</h3><p class="more">Renders everything Pacto installed and governs as a Helm chart you can install again. A Pacto that starts against a cluster installed from it adopts those objects, so its diff is empty.</p>
  <div class="form xp-f" role="group" aria-labelledby="xp-h"><label class="fld"><span>Scope</span><select bind:value={xscope}><option value="all">Whole installation</option>{#each clusters ?? [] as c (c)}<option value={c}>Cluster {c}</option>{/each}</select></label>
    <fieldset class="fld"><legend>Target</legend><label class="chk"><input type="radio" name="xp-to" bind:group={xto} value="folder"> Download a folder</label><label class="chk"><input type="radio" name="xp-to" bind:group={xto} value="oci"> Push to an OCI repository</label></fieldset>
    {#if xto === 'oci'}<label class="fld xp-repo"><span>OCI repository</span><input bind:value={xrepo} placeholder="oci://registry.example.com/platform/pacto-install" autocomplete="off" spellcheck="false" aria-invalid={xerr ? 'true' : undefined} aria-describedby="xp-repo-h xp-repo-e"><small id="xp-repo-h">Signed like every Pacto artifact, versioned by the installation revision and recorded in the Audit log</small>{#if xerr}<p class="ferr" id="xp-repo-e"><b>{xerr[0]}</b> {xerr[1]}</p>{/if}</label>{/if}</div>
  <h4 class="h4">What the chart holds</h4><p class="more">Which objects carry Pacto's ownership labels in {xscope === 'all' ? 'the installation' : xscope} is unknown until the export reads them.</p>
  <p class="callout info">Secrets are exported as references, never values: each one becomes a secret store path or a value the installer supplies.</p>
  <div class="actions"><button type="button" class="btn primary" data-xp-go="1" onclick={xpGo}>{xto === 'oci' ? 'Push the chart' : 'Download the chart'}</button></div>{#if xsaid}<p class="more" role="status">The export reads each cluster with your own credentials, so it runs where your kubeconfig reaches them: <span class="mono">{xsaid}</span></p>{/if}
</section>

<section class="card set-agents" id="set-agents" aria-labelledby="sa-h"><h2 id="sa-h" class="h4">Agents <span class="more">agent access, one document per set of agent identities</span></h2>{#if D.agents === null}<p class="more">Pacto could not read the agent access documents, so which agents may act is unknown.</p>{:else if D.agents.length}<ul class="rows src-insts">{#each D.agents as g (g.ref)}<li class="src-i"><span class="t1"><b>{scopeOf(g)}</b></span><span class="more">{idsOf(g).join(', ') || 'identities unknown'} · {g.signer ? `signed by ${g.signer}` : 'signer unknown'} · operates through Pacto</span><span class="actions"><button type="button" class="btn sm" data-agedit={g.name} aria-label="Edit {scopeOf(g)}" onclick={() => editAgent(g)}>Edit</button><DelMenu items={revokeOf(g)} /></span><span class="s mono">{g.ref}</span></li>{/each}</ul>{:else}<p class="more">No agent access is published: agents act with the scope of the token they connect with.</p>{/if}<a class="btn" href="#/build/new?goal=agent&step=1"><span aria-hidden="true">+</span> New agent access</a>
  <section class="card bg" id="breakglass" aria-labelledby="bg-h"><h3 class="h4" id="bg-h">Break-glass <span class="more">elevated cluster access, time-boxed</span></h3><p class="more">Agents operate through Pacto. When nothing else works, request elevated access: a person approves it, it revokes itself and every step lands in the Audit log.</p>
    <div class="form bg-f"><label class="fld"><span>Agent identity</span>{#if agentIds.length}<select bind:value={bgWho}>{#each agentIds as a (a)}<option value={a}>{a}</option>{/each}</select>{:else}<input bind:value={bgWho} autocomplete="off" spellcheck="false" placeholder="system:serviceaccount:agents:reviewer">{/if}</label><label class="fld"><span>For</span><select bind:value={bgDur}><option value="15">15 min</option><option value="60">1 hour</option><option value="240">4 hours</option></select></label><label class="fld bg-r"><span>Reason</span><input bind:this={bgIn} bind:value={bgReason} autocomplete="off" placeholder="the incident and why Pacto operations are not enough" aria-invalid={bgErr ? 'true' : undefined} aria-describedby="bg-err"></label></div><div class="actions"><button type="button" class="btn" data-bg-req="1" onclick={bgReq}>Request break-glass</button></div>{#if bgErr}<p class="ferr" id="bg-err"><b>ParameterRequired</b> {bgErr}</p>{/if}{#if bgSaid}<p class="more" role="status" data-arrives="511-S9">{bgSaid}</p>{/if}
    {#if grants}<h4 class="h4">Open grants <span class="more">{grants.length}</span></h4><ul class="rows bg-grants">{#each grants as g (g.namespace + '/' + g.name)}<li><span class="t1">{g.asker} <span class="more">{g.role} in {g.in} for {g.minutes} min{g.reason ? ` · ${g.reason}` : ''}</span></span><span class="r">{#if g.state === 'waiting'}<Sw status="wait" word="waits for a person" /> <button type="button" class="btn sm" data-act="approve:{g.namespace}/{g.name}">Approve</button> <button type="button" class="btn sm" data-act="withdraw:{g.namespace}/{g.name}">Revoke</button>{:else}<Sw status="warn" word="active · {left(g)}" /> <span class="more">revokes itself</span>{/if}</span></li>{:else}<li class="more">None.</li>{/each}</ul>
    {:else}<h4 class="h4">Open grants <span class="more">unknown</span></h4><p class="more">Pacto could not read the break-glass operations, so whether one is open is unknown.</p>{/if}<Cli s="pacto delivery inbox" mcp="pacto_delivery_inbox" /></section>
</section>
<AuditSection page={audit} objs={['pacto-settings']} ref="pacto-settings" label="the installation settings" />
