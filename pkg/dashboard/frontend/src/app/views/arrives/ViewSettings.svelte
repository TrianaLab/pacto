<script lang="ts">
  import * as drafts from '../../data/draftStore.ts';
  import { may } from '../../kit/acting.ts';
  import { send } from '../../data/write.ts';
  import { identity } from '../../kit/human.ts';
  import { words } from '../../data/refusal.ts'; // a chart key reads in words under one heading level (flow audit B6)
  const keyTitle = (t: string) => { const w = words(t); return w.charAt(0).toUpperCase() + w.slice(1); };
  import { publishSigned } from '../../data/freshSignIn.ts';
  import Term from '../../kit/Term.svelte';
  import { canChange, decide, PLATFORM } from '../../../lib/session.svelte.ts';
  import { propose, proposeVerb, proposedSaid } from '../../kit/propose.ts';
  import { W } from '../../kit/words.ts';
  import Fold from '../../kit/Fold.svelte';
  // viewSettings() with its setRow(), setHist(), exportSection(), agentSection(), breakGlass() and
  // audSection() (#600, build-07) on the settings kind (511-S9): Pacto's chart values in the groups with Find a
  // setting (its YAML in the header's Code), the pending change, its plan (POST /api/block/plan) and publish (POST /api/block/publish),
  // the History of signed settings declarations with Promote, Export as chart, Agents with break-glass, and the Audit
  // log about the settings declaration. A row reads the newest declaration; with none, what the host reads, else
  // unknown, never a chart default. A caller without settingsWrite reads every value and its code.
  import { untrack } from 'svelte';
  import NoMatch from '../../kit/NoMatch.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import WhoCan from '../../kit/WhoCan.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import type { DelItem } from '../../kit/del.ts';
  import SelfBanner from './SelfBanner.svelte';
  import AgentLine from './AgentLine.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import { plural, withQ, envHref, detailHref, short } from '../../kit/kit.ts';
  import { copyText, toast } from '../../ui.svelte.ts';
  import { actionSpec, confirmAct } from '../../kit/acting.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { api, type BlockPlan, type BlockPublished } from '../../../lib/api.ts';
  import { changes, mergeEdits, parseInput, show, needsPerson, sensitiveKeysFromSchema, type Field, type Values } from '../../../lib/settings.ts';
  import { readSettingsDecl, installSettingsActs, cfHref } from '../../data/api/arrives.ts';
  installSettingsActs();
  import { SETG, SETI, setMatch, setValuesOf, setShow, setYaml, fieldMap, restOf, versionOf, valueAt, diffOf, type SetItem, type SetDecl, type BlockView } from '../../data/api/settings.ts';
  import type { components } from '../../../lib/generated/schema';
  import type { AuditPage } from '../ops/ops.ts';
  import type { Route } from '../../router.ts';
  import { ageWords, type VGate } from '../../data/api/vulns.ts';
  import { agentLevelOf, agentSaid, draftSaid, DRAFT_HREF } from '../../kit/vocab.ts';

  type Risk = components['schemas']['Fleet.OverviewException'];
  type Props = { route: Route; inst?: components['schemas']['Fleet.Installation'] | null; audit?: AuditPage | null; clusters?: string[] | null; gates?: VGate[] | null; decl?: SetDecl | null; risks?: Risk[] | null };
  let { route, inst = null, audit = null, clusters = null, gates = null, decl = null, risks = null }: Props = $props();
  // the tabs (#600 M16 phase 11): People and access | Agents | Connections | Safety rules | Advanced, each the settings
  // groups it holds; an old address with ?open=<part> opens the tab that holds it, and Find searches every tab
  const TABS = [['people', 'People and access'], ['agents', 'Agents'], ['connections', 'Connections'], ['safety', 'Safety rules'], ['advanced', 'Advanced']] as const;
  const TAB_G: Record<string, string[]> = { people: ['identity', 'owners'], agents: ['agents'], connections: ['oci', 'integrations'], safety: ['security'], advanced: ['profile', 'delivery', 'advanced'] };
  const OPEN_TAB: Record<string, string> = { ...Object.fromEntries(Object.entries(TAB_G).flatMap(([t, gs]) => gs.map((g) => [g, t]))), 'set-agents': 'agents', breakglass: 'safety', 'set-security': 'safety', 'set-export': 'advanced', history: 'advanced', all: 'advanced' };
  const q = $derived(route.query);
  const gitops = $derived(q.get('via') === 'argocd');
  const here = $derived('#/' + route.seg.join('/'));
  const tab = $derived(TAB_G[route.seg[1] ?? ''] ? route.seg[1] : (OPEN_TAB[q.get('open') ?? ''] ?? 'people'));

  // the settings kind: a publish re-reads it in place
  let fresh = $state<SetDecl | null>(null);
  const D = $derived(fresh ?? decl ?? { schema: null, history: [], write: false, agents: null });
  const fields = $derived(fieldMap(D.schema));
  const sensitive = $derived(D.schema ? sensitiveKeysFromSchema(D.schema) : []);
  const cur = $derived(D.history[0]);
  const ver = $derived(versionOf(cur));
  // view only (flow audit C1): the server's settingsWrite and the one canChange check every page reads; a viewer sees no
  // control that changes anything and one sentence that says why
  // W34 RC58: the one agent-access page; may() says whether the grant applies, goes to team platform as a draft, or is asked for
  const grant = $derived(may({ owner: PLATFORM, verb: 'grant', what: 'agent access' }));
  // R4-04 (RC02): the one decision for the settings: team platform publishes them; a person on another team edits them and
  // sends the change to team platform as a draft they review (never only a mailto); a view-only person reads them
  const dec = $derived(decide(PLATFORM));
  const proposing = $derived(dec.mode === 'draft' && q.get('view') !== 'reader');
  const viewer = $derived(q.get('view') === 'reader' || !D.write || !canChange(PLATFORM));
  // the settings form: a person whose change goes to team platform as a draft edits it too (setViewer); the agents keep
  // their own grant decision (grant, below)
  const setViewer = $derived(q.get('view') === 'reader' || dec.mode === 'denied' || (!proposing && viewer));
  let proposed = $state('');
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
  // Fix re-applies the declaration, at once: the current version is published again, with Undo
  const fixDrift = async () => { const id = `settings-rollback:${ver}`; await confirmAct(id, await actionSpec(id)); };
  const discard = () => { edits = {}; reset(); toast('The change was discarded; nothing was published'); };
  const errOf = (e: unknown) => { const x = e as { code?: string; message?: string }; return `${x.code ? x.code + ' ' : ''}${x.message ?? String(e)}`; };
  async function preview() {
    planning = true; reset();
    try { plan = await api.blockPlan({ kind: 'settings', values: values() }); } catch (e) { planErr = errOf(e); } finally { planning = false; }
  }
  async function publish() {
    pubErr = ''; proposed = '';
    if (proposing) {
      try { const joined = await propose([{ kind: 'settings', values: values() }]); proposed = proposedSaid({ team: dec.who }, joined); edits = {}; reset(); } catch (e) { pubErr = errOf(e); }
      return;
    }
    try {
      const p = plan, r = await publishSigned([p], () => send('blockPublish', { kind: 'settings', values: values(), intentDigest: p?.intentDigest ?? '' }));
      if (!r) return;
      published = r; edits = {}; reset();
      fresh = await readSettingsDecl();
    } catch (e) { pubErr = errOf(e); }
  }

  const yaml = $derived(cur ? `# settings version ${ver}, ${cur.ref}\n${setYaml(current)}` : `# No settings declaration is published yet: what the host reads, every other key unknown\n${setYaml(Object.fromEntries(Object.entries(host).map(([k, x]) => [k, x.v])))}`);
  const spec = promptOf({ kind: 'installation settings', name: 'pacto', goal: 'Explain and change how this Pacto installation runs', cmd: 'pacto block list --kind settings', mcp: 'pacto_block_get {ref: settings}', scope: 'read-only',
    steps: ['Read the newest settings declaration with pacto_block_list (kind settings) and the keys it may carry with pacto_block_get (ref settings, detail input_schema).', 'Plan a change with pacto_block_plan (kind settings); a person publishes it, and a sensitive key needs a second person.'] });
  // codeFor('settings'): the values and the snippet for each tool that may apply them, as the CLI's
  // settingsAsCode writes them (pacto block plan settings)
  const ind = (t: string, n: number) => t.split('\n').map((l) => ' '.repeat(n) + l).join('\n');
  const vals = $derived(cur ? setYaml(current) : setYaml(Object.fromEntries(Object.entries(host).map(([k, x]) => [k, x.v]))));
  const codeSpec = $derived({ title: 'installation settings', ref: cur ? `oci://${cur.ref.split('@')[0]}` : 'settings/pacto', digest: cur?.ref.split('@')[1], cmd: 'pacto block list --kind settings', mcp: 'pacto_block_get {ref: settings}',
    files: [{ name: 'settings.yaml', kind: cur ? `settings version ${ver}` : 'as the installation reads them', text: yaml },
      { name: 'helm-upgrade.sh', kind: 'Helm', text: 'helm upgrade pacto oci://ghcr.io/trianalab/charts/pacto-operator --reuse-values -f settings.yaml' },
      { name: 'helmrelease.yaml', kind: 'Flux HelmRelease', text: `# the HelmRelease that applies Pacto's release\nspec:\n  values:\n${ind(vals, 4)}` },
      { name: 'application.yaml', kind: 'Argo CD Application', text: `# the Application that applies Pacto's release\nspec:\n  source:\n    helm:\n      valuesObject:\n${ind(vals, 8)}` }] });
  // delItems for settings: Reset overrides to default plans an empty declaration, every key back to the chart
  // default; the dialog shows what the server answers (pacto block plan settings --values settings.yaml)
  const dels = $derived<DelItem[]>(cur && Object.keys(current).length ? [{ key: 'settings:overrides', label: 'Reset overrides to default', ask: 'Reset overrides to default', verb: 'Reset', kind: 'settings', name: 'overrides',
    uses: diffOf(current, {}).map(([k, a]) => `${k} ${show(a)} → default ${fields.get(k)?.def === undefined ? 'unknown' : show(fields.get(k)?.def)}`), usesLabel: 'What goes back to the default', sensitive: true, change: { kind: 'settings', values: {} } }] : []);
  // the agent-scope delItems: Revoke plans that agent access without the one identity a row names, or the whole
  // document (pacto block plan agent-access/<name> --action delete, the name an identity it lists or the document's own);
  // a person decides it, and the dialog shows what the kernel answers
  const scopeOf = (g: BlockView) => `agent access ${g.name}`;
  const revokeOf = (g: BlockView): DelItem[] => [
    ...(idsOf(g).length > 1 ? idsOf(g).map((id): DelItem => ({ key: `agent-id:${g.name}|${id}`, label: `Revoke ${id.replace(/^agent:/, "")}`, verb: 'Revoke', kind: 'agent access', name: `${id} from ${scopeOf(g)}`, short: 'Revoke', sensitive: true, usesLabel: 'Impact',
      uses: [`${id} loses this agent access's tools at its next call; the other identities keep them`, 'drafts it already proposed stay open; a person decides them', 'the Audit log keeps every call it made'], change: { kind: 'agent-access', name: id, action: 'delete' } })) : []),
    { key: 'agent-scope:' + g.name, label: 'Revoke agent access', verb: 'Revoke', kind: 'agent access', name: scopeOf(g), short: 'Revoke', sensitive: true, usesLabel: 'Impact',
      uses: ['the agents it names lose its tools at their next call', 'drafts it already proposed stay open; a person decides them', 'the Audit log keeps every call it made'], change: { kind: 'agent-access', name: g.name, action: 'delete' } }];
  const applyPrompt = $derived(promptOf({ kind: 'installation settings', name: 'pacto', goal: `Apply ${plural(pending.length, 'settings change')} to the installation`, cmd: 'pacto block plan settings --values settings.yaml && pacto block publish settings', mcp: 'pacto_block_plan {kind: settings}, then pacto_block_publish', scope: 'plan',
    steps: [`Changes: ${pending.map(([k, a, b]) => `${k} ${show(a)} -> ${show(b)}`).join('; ')}`, 'Run pacto_block_plan (kind settings) and show the diff and its impact.', 'Publish with pacto_block_publish only after a person reviewed it; sensitive settings wait for a second person.'] }));

  // Find a setting: the live filter over each row's label, key and help; a group with no match hides
  // ?q= (the frame's Level link opens #/settings?q=level) starts the filter
  let find = $state(untrack(() => route.query.get('q') ?? ''));
  // V25 RC15: the one setting matcher the palette reads too (setMatch: the key in words, so 'break glass' finds breakGlass)
  const hit = (it: SetItem) => setMatch(it, find);
  const matches = $derived(shownItems.filter(hit).length + (find.trim() ? rest.reduce((n, g) => n + g.fields.map(item).filter(hit).length, 0) : 0));
  let restOpen = $state(false);

  // Export as chart: the form. pacto export helm reads every cluster with the caller's own kubeconfig, which
  // the dashboard does not hold, so the form writes that command (the agent runs the same) instead of a chart
  let xscope = $state('all'), xto = $state('folder'), xrepo = $state(''), xerr = $state<[string, string] | null>(null), xsaid = $state('');
  const xcmd = $derived(`pacto export helm ${xto === 'oci' ? `--push ${xrepo}` : '-o pacto-installation'}${xscope === 'all' ? '' : ` --context ${xscope} --cluster ${xscope}`}`);
  const XP_RE = /^oci:\/\/[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:\d+)?(\/[a-z0-9]+([._-][a-z0-9]+)*)+$/;
  const xpGo = () => {
    xerr = xto === 'oci' ? (!xrepo ? ['ParameterRequired', 'Type the OCI repository to push to.'] : !XP_RE.test(xrepo) ? ['ArgumentInvalid', 'Use oci://<registry>/<repository> in lowercase, e.g. oci://registry.example.com/platform/pacto-install.'] : null) : null;
    xsaid = xerr ? '' : xcmd;
    if (!xerr) copyText(xcmd, 'pacto export helm copied: run it where your kubeconfig reaches the clusters');
  };

  // the agent identities the agent access documents name
  // Edit (#600 M13c2, M15l): the agent access form prefilled with the document as published, named as it is, so its plan
  // is the next version of the same document; the address names what is edited and the page to return to
  // Let it propose (#600 M16 phase 11): the same edit at the propose level, opened on its review, so publishing it is one click
  const editAgent = (g: BlockView, mode = '') => {
    const v = g.values ?? {};
    // the agent access form's draft, in the one draft store (data/draftStore.ts), prefilled with the grant as published
    drafts.save('wizard', 'agent', { name: g.name, edit: g.name, mode: mode || agentLevelOf(v.tools), ids: idsOf(g).join(', '), envs: Array.isArray(v.environments) ? (v.environments as unknown[]).map(String) : [] });
    location.hash = cfHref('agent', mode ? 4 : 1, { edit: g.name, back: '#/settings/agents' });
  };
  const idsOf = (g: BlockView) => (Array.isArray(g.values?.identities) ? (g.values.identities as unknown[]).map(String) : []);
  // #/settings#breakglass lands here as ?open=breakglass: the part it names scrolls into view
  $effect(() => { const o = q.get('open'); if (o) document.getElementById(o)?.scrollIntoView?.({ block: 'start' }); });
