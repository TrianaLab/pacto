<script lang="ts">
  import { exceptionOfRow, rowText, agentAutonomyOfRow } from '../../data/factRows.ts';
  import { EVERY_TEAM } from '../../data/shell/home.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import CodeText from '../../kit/CodeText.svelte';
  import FactList from '../../kit/FactList.svelte';
  import Calm from '../../kit/Calm.svelte';
  import Act from '../../kit/Act.svelte';
  import { docsAt } from '../../kit/docs.ts';
  import { figAttrs } from '../../data/figures.ts';
  import { keyWords, valueSaid } from '../../data/deltaWords.ts';
  import { writtenSaid, waitsFor } from '../../data/changeFlow.ts';
  import { waitsOn } from '../../data/write.ts';
  import { proposedSettings, proposedEdits, unsentEdits } from '../../data/flows/proposed.ts';
  import { draftSaid } from '../../kit/propose.ts';
  import { fact } from '../../data/facts.registry.ts';
  import { may, objRef, viewOnlyFor, when } from '../../kit/acting.ts';
  import ChangeFlow from '../../kit/ChangeFlow.svelte';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { identity } from '../../kit/human.ts';
  import { words } from '../../data/refusal.ts'; // a chart key reads in words under one heading level (flow audit B6)
  const keyTitle = (t: string) => { const w = words(t); return w.charAt(0).toUpperCase() + w.slice(1); };
  import Term from '../../kit/Term.svelte';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import { EMPTY_LINE, AGENTS_HREF } from '../../data/flows/words.ts';
  import { W } from '../../kit/words.ts';
  import { personName } from '../../../lib/format.ts';
  import Fold from '../../kit/Fold.svelte';
  import ExportChart from './ExportChart.svelte';
  // viewSettings() with its setRow(), setHist(), exportSection(), agentSection(), breakGlass() and
  // audSection() (#600, build-07) on the settings kind (511-S9): Pacto's chart values in the groups with Find a
  // setting (its YAML in the header's Code), the pending change, its plan (POST /api/block/plan) and publish (POST /api/block/publish),
  // the History of signed settings declarations with Promote, Export as chart, Agents with break-glass, and the Audit
  // log about the settings declaration. A row reads the newest declaration; with none, what the host reads, else
  // unknown, never a chart default. A caller without settingsWrite reads every value and its code.
  import { untrack } from 'svelte';
  import NoMatch from '../../kit/NoMatch.svelte';
  import PagedList from '../../kit/PagedList.svelte';
  import Ago from '../../kit/Ago.svelte';
  import { draftKindsAt } from '../../data/draftPage.ts';
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import WhoCan from '../../kit/WhoCan.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import type { DelItem } from '../../kit/del.ts';
  import SelfBanner from './SelfBanner.svelte';
  import State from '../../kit/State.svelte';
  import AgentLine from './AgentLine.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import Identifier from '../../kit/Identifier.svelte';
  import { plural, withQ, envHref, detailHref, durDays, daysDur } from '../../kit/kit.ts';
  import { toast } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { changes, mergeEdits, parseInput, show, humanValue, needsPerson, sensitiveKeysFromSchema, type Field, type Values } from '../../../lib/settings.ts';
  import Crumb from '../../kit/Crumb.svelte';
  import { PLATFORM_PARTS, SETTINGS_TAB_NAMES, doorOf, type PlatformPart } from '../../kit/vocab.ts';
  import { SET_HOME_HREF, SET_TAB, groupOfKey, homeOfKey, type SetHome, readSettingsDecl, installSettingsActs, cfHref, SETG, SETI, setMatch, setValuesOf, setShow, setYaml, fieldMap, restOf, versionOf, valueAt, diffOf, type SetItem, type SetDecl, type BlockView, sevWords, scanAgeWords, type VGate } from '../../data/flows/reads.ts';
  installSettingsActs();
  import type { components } from '../../../lib/generated/schema';
  import type { AuditPage } from '../ops/ops.ts';
  import type { Route } from '../../router.ts';
  import { agentLevelOf, agentSaid, WHO_APPROVES } from '../../kit/vocab.ts';

  // home (W5 P2, #706 D13): the one settings editor draws the groups of one home: Settings (the installation's own facts),
  // or a part of Build > The platform (agent access, safety rules, or the data sources' read switches, drawn inside Data sources)
  type Props = { route: Route; inst?: components['schemas']['Fleet.Installation'] | null; audit?: AuditPage | null; clusters?: string[] | null; gates?: VGate[] | null; decl?: SetDecl | null; home?: SetHome };
  let { route, inst = null, audit = null, clusters = null, gates = null, decl = null, home = 'settings' }: Props = $props();
  const onSettings = $derived(home === 'settings');
  // the tabs (W5 P2, #706 D13): People | Registry and signing | Emergency access | Chart values, each the settings groups
  // of home Settings it holds; an old address with ?open=<part> opens the tab that holds it, and Find searches every tab
  const TAB_G: Record<string, string[]> = Object.fromEntries(Object.keys(SETTINGS_TAB_NAMES).map((t) => [t, Object.keys(SET_TAB).filter((g) => SET_TAB[g] === t)]));
  const OPEN_TAB: Record<string, string> = { ...Object.fromEntries(Object.entries(TAB_G).flatMap(([t, gs]) => gs.map((g) => [g, t]))), breakglass: 'emergency', 'set-export': 'chart', history: 'chart', all: 'chart' };
  // a platform part draws every group of its home (agents, safety or sources), with no tabs
  const part = $derived(onSettings ? '' : home.slice('platform/'.length));
  const groupsHere = (t: string) => (part ? SETG.filter((g) => g.home === home).map((g) => g.k) : TAB_G[t] ?? []);
  const homeHref = $derived(SET_HOME_HREF[home]);
  const q = $derived(route.query);
  const gitops = $derived(q.get('via') === 'argocd');
  const here = $derived('#/' + route.seg.join('/'));
  const tab = $derived(part || (TAB_G[route.seg[1] ?? ''] ? route.seg[1] : (OPEN_TAB[q.get('open') ?? ''] ?? 'people')));

  // the settings kind: a publish re-reads it in place
  let fresh = $state<SetDecl | null>();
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
  const dec = $derived(may({ owner: PLATFORM, verb: 'publish' }));
  // RC85: the answer in four, never a boolean: publish (team platform, with the settings write), propose (the change goes
  // to team platform as a draft), read (view-only, or the reader's view) or reading (the answer has not landed: the values
  // show as they are, and WhoCan says once what Pacto reads, never an ask, never view-only)
  const access = $derived(q.get('view') === 'reader' ? 'read' : when(dec, { loading: 'reading', allowed: D.write ? 'publish' : 'read', refused: (r) => (r.ask === 'draft' ? 'propose' : 'read') }));
  const proposing = $derived(access === 'propose');
  const viewer = $derived(!D.write || access !== 'publish');
  // the settings form: a person whose change goes to team platform as a draft edits it too (setViewer); the agents keep
  // their own grant decision (grant, below)
  const setViewer = $derived(access === 'read' || access === 'reading');
  const host = $derived(setValuesOf(inst));
  const rest = $derived(restOf(D.schema));
  // the chart values the groups leave out, counted as the one held figure of the page (the schema this page holds whole)
  const restN = $derived(rest.some((g) => g.fields.length > 0));
  const item = (f: Field): SetItem => ({ key: f.key, label: f.key, help: f.help });
  // R10-06 (RC64): a setting's change in words: its label (never the raw key) and its values by valueSaid (never JSON)
  const keyLabel = (k: string) => SETI.find((it) => it.key === k)?.label ?? keyWords(k);
  const said = (v: unknown) => (v && typeof v === 'object' ? valueSaid(v) : show(v));
  const shownItems = $derived(SETI.filter((it) => !D.schema || fields.has(it.key)));
  const SRC = 'Where the current value comes from';
  // R9-38 (RC81): a setting with no value says what applies instead (its default), never an empty box
  const unsetSaid = (it: SetItem, f: Field) => it.unset ?? (f.def !== undefined && f.def !== '' && f.def !== null ? `not set: the default ${show(f.def)} applies` : 'not set');

  // the pending change: edits over the current declaration (Promote version N plans an earlier version through its confirm)
  let edits = $state<Values>({});
  const current = $derived((cur?.values ?? {}) as Values);
  const pending = $derived(changes(current, [...fields.values()], edits));
  const personKeys = $derived(pending.map(([k]) => k).filter((k) => needsPerson(sensitive, k)));
  const values = (): Values => mergeEdits(current, Object.fromEntries(pending.map(([k, , now]) => [k, now])));
  // R5-04 (RC50): the settings change publishes through the one Review and publish (ChangeFlow): its sentences are the
  // changed settings, each with Remove from draft, then a fresh sign-in, and a person off team platform sends it to them
  // as a draft (kit/propose.ts), the same rule for the default approvers' chips as for every other setting
  const setFlow = createBlockFlow(() => [{ kind: 'settings', values: values() }], { propose: () => (proposing ? dec.who : '') });
  // R7-08 (RC03): a change sent to a team waits for it, from the one write store (data/write.ts pendingOf), so the page
  // never shows the values it holds as if they applied: the header keeps the version in force and each value says who it waits for
  const waiting = $derived(setFlow.proposed || waitsOn('settings:settings'));
  // R10-33 (RC03): after a reload the change sent to team platform is laid over the version in force again, from the one
  // pending store (data/write.ts pendingBody): each proposed value is listed and marked waiting, as the banner says
  let overlaid = false;
  const marked = $derived(pending.length > 0);
  // R16-07 (RC46): what is left to send is the edits the proposal does not hold yet; the values it holds stay marked waiting
  const toSend = $derived(unsentEdits(pending, waiting ? proposedEdits([...fields.keys()], current, proposedSettings()) : {}));
  $effect(() => { if (overlaid || !cur || !waiting || Object.keys(edits).length) return; overlaid = true; edits = proposedEdits([...fields.keys()], current, proposedSettings()); });
  const reset = () => setFlow.reset();
  const set = (f: Field, raw: string | boolean) => { edits = { ...edits, [f.key]: parseInput(f, raw) }; reset(); };
  // Default approvers are owner-signer rules {name, issuer, subject}: a chip is the person the rule matches, and Add makes
  // the rule for a person who signs in through the installation's OIDC issuer (the subject anchored to that one person)
  const APPROVERS = 'declare.defaultApprovers.bootstrap';
  type Rule = { name: string; issuer: string; subject: string };
  const who = (r: Rule) => r.subject.replace(/^\^|\$$/g, '').replace(/\\(.)/g, '$1');
  let apErr = $state('');
  const setRaw = (f: Field, v: unknown) => { edits = { ...edits, [f.key]: v as Values[string] }; reset(); };
  const unset = (k: string) => { const { [k]: _, ...rest } = edits; void _; edits = rest; };
  const addApprover = (f: Field, L: Rule[], el: HTMLInputElement) => {
    const IK = 'dashboard.auth.oidc.issuerURL', p = el.value.trim(), issuer = String(IK in edits ? edits[IK] : (valueAt(IK, fields.get(IK), cur, host)?.v ?? ''));
    if (!/^[^@\s]+@[^@\s]+$/.test(p)) { apErr = p ? 'Name a person by their email.' : 'Type the email of the person to add.'; el.focus(); return; }
    if (!issuer) { apErr = 'Set the OIDC issuer first: a rule names the issuer the person signs in through.'; return; }
    apErr = '';
    if (!L.some((r) => who(r) === p)) setRaw(f, [...L, { name: p.split('@')[0].toLowerCase().replace(/[^a-z0-9-]+/g, '-'), issuer, subject: '^' + p.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '$' }]);
    el.value = '';
  };
  // Fix re-applies the declaration, at once: the current version is published again, with Undo
  const discard = () => { edits = {}; reset(); toast('The change was discarded; nothing was published'); };
  // after a publish the declaration reads again, so the pending list empties against the version just published
  $effect(() => { if (setFlow.published.length && !setFlow.proposed) void readSettingsDecl().then((x) => (fresh = x)); });
  const setNotes = $derived([
    ...(setFlow.plan?.level ? [`Pacto's write scale moves from ${setFlow.plan.level.from} to ${setFlow.plan.level.to}.${(setFlow.plan.level.adds ?? []).map((a) => ` Adds ${a}.`).join('')}${(setFlow.plan.level.stops ?? []).map((x) => ` Stops ${x}.`).join('')}`] : []),
    ...(setFlow.plan?.ownedBy || gitops ? [`${setFlow.plan?.ownedBy || 'Argo CD'} applies Pacto's release. The settings are still published to OCI and the operator applies them${setFlow.plan?.gitOpsPath ? `; ${setFlow.plan.gitOpsPath}` : ''}.`] : []),
    // R15-fields: the publish numbers the version (internal/app block_settings), never a count made here
    'Publishes a new settings version, signed; the operator reconciles it and rolls itself when a key needs a restart. To go back, promote an earlier version.',
  ]);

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
  const applyPrompt = $derived(promptOf({ kind: 'installation settings', name: 'pacto', goal: 'Apply the changed settings to the installation', cmd: 'pacto block plan settings --values settings.yaml && pacto block publish settings', mcp: 'pacto_block_plan {kind: settings}, then pacto_block_publish', scope: 'plan',
    steps: [`Changes: ${pending.map(([k, a, b]) => `${k} ${show(a)} -> ${show(b)}`).join('; ')}`, 'Run pacto_block_plan (kind settings) and show the diff and its impact.', 'Publish with pacto_block_publish only after a person reviewed it; sensitive settings wait for a second person.'] }));

  // Find a setting: the live filter over each row's label, key and help; a group with no match hides
  // ?q= (the frame's Level link opens #/settings?q=level) starts the filter
  let find = $state(untrack(() => route.query.get('q') ?? ''));
  // V25 RC15: the one setting matcher the palette reads too (setMatch: the key in words, so 'break glass' finds breakGlass)
  const hit = (it: SetItem) => setMatch(it, find);
  // the settings Find matches on every tab: the held figure of the search box's matches
  const mine = (it: SetItem) => groupOfKey(it.key)?.home === home;
  const matches = $derived(shownItems.some((it) => mine(it) && hit(it)) || (onSettings && !!find.trim() && rest.some((g) => g.fields.map(item).some(hit))));
  // Find a setting lands on each key's home: a match whose group is edited on another page is that page's link, never a row here
  const elsewhere = $derived(find.trim() ? shownItems.filter((it) => !mine(it) && hit(it)) : []);
  let restOpen = $state(false);

  // the agent identities the agent access documents name
  // Edit (#600 M13c2, M15l): the agent access form prefilled with the document as published, named as it is, so its plan
  // is the next version of the same document; the address names what is edited and the page to return to
  // Let it propose (#600 M16 phase 11): the same edit at the propose level, opened on its review, so publishing it is one click
  // at: the step it opens on (3, Who may connect: a new agent joins the grant of its level, R6-34)
  const editAgent = (g: BlockView, mode = '', at = mode ? 4 : 1) => {
    // RC46 (R11-07): opening an edit keeps no draft: the form opens on the grant as published (CfOther reads it by the
    // address's edit and mode), and a draft is kept from the person's first change
    location.hash = cfHref('agent', at, { edit: g.name, back: AGENTS_HREF, mode });
  };
  // at scale (thousands of grants, long names) the agent access list pages, and a search narrows it by name or identity
  const AG_PER = 25;
  let agq = $state('');
  const agHits = (L: BlockView[]) => { const t = agq.trim().toLowerCase(); return t ? L.filter((g) => `${g.name} ${idsOf(g).join(' ')}`.toLowerCase().includes(t)) : L; };
  const idsOf = (g: BlockView) => (Array.isArray(g.values?.identities) ? (g.values.identities as unknown[]).map(String) : []);
  // #/settings#breakglass lands here as ?open=breakglass: the part it names scrolls into view
  $effect(() => { const o = q.get('open'); if (o) document.getElementById(o)?.scrollIntoView?.({ block: 'start' }); });
