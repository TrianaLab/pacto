<script lang="ts">
  import { sameTeam } from '../../../lib/team.ts';
  import FactList from '../../kit/FactList.svelte';
  import { keyedRow, rowText } from '../../data/factRows.ts';
  import { IMPORT_DOOR } from '../../data/flows/found.ts';
  import { DOOR_TITLE } from '../../kit/doors.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { docsAt } from '../../kit/docs.ts';
  import { focusField } from '../../kit/post.ts';
  import { hrefFor } from '../../router.ts';
  import { figAttrs } from '../../data/figures.ts';
  import { writtenSaid } from '../../data/changeFlow.ts';
  import { fact, homeOf as homeOfFact } from '../../data/facts.registry.ts';
  import { EMPTY_LINE } from '../../data/flows/words.ts';
  import { untrack } from 'svelte';
  import Act from '../../kit/Act.svelte';
  import SchemaForm, { labelOf, inSentence, leaves, limitsSaid, valuesOf, flat, type FormSlot, type JsonSchema } from '../../kit/SchemaForm.svelte';
  import { withoutAgentHints } from '../../data/refusal.ts';
  import ChangeFlow from '../../kit/ChangeFlow.svelte';
  import { platformFields, readBlock, isDeclared, type FoundCatalog, readInterfaces, interfaceStart, type Iface, type AdapterChoice, CF_KINDS, cfHref, cfKind, cfLoad, cfSave, cfKept, cfNew, cfFound, cfPickKey, cfStarters, cfTabs, cfStepOf, cfIfaces,  cfOwnPick, cfChartPick, offerAcceptHref, cfRunPick, cfChange, cfYaml, type CfPick, type Release, type PlatformMap } from '../../data/flows/reads.ts';
  import { cfCollected, collectedSaid } from './arrives.ts';
  import { planFiles, unreadOf } from '../../data/changeFlow.ts';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { planChange } from '../../data/flows/reads.ts';
  import { availChanges, renameAvail } from '../../data/builder/avail.ts';
  import { cfRepick, cfSteps, cfFoundWhere, writtenMapSaid } from '../../data/builder/reads.ts';
  import { proposalOf } from '../../kit/propose.ts';
  import { FieldCheck, ruleCheck } from '../../kit/fieldCheck.svelte.ts';
  import { validation, required, form } from '../../kit/validation.ts';
  // cfView() (#600, M10b): one create goal, its four steps and the rail of what the request creates. An
  // offering and a golden path, the two kinds the kernel plans today, start from a release that runs, a starter, an
  // interface (an offering only: the adapter each environment binds is picked in Where can teams use it) or a
  // reference you point to (a template Pacto found is picked like any other start), and Review and publish is the one
  // ChangeFlow: it plans the draft through POST /api/block/plan and publishes the plan you reviewed through POST
  // /api/block/publish, its sentences every value the steps collected with where each is kept (R5-03, R5-04). Agent access walks the same four steps in CfOther; environments and gates are edited in Build > Path to production.
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import { BUILD_GOALS, COMBINE, doorOf } from '../../kit/vocab.ts';
  import CfStepper from './CfStepper.svelte';
  import CfOther, { type CfOtherRail } from './CfOther.svelte';
  import KdHist from '../offerings/KdHist.svelte';
  import CombineResult from './CombineResult.svelte';
  import AvailEdit from './AvailEdit.svelte';
  import OverlayChoices from './OverlayChoices.svelte';
  import { overlayAt } from '../../data/builder/overlay.ts';
  import EntityPick from '../../kit/EntityPick.svelte';
  import { plural, fmt, orList, q, localTime } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { actor, PLATFORM } from '../../../lib/session.svelte.ts';
  import { toast, type CodeSpec } from '../../ui.svelte.ts';

  type Props = { goal: [string, string, string, string]; step: number; use?: string; cat?: FoundCatalog | null; releases?: (Release[] & { total?: number }) | null; teams?: string[] | null; map?: PlatformMap; registry?: string };
  let { goal, step, use = '', cat = null, releases = null, teams = null, map = null, registry = '' }: Props = $props();
  const [k, label, what, kind] = $derived(goal);
  const builds = $derived(CF_KINDS.includes(k));
  // From blocks you combined (?tab=combined): the selection the service builder kept becomes one composed offering (CombineResult.svelte)
  const combined = $derived(builds && q().get('tab') === 'combined');
  // R9-25 (RC67): the steps' names, from what each collects for this kind
  const STEPS = $derived(cfSteps(k));
  // the door this flow sits behind (Build has three doors): its crumb, so the way back is the door it was opened from
  const door = $derived(doorOf(BUILD_GOALS[k]?.[0] ?? 'catalog'));

  // the draft lives in the session, one goal at a time, so a reload or a step back keeps every choice
  // svelte-ignore state_referenced_locally
  let d = $state(cfLoad(goal[0]));
  $effect(() => { if (d.goal !== k) { d = cfLoad(k); typed = cfKept(k); } });
  // RC46 (R11-07): the draft is kept from the person's first input (a typed or changed field, a pick), never on a visit:
  // what the page sets by itself as it opens (the first tab, a step's address) writes nothing
  // svelte-ignore state_referenced_locally
  let typed = $state(cfKept(goal[0]));
  const input = () => { typed = true; };
  // R12-18 (RC03): once the change is sent the write path took the draft out of this browser (draftStore heard); the page
  // still holding it never saves it back
  $effect(() => { const s = $state.snapshot(d); if (typed && !untrack(() => flow.published.length)) cfSave(s); });
  let touched = $state<Record<string, boolean>>({});
  // the steps a Continue was tried on live in the draft, so a reload keeps the errors it showed
  const tried = $derived(d.tried ?? {});

  const found = $derived(cfFound(k, cat, releases ?? []));
  // the offerings Pacto found running (what clusters can create, a Crossplane XRD among them): brought in from The catalog
  // alone, each on its one accept path (unified audit round 1, U42); here they are counted and pointed to
  const foundOffers = $derived(k === 'offer' ? (cat?.offerings ?? []).filter((o) => o.prov === 'inferred') : []);
  const BRING_IN = '#/build/catalog?open=bring-in';
  const rest = $derived(k === 'offer' ? fact('offerings.found', {}) : null);
  // an old Accept address (the create flow with ?use=<a found offering>) lands on that accept path, its other query kept
  // (once: the address it leaves is read as it was, never the one it lands on)
  let sentOn = false;
  // No, build it here: the kinds a producer such as Crossplane defines (its XRDs), the found offerings a cluster can create
  const creatable = $derived(foundOffers.filter((o) => o.xrd));
  const starters = $derived(cfStarters(k));
  // the starter offerings by group: the served facts (pkg/facts starter.groups, starter.offerings over catalog/starter), so
  // a group's heading and its cards are one answer
  // RC12: each group's cards are its served starter.offerings rows, the answer its figure counts (a row the starter
  // catalog does not hold is named, never dropped); a group known to hold none is left out
  // a starter already declared in the catalog cannot be published again from here (NameTaken): its card says so before the
  // pick and opens its page, where Edit changes it (path coverage, root cause 3). Read per starter name, once each.
  // null while Pacto reads whether the catalog has it: the card waits, so nobody picks a starter already in the catalog
  let held = $state<Record<string, boolean | null>>({});
  $effect(() => { if (!builds || d.tab !== 'starter') return; const g = k; for (const s of starters) if (untrack(() => !(s.id in held))) { held[s.id] = null; isDeclared(g, s.id).then((v) => { held[s.id] = !!v; }, () => { held[s.id] = false; }); } });
  const heldHref = (id: string) => `#/${k === 'offer' ? 'offerings' : 'golden-paths'}/${encodeURIComponent(id)}`;
  // step 1's tabs: only the starts this kind's review plans (cfTabs), so no choice here is refused there (round 9 B4)
  const tabs = $derived(cfTabs(k));
  $effect(() => { if (builds && !tabs.includes(d.tab)) d.tab = tabs[0]; });
  // From an interface: the interfaces Pacto reads, and for the one picked its pinned reference and adapters
  let ifaces = $state<Iface[] | null>();
  $effect(() => { if (k === 'offer') void Promise.resolve().then(readInterfaces).then((x) => (ifaces = x), () => (ifaces = null)); });
  const ifacePicks = $derived(cfIfaces(ifaces ?? null));
  let ifStart = $state<{ ref: string; adapters: AdapterChoice[] } | null | undefined>(undefined);
  $effect(() => { const p = d.pick; if (p?.src !== 'iface') return; ifStart = undefined; void Promise.resolve(p.id).then(interfaceStart).catch(() => null).then((x) => { if (d.pick?.id !== p.id) return; ifStart = x; d.ifaceRef = x?.ref ?? ''; }); });
  const envNames = $derived([...new Set((map?.rungs ?? []).map((r) => r.name))]);
  // R5-37 (RC67): the choices step reads the input schema of the source the offering builds from: an interface's core
  // (pacto block get <ref> --detail input_schema), each field with its type, default and limits; a pick that names its
  // parameters lists those. undefined while Pacto reads it, null when it could not
  let srcSchema = $state<JsonSchema | null | undefined>(undefined);
  $effect(() => { const r = d.pick?.src === 'iface' ? d.ifaceRef ?? '' : ''; srcSchema = undefined; if (!r) return; void Promise.resolve().then(() => readBlock({ ref: r, detail: 'input_schema' })).then((x) => { if ((d.ifaceRef ?? '') === r) srcSchema = (x.inputSchema ?? null) as JsonSchema | null; }, () => { if ((d.ifaceRef ?? '') === r) srcSchema = null; }); });
  const choices = $derived<{ k: string; says: string }[]>(d.pick?.params.length ? d.pick.params.map((k2) => ({ k: k2, says: '' })) : srcSchema ? leaves(srcSchema).map((l) => ({ k: l.k, says: [Array.isArray(l.s.type) ? l.s.type.join(' or ') : l.s.type ?? '', l.required ? 'required' : l.s.default !== undefined ? `default ${JSON.stringify(l.s.default)}` : 'optional', limitsSaid(l.s)].filter(Boolean).join(' · ') })) : []);
  const setAdapter = (env: string, ref: string) => { if (env === '' && ref !== d.adapters?.['']) d.adapterValues = {}; d.adapters = { ...(d.adapters ?? {}), [env]: ref }; touched.adapter = true; flow.reset(); };
  // R6-14 (RC67): the adapter builds the offering, so the wizard asks for every value the adapter leaves to the platform
  // (its platform-owned fields, the one rule platformFields, as Change adapter reads it): read from the adapter's input
  // schema as it is picked, drawn under the pick, kept in the one planned change (cfChange adapterValues). undefined while
  // Pacto reads it, null when it could not
  let adSchema = $state<JsonSchema | null | undefined>(undefined);
  // the fields of the adapter's input schema that name another block, as the server serves them (inputSlots)
  let adSlots = $state<FormSlot[]>([]);
  $effect(() => { const r = d.pick?.src === 'iface' ? d.adapters?.[''] ?? '' : ''; adSchema = undefined; if (!r) return; void Promise.resolve().then(() => readBlock({ ref: r, detail: 'input_schema' })).then((x) => { if ((d.adapters?.[''] ?? '') === r) { adSchema = platformFields(x.inputSchema as never) as JsonSchema; adSlots = x.inputSlots ?? []; } }, () => { if ((d.adapters?.[''] ?? '') === r) adSchema = null; }); });
  const adFields = $derived(adSchema ? leaves(adSchema) : []);
  // the form's values as typed, and back into the draft as JSON typed by the schema
  const adVals = $derived(Object.fromEntries(Object.entries(d.adapterValues ?? {}).map(([f, v]) => { try { const x: unknown = JSON.parse(v); return [f, Array.isArray(x) ? JSON.stringify(x) : String(x)]; } catch { return [f, v]; } })));
  const setAd = (vals: Record<string, string>) => { const typed = adSchema ? valuesOf(adSchema, vals) : {}; d.adapterValues = Object.fromEntries(Object.entries(flat(typed as Record<string, unknown>)).map(([f]) => [f, JSON.stringify(f.split('.').reduce<unknown>((m, x) => (m as Record<string, unknown>)?.[x], typed))])); flow.reset(); };
  // R12-09 (RC05): the adapter form writes into one live object as typed (adForm, which SchemaForm's inputs mutate), and the
  // missing-field check reads that same object under the same keys, so Continue follows the input, never a copy it never
  // wrote (the form wrote a derived copy, so Region, Security groups and Subnet group filled left Continue off). The draft
  // keeps it as typed JSON (setAd) on each committed change and before Continue.
  let adForm = $state<Record<string, string>>({});
  let adFor = '';
  $effect.pre(() => { const key = `${d.goal}|${d.adapters?.[''] ?? ''}`; if (key !== adFor) { adFor = key; adForm = untrack(() => ({ ...adVals })); } });
  // R15-forms (H5): what the adapter form holds is kept in the draft as it is typed, so the one draft store holds every
  // value the steps collected and moving between steps drops nothing (the dirty-form guard reads the store's save)
  $effect(() => { const v = $state.snapshot(adForm); if (adSchema && untrack(() => JSON.stringify(v) !== JSON.stringify(adVals))) untrack(() => setAd(v)); });
  // how it is built: the adapter every environment binds and each value it needs with no default are present (required(),
  // the one client rule, in the steps' one result below); whether a value holds is the plan's verdict
  const adNeeded = $derived(adFields.filter((l) => l.required && l.s.default === undefined));
  const buildRules = () => [required('adapter', d.adapters?.[''], `the adapter that builds ${d.pick?.id ?? 'it'} in every environment`, d.pick?.src === 'iface'), ...adNeeded.map((l) => required('ad.' + l.k, adForm[l.k], labelOf(l.k).toLowerCase()))];
  const built = $derived(validation(buildRules()));
  // ?use= starts from what a suggestion or a palette tile named, once per draft: what Pacto found first, then a starter;
  // src:id names one source exactly (run:postgres-legacy, a running release)
  // (every Accept button lands here with ?use=, #600 M15l D1: it replaces an older pick the session kept, once per address)
  const named = (x: CfPick) => x.id === use || `${x.src}:${x.id}` === use;
  // R5-04 (RC50): what Pacto found (a template a portal holds) is picked like any other start and goes through the same four
  // steps and the one Review and publish; an Accept that names it (?use=, D1) picks it at once
  const useIt = $derived(use ? found.find(named) ?? starters.find(named) : undefined);
  let usedFor = '';
  // a ?use= link opens the picker on its item (path coverage G1, G6) and picks it, so every entry point lands on the same draft
  $effect(() => { const it = useIt; if (it && use !== usedFor) { usedFor = use; d.tab = it.src === 'starter' ? 'starter' : 'found'; if (!(d.pick && named(d.pick))) { touched.name = false; d.name = ''; pick(it); } } });

  // freeing: the picked name is being moved to a free one, so its NameTaken is not the person's to fix yet (path-graph: a
  // pick showed "agent-sandbox is already in the catalog" for the moment before agent-sandbox-2 landed)
  let freeing = $state(false);
  // the field a validation reason names, brought into view and focused (the Review's Fix it and Continue's Go to it alike)
  // a field that is a group (step 1's list of golden paths) takes the focus on its first control, so the click lands somewhere
  const goField = (f: string) => { const el = document.querySelector<HTMLElement>(`[data-cff="${CSS.escape(f)}"]`) ?? document.querySelector<HTMLElement>(`[name="${CSS.escape(f)}"]`); const FOC = 'input:not([type=hidden]), select, textarea, button, a[href], [tabindex]:not([tabindex="-1"])'; const t = el && !el.matches(FOC) ? (el.querySelector<HTMLElement>(`:is(${FOC}):not(:disabled)`) ?? el) : el; if (t) void focusField(() => t, 1); };
  // R15-forms (RC05): the name and the version are judged by the server's name and version rules (POST /api/field-check) as
  // they are typed; a new block's name is refused when the catalog holds one of its kind under it (#600 M15l D2: Edit on its
  // page is the one way to change a block): NameTaken, said by the server.
  const nc = new FieldCheck(() => (builds && d.pick ? ruleCheck('name', cfKind(k), d.name, 'name', { new: !freeing, accept: k === 'offer' && d.pick.src === 'found' && d.pick.start.inferred ? d.pick.id : '' }) : null));
  const vc = new FieldCheck(() => (builds ? ruleCheck('version', `the ${cfKind(k).replace('-', ' ')}`, d.version, 'version') : null));
  // a Helm chart you point to (Your own): the server's chartRef rule reads it as it is typed (a reference with no version,
  // one Pacto cannot read); only a reference it holds is read into a pick
  const rc = new FieldCheck(() => (k === 'offer' && d.tab === 'own' && d.ownMode === 'have' && d.ownRef.trim() ? ruleCheck('chartRef', 'chart', d.ownRef, 'ownRef') : null));
  // the owner names a team Pacto reads: the server's entity rule, as it is typed (EntityPick shows it)
  const oc = new FieldCheck(() => (builds && d.owner.trim() ? ruleCheck('entity', 'team', d.owner, 'owner') : null));
  // R16-08 (RC05): the draft's plan, the check its publish runs, as it is typed: each refusal at the step and field its path
  // names (cfStepOf; a path no step sets is the review's own, 'plan'), planned as the flow plans it (a proposal as its ask, read as the check starts so a session refresh never re-runs it), so a step's Continue waits on what the plan cannot use
  // there (no owner, a template it cannot read or name) and no step is ticked over a mistake only step 4 used to say
  const pc = new FieldCheck(() => { if (!builds || !d.pick || step >= 4) return null; const c = cfChange(d), asking = untrack(() => !!flow.proposeTo); return () => planChange(c as never, asking).then((p) => p.refusals ?? []); }, (p) => { const w = overlayAt(p); return w ? `${w.env}:${w.field}` : cfStepOf(p).f || 'plan'; });
  // R15-forms (RC05, survivor 2): the steps' one validation result, made only of the server's checks (the name, the version,
  // the owner) and the presence of what a person picks or types (required()): no mistake of the draft is judged here. What
  // only the plan knows (a first publish's owner, the interface's pinned reference, the adapter's values) is the plan's
  // refusal on Review, linked to the step its path names (cfStepOf).
  const wv = $derived(validation([
    required('pick', d.pick?.id, d.goal === 'offer' ? 'what to offer: pick it' : 'the template to start from: pick it'),
    ...nc.rules, ...vc.rules, ...buildRules(), ...oc.rules,
    // (on Review the flow's own plan of the same change says it, pErrs, so pc checks only the steps before it: said once)
    ...pc.rules,
  ]));
  // the step a field is set on (a check still running holds the step on screen); the code a field's refusal carries
  const stepOf = (f: string) => (f === '' ? at : f === 'pick' || f === 'name' ? 1 : f === 'version' || f === 'overlay' || f.includes(':') ? 2 : f === 'owner' || f === 'adapter' || f.startsWith('ad.') ? 3 : 4);
  const codeAt = (f: string) => [...nc.at(f), ...vc.at(f), ...oc.at(f), ...pc.at(f)][0]?.code ?? (wv.of(f) ? 'ParameterRequired' : '');
  const stepWhy = (n: number) => wv.reasons.find((r) => stepOf(r.field) === n)?.why ?? '';
  // a later step with nothing picked opens step 1 and says why, as the gate note does (a ?use= pick lands first)
  // a pick whose own step still refuses it (a name already in the catalog) holds the flow there too: the later steps never
  // say a step 1 mistake
  // (a check still running is no mistake of the pick: it never sends the reader back)
  const gated = $derived(builds && step > 1 && (!d.pick || !!nc.of('name')) && !useIt);
  // gatedAt: the address step the gate sent back to step 1, kept there until the reader moves on (a pick alone never jumps
  // ahead to that step); the gate rewrites the address without a reload, so the page reads its data once
  let gatedAt = $state(-1);
  $effect(() => { const f = () => (gatedAt = -1); addEventListener('hashchange', f); return () => removeEventListener('hashchange', f); });
  const at = $derived(gated || gatedAt === step ? 1 : step);
  $effect(() => { if (gated) { gatedAt = step; history.replaceState(null, '', cfHref(k, 1) + '&why=first'); } });
  // the address of that redirect says why it landed here (?why=first): step 1 keeps the note until something is picked
  // why is read first, every time, so the address check (data/urlParams.ts) never calls it a name this page ignores
  const backed = $derived.by(() => { const why = q().get('why') === 'first'; return at === 1 && !d.pick && (gated || gatedAt === step || why); });
  // a mistake shows once its step was tried or its field touched, and never before its step: a later step's field (the
  // owner of a first publish) is not an error of the pick (path coverage, root cause 3)
  const shows = (f: string) => (touched[f] || tried[stepOf(f)] || codeAt(f) === 'NameTaken') && stepOf(f) <= at;
  // Where and who starts with your team as the owner: team platform when you are on it, else your one team
  // (from Choices on: the plan of an offering's defaults needs its owner to judge them, D2)
  $effect(() => { if (builds && at >= 2 && !d.owner && !touched.owner) { const t = actor().teams; d.owner = t.some((x) => sameTeam(x, PLATFORM)) ? PLATFORM : t.length === 1 ? t[0] : ''; } });

  let query = $state('');
  const shown = $derived(found.filter((it) => !query.trim() || (it.title + ' ' + it.says + ' ' + it.tag).toLowerCase().includes(query.trim().toLowerCase())));

  // Not listed? Pick a running release: the targets Pacto reads, by cluster and namespace
  const clusters = $derived([...new Set((releases ?? []).map((r) => r.cluster))]);
  let nlCluster = $state('');
  let nlNs = $state('');
  let nlRel = $state('');
  const nss = $derived([...new Set((releases ?? []).filter((r) => r.cluster === (nlCluster || clusters[0])).map((r) => r.ns))]);
  const rels = $derived([...new Map((releases ?? []).filter((r) => r.cluster === (nlCluster || clusters[0]) && r.ns === (nlNs || nss[0])).map((r) => [r.name, r])).values()]);

  // R9-10 (RC46): a pick of another source is a new draft (cfRepick): nothing the old source set (its adapter, version,
  // values, environments, name hint) carries over; the draft it replaced is offered back once, with Undo
  function pick(it: CfPick) {
    const keep = touched.name && !!d.name;
    const r = cfRepick($state.snapshot(d) as typeof d, it, keep);
    // R16-08: what was picked is the person's choice, so the plan's verdict on it shows at once (a template it cannot read)
    d = r.d; touched.pick = true; flow.reset(); input();
    if (!keep) { freeing = true; void freeName(d.name).finally(() => (freeing = false)); }
    if (r.was?.pick) { const was = r.was; toast(`Started a new draft from ${it.title}. Your draft from ${was.pick!.title} was replaced.`, { act: ['Undo', () => { d = was; }] }); }
  }
  // a name the pick gave (never one the person typed) that another block already has moves to the first free one
  // (agent-sandbox-2, as the builder names a second pacto), so a pick never opens on a NameTaken the person did not make;
  // a typed name is checked as typed. A read that fails leaves the name as picked, and its field says what Pacto read
  async function freeName(base: string) {
    if (!builds || !base) return;
    for (let i = 1; i <= 9; i++) {
      const n = i === 1 ? base : `${base.slice(0, 61)}-${i}`;
      const t = await isDeclared(k, n).catch(() => null);
      if (t == null || touched.name || (d.name !== base && d.name !== n)) return;
      if (!t) { if (d.name !== n) { d.name = n; input(); } return; }
    }
  }
  // a step change (Continue, Back, a step link) starts the new step at its heading: the page at
  // the top and focus on the heading the live region names
  let shownStep = 0;
  $effect(() => { const st = published ? 5 : at; if (shownStep && st !== shownStep) queueMicrotask(() => { scrollTo(0, 0); document.getElementById('cf-h')?.focus(); }); shownStep = st; });
  const next = () => {
    const bad = wv.reasons.find((r) => stepOf(r.field) === at)?.field;
    if (bad !== undefined) { tried[at] = true; queueMicrotask(() => { const el = document.querySelector<HTMLElement>(`[aria-describedby="cf-e-${bad}"]`); if (el) el.focus(); else if (bad.startsWith('ad.')) goField(bad); else document.querySelector<HTMLElement>('[data-cftab][aria-selected="true"]')?.focus(); }); return; }
    if (at === 3 && adFields.length) setAd({ ...adForm });
    location.hash = cfHref(k, at + 1);
  };

  // Review and publish: the plan of the draft, then the publish of the plan you reviewed
  // an offering, golden path or interface is the platform team's: who signed in off it proposes it to them (kit/propose.ts); before the sign-in the flow plans
  // a publish, and blockFlow reads the proposal again once the sign-in says who they are
  // R7-09 (RC46): where it is available goes out in this same Review, as the platform map change availChanges plans
  const flow = createBlockFlow(() => [cfChange(d), ...(k === 'offer' ? availChanges(map, d.availEdits) : [])], { propose: () => (actor().name ? proposalOf(PLATFORM)?.team ?? '' : '') });
  const plan = $derived(flow.plan);
  const busy = $derived(flow.busy);
  const published = $derived(flow.published[0] ?? null);
  // Plan again says when the plan it shows was made, so a plan that comes back the same still shows it ran again
  let plannedAt = $state(''), plans = $state(0);
  const preview = () => flow.preview().finally(() => { plannedAt = localTime(Date.now()); plans++; });
  const sig = $derived(JSON.stringify([cfChange(d), d.availEdits ?? null]));
  let planned = '';
  // a draft that changed since its plan drops that plan, so no refusal of another draft stays on the rail; so does a draft
  // whose mistake showed after its plan (the name answered as already in the catalog once the plan had started)
  $effect(() => { if (flow.published.length) return; if (sig === planned && wv.ok) return; if (builds && at === 4 && wv.ok) { planned = sig; void preview(); } else if (planned) { planned = ''; flow.reset(); } });
  const pErrs = $derived(flow.errs);
  // R5-03 (RC64): the one planned change, every value the steps collected with where it is kept, as the review's sentences
  const adapterLabel = (ref: string) => ifStart?.adapters.find((a) => a.ref === ref)?.label ?? '';
  const collected = $derived(builds ? cfCollected(d, { adapterLabel }) : []);
  // R8-07 (RC73): the platform map change this Review publishes beside it is said as the bytes it writes (writtenMapSaid),
  // each a sentence of its own change, so Review names every change to the platform map and counts it
  const mapSaid = $derived(writtenMapSaid(flow.plans, map?.doc).map((text) => ({ text, of: 'ladder/platform-map' })));
  const sentences = $derived([...collected.map((c) => ({ text: collectedSaid(c), of: `${kind}/${nm}` })), ...mapSaid]);
  const homeOf = $derived(k === 'offer' ? `#/offerings/${encodeURIComponent(d.name)}` : `#/golden-paths/${encodeURIComponent(d.name)}`);

  const checks = $derived<[string, boolean][]>(k === 'offer'
    ? [['Name is a name a contract can carry', !wv.of('name')], ['Something makes it' + (d.pick ? `: ${d.pick.id}` : ''), !wv.of('pick')], ['A version above the newest', !wv.of('version')], ['Planned by Pacto with no refusal', !!plan && !pErrs.length]]
    : [['Template picked', !wv.of('pick')], ['Name is a name a contract can carry', !wv.of('name')], ['A version above the newest', !wv.of('version')], ['Planned by Pacto with no refusal', !!plan && !pErrs.length]]);
  const bad = $derived(checks.filter((c) => !c[1]));
  // what the plan refused, each at the step and field its path names (cfStepOf): the summary counts them as things to fix,
  // never as checks that wait for choices (round 9 B4); a plan answer still landing after the flow left Review is no mistake
  // of the step on screen. The plan's refusals and the steps' result are drawn as they are (H1: never mapped into new ones)
  const planShown = $derived(at === 4 ? pErrs : []);
  const railAny = $derived(wv.reasons.some((r) => shows(r.field)) || !!planShown.length);

  const nm = $derived(d.name || '<name>');
  // #706: the environment picks belong to the draft, so a rename carries them to the new name (data/builder/avail renameAvail)
  let availName = '';
  $effect(() => { const to = d.name ?? ''; if (to && availName && to !== availName) { const from = availName; untrack(() => { d.availEdits = renameAvail(d.availEdits, from, to); }); } if (to) availName = to; });
  const code = $derived<CodeSpec | null>(builds ? { title: `${k === "golden-path" ? "golden path" : kind} ${d.name || "draft"}`, ref: '', cmd: `pacto block plan ${kind}/${nm}`, mcp: 'pacto_block_plan',
    files: [{ name: `${d.name || 'draft'}.yaml`, kind: plan?.declarations ? 'declarations the plan publishes' : 'the change the plan sends', text: cfYaml(d, plan ? planFiles(plan) : undefined) }] } : null);
  const ownSpec = $derived(promptOf({ kind: 'offering (draft)', name: d.name || 'a new offering', goal: 'Help me offer something to teams in Pacto: find out whether it is already packaged and draft the offering', ev: ['I am not a platform engineer; explain each choice in plain words.'], cmd: 'pacto block plan -f draft.yaml', mcp: 'pacto_block_list, then pacto_block_plan',
    steps: ['Ask what teams need and where it should run.', 'Look for a chart or package that already exists (pacto_block_list).', 'Draft the offering and show what one request creates; stop before publishing.'] }));
  // cfSpec: the whole draft, for an agent
  // what each tab offers, in step 1's one line
  // W39: one list, one 'or': 'Pick something Pacto found running, a starter, an interface or your own.'
  const TAB_SAYS = $derived<Record<string, string>>({ found: k === 'offer' ? 'something Pacto found running' : 'a template Pacto found', starter: 'a starter', iface: 'an interface', own: k === 'offer' ? 'your own package' : 'your own template' });
  // audit r3 W39: one sentence that reads: the picks joined with or, then pointing to your own as its own clause
  const pickSay = $derived(`Pick ${orList(tabs.map((t) => TAB_SAYS[t]).filter(Boolean))}.`);
  const kw = $derived(k === 'golden-path' ? 'golden path' : k === 'offer' ? 'offering' : kind);
  const spec = $derived(promptOf({ kind: `${kw} (draft)`, name: d.name || '(unnamed)', goal: `Create the ${kw} ${d.name || '(unnamed)'} in Pacto exactly as drafted below`,
    ev: [`Context: step ${at} of 4 (${STEPS[at - 1] ?? 'Done'})`, `Draft:\n${cfYaml(d, plan ? planFiles(plan) : undefined).split('\n').map((l) => '  ' + l).join('\n')}`], cmd: `pacto block plan ${kind}/${nm}`, mcp: 'pacto_block_plan, then pacto_block_publish',
    steps: ['Run pacto_block_plan with the draft and fix every refusal at its field.', 'Run pacto_block_test and report what one request creates.', 'Stop before pacto_block_publish: a person reviews.'] }));
  // the narrow summary sheet: a modal dialog while open, its first control focused, Escape closes it and Tab stays in
  let other = $state<CfOtherRail | null>(null);
  let sheet = $state(false);
  let rail = $state<HTMLElement>();
  function setSheet(open: boolean) {
    sheet = open;
    queueMicrotask(() => (open ? rail?.querySelector<HTMLElement>('button, a') : document.querySelector<HTMLElement>('.cf-sheet-btn'))?.focus());
  }
  function sheetKey(e: KeyboardEvent) {
    if (!sheet || !rail) return;
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); setSheet(false); return; }
    if (e.key !== 'Tab') return;
    const I = [...rail.querySelectorAll<HTMLElement>('button, a, [tabindex="0"]')].filter((x) => x.offsetParent !== null);
    const i = I.indexOf(document.activeElement as HTMLElement);
    if (e.shiftKey && i <= 0) { e.preventDefault(); I.at(-1)?.focus(); } else if (!e.shiftKey && i === I.length - 1) { e.preventDefault(); I[0]?.focus(); }
  }
  const fresh = () => { d = cfNew(k); touched = {}; flow.reset(); planned = ''; location.hash = cfHref(k, 1); };
  // the create flow's checks and what is left to fix: the rail holds them whole, so their figures are held here
  // a mistake's link: the step that sets it, its field focused
  const jump = (st: number, f: string) => { setSheet(false); if (st !== at) location.hash = cfHref(k, st); queueMicrotask(() => document.querySelector<HTMLElement>(`[aria-describedby="cf-e-${f}"], [data-cftab][aria-selected="true"]`)?.focus()); };
  // R13-14 (RC64): the rail reads the plan's notes through the one verdict's rule (data/changeFlow unreadOf): a proof Pacto
  // could not read leaves conformance unknown, so the rail never says every check passes over it
  const unread = $derived(unreadOf(flow.plans.flatMap((p) => p.plan?.notes ?? [])));
  const checksLine = (cs: readonly unknown[], waiting: readonly unknown[]) => `${waiting.length ? `${waiting.length === 1 ? 'One check waits' : 'Checks wait'} for your choices; the others pass` : unread.length ? 'The other checks pass; conformance is unknown: its proofs could not be read' : cs.length ? 'Every check passes' : 'Pacto runs no check yet'}`;