</script>

{#snippet ctl(it: SetItem, f: Field | undefined, x: ReturnType<typeof valueAt>, id: string)}{@const v = f && f.key in edits ? edits[f.key] : x?.v}
  {#if setViewer || !f || f.readOnly}<span class="set-ro" id={id} aria-describedby="{id}-h">{setShow(it, x)}</span>{#if f?.readOnly}<small>another document holds it</small>{:else if f && setViewer}<small data-set-why><WhoCan owner={PLATFORM} what="change {it.label}" /></small>{/if}
  {:else if f.control === 'bool'}<label class="chk set-sw"><input type="checkbox" role="switch" id={id} checked={v === true} aria-describedby="{id}-h" onchange={(e) => set(f, e.currentTarget.checked)}> {v === true ? 'On' : 'Off'}</label>
  {:else if f.control === 'enum' || it.options}<select id={id} aria-label={it.label} aria-describedby="{id}-h" onchange={(e) => set(f, e.currentTarget.value)}>{#if v === undefined || v === null || v === ''}<option value="" selected>{x ? 'not set' : 'unknown'}</option>{/if}{#each it.options ?? f.options as o (o)}<option value={o} selected={String(v) === o}>{it.labels?.[o] ?? o}</option>{/each}</select>
  {:else if f.control === 'number'}<span class="set-num"><input type="number" inputmode="numeric" id={id} value={v ?? ''} aria-label="{it.label}{it.unit ? ' in ' + it.unit : ''}" aria-describedby="{id}-h" onchange={(e) => set(f, e.currentTarget.value)}>{#if it.unit}<span aria-hidden="true">{it.unit}</span>{/if}</span><small>the plan refuses a value out of its range</small>
  {:else if f.key === APPROVERS}{@const L = Array.isArray(v) ? (v as Rule[]) : []}<span class="set-chipbox"><ul class="pe-chips" aria-label={it.label}>{#each L as r, j (j)}<li class="pe-chip"><span title="{r.name} · {r.issuer}">{who(r)}</span>{#if canChange(PLATFORM)}<button type="button" aria-label="Remove {who(r)}" onclick={() => setRaw(f, L.filter((_, k) => k !== j))}>×</button>{/if}</li>{/each}</ul><span class="pe-add"><input id={id} aria-label="Add to {it.label}" placeholder="Add" autocomplete="off" spellcheck="false" aria-describedby="{id}-c" onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addApprover(f, L, e.currentTarget); } }}><button type="button" class="btn sm" onclick={(e) => addApprover(f, L, (e.currentTarget.previousElementSibling as HTMLInputElement))}>Add to {it.label.toLowerCase()}</button></span><small id="{id}-c">{apErr || 'a person who signs in through the OIDC issuer, by email'}</small></span>
  {:else if f.control === 'text' || f.control === 'list'}<input type="text" id={id} value={f.control === 'list' ? (Array.isArray(v) ? v.join(', ') : '') : (v ?? '')} aria-label={it.label} aria-describedby="{id}-h" spellcheck="false" autocomplete="off" onchange={(e) => set(f, e.currentTarget.value)}>{#if f.control === 'list'}<small>Separate values with commas</small>{/if}
  {:else}<span class="set-ro" id={id} aria-describedby="{id}-h">{setShow(it, x)}</span><small>it changes in the code, under Ask an agent</small>{/if}
{/snippet}
{#snippet row(it: SetItem)}{@const f = fields.get(it.key)}{@const x = valueAt(it.key, f, cur, host)}{@const id = 'set-' + it.key.replace(/\W+/g, '-')}{@const ch = pending.find(([k]) => k === it.key)}{@const lv = cur && !ch ? host[it.key] : undefined}
  <div class="set-row" class:changed={!!ch} data-skey={it.key} hidden={!hit(it)}><div class="set-l"><b>{it.label}</b>{#if needsPerson(sensitive, it.key)}{' '}<span class="tag dash" title="An agent cannot change this setting alone: a second person approves it">a person approves it</span>{/if}{#if it.secret}{' '}<span class="tag">Secret reference</span>{/if}{#if ch}{' '}<span class="tag acc">changed</span>{/if}<span class="set-help" id="{id}-h">{it.help}</span><span class="set-meta"><span class="mono">{it.key}</span> · <span title={x ? x.tip : SRC}>{x ? x.src : 'not read'}</span>{#if ch}{' · '}was {show(ch[1])}{/if}</span></div>
    <div class="set-c">{@render ctl(it, f, x, id)}{#if lv && x?.src === 'declared' && show(lv.v) !== show(x.v)}<p class="set-live" data-live-k={it.key}><span>live <b>{show(lv.v)}</b></span><span class="more" title={lv.tip}>read from the installation</span><span class="set-drift"><span class="g g-warn" aria-hidden="true">▲</span> drift: declared {show(x.v)}, live {show(lv.v)}</span>{#if !viewer}<span class="set-fix"><button type="button" class="btn sm" onclick={() => fixDrift()}>Fix: re-apply {show(x.v)}</button><button type="button" class="btn sm" onclick={() => f && setRaw(f, lv.v)}>Adopt live</button></span>{/if}</p>{/if}</div></div>
{/snippet}

<PageHeader title="Settings" owner={D.write && q.get('view') !== 'reader' ? PLATFORM : undefined} n="Who can do what, and how Pacto connects." code={codeSpec} ask={spec} {dels} tabs={{ items: TABS.map(([k, l]): [string, string, null, string] => [l, '#/settings/' + k, null, k]), cur: tab }}>{#snippet mid()}<SelfBanner version={cur ? ver : ''} {gitops} history={D.history.map((h) => ({ v: versionOf(h), signer: h.signer ?? '' }))} />{/snippet}</PageHeader>
<PendingDrafts page="#/settings" />
{#if (!D.write && !proposing) || q.get('view') === 'reader'}<p class="callout warn" data-view-only>View only: you can read every setting and its code. {!D.write ? 'Changing them happens on a local dashboard, or with the command under Ask an agent.' : ''}{#if D.write} <a href={withQ(here, { view: '' })}>Back to the platform-admin view</a>{/if}</p>{/if}
{#if proposed}<p class="callout ok" role="status" data-set-proposed><span class="g g-ok" aria-hidden="true">✓</span> {proposed} <a href="#/delivery">See it in Delivery</a></p>{/if}
{#if pending.length && !setViewer}
  <section class="card set-pend" id="set-pend" aria-labelledby="sp-h"><h2 id="sp-h">{plural(pending.length, 'setting')} changed</h2><ul class="rows">{#each pending as [k, was, now] (k)}<li><span class="t1"><span class="mono">{k}</span>: {show(was)} → <b>{show(now)}</b></span></li>{/each}</ul>{#if personKeys.length}<p class="more">Includes a sensitive setting: a second person approves it before it takes effect.</p>{/if}
    <div class="actions"><button type="button" class="btn primary" disabled={planning} onclick={preview}>Preview the impact</button><button type="button" class="btn" data-setdiscard="1" onclick={discard}>Discard the change</button></div>
    {#if planErr}<p class="ferr" role="alert">{planErr}</p>{/if}
    {#if plan}<section class="set-plan" aria-labelledby="pv-h"><h3 class="h4" id="pv-h">What changes when you apply</h3>
      {#each plan.refusals ?? [] as r (r.code + r.path)}<p class="ferr" data-code={r.code}>{r.message}</p>{/each}
      {#if plan.changed?.length}<p class="more">The plan changes {plan.changed.join(', ')}.</p>{/if}
      {#if plan.level}<p class="callout info">Pacto's write scale moves from <b>{plan.level.from}</b> to <b>{plan.level.to}</b>.{#each plan.level.adds ?? [] as a (a)} Adds {a}.{/each}{#each plan.level.stops ?? [] as st (st)} Stops {st}.{/each}</p>{/if}
      {#if plan.ownedBy || gitops}<p class="callout info" data-testid="settings-gitops">{plan.ownedBy || 'Argo CD'} applies Pacto's release. The settings are still published to OCI and the operator applies them{plan.gitOpsPath ? `; ${plan.gitOpsPath}` : ''}.</p>{/if}
      {#if !plan.refusals?.length}
        {#if !confirming}<div class="actions"><button type="button" class="btn primary" onclick={() => (confirming = true)}>{personKeys.length || plan.personKeys?.length ? 'Send for approval' : 'Apply the change'}</button><AgentPrompt spec={applyPrompt} /></div>
        {:else}<div class="callout info" role="group" aria-labelledby="sv-c"><p id="sv-c">{#if proposing}{dec.why} Team {dec.who} reviews {plural(pending.length, 'setting')} and publishes them as settings version {Number(ver || 0) + 1}.{:else}Publish {plural(pending.length, 'setting')} as settings version {Number(ver || 0) + 1}, signed; the operator reconciles it and rolls itself when a key needs a restart. It cannot be undone: to go back, promote an earlier version.{/if}</p><div class="actions"><button type="button" class="btn primary" onclick={publish} data-set-verb={proposing ? 'propose' : 'publish'}>{proposing ? proposeVerb({ team: dec.who, why: '' }) : 'Confirm and publish'}</button><button type="button" class="btn" onclick={() => (confirming = false)}>Cancel</button></div>{#if pubErr}<p class="ferr" role="alert">{pubErr}</p>{/if}</div>{/if}
      {/if}
      {#if plan.declarations}<details class="lbl"><summary>Code</summary><pre class="code">{plan.declarations}</pre></details>{/if}</section>{/if}
    <AgentLine tools={['pacto_block_plan', 'pacto_block_publish']} note="the same diff and impact; sensitive changes need a person" /></section>
{/if}
{#if published}<p class="callout info" role="status">{#if published.draft}{draftSaid(published.ref)} <a href={DRAFT_HREF}>Open the Audit log</a>{:else}Published and signed: <span class="mono">{published.ref}</span>{/if}</p>{/if}
{#if tab === 'agents' && !find.trim()}<section class="card set-agents" id="set-agents" aria-labelledby="sa-h"><h2 id="sa-h" class="h4">Agents <span class="more">what each agent may do</span></h2>{#if D.agents === null}<p class="more">Pacto could not read the agent access documents, so which agents may act is unknown.</p>{:else if D.agents.length}<ul class="rows src-insts">{#each D.agents as g (g.ref)}{@const ev = Array.isArray(g.values?.environments) ? (g.values.environments as unknown[]).map(String) : []}<li class="src-i"><span class="t1" title={g.ref}><b>{g.name}</b> <span data-aglevel={agentLevelOf(g.values?.tools)}>{agentSaid(g.values?.tools, ev)}</span></span><span class="more">{idsOf(g).map((x) => x.replace(/^agent:/, '')).join(', ') || 'identities unknown'}{g.signer ? ` · signed by ${identity(g.signer)}` : ''}</span><span class="actions">{#if !viewer}{#if agentLevelOf(g.values?.tools) === 'read'}<button type="button" class="btn sm" data-agpropose={g.name} aria-label="Let {g.name} propose changes" onclick={() => editAgent(g, 'propose')}>Let it propose</button>{/if}<button type="button" class="btn sm" data-agedit={g.name} aria-label="Edit {scopeOf(g)}" onclick={() => editAgent(g)}>Edit</button><DelMenu items={revokeOf(g)} sm />{/if}</span></li>{/each}</ul>{:else}<p class="more">No agent access is published: agents act with the scope of the token they connect with.</p>{/if}<!-- U15: the control a person reaches for, giving an agent read-only access, is one click; who may not sees who can -->
<!-- round 3 W34 (RC58): agent access is granted here, the one page for it; a person off team platform gets the same form,
     which drafts the grant for team platform to review, never only "Ask them" -->
<div class="actions">{#if D.write && grant.ask !== 'access-request'}<a class="btn primary" href={cfHref('agent', 1, { mode: 'read', back: '#/settings/agents' })} data-add-agent="read">Give an agent read-only access</a><a class="btn" href={cfHref('agent', 1, { mode: 'propose', back: '#/settings/agents' })} data-add-agent="propose">Let an agent propose changes</a>{#if !grant.allowed}<span class="more" data-add-agent-draft>{grant.why}</span>{/if}{:else}<span data-add-agent-denied><WhoCan owner={PLATFORM} what="give an agent access" /></span>{/if}<button type="button" class="btn" data-connect="1">How to connect an agent</button></div></section>{/if}
{#if tab === 'advanced'}<p class="more schema-src"><Term k="schema" /> from Pacto's settings schema · read from the chart values.schema.json by <Term k="digest" text="digest" /> · <a href="https://pacto.run/latest/installation/" target="_blank" rel="noopener">Reference</a></p>{/if}
  <div class="set-find"><label class="fld"><span>Find a setting</span><input type="search" id="set-q" bind:value={find} placeholder="e.g. OIDC, replicas, emergency access" autocomplete="off" aria-describedby="set-qn"></label><span class="more" id="set-qn" role="status">{find.trim() ? `${plural(matches, 'setting')} match on every tab` : `${plural(shownItems.length, 'setting')} in ${plural(SETG.length, 'group')}${restN ? `, ${restN} more under Advanced > Every chart value` : ''}`}</span>{#if find.trim() && !matches}<NoMatch q={find.trim()} where="setting" />{/if}</div>
  {#each SETG.filter((g) => !!find.trim() || TAB_G[tab].includes(g.k)) as g, gi (g.k)}{@const items = g.items.filter((it) => !D.schema || fields.has(it.key))}{@const any = items.some(hit)}{@const n = pending.filter(([k]) => items.some((it) => it.key === k)).length}
    <details class="fold set-g" data-sg={g.k} open={gi === 0 || n > 0 || q.get('open') === g.k || (!!find.trim() && any)} hidden={!any && !(g.k === 'security' && !find.trim())}><summary><b>{g.t}</b><span class="more">{g.q} · {plural(items.length, 'setting')}{n ? ` · ${n} changed` : ''}</span></summary><div class="fold-b">{#if g.own}<p class="more set-own">{g.own.text}{#if g.own.link} <a href={g.own.href}>{g.own.link}</a>{/if}</p>{/if}{#each items as it (it.key)}{@render row(it)}{/each}{#if g.k === 'security'}<h2 class="h4" id="set-security">Where the gates sit <span class="more">{gates ? plural(gates.length, 'environment') + ' gated' : 'unknown'}</span></h2>{#if gates}<ul class="rows">{#each gates as vg (vg.into)}<li><a class="t1" href={envHref(vg.into)} data-vg-into={vg.into}>Into {vg.into}</a><span class="r">{vg.min} or above refuses</span><span class="s">scans no older than {ageWords(vg.age)} · {vg.rule}</span></li>{:else}<li><span class="t1">No Stage declares a vulnerability gate</span><span class="s">a promote is not judged on vulnerabilities until a Stage sets gates.vulnerabilities</span></li>{/each}</ul>{:else}<p class="more">Pacto could not read the Stages, so which gates judge vulnerabilities is unknown.</p>{/if}<p class="more">Each Stage sets its own vulnerability gate: the lowest severity that holds a version back and the oldest scan it accepts. A scan older than that, 7 days when unset, reads Unknown and waits for a person.</p>{/if}</div></details>
  {/each}
  {#if restN && (tab === 'advanced' || !!find.trim())}{@const anyRest = !!find.trim() && rest.some((g) => g.fields.map(item).some(hit))}
    <details class="fold set-g" data-sg="all" open={anyRest || restOpen} hidden={!!find.trim() && !anyRest} ontoggle={(e) => (restOpen = e.currentTarget.open)}><summary><b>Every chart value</b><span class="more">the rest of values.schema.json · {plural(restN, 'setting')}</span></summary><div class="fold-b">{#if anyRest || restOpen}{#each rest as g (g.key)}{@const its = g.fields.map(item).filter(hit)}{#if its.length}<h2 class="h4">{keyTitle(g.title)}</h2>{#each its as it (it.key)}{@render row(it)}{/each}{/if}{/each}{/if}</div></details>
  {/if}
  {#if !D.schema}<p class="more">Pacto could not read the settings kind's schema, so which keys this installation carries beyond these groups is unknown.</p>{/if}
{#if tab === 'safety' && !find.trim()}<section class="sec" id="set-risks" aria-labelledby="sr-h"><h2 class="h4" id="sr-h">Accepted risks <span class="more">{risks ? plural(risks.length, 'exception') : 'unknown'}</span></h2>{#if risks === null}<p class="more">Pacto could not read the exceptions in force, so which vulnerabilities are accepted is unknown.</p>{:else if risks.length}<ul class="rows" aria-label="Accepted risks">{#each risks as x (x.service + x.id)}<li><a class="t1" href={detailHref('svc', x.service)}>{x.service}{x.version ? ' ' + x.version : ''}</a><span class="r">{x.id}</span><span class="s">accepted by {identity(x.signer)} until {x.expires.slice(0, 10)}{x.reason ? ` · ${x.reason}` : ''}</span></li>{/each}</ul>{:else}<p class="more">No vulnerability is accepted as a risk on a running revision.</p>{/if}<p class="more">A risk is accepted from the vulnerability's Why? on Home (Fix > Accept the risk) and expires on its own.</p></section>
<p class="more" id="breakglass">Emergency access is requested on a Stage (More > Emergency access): a person approves it, it ends on its own and every step lands in the Audit log. The rule above only turns it on or off.</p>{/if}
{#if tab === 'advanced'}
<p class="more" id="set-seed">The first-install seed for Path to production is the platform map Pacto starts with: <a href="#/build/path">edit it in Build</a>.</p>
<div class="set-ctx">
  {#if gitops}<p class="callout info">When Argo CD manages this installation (the release carries <span class="mono">app.kubernetes.io/managed-by: argocd</span>), Pacto still publishes each change to OCI as a signed settings declaration and the operator applies it; the Application reads the chart values from that OCI artifact, so Git holds no setting. <a href={withQ(here, { via: '' })}>Back to the Helm installation</a></p>
  {:else}<p class="more">Helm release <span class="mono">pacto</span> · <span class="mono" title="oci://…/pacto-settings, a signed declaration the operator reconciles">signed to OCI</span> · <a href={withQ(here, { via: 'argocd' })}>With Argo CD</a></p>{/if}
  {#if D.write && !viewer}<p class="more">You can edit (platform-admin). <a href={withQ(here, { view: 'reader' })}>See the page as a reader</a></p>{/if}
</div>
<Fold data-sg="history" title="History">{#snippet summary()}{cur ? `version ${ver} is current · ${plural(D.history.length, 'version')}` : 'no settings declaration is published yet'}{/snippet}{#if D.history.length}<ul class="rows">{#each D.history as h, i (h.ref)}{@const d = diffOf(D.history[i + 1]?.values as Values | undefined, h.values as Values | undefined)}<li><span class="t1"><b>version {versionOf(h)}</b>{h.signer ? ` · ${identity(h.signer)}` : ''}{#if i === 0}{' · '}<span class="tag ok">current</span>{/if}</span>{#if i > 0 && !viewer}<span class="r"><button type="button" class="btn sm" data-act="settings-rollback:{versionOf(h)}">{W.rollBack} to version {versionOf(h)}</button></span>{/if}<span class="s">{i === D.history.length - 1 && !D.history[i + 1] ? 'the first version in this history' : d.length ? d.map(([k, a, b]) => `${k}: ${show(a)} → ${show(b)}`).join('; ') : 'no key changed'} · <code class="mono">{short(h.ref.split('@')[1] ?? h.ref)}</code></span></li>{/each}</ul>{:else}<p class="more">No settings declaration is published yet. The first plan you apply publishes version 1; until then, <span class="mono">helm history pacto</span> lists the release's revisions.</p>{/if}</Fold>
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
<AuditSection page={audit} objs={['pacto-settings']} ref="pacto-settings" label="the installation settings" />
{/if}