</script>

{#snippet ctl(it: SetItem, f: Field | undefined, x: ReturnType<typeof valueAt>, id: string)}{@const v = f && f.key in edits ? edits[f.key] : x?.v}
  {#if setViewer || !f || f.readOnly}<span class="set-ro" id={id} aria-describedby="{id}-h">{setShow(it, x)}</span>{#if f?.readOnly}<small>another document sets it</small>{:else if f && setViewer}<small data-set-why><WhoCan owner={PLATFORM} what="change {it.label}" /></small>{/if}
  {:else if f.control === 'bool'}<label class="chk set-sw"><input type="checkbox" role="switch" id={id} checked={v === true} aria-describedby="{id}-h" onchange={(e) => set(f, e.currentTarget.checked)}> {v === true ? 'On' : 'Off'}</label>
  {:else if f.control === 'enum' || it.options}<select id={id} aria-label={it.label} aria-describedby="{id}-h" onchange={(e) => set(f, e.currentTarget.value)}>{#if v === undefined || v === null || v === ''}<option value="" selected>{x ? 'not set' : 'unknown'}</option>{/if}{#each it.options ?? f.options as o (o)}<option value={o} selected={String(v) === o}>{it.labels?.[o] ?? o}</option>{/each}</select>
  {:else if f.control === 'number'}<span class="set-num"><input type="number" inputmode="numeric" id={id} value={v ?? ''} aria-label="{it.label}{it.unit ? ' in ' + it.unit : ''}" aria-describedby="{id}-h" onchange={(e) => set(f, e.currentTarget.value)}>{#if it.unit}<span aria-hidden="true">{it.unit}</span>{/if}</span><small data-set-range>{f.min != null && f.max != null ? `From ${f.min}${it.unit ? ` ${it.unit}` : ''} to ${f.max}${it.unit ? ` ${it.unit}` : ''}: the plan refuses a value outside it` : f.min != null ? `At least ${f.min}${it.unit ? ` ${it.unit}` : ''}: the plan refuses less` : f.max != null ? `At most ${f.max}${it.unit ? ` ${it.unit}` : ''}: the plan refuses more` : 'The plan checks the value against the settings schema'}</small>
  {:else if f.key === APPROVERS}{@const L = Array.isArray(v) ? (v as Rule[]) : []}<span class="set-chipbox"><ul class="pe-chips" aria-label={it.label}>{#each L as r, j (j)}<li class="pe-chip"><span title="{who(r)} · {r.issuer}">{personName(who(r))}</span><Act action={{ owner: PLATFORM, verb: 'remove', what: `${who(r)} from ${it.label.toLowerCase()}` }} class="linkb" data-ap-remove={who(r)} aria-label="Remove {who(r)} from {it.label.toLowerCase()}" title="Remove {who(r)}" onclick={() => setRaw(f, L.filter((_, k) => k !== j))}>Remove</Act></li>{/each}</ul><span class="pe-add"><input id={id} aria-label="Add to {it.label}" placeholder="Add" autocomplete="off" spellcheck="false" aria-describedby="{id}-c" onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addApprover(f, L, e.currentTarget); } }}><button type="button" class="btn sm" onclick={(e) => addApprover(f, L, (e.currentTarget.previousElementSibling as HTMLInputElement))}>Add to {it.label.toLowerCase()}</button></span><small id="{id}-c">{apErr || 'a person who signs in through the OIDC issuer, by email'}</small></span>
  <!-- R12-37 (RC34): a duration is one number in days, stored as the Go duration the schema takes ("168h" reads 7 days), never free text -->
  {:else if it.dur && f.control === 'text'}{@const d = durDays(v)}<span class="set-num"><input type="number" inputmode="numeric" id={id} value={d ?? ''} placeholder="7" aria-label="{it.label} in days" aria-describedby="{id}-h" data-set-dur onchange={(e) => set(f, daysDur(e.currentTarget.value))}><span aria-hidden="true">days</span></span>{#if v === undefined || v === null || v === ''}<small data-set-default>{unsetSaid(it, f)}</small>{/if}
  {:else if f.control === 'text' || f.control === 'list'}<input type="text" id={id} value={f.control === 'list' ? (Array.isArray(v) ? v.join(', ') : '') : (v ?? '')} aria-label={it.label} aria-describedby="{id}-h" placeholder={unsetSaid(it, f)} spellcheck="false" autocomplete="off" onchange={(e) => set(f, e.currentTarget.value)}>{#if v === undefined || v === null || v === ''}<small data-set-default>{unsetSaid(it, f)}</small>{/if}{#if f.control === 'text' && typeof v === 'string' && humanValue(v) !== v}<small data-set-words>{humanValue(v)}</small>{/if}{#if f.control === 'list'}<small>Separate values with commas</small>{/if}
  {:else}<span class="set-ro" id={id} aria-describedby="{id}-h" title="It changes in the code, under Ask an agent">{setShow(it, x)}</span>{/if}
{/snippet}
{#snippet row(it: SetItem)}{@const f = fields.get(it.key)}{@const x = valueAt(it.key, f, cur, host)}{@const id = 'set-' + it.key.replace(/\W+/g, '-')}{@const ch = pending.find(([k]) => k === it.key)}{@const lv = cur && !ch ? host[it.key] : undefined}
  <div class="set-row" class:changed={!!ch} data-skey={it.key} hidden={!hit(it)}><div class="set-l"><b>{it.label}</b>{#if needsPerson(sensitive, it.key)}{' '}<span class="tag dash" title="An agent cannot change this setting alone: a second person approves it">a person approves it</span>{/if}{#if it.secret}{' '}<span class="tag">Secret reference</span>{/if}{#if ch}{' '}<span class="tag acc" data-set-pill={waiting ? 'waits' : 'changed'}>{waiting ? waitsFor(waiting) : 'changed'}</span>{/if}<span class="set-help" id="{id}-h"><CodeText text={it.help} /></span><!-- R17-17 (RC22): the key is the Code view's (and the row's data-skey), the previous value said in words, never JSON --><span class="set-meta"><span title={x ? x.tip : SRC}>{x ? x.src : 'not read'}</span>{#if ch}{' · '}was {said(ch[1])}{/if}</span></div>
    <div class="set-c">{@render ctl(it, f, x, id)}{#if lv && x?.src === 'declared' && show(lv.v) !== show(x.v)}<p class="set-live" data-live-k={it.key}><span>live <b>{show(lv.v)}</b></span><span class="more" title={lv.tip}>read from the installation</span><span class="set-drift"><span class="g g-warn" aria-hidden="true">▲</span> drift: declared {show(x.v)}, live {show(lv.v)}</span>{#if !viewer}<span class="set-fix"><Act action={{ act: `settings-rollback:${ver}`, ref: objRef('settings', 'pacto') }} class="btn sm">Fix: re-apply {show(x.v)}</Act><button type="button" class="btn sm" onclick={() => f && setRaw(f, lv.v)}>Adopt live</button></span>{/if}</p>{/if}</div></div>
{/snippet}

{#if onSettings}<PageHeader title="Settings" owner={D.write && q.get('view') !== 'reader' ? PLATFORM : undefined} n="The installation's own facts." code={codeSpec} ask={spec} {dels} tabs={{ items: Object.entries(SETTINGS_TAB_NAMES).map(([k, l]): [string, string, null, string] => [l, '#/settings/' + k, null, k]), cur: find.trim() ? '' : tab }}>{#snippet mid()}<SelfBanner version={cur ? ver : ''} unread={!!D.unread?.includes('the published settings versions')} {gitops} history={D.history.map((h) => ({ v: versionOf(h), signer: h.signer ?? '' }))} />{/snippet}</PageHeader>{:else if part !== 'sources'}<Crumb parts={[['Build', '#/build'], [doorOf('platform').t, '#/build/path'], [PLATFORM_PARTS[part as PlatformPart]]]} level="platform" /><PageHeader title={PLATFORM_PARTS[part as PlatformPart]} owner={D.write && q.get('view') !== 'reader' ? PLATFORM : undefined} ask={spec} />{/if}
<!-- R17-06/R17-26 (RC63): one notice per send: while the Review's Result says it waits, the banner does not say it again -->{#if waiting && !setFlow.published.length}<p class="callout warn" role="status" data-set-waits>{writtenSaid({ published: [{ ref: 'settings', draft: true }], unconfirmed: [], proposed: waiting })}. Until then version {ver} stays in force{#if marked}, and a value marked “{waitsFor(waiting)}” below is not applied yet{/if}.</p>{/if}
<!-- R6-40: a draft is listed on the tab it belongs to (data/api/drafts.ts OWNER): agent access on Agents, settings on the rest -->
<!-- each home lists the draft kinds it owns (draftPage OWNER): settings on Settings, agent access on Agent access; Safety rules owns none, its keys' draft is Settings' -->{#if part !== 'sources' && draftKindsAt(homeHref).length}<PendingDrafts page={homeHref} />{/if}
<!-- R14-13 (RC60): a failed read is a failure with Try again (the one State), never "View only" or "not published yet" -->{#if D.unread?.length}<State state="partial" missing={D.unread} what="the settings values and who may change them" retry={() => void readSettingsDecl().then((d) => (fresh = d))} data-set-unread="1" />{:else if part !== 'sources' && ((!D.write && !proposing) || q.get('view') === 'reader')}<p class="callout warn" data-view-only>View only: you can read every setting and its code. {!D.write ? 'Changing them happens on a local dashboard, or with the command under Ask an agent.' : ''}{#if D.write}{' '}<a href={withQ(here, { view: '' })}>Back to the platform-admin view</a>{/if}</p>{/if}
{#if (toSend.length || setFlow.published.length) && !setViewer}
  <section class="card set-pend" id="set-pend" aria-labelledby="sp-h"><h2 id="sp-h">{setFlow.published.length ? 'Settings change' : 'Settings changed'}</h2>{#if personKeys.length}<p class="more">Includes a sensitive setting: a second person approves it before it takes effect.</p>{/if}
    <ChangeFlow flow={setFlow} owner={PLATFORM} kind="settings" name="pacto" home={homeHref} sentences={toSend.map(([k, was, now]) => ({ text: `${keyLabel(k)}: ${said(was)} → ${said(now)}`, remove: () => unset(k) }))} notes={setNotes} done={`The settings are published: the operator reconciles them.`}>
      {#snippet edit()}<ul class="rows">{#each toSend as [k, was, now] (k)}<li><span class="t1">{keyLabel(k)}: {said(was)} → <b>{said(now)}</b></span></li>{/each}</ul><div class="actions"><button type="button" class="btn" data-setdiscard="1" onclick={discard}>{W.discardDraft}</button><AgentPrompt spec={applyPrompt} /></div>{/snippet}
    </ChangeFlow>
    <AgentLine tools={['pacto_block_plan', 'pacto_block_publish']} note="the same diff and impact; sensitive changes need a person" /></section>
{/if}
{#if tab === 'agents' && !find.trim()}<!-- R17-12 (RC101): how far each agent goes on its own has one home, here: every agent (a service exposing tools) with the
     level of each of its Stages, each opening the Stage's Who approves, where it changes (the old Delivery autonomy tab lands here) --><section class="card set-agents" id="set-autonomy" aria-labelledby="sau-h"><h2 id="sau-h" class="h4">How far each agent goes on its own <span class="more" {...figAttrs('agents.autonomy')}><FactFig f={fact('agents.autonomy', {})} /></span></h2><FactList k="agents.autonomy" per={50} page="saup" label="agents and the level of each of their Stages">{#snippet row(r)}{@const { agent: a, env, level: lv } = agentAutonomyOfRow(r)}<li data-agent-autonomy={a}>{#if env}<a class="t1" href="#/stages/{encodeURIComponent(a)}/{encodeURIComponent(env)}" data-agent-who={a + '/' + env}>{a} in {env}</a><span class="s">{lv ? WHO_APPROVES[lv]?.name ?? lv : 'level unknown'}: change it under Who approves</span>{:else}<a class="t1" href="#/services/{encodeURIComponent(a)}">{a}</a><span class="s">no Stage yet: its level is set once it is delivered</span>{/if}</li>{/snippet}{#snippet none()}<Calm data-agents-none="1">No service exposes tools: an agent is a service with an mcp interface.</Calm>{/snippet}</FactList></section><section class="card set-agents" id="set-agents" aria-labelledby="sa-h"><h2 id="sa-h" class="h4">Agents <span class="more">what each agent may do</span></h2>{#if D.agents === null}<p class="more">Pacto could not read the agent access documents, so which agents may act is unknown.</p>{:else if D.agents.length}{@const AG = agHits(D.agents)}{#if D.agents.length > AG_PER || agq}<label class="fld src-q"><span>Find an agent access</span><input type="search" data-agq="1" autocomplete="off" spellcheck="false" aria-describedby="agq-n" bind:value={agq}></label><p class="more" id="agq-n" role="status">{agq.trim() ? (AG.length ? `The agent access that matches "${agq.trim()}" is listed` : `None matches "${agq.trim()}"`) : ""}</p>{/if}<PagedList items={AG} key="agp" per={AG_PER} label="agent access" cls="rows src-insts">{#snippet row(g)}{@const ev = Array.isArray(g.values?.environments) ? (g.values.environments as unknown[]).map(String) : []}<li class="src-i"><span class="t1" title={g.ref}><b>{g.name}</b> <span data-aglevel={agentLevelOf(g.values?.tools)}>{agentSaid(g.values?.tools, ev)}</span></span><span class="more">{idsOf(g).map((x) => x.replace(/^agent:/, '')).join(', ') || 'identities unknown'}{g.signer ? ` · signed by ${identity(g.signer)}` : ''}</span><span class="actions">{#if !setViewer}{#if agentLevelOf(g.values?.tools) === 'read'}<Act action={{ owner: PLATFORM, verb: 'request', what: `agent access ${g.name}` }} class="btn sm" data-agpropose={g.name} aria-label="Let it propose: {g.name}" onclick={() => editAgent(g, 'propose')}>Let it propose</Act>{/if}<Act action={{ owner: PLATFORM, verb: 'request', what: `agent access ${g.name}` }} class="btn sm" data-agedit={g.name} aria-label="Edit {scopeOf(g)}" onclick={() => editAgent(g)}>Edit</Act><DelMenu items={revokeOf(g)} owner={PLATFORM} sm />{/if}</span></li>{/snippet}</PagedList>{:else}<p class="more">No agent access is published: agents act with the scope of the token they connect with.</p>{/if}<!-- U15: the control a person reaches for, giving an agent read-only access, is one click; who may not sees who can -->
<!-- round 3 W34 (RC58): agent access is granted here, the one page for it; a person off team platform gets the same form,
     which drafts the grant for team platform to review, never only "Ask them" -->
<div class="actions">{#if D.write && !viewOnlyFor(grant)}{#each [['read', 'Give an agent read-only access'], ['propose', 'Let an agent propose changes']] as [lv, t], i (lv)}{@const has = (D.agents ?? []).find((g) => agentLevelOf(g.values?.tools) === lv)}{#if has}<Act action={{ owner: PLATFORM, verb: 'request', what: 'agent access' }} class="btn{i ? '' : ' primary'}" data-add-agent={lv} data-add-to={has.name} onclick={() => editAgent(has, '', 3)}>{t}: add it to {has.name}</Act>{:else}<Act action={{ owner: PLATFORM, verb: 'request', what: 'agent access' }} class="btn{i ? '' : ' primary'}" href={cfHref('agent', 1, { mode: lv, back: AGENTS_HREF })} data-add-agent={lv}>{t}</Act>{/if}{/each}{#if when(grant, { loading: true, allowed: false, refused: true })}<span class="more" data-add-agent-draft>{draftSaid(grant, 'grant', 'agent access')}</span>{/if}{:else}<span data-add-agent-denied><WhoCan owner={PLATFORM} what="give an agent access" /></span>{/if}<button type="button" class="btn" data-connect="1">How to connect an agent</button></div></section>{/if}
{#if tab === 'chart'}<p class="more schema-src"><Term k="schema" /> from Pacto's settings schema · read from the installed chart, by <Term k="digest" text="digest" /> · <a href={docsAt('quickstart.md', 'step-1-of-5-install-pacto')} target="_blank" rel="noopener">Reference</a></p>{/if}
  <!-- the read switches on Data sources are one group, folded like every detail (text diet): Find a setting is Settings' and each agent and safety part's -->
  <div class="set-find" hidden={part === 'sources'}><label class="fld"><span>Find a setting</span><input type="search" id="set-q" bind:value={find} placeholder="e.g. OIDC, replicas, emergency access" autocomplete="off" aria-describedby="set-qn"></label><span class="more" id="set-qn" role="status">{find.trim() ? (matches ? (onSettings ? 'Settings that match on every tab are listed below' : 'Settings that match are listed below') : '') : onSettings ? `Settings by group${restN ? `, more under ${SETTINGS_TAB_NAMES.chart} > Every chart value` : ''}` : ''}</span>{#if find.trim() && !matches && !elsewhere.length}<NoMatch q={find.trim()} where="setting" />{/if}</div>
  {#if elsewhere.length}<ul class="rows set-else" data-set-elsewhere>{#each elsewhere as it (it.key)}<li><a class="t1" href={withQ(homeOfKey(it.key), { q: it.label })} data-set-home={it.key}>{it.label}</a><span class="tag">{groupOfKey(it.key)?.home === 'settings' ? 'Settings' : PLATFORM_PARTS[groupOfKey(it.key)!.home.slice('platform/'.length) as PlatformPart]}</span></li>{/each}</ul>{/if}
  {#each SETG.filter((g) => g.home === home && (!!find.trim() || groupsHere(tab).includes(g.k))) as g, gi (g.k)}{@const items = g.items.filter((it) => !D.schema || fields.has(it.key))}{@const any = items.some(hit)}{@const n = pending.some(([k]) => items.some((it) => it.key === k))}
    <details class="fold set-g" data-sg={g.k} open={(gi === 0 && part !== 'sources') || n || q.get('open') === g.k || (!!find.trim() && any)} hidden={!any && !(g.k === 'security' && !find.trim())}><summary><b>{g.t}</b><span class="more">{g.q}{n ? ' · changed' : ''}</span></summary><div class="fold-b">{#if g.own}<p class="more set-own">{g.own.text}{#if g.own.link}{' '}<a href={g.own.href}>{g.own.link}</a>{/if}</p>{/if}{#each items as it (it.key)}{@render row(it)}{/each}{#if g.k === 'security'}<h2 class="h4" id="set-security">Where the gates sit <span class="more" {...figAttrs('settings.gated')}><FactFig f={fact('settings.gated', {})} />{#if fact('settings.gated', {}).state === 'known'}{' '}gated{/if}</span></h2><FactList k="settings.gated" per={50} page="sgp" label="the environments a vulnerability gate guards">{#snippet row(r)}{@const env = rowText(r)}{@const vg = (gates ?? []).find((g) => g.into === env)}<!-- a row is one line plus one chip: the scan age and the rule are its environment's, behind its link --><li>{#if vg}<a class="t1" href={envHref(env)} data-vg-into={env} title="scans no older than {scanAgeWords(vg.th)} · {vg.rule}">Into {env}</a><span class="r">{sevWords(vg.th)} or above refuses</span>{:else}<a class="t1" href={envHref(env)} data-vg-into={env}>Into {env}</a><span class="r more">open it for its gate</span>{/if}</li>{/snippet}{#snippet none()}<p class="more">No Stage declares a vulnerability gate yet.</p>{/snippet}</FactList><p class="more">Each Stage sets its own vulnerability gate: the lowest severity that keeps a version back and the oldest scan it accepts. A scan older than that, 7 days when unset, reads Unknown and waits for a person.</p>{/if}</div></details>
  {/each}
  {#if onSettings && restN && (tab === 'chart' || !!find.trim())}{@const anyRest = !!find.trim() && rest.some((g) => g.fields.map(item).some(hit))}
    <details class="fold set-g" data-sg="all" open={anyRest || restOpen} hidden={!!find.trim() && !anyRest} ontoggle={(e) => (restOpen = e.currentTarget.open)}><summary><b>Every chart value</b><span class="more">the rest of the chart's settings</span></summary><div class="fold-b">{#if anyRest || restOpen}{#each rest as g (g.key)}{@const its = g.fields.map(item).filter(hit)}{#if its.length}<h2 class="h4">{keyTitle(g.title)}</h2>{#each its as it (it.key)}{@render row(it)}{/each}{/if}{/each}{/if}</div></details>
  {/if}
  {#if !D.schema}<p class="more">Pacto could not read the settings kind's schema, so which keys this installation carries beyond these groups is unknown.</p>{/if}
{#if tab === 'safety' && !find.trim()}<section class="sec" id="set-risks" aria-labelledby="sr-h"><h2 class="h4" id="sr-h">Accepted risks</h2><!-- how many is the security lens's figure (its home); this part lists them --><FactList k="security.exceptions" at={EVERY_TEAM} per={50} page="rkp" label="the exceptions in force">{#snippet row(key)}{@const x = exceptionOfRow(key)}<li><a class="t1" href={detailHref('svc', x.svc)}>{x.svc}{x.version ? ' ' + x.version : ''}</a><span class="r">{x.id}</span><span class="s" title={x.reason || undefined}>accepted by {identity(x.signer)}, ends <Ago at={x.expires} /></span></li>{/snippet}{#snippet none()}<p class="more">{EMPTY_LINE.risks}</p>{/snippet}</FactList><p class="more">A risk is accepted from the vulnerability's Why? on Home (Fix > Accept the risk) and expires on its own.</p></section>
{/if}
{#if tab === 'emergency' && !find.trim()}<p class="more" id="breakglass">Emergency access is requested on a Stage (More > Emergency access): a person approves it, it ends on its own and every step lands in the Audit log. The rule above only turns it on or off.</p>{/if}
{#if tab === 'chart'}
<p class="more" id="set-seed">The first-install seed for Path to production is the platform map Pacto starts with: <a href="#/build/path">edit it in Build</a>.</p>
<div class="set-ctx">
  {#if gitops}<p class="callout info">When Argo CD manages this installation (the release carries <span class="mono">app.kubernetes.io/managed-by: argocd</span>), Pacto still publishes each change to OCI as a signed settings declaration and the operator applies it; the Application reads the chart values from that OCI artifact, so Git has no setting. <a href={withQ(here, { via: '' })}>Back to the Helm installation</a></p>
  {:else}<p class="more">Helm release <span class="mono">pacto</span> · <span class="mono" title="oci://…/pacto-settings, a signed declaration the operator reconciles">signed to OCI</span> · <a href={withQ(here, { via: 'argocd' })}>With Argo CD</a></p>{/if}
  {#if D.write && !viewer}<p class="more">You can edit (platform-admin). <a href={withQ(here, { view: 'reader' })}>See the page as a reader</a></p>{/if}
</div>
<Fold data-sg="history" title="History">{#snippet summary()}{cur ? `version ${ver} is current` : 'no settings declaration is published yet'}{/snippet}{#if D.history.length}<ul class="rows">{#each D.history as h, i (h.ref)}{@const d = diffOf(D.history[i + 1]?.values as Values | undefined, h.values as Values | undefined)}<li><span class="t1"><b>version {versionOf(h)}</b>{h.signer ? ` · ${identity(h.signer)}` : ''}{#if i === 0}{' · '}<span class="tag ok">current</span>{/if}</span>{#if i > 0 && !viewer}<span class="r"><Act action={{ act: `settings-rollback:${versionOf(h)}`, ref: objRef('settings', 'pacto') }} class="btn sm">{W.rollBack} to version {versionOf(h)}</Act></span>{/if}<span class="s">{i === D.history.length - 1 && !D.history[i + 1] ? 'the first version in this history' : d.length ? d.map(([k, a, b]) => `${k}: ${show(a)} → ${show(b)}`).join('; ') : 'no key changed'}</span><span class="s"><Identifier full={h.ref} /></span></li>{/each}</ul>{:else}<p class="more">No settings declaration is published yet. The first plan you apply publishes version 1; until then, <span class="mono">helm history pacto</span> lists the release's revisions.</p>{/if}</Fold>
<AgentLine tools={['pacto_block_get', 'pacto_block_plan', 'pacto_block_publish']} note="plan and apply; a person approves sensitive changes" />

<section class="card set-export" id="set-export" aria-labelledby="sx-h"><h2 id="sx-h" class="h4">Installation</h2>
  <ExportChart {clusters} />
</section>
<AuditSection page={audit} objs={['pacto-settings']} ref="pacto-settings" label="the installation settings" />
{/if}