</script>

{#snippet scard(it: CfPick)}<li class="cf-card" class:on={d.pick?.id === it.id && d.pick?.src === it.src}>{#if it.src === 'starter' && held[it.id]}<!-- only a starter is held: an interface of the same name builds a new offering --><a class="cf-card-b" data-cfheld={it.id} href={heldHref(it.id)}><b class="cf-card-t">{it.title}</b><span class="cf-card-s">Already in your catalog: open it, and Edit changes it there.</span><span class="cf-card-m" title={it.tag}>{it.tag}</span></a>{:else}<button type="button" class="cf-card-b" data-cfpick="{it.src}|{it.id}" disabled={it.src === 'starter' && held[it.id] === null} aria-busy={it.src === 'starter' && held[it.id] === null ? 'true' : undefined} onclick={() => pick(it)}><b class="cf-card-t">{it.title}</b><span class="cf-card-s">{it.src === 'starter' && held[it.id] === null ? 'Checking whether your catalog has it…' : it.says}</span><span class="cf-card-m" title={it.tag}>{it.tag}</span></button>{/if}</li>{/snippet}
{#snippet fcard(it: CfPick)}<li class="cf-card" class:on={d.pick?.id === it.id && d.pick?.src === it.src}><!-- R17-12 (RC101): every found kind is picked here and walks the same four steps (an XRD too) --><button type="button" class="cf-card-b" data-cfpick="{it.src}|{it.id}" onclick={() => pick(it)}><b class="cf-card-t">{it.title}</b><span class="cf-card-s">{it.says}</span><span class="cf-card-m" title={it.tag}>{it.tag}</span></button></li>{/snippet}
{#snippet step4()}
  <!-- R5-04 (RC50): step 4 is the one Review and publish (ChangeFlow): the planned change's sentences, what changes, Before
       you publish, Who publishes and the change as YAML, then a fresh sign-in and the result named from the planned change.
       A mistake of an earlier step links to it above the review -->
  {#if !published && (!wv.ok || pErrs.length)}<div class="cf-block" id="cf-blk">{#each wv.reasons as e (e.field)}{@const st = stepOf(e.field)}<p><span data-ferr="">{e.why}</span><span class="cf-code" data-code={codeAt(e.field)}></span>{#if st !== at} <a href={cfHref(k, st)}>Go to step {st}</a>{:else if e.field} <button type="button" class="linkb" data-cffix={e.field} onclick={() => goField(e.field)}>Fix it</button>{/if}</p>{/each}{#each pErrs as e, i (i)}{@const to = cfStepOf(e.path)}<p data-cfplanerr={to.f || undefined}><span data-ferr="">{withoutAgentHints(e.message)}</span><span class="cf-code" data-code={e.code}></span>{#if to.step < 4 && to.step !== at}{' '}<a href={cfHref(k, to.step)}>Go to step {to.step}</a>{:else if to.step === at && to.f}{' '}<button type="button" class="linkb" data-cffix={to.f} onclick={() => goField(to.f)}>Fix it</button>{/if}</p>{/each}</div>{/if}
  <ChangeFlow {flow} owner={PLATFORM} kind={kind} name={nm} home={homeOf} {sentences} steps={false} keep={cfHref(k, 3)} ver={d.version} blocked={wv.why} notes={[flow.proposeTo ? `Pacto sends ${nm} ${d.version} to team ${flow.proposeTo} for review. Once they publish it${k === 'offer' ? `, teams find it under Offerings` : ', new services can start from it'}. No Git commit.` : k === 'offer' ? `Pacto publishes ${nm} ${d.version}, signed by you, to ${registry || 'your registry'}. Teams find it under Offerings. No Git commit.` : `Pacto publishes ${nm} ${d.version}. A new service started from it is built from the template ${d.pick?.title ?? 'you picked'} and gets its own first version, owned by the team that starts it, and asks for ${choices.length ? choices.map((c) => c.k).join(', ') : "the template's own values"}.`]} done={k === 'offer' ? `${nm} ${d.version} is in your teams' catalog.` : `${nm} ${d.version} is published: new services can start from it.`} after={k === 'offer' ? { text: `Teams find ${nm} under Offerings.`, href: homeOf, act: `Open ${nm}` } : { text: `New services start from ${nm}. Next, choose the offerings each of them gets: they are its bundled offerings.`, href: hrefFor(`/build/golden-paths/${encodeURIComponent(nm)}`, { focus: 'bundled' }), act: 'Choose what it bundles' }}>
    {#snippet edit()}{#if plannedAt && !busy && (plan || pErrs.length)}<p class="more" role="status" data-cfplanned>Plan {plans}, made at {plannedAt}.</p>{/if}<div class="cf-nav"><span class="cf-nav-l"><a class="btn" href={cfHref(k, 3)}>Back to where and who</a></span></div>{/snippet}
  </ChangeFlow>
  <!-- round 3 W10: What Pacto writes stays on step 4 beside the review, never only in the edit state the review replaces -->
  {#if !published}<KdHist kind={kind} id={nm} source={registry ? `${registry}/${nm}` : ''} />{/if}
  {#if published}<div class="actions"><button type="button" class="btn" data-cffresh="1" onclick={fresh}>Start another {kind.replace(/-/g, ' ')}</button></div>{/if}
{/snippet}
{#snippet ferr(f: string)}{@const m = shows(f) ? wv.of(f) : ''}<p class="ferr cf-err" id="cf-e-{f}" hidden={!m} data-code={m ? codeAt(f) : undefined}>{m}</p>{/snippet}

<!-- agent access is Settings' (flow audit C2: one agent-access path), so its flow reads as a page of Settings > Agents;
     every other flow's crumb is the door it sits behind, with its level -->
<Crumb parts={k === 'agent' ? [['Settings', '#/settings'], ['Agents', '#/settings/agents'], [label]] : [['Build', '#/build'], [door.t, door.h], [label]]} level={k === 'agent' ? undefined : k === 'offer' ? 'offering' : k === 'golden-path' ? 'golden-path' : 'platform'} /><PageHeader title={label} code={code ?? other?.code ?? null} ask={other?.spec ?? spec} />
<p class="visually-hidden" aria-live="polite" id="cf-live">{published ? writtenSaid(flow) : `Step ${at} of 4, ${STEPS[at - 1]}`}</p>
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="cf-wrap" oninput={input} onchange={input} onclick={(e) => { if ((e.target as Element).closest('button')) input(); }}><div class="cf cf-form" data-cfstep={published ? 5 : at} data-cfdeclared={nc.result.of('') || nc.refusals === null ? undefined : String(nc.at('name')[0]?.code === 'NameTaken')}>
<!-- R5-04 (RC50): once published, the result is ChangeFlow's (step4 below), named from the planned change -->
{#if published}<h2 id="cf-h" tabindex="-1">Result</h2>{/if}
{#if combined}
  <CombineResult />
{:else if !published}
  <CfStepper goal={k} step={at} />
  {#if backed || gated}<p class="callout info cf-gatenote" role="status">{k === 'offer' ? 'Pick what to offer first: the choices, where it is available and the review follow from it.' : 'Pick a template first: the choices and the review follow from it.'}</p>{/if}
  {#if !builds}
    <CfOther goal="agent" {kind} step={at} {map} bind:rail={other} />
  {:else if at === 1}
    <h2 id="cf-h" tabindex="-1">{k === 'offer' ? 'What do you want to offer?' : 'What should a new service start from?'}</h2><p class="more" data-cf-picksay>{pickSay}</p>
    {#if d.pick}<section class="cf-picked" aria-labelledby="cf-ph"><h3 class="h4" id="cf-ph" tabindex="-1">{d.pick.id} <span class="more">picked</span></h3>{#if d.pick.src === 'run'}<p class="callout info">Pacto will adopt {d.pick.id} as it runs today: nothing restarts, current values become the defaults.</p>{/if}
      <label class="fld"><span>Name teams see</span><input data-cff="name" bind:value={d.name} oninput={() => (touched.name = true)} autocomplete="off" spellcheck="false" aria-describedby="cf-e-name" aria-invalid={nc.invalid('name', shows('name'))}><small data-cfstat="name">{freeing || nc.refusals === null || !nc.result.ok ? '' : '✓ free in the catalog'}</small></label>{@render ferr('name')}{#if nc.at('name')[0]?.code === 'NameTaken'}<p class="more"><a href={k === 'offer' ? `#/build/offer/${encodeURIComponent(d.name)}` : `#/build/golden-paths/${encodeURIComponent(d.name)}`} data-cfedit="1">Open {d.name} in Build and change it there</a></p>{/if}</section>{/if}
    <div class="cf-tabs" role="tablist" aria-label="Start from">
      {#if tabs.includes('found')}<button type="button" role="tab" data-cftab="found" aria-selected={d.tab === 'found'} onclick={() => (d.tab = 'found')}>Found<span class="cf-tl">{' '}{cfFoundWhere(k)}</span></button>{/if}{#if tabs.includes('starter')}<button type="button" role="tab" data-cftab="starter" aria-selected={d.tab === 'starter'} onclick={() => (d.tab = 'starter')}>Starters</button>{/if}{#if tabs.includes('iface')}<button type="button" role="tab" data-cftab="iface" aria-selected={d.tab === 'iface'} onclick={() => (d.tab = 'iface')}>Interface</button>{/if}{#if tabs.includes('own')}<button type="button" role="tab" data-cftab="own" aria-selected={d.tab === 'own'} onclick={() => (d.tab = 'own')}>Your own</button>{/if}
    </div>
    <div role="tabpanel" data-cff="pick">
      {#if d.tab === 'own' && k === 'offer'}{@const mode = d.ownMode || ''}{@const x = d.ownRef.trim() && rc.result.ok && rc.refusals !== null ? cfChartPick(d.ownRef) : null}
        <section class="cf-own" aria-labelledby="cf-own-q"><h3 class="h4" id="cf-own-q">Do you already have this packaged somewhere?</h3><div class="cf-own2" role="radiogroup" aria-labelledby="cf-own-q">{#each [['have', 'Yes — I have a chart or package', 'Paste where it lives. Pacto reads it and shows what one request would create.'], ['build', 'No — build it from an interface', 'Pick the interface it implements: its fields are what every team fills, and you set their defaults and limits next.']] as [m, t, w] (m)}<button type="button" role="radio" class="cf-card3 cf-ownc" class:on={mode === m} data-cfownmode={m} aria-checked={mode === m} tabindex={mode === m || (!mode && m === 'have') ? 0 : -1} onclick={() => (d.ownMode = m as 'have' | 'build')} onkeydown={(e) => { if (['ArrowDown', 'ArrowRight', 'ArrowUp', 'ArrowLeft'].includes(e.key)) { e.preventDefault(); d.ownMode = m === 'have' ? 'build' : 'have'; queueMicrotask(() => document.querySelector<HTMLElement>(`[data-cfownmode="${d.ownMode}"]`)?.focus()); } }}><b>{t}</b><span class="more">{w}</span></button>{/each}</div>
          {#if mode === 'have'}<label class="fld"><span>Where it lives</span><input data-cff="ownRef" data-cfownref="1" bind:value={d.ownRef} placeholder="bitnami/redis:19.0.1 or oci://ghcr.io/acme/producers/objectstore:1.2.0" autocomplete="off" spellcheck="false" aria-describedby="cf-own-r" aria-invalid={rc.invalid('ownRef')}><small>A Helm chart: an oci:// address, or the repository and the name, with its version.</small></label>
            {#if rc.of('ownRef')}<p class="ferr" id="cf-own-r" data-code={rc.at('ownRef')[0]?.code}>{rc.of('ownRef')}</p>
            {:else if !x}<p class="more" id="cf-own-r">Pacto reads it as you type; the plan checks the chart and where it comes from.</p>
            {:else}<div id="cf-own-r" class="cf-own-ok"><p><span class="g g-ok" aria-hidden="true">✓</span> Read {x.says}. The plan checks that it exists and comes from a trusted source.</p><button type="button" class="btn primary" data-cfuseown="1" onclick={() => pick(x)}>Use this chart</button></div>{/if}
          {:else if mode === 'build'}<div id="cf-own-r" data-cfbuild="1"><!-- D2 (#706 4.2): an offering made from scratch implements an interface, so Choices always has its fields --><div class="actions"><button type="button" class="btn primary" data-cfbuildgo="iface" onclick={() => (d.tab = 'iface')}>Pick the interface it implements</button></div>{#if creatable.length}<p class="more">What your clusters can create (the kinds a producer such as Crossplane defines) is offered from {DOOR_TITLE.catalog}, each on its own page.</p><div class="actions"><a class="btn" href={BRING_IN} data-cfbuildgo="bring-in">Bring in what you already run</a></div>
            {:else}<p class="callout info">{cat ? 'Pacto reads nothing your clusters can create yet.' : 'What your clusters can create is unknown: Pacto could not read it.'} A producer, such as Crossplane, defines the kinds of resources a cluster can create; install one and its kinds show in {DOOR_TITLE.catalog}.</p><div class="actions"><a class="btn" href="#/build/catalog?import=producer" data-cfbuildgo="producer">Install a producer</a>{#if tabs.includes('found')}<button type="button" class="btn" data-cfown-found onclick={() => (d.tab = 'found')}>Pick one Pacto found</button>{/if}</div>{/if}</div>{/if}
          <p class="more" data-cfcombine="1">Made of blocks your services already use? <a href={COMBINE.h}>From blocks you combined</a>: a database, a bucket and a login together, as one block teams request.</p>
          <p class="more cf-ask">Not sure which to pick? <AgentPrompt spec={ownSpec} /></p></section>
      {:else if d.tab === 'own'}
        <p class="more" data-cfgpown="1">A golden path starts from a template: a starter repository, kept in a portal such as Backstage, with the files and settings every new service begins with. Point to one your portal holds.</p>
        <label class="fld"><span>Where the template lives</span><input data-cff="gpRef" data-cfownref="1" bind:value={d.ownRef} placeholder="default/springboot-service" autocomplete="off" spellcheck="false" aria-describedby="cf-own-r" aria-invalid={pc.invalid('pick')}></label>
        <p class="more" id="cf-own-r">A template your catalog holds, as namespace/name: Pacto reads it when it plans.</p>
        <div class="actions"><Act action="local" class="btn" data-cfuseown="1" why={d.ownRef.trim() ? '' : 'Type where the template is first.'} onclick={() => { pick(cfOwnPick(d.ownRef.trim())); requestAnimationFrame(() => document.getElementById('cf-ph')?.focus()); }}>Use this template</Act></div>
        <p class="more" data-cfgpcombine="1"><a href={COMBINE.h}>Start from what you built</a>: the blocks one of your services uses, as one golden path new services start from.</p>
        <p class="more" data-cfgpnone="1">No template yet? {#if tabs.includes('starter')}<button type="button" class="linkb" data-cfgpgo="starter" onclick={() => (d.tab = 'starter')}>Start from a starter</button> Pacto ships, or {/if}<a href="#/sources/connect?step=1" data-cfgpgo="portal">{tabs.includes('starter') ? 'connect' : 'Connect'} your portal</a> so Pacto finds its templates. <a href={docsAt('offer-to-teams.md', 'golden-path')} target="_blank" rel="noopener">How golden paths work</a></p>
      {:else if d.tab === 'iface' && k === 'offer'}
        <p class="more">Build it from an interface: teams ask for the same thing on every platform, and you pick the adapter each environment uses.</p>
        <ul class="cf-cards">{#each ifacePicks as it (it.id)}{@render scard(it)}{:else}<li class="more">{ifaces ? 'Pacto holds no interface with an adapter yet.' : 'Pacto could not read the interfaces: unknown, not none.'}</li>{/each}</ul>
        <p class="more"><a href="#/build/catalog?import=interface" data-cfremote="1">Import an interface</a> another installation publishes.</p>
      {:else if d.tab === 'starter'}
        {#if k === 'offer' && starters.length}<FactList k="starter.groups" page="sgp" label="the starter groups" tag="div" cls="st-grps">{#snippet row(r)}{@const g = keyedRow(r)}{@const SF = fact('starter.offerings', { object: g.key })}{#if SF.state !== 'known' || SF.total > 0}<section class="st-grp" aria-labelledby="cfg-{g.key}"><h3 class="h4" id="cfg-{g.key}">{g.rest} <span class="more" {...figAttrs('starter.offerings', g.key)}><FactFig f={SF} bare /></span></h3><FactList k="starter.offerings" at={{ object: g.key }} page="sop" label="the starters of {g.rest}" cls="cf-cards">{#snippet row(r)}{@const id = rowText(r)}{@const it = starters.find((x) => x.id === id)}{#if it}{@render scard(it)}{:else}<li class="more">{id}</li>{/if}{/snippet}</FactList></section>{/if}{/snippet}</FactList>
        {:else}<ul class="cf-cards">{#each starters as it (it.id)}{@render scard(it)}{:else}<li class="more">This Pacto ships no starter of this kind.</li>{/each}</ul>{/if}
        <p class="more">Starters come from the catalog Pacto ships. <a href={IMPORT_DOOR.href} data-cfremote="1">Import a remote catalog</a> to add another installation's signed catalog.</p>
      {:else}
        <label class="fld cf-q"><span>Search</span><input type="search" data-cfq="1" bind:value={query} placeholder="Search by name or what it creates" autocomplete="off"></label>
        {#if !cat}<p class="more">Pacto could not read what it found: unknown, not none.</p>{:else if !found.length}<p class="more">{k === 'offer' ? 'Pacto reads no release running that is not offered yet.' : 'Pacto found no template a catalog holds that is not a golden path yet.'}</p>{/if}
        <ul class="cf-cards">{#each shown as it (cfPickKey(it))}{@render fcard(it)}{/each}</ul>
        {#if rest?.state === 'known' && rest.total}<p class="more" data-cf-bringin={rest.total}>What Pacto found running is brought in from {DOOR_TITLE.catalog}: <a href={BRING_IN}>Bring in what you already run</a>.</p>{/if}
        {#if k === 'offer'}<details class="cf-adv cf-notlisted"><summary>Not listed? Pick a running release</summary>{#if releases?.length}<div class="form"><label class="fld"><span>Cluster</span><select data-cfnl="cluster" bind:value={nlCluster}>{#each clusters as c (c)}<option value={c}>{c}</option>{/each}</select></label><label class="fld"><span>Namespace</span><select data-cfnl="ns" bind:value={nlNs}>{#each nss as n (n)}<option value={n}>{n}</option>{/each}</select></label><label class="fld"><span>Release</span><select data-cfnl="rel" bind:value={nlRel}>{#each rels as w (w.name)}<option value={w.name}>{w.name} ({w.ns})</option>{/each}</select></label>{#if releases.total}<p class="more">From the first running releases Pacto reads; for another one, point to your own.</p>{/if}</div>{:else}<p class="more">{releases ? 'Pacto reads no release running yet.' : 'Pacto could not read what runs: unknown, not none.'}</p>{/if}{#if releases?.total}<!-- one figure, one place: the first page of what runs counts nothing; Home counts it --><p class="more">Pacto read the first services found running: <a href={`${homeOfFact('services.inferred')}?show=all&lens=inferred`} data-home-of="services.inferred">every one is on Home</a>.</p>{/if}<button type="button" class="btn" data-cfnluse="1" disabled={!rels.length} onclick={(e) => { const r = rels.find((x) => x.name === nlRel) ?? rels[0]; if (r) { pick(cfRunPick(r)); const f = e.currentTarget.closest('details'); if (f) f.open = false; } }}>Continue with this release</button></details>{/if}
        <p class="more cf-none" role="status" hidden={!!shown.length || !found.length}>{EMPTY_LINE.noMatch}</p>
      {/if}
    </div>{@render ferr('pick')}
  {:else if at === 2}
    <h2 id="cf-h" tabindex="-1">{k === 'offer' ? 'What can teams choose?' : 'Which version do you publish?'}</h2>
    <!-- D2 (#706 4.2): from an interface, Choices is the offering's narrowing of each field: its default, limit and whether
         teams see it, once and per environment, each change planned as the review plans it -->
    {#if d.pick?.src === 'iface' && srcSchema}<div data-cff="overlay"><OverlayChoices fields={leaves(srcSchema)} envs={envNames} bind:value={() => d.overlay ?? { all: {}, env: {} }, (v) => { d.overlay = v; input(); }} check={pc} onchange={() => { touched.overlay = true; flow.reset(); }} /></div>
    {:else if choices.length}<section aria-labelledby="cf-ch" data-cf-choices={choices.length}><h3 class="h4" id="cf-ch">Teams choose</h3><ul class="cf-res">{#each choices as c (c.k)}<li data-cf-choice={c.k}><b>{inSentence(labelOf(c.k))}</b>{#if c.says}{' '}<span class="more">{c.says}</span>{/if}</li>{/each}</ul><p class="more">From {d.pick?.title}, as Pacto read it. The plan closes each one with its values.</p></section>
    {:else if d.pick?.src === 'iface' && srcSchema === undefined && d.ifaceRef}<p class="more" role="status">Pacto is reading what {d.pick.id} asks teams for…</p>
    {:else if d.pick?.src === 'iface' && srcSchema === null}<p class="more" data-cf-choices-unknown>Pacto could not read what {d.pick.id} asks teams for: unknown, not none. <a href="#/interfaces/{encodeURIComponent(d.pick.id)}">Open {d.pick.id}</a></p>
    {:else}<div class="cf-empty cf-skip"><span class="g g-ok" aria-hidden="true">✓</span><div><b>{d.pick?.src === 'iface' ? `${d.pick.id} asks teams for nothing` : k === 'golden-path' ? 'This step asks only the version' : 'Choices come with the plan'}</b><p class="more">{k === 'golden-path' ? `${d.pick?.title ?? 'The template'} asks a team its own values when they start a service from it; Pacto did not read them from the template, so they are unknown here, not none.` : d.pick?.src === 'run' ? 'Pacto wraps the release with today\'s values as the defaults; the plan lists every value it exposes.' : d.pick?.src === 'iface' ? 'Its schema holds no field a team fills.' : 'The plan reads the choices from what you picked, and Review and publish lists them.'}</p></div></div>{/if}
    <label class="fld"><span>Version</span><input data-cff="version" bind:value={d.version} oninput={() => (touched.version = true)} autocomplete="off" spellcheck="false" aria-describedby="cf-e-version" aria-invalid={vc.invalid('version', shows('version'))}><small>MAJOR.MINOR.PATCH, above the newest Pacto holds for {nm}</small></label>{@render ferr('version')}
  {:else if at === 3}
    <h2 id="cf-h" tabindex="-1">{k === 'offer' ? 'Where can teams use it?' : 'Who owns it?'}</h2>
    {#if k === 'offer' && d.pick?.src === 'iface'}<section class="cf-avail cf-built" aria-labelledby="cf-ad-h" use:form={built}><h3 class="h4" id="cf-ad-h">How it is built</h3>
      {#if ifStart === undefined}<p class="more" role="status">Pacto is reading the adapters of {d.pick.id}…</p>
      {:else if !ifStart}<!-- the adapter the step asks for cannot be picked here: Go to it lands on the import that makes one pickable --><p class="more" data-cff="adapter">No offering Pacto reads implements {d.pick.id} yet, so its pinned reference is unknown. <a href="#/build/catalog?import=interface">Import it</a> by digest first.</p>
      {:else}<label class="fld"><span>Adapter in every environment</span><select data-cfadapter="default" data-cff="adapter" value={d.adapters?.[''] ?? ''} onchange={(e) => setAdapter('', e.currentTarget.value)} onblur={() => (touched.adapter = true)} aria-describedby="cf-e-adapter" aria-invalid={built.invalid('adapter', shows('adapter'))}><option value="">Pick an adapter</option>{#each ifStart.adapters as a (a.ref)}<option value={a.ref}>{a.label}</option>{/each}</select></label>{@render ferr('adapter')}
        {#if envNames.length}<details class="md cf-envad"><summary>A different adapter in one environment</summary>{#each envNames as e (e)}<label class="fld"><span>In {e}</span><select data-cfadapter={e} data-field="adapter.{e}" value={d.adapters?.[e] ?? ''} onchange={(ev) => setAdapter(e, ev.currentTarget.value)}><option value="">the adapter above</option>{#each ifStart.adapters as a (a.ref)}<option value={a.ref}>{a.label}</option>{/each}</select></label>{/each}</details>{/if}
        {#if d.adapters?.['']}<div class="cf-adfields" data-cf-adfields data-cff="adapterValues" tabindex="-1">{#if adSchema === undefined}<p class="more" role="status">Pacto is reading what {adapterLabel(d.adapters[''])} needs…</p>{:else if adSchema === null}<p class="more" data-cf-adfields-unknown>Pacto could not read what {adapterLabel(d.adapters['']) || 'the adapter'} needs: unknown, not none. Review and publish names any value it still needs.</p>{:else if adFields.length}<h4 class="h4">What {adapterLabel(d.adapters['']) || 'the adapter'} needs from the platform</h4><SchemaForm schema={adSchema} slots={adSlots} vals={adForm} onset={() => setAd({ ...adForm })} check={null} eager={!!tried[3]} unchecked="Review and publish checks these with the rest of the offering." name={(f) => 'ad.' + f} at="adapterValues." given={pErrs} />{:else}<p class="more" data-cf-adfields-none>{adapterLabel(d.adapters['']) || 'The adapter'} needs nothing more from the platform.</p>{/if}</div>{/if}{/if}</section>{/if}
    {#if k === 'offer'}<section class="cf-avail" aria-labelledby="cf-av-h"><h3 class="h4" id="cf-av-h">Environments</h3><AvailEdit name={nm} {map} own bind:picked={() => d.avail ?? [], (v) => (d.avail = v)} bind:edits={() => d.availEdits, (v) => (d.availEdits = v)} /></section>{/if}
    <EntityPick kind="team" blank label="Owner (team)" bind:value={d.owner} check={oc} field="owner" placeholder="Type a team" attrs={{ 'data-cff': 'owner' }} hint={k === 'offer' ? 'The team that owns it. An offering published for the first time needs one.' : 'The team that owns it. Continue waits here when the plan needs one; a template from your portal may take its owner in a later version.'} oninput={() => (touched.owner = true)} />{#if !oc.of('owner')}{@render ferr('owner')}{/if}
  {:else}
    <h2 id="cf-h" tabindex="-1">Review and publish</h2>
    {@render step4()}
  {/if}
  {#if builds && at < 4}{@const blk = wv.reasons.find((r) => stepOf(r.field) === at && r.field)?.field}<div class="cf-nav"><span class="cf-nav-l">{#if at > 1}<a class="btn" href={cfHref(k, at - 1)}>Back to {STEPS[at - 2].toLowerCase()}</a>{/if}</span><span class="cf-nav-r"><Act action="local" class="btn primary" data-cfnext={at} why={stepWhy(at)} onclick={next}>Continue to {STEPS[at].toLowerCase()}</Act>{#if blk}<!-- audit r3 W04 (RC05): the field the reason names is one click away, never off-screen and unnamed --> <button type="button" class="linkb" data-cf-goto={blk} onclick={() => goField(blk)}>Go to it</button>{/if}</span></div>{/if}
{/if}
{#if published && builds}{@render step4()}{/if}
</div>
{#if builds && !published && !combined}
  <button type="button" class="cf-sheet-btn" data-cfsheet="1" aria-expanded={sheet} aria-controls="cf-rail" onclick={() => setSheet(true)}>{d.name || kw} · {bad.length ? 'to do' : '✓ every check passes'}</button>
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions --><aside class="cf-rail" class:open={sheet} id="cf-rail" aria-label="What you are creating" role={sheet ? 'dialog' : undefined} aria-modal={sheet ? 'true' : undefined} bind:this={rail} onkeydown={sheetKey}><button type="button" class="btn sm cf-sheet-x" data-cfsheet="0" onclick={() => setSheet(false)}>Close the summary</button>
    <section class="cf-p"><h2 class="h4">Teams will see</h2><div class="cf-cat"><b>{d.name || (k === 'offer' ? 'Your offering' : 'Your template')}</b> <span class="more">{d.version}</span><p>{d.pick?.src === 'iface' ? `Teams request ${d.name || 'it'} through the ${d.pick.title || d.pick.id} interface.` : d.pick ? d.pick.says : k === 'offer' ? 'Pick what to offer.' : 'Pick a template.'}</p>{#if d.pick?.params.length}<p class="more">Teams choose: {d.pick.params.join(', ')}</p>{/if}</div></section>
    <section class="cf-p"><h2 class="h4">{k === 'offer' ? 'One request creates' : 'A new service gets'}</h2><p class="more">{plan ? 'Pacto builds it when a team requests it; the declarations the plan publishes are under Code.' : d.pick ? 'The plan says it on Review and publish.' : k === 'offer' ? 'Pick what to offer first.' : 'Pick a template first.'}</p></section>
    <section class="cf-p"><h2 class="h4">Available in</h2><!-- R6-13 (RC64): the side card reads the one planned change's Available in, as the review does, with its link -->
      <p data-cf-avail>{#if k === 'offer'}{@const av = collected.find((c) => c.what === 'Available in')}{av?.shown ?? 'no environment yet'}{#if av?.where}{' '}<span class="more">In {av.where}.</span>{/if}{:else}<span class="more">the ladders its services follow</span>{/if}</p>{#if k === 'offer' && Object.values(d.adapters ?? {}).some(Boolean)}<p class="more" data-cf-adapters>built by {Object.entries(d.adapters ?? {}).filter(([, r]) => r).map(([e, r]) => `${adapterLabel(r) || r}${e ? ` in ${e}` : ''}`).join(', ')}</p>{/if}<p class="more">{d.owner ? `owned by ${d.owner}` : 'all teams'}</p></section>
    <section class="cf-p cf-checks"><h2 class="h4">Checks</h2><p class={railAny ? 'bad' : 'ok'}>{#if railAny}<span class="g g-err" aria-hidden="true">✕</span> Things to fix{:else}<span class="g g-ok" aria-hidden="true">✓</span> {checksLine(checks, bad)}{/if}</p>{#if railAny}<ul class="cf-res">{#each wv.reasons as e (e.field)}{#if shows(e.field)}{@const st = stepOf(e.field)}<li><button type="button" class="linkish" data-cfjump="{st}|{e.field}" onclick={() => jump(st, e.field)}><span data-ferr="">{e.why}</span></button></li>{/if}{/each}{#each planShown as e, i (i)}{@const to = cfStepOf(e.path)}<li><span data-ferr="">{withoutAgentHints(e.message)}</span>{#if to.step < 4}{' '}<button type="button" class="linkish" data-cfjump="{to.step}|{to.f}" onclick={() => jump(to.step, to.f)}>Go to step {to.step}</button>{/if}</li>{/each}</ul>{/if}</section>
    <!-- Ask an agent draws in a dialog (flow audit C4): the sheet is one only while open; beside the steps the page header's is the page's one -->
    {#if sheet}<div class="cf-rail-a"><AgentPrompt {spec} /><span class="more">The whole draft, for an agent. The same YAML is under Code at the top.</span></div>{/if}
  </aside>
{:else if other && !published}
  <button type="button" class="cf-sheet-btn" data-cfsheet="1" aria-expanded={sheet} aria-controls="cf-rail" onclick={() => setSheet(true)}>{@render other.sum()}</button>
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions --><aside class="cf-rail" class:open={sheet} id="cf-rail" aria-label="What you are creating" role={sheet ? 'dialog' : undefined} aria-modal={sheet ? 'true' : undefined} bind:this={rail} onkeydown={sheetKey}><button type="button" class="btn sm cf-sheet-x" data-cfsheet="0" onclick={() => setSheet(false)}>Close the summary</button>
    <section class="cf-p"><h2 class="h4">Teams will see</h2><p>{other.sees}</p></section>
    <section class="cf-p"><h2 class="h4">{other.createsHead}</h2>{#if k === 'gate'}<p>{other.creates[0]}</p>{:else}<ul class="cf-res">{#each other.creates as x (x)}<li>{x}</li>{/each}</ul>{/if}</section>
    <section class="cf-p"><h2 class="h4">Available in</h2><p>{other.avail}</p><p class="more">all teams</p></section>
    {@render other.checks(jump)}
    {#if sheet}<div class="cf-rail-a"><AgentPrompt spec={other.spec} /><span class="more">The whole draft, for an agent. The same YAML is under Code at the top.</span></div>{/if}
  </aside>
{/if}
</div>
