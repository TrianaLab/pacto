<script lang="ts">
  import { afterPress } from '../../../lib/afterPress.ts';
  import NoMatch from '../../kit/NoMatch.svelte';
  import { holdCheck } from '../../data/checks.ts';
  import { sameTeam } from '../../../lib/team.ts';
  import { possessive, withArticle, W } from '../../kit/words.ts';
  import { send } from '../../data/write.ts';
  import LearnMore from '../../kit/LearnMore.svelte';
  import { LEVELS } from '../../kit/docs.ts';
  // The service builder (#452 Lane M, item 15): ONE service and its direct neighbours in one environment, drawn on the
  // service view's isometric scene (IsoStage) in its edit mode. Two doors open it: Edit on the service page (embedded) and
  // Build > Build a service (#/build/service; #/build/service/<name> is the service page in Edit), which also starts a new
  // service from every start.
  // What it uses, what calls it, what it calls and what attaches to each are its neighbours; any other service is a link
  // to that service's own builder. A small palette adds an offering or an attachment; a connection means the same
  // whichever way it is drawn; a published connection can be detached and a published offering's values changed. Every
  // gesture is a draft of the block changes the other Build editors plan: Review and publish publishes them as one change
  // set, Preview runs them in a temporary environment first (Extend keeps it longer), and Code shows them as block YAML.
  import { publishSigned } from '../../data/freshSignIn.ts';
  import { toast, nav } from '../../ui.svelte.ts';
  import { untrack, tick, setContext } from 'svelte';
  import { FieldCheck, ruleCheck } from '../../kit/fieldCheck.svelte.ts';
  import { validation, required, form, pristine, press as pressTry, isPending, holding } from '../../kit/validation.ts';
  import { ladderRows } from '../../iso/scenes.ts';
  import { actor, session } from '../../../lib/session.svelte.ts';
  import { scope as reader } from '../../kit/scope.ts';
  import { canAct, viewOnlyFor, mayDraft, mayNew, ownWant, mineTeam, PLATFORM, teamRef } from '../../data/builder/perm.ts';
  import { when } from '../../kit/acting.ts';
  import { is, toneOf, wordOf, prodEnv } from '../../data/states.ts';
  import { publishedRefs, stepPublished, stepFailed, boxTone, phaseDone, runArrived, backupKept, previewReady, resMark, openSlots } from '../../data/builder/states.ts';
  import { fact, factSaid, homeOf } from '../../data/facts.registry.ts';
  // one figure, one place (2026-12-29): a picker that holds the first page of the fleet's services counts none of them; it
  // links to their home with no number (homes.arch.test.ts)
  const EVERY_SERVICE = `${homeOf('services.declared')}?show=all`;
  import { callersOf, rowKeys, rowText, versionOfRow } from '../../data/factRows.ts';
  import { readPending, staleBase, publishedVersion, publisherOf } from '../../data/builder/drafts.ts';
  import { identity } from '../../kit/human.ts';
  import { waitingOfferings, sharedOffered, gatewayFit, gatewayAddresses, certHost, type CertAnswer } from '../../data/builder/catalog.ts';
  import { VIEW_ONLY_WHY } from '../../data/changeFlow.ts';
  import ChangeFlow from '../../kit/ChangeFlow.svelte';
  import Act from '../../kit/Act.svelte';
  import Empty from '../../kit/Empty.svelte';
  import Waiting from '../../kit/Waiting.svelte';
  import BlockName from './BlockName.svelte';
  import SchemaForm, { cronWords, labelOf, inSentence, needOf, type FormSlot, type JsonSchema, plainRefusal } from '../../kit/SchemaForm.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import { COMBINE, TRY_WORD, NO_PIT, ADD_SEARCH } from '../../kit/vocab.ts';
  import ConnectionEnv from './ConnectionEnv.svelte';
  import AskAccess from '../../kit/AskAccess.svelte';
  import Prereqs from '../../kit/Prereqs.svelte';
  import IsoStage from '../../iso/IsoStage.svelte';
  import { tokensOf, markOf } from '../../iso/geo.ts';
  import IsoMini from '../../iso/IsoMini.svelte';
  import type { Scene, INode, IEdge, IsoEdit, St } from '../../iso/geo.ts';
  import CodeBtn from '../../kit/CodeBtn.svelte';
  import { createBlockFlow, type Hold } from '../../data/blockFlow.svelte.ts';
  import { refusalOf, type Refusal } from '../../data/errors.ts';
  import { asOfClock } from '../../../lib/live.svelte.ts';
  import { live } from '../../data/live.svelte.ts';
  import { servicesQ } from '../../data/population.ts';
  import { readAttachments, readBackups, readConnection, readEntities, readPreviewState, planBlock, type BlockChangeBody, type BlockPreview } from '../../data/builder/reads.ts';
  import type { PlanCheck } from '../../kit/fieldCheck.svelte.ts';
  type PreviewState = Awaited<ReturnType<typeof readPreviewState>>;
  import { plural, withQ, q, andList, localStamp, offWhy, stepDownHref, ownerChoices, ownerLossWords, pointAt } from '../../kit/kit.ts';
  import { readTeams } from '../../data/builder/reads.ts';
  import StepDown from '../../kit/StepDown.svelte';
  import { inputSchemaOf, slotsOf, withEntries, catalogWithFacts, usersOf, configsOf, checkValues, requestResultHref, type Catalog, type Off } from '../../data/builder/reads.ts';
  import { soft, cached, ask, forget } from '../../data/core.ts';
  import { keepPreview, keptPreview, dropPreview, discardPreview, discardHeld, previewStatus, previewPublished, previewPhase, resourceWord } from '../../data/previews.ts';
  import { loadIso, serviceNames, teamDomain, type ServiceModel, type ServiceNames } from '../../data/builder/reads.ts';
  import { focusField } from '../../kit/post.ts';
  import { boxesOf, prereqsFor, addBackupHref, portsOf, boxHref, gatewayFacts, declaredOf, storesOf, runPlate, carriedBetween, carriesLine, type Store, type BoxRun } from '../../data/builder/reads.ts';
  import PublicAddress from './PublicAddress.svelte';
  import LogView from '../../kit/LogView.svelte';
  import { attention, nextOf } from '../../data/attention.svelte.ts';
  import { nextSteps, deliverOf } from './review.ts';
  import { prereqOf, askTeam, type Prereq } from '../../data/prereq.ts';
  import { fromServer, type Act as Action, type Said } from '../../data/served.ts';
  import type { Step } from '../../kit/readiness.ts';
  import { newestFirst, acceptsOf } from '../../data/versions.ts';
  import { availPlan } from '../../data/builder/mapReview.ts';
  import { availDraft } from '../../data/builder/avail.ts';
  import { edGraph, edAvail, availIn, mapChanges, mapYaml, readMap, type EdDraft, type PlatformMap } from '../../data/builder/reads.ts';
  import { byEnvOrder } from '../../data/builder/reads.ts';
  import { gpExpansion, declareSeed, foundAdopts, type DeclareSeed, type FoundAdopt } from '../../data/builder/reads.ts';
  import { GP_IS, builderHref, builderOrigin, type BuilderOrigin } from './arrives.ts';
  import { doorSaid, doorTitle, DOOR_ONCE } from '../../kit/doors.ts';
  import { removeDraft } from '../../data/facts.ts';
  import { watch as watchDrafts, go as goKept } from '../../data/draftStore.ts';
  import { refuseParam } from '../../data/urlParams.ts';
  import { toastAct, mayNow, may, writeDoor, type Want, type Verb } from '../../kit/acting.ts';
  import { proposedSaid } from '../../kit/propose.ts';
  import { addKindOf, addSays, addHintOf, dupKindWarn, START_DOORS, intentStep } from './addItem.ts';
  import { gwCovered, coveredSchema, noBackupField, tlsOf, certsOf, certHostAsk, expandDeclare, routeCfg, uniqName, addNode, removeNode, removeEdge, node, ownerOf, attachable, attachTargets, targetsOf, dependsOnly, connect, changesOf, loadCanvas, blankCanvas, canvasKey, newDrafts, draftFrom, waitingDraft, saveCanvas, templateFiles, gpPolicies, placedIn, plannedCode, sharedGwLine, backupLine, secretName, seqOf, draftMoved, rebase, sameJson, paletteOf, nameRank, svcGroupOrder, markPublished, codeOf, loadPos, savePos, scopeLayout, freeCell, placeIn, surfaceAt, surfaceOf, moveToSurface, SURFACES, groundRoute, modelOf, extendMinutes, CELL, isNew as isNewN, changeItemsOf, runWords, otherServicesOf, withGateways, withDependencies, withAttached, versionOf, upgradeSaid, upgradeTarget, templateName, serviceSchema, pickMatch, paletteMatch, youGet, drawnEdges, connectionsOf, seedRevision, scopePlats, attachTip, attachTag, attachesTo, attachablesOn, rankedTargets, unconnectedWords, looseOf, titled, kindSaid, dnsWords, attachName, boxRunWords, attachDefaults, defaultsOf, gatewayNote, connectWarn, routeWords, addressesOf, tunable, type GwFacts, type Where, blockCodeOf, standingPick, scopeState, flowOf, factOf, type ChangeItem, type Pt, type Rect, type Canvas, type CNode, type CEdge, type AttachPair, type Port, type PaletteItem, type Start, refTag, combineOf, keepCombined } from './canvas.ts';
  import { guardLeave, pathOf, adoptHref, type Route } from '../../router.ts';

  // svc: the service it edits ('' at Build > Build a service until one is picked or started); embedded: drawn inside the
  // service page instead of as a page of its own
  let { route, svc = '', embedded = false }: { route?: Route; svc?: string; embedded?: boolean } = $props();
  // the address's query: the route's on a page of its own, the service page's when drawn in it
  // R8-21 (RC25): the builder's title, trail, selection and level render from its address alone. An intent done once and
  // taken off the address (drop, put: history.replaceState, which no route change follows) is taken off what renders too,
  // so a trail never keeps "Add postgresql" once it is added; a new door (another route query) reads its own address.
  let addrEdit = $state<{ of: URLSearchParams; q: URLSearchParams } | null>(null);
  const srcQ = $derived(route?.query ?? q());
  const qp = $derived(addrEdit && addrEdit.of === srcQ ? addrEdit.q : srcQ);
  // RC25 (audit r3 W33): every door passes its origin with its intent (gp, adopt, through, do): the trail names where the
  // person came from, Done and a removal's Continue return there, and the shell stays as they left it, so the builder has
  // one layout whichever door opened it
  // (the one registry, kit/doors.ts builderOrigin: a removal of the service itself continues to the origin, never to the
  // service page it took away, so an Edit's origin is Services)
  const origin = $derived(embedded ? (['Services', '#/?group=domain'] as const) : builderOrigin(qp.get('from'), '', qp.get('back') ?? ''));
  // the intent the door opened it with, named last in the trail
  // what it reads once: the platform map (its environments), the catalog, the kernel's attach pairs, each published
  // service's reference and owner
  let map = $state<PlatformMap | null>(null), cat = $state<Catalog | null>(null), pairs = $state<AttachPair[] | null>(null);
  let owners = $state<Record<string, string>>({}), names = $state<string[]>([]), more = $state(false), read = $state(false);
  // the drawing waits for the platform map alone (its environments): the catalog, the attach pairs and the fleet's names
  // fill the palette as they land, so a slow read of 500 names never leaves the page on "Reading the platform…" (the
  // crawl shard at 1440 that drew no builder)
  let mapRead = $state(false);
  $effect(() => { untrack(() => void readMap().then((m) => { if (!mapRead) { map = m; mapRead = true; } })); });
  // the rest of the first read; a pick typed before the fleet's names landed waits for them (pickService)
  let namesRead: Promise<unknown> = Promise.resolve();
  $effect(() => { untrack(() => void (namesRead = Promise.all([soft(readMap()), soft(catalogWithFacts()), soft(readAttachments()), soft(serviceNames())]).then(([m, ct, at, sn]) => {
    // a read that failed is unknown, never a page left reading forever
    if (m) map = m; mapRead = true; cat = ct; pairs = at ? at.pairs ?? [] : null;
    owners = sn?.owners ?? {}; names = sn?.names ?? []; more = !!sn?.more; fleetNames = sn; read = true;
    // the fleet's shared gateways: the services that claim the gateway offering
    const gk = ct?.offerings.find((o) => o.n === 'gateway')?.key;
    const filing = [gk ? usersOf(gk).then((u) => { gws = [...new Set([...gws, ...(u ?? []).map((x) => x.n)])]; }) : null,
      // a gateway nobody's consumers read yet (built, not running) is found by its own configurations
      ...names.filter((x) => /gateway|gw\b|ingress/.test(x)).slice(0, 10).map((n) => boxesOf(n).then((c) => { if (c?.some((x) => x.offering === 'gateway') && !gws.includes(n)) gws = [...gws, n]; }))];
    void Promise.allSettled(filing).then(() => { gwFiled = true; });
  }))); });
  let gws = $state<string[]>([]);
  // gwFiled: the reads that file a service under Shared gateways have answered. Services to call lists its rows only then, so
  // each row's one outcome (a call) is decided before the click, never by a read the click starts (path-graph 25: the
  // copies of one row reached two states, the last one's read still on its way when the walk judged it)
  let gwFiled = $state(false);
  // R9-24 (RC37): a picker of services that exist lists the declared ones; one Pacto only found running is described from
  // its own door (From a running workload), listed once there, never mixed in here
  const pickable = $derived(names);
  // the fleet's services with their owners and domains: a new service's domain defaults from its team's (cold test 5 C12)
  let fleetNames = $state<ServiceNames | null>(null);
  // each offering with its consume entries (read from its detail once it is on the canvas), so a claim writes the
  // configuration its snippet names
  let rich = $state<Record<string, Off>>({});
  const offs = $derived(((cat?.offerings ?? []) as Off[]).map((o) => rich[o.n] ?? o));
  // an offering whose detail does not read plans as the catalog lists it: a read that failed never leaves the review waiting
  const enrich = (name?: string) => { const o = (cat?.offerings ?? []).find((x) => x.n === name); if (o && !rich[o.n]) void withEntries(o).then((x) => { rich[o.n] = x ?? o; }); };
  // the same for a fresh edit and a restored draft (cold test 6, B1): every block on the canvas is read once the catalog
  // is, so a draft restored before the catalog landed is read when it does
  $effect(() => { if (!cat?.offerings) return; for (const n of c.nodes) if (n.offering) untrack(() => enrich(n.offering)); if (c.edges.some((e) => e.kind === 'route')) untrack(() => { enrich('http-route'); enrich('grpc-route'); }); });
  const P = $derived(pairs ?? []);
  const envs = $derived(map?.rungs ?? []);
  // the service it edits, by name: the door's, or the one picked or started here
  let scope = $state('');
  // R5-27 (RC25): from the door's intent alone (kit/doors.ts doorSaid), with the service once one is picked
  // only a new door moves it: the page reads again on every live tick with the same svc, which must never reset a service
  // started here (cold test 1 B7)
  let door: string | undefined;
  // R13-10 (RC46): the door is the service and the origin it came from (from=, which the builder never consumes): another
  // door (New service after a declare link) starts from that door's own service, never the drawing the last door left open
  $effect.pre(() => { const s = svc, d = `${s}\u0000${qp.get('from') ?? ''}`; untrack(() => { if (d !== door) { if (door !== undefined) once.clear(); door = d; scope = s; } }); });
  // the service as its page reads it: who calls it and what it calls, and the environments its Stages run in
  // asked: what its read answered (absent: no contract); had: whether this builder ever drew it or found it, so a service
  // that disappears is gone (scopeState), never a read that waits forever (cold test 3 lane J)
  let model = $state<ServiceModel | null>(null), asked = $state<'pending' | 'found' | 'absent'>('pending'), had = $state({ drawn: false, found: false }), askedFor = '';
  // read again on every live tick, so what a publish moved (the version just published) is what the panels name (cold test 3 M7)
  // a new service drawn here (not published yet) is never the published service of its name: a golden path's draft carries
  // its template service's name until renamed, and read as that service it took the template's base, callers and team and
  // reset the name being typed (own-work journey). It reads as absent, like any new name, until it is published
  // the draft this builder edits (declared before what reads it)
  let c = $state<Canvas>({ env: '', nodes: [], edges: [] });
  const newScope = $derived(!!scope && c.nodes.some((n) => isNewN(n) && n.name === scope));
  // pubScope: the published service every read of the published contract here reads ('' for a new one)
  const pubScope = $derived(newScope ? '' : scope);
  $effect(() => { const s = scope, nw = newScope; void live.tick; untrack(() => { if (askedFor !== s) { askedFor = s; model = null; asked = 'pending'; had = { drawn: false, found: false }; } if (nw) { model = null; asked = 'absent'; } else if (s) void loadIso(s).catch(() => null).then(async (m) => {
    // a service it found that reads as none is gone only once the fleet lists it no more: a failed read keeps it
    if (!m && had.found && (await soft(readEntities({ kinds: ['service'], name: s, limit: 5 })).then((a) => !a || !!a.entities?.some((e) => e.label === s)))) return;
    if (scope !== s || newScope) return; model = m; asked = m ? 'found' : 'absent'; if (m) had.found = true; }); }); });
  // the published contract the review's diff starts from: the newest published revision's pacto.yaml (cold test 2, C3)
  let bases = $state<Record<string, string>>({});
  $effect(() => { const m = model; bases = {}; if (m?.revKey) untrack(() => void ask('fleetRevisionDocument', m.revKey!, 'pacto.yaml').then((d) => { if (model === m) bases = { [m.name]: d.document.content }; }, () => undefined)); });
  // every environment the service runs in: what it claims reaches each of them (its configurations are set once)
  // (the platform's environments its Stages deliver, else those its targets report), in the platform's one order
  // audit r3 W17 (RC09): a declared workload already runs where Pacto saw it (its start's observed environments, read once)
  const observedIn = $derived(((st) => (st?.k === 'workload' ? st.observed ?? [] : []))(c.nodes.find((n) => n.kind === 'service' && n.name === scope && !n.pub)?.start));
  // the workload a declare start adopts: it runs already, wherever Pacto saw it, so nothing says it runs nowhere
  const adopting = $derived(((st) => (st?.k === 'workload' && st.workload ? st.workload : ''))(c.nodes.find((n) => n.kind === 'service' && n.name === scope && !n.pub)?.start));
  const runsIn = $derived(byEnvOrder(model?.stages?.length ? model.stages : !model && observedIn.length ? observedIn : [...new Set((model?.targets ?? []).map((t) => t.env).filter(Boolean))], envs.map((r) => r.name)));
  // the environment: the address's, else the first its Stages run in, else the first of the platform map
  // cold test 8 C9: the first environment, in ladder order, where the service runs; an address naming one it does not run
  // in (a route builder's dev) falls back to it
  // R18-36 (RC17): a service that runs nowhere yet shows the first environment of the ladder most services take (where
  // the team's services actually run, test for payments), never the platform's first environment no service uses (dev)
  const usualEnv = $derived(((l) => (l ? envs.find((r) => r.id === l.path[0])?.name ?? '' : ''))([...(map?.ladders ?? [])].filter((l) => l.services > 0).sort((a, b) => b.services - a.services)[0]));
  // R7-13: Plan the upgrade of an advisory opens where the version it fixes runs furthest along the ladder (prod, where the
  // advisory runs), never on test while the CVE runs in prod
  const env = $derived(((a) => (a && (!runsIn.length || runsIn.includes(a)) ? a : ''))(qp.get('env') ?? '') || (qp.get('cve') ? runsIn.at(-1) : runsIn[0]) || usualEnv || envs[0]?.name || '');
  // R16-11 (RC52): an address naming an environment the service does not run in is said through the one notice
  // (data/urlParams.ts refuseParam), with the environment shown instead, never dropped silently
  $effect(() => { const a = qp.get('env') ?? ''; if (a && scope && env && runsIn.length && !runsIn.includes(a)) untrack(() => refuseParam('env', `${scope} does not run in ${a}, so the drawing shows ${env}`)); });
  // the picker lists the service's own environments; a new service, which runs nowhere yet, the platform's (cold test 2, C1)
  const pickEnvs = $derived([...new Set([...(runsIn.length ? runsIn : envs.map((r) => r.name)), ...(env ? [env] : [])])]);
  // cold test 3 C2: the picker scopes what the drawing shows, never where a change lands, and says so in one sentence
  // r5 M13: before a service is picked there is nothing to deliver yet, so it says what to do first
  // unified audit round 1, U48: a change reaches its environments in promotion order, so the sentence names the order
  const envWhy = $derived(!scope ? 'Pick a service, or start a new one, to see what runs there.' : !model && observedIn.length ? `${scope} runs in ${andList(observedIn)} as Pacto saw it; publishing describes it there.` : !model && adopting ? `${scope} runs as ${adopting}; publishing describes it.` : runsIn.length > 1 ? `A change you publish reaches ${runsIn[0]} first, then ${andList(runsIn.slice(1))}, each once its gates pass.` : runsIn.length ? `A change you publish reaches ${runsIn[0]}, where ${scope} runs.` : 'A new service runs nowhere until it is delivered.');
  // where this builder is: the service page it is drawn in, else Build a service (a service's builder is its page in Edit,
  // cold test 5 M14; a new one has no page until it is published); the environment picker writes it
  const svcHref = (n: string) => `#/services/${encodeURIComponent(n)}`;
  const here = $derived(builderHref(embedded ? { svc: scope } : {}).split('?')[0]);
  const hereQ = (o: Record<string, string>) => builderHref(embedded ? { ...o, svc: scope } : o);
  // R4-03 (RC46): the builder edits only its own object. An attachable the canvas puts on the environment makes it available
  // there, and that edit lives in this service's draft (c.avail), never in the shared platform map draft: a gate added at
  // Path to production, or an offering's environments chosen in the Offer wizard, never shows here or publishes with it
  const md = $derived<EdDraft | null>(map ? availDraft(map, c.avail) : null);

  // saved: the canvas as last loaded or kept, the state an edit is measured against (a settings form writes its value
  // in place before it calls edit, so the state just before f already holds the change)
  let saved = '';
  // the stamp this tab last kept the draft under: another tab that published or changed it leaves another (draftMoved)
  let seq = '';
  // svcV: the drawn service's own fields as its form holds them (name, owner, domain)
  let svcV = $state<Record<string, string>>({});
  // the team that owns the service drawn: a published one's, as the server reads it (a published service whose team Pacto
  // does not read answers by kit/acting noOwner); a new one's, the owner its form names, else the reader's own team (ownWant)
  // ownWant carries no owner since R13-01 (it asks of the reader's own objects, MINE): a new service with no owner named is
  // the team the server reads for what the reader makes (mineTeam), and its permission is asked of MINE (mayNew)
  const teamOf = (n?: CNode) => (n ? n.owner ?? n.base?.owner ?? owners[n.name] ?? '' : '');
  // teamOf: a service block's team as its form starts from (its own pick, even none yet, its published base, the fleet's
  // owner: a new service's owner left empty stays empty, never a fleet service's of the same name). The drawn
  // service's team is its own block's, never the form's of the block selected: placing api-gateway beside an adopted
  // legacy-billing selected it, and Try in a temporary environment then asked team platform-foundations (path-graph alike)
  const drawnTeam = $derived(teamOf(c.nodes.find((n) => n.kind === 'service' && n.name === scope)));
  const svcTeam = $derived(model ? model.team : drawnTeam || mineTeam());
  // audit r3 W03 (RC02): the one permission result (kit/acting mayDraft) decides up front: a view-only person or an agent
  // builds nothing; a person off the owning team draws a draft the team reviews
  // placed: the block the person placed last, which the drawing brings into view when nothing is selected (a block the
  // builder connects for them leaves the selection empty, and was left cut off at the drawing's edge)
  let placed = $state('');
  const drawWant = $derived<Want>(svcTeam ? { owner: svcTeam, verb: 'edit', what: scope || 'the service' } : ownWant('create', scope || 'a new service'));
  const drawMay = $derived(model || drawnTeam ? mayDraft(svcTeam, scope || 'the service') : mayNew('create', 'a new service'));
  // RC85: while the answer loads nothing is drawn as editable (busy), and no refusal is said
  const can = $derived(when(drawMay, { loading: false, allowed: true, refused: false }));
  // undo: reactive, so Undo says "Nothing to undo yet." exactly while the stack is empty (kit/Act)
  const undo = $state<string[]>([]);
  // edits: the changes a person made here since the room opened (the drawing frames the whole room until the first)
  let edits = $state(0);
  // the unfinished new services offered to continue, read again after every edit (an Undo removes one) and on every
  // drawing, never a list left from an earlier moment of the page
  // R10-07 (RC46): read again on every change of the one draft store, so a Discard from any list takes the row away at once
  let dgen = $state(0);
  $effect(() => watchDrafts(() => dgen++));
  const resumable = $derived.by(() => { void edits; void c; void dgen; return newDrafts(session.data?.user ?? '', names); });
  // R10-07 (RC46): the unfinished new service this golden path already started, offered back (Continue or Discard) by every
  // door that would start a second draft from the same source (?gp=, the start list, Build's golden path cards)
  const gpHad = $derived.by(() => { void edits; void dgen; return gpOffer ? draftFrom(`gp:${gpOffer}`, session.data?.user ?? '', names) : ''; });
  // discardNew: an unfinished new service thrown away from the picker through the one removal (10 s Undo)
  const discardNew = (d: string) => { removeDraft(canvasKey(loadCanvas(env, d, session.data?.user ?? '')), d); };
  // Discard it and start again: the draft this golden path started goes through the one removal, then the start runs anew
  function restartGp() { const g = cat?.golden.find((x) => x.n === gpOffer); removeDraft(canvasKey(loadCanvas(env, gpHad, session.data?.user ?? '')), gpHad); if (g) void startFrom(g, true); }
  // the service's draft, opened once per service: an environment read late (or picked) only changes what the drawing
  // shows, never which draft it is (cold test 5 B1)
  // its undo steps come back with it (cold test 6, C4)
  // each person opens their own: a switch of person opens theirs (cold test 8 C3)
  $effect.pre(() => { const e = env, s = scope, u = session.data?.user ?? ''; untrack(() => { if (!c.id || (c.scope ?? '') !== s || (c.by ?? '') !== u) reopen(e, s, u); else if (c.env !== e) c.env = e; }); });
  // reopen: the draft of service s as the draft store holds it now (also after an Undo put a removed draft back)
  // seed: draw the published service under it again (a reopen outside the first opening, which the seed effect draws)
  function reopen(e = env, s = scope, u = session.data?.user ?? '', seed = false) { const d = loadCanvas(e, s, u); seq = seqOf(d.id); undo.length = 0; undo.push(...(d.undo ?? [])); delete d.undo; c = d; saved = JSON.stringify(d); edits = 0; if (!s && c.scope) scope = c.scope; if (c.nodes.some((n) => !n.pub) || c.edges.some((x) => !x.pub)) setTimeout(() => queuePlan()); if (seed && model && s && model.name === s) seedScope(model, e); }
  // the service and its neighbours, drawn live: it, what calls it and what it calls (from its page's read), and what it
  // uses and what attaches to each (from its current revision)
  // (once the catalog is read: a claim is drawn as the offering the catalog names)
  // the callers a contract declares seed from the served callers (RC10), so it waits while they are read
  $effect(() => { const m = model, e = env; if (!m || !scope || !read || CALLERS?.state === 'loading') return; untrack(() => seedScope(m, e)); });
  function seedScope(m: ServiceModel, e: string) {
    if (c.env !== e || c.scope !== m.name) return;
    // one node per service: the node a person drew for a service they just published is the one the fleet now reads
    const add = (name: string, extra: Partial<CNode> = {}) => { const had = c.nodes.find((n) => n.kind === 'service' && n.name === name); if (had) return had.id; const id = `stage:${name}`; c.nodes.push({ id, kind: 'service', name, start: { k: 'existing' }, pub: true, ...extra }); return id; };
    const me = add(m.name);
    // a published dependency on it is a contract that declares it (a caller only a source observed declares none)
    // callers Pacto cannot tell seed nothing: the drawing never shows a contract it did not read
    if (callerRows) for (const name of callerRows.filter((d) => d.recon === 'declared' || d.recon === 'both').map((d) => d.name)) { const id = add(name); const eid = `dep:${name}:${m.name}`; if (!c.edges.some((y) => y.id === eid)) c.edges.push({ id: eid, kind: 'dep', from: id, to: me, pub: true }); }
    for (const d of m.deps.filter((x) => !x.offering && !x.unresolved)) { const id = add(d.name, d.ext ? { start: { k: 'external', identity: d.name } } : {}); const eid = `dep:${m.name}:${d.name}`; if (!c.edges.some((y) => y.id === eid)) c.edges.push({ id: eid, kind: 'dep', from: me, to: id, pub: true }); }
    void seedClaims(node(c, me)!, e).then(() => { seeded = m.name; });
    // what its published revision says of its own fields, which an edit of them is planned against (cold test 5 C12)
    // ponytail: read once per drawing; a publish here moves it (markPublished), a change made elsewhere shows on reopening
    const meN = node(c, me)!; if (!meN.base) meN.base = { owner: m.team || undefined, domain: m.domain || undefined };
    // RC46: the draft edits the newest published version; one published since it started (another tab, person or agent)
    // re-bases it. The one stale-base answer (data/builder/drafts.ts staleBase) compares the draft's base revision with the
    // server's record of who signed the newest version and the identity the person's signature names (the session's
    // signsAs): the person's own publish re-bases without a word, whatever this browser remembers; a read older than the
    // draft's base never re-bases it backwards
    if (m.version) void publishedVersion(m.name, m.version, c.rev ?? '').then((served) => {
      if (c.scope !== m.name) return;
      const sb = staleBase(c, served, session.data?.signsAs ?? '');
      if (sb === 'behind' || !rebase(c, m.name, served.version, { owner: m.team || undefined, domain: m.domain || undefined }, served.newer)) return;
      if (sb === 'other') say(`${m.name} ${served.version} was published by ${identity(publisherOf(served))} since this draft started: your changes now apply to ${served.version}.`);
      else if (sb === 'unknown') say(`${m.name} ${served.version} was published since this draft started: your changes now apply to ${served.version}.`);
      else if (sb === 'unread') say(`${m.name} ${served.version} was published since this draft started, and Pacto could not read who published it: your changes now apply to ${served.version}.`);
      keep();
    });
    // its interfaces, so a gateway can route one; and which neighbours are gateways. A service just published from a golden
    // path drew none of its own: what the fleet reads is both its published interfaces and its drawing, so publishing
    // leaves no change behind (round 9, D2: the leave guard said "1 change is not published" right after Published)
    void portsOf(m.name).then((ps) => { const n = node(c, me); if (!n || !ps) return; if (n.base) { const followed = n.ports === undefined || sameJson(n.ports, n.base.ports ?? []); n.base = { ...n.base, ports: ps }; if (followed) n.ports = ps; } else if (n.ports === undefined) n.ports = ps; }); // undefined: never read; [] a person changed (it differs from the published) is theirs, which a re-read never undoes; ports they never changed follow the published ones (V02: a golden path's draft never invents "stops offering api")
    for (const n of c.nodes.filter((x) => x.kind === 'service' && x.pub && x.id !== me)) markGateway(n);
  }
  // the service whose live claims are drawn: ?add= waits for them, so an offering it has already is selected, never added twice
  let seeded = $state('');
  // a published service is a gateway when it uses the gateway offering
  const markGateway = (n: CNode) => gws.includes(n.name) ? void (n.gateway = true) : void boxesOf(n.name).then((cfgs) => { if (cfgs?.some((x) => x.offering === 'gateway')) { const y = node(c, n.id); if (y) y.gateway = true; } });
  // an existing service placed from the list: drawn live, a neighbour once it is connected. call: false when the caller
  // draws the connection itself (routeThrough routes through a gateway; a call drawn first made its route "connected already")
  function placeService(name: string, call = true) {
    const id = `stage:${name}`, had = c.nodes.some((n) => n.id === id);
    if (!had) edit(() => { c.nodes.push({ id, kind: 'service', name, start: { k: 'existing' }, pub: true }); });
    // placed already: its panel takes the focus, so asking again lands on it
    if (had) setTimeout(() => sideEl?.querySelector<HTMLElement>('button, a[href], input:not([disabled])')?.focus(), 50);
    const n = node(c, id)!; if (gws.includes(name)) n.gateway = true; markGateway(n); sel = id;
    // RC70 (R6-36): a click on a service to call connects it, as the Add list says (addItem.ts addSays 'call'); one already
    // called is said so by the connect rule
    if (call && me && !c.edges.some((e) => e.from === me.id && e.to === id)) { from = me.id; join(id, '', true, !had); return; }
    say(`Placed ${name}. Drag from ${scope} onto it to call it${n.gateway ? ' or route through it' : ''}.`);
  }
  // Build > Build a service: an existing service opens its builder; a new one starts here and becomes the one it edits
  // a typed name opens its service at once when it names one and starts no other ("payments" waits while
  // payments-webhooks exists: Enter or leaving the field opens it)
  const onlyName = (raw: string) => { const v = raw.trim(); return names.includes(v) && !names.some((n) => n !== v && n.startsWith(v)); };
  // a fleet past the first page of names: a name the list lacks is asked for by name
  async function pickService(name: string) {
    await namesRead;
    // one partial match is the service meant (r4 C16: "chargebacks" named chargebacks-service)
    const v = pickMatch(name, names) || name.trim();
    const known = !!v && (names.includes(v) || !!(await soft(readEntities({ kinds: ['service'], name: v, limit: 5 })))?.entities?.some((e) => e.label === v));
    // the environment goes along only when the address named one: the service picked opens where it runs (cold test 11
    // C15: a route started from a gateway's page kept the platform's first environment, dev, which the service lacks)
    if (known) goKept(builderHref({ svc: v, env: qp.get('env') ?? '', add: qp.get('add') ?? '', find: qp.get('find') ?? '', through: qp.get('through') ?? '' }, (qp.get('from') || undefined) as BuilderOrigin | undefined));
    else if (v) say(`No published service is called ${v}. Pick one from the list, or start a new one below.`);
  }
  // what a published service uses and what attaches to each, read from its newest published revision: drawn live in front of it
  // the values each published block of the service was published with: the review says an edit against them (cold test 5 C9)
  let pubVals = $state<Record<string, Readonly<Record<string, string>>>>({});
  async function seedClaims(svc: CNode, e: string) {
    const cfgs = await boxesOf(svc.name);
    if (!cfgs || c.env !== e) return;
    const deps = model?.name === svc.name ? model.deps.filter((x) => x.offering && !x.unresolved) : [];
    // a block it only depends on was published with no values
    if (svc.name === scope) pubVals = Object.fromEntries([...deps.map((d) => [d.name, {}]), ...cfgs.map((x) => [x.name, x.values ?? {}])]);
    // a published box takes its published id here: the selection follows it, so a click right after a publish stays (r6 M16)
    const was = node(c, sel);
    seedRevision(c, svc, cfgs, deps, (o) => (cat?.offerings ?? []).some((x) => x.n === o));
    if (was && sel !== was.id) sel = was.id;
  }
  // the draft is kept with its undo steps, so a reload undoes what the person did before it (cold test 6, C4)
  // cold test 8 C3: the first change files who started the draft and when, so work found in this browser names its author
  const keep = () => { if (!c.at && (c.nodes.length || c.edges.length)) c.at = new Date().toISOString(); const s = $state.snapshot(c) as Canvas; saved = JSON.stringify(s); seq = saveCanvas(s, undo); };
  // cold test 8 M18: each new edit replaces the status line ("Draft discarded" never outlives the next change)
  // an edit that changes nothing leaves no Undo step (builder round 10 C15: Undo stood enabled with no change made), and
  // says so: a press never ends in silence (the did-nothing rule, kit/press.silent.arch.test.ts)
  const edit = (f: () => void) => { const at = JSON.stringify($state.snapshot(c)); f(); const now = JSON.stringify($state.snapshot(c)); const before = now === at && saved ? saved : at; if (now === before) { say('That changes nothing: the draft already holds it.'); return; } lastConnect = null; if (c.untouched) { delete c.untouched; drop('gp'); } pvSaid = ''; undo.push(before); if (undo.length > 100) undo.shift(); edits++; say(''); keep(); flow.reset(); queuePlan(); };
  // cold test 8 C18: an undo is a layout change too, so the drawing frames it again (Scene.gen)
  // Undo is enabled only when it changes the drawing (cold test 11 m8: it looked enabled with 0 changes): a history entry
  // equal to what is drawn now takes nothing back (back skips it); after Discard draft the entry is the draft, so Undo brings
  // it back
  const now$ = $derived(JSON.stringify($state.snapshot(c)));
  const undoable = $derived(undo.some((e) => e !== now$));
  function back() { lastConnect = null; while (undo.length && undo[undo.length - 1] === now$) undo.pop(); const s = undo.pop(); if (!s) return; c = JSON.parse(s); edits++; keep(); flow.reset(); queuePlan(); say('Undone.'); }
  // Discard draft: the drawing goes back to what is published, through the one removal of a draft (R6-10, RC46: data/facts
  // removeDraft), whose 10 s Undo puts it back whole and which names a proposal of it that still waits
  function discardDraft() {
    const s = scope, said = removeDraft(canvasKey(c), s || 'this drawing', () => { if (scope === s) reopen(env, s, undefined, true); else scope = s; });
    undo.push(JSON.stringify($state.snapshot(c))); edits++; // the builder's own Undo brings it back too (cold test 6, C4)
    c = { id: c.id, env: c.env, scope: c.scope, nodes: [], edges: [] };
    if (model) seedScope(model, env);
    // R16-11 (RC25): the door that started the draft is done once its draft is discarded: its once-only intent (gp=, add=)
    // leaves the address, so a reload never starts the discarded draft again under a new draft=
    for (const k of DOOR_ONCE) drop(k);
    keep(); flow.reset(); probe.reset(); sel = ''; say(`Draft discarded.${said ? '' : ' Undo brings it back.'}`);
  }
  // R6-10: once a proposal holds the draft (data/draftStore.ts sent, on the ask's write), the drawing shows what is
  // published again and the unsaved bar empties: the proposal is listed once, under Pending drafts, never offered twice
  let sentFor = '';
  $effect(() => {
    const k = flow.proposed && flow.published.length && !flow.refused ? flow.published.map((p) => p.ref).join(',') + flow.joined : '';
    if (!k || k === sentFor) { if (!k) sentFor = ''; return; }
    sentFor = k;
    untrack(() => { const team = flow.proposed, was = scope; cancelPlan(); probe.reset(); sel = ''; if (model && model.name === was) reopen(env, was, undefined, true); else { scope = ''; reopen(env, ''); } say(`${proposedSaid({ team }, flow.joined)} It is listed under Pending drafts, where you can see or withdraw it.`); });
  });

  // ── the changes: the platform map and every block that plans now; a new service's edges wait until its first revision
  // is published, and the next Review and publish plans them ──
  const G = $derived(map && md ? edGraph(map, md) : null);
  // R11-07 (RC46): the map's one planned change, the list the unsaved bar and its drawer count: the canvas's own
  // availability edits over the published map (R16-07: never the stored platform map draft's ask, whose sent change came
  // back here as its own inverse)
  const mapPend = $derived(map ? availPlan(map, c.avail) : []);
  const mapDirty = $derived(mapPend.length > 0);
  // a block with an empty required field blocks the review: it says which, never OK
  // an offering claimed before its consume entries are read (enrich, above) would plan without the configuration it
  // brings, so the review waits for them and plans again once they land
  // a draft restored before the catalog is read waits for it too: planned then, its claims would drop out (cold test 6, B1)
  const reading = $derived(c.edges.filter((e) => !e.pub && e.kind === 'claim').map((e) => node(c, e.to)?.offering ?? '').filter((o) => !!o && (!read || (!!cat?.offerings.some((x) => x.n === o) && !rich[o]))));
  // R15-fields: a draft another tab moved and a read still on its way hold the plan (Hold), never a refusal with a code
  function changes(): BlockChangeBody[] | Hold {
    // V02: a tab never publishes a draft another tab published or changed since this one kept it
    const moved = draftMoved($state.snapshot(c) as Canvas, seq); if (moved) return { hold: 'moved', why: moved };
    if (reading.length) return { hold: 'reading', why: `Pacto is reading what ${andList(reading)} ${reading.length > 1 ? 'bring' : 'brings'} to the service` };
    // a route planned before Pacto read its gateway's base domains would publish with no host
    if (gwReading.length) return { hold: 'reading', why: `Pacto is reading where ${andList(gwReading)} ${gwReading.length > 1 ? 'answer' : 'answers'}` };
    // a call names the called service by its published reference, else by name: planned once the registry's answer of
    // each is read, so a reference read late never turns a call into one by name
    if (refUnread.length) return { hold: 'reading', why: `Pacto is reading what the registry holds of ${andList(refUnread)}` };
    if (!acc) return { hold: 'reading', why: 'Pacto is reading the range each call accepts' };
    const { now } = changesOf(c, offs, refs, where, acc);
    const m = mapDirty && map && G && md ? (mapChanges(G, md, () => [], mapYaml(G, md), 'canvas') as BlockChangeBody[]) : [];
    return [...m, ...now];
  }
  // one Review and publish: what plans now, then, right after it publishes and in the same change set, the edges of the
  // services it created (their claims, routes and attachments), planned against the revisions it published
  // R4-04 (RC02): a published service's owner decides who publishes: the page's owner line, Review's Who publishes and the
  // verb read the one decision (a person on another team sends it to them as a draft)
  // planWith: what the Review's flow and the live check (probe) both plan, the changes and the later ones (a new service's
  // blocks, planned once it is published): one plan, so a refusal of a later change (lgtm's values.database on a service a
  // golden path starts) holds Try and Review before the click, never only in the drawer after it (path-graph 34)
  const planWith: NonNullable<Parameters<typeof createBlockFlow>[1]> = { named: true, then: async (done) => { const r = { ...refs, ...Object.fromEntries(publishedRefs(done.steps)) }; return changesOf(c, offs, r, where, await acceptsOf(Object.values(r).map(refTag))).later; } };
  const flow = createBlockFlow(changes, { ...planWith, set: true, owner: () => (me && node(c, me.id)?.pub ? (node(c, me.id)?.base?.owner ?? owners[me.name] ?? '') : '') });
  // one item an action (an attachment with the claim it brings), each claim with the environments it reaches; once
  // planned, the service's first item says the version it goes to
  // the gateways a drafted route goes through: who owns each and where its Stages run, said with the route (cold test 2, C8)
  let gwFacts = $state<Record<string, GwFacts>>({});
  const routeGws = $derived([...c.edges.flatMap((e) => (e.kind === 'route' && !e.pub ? [node(c, e.to)?.name ?? ''] : [])), ...routeOffs().map((n) => String(n.values?.gateway ?? ''))].filter(Boolean));
  $effect(() => { for (const g of routeGws) if (!gwRead[g]) untrack(() => void whereOf(g)); });
  // the shared gateways the Add list offers say who runs them and what their certificate covers (R18-63)
  // (read only: a gateway listed is no route yet, so nothing warns about where it runs)
  const gwListed = new Set<string>();
  $effect(() => { for (const x of gwCands.slice(0, 10)) if (!gwFacts[x.n] && !gwListed.has(x.n)) untrack(() => { gwListed.add(x.n); void gatewayFacts(x.n).catch(() => null).then((f) => { if (f && !gwFacts[x.n]) gwFacts[x.n] = f; }); }); });
  // where the other end of a connection runs, read once a name and checked the moment it is connected, whatever the path
  // (a drag, a click in the list, a route's gateway picked in its settings): one that runs in none of the service's
  // environments warns at once with the fix (rule c, cold test 5); the review's blocking finding stays
  const whereAsked = new Set<string>();
  // the gateways whose read has answered (with facts or none): the review waits for them, then plans again
  const gwRead = $state<Record<string, boolean>>({});
  const gwReading = $derived(routeGws.filter((g) => !gwRead[g] || !gwAddr[addrKey(g)]));
  $effect(() => { if (reading.length || gwReading.length || refUnread.length || !acc) return; untrack(() => { if (flow.hold?.hold === 'reading') void flow.preview(); if (probe.hold?.hold === 'reading') queuePlan(); }); });
  function whereOf(name: string) {
    if (whereAsked.has(name)) return; whereAsked.add(name);
    const self = scope;
    void gatewayFacts(name).catch(() => null).then((f) => {
      if (f) gwFacts[name] = f;
      gwRead[name] = true;
      const w = f && self === scope ? connectWarn({ name, ...f }, { name: self, envs: runsIn }) : '';
      if (w && !msg.includes(w)) say(`${msg} ${w}`.trim());
    });
  }
  // the environments the service's contract declares: a public address set apart for one is written to its values file
  let declared = $state<string[]>([]);
  $effect(() => { const s = pubScope; declared = []; if (s) untrack(() => void declaredOf(s).then((d) => { if (s === pubScope) declared = d ?? []; })); });
  // R15-fields: where the service answers through each route's gateway, served by the host rule (GET /api/fleet/gateway-fit,
  // pkg/prereq AddressesOf) for this service and its environments, read again when either changes
  let gwAddr = $state<Record<string, Pick<GwFacts, 'addresses' | 'address'>>>({});
  const addrKey = (g: string) => `${scope}\n${runsIn.join(',')}\n${g}`;
  const addrAsked = new Set<string>();
  $effect(() => { for (const g of new Set(routeGws)) { const k = addrKey(g), svc = scope, es = [...runsIn]; if (!addrAsked.has(k)) untrack(() => { addrAsked.add(k); void gatewayAddresses(svc, g, es).then((a) => { gwAddr[k] = a; }, () => { gwAddr[k] = {}; }); }); } });
  const gwWhere = $derived(Object.fromEntries([...new Set([...Object.keys(gwFacts), ...routeGws])].map((g) => [g, { ...(gwFacts[g] ?? { owner: '', envs: [] }), ...gwAddr[addrKey(g)] }])));
  const where = $derived<Where>({ envs: runsIn, declared, gws: gwWhere });
  // C8: where a route block this publishes answers, and through which shared gateway and whose (cold test 3)
  // a block that names a shared gateway draws that gateway as a neighbour, its line ending there (cold test 3, C8)
  $effect(() => { for (const n of c.nodes) { const g = n.kind === 'offering' ? String(n.values?.gateway ?? '') : ''; if (g && !c.nodes.some((x) => x.kind === 'service' && x.name === g)) untrack(() => c.nodes.push({ id: `stage:${g}`, kind: 'service', name: g, start: { k: 'existing' }, pub: true, gateway: true })); } });
  function routeOffs() { return c.nodes.filter((n) => n.kind === 'offering' && (!n.pub || n.changed) && offs.find((o) => o.n === n.offering)?.fam === 'route'); }
  // each route's public address in each environment (r5 B4); Who publishes says the gateway's sign-off, so these do not
  const routeNotes = $derived([...routeOffs().map((n) => { const g = String(n.values?.gateway ?? ''); return routeWords(n.name, n.values ?? {}, gwFacts[g], { name: scope, envs: runsIn }, g ? addrOf(n, g) : hostOf(n), false); }),
    ...c.edges.filter((e) => e.kind === 'route' && !e.pub).map((e) => { const g = node(c, e.to)?.name ?? '', hs = addrOf(e, g); return hs.some((x) => x.host) ? routeWords(`${possessive(scope)} ${e.port} interface`, { gateway: g }, undefined, undefined, hs) : ''; }).filter(Boolean)]);
  const routeNote = (t: string) => { const g = / through ([^,\s]+)/.exec(t)?.[1] ?? '', n = gwFacts[g] ? gatewayNote({ name: g, ...gwFacts[g] }, { name: scope, envs: runsIn }, false) : ''; return t.startsWith('Route ') && n ? `${t}. ${n}` : t; };
  // the public address of a block or route connection in each environment: the one set on it, else from the gateway
  // (one address in every environment where the offering sets its host once in the contract: tunable, cold test 11 B2)
  // R15-hosts: an address is judged by the server's plan of this service's change, run as it is typed (PublicAddress's
  // field check): a host another service, or this service in another environment, holds on the cluster is refused there
  function addrPlan(): PlanCheck | null {
    let ch: BlockChangeBody | undefined;
    try { ch = changesOf(c, offs, refs, where, acc ?? {}).now.find((x) => x.kind === 'service' && x.name === scope && 'edit' in x); } catch { return null; } /* a draft that does not plan yet has nothing to check */
    return ch ? () => planBlock(ch).then((p) => p.refusals ?? []) : null;
  }
  function addrOf(x: CNode | CEdge, g: string) { const typed = 'values' in x ? x.values?.host ?? '' : ''; return addressesOf(gwWhere[g], runsIn, { ...Object.fromEntries(runsIn.map((e) => [e, typed])), ...x.hosts }, tunable(offOfAddr(x), 'host')); }
  // the offering whose host field an address fills: a block's own, a route connection's http-route or grpc-route by its port
  function offOfAddr(x: CNode | CEdge) { return offs.find((o) => o.n === (x.kind !== 'route' ? (x as CNode).offering : me?.ports?.find((p) => p.name === x.port)?.protocol === 'grpc' ? 'grpc-route' : 'http-route')); }
  // a person sets one environment's address; a block keeps its first environment's in its own host field, which the form
  // no longer shows (one place to set it)
  function setAddr(x: CNode | CEdge, g: string, env: string, host: string) {
    edit(() => { x.hosts = tunable(offOfAddr(x), 'host') ? { ...Object.fromEntries(addrOf(x, g).map((a) => [a.env, a.host])), [env]: host } : Object.fromEntries(runsIn.map((e) => [e, host])); if (x.kind === 'offering') { x.values = { ...(x.values ?? {}), host: x.hosts[runsIn[0]] ?? '' }; if (x.pub) x.changed = true; } });
  }
  // a new block that names a gateway gets its public addresses as soon as Pacto reads the gateway's base domains, so its
  // host is never left empty nor guessed with no domain
  $effect(() => { for (const n of routeOffs()) { const g = String(n.values?.gateway ?? ''), hs = g && !n.hosts && !n.values?.host && gwWhere[g]?.addresses ? addrOf(n, g) : []; if (hs.some((h) => h.host)) untrack(() => { n.hosts = Object.fromEntries(hs.map((h) => [h.env, h.host])); n.values = { ...(n.values ?? {}), host: hs[0].host }; keep(); }); } });
  const items = $derived<ChangeItem[]>([...mapPend.map((x) => ({ text: x.text })), ...changeItemsOf(c, runsIn, pubVals, pairs ?? undefined, offs).map((x) => ({ ...x, text: routeNote(x.text) }))]);
  // the version the publish makes, said once in a line of its own (cold test 2 C2)
  const nextV = $derived.by(() => { const p = flow.plans.find((x) => x.c.kind === 'service' && x.c.name === scope && x.plan?.declarations); return p ? versionOf(p.plan!.declarations!) : ''; });
  // and how it relates to what each environment runs (cold test 3, M8): every environment keeps its own version until it
  // is delivered there
  const runsNow = $derived(model ? andList((ladderRows(model)?.rows ?? []).filter((r) => r.vers.length).map((r) => `${r.env} runs ${andList(r.vers)}`)) : '');
  // cold test 16 C2: an environment that runs an older version than the newest published gets both once delivered, said
  // by the same rule the approve dialog and the decision page read (carriedBetween, carriesLine)
  // (the order is the server's, R15-fields: data/versions.ts newestFirst over what is published, what runs and nextV)
  const carriedRows = $derived(model ? ladderRows(model)?.rows ?? [] : []);
  const carriedPub = $derived([model?.version ?? '', ...carriedRows.flatMap((r) => r.vers)]);
  let carriedOrder = $state<string[]>([]);
  $effect(() => { const vs = [...carriedPub, nextV]; let on = true; void newestFirst(vs).then((o) => { if (on) carriedOrder = o; }, () => { if (on) carriedOrder = []; }); return () => { on = false; }; });
  const carried = $derived.by(() => { const rows = carriedRows, pub = carriedPub; return rows.flatMap((r) => { const runs = r.vers[0] ?? '', cs = runs ? carriedBetween(carriedOrder, pub, runs, nextV) : []; return cs.length ? [`${carriesLine(r.env, runs, cs).replace(/^Also ships/, `Delivering ${nextV} to ${r.env} also ships`)}.`] : []; }).join(' '); });
  const bump = $derived(!nextV ? '' : model?.version && model.version !== nextV ? `${scope} ${nextV} follows ${model.version}, the newest published.\n${runsNow ? `${runsNow[0].toUpperCase()}${runsNow.slice(1)}; each keeps its version until ${nextV} is delivered there.${carried ? '\n' + carried.split('. ').join('.\n') : ''}` : `Nothing runs ${scope} yet.`}` : `${scope} gets its first version, ${nextV}.`);
  // R15-fields: every finding Review lists is the server's, never one the builder computes: the plan's notes it marks a
  // warning (a version the service does not accept, the connection Secret a data block gives the workload, a block that
  // keeps no backup, a route that answers nowhere) and its prerequisites (pkg/prereq, the one rule the approve dialog and
  // the service page read through GET /api/fleet/prerequisites), each with the one action it carries here
  // the one plan the builder reads its answers from (r17 C1): Review's once it ran, else the plan it runs as the person edits
  // (probe), so a block's panel says what the change needs right after the edit, before Review
  const plansNow = $derived.by(() => (flow.plans.length ? flow.plans : probe.plans));
  const planned = $derived(plansNow.flatMap((p) => (p.plan ? [p.plan] : [])));
  const prereqs = $derived(planned.flatMap((p) => p.prerequisites ?? []).map(prereqOf));
  // cold test 15 C1: what the published version needs, so Review says what this change resolves beside what stays open
  // (cold test 17 B2: the published version's findings from the one loader the service page reads, prereqsFor, in the
  // environments the plan judged: where the service's targets run)
  let pubPre = $state<Prereq[]>([]);
  $effect(() => { const s = scope; let on = true; void live.tick; untrack(() => { pubPre = []; if (s) void prereqsFor(s, { envs: [], delivered: true }).then((x) => { if (on) pubPre = x; }, () => {}); }); return () => { on = false; }; });
  // the service's own plan answers its prerequisites; until it does (no plan yet, or a refusal), nothing is resolved
  const svcPlanned = $derived(planned.some((p) => p.kind === 'service'));
  // R17-08 (RC64): what this change resolves is the plan's own answer (plan.resolves: the published head's findings, by the
  // same rule over the environments the plan judged, that the planned revision no longer has), never a diff of two reads
  const resolved = $derived(planned.flatMap((p) => p.resolves ?? []).map((f) => ({ ...prereqOf(f), state: 'resolved' as const })));
  // what a selected block needs: the plan's answer once the change is planned, else the published version's
  const blockPre = $derived(svcPlanned ? prereqs : pubPre);
  // another team's shared gateways the change routes through: Who publishes says why that team does not sign (r5 C4)
  const gateways = $derived([...new Set(routeGws)].flatMap((g) => (gwFacts[g]?.owner && !sameTeam(gwFacts[g].owner, model?.team) ? [{ name: g, owner: gwFacts[g].owner }] : [])));
  // the services that call it: the served set (RC10, ServiceModel callers), never one the builder joins itself
  const CALLERS = $derived(model ? fact(model.callers.key, { object: model.callers.object }) : null);
  const callerRows = $derived(callersOf(CALLERS));
  // said before the Publish click (cold test 4, B1): publishing makes a version; delivering it is the next step
  // a service not published yet runs nowhere until someone chooses where (cold test 11 C20); a model not read yet is unknown
  // R13-14 (RC64): delivery is said from the Stage records alone (the environments a Stage delivers the service into, as
  // its page says "No Stage delivers it"), never from where its targets run
  const stageEnvs = $derived(byEnvOrder([...new Set([...(model?.stages ?? []), ...(model?.dlv?.rows ?? []).map((r) => r.env)].filter(Boolean))], envs.map((r) => r.name)));
  const deliverNote = $derived(!model && observedIn.length ? `${scope} already runs in ${andList(observedIn)}: publishing describes it, and nothing there restarts.` : !model && adopting ? `${scope} already runs as ${adopting}: publishing describes it, and nothing restarts.` : deliverOf(scope, model ? stageEnvs : c.nodes.some(isNewN) ? [] : null, runsIn, Object.fromEntries((model?.dlv?.rows ?? []).map((r) => [r.env, r.takes ?? '']))));
  const sentences = $derived(items.map((x) => ({ text: x.text, of: x.node })));
  // R7-02 (RC12): the one figure of this change, which the bar, the heading, the leave guard and Review all say
  // how much the open draft changes is the person's own edit: listed under Your changes, never drawn as a figure
  const nChanges = $derived(sentences.length > 0);
  // R7-18 (RC25): the picker shows one environment, but a change reaches every environment the service runs in: the header
  // says so, never "Showing test" alone while the change goes to test and prod
  const reachWords = $derived(nChanges && runsIn.length > 1 ? `The drawing shows ${env}; your change reaches ${andList(runsIn)}.` : '');
  // leaving with changes that are not published asks first, through the app's one leave guard (cold test 5 M14; a reload
  // or closing the tab asks the same guard, cold test 5 B1); a move inside this builder (its environment, its own address)
  // never asks
  // (U28: a step down to how a block is made keeps the draft and leads back here, so it never asks either)
  const stays = (to: string) => (pathOf(to) === pathOf(here) && (!embedded || new URLSearchParams(to.split('?')[1] ?? '').get('edit') === '1')) || (!!scope && new URLSearchParams(to.split('?')[1] ?? '').get('from') === scope && pathOf(to).startsWith('/build/offer/'));
  // R4-03: a reload or a closed tab loses nothing once the draft is kept in this browser (its stored stamp is this tab's):
  // the browser's Leave site? asks only while an edit is not kept yet
  $effect(() => untrack(() => guardLeave((to) => (nChanges && !c.untouched && !stays(to) && !(to === '' && !!seq && seqOf(c.id) === seq && saved === JSON.stringify($state.snapshot(c))) ? (seq ? `Your changes to ${scope || 'the service'} are not published. If you leave, they stay as a draft in this browser until you publish or undo them.` : `Your changes to ${scope || 'the service'} are not published and not kept in this browser: a link opened them, and a draft is kept from your first change. If you leave, they are discarded.`) : ''))));
  // R13-11: what the registry holds is one served answer per service (pkg/facts registry.held: the registry index's newest
  // published revision), read by the declare check, this Add list and the route panel alike; refsWhole once every name
  // drawn or offered here has its answer, so nothing is refused while it is read
  const refNames = $derived.by(() => [...new Set([...c.nodes.filter((n) => n.kind === 'service' && !isNewN(n)).map((n) => n.name), ...gwCands.map((x) => x.n)])]);
  const refs = $derived(Object.fromEntries(refNames.flatMap((n) => { const f = fact('registry.held', { object: n }); return (f.state === 'known' ? [f] : []).flatMap((k) => (k.rows[0] ? [[n, rowText(k.rows[0])]] : [])); })) as Record<string, string>);
  // R15-fields: the range each call accepts is the server's (data/versions.ts acceptsOf, pkg/semver Widen), read once per
  // set of references; null until it answers for the references the page holds now
  const refTags = $derived(Object.values(refs).map(refTag));
  let accepts = $state<{ key: string; of: Record<string, string> } | null>(null);
  $effect(() => { const key = JSON.stringify(refTags), tags = refTags; void acceptsOf(tags).then((of) => (accepts = { key, of }), () => (accepts = { key, of: {} })); });
  const acc = $derived(accepts?.key === JSON.stringify(refTags) ? accepts.of : null);
  const refsWhole = $derived(refNames.every((n) => fact('registry.held', { object: n }).state === 'known'));
  // the services the draft calls whose registry answer is not read yet (a call to one waits for it, changes)
  const refUnread = $derived(refsWhole ? [] : [...new Set(c.edges.filter((e) => e.kind === 'dep' && !e.pub).map((e) => node(c, e.to)).filter((t) => t?.kind === 'service' && !isNewN(t) && !refs[t.name]).map((t) => t!.name))]);
  // cold test 13 C4: an attachable that goes on nothing yet asks for its target first; its host and issuer follow from it
  const looseBy = $derived(new Map((pairs ? looseOf(c, pairs, offs) : []).map((l) => [l.node.id, l])));
  const unplaced = $derived(new Set([...looseBy.values()].filter((l) => l.attach).map((l) => l.node.id)));
  // Find on a loose block nothing on the drawing takes: the Add list searches what it goes on
  const findFor = (words: string) => { pq = words; palOpen = true; reveal(() => pqEl); };
  // the publish button names what it adds when the change is one offering for the service (a new one is two items: Add
  // it, then the service uses it)
  const what = $derived.by(() => { const cl = c.edges.filter((e) => !e.pub && e.kind === 'claim' && e.from === me?.id); const t = cl.length === 1 ? node(c, cl[0].to) : undefined; return t && items.length === 1 ? `${t.offering} for ${scope}` : ''; });
  const left = $derived(changesOf(c, offs, refs, where, acc ?? {}).now.length);
  // the Code view: the draft's changes as YAML with the CLI and MCP calls, kept current while it is open
  const code = $state(codeOf('', []));
  // R4-06 (RC08): once planned, Code is the plan's own declarations (what Review shows); before, the draft as held here
  $effect(() => { const pl = plannedCode(scope || 'a service', plansNow); if (pl) { Object.assign(code, pl); return; } let cs: BlockChangeBody[] = []; try { const x = changesOf(c, offs, refs, where, acc ?? {}); cs = [...x.now, ...x.later]; } catch { /* a draft that does not plan shows none */ } Object.assign(code, codeOf(scope || 'a service', cs, templateFiles(c))); });
  // after a publish: what it published is drawn live; the services it created get their edges in the next round
  let doneSet = '';
  $effect(() => {
    const s = flow.steps?.changeSet ?? '';
    if (!flow.published.length || !s || s === doneSet) return;
    doneSet = s;
    // the services the publish created: those it planned from a start
    const made = flow.plans.filter((p) => p.c.kind === 'service' && p.c.start).map((p) => p.c.name);
    // the edges of the created services published too, unless what ran right after was refused
    const claimed = c.edges.filter((e) => !e.pub && e.kind === 'claim' && e.from === me?.id).map((e) => node(c, e.to)?.offering ?? '').filter(Boolean);
    // the live check planned the draft before it was published: planned again now it would refuse what is already there
    // cold test 12 m5: what is published is no step Undo takes back, so Undo is disabled with 0 changes after a publish
    untrack(() => { cancelPlan(); probe.reset(); markPublished(c, flow.refused ? c.nodes.filter((n) => made.includes(n.name)).map((n) => n.id) : []); undo.length = 0; if (mapDirty) delete c.avail; published = publishedWords(flow.steps?.steps ?? [], claimed); if (published.ver) c.rev = published.ver; pvSaid = ''; keep(); say(published.text); });
  });
  // what a publish says: each service and the version it published, whether a running preview keeps running, and a
  // link that follows each offering it asked for to Ready
  let published = $state<{ text: string; follow: { offering: string; href: string }[]; ver?: string }>({ text: '', follow: [] });
  // what happens next, from the one model the service page and Delivery read (cold test 4, B1); built from the server's
  // decisions and where the service runs, never from the moment of the publish, so it survives a reload (cold test 14 C2)
  // R18-50: the step a published version waits on, whatever this visit published
  const waits = $derived(scope && model ? nextOf(attention(), scope, '', runsIn.length ? runsIn : undefined) : null);
  // audit r3 W33 (RC25): the bar opens on the intent that opened the builder: an empty draft names no next step of the
  // published version (an approval it has nothing to do with); after a publish the result names it
  const after = $derived(scope && !model && adopting ? null : scope ? nextOf(attention(), scope, flow.published.length ? published.ver ?? '' : '', model || c.nodes.some(isNewN) ? runsIn : undefined) : null);
  function publishedWords(steps: { status?: string; name?: string; ref?: string; kind?: string }[], claimed: string[]) {
    const done = steps.filter(stepPublished);
    // the result above already says the first one published (r4 M5): this line names only the others
    const said = flow.published[0]?.ref;
    const vs = done.filter((x) => x.ref !== said).map((x) => `${x.name}${/:([^@/]+)(@|$)/.exec(x.ref ?? '')?.[1] ? ' ' + /:([^@/]+)(@|$)/.exec(x.ref ?? '')![1] : ''}`);
    // RC17 (R18-28): the discard advice is said once, in the temporary environment's row, never again here
    const kept = pv ? ` The temporary environment ${pv.environment} keeps running until ${clock(pv.expires)}.` : '';
    const ver = /:([^@/]+)(@|$)/.exec(done.find((x) => x.name === scope)?.ref ?? '')?.[1] ?? '';
    return { ver, text: `${vs.length ? `${[...new Set(vs)].join(', ')} published.` : ''}${kept}`.trim(), follow: claimed.map((o) => ({ offering: o, href: requestResultHref(scope, o, done.find((x) => x.name === scope)?.ref ?? '') })) };
  }
  const clock = (t?: string) => (t ? localStamp(t) : 'its end'); // the one way every page writes a time (cold test 5 B3)
  // what the publish left for the next round (a new service's edges, a call to a service that had no revision yet)
  function nextRound() { flow.reset(); void flow.preview(); }

  // ── live refusals: the same plans, read again 400 ms after each change, mark the blocks they refuse ──
  const probe = createBlockFlow(changes, planWith);
  let timer: ReturnType<typeof setTimeout> | undefined, endQ = () => {};
  // stale: an edit queued a new check, so the last check's answers are about a draft that is gone and never show meanwhile
  let stale = $state(false);
  // the queued check counts as a check on its way from the edit to its answer (data/checks.ts), so nothing reads the
  // drawing as settled meanwhile; cancelPlan drops it
  const cancelPlan = () => { clearTimeout(timer); endQ(); };
  const queuePlan = () => { cancelPlan(); const end = (endQ = holdCheck()); stale = true; timer = setTimeout(() => { stale = false; if (nChanges) void probe.preview().finally(end); else { probe.reset(); end(); } }, 400); };
  // the field of the block's panel a refusal names: a start's workload, folder or identity, or one of its values
  const fieldOf = (r: Refusal) => { const p = r.path ?? ''; const st = p.match(/^start\.(workload|scratch\.dir|external\.identity)$/); if (st) return `[data-cb-${({ workload: 'workload', 'scratch.dir': 'dir', 'external.identity': 'identity' } as Record<string, string>)[st[1]]}]`;
    const v = p.match(/^values\.(.+)$/); if (v) return `[name="p.${CSS.escape(v[1])}"]`;
    // a block's values the contract refuses: the key inside them the refusal serves (field, R15-fields: egressCIDRs.0),
    // the field of that key or the first input of its list
    const k = CSS.escape((r.field ?? '').split('.').filter((x) => x && !/^\d+$/.test(x)).join('.'));
    return k ? `:is(input, select, textarea)[name="p.${k}"], [name="p.${k}"] :is(input, select, textarea)` : ''; };
  const refusedOf = (n: CNode): Refusal[] => probe.plans.filter((p) => p.c.name === n.name || (p.c.name === (n.kind === 'offering' ? node(c, ownerOf(c, n.id) ?? '')?.name : ''))).flatMap((p) => [...(p.refused ? [p.refused] : []), ...(p.plan?.refusals ?? [])]).filter((r) => n.kind === 'service' || r.configuration === n.name);
  // R15-forms (RC05): a service's own fields (its start's workload, folder or identity, its interfaces) are judged by the
  // kernel's plan of the drawing's changes, the live check's answer: each refusal shows at the field its path names
  // (sbField), through the one validator, never a check of the builder's own
  const sbField = (n: CNode, p: string) => {
    const st = /^start\.(workload|scratch\.dir|external\.identity)$/.exec(p); if (st) return ({ workload: 'workload', 'scratch.dir': 'dir', 'external.identity': 'identity' } as Record<string, string>)[st[1]];
    const f = /(add_)?interfaces\[(\d+)\]\.(name|port|protocol)$/.exec(p); if (!f) return '';
    // an added interface's index counts the interfaces the edit adds (those its published revision lacks)
    const added = (n.ports ?? []).flatMap((q, j) => ((n.base?.ports ?? []).some((b) => b.name === q.name && b.port === q.port && b.protocol === q.protocol) ? [] : [j]));
    const i = f[1] ? added[Number(f[2])] : Number(f[2]);
    return i === undefined ? '' : `if.${i}.${f[3]}`;
  };

  // the block a refusal of the live check is about, which its Select opens: the configuration it serves (R15-fields: of the
  // service whose plan refused), else that service
  // (one per refusal of probe.errs, read from the refusal's own change, of, the later changes' too)
  const refusedNode = (svcName: string, r: { configuration?: string }) => { const svc = c.nodes.find((n) => n.kind === 'service' && n.name === svcName); return (r.configuration && c.nodes.find((n) => n.kind === 'offering' && n.name === r.configuration && ownerOf(c, n.id) === svc?.id)) || svc; };
  const refusedNodes = $derived(probe.errs.map((r) => (r.of ? refusedNode(r.of, r) : undefined)));
  // R14-01 (RC85): a published service's owner, one field read by its owner line and its Remove alike, stated once
  const pubOwnerOf = (n: CNode) => n.base?.owner || owners[n.name] || '';
  // the service's panel already states its owner (data-cb-owner), so a removal menu inside it never says it again
  setContext('pacto:ph-owner', () => !!selN && selN.id === me?.id);
  const kindOf = (n: CNode) => (n.policy ? 'policy' : n.kind === 'service' ? (n.gateway ? 'gateway service' : n.start?.k === 'external' ? 'external system' : 'service') : n.offering ?? '');
  // the service this builder edits, as a node (absent until it is picked or started)
  const me = $derived(c.nodes.find((n) => n.kind === 'service' && n.name === scope));
  // R6-24: a service started here and not published yet is a new service, never "Change <its name>"
  const fresh = $derived(!!me && !embedded && !me.pub);
  // R18-35 (RC08, one draft): a new service's name as it is typed, before the field is left: the title and its label on
  // the drawing read it live
  const typed = (n: CNode) => (n.id === sel && n.kind === 'service' && isNewN(n) && svcV.name?.trim() ? svcV.name.trim() : n.name);
  // R6-24 (RC25): the heading and the trail's last part, from the door alone (kit/doors.ts doorTitle, doorSaid)
  const intentSaid = $derived(doorSaid(qp, scope, embedded, fresh));
  const h1 = $derived(doorTitle(qp, scope, fresh, me ? typed(me) : scope));
  // V14: the golden path a new service starts from, named in the header while it is a draft
  const gpOf = $derived(me && isNewN(me) && me.start?.k === 'golden-path' ? me.start.gp : '');
  $effect(() => { if (me && !had.drawn) untrack(() => { had.drawn = true; }); });
  const st = $derived(scopeState(scope, !!me, asked, had));
  // a service that disappears (removed here, or deleted) leaves the builder at Build a service, saying so
  // goneSaid: the one sentence a service that left the builder leaves (deleted elsewhere, or a new one removed here)
  const goneSaid = (s: string) => say(`${s} was deleted. Pick a service, or start a new one.`);
  $effect(() => { if (st !== 'gone') return; const s = scope; untrack(() => { sel = ''; goneSaid(s); if (!embedded && svc === s) location.hash = builderHref({ env }); scope = ''; }); });
  // ?focus=<name> (a data box's Add a backup) opens with that block selected
  // (once the block is drawn: a published block arrives with the service's revision, after the address is read)
  // R17-09 (RC21): an interface the service declares is a field of its own block, not a block: ?focus=<interface> opens
  // the service with that interface's protocol (its type) focused, the field the finding is about
  $effect(() => { const f = qp.get('focus'); const node0 = f ? c.nodes.find((x) => x.name === f) : undefined; const ifi = !node0 && f && me ? (me.ports ?? []).findIndex((x) => x.name === f) : -1; const n = node0 ?? (ifi >= 0 ? me : undefined); if (!n || focused.has(f!)) return; untrack(() => { focused.add(f!); sel = n.id; if (ifi >= 0) void focusField(() => document.querySelector<HTMLElement>(`.cb-ports li:nth-child(${ifi + 2}) select[aria-label="Protocol"]`), 100); }); });
  // Fix on an invalid contract opens the block its first error is about with that field selected (cold test 11 B2): the
  // field's input in the block's form, or its public address; with ?set=<value> (a service page's empty need, Use
  // <existing>) the field takes that value, as if typed
  $effect(() => { const k = qp.get('field'), f = qp.get('focus'); if (!k || !f || !sel || once.has(`field:${f}.${k}`)) return; untrack(() => { once.add(`field:${f}.${k}`); void focusField(() => { const side = document.querySelector('.cb-side'); return side?.querySelector<HTMLElement>(`[name="p.${CSS.escape(k)}"]`) ?? (k === 'host' ? side?.querySelector<HTMLElement>('[data-cb-addr] input') : null); }, 100).then((el) => { const v = qp.get('set'); if (v != null && (el instanceof HTMLInputElement || el instanceof HTMLSelectElement)) { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); el.dispatchEvent(new Event('change', { bubbles: true })); } }); }); }); /* a deep link waits up to 10 s for the field: a block's form draws once its offering's entries are read, later on a busy host */
  // The doors that open the builder with something to do (one flow for every way to add to a service):
  //   ?add=<offering>   Offerings > Request, and a service page's Add: that offering added to the service, once
  //   ?find=<words>     Add a database: the Add list searched for it
  //   ?through=<gateway> a gateway's Route a service through this gateway: the gateway placed and the service routed
  //   ?gp=<golden path> a template's Use this template: a new service started from it
  //   ?adopt=<service>  a found service's Describe it in a contract: a new service started from its running workload
  // each is done once and taken off the address, so a reload or Back does not do it again
  const once = new Set<string>();
  const focused = new Set<string>();
  // put is drop's twin: it sets k in the address without a navigation (unified audit U19: the temporary environment
  // a tab started stays in its URL, so a reload or a shared link opens that one)
  const put = (k: string, v: string) => { const h = location.hash, i = h.indexOf('?'), u = new URLSearchParams(i < 0 ? '' : h.slice(i + 1)); u.set(k, v); history.replaceState(history.state, '', (i < 0 ? h : h.slice(0, i)) + '?' + u); addrEdit = { of: srcQ, q: new URLSearchParams(u) }; };
  const drop = (k: string) => { const h = location.hash, i = h.indexOf('?'); if (i < 0) return; const u = new URLSearchParams(h.slice(i + 1)); if (!u.has(k)) return; u.delete(k); history.replaceState(history.state, '', h.slice(0, i) + (u.size ? '?' + u : '')); addrEdit = { of: srcQ, q: new URLSearchParams(u) }; };
  // R10-08 (RC25): a new service started here is named in the address (draft=<name>), so a reload, back or a shared tab
  // reopens that draft under the door's title (a declare door's legacy-billing with its 6 changes), never a blank start
  $effect(() => { const s = scope, d = qp.get('draft') ?? ''; if (embedded) return; untrack(() => { const fresh = !!s && c.scope === s && c.nodes.some((n) => isNewN(n) && n.name === s); if (fresh && d !== s) put('draft', s); else if (!s && d) { if (newDrafts(session.data?.user ?? '').includes(d)) scope = d; else drop('draft'); } }); });
  // B5: the builder a door opens with something to do puts the focus where to act
  // (the builder is the whole page on both doors, so nothing scrolls: cold test 3 C1)
  const reveal = (el?: () => HTMLElement | undefined) => requestAnimationFrame(() => el?.()?.focus());
  $effect(() => { const f = qp.get('find'); if (f && !once.has('find:' + f)) untrack(() => { once.add('find:' + f); pq = f; palOpen = true; }); });
  // the search takes the focus once it is drawn (the platform is read first)
  $effect(() => { if (qp.get('find') && pqEl && !once.has('find-focus')) untrack(() => { once.add('find-focus'); reveal(() => pqEl); }); });
  // ?try=1 (the service page's Try a change in a temporary environment): the same builder, saying how, with the Add
  // (R7-18, RC25: the intent stays in the address, so a reload keeps the title and the trail "Try a change")
  // list's search in focus (Try waits for a change, so it cannot take the focus yet)
  $effect(() => { if (qp.get('try') && pqEl && !once.has('try')) untrack(() => { once.add('try'); tryDoor = true; reveal(() => pqEl); }); });
  $effect(() => {
    // R18-10 (RC52): the intent is the service's the builder edits, whichever branch started it: a published one waits for its
    // live claims (seeded), a new one (a golden path, from scratch, a workload) has none to wait for, so add= lands on it too
    const a = qp.get('add'); if (!a || !me || !read || (me.pub && seeded !== scope) || once.has('add:' + a)) return;
    // R14-01 (RC85): the intent waits in the address while the permission loads (read here, so it runs again once it lands)
    const step = intentStep(drawMay, scope);
    if (step.k === 'wait') return;
    untrack(() => {
      once.add('add:' + a); drop('add');
      // R4-03: a door that adds to a service with an open draft says so: the earlier changes stay in Your changes, never merged silently
      // (a new service's own start is no earlier change: only a published service's open draft is said, R18-10)
      const was = sentences.length && me.pub ? JSON.stringify(sentences) : '';
      const it = palette.find((p) => p.offering === a);
      // R7-12 (RC02): a door's add= is checked per person and object before anything is drawn: who may not change the
      // service, or an offering not offered here, gets the reason and no block on the drawing
      if (step.k === 'refused') { say(step.why); retryIntent('add', a); return; }
      if (it?.muted) { say(`${a} is ${it.muted}, so it cannot be added to ${scope} yet.`); return; }
      // R6-10: each edit is held once: a second add of what the draft already holds adds nothing, and says so
      if (it) { place(it); if (was && JSON.stringify(sentences) === was) say(`Your draft of ${scope} already holds ${a}: nothing was added. It is under Your changes.`); else if (was) say(`Added ${a} to your draft of ${scope}, which already held other changes from before, all under Your changes. Discard it to start from what is published.`); }
      else say(`${a} is not in the catalog you can add from: pick something from the Add list.`);
    });
  });
  // R14-01 (RC85): a refused intent is said with Try again, which puts it back in the address and asks again
  function retryIntent(k: string, v: string) { msgAct = { key: 'retry', label: 'Try again', run: () => { once.delete(`${k}:${v}`); if (k === 'declare') once.delete('declare'); void mayNow(drawWant).then(() => put(k, v)); } }; }
  $effect(() => {
    const g = qp.get('through'); if (!g || !me || !read || once.has('through:' + g)) return;
    // its interfaces read first, so the route names the one a gateway sends traffic to
    untrack(() => { once.add('through:' + g); drop('through'); routeThrough(g); });
  });
  // route the service through a shared gateway: the gateway placed and the route drawn to it, the one path ?through= and
  // the Add list's "Route <service> through <gateway>" take (cold test 3, C8)
  function routeThrough(g: string) {
    // R7-20 (RC70): one click, one outcome: the gateway is placed without a call (a route is no call) and joined once, then
    // the focus lands on the route itself, with its public addresses
    const sid = me!.id, go = () => { placeService(g, false); const gw = node(c, `stage:${g}`); if (gw) { gw.gateway = true; from = sid; join(gw.id); } const e = c.edges.find((x) => x.from === sid && x.to === `stage:${g}`); if (e) selectEdge(e.id); };
    // a new service (or one whose interfaces are drawn already) routes at once; a published one reads its interfaces first
    const n0 = node(c, sid); if (!n0 || n0.ports !== undefined || isNewN(n0)) { go(); return; }
    void portsOf(me!.name).then((ps) => { const n = node(c, sid); if (!n) return; if (ps && n.ports === undefined) n.ports = ps; go(); });
  }
  // ?combine=1 (the combine flow's Open the service builder): once a service is drawn, say how to select what to combine
  $effect(() => { if (qp.get('combine') !== '1' || !me || once.has('combine')) return; untrack(() => { once.add('combine'); say('Shift-click two or more of the blocks this service uses, then choose Combine into one offering in the Add list.'); }); });
  $effect(() => {
    const g = qp.get('gp'); if (!g || me || !cat || once.has('gp:' + g)) return;
    // V02: the start is no draft until the person changes it, so a visit leaves none behind; ?gp= stays in the address
    // until then (V14: a reload starts the same golden path again, and the header names it)
    // R8-06 (RC46): a start never hides an unfinished new service: with one in this browser, the picker offers it back
    // (Continue) beside the golden path's start, and nothing starts until the person picks
    untrack(() => { once.add('gp:' + g); const gp = cat!.golden.find((x) => x.n === g); if (gp && (resumable[0] || draftFrom(`gp:${gp.n}`, session.data?.user ?? '', names))) { gpOffer = gp.n; return; } if (gp) void startFrom(gp).then(() => { c.untouched = true; keep(); }); else { drop('gp'); say(`No golden path is called ${g}.`); } });
  });
  // the service is named after the found one, its workload what Pacto read for it (D3)
  // RC09 (audit r3 W17, B2): every declare door (a found service's name, or a workload's namespace/kind/name with its
  // name) opens one declare flow: the full proposed contract read once (declareSeed) and expanded once into the draft
  // (expandDeclare), so the bottom line, the Owner field, the drawing, Code and Review all read the same owner, calls,
  // data stores and the environments it already runs in
  // R5-29: ?declare=1 naming no workload opens the same declare flow on its first step: a workload start that lists the
  // workloads Pacto found, each opening the flow seeded with its proposed contract
  // R9-13 (RC25): the declare intent stays in the address while the person picks the workload, so the heading and the
  // trail say Describe a running workload in a contract, never New service <a placeholder name>
  // R13-10 (RC46, RC25): a declare door keeps its object in the address (from=service:<name>) once adopt is consumed, so a
  // reload or a reopened link describes that service again (its proposed contract, or the draft kept of it), never a blank
  // workload start under its title
  const declOf = $derived((qp.get('from') ?? '').startsWith('service:') ? (qp.get('from') ?? '').slice(8) : '');
  $effect(() => {
    if (qp.get('declare') !== '1' || qp.get('adopt') || me || scope || !read || !cat || once.has('declare')) return;
    const step = intentStep(drawMay, declOf || 'a running workload'); if (step.k === 'wait') return;
    untrack(() => { once.add('declare'); if (step.k === 'refused') { say(step.why); retryIntent('declare', '1'); return; } if (!declOf) newStart('workload'); else void declareSeed(declOf, declOf).then(reuseOrDeclare); });
  });
  // the adopt door is the declare flow itself: dropping adopt from the address must not let ?declare=1 start an empty
  // workload start while the seed is read (the found workload's door opened a blank new service)
  // A door that lands on the workload start it was picked from (Or pick one Pacto found running, under a start that names
  // no workload yet) replaces that start: the start holds nothing but the choice the pick makes, so the declare flow opens
  // in its place, never a link that leaves the person where they were
  $effect(() => {
    const a = qp.get('adopt'); if (!a || ((me || scope) && !blankWorkloadStart()) || !read || !cat || once.has('adopt:' + a)) return;
    untrack(() => { once.add('adopt:' + a); once.add('declare'); drop('adopt'); drop('name'); if (blankWorkloadStart()) { discardNew(scope); scope = ''; c = blankCanvas(env, session.data?.user ?? ''); } void declareSeed(a, qp.get('name') ?? '').then(reuseOrDeclare); });
  });
  // the draft in scope is one service started from a running workload that names none yet, and nothing else
  const blankWorkloadStart = () => !!me && isNewN(me) && me.start?.k === 'workload' && !me.start.workload && c.nodes.length === 1 && !c.edges.length;

  // ── panels: the palette and the details collapse; the canvas takes the page's height below its header ──
  // V44b: where the Add list stands below the drawing (one column, up to 1100 px) it starts hidden, so its toggle never
  // reads pressed over a list out of sight; showing it brings it into view
  const narrow = () => typeof matchMedia === 'function' && matchMedia('(max-width: 1100px)').matches;
  let palOpen = $state(!narrow()), sideOpen = $state(true);
  const togglePal = () => { palOpen = !palOpen; if (palOpen && narrow()) requestAnimationFrame(() => document.querySelector<HTMLElement>('.cb-pal')?.scrollIntoView?.({ block: 'nearest' })); };
  // the palette's search and its one open category
  let pq = $state(new URLSearchParams(location.hash.split('?')[1] ?? '').get('find') ?? '') /* Build's quick starts open the palette searched (?find=) */, openGs = $state<string[]>([]) /* R18-68: the open groups, each on its own (never an accordion) */, showMuted = $state(false);
  let pqEl = $state<HTMLInputElement>(), sideEl = $state<HTMLElement>(), plEl = $state<HTMLElement>();
  // M5: a block's settings open at their top
  $effect(() => { void sel; if (sideEl) sideEl.scrollTop = 0; });
  // C8: Route a service through a gateway: the picker says so and waits for an explicit pick
  const through = $derived(qp.get('through') ?? '');
  let pickV = $state('');
  // R15-forms (RC05): the service picked and the environment shown name entities Pacto reads, judged by the server's
  // entity rule (POST /api/field-check) against the names it read; a fleet listed past its first page is not judged here
  // (pickService asks for the name itself)
  const pickCheck = new FieldCheck(() => (pickV.trim() && read && !more && names.length ? ruleCheck('entity', 'service', pickV, 'pick', { held: names }) : null));
  const envCheck = new FieldCheck(() => (env && pickEnvs.length ? ruleCheck('entity', 'environment', env, 'env', { held: pickEnvs }) : null));
  let appEl: HTMLElement | undefined = $state();
  let top = $state(240);
  // measured again whenever the page above it changes size (a notice that leaves after the first paint), never only on
  // a window resize, so the builder keeps every pixel below its header
  $effect(() => { if (!appEl) return; const m = () => { top = Math.max(0, appEl!.getBoundingClientRect().top + window.scrollY); }; m(); window.addEventListener('resize', m); const ro = new ResizeObserver(m); ro.observe(document.body); if (appEl.parentElement) ro.observe(appEl.parentElement); return () => { window.removeEventListener('resize', m); ro.disconnect(); }; });

  // ── the room: the shared isometric scene (IsoStage) in its edit mode; models stand on whole cells of the ground ──
  let roomW = $state(1040), roomH = $state(400);
  // where a person moved models, per person and environment (view state only: what publishes never reads it)
  const who = $derived(actor().name || 'me');
  let pos = $state<Record<string, Pt>>({});
  let dragging = $state(''); // the block a pointer is moving, until it is dropped
  $effect.pre(() => { const w = who, e = env; untrack(() => { pos = loadPos(w, e); }); });
  // every model's cell: where it was put, else Tidy up's place for it
  const tidyAt = $derived(scopeLayout(c, me?.id ?? ''));
  // cold test 5 C15: where each block was drawn, kept across edits (view state): until the first edit every block stands
  // at Tidy up's place; from then on a block stays where it was drawn and only a new one is placed. Tidy up starts again.
  // cold test 8 C18: a kept place holds only while the block stays on the same side (platform); a connection removed or
  // undone moves a block to another side, and it goes to its place there, never left floating off every platform
  let kept = new Map<string, Pt>(), keptSide = new Map<string, string>(), tidied = $state(0);
  const sideOf = (t: Pt) => `${Math.sign(t.x)},${Math.sign(t.y)}`;
  const laid = $derived.by(() => {
    void tidied;
    const at = new Map<string, Pt>();
    // the block being dragged makes no other block move out of its way, so a drop onto a block lands on it (cold test 4, B5)
    const put = c.nodes.filter((n) => pos[n.id] && n.id !== dragging).map((n) => pos[n.id]);
    // a block placed never stands on one a person put there or one already drawn (cold test 3 C11)
    for (const n of c.nodes) {
      const t = tidyAt[n.id] ?? { x: 0, y: 0 }, taken = [...put, ...[...at].filter(([id]) => id !== dragging).map(([, q]) => q)];
      const k = edits && keptSide.get(n.id) === sideOf(t) ? kept.get(n.id) : undefined;
      at.set(n.id, pos[n.id] ?? k ?? (taken.some((p) => Math.abs(p.x - t.x) < 3 && Math.abs(p.y - t.y) < 3) ? freeCell(t, taken) : t));
    }
    kept = new Map([...at].filter(([id]) => !pos[id]));
    keptSide = new Map([...kept.keys()].map((id) => [id, sideOf(tidyAt[id] ?? { x: 0, y: 0 })]));
    return at;
  });
  // whether any block stands off Tidy up's place (a person moved it, or an edit kept it where it was)
  const untidy = $derived([...laid].some(([id, p]) => tidyAt[id] && (p.x !== tidyAt[id].x || p.y !== tidyAt[id].y)));
  // a route around every other model, off their name plates and the routes drawn before it where it can (cold test 3 M14)
  const routeOf = (a: Pt, b: Pt, pts: Pt[], routed: number[][][]) => { const o = pts.filter((p) => p !== a && p !== b), r = groundRoute(a, b, o, { plates: o, paths: routed }); routed.push(r); return r; };
  const EDGE_WORDS: Record<CEdge['kind'], string> = { route: 'is reached through', dep: 'calls', claim: 'uses', attach: 'is attached to' };
  const EDGE_CLS: Record<CEdge['kind'], string> = { route: 'delivers', dep: 'calls', claim: 'consumes', attach: 'other' };
  const edgeLabel = (e: CEdge) => { if (e.kind !== 'route') return EDGE_WORDS[e.kind]; const pr = node(c, e.from)?.ports?.find((p) => p.name === e.port)?.protocol ?? 'http'; return e.port && e.port !== pr ? `${pr.toUpperCase()} ${e.port}` : pr.toUpperCase(); };
  const edgeWords = (e: CEdge) => `Connection: ${node(c, e.from)?.name} ${EDGE_WORDS[e.kind]} ${e.to === 'env' ? env : node(c, e.to)?.name}`;
  // a block's drawn state, what the tooltip says for it (cold test 3 M2: a bare Unknown explained nothing) and its mark
  // (cold test 12 m2: what Pacto knows, never "?": ⧗ for published and not running here yet, none for a draft) are the
  // server's (pkg/facts States builderBlock.state, builderBlock.glyph, RC06)
  const ST = (s: string) => toneOf('builderBlock.state', s) as St;
  const STW = (s: string) => wordOf('builderBlock.state', s);
  const GLYPH = (s: string) => (is('builderBlock.glyph', s, 'none') ? '' : wordOf('builderBlock.glyph', s) || undefined);
  const pvSt = (n: CNode): St | null => { const b = boxOf(n); return mode !== 'preview' || !b ? null : boxTone(b); };
  // a model's kind line in plain words: what it is, whether it is new, not published yet or a published one changed here
  // (never "not published" for one that runs, cold test 5 C17), and its backup mark
  // cold test 8 M20: the kind only where it differs from the name, never "redis / redis"
  // in the temporary environment a block says where it stands there (cold test 11 C19), never "not published" beside a ready box
  const pvWord = (n: CNode) => { const b = mode === 'preview' ? boxOf(n) : undefined; return b ? `${resourceWord((b.state ?? 'unknown') as Parameters<typeof resourceWord>[0])} in the temporary environment` : ''; };
  const klOf = (n: CNode) => [kindOf(n) === n.name ? '' : kindOf(n), pvWord(n) || (n.kind === 'service' && isNewN(n) ? 'new' : !n.pub ? 'new in this draft' /* R13-29 (RC67): what the draft adds, read from the draft, never "not published" beside a block the person just placed */ : n.changed ? 'changed' : runOf(n) ? runPlate(runOf(n)!).kl : stOf(n) === 'wait' ? 'not running here yet' : ''), n.kind === 'offering' && !ownerOf(c, n.id) ? 'not used yet' : '', marks[n.id]?.text ?? marks[backedOf(n)?.id ?? '']?.text ?? ''].filter(Boolean).join(' · ');
  const build = (): Scene => {
    const ids = [...laid.keys()], ix = new Map(ids.map((id, i) => [id, i]));
    const nodes: INode[] = ids.map((id) => {
      const n = node(c, id)!, p = laid.get(id)!;
      const url = mode === 'preview' ? boxOf(n)?.url : undefined;
      const rp = refusedOf(n).length ? undefined : runOf(n), pl = rp && runPlate(rp);
      return { key: id, kind: modelOf(n, offs), name: typed(n), x: p.x, y: p.y, state: pvSt(n) ?? (marks[n.id] && !marks[n.id].ok ? 'attention' : pl ? pl.state : ST(stOf(n))), glyph: pvSt(n) || (marks[n.id] && !marks[n.id].ok) ? undefined : pl ? pl.glyph : GLYPH(stOf(n)), stw: pvSt(n) || (marks[n.id] && !marks[n.id].ok) ? undefined : pl ? pl.stw : STW(stOf(n)), kl: klOf(n), sub: teamOf(n) || undefined,
        act: url ? `Open app: ${url}` : from && from !== id ? (lit?.has(id) ? 'Select to connect it here' : 'This does not take that connection') : n.kind === 'service' && n.id !== me?.id ? `Select it to see how it connects to ${scope}` : `Select to change it. Drag its ring onto another block to connect them${madeHref(n) ? '. Press H for how it is made' : ''}`,
        sel: sel === id || from === id || multi.includes(id), halo: !!lit?.has(id), dim: !!lit && !lit.has(id) && from !== id };
    });
    const pts = ids.map((id) => laid.get(id)!);
    const envAt = { x: Math.min(0, ...pts.map((p) => p.x)) - CELL, y: Math.min(0, ...pts.map((p) => p.y)) - CELL };
    if (c.edges.some((e) => e.to === 'env') || lit?.has('env')) { ix.set('env', nodes.length); nodes.push({ key: 'env', kind: 'environment', name: env, x: envAt.x, y: envAt.y, state: 'ok', kl: 'environment', halo: !!lit?.has('env'), dim: !!lit && !lit.has('env') }); pts.push(envAt); }
    const edges: IEdge[] = [], routed: number[][][] = [];
    for (const e of drawnEdges(c)) {
      // drawn the way traffic flows, its arrow into the block that receives it (cold test 5 C3)
      const [src, dst] = flowOf(e), a = laid.get(src), b = dst === 'env' ? envAt : laid.get(dst); if (!a || !b) continue;
      const i = ix.get(src)!, j = ix.get(dst)!;
      const ok = mode === 'preview' ? connOf(e)?.ok : undefined;
      const cls = `${ok === false ? 'breaking' : EDGE_CLS[e.kind]}${e.pub ? '' : ' draft'}${sel === e.id ? ' sel' : ''}`;
      edges.push({ key: e.id, aria: edgeWords(e), cls, ids: `${i} ${j}`, path: routeOf(a, b, pts, routed), label: edgeLabel(e), hover: true });
    }
    // each side stands on its surface, which spans where its boxes stand (canvas.ts scopePlats): while a held box is over
    // another surface, its own keeps the place the box left and the other lights as where a drop moves it
    const on = Object.fromEntries(laid); if (overSide && dragFrom) on[dragging] = dragFrom;
    const lit2 = overSide || (moving?.to ?? '');
    return { nodes, plats: scopePlats(c, me?.id ?? '', on).map((p) => (p.label === lit2 ? { ...p, drop: true } : p)), edges, label: scope ? `${scope} and what it connects to in ${env}` : `Build a service in ${env}`,
      // until a person changes something, every new scene (the service and its neighbours as they are read) is framed whole
      fresh: !edits, keep: true, gen: edits + tidied, focus: laid.has(sel) ? sel : laid.has(placed) ? placed : undefined, note: c.nodes.length ? '' : st === 'unknown' ? `Pacto has no contract for ${scope}: open its page to describe it, or pick another service.` : st === 'reading' ? `Reading ${scope}…` : 'Pick a service in its panel, or start a new one.' };
  };

  // ── selection, connecting and dragging ──
  let sel = $state('');
  // Combine (maintainer, 2026-12-17): the blocks Shift-click (or Shift+Enter) picks, which Combine into one building
  // block hands to the Offer something to teams flow as one block; shift: whether the press that started a click held Shift
  let multi = $state<string[]>([]);
  let shift = false;
  function toggleMulti(id: string) {
    const n = node(c, id);
    if (n?.kind !== 'offering') { say('Combine takes the blocks a service uses: Shift-click two or more of them.'); return; }
    multi = multi.includes(id) ? multi.filter((x) => x !== id) : [...multi, id];
    say(multi.length >= 2 ? `${n.name} selected too: Combine into one offering makes the selected blocks one block teams can request.` : multi.length ? `${n.name} selected: Shift-click one more block to combine them.` : 'The selection to combine is cleared.');
  }
  function combine() {
    const team = me?.owner || reader.owner; // the service's served owner, else the one owner default (/api/me owner)
    keepCombined({ from: scope, name: uniqName(c, `${scope}-blocks`), owner: team, domain: me?.domain || teamDomain(team) || '', ...combineOf(c, multi, offs, where.envs) });
    location.hash = COMBINE.h;
  }
  let tab = $state<'settings' | 'produces' | 'live'>('settings');
  let from = $state(''); // the node a connection starts at (pointer or keyboard)
  let dragOff = $state(''); // the offering of a palette item being dragged
  let msg = $state('');
  // the status wraps in full, never cut (cold test 7 C8)
  const say = (m: string) => { msg = m; need = ''; fixSel = ''; msgAct = null; };
  // the next step a notice offers inside itself (a move taken back, a move asked again), so no notice ends the way
  // R12-25 (RC63): a next step names a way forward only while it still leads somewhere: done() retires it (a connection
  // already selected, a slot the draft already fills), so a hint never stays after the person took it
  let msgAct = $state<{ label: string; key: string; run: () => void; done?: () => boolean } | null>(null);
  const shownAct = $derived(msgAct && !msgAct.done?.() ? msgAct : null);
  // cold test 8 C12: a section opened in the details panel scrolls itself into view, never opening below the fold
  $effect(() => { const el = sideEl; if (!el) return; const f = (e: Event) => { const d = e.target as HTMLDetailsElement; if (d.open && el.contains(d)) requestAnimationFrame(() => d.scrollIntoView({ block: 'nearest' })); }; el.addEventListener('toggle', f, true); return () => el.removeEventListener('toggle', f, true); });
  // what lights while something is dragged or connected: an attachable's compatible targets, else every other block
  const lit = $derived.by((): Set<string> | null => {
    if (dragOff && attachable(dragOff, P)) return new Set(targetsOf(c, dragOff, P));
    if (dragOff) return new Set(c.nodes.filter((n) => n.kind === 'service').map((n) => n.id));
    if (!from) return null;
    const a = node(c, from);
    if (a?.kind === 'offering' && attachable(a.offering, P)) return new Set(attachTargets(c, from, P));
    return new Set(c.nodes.filter((n) => n.id !== from && (a?.kind === 'service')).map((n) => n.id));
  });
  // choices: the blocks an attachable dropped on a service may go on, when that service has several
  // fold: the pick right after adding the block rides on the add's undo step, so one Undo takes both (cold test 11 C17)
  // item: an attachable not placed yet (V30, R18-44): it asks what it goes on first and is placed only on that answer, so
  // no orphan block waits on the drawing while the question is open
  let choices = $state<{ from: string; ids: string[]; fold?: boolean; item?: string } | null>(null);
  // what a placed block needs before it can connect, when nothing on the drawing takes it: the status line finds it
  let need = $state('');
  // the block whose panel holds the way forward for what msg says (a service with no interface to route): Select it
  let fixSel = $state('');
  // a choice's words: a block by its name and what it is, the environment by its own
  const choiceName = (id: string) => { const n = node(c, id); return id === 'env' ? `the ${env} environment` : n ? titled(n.name, kindOf(n), true) : id; };
  // the picker takes the focus on its most likely choice, so Enter attaches there and Tab walks the others (cold test 12 C1)
  let pickEl = $state<HTMLElement>();
  $effect(() => { if (choices && pickEl) untrack(() => requestAnimationFrame(() => pickEl?.querySelector<HTMLElement>('[data-cb-choice]')?.focus())); });
  // cold test 14 C2: an attachable the draft holds unattached always asks for its target, from the draft and never from the
  // moment it was placed, so a reload keeps the question; Not now sets it aside for this visit only
  let notNow = $state(new Set<string>());
  const standing = $derived(can ? standingPick(unplaced, notNow, (id) => rankedTargets(c, node(c, id)?.offering ?? '', P, offs, '', id, me?.id)) : null);
  const asking = $derived(choices ?? standing);
  // Attach to on a placed block opens the same picker as adding it
  const attachPick = (n: CNode) => { const ts = rankedTargets(c, n.offering ?? '', P, offs, '', n.id, me?.id); if (ts.length) choices = { from: n.id, ids: ts }; else { say(`Nothing on the drawing takes ${n.name} yet.`); need = attachesTo(n.offering, P); } };
  // quiet: a block added from the list keeps Your changes on the right (cold test 2 M2); its connection opens on request
  // fold: the connection a place makes itself rides on the place's undo step, so one Undo takes the block and its
  // connection back together (cold test 6); Undo connect still removes the connection alone
  function join(to: string, port = '', quiet = false, fold = false) {
    const a = from; from = ''; choices = null;
    if (!a) return;
    const before = JSON.stringify($state.snapshot(c));
    const r = connect(c, a, to, P, port);
    if ('why' in r) { say(r.why); if (r.fix) { fixSel = r.fix; requestAnimationFrame(() => document.querySelector<HTMLElement>('[data-cb-fixsel]')?.focus()); } if (r.options) choices = { from: a, ids: r.options }; return; }
    const was = node(c, r.from)?.name ?? '';
    if (r.kind === 'attach') { nameAttached(r.from, r.to); presetTarget(r.from); void presetCert(r.from); }
    // cold test 13 C1: a rename the attach makes is said, never silent
    const renamed = r.kind === 'attach' && was && node(c, r.from)?.name !== was ? ` Renamed ${was} to ${node(c, r.from)?.name}, after what it goes on.` : '';
    if (!fold) { undo.push(before); edits++; }
    keep(); flow.reset(); queuePlan();
    // the status line says what the block gives by default; what it lacks (no point-in-time restore without a bucket) is said
    // in its panel, beside the field that sets it, never as a status with no way forward
    const yg = r.kind === 'claim' ? youGet(offs.find((o) => o.n === node(c, r.to)?.offering) ?? { tune: [] }, node(c, r.to)?.values ?? {}).replace(`, ${NO_PIT}`, '').replace(`${NO_PIT}, `, '').replace(NO_PIT, '') : '';
    say(`${node(c, r.from)?.name} ${EDGE_WORDS[r.kind]} ${r.to === 'env' ? env : node(c, r.to)?.name}, once you publish.${renamed}${yg ? ` By default you get ${yg}.` : ''}${r.kind === 'claim' ? quiet ? ' Select it under Connections to see what the app receives.' : ' The settings in its panel show what the app receives.' : ''}`);
    if (!quiet) selectEdge(r.id); else if (r.kind === 'claim') msgAct = { label: 'Select it', key: 'sel', run: () => selectEdge(r.id), done: () => sel === r.id || !c.edges.some((e) => e.id === r.id) }; // the words name a way forward: the connection, one click away
    // said in the one toast for as long as the connection stands; one the builder made itself offers Undo connect
    // R12-25 (RC63): one undo control: a connection the builder made itself is taken back by the bar's Undo, which says
    // Undo connect while it is the last step; the toast only says what happened
    if (quiet) lastConnect = { id: r.id, mark: fold ? -1 : undo.length };
    toast(`Connected: ${node(c, r.from)?.name} ${EDGE_WORDS[r.kind]} ${r.to === 'env' ? env : node(c, r.to)?.name}.${renamed}`, { ms: 6000, about: () => c.edges.some((e) => e.id === r.id) });
    if (r.kind === 'attach' && r.to === 'env') availOnEnv(node(c, r.from)?.offering ?? '');
    // where both sides run, checked now and not only at review (cold test 4, B2)
    const t = [node(c, r.to), node(c, r.from)].find((x) => x?.kind === 'service' && x.name !== scope);
    if (t) { whereAsked.delete(t.name); whereOf(t.name); }
  }
  // Undo connect (cold test 5, C14): removes only the connection the builder made, the block stays; while it is the last
  // step it is that step undone, so the next Undo removes the block
  let lastConnect = $state<{ id: string; mark: number } | null>(null);
  const connUndo = $derived(!!lastConnect && c.edges.some((e) => e.id === lastConnect!.id));
  const undoNow = () => { if (connUndo) { const l = lastConnect!; lastConnect = null; undoConnect(l.id, l.mark); } else back(); };
  function undoConnect(id: string, mark: number) {
    if (!c.edges.some((e) => e.id === id)) return;
    // a connection the place made itself rides on the place's undo step: removing it leaves that step, so the next Undo
    // removes the block
    if (mark === -1) { removeEdge(c, id); edits++; keep(); flow.reset(); queuePlan(); }
    else if (undo.length === mark) back(); else edit(() => removeEdge(c, id));
    say('Disconnected. The block stays: select Undo to remove it too, or drag its ring onto what should use it.');
  }
  // cold test 12 C3: an attachable still under its catalog name takes the one naming rule once it goes on a block
  function nameAttached(from: string, to: string) {
    const a = node(c, from), t = to === 'env' ? undefined : node(c, to), own = node(c, ownerOf(c, from) ?? '');
    if (a?.offering && t && own && !a.pub && (a.name === a.offering || /^-\d+$/.test(a.name.slice(a.offering.length)) && a.name.startsWith(a.offering))) a.name = uniqName(c, attachName(own.name, t.name, a.offering));
  }
  // cold test 3 C4: an attachable that names an issuer gets one picked for what it goes on (internal inside the cluster)
  const issuersOf = (o?: Off) => { const t = o?.tune.find((x) => x.k === 'issuer'); return [...new Set(t?.vals ?? (t?.p?.allowed ?? []).flatMap((a) => a.values))]; };
  // the values the target an attachable goes on recommends (attachDefaults, cold test 5 C5), over the catalog default only
  const recOf = (n: CNode) => { const e = c.edges.find((x) => x.kind === 'attach' && x.from === n.id); const t = e && e.to !== 'env' ? node(c, e.to) : undefined; return attachDefaults(offs.find((x) => x.n === n.offering), offs.find((x) => x.n === t?.offering)); };
  // cold test 15 C5: the host the one host rule suggests is applied on attach, so publish never waits on a second click
  // R15-fields: the issuer and the host the server picks are applied on attach, each only where none is set yet
  async function presetCert(from: string) {
    const a = node(c, from), q = a ? hostAsk(a) : null;
    if (!q) return;
    const ans = await askCert(q), now = node(c, from), h = q.host && q.on ? q.own || ans.host : '';
    if (!now) return;
    const set = { ...(ans.issuer && !now.values?.issuer ? { issuer: ans.issuer } : {}), ...(h && !now.values?.host ? { host: h } : {}) };
    if (Object.keys(set).length) { now.values = { ...(now.values ?? {}), ...set }; keep(); }
  }
  function presetTarget(from: string) {
    const a = node(c, from), o = offs.find((x) => x.n === a?.offering); if (!a || !o) return;
    const set = Object.entries(recOf(a)).filter(([k]) => { const v = a.values?.[k] ?? ''; return !v || v === (o.tune.find((t) => t.k === k)?.def ?? ''); });
    if (set.length) a.values = { ...(a.values ?? {}), ...Object.fromEntries(set) };
  }
  // an attachable on the environment is that offering available there, in the shared platform map draft
  function availOnEnv(offering: string) {
    const r = map?.rungs.find((x) => x.name === env); if (!md || !r || !offering) return;
    const x = $state.snapshot(md) as EdDraft;
    if (edAvail(x, r.id, availIn(md, map, cat ?? null, r), offering, true)) edit(() => { c.avail = x.avail; });
  }
  // moving a model: whole cells, never onto another model; arrows nudge it a cell (Shift: three)
  // the surface it keeps adapts around it (placeIn); a drop on another surface asks to move it there (askMove), and the box
  // waits where it was until the person confirms
  let dragFrom: Pt | null = null, overSide = $state('');
  function moveTo(id: string, x: number, y: number, done: boolean) {
    if (!done && dragging !== id) dragFrom = laid.get(id) ?? null;
    const at = Object.fromEntries(laid), p = { x, y }, to = can && me && id !== me.id ? surfaceAt(c, me.id, at, id, p) : '';
    if (!done) { dragging = id; overSide = to; pos = { ...pos, [id]: p }; return; }
    const was = dragFrom ?? laid.get(id); dragging = ''; overSide = ''; dragFrom = null;
    if (to && was) { pos = { ...pos, [id]: was }; askMove(id, to); }
    else pos = { ...pos, [id]: placeIn(c, me?.id ?? '', at, id, p) };
    savePos(who, env, $state.snapshot(pos));
  }
  // ── moving a box to another surface: by a drop on it or by Move to…, one confirm, one draft change Undo takes back ──
  let moving = $state<{ id: string; to: string; words: string; opts: string[] } | null>(null);
  let moveEl = $state<HTMLElement>();
  $effect(() => { if (moving && moveEl) untrack(() => requestAnimationFrame(() => moveEl?.querySelector<HTMLElement>('button')?.focus())); });
  const edgeSaid = (k: Canvas, e: CEdge) => `${node(k, e.from)?.name} ${EDGE_WORDS[e.kind]} ${e.to === 'env' ? env : node(k, e.to)?.name}`;
  // the surfaces a box may move to: those the connection that puts it there allows
  const movesOf = (id: string) => (me ? SURFACES.filter((l) => l !== surfaceOf(c, me!.id, id) && !moveToSurface($state.snapshot(c) as Canvas, me!.id, id, l, P)) : []);
  function movePick(id: string) {
    const n = node(c, id), opts = movesOf(id);
    if (!opts.length) { say(`${n?.name} can stand on no other surface: what it is decides its side.`); return; }
    moving = { id, to: '', words: '', opts };
  }
  function askMove(id: string, to: string) {
    const n = node(c, id), t = $state.snapshot(c) as Canvas; if (!n || !me) return;
    const r = moveToSurface(t, me.id, id, to, P);
    if (r) { moving = null; say(`${n.name} stays on ${surfaceOf(c, me.id, id)}. ${r.why}`); return; }
    const was = new Set(c.edges.map((e) => e.id)), now = new Set(t.edges.map((e) => e.id));
    const add = t.edges.filter((e) => !was.has(e.id)).map((e) => edgeSaid(t, e)), drop = c.edges.filter((e) => !now.has(e.id)).map((e) => edgeSaid(c, e));
    moving = { id, to, opts: [], words: [add.length ? `${andList(add)}.` : '', drop.length ? `No longer: ${andList(drop)}.` : ''].filter(Boolean).join(' ') };
  }
  function confirmMove() {
    const m = moving; moving = null; if (!m || !me) return;
    const n = node(c, m.id), from = surfaceOf(c, me.id, m.id);
    edit(() => { moveToSurface(c, me!.id, m.id, m.to, P); });
    // it takes its place on the surface it joined; Undo takes it back to its place on the one it left
    const rest = { ...pos }; delete rest[m.id]; pos = rest; savePos(who, env, $state.snapshot(pos));
    say(`Moved ${n?.name} from ${from} to ${m.to}. ${m.words} It stays a draft until you publish.`);
    msgAct = { label: 'Take it back', key: 'back', run: back };
    if (n?.kind === 'service') { whereAsked.delete(n.name); whereOf(n.name); }
  }
  function cancelMove() { const m = moving; moving = null; const n = m && node(c, m.id); if (n && me) { say(`Not moved: ${n.name} stays on ${surfaceOf(c, me.id, n.id)}.`); msgAct = { label: `Move ${n.name}`, key: 'move', run: () => movePick(n.id) }; } }
  const nudge = (id: string, dx: number, dy: number) => { const p = laid.get(id); if (p) moveTo(id, p.x + dx, p.y + dy, true); };
  function tidy() { pos = {}; kept.clear(); tidied++; savePos(who, env, {}); say(`Tidied up: ${scope || 'the service'} in the middle, what calls it behind, what it uses in front.`); }
  // anyone moves models (view state); who may change the room also connects and drops
  const viewEdit: IsoEdit = {
    move: (n, x, y, done) => { if (n.key && n.key !== 'env') moveTo(n.key, x, y, done); },
    key: (e, n) => (n.key && n.key !== 'env' ? key(e, n.key) : false),
    edge: edgeKey,
  };
  const isoEdit = $derived<IsoEdit>(can ? { ...viewEdit, connect: (a, b) => { if (actor().agent || !a.key || !b.key || a.key === 'env') return; from = a.key; sel = a.key; join(b.key); }, drop: (e, at, g) => onDrop(e, at?.key ?? '', g) } : viewEdit);
  // a click on the open ground (not the end of a pan) selects nothing and cancels a connection
  let press: [number, number] = [0, 0];
  function ground(e: MouseEvent) {
    if (Math.hypot(e.clientX - press[0], e.clientY - press[1]) > 4 || !(e.target as Element).closest('svg.iso-svg') || (e.target as Element).closest('.iso-n, .iso-e, [data-hit]')) return;
    sel = ''; from = ''; choices = null;
  }
  // a click on a model: joins the connection being made, else selects it
  const pick = (n: INode) => { const id = n.key ?? ''; if (shift && !from && id && id !== 'env') { toggleMulti(id); return true; } if (from && from !== id) join(id); else if (id !== 'env') sel = id; return true; };

  // ── placing from the palette (drag onto the room or onto a block, or Enter on the item) ──
  let startMenu = $state(false);
  let helpOn = $state(false);
  // named: a block a field names (addDep): the field is where it goes, so nothing asks first
  function place(item: PaletteItem, onto = '', named = false) {
    if (item.muted) { say(`${item.label} is ${item.muted}: accept it in Build first.`); return; }
    if (item.gp) { void startFrom(item.gp); return; }
    const o = offs.find((x) => x.n === item.offering);
    if (!o) return;
    // R8-21: Add a database's search is done once a block is placed from it: the trail stops saying "Add a database"
    if (qp.get('find')) drop('find');
    // a service uses an offering once: the one it has is selected, to change its settings
    const has = me && !attachable(o.n, P) ? c.nodes.find((n) => n.kind === 'offering' && n.offering === o.n && ownerOf(c, n.id) === me.id) : undefined;
    // the settings it points at take the focus, so the reader lands on them however often they ask
    if (has && !onto) { sel = has.id; tab = 'settings'; say(`${scope} already uses ${o.n} as ${has.name}. Its settings are open in its panel.`); setTimeout(() => sideEl?.querySelector<HTMLElement>('input:not([disabled]), select:not([disabled]), textarea:not([disabled])')?.focus(), 50); return; }
    // V30 / R18-44: an attachable with several blocks it may go on asks which one before anything is placed
    if (attachable(o.n, P) && !onto && !named) { const ask = rankedTargets(c, o.n, P, offs, sel, '', me?.id); if (ask.length > 1) { choices = { from: '', ids: ask, fold: true, item: item.key }; say(`Where does ${o.n} go? Pick the block it attaches to.`); return; } }
    let n: CNode | undefined;
    // a storage location is written as the form shows it, so a restored draft holds it too (cold test 6, B1 and C19)
    const loc = o.tune.find((t) => /storageLocation$/i.test(t.k)), vs = defaultsOf(o);
    const dup = attachable(o.n, P) ? '' : dupOf(item);
    edit(() => { n = addNode(c, { kind: 'offering', name: uniqName(c, o.n), offering: o.n, values: loc && !vs[loc.k] ? { ...vs, [loc.k]: storageLocations(o)[0] } : vs }); });
    const selBefore = sel;
    sel = n!.id; placed = n!.id; say(`Placed ${n!.name}.`);
    // cold test 12 C1, the one attach rule: an attachable dropped onto a block (or added from that block's own action) goes
    // on it; added any other way it asks what it goes on, the compatible blocks on the drawing the most likely first
    // (rankedTargets), so a click never puts it somewhere nobody chose. Anything else is used by the service this builder edits.
    const att = attachable(o.n, P), ts = att ? rankedTargets(c, o.n, P, offs, selBefore, n!.id, me?.id) : me ? [me.id] : [];
    // U52: a question with one answer is never asked: an attachable with one block it goes on attaches to it, and says so
    const target = onto || (ts.length === 1 ? ts[0] : '');
    if (target && att) { from = n!.id; join(target, '', true, true); }
    else if (att && ts.length) { say(`Placed ${n!.name}. What does it go on?`); choices = { from: n!.id, ids: ts, fold: true }; }
    else if (target) { from = target; join(n!.id, '', true, true); sel = ''; }
    // path-graph (#681 detectors): a builder notice carries its next step. One target or more: a button for each; none on
    // the drawing: find one to add first
    else if (ts.length) { say(`Placed ${n!.name}, not connected yet. Connect it, or drag it onto ${att ? attachesTo(o.n, P) : 'the service that uses it'}:`); choices = att ? { from: n!.id, ids: ts } : { from: ts[0], ids: [n!.id] }; }
    else { say(`Placed ${n!.name}, not connected yet: nothing on the drawing takes it.`); need = att ? attachesTo(o.n, P) : ''; }
    if (dup) msg = `${msg} ${dup}`;
  }
  // RC70 (R6-36): what the service already uses of the same kind as an Add list entry, said on the entry and once it is added
  const usesNow = $derived(me ? c.nodes.filter((n) => n.kind === 'offering' && !attachable(n.offering, P) && ownerOf(c, n.id) === me.id).map((n) => ({ name: n.name, model: modelOf(n, offs) })) : []);
  const dupOf = (it: PaletteItem) => (it.offering && !attachable(it.offering, P) && !usesNow.some((u) => u.name === it.offering) ? dupKindWarn(scope, it.label, it.model, usesNow) : '');
  // a new service is owned by the person's team at once, in that team's domain; its name field takes the focus, so a person
  // renames it first
  // R13-10 (RC46): every new service starts on a drawing of its own (blankCanvas): a start made while the builder still draws
  // another service's draft (a door opened over it, a From scratch beside a declare) never adds to that draft, never takes its
  // canvas id (whose record a save would then clear) and never counts its changes in this Review
  function freshStart() { if (!c.nodes.length && !c.edges.length) return; c = blankCanvas(env, session.data?.user ?? ''); seq = ''; undo.length = 0; saved = JSON.stringify($state.snapshot(c)); edits++; }
  function addService(start: Start, name: string, gateway = false) {
    if (!me) freshStart();
    let n: CNode | undefined;
    const team = reader.owner; // the one owner default (/api/me owner): a person no single team decides for chooses
    edit(() => { n = addNode(c, { kind: 'service', name, start, gateway, owner: team, domain: start.k === 'scratch' ? teamDomain(team) || undefined : undefined, ports: start.k === 'scratch' || start.k === 'external' ? [{ name: 'api', port: 8080, protocol: 'http' }] : [] }); });
    // the first service started here is the one this builder edits
    if (!me) { scope = n!.name; c.scope = n!.name; keep(); }
    sel = n!.id; tab = 'settings'; startMenu = false; say(`Started ${n!.name}${n!.owner ? `, owned by ${n!.owner}` : ''}${n!.domain ? ` in the domain ${n!.domain}` : ''}. Name it in its panel, then add what it needs from the Add list.`);
    requestAnimationFrame(() => { const el = sideEl?.querySelector<HTMLInputElement>('[name="svc.name"]'); el?.focus(); el?.select(); });
    return n!;
  }
  // a golden path's draft: named after the template and the team, with what the template brings drawn around it (its
  // configurations, written by the golden path's start, never planned again here)
  // RC08 (audit r3 W18): the start reads the golden path once (gpExpansion), its digest-pinned reference and its contract,
  // and the drawing, Code, the agent line, Review and publish all read that one draft
  // the golden path a start is reading: its button says it is busy, the starts wait, so a click answers at once
  let gpBusy = $state('');
  // R12-16 (RC67): the slots the golden path a new service started from leaves open, and what is left of them in the draft
  // now (data/builder/states.ts openSlots): the line and its button read the draft, so a slot the template or the person
  // filled is never asked for again
  let gpSlots = $state<{ id: string; gp: string; open: string[] } | null>(null);
  const slotsLeft = $derived(gpSlots && node(c, gpSlots.id) ? openSlots(gpSlots.open, c, gpSlots.id) : []);
  const slotsSaid = $derived(gpSlots && slotsLeft.length ? `${gpSlots.gp} leaves ${andList(slotsLeft)} open: choose ${slotsLeft.length === 1 ? 'it' : 'each'} for ${node(c, gpSlots.id)?.name} from the Add list.` : '');
  // the golden path a door asked to start while an unfinished new service waits (R8-06): offered back first
  let gpOffer = $state('');
  // force: the person discarded the draft this golden path started and starts again; otherwise that draft is offered back
  // R11-07 (RC46): a golden path that already started a draft offers it back, and a press on its card again moves focus to
  // that offer's Continue, so the card never does nothing
  async function startFrom(g: { n: string; key: string }, force = false) {
    const me0 = session.data?.user ?? '';
    if (!force && draftFrom(`gp:${g.n}`, me0, names)) { gpOffer = g.n; say(`Your new service ${draftFrom(`gp:${g.n}`, me0, names)} from the golden path ${g.n} is still a draft: continue it, or discard it and start again.`); void tick().then(() => document.querySelector<HTMLElement>(`[data-cb-offerback="${CSS.escape(g.n)}"] + p [data-cb-resume]`)?.focus()); return; }
    gpBusy = g.n;
    const x = await gpExpansion(g.n).finally(() => { gpBusy = ''; });
    if ('why' in x) { say(`${g.n} cannot start a service yet: ${x.why}.`); msgAct = { key: 'gp-page', label: `Open ${g.n}`, run: () => { location.hash = `#/golden-paths/${encodeURIComponent(g.n)}`; } }; return; }
    const n = addService({ k: 'golden-path', ref: x.ref, gp: g.n, doc: x.doc }, templateName(c, g.n, reader.owner, [...newDrafts(me0), ...names]), g.n.includes('gateway'));
    // R5-02: the policies the golden path promises are drawn with the service, from the contract the start read
    if (gpPolicies(c, n.id, g.n, x.doc).length) keep();
    // R10-22 (RC67): the slots the golden path leaves open are asked at start, from its own read: the Add list opens
    // searched for the first, and the line names every one
    if (x.open.length) { say(''); gpSlots = { id: n.id, gp: g.n, open: x.open }; msgAct = { key: 'gp-open', label: '', run: () => { const first = slotsLeft[0]; if (!first) return; pq = first; palOpen = true; void tick().then(() => pqEl?.focus()); }, done: () => !slotsLeft.length }; }
    // its interfaces are the golden path's, so a gateway can route it before it is published
    void portsOf(g.n).then((ps) => { const x = node(c, n.id), routable = (ps ?? []).filter((p) => p.port > 0); if (x && routable.length && !x.ports?.length) { x.ports = routable; keep(); } });
    void boxesOf(g.n).then((cfgs) => {
      for (const cfg of cfgs ?? []) {
        const nid = `tmpl:${n.id}:${cfg.name}`;
        if (!node(c, n.id) || c.nodes.some((x) => x.id === nid)) continue;
        c.nodes.push({ id: nid, kind: 'offering', name: cfg.name, offering: cfg.offering, pub: true, tmpl: g.n, values: { ...(cfg.values ?? {}) } });
        c.edges.push({ id: `tmplc:${n.id}:${cfg.name}`, kind: 'claim', from: n.id, to: nid, pub: true });
      }
      keep();
    });
  }
  // the running workloads Pacto found with no contract, by name, read once (R4-30)
  let foundP: Promise<FoundAdopt[]> | null = null;
  // the running workloads Pacto found without a contract, read once the person starts from a running workload (no raw
  // {#await} in markup: the list shows once its read answered)
  let foundWs = $state<FoundAdopt[] | null>();
  $effect(() => { if (selN?.start?.k === 'workload' && !selN.start.workload && !foundWs) void foundWorkloads().then((w) => (foundWs = w)); });
  const foundWorkloads = () => (foundP ??= readEntities({ ...servicesQ('inferred'), limit: 50 }).then((l) => foundAdopts(l.entities ?? []), () => []));
  // the found list offers only what a workload start adopts (workloadOfKey): an external system Pacto found is claimed, never adopted
  // R14-01 (RC85): the start doors are one list (addItem START_DOORS), offered whatever the permission state
  const STARTS = START_DOORS.filter((d) => d[0] !== 'golden-path') as unknown as [Start['k'], string, string][];
  // a start this person may not make says why on itself; a permission still loading never refuses (it waits)
  const startWhy = $derived(((x) => (x.k === 'refused' ? x.why : ''))(intentStep(drawMay, scope || 'a new service')));
  function newStart(k: Start['k']) {
    const start: Start = k === 'workload' ? { k, workload: '' } : k === 'repo' ? { k, dir: '' } : k === 'external' ? { k, identity: '' } : { k: 'scratch' };
    addService(start, uniqName(c, k === 'external' ? 'external' : `${reader.owner ? reader.owner + '-' : ''}new-service`));
  }
  // audit r3 W13 (RC25): Plan the upgrade passes its intent (upgrade=<package>@<version>, cve=<id>): the builder opens on it,
  // naming the package, the version that fixes it and what the owner does, once per address
  $effect(() => { const u = qp.get('upgrade') ?? ''; if (!u || !scope || once.has('upgrade:' + u)) return; untrack(() => { once.add('upgrade:' + u); const [pkg, ver] = u.split('@'); const cve = qp.get('cve'); say(upgradeSaid(scope, pkg, ver, cve)); }); });
  // R7-13: the upgrade's target stands in the bar for as long as the door names it: a package bump is made in the service's
  // code and the next version CI publishes carries it, so the builder never answers it with a bare "Nothing to publish"
  const upTarget = $derived(((u) => (u && scope ? upgradeTarget(scope, u.split('@')[0], u.split('@')[1], qp.get('cve')) : ''))(qp.get('upgrade') ?? ''));
  // R10-07/R10-08 (RC46, RC25): a declare door for a workload this person already started to describe reopens that draft
  // (the one keyed draft, object and source), never a second copy
  function reuseOrDeclare(seed: DeclareSeed) {
    const me0 = session.data?.user ?? '';
    const had = (seed.workload ? draftFrom(`workload:${seed.workload}`, me0, names) : '') || (newDrafts(me0, names).includes(seed.name) ? seed.name : '');
    if (had) { scope = had; say(`Your draft describing ${seed.workload || seed.name} as ${had} is open again. Discard it under Your changes to start over.`); return; }
    startDeclare(seed);
  }
  function startDeclare(seed: DeclareSeed) {
    if (me || !can) return;
    let n: CNode | undefined;
    // R5-29: a workload no deployment places is placed by the clusters Pacto saw it in
    if (!seed.observed.length) seed = { ...seed, observed: placedIn(seed.clusters, map?.rungs ?? []) };
    freshStart();
    edit(() => { n = expandDeclare(c, seed, (d) => offs.some((o) => o.n === d), reader.owner); });
    scope = n!.name; c.scope = n!.name; keep(); sel = n!.id; tab = 'settings'; startMenu = false;
    const calls = c.edges.filter((e) => e.kind === 'dep' && e.from === n!.id).map((e) => node(c, e.to)?.name ?? ''), uses = c.nodes.filter((x) => x.id.startsWith(`use:${n!.name}:`)).map((x) => x.name);
    if (!seed.workload) { say(`Started ${n!.name}. Pacto cannot tell which workload ${seed.name} runs: type it under Workload in its panel as namespace/kind/name.`); const id = n!.id; msgAct = { label: 'Go to Workload', key: 'workload', run: () => { sel = id; tab = 'settings'; void tick().then(() => document.querySelector<HTMLInputElement>('[data-cb-workload]')?.focus()); } }; return; }
    say(`Describing ${seed.workload} as ${n!.name}${n!.owner ? `, owned by ${n!.owner}${seed.owner ? ' as proposed' : ''}` : ''}${seed.observed.length ? `, running in ${andList(seed.observed)}` : ''}${calls.length ? `, calling ${andList(calls)}` : ''}${uses.length ? `, using ${andList(uses)}` : ''}, as Pacto saw it. Check each, then review and publish.`);
  }
  function onDrop(e: DragEvent, onto: string, g: [number, number]) {
    const key = e.dataTransfer?.getData('text/x-pacto-palette') ?? ''; dragOff = '';
    const it = palette.find((p) => p.key === key); if (!it) return;
    const at0 = c.nodes.length;
    // a block dropped on the open ground stands where it was dropped
    const at = () => { const n = c.nodes[at0]; if (n && !onto) moveTo(n.id, g[0], g[1], true); };
    if (it.offering && onto) {
      const tn = node(c, onto);
      // an offering dropped on a service is placed and claimed by the service this builder edits in one move (place
      // connects it; a second join said "They are connected already", cold test 3 C11); an attachable goes on the block
      if (tn?.kind === 'service' && !attachable(it.offering, P)) { place(it); return; }
    }
    place(it, onto); at();
  }
  // what a service can use: every offering (a golden path starts a service, at Build a service, never one added here)
  // R7-08 (RC03): an offering a proposal still waits to publish is on the list, muted with why (the one drafts read)
  let pendList = $state<Awaited<ReturnType<typeof readPending>>>();
  $effect(() => { void live.tick; void readPending().then((l) => (pendList = l)); });
  // the catalog's one waiting list (server drafts and this tab's proposals), the rows Offerings and Build list
  const palette = $derived(paletteOf(offs, [], waitingOfferings(pendList ?? null)));
  // the other services it may call or route through, placed as neighbours
  const otherSvcs = $derived(otherServicesOf(names, offs, gws, scope, c.nodes.filter((x) => x.kind === 'service').map((x) => x.name)));
  const svcs = $derived(otherSvcs.filter((x) => !pq.trim() || x.n.includes(pq.trim().toLowerCase())));
  // a shared gateway is offered as the route through it, in a group of its own, never as a service to call (cold test 3, C8)
  // R12-07 (RC86): a shared gateway is offered only when the registry holds it and its certificate covers the service's
  // addresses (data/builder/catalog.ts sharedOffered); a candidate that does not fit is neither a route nor a call here
  const gwCands = $derived(svcs.filter((x) => x.gw)), plainSvcs = $derived(svcs.filter((x) => !x.gw));
  // the server's answer per candidate (GET /api/fleet/gateway-fit), read again when the service's name or environments move
  let gwFits = $state<Record<string, string | undefined>>({});
  $effect(() => { const svc = scope, envs = [...runsIn], names = gwCands.map((x) => x.n); let on = true; untrack(() => { gwFits = {}; for (const n of names) void gatewayFit(svc, n, envs).then((why) => { if (on) gwFits = { ...gwFits, [n]: why }; }, () => {}); }); return () => { on = false; }; });
  const gwAll = $derived(sharedOffered(gwCands, refs, gwFits).map((x) => (fact('registry.held', { object: x.n }).state === 'known' ? x : { ...x, why: 'not offered yet: Pacto is reading what the registry holds' })));
  // one not offered stays out of reach, listed muted with its reason under Show not offered here, as every muted entry is
  const gwSvcs = $derived(gwAll.filter((x) => !x.why || showMuted));
  const mutedN = $derived(palette.some((p) => p.muted) || gwAll.some((x) => !!x.why));
  const groups = $derived([...new Set(palette.map((p) => p.group))]);
  // R7-02 (RC12): every group of the Add list carries its own figure with its rows, so a heading never counts other rows
  const palGroups = $derived(groups.map((g) => ({ rows: palette.filter((p) => p.group === g && (showMuted || !p.muted || p.key.startsWith('wait:')) && paletteMatch(p, pq)).sort((a, b) => nameRank(a.label, pq) - nameRank(b.label, pq)), scope: g })));
  // R12-07: the one place gateways are listed: the group that lists the gateway offering takes the shared ones too
  const gwGroup = $derived(gwSvcs.length ? palGroups.find((pg) => pg.rows.some((r) => r.model === 'offering-gateway'))?.scope ?? '' : '');
  // R7-14: at scale the services to call are paged, never cut at a fixed number with the rest out of reach; a search starts
  // the list over at its first page
  const SVC_PAGE = 50;
  let svcShown = $state(SVC_PAGE);
  $effect(() => { void pq; svcShown = SVC_PAGE; });
  // M2 (cold test 3): a group opened in the Add list scrolls to the top of the list, so its items fill the space it has
  const shown = (d: HTMLElement) => requestAnimationFrame(() => { const l = d.closest('.cb-plist'); if (l) l.scrollTop += d.getBoundingClientRect().top - l.getBoundingClientRect().top; });

  // ── keyboard: Enter on a block starts a connection, Tab walks the lit targets, Enter joins, Esc cancels, Delete removes ──
  // arrows move along the ground's axes, a cell a press (Shift: three)
  // the claims a block attached to what the service uses changes: each claim of the block it is attached to
  // (an attach is one unordered pair: either end may be stored first)
  // R18-56: a backup changes nothing the app reads (its record's family says so), so its panel never lists its target's
  // connection; it leads with its own schedule and retention instead (backupLine)
  const attachedClaims = (n: CNode) => (n.kind === 'offering' && attachable(n.offering, P) && !isBackup(n.offering) ? c.edges.filter((a) => a.kind === 'attach' && (a.from === n.id || a.to === n.id)).map((a) => (a.from === n.id ? a.to : a.from)) : []).flatMap((t) => c.edges.filter((e) => e.kind === 'claim' && e.to === t));
  // U28: where a block's How is it made? opens, one level down ('' for a service, made of the blocks it uses)
  // R18-44 (RC25): the panel's lead follows the block's attach state: an attachable on nothing yet says what it waits for,
  // never how the service uses it
  const leadOf = (n: CNode) => (attachable(n.offering, P) && !c.edges.some((e) => e.kind === 'attach' && (e.from === n.id || e.to === n.id)) ? `${n.name} goes on nothing yet: pick what it ${attachesTo(n.offering, P) ? `attaches to (${attachesTo(n.offering, P)})` : 'attaches to'} first, then set it here.` : n.kind === 'offering' && attachable(n.offering, P) ? `Here you set ${n.name} on what it is attached to.` : `Here you set how ${scope || 'the service'} uses ${n.name}.`);
  const madeHref = (n?: CNode) => (n?.kind === 'offering' && n.offering ? stepDownHref(n.offering, nav.hash, scope) : '');
  function key(e: KeyboardEvent, nid: string): boolean {
    const step = e.shiftKey ? 3 : 1, arrows: Record<string, [number, number]> = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] };
    if (arrows[e.key]) { nudge(nid, ...arrows[e.key]); return true; }
    if (e.key === 'Enter' && e.shiftKey && !from) { toggleMulti(nid); return true; }
    if (e.key === 'Enter' || e.key === ' ') { if (from && from !== nid) join(nid); else if (!from) { from = nid; sel = nid; say(`Connecting from ${node(c, nid)?.name}: Tab to a lit block and press Enter, Esc cancels.`); } return true; }
    if (e.key === 'Escape' && from) { from = ''; say('Cancelled.'); return true; }
    // U28: H on a block steps down to how it is made, the keyboard path of its panel's How is it made?
    if ((e.key === 'h' || e.key === 'H') && !e.altKey && !e.metaKey && !e.ctrlKey) { const h = madeHref(node(c, nid)); if (h) { location.hash = h; return true; } }
    // Delete on a focused block points at it: the one rule for what is selected removes it (selKey)
    if (e.key === 'Delete' || e.key === 'Backspace') sel = nid;
    return false;
  }
  function edgeKey(eid: string, e?: KeyboardEvent): boolean {
    // a block's line to the shared gateway it names is its value, drawn: selecting it selects the block (cold test 3, C8)
    if (eid.startsWith('via:') && e && e.key !== 'Enter' && e.key !== ' ') return false;
    if (!e || e.key === 'Enter' || e.key === ' ') { selectEdge(eid); return true; }
    if (e.key === 'Delete' || e.key === 'Backspace') sel = eid;
    return false;
  }
  // cold test 5 B5: one keyboard rule for whatever is selected, wherever the focus is (never while a field takes the keys or
  // a dialog or the review is open): Delete or Backspace removes it, Escape clears the selection
  function selKey(e: KeyboardEvent) {
    const t = e.target as Element | null;
    if (e.defaultPrevented || e.metaKey || e.ctrlKey || t?.closest('input, textarea, select, [contenteditable="true"], [role="dialog"], [role="combobox"], [role="listbox"]') || document.querySelector('[aria-modal="true"], dialog[open]')) return;
    if (e.key === 'Escape' && (from || sel || choices || multi.length)) { e.preventDefault(); if (from || choices) { from = ''; choices = null; say('Cancelled.'); } else if (multi.length) { multi = []; say('The selection to combine is cleared.'); } else sel = ''; return; }
    // while a picker asks (Attach to, Connect, Move to), the keys are the picker's: a Delete meant for the search the picker
    // took the focus from never removes the block the picker was opened on (the journeys' fill('') raced its focus)
    if ((e.key === 'Delete' || e.key === 'Backspace') && sel && can && !choices && !from && !moving) { e.preventDefault(); const n = node(c, sel); if (n) removeBlock(n); else dropEdge(sel); }
  }
  // the one way a block is removed (Remove, Delete): with its connections, all brought back by one Undo, and it says so
  // R6-10 (RC46): removing the new service itself throws its whole draft away, through the one removal of a draft (10 s
  // Undo, a waiting proposal named); any other block goes with the same 10 s Undo, which puts the drawing back as it was
  function removeBlock(n: CNode) {
    if (n.pub || n.tmpl) { say(`${n.name} is published, so it stays: select one of its connections and remove it with Remove connection.`); return; }
    if (n.id === me?.id) { const s = scope; removeDraft(canvasKey(c), s, () => { say(''); scope = s; reopen(env, s); const back = c.nodes.find((x) => x.kind === 'service' && x.name === s); if (back) sel = back.id; }); sel = ''; probe.reset(); scope = ''; reopen(env, ''); goneSaid(s); return; }
    const to = [...new Set(c.edges.filter((e) => e.from === n.id || e.to === n.id).map((e) => (e.from === n.id ? e.to : e.from)).map((id) => (id === 'env' ? env : node(c, id)?.name ?? '')).filter(Boolean))];
    const before = JSON.stringify($state.snapshot(c));
    // the last check's answer about the block that is gone is stale at once: it clears, and the next check answers anew
    edit(() => removeNode(c, n.id)); sel = ''; probe.reset();
    say(`Removed ${n.name}${to.length ? ` and its connection${to.length > 1 ? 's' : ''} to ${andList(to)}` : ''}. Undo brings ${to.length ? 'them' : 'it'} back.`);
    toastAct(`Remove ${n.name} from your draft`, `block-remove:${n.id}`, { undo: async () => edit(() => { c = JSON.parse(before); }) });
  }
  function roomKey(e: KeyboardEvent) {
    if ((e.metaKey || e.ctrlKey) && e.key === 'z') { e.preventDefault(); undoNow(); }
  }

  // ── preview: the reviewed services in a temporary environment (vcluster by default), read live ──
  let pv = $state<BlockPreview | null>(null);
  // the action a served note carries here: the request a prerequisite asks its owning team for (the prerequisite the note
  // is, by its code, block and words), the claim whose keys the app must read, the builder's backup
  const actOf = (n: Said & { path?: string }): Action => {
    const b = n.path?.split('.')[1] ?? '', pre = prereqs.find((p) => p.code === n.code && p.block === b && p.text === n.message);
    if (pre) return { act: pre.action, run: () => askTeam(pre) };
    const claim = c.edges.find((e) => e.kind === 'claim' && e.from === me?.id && node(c, e.to)?.name === b);
    if (n.code === 'ConnectionSecretUnread' && claim) return { act: 'Show what the app must read', run: () => { sel = claim.id; flow.reset(); } };
    return n.code === 'NoBackup' && scope && model ? { href: addBackupHref(scope, b, runsIn[0]) } : {};
  };
  // every note the plan marks a warning, prerequisites included (each is a note too), with its action
  const served = $derived(planned.flatMap((p) => p.notes ?? []).filter((n) => n.warning).map((n) => fromServer(n, actOf(n))));
  // and what only happens after publishing is the next step, never a finding (r5 C2): one this change resolves is said
  // as a step after it (cold test 15 C1), never a warning
  const steps = $derived<Step[]>([...resolved.map((p) => ({ code: 'resolved', text: `Resolved by this change: ${p.solved}.` })), ...nextSteps(c, offs, { ver: nextV, envs: runsIn, svc: scope, svcId: me?.id, runsAs: model ? '' : adopting }),
    ...(pv ? [{ code: 'preview-open', text: `The temporary environment ${pv.environment} keeps running until ${pv.expires ? localStamp(pv.expires) : 'its end'}: discard it with Discard in its row once you are done trying the change.` }] : [])]);
  // cold test 15 C11: when this browser started a temporary environment, so its logs leave out lines from before it
  const PV_START = 'pacto:pv-start:';
  const pvSince = $derived.by(() => { try { return pv ? localStorage.getItem(PV_START + pv.environment) ?? '' : ''; } catch { return ''; } });
  let pvErr = $state<Refusal | null>(null);
  // a try the contract refuses at one block's values (its served configuration, R15-fields) opens that block's settings:
  // the notice names the way forward, never a dead end
  const pvFix = $derived(pvErr?.configuration ? c.nodes.find((x) => x.name === pvErr!.configuration) : undefined);
  let pvBusy = $state(false);
  let pvState = $state('');
  // Draft shows what you are building; Preview shows the same boxes live in the preview's temporary environment
  let mode = $state<'draft' | 'preview'>('draft');
  // audit r3 W07 (RC17): the details follow the environment the drawing shows; the temporary environment is its own, with its
  // own Secrets and its own address (the fleet's, which Open app opens), never test's
  const pvShow = $derived(!!pv && mode === 'preview');
  const shownEnv = $derived(pvShow && pv ? pv.environment : env);
  const shownEnvs = $derived(pvShow && pv ? [pv.environment] : runsIn);
  let pst = $state<PreviewState | null>(null);
  // every action on the temporary environment (start, update, extend, discard) asks one permission: of the team that owns the
  // service it runs (the preview's served team, else the builder's), else of what the reader makes (ownWant), so a person
  // on several teams who started a preview of a service with no owner yet may also extend and discard it
  const pvWant = (verb: Verb, what: string): Want => { const t = pst?.team || svcTeam; return t ? { owner: t, verb, what } : ownWant(verb, what); };
  let pvChanges = $state<BlockChangeBody[]>([]);
  // the changes it runs, in the words of Your changes, written once when it starts and kept with it (r4 M19)
  let pvRuns = $state<string[]>([]);
  let now = $state(Date.now());
  $effect(() => { if (!pv) return; const t = setInterval(() => { now = Date.now(); }, 1000), r = setInterval(() => void readPreview(), 3000); return () => { clearInterval(t); clearInterval(r); }; });
  async function preview() {
    pvBusy = true; pvErr = null; pvSaid = ''; msg = '';
    try {
      // the plans of the canvas as it is now: a block still being read, or a plan a newer one replaced, is waited for, so
      // Try never says there is nothing to try right after a block is placed (cold test 6, B4)
      for (let tries = 0; tries < 75; tries++) { cancelPlan(); await probe.preview(); if (!probe.busy && probe.hold?.hold !== 'reading') break; await new Promise((r) => setTimeout(r, 200)); }
      if (probe.refused) throw probe.refused;
      const svc = probe.plans.filter((p) => p.c.kind === 'service' && p.plan?.intentDigest);
      // a service change whose plan is refused says that refusal (its fix), never Nothing to try (path-graph: Services to call);
      // with no service change at all the server refuses the preview itself, in its words (R15-fields: CheckPreviewable)
      const refused = svc.length ? undefined : probe.plans.filter((p) => p.c.kind === 'service').map((p) => p.refused ?? p.plan?.refusals?.[0]).find(Boolean);
      if (refused) throw refused;
      pvChanges = svc.map((p) => ({ ...p.c, intentDigest: p.plan!.intentDigest! }) as BlockChangeBody);
      pv = await send('blockPreview', { changes: pvChanges as never });
      try { localStorage.setItem(PV_START + pv.environment, new Date().toISOString()); } catch { /* private mode: its logs stay unfiltered */ }
      forget(); // a new temporary environment: Delivery's list reads it at once, never a cached answer from before it
      // cold test 12 C16: what it runs is said in the temporary environment's own name, never the service's environments
      pvRuns = changeItemsOf(c, [pv.environment], pubVals).map((x) => routeNote(x.text));
      keepPv();
      put('preview', pv.environment);
      mode = 'preview';
      void readPreview();
    } catch (e) { pvErr = refusalOf(e); } finally { pvBusy = false; }
  }
  // ?preview=<environment> (a to-do, the Delivery list): the preview running there, read back; its plans stay with the tab
  // that started it, so this one offers Open app, Extend and Discard, and Publish from that tab or with Review and publish
  // a preview still starting is read again every few seconds, so its boxes turn ready without a live stream
  $effect(() => { if (!pv || pvState === 'ready') return; const t = setInterval(() => void readPreview(), 3000); return () => clearInterval(t); });
  // the preview this tab started for the service reopens the same way, with its plans, so Publish works again (cold test 1 B10)
  let pvLink = '';
  $effect(() => { const kp = scope ? keptPreview(scope) : null; const name = qp.get('preview') || kp?.environment; if (!name || name === pvLink || pv?.environment === name) return; pvLink = name; const mine = kp?.environment === name ? kp : null; untrack(() => void readPreviewState(name).then((st) => {
    if (!st) return;
    pv = { environment: name, expires: st.expires, changeSet: mine?.changeSet ?? '', steps: st.refs.map((ref) => ({ ref, kind: 'service', name: '', status: 'published' })) } as unknown as BlockPreview;
    // RC17 (V29a): the address wins over remembered state: a link naming an environment (env=test) shows the draft
    // there; only a link naming the temporary environment (preview=) opens on it
    pst = st; pvState = previewStatus(st).state; if (qp.get('preview') === name || !qp.get('env')) mode = 'preview'; pvChanges = mine?.changes ?? []; pvRuns = mine?.runs ?? [];
    const first = st.boxes.find((b) => b.kind === 'service')?.service;
    if (!scope && first) scope = first;
  // R15-fields: the preview state route answers NotFound with its words when nothing runs there; the page shows that refusal
  }, (e: unknown) => { const r = refusalOf(e); if (r.code === 'NoRegistry' || r.code === 'NotFound') dropPreview(name); pvErr = r; })); });
  const keepPv = () => { if (pv && scope) keepPreview({ service: scope, environment: pv.environment, expires: pv.expires ?? '', changeSet: pv.changeSet ?? '', refs: (pv.steps ?? []).map((x) => x.ref ?? '').filter(Boolean), changes: $state.snapshot(pvChanges) as BlockChangeBody[], runs: $state.snapshot(pvRuns) }); };
  async function readPreview() {
    const env0 = pv?.environment;
    if (!env0) return;
    const st = await readPreviewState(env0).catch(() => null);
    if (pv?.environment !== env0) return; // discarded or replaced meanwhile
    pst = st;
    if (st) { pvState = previewStatus(st).state; return; }
    const l = await readEntities({ kinds: ['environment'], text: env0, limit: 5 }).catch(() => null);
    const e = l?.entities?.find((x) => x.label === env0 || x.key.endsWith(env0));
    if (pv?.environment === env0) pvState = e ? e.status || 'provisioning' : 'requested';
  }
  // the one Discard control (W07): a notice that says to discard moves focus to it, so it is never a dead end
  // the Discard is the one action component (kit/Act), which keeps its button to itself: it is found by its data attribute
  // (while it cannot run, its reason's way forward or the reason takes the focus, kit pointAt: never a link that does nothing)
  const discardEl = { focus: () => { if (!pointAt(document.querySelector<HTMLElement>('[data-cb-discard]'))) pvRowEl?.focus(); } };
  let dsBusy = $state(false);
  // R18-30: the blocks the service uses in the temporary environment, each with what the app receives (read once)
  const pvUses = $derived(pv && me ? c.edges.filter((e) => e.kind === 'claim' && e.from === me.id).flatMap((e) => { const n = node(c, e.to); return n?.offering ? [{ id: e.id, n }] : []; }) : []);
  // tls: the TLS variables the served record of each certificate on it names (R15-fields, pkg/prereq TLSOf)
  let pvConns = $state<Record<string, { secret: string; keys: string[]; tls: string[] }>>({});
  const pvAsked = new Set<string>();
  $effect(() => { for (const u of pvUses) if (!pvAsked.has(u.id)) untrack(() => { pvAsked.add(u.id); void readConnection(u.n.offering!, env, { service: scope, configuration: u.n.name }, certsOf(tlsOf(c, u.n.id))).then((x) => { pvConns[u.id] = { secret: x.secret ? secretName(x.secret, u.n.name) : u.n.name, keys: (x.keys ?? []).map((k) => (c.edges.find((e) => e.id === u.id)?.env?.[k.key]) || k.env), tls: (x.tls ?? []).flatMap((t) => t.variables.map((v) => v.name)) }; }, () => undefined); }); });
  // cold test 14 C12: Open status and logs opens them where the person looks: the status scrolls into view inside the room
  let pvStatusEl = $state<HTMLElement>();
  // Open temporary environment: the drawing shows the blocks as they run there, and its row, docked under the bar, takes focus
  let pvRowEl = $state<HTMLElement>();
  async function openStatus() { pvOpen = !pvOpen; if (!pvOpen) return; await tick(); pvStatusEl?.scrollIntoView?.({ block: 'nearest' }); }
  // Discard is held in the one 10 s Undo window (data/previews.ts discardHeld, cold test 11 m9): the temporary environment
  // stays drawn until the discard is written, and Undo keeps it running
  function discard() {
    if (!pv) { say('There is no temporary environment to discard.'); return; }
    if (dsBusy) { say(`Discarding ${pv.environment} already: it is said here once it is gone.`); return; }
    const p = pv, gone = p.environment;
    discardHeld(gone, (p.steps ?? []).map((s) => s.ref ?? '').filter(Boolean), p.changeSet ?? '', {
      confirmed: () => { dsBusy = true; },
      done: () => { dsBusy = false; if (pv?.environment === gone) { pv = null; pst = null; pvState = ''; mode = 'draft'; drop('preview'); } say(`Temporary environment ${gone} discarded: nothing runs there now.`); },
      fail: (e) => { dsBusy = false; pvErr = refusalOf(e); },
      undone: () => { dsBusy = false; },
    }, svcTeam);
  }
  // Extend: two more hours past its end; each preview revision publishes again with the later end, and the refs it answers
  // are the ones a later extend, discard or publish names (never a superseded one, which would bring a discarded one back)
  // while one runs the button is busy (a double click extends once), and the new end is said once it answers
  const EXTEND_MIN = 120;
  let extBusy = $state(false), pvSaid = $state('');
  async function extend() {
    if (!pv) { say('There is no temporary environment to extend.'); return; }
    if (extBusy) { say(`Extending ${pv.environment} already: its new end is said here once it answers.`); return; }
    extBusy = true; pvSaid = '';
    try {
      const r = await send('blockPreviewExtend', (pv.steps ?? []).map((s) => s.ref ?? '').filter(Boolean), extendMinutes(pv.expires, Date.parse(asOfClock()) || Date.now(), EXTEND_MIN), pv.changeSet);
      pv = { ...pv, expires: r.expires ?? pv.expires, steps: (r.steps ?? pv.steps) as BlockPreview['steps'] };
      keepPv();
      now = Date.now(); pvErr = null; void readPreview();
      pvSaid = `Extended: it now ends at ${clock(pv.expires)}, ${leftWords(Math.max(0, Math.round((+new Date(pv.expires ?? 0) - now) / 1000)))}.`;
    } catch (e) { pvErr = refusalOf(e); } finally { extBusy = false; }
  }
  // Update the temporary environment to my draft (r4 M19, cold test 8 C13): once the draft no longer matches what runs, the draft as it is now starts in a temporary
  // environment of its own, then the old one is discarded; one that does not start leaves the old one running
  async function tryAgain() {
    const old = pv;
    if (!old) { say('There is no temporary environment to update: Try in a temporary environment starts one.'); return; }
    await preview();
    if (pvErr || pv === old) return;
    // cold test 8 M13: the result names the environment that replaced the old one
    pvSaid = `Updated: ${pv!.environment} replaces ${old.environment} and runs ${pvRuns.join('; ')}.`;
    await discardPreview(old.environment, (old.steps ?? []).map((s) => s.ref ?? '').filter(Boolean), old.changeSet).catch(() => { /* the old one still ends at its expires */ });
  }
  // Publish from the preview: the plans the preview ran, with the same intent digests, never planned again
  async function publishPreviewed() {
    if (!pv) return;
    try {
      const r = await publishSigned(pvChanges as { intentDigest?: string }[], () => send('blockPublishSet', { changes: pvChanges as never, changeSet: pv!.changeSet }), 'this revision');
      if (!r) return;
      const bad = r.steps?.find(stepFailed);
      if (bad) { pvErr = { code: bad.code ?? '', message: `${bad.kind} ${bad.name}: ${bad.error ?? ''}` }; return; } // R15-fields: a failed step names its code
      markPublished(c, []); undo.length = 0; keep(); flow.reset();
      window.dispatchEvent(new Event('pacto:refresh'));
      const was = pv.environment;
      const words = publishedWords(r.steps ?? [], []).text.replace(/ The temporary environment.*$/, '');
      await discard();
      say(`Published what the temporary environment ran: ${words} ${pv ? `The temporary environment ${was} keeps running.` : `The temporary environment ${was} is removed.`}`);
    } catch (e) { pvErr = refusalOf(e); }
  }
  // M8: whether the preview runs the change as it is planned now (the same blocks with the same edits)
  const bodyOf = (x: object) => JSON.stringify({ ...x, intentDigest: undefined });
  // read off the draft itself, never off a review's plans, which exist only once Review and publish opens (r4 M19)
  // Try runs the service changes of the drawing (preview): a drawing with none, such as a service a golden path starts, says so
  // Update the temporary environment to my draft waits for a service plan that runs: while a service is still refused (a
  // workload not named yet) the notice says why and offers Discard it, never Nothing to try after the click
  const pvWhy = $derived.by(() => { const svc = probe.plans.filter((p) => p.c.kind === 'service'); if (probe.busy || svc.some((p) => p.plan?.intentDigest && !p.refused && !p.plan.refusals?.length)) return ''; const r = svc.map((p) => p.refused ?? p.plan?.refusals?.[0]).find(Boolean); return r ? r.message : 'a temporary environment runs a service the draft can plan'; });
  const tryable = $derived.by(() => { let cs: BlockChangeBody[] | Hold; try { cs = changes(); } catch { return true; } return !Array.isArray(cs) || cs.some((x) => x.kind === 'service' && !(x as { start?: { external?: unknown } }).start?.external); }); // an external system runs nothing to try (preview: Nothing to try)
  const draftNow = $derived.by((): string[] => { let cs: BlockChangeBody[] | Hold; try { cs = changes(); } catch { return []; } return Array.isArray(cs) ? cs.filter((x) => x.kind === 'service').map(bodyOf).sort() : []; });
  const sameAsPv = $derived.by(() => { const now = draftNow, was = pvChanges.map(bodyOf).sort(); return now.length === was.length && now.every((x, i) => x === was[i]); });
  // C7: one ship action: the review offers what the preview runs as the other thing to publish, never a button of its own
  const fromPv = $derived(pv && can && pvChanges.length ? { label: `What the temporary environment ${pv.environment} runs`, note: 'Pacto publishes the plans it ran there exactly as they are, without planning them again.', ready: pvState === 'ready', same: sameAsPv, removes: pv.environment, publish: publishPreviewed } : null);
  const left$ = $derived(pv?.expires ? Math.max(0, Math.round((+new Date(pv.expires) - now) / 1000)) : 0);
  const leftWords = (s: number) => (s >= 3600 ? `${Math.floor(s / 3600)} h ${Math.floor((s % 3600) / 60)} min left` : s >= 60 ? `${Math.floor(s / 60)} min left` : `${s} s left`);
  // cold test 9 B2: the one preview status, from the readiness of each of its resources (previewStatus): the status line,
  // each resource while it starts and the open action (the route, else its status and logs, opened here)
  const pvStatus = $derived(pst ? previewStatus(pst) : null);
  // the version its changes were published as, read from the fleet so a reload keeps it (cold test 10 C8)
  const pvPublished = $derived(published.ver || previewPublished(pst, scope, model?.version));
  let pvOpen = $state(false);
  const appUrl = $derived(pvStatus?.open.kind === 'route' ? pvStatus.open.href : '');
  // C11: a preview has an address only through a route of the service; every preview is read through its status and
  // logs, in the namespace its target reports (the preview's state, never a name made up here)
  const routed = $derived(!!me && (c.edges.some((e) => e.kind === 'route' && e.from === me.id) || c.nodes.some((n) => n.kind === 'offering' && ownerOf(c, n.id) === me.id && offs.find((o) => o.n === n.offering)?.fam === 'route')));
  const pvCli = $derived(pv ? [`pacto fleet entity environment ${pv.environment}`, ...(pvStatus?.logs ?? [])].join(' && ') : '');
  // M6: the bottom bar's hint follows the state it speaks of (no change yet, a change ready to try, starting, ready),
  // shown on the Try door and while a preview runs; a message of an action said since comes first
  let tryDoor = $state(false);
  // cold test 11 C19: the footer, the header badge and the drawing read the one preview phase
  const phase = $derived(pv ? previewPhase(pv.environment, pst ? pvStatus : null, pvPublished) : null);
  // (cold test 17 M4: a published one is said once, in its row's callout, never again on the status line)
  const tryHint = $derived(phase ? (phaseDone(phase) ? '' : phase.hint)
    : !tryDoor || !scope ? '' : nChanges ? `Your change is ready: select ${TRY_WORD} to run it there before you publish.`
    : `Add or change something, then select ${TRY_WORD}: Pacto runs it there so you can ${routed ? 'open' : 'check'} it before you publish.`);
  const boxOf = (n: CNode) => pst?.boxes?.find((b) => (n.kind === 'service' ? b.kind === 'service' && b.service === n.name : b.configuration === n.name && b.service === node(c, ownerOf(c, n.id) ?? '')?.name));
  const connOf = (e: CEdge) => pst?.connections?.find((x) => x.from === node(c, e.from)?.name && x.to === (node(c, e.to)?.name ?? ''));

  // ── live: each published service's Stage in this environment, read again on every live change ──
  let stages = $state<Record<string, string>>({});
  // the services the builder draws, at most 30: their targets are what it reads
  const liveSvcs = $derived([...new Set(c.nodes.filter((n) => n.kind === 'service' && n.pub).map((n) => n.name).concat(scope ? [scope] : []))].filter(Boolean).slice(0, 30).join('\n'));
  $effect(() => { void live.tick; void env; void liveSvcs; untrack(() => void readLive()); });
  // the targets of each service the builder draws, asked for by service: a fleet of more targets than one page still
  // says which of them run here
  async function readLive() {
    const svcs = liveSvcs ? liveSvcs.split('\n') : [];
    // read once per snapshot: a live change brings the next one
    const ls = await Promise.all(svcs.map((s) => cached(`sb:targets:${env}:${s}`, () => readEntities({ kinds: ['target'], service: s, environment: env || undefined, limit: 50 })).catch(() => null)));
    const out: Record<string, string> = {};
    for (const t of ls.flatMap((l) => l?.entities ?? [])) if (t.parentService) out[decodeURIComponent(t.parentService).split('/').pop()!] = t.status || 'running'; // a key may carry its domain
    stages = out;
    if (pv) void readPreview();
  }
  // the service it edits also runs where its page reads a target of it in this environment
  // the version the service it edits published and has not delivered: its published blocks run nowhere yet (cold test 3, C3)
  const undeliveredOf = (svc?: string) => (svc && svc === scope ? model?.undelivered || undefined : undefined);
  // cold test 15 C2: a published data block of the service it edits stands as its page and the service's Data section say,
  // from the one rule (boxRun) read per block, never from whether the service's newest version is delivered
  let stores = $state<Store[] | null>(null);
  $effect(() => { void live.tick; const s = pubScope; if (!s) { stores = null; return; } untrack(() => void storesOf(s).then((r) => { if (s === pubScope) stores = r; }, () => {})); });
  const runOf = (n: CNode): BoxRun | undefined => (n.kind === 'offering' && n.pub && node(c, ownerOf(c, n.id) ?? '')?.name === scope ? stores?.find((x) => x.name === n.name)?.envs?.find((e) => e.env === env)?.run : undefined);
  // R18-57 (RC06, read in the scene): a backup runs where the block it backs up reports its backups: it reads that block's
  // resolved backup mark (or its run), the same the database's label reads, never a separate "not running here yet"
  const backedOf = (n: CNode) => { if (!isBackup(n.offering)) return undefined; const e = c.edges.find((x) => x.kind === 'attach' && (x.from === n.id || x.to === n.id)); return e ? node(c, e.from === n.id ? e.to : e.from) : undefined; };
  const backupLive = (n: CNode) => { const t = backedOf(n); if (!t || !n.pub) return null; const m = marks[t.id]; if (m) return m.ok ? 'running' : ''; const r = runOf(t); return r ? runPlate(r).live : null; };
  const liveOf = (n: CNode) => { const bl = backupLive(n); if (bl !== null) return bl; const r = runOf(n); if (r) return runPlate(r).live; const o = node(c, ownerOf(c, n.id) ?? '')?.name ?? ''; return n.kind === 'service' ? stages[n.name] || (n.name === model?.name && model.targets.some((t) => t.env === env) ? 'running' : '') : n.pub && !undeliveredOf(o) ? (stages[o] ? 'claimed' : '') : ''; };
  // where a published block of the service runs, from the same facts as the service page: a version published and not
  // delivered yet says so, and a service that runs elsewhere names where (cold test 2, B1)
  // (RC06, R11-04) where the service runs, for a box's run words: the server's version states (pkg/facts
  // service.versionStates: a target reports it or a Stage applied it), never a reading of the builder's own lists
  const VS = $derived(scope ? fact('service.versionStates', { object: scope }) : null);
  // (null while they are unknown: a box then says where its service runs is unknown, never that it runs nowhere)
  const servedWhere = $derived(VS?.state === 'known' ? byEnvOrder([...new Set(VS.rows.map(versionOfRow).filter(({ state }) => state === 'running' || state === 'unpublished').flatMap(({ envs }) => envs))], envs.map((r) => r.name)) : null);
  const boxRuns = (n: CNode) => { const o = node(c, ownerOf(c, n.id) ?? '')?.name ?? 'its service'; const r = runOf(n); return r && runArrived(r) ? `${o} runs it in ${env}: ${r.words}` : boxRunWords({ owner: o, where: o === scope ? servedWhere : null, undelivered: o === scope ? model?.undelivered ?? '' : '', live: !!liveOf(n), env }); };
  const stOf = (n: CNode) => { const r = refusedOf(n); return r.length ? 'err' : n.pub ? (liveOf(n) ? 'ok' : 'wait') : 'draft'; };

  const selN = $derived(node(c, sel));
  const sbCheck = new FieldCheck(() => { const n = selN, rs = n?.kind === 'service' && !stale && !probe.busy ? refusedOf(n) : null; return rs ? () => Promise.resolve(rs) : null; }, (p) => (selN ? sbField(selN, p) : ''));
  // rule 7 pristine: a start's field shows its refusal once the person typed in it or left it (Review lists it meanwhile), never as the
  // start is picked (Validation.invalid's shown): picking "From a repository folder" said "Give the folder" before a key
  let startLeft = $state(new Set<string>());
  $effect.pre(() => { void sel; untrack(() => { startLeft = new Set(); }); }); // another block selected starts pristine
  const leftStart = (f: string) => { if (!startLeft.has(f)) startLeft = new Set([...startLeft, f]); };
  const startShown = (f: string) => startLeft.has(f);
  // the one rule of a start's named value (the workload it adopts, the folder it reads, the external system it claims): its
  // presence is the person's to type, so an empty one is said at its field under the pristine rule (startShown), holds Try
  // and Review with the reason (startHeld) and is never planned or listed as a refusal; the server's answer on a value
  // typed (a workload the cluster does not run) shows at the same field first (sbCheck.rules)
  const startOf = (n?: CNode) => ((n && isNewN(n) ? n.start : undefined) ?? {}) as { k?: Start['k']; workload?: string; dir?: string; identity?: string };
  const startRules = (n?: CNode) => [required('workload', startOf(n).workload, 'the workload to adopt, as namespace/kind/name', startOf(n).k === 'workload'), required('dir', startOf(n).dir, 'the folder of the service', startOf(n).k === 'repo'), required('identity', startOf(n).identity, 'the external system to claim', startOf(n).k === 'external')];
  const sbv = $derived(validation([...sbCheck.rules, ...startRules(selN)]));
  const startHeld = $derived(validation(startRules(c.nodes.find((n) => !validation(startRules(n)).ok))).why);
  // the same hold for what the live plan refuses (a block's required value missing: legacy-billing's lgtm without
  // values.database, a certificate attached with no host): Try and Review wait in the plan's own words, never a Review and
  // publish that answers "A required field is empty" after the click (path-graph failing leaf)
  // (kit/validation pristine: a value not given yet, ParameterRequired, holds neither; pressing Try or Review with one left
  // marks it tried and starts nothing, and the panel's hint becomes its alert, r5 C18)
  const planRs = $derived(stale || probe.busy ? [] : probe.errs);
  const planHeld = $derived(holding(planRs));
  let tried = $state<ReadonlySet<string>>(new Set());
  // a refusal at a start's value the person has not given yet is that value's, said at its field: never one of the list's
  const heldAt = (n: CNode | undefined, path?: string) => !!n && startRules(n).some(([f, failing]) => failing && sbField(n, path ?? '') === f);
  // cold test 11 C20: a draft that holds a new service reopens on it, its Name and Owner form open, once the builder is read
  let reopened = false;
  $effect(() => { if (!read || reopened) return; reopened = true; untrack(() => { const nw = c.nodes.find(isNewN); if (nw && !sel) { sel = nw.id; tab = 'settings'; } }); });
  const selEdge = $derived(c.edges.find((e) => e.id === sel));
  const selE = () => { tab = 'settings'; };
  // selectEdge: the one way a connection is selected, from the drawing, the changes list, Connections or the connect that drew
  // it: a block's line to the shared gateway it names (via:) is its value, drawn, so it selects the block (cold test 3, C8);
  // the Connections list set the drawn line's id itself and selected nothing (path-graph 34, ui-route through edge-gateway)
  const selectEdge = (eid: string) => { if (eid.startsWith('via:')) sel = eid.slice(4); else { sel = eid; selE(); } };
  // cold test 13 C1: an item of Your changes selects the block or connection it is about
  // Change it on a refusal of the block already selected: its field takes the focus, else the panel's first control
  const changeAt = (r: Refusal) => { const f = fieldOf(r); ((f ? sideEl?.querySelector<HTMLElement>(f) : null) ?? sideEl?.querySelector<HTMLElement>('input:not([disabled]), select, textarea, button'))?.focus(); };
  const pickItem = (id: string) => { if (drawnEdges(c).some((e) => e.id === id)) selectEdge(id); else sel = id; };
  // Produces shows only once the plan lists objects (cold test 3 M6): a hidden tab falls back to Settings
  $effect(() => { if (tab === 'produces' && selN && !renderOf(selN).length) tab = 'settings'; });
  // R6-10: a connection goes with the same 10 s Undo every removal offers
  function dropEdge(eid: string) { const e = c.edges.find((x) => x.id === eid); if (!e) return; const before = JSON.stringify($state.snapshot(c)); edit(() => removeEdge(c, eid)); sel = ''; const said = `Removed the connection ${node(c, e.from)?.name} ${EDGE_WORDS[e.kind]} ${e.to === 'env' ? env : node(c, e.to)?.name}; both blocks stay.`; say(said); toastAct(`Remove the connection from your draft`, `edge-remove:${eid}`, { undo: async () => edit(() => { c = JSON.parse(before); }) }); }
  const selOff = $derived(selN?.kind === 'offering' ? offs.find((o) => o.n === selN.offering) : undefined);
  // a block's form names the required values it lacks the moment it opens (r5 M15): the server's ParameterRequired at its
  // values (R15-fields), the answer of the check its own form runs (SchemaForm checked, POST /api/block/check), never a
  // reading of the schema's required marks here. Fill in … (data-cb-missing) says them with the way forward, so the form
  // marks none of them again under its field (quiet)
  let answered = $state<{ id: string; rs: readonly Refusal[] } | null>(null);
  const missing = $derived(selN && answered?.id === selN.id ? [...new Set(answered.rs.filter((r) => isPending(r) && r.path?.startsWith('values.')).map((r) => r.path!.slice('values.'.length)))] : []);
  const renderOf = (n: CNode) => probe.plans.filter((p) => p.c.name === (n.kind === 'service' ? n.name : node(c, ownerOf(c, n.id) ?? '')?.name)).flatMap((p) => p.plan?.render ?? []);
  // a block with nothing to produce has no Produces tab: selecting it after one that had shows its Settings, never no tab
  $effect(() => { if (selN && tab === 'produces' && !renderOf(selN).length) tab = 'settings'; });
  const changeOf = (n: CNode) => { try { const cs = changes(); return Array.isArray(cs) ? cs.filter((x) => x.name === (n.kind === 'service' ? n.name : node(c, ownerOf(c, n.id) ?? '')?.name)) : []; } catch { return []; } };
  // R15-forms (RC05): a service's name (a field of its own form) is judged by the server's name rule (POST /api/field-check)
  // as it is typed; the draft keeps its name until the check passes the one typed (apply: the field was left), so an empty
  // or invalid name is said at the field and never renames anything (a block's name: BlockName, the same rule)
  let renaming = $state<{ id: string; v: string; apply: boolean } | null>(null);
  // R15-forms (RC05): the server's name rule judges the new name, given the names the other blocks of this canvas hold
  // (refused as taken, NameTaken): never judged here
  const rc = new FieldCheck(() => { const r = renaming; return r ? ruleCheck('name', 'service', r.v, 'name', { held: c.nodes.filter((x) => x.id !== r.id).map((x) => x.name) }) : null; });
  const nameErr = $derived(renaming ? rc.of('name') || rc.failed : '');
  // a rename waits on the name check; Review waits with it (ChangeFlow blocked: the name check's own result), so it never opens over an edit
  // that lands after it and closes it
  const rename = (n: CNode, v: string) => { renaming = { id: n.id, v, apply: true }; };
  // renamed: n takes the name v the check passed (a service's, here; a block's, its BlockName field)
  const renamed = (n: CNode, v: string) => { if (v === n.name) return; const was = n.name === scope, old = n.name; edit(() => { n.name = v; if (was) c.scope = v; }); if (was) scope = v; say(`Renamed ${old} to ${v}.`); };
  $effect(() => {
    const r = renaming; if (!r?.apply || rc.pending || nameErr) return;
    const n = c.nodes.find((x) => x.id === r.id), v = r.v.trim();
    untrack(() => { renaming = null; if (n) renamed(n, v); });
  });
  $effect(() => { void sel; untrack(() => (renaming = null)); });
  const setPorts = (n: CNode, ps: Port[]) => edit(() => { n.ports = ps; });
  // a service's own fields in the shared SchemaForm (cold test 5 C12): what the form shows, set again when another block is
  // selected or Undo replaces the drawing
  // U04: the owner is picked from the teams Pacto knows, and a pick that takes away the person's own right says so
  let teams = $state<string[] | null>();
  $effect(() => void readTeams().then((x) => (teams = x), () => {}));
  // the name is the node's, followed (nm): a rename the name check applies after anything else reset the form (the
  // session's owner landing while the check ran) shows the new name in the form and the drawing (typed), never the old one
  $effect.pre(() => { const n = selN, b = n?.base, nm = n?.name; if (n?.kind === 'service') untrack(() => { svcV = { ...(isNewN(n) ? { name: nm } : {}), owner: teamOf(n), domain: n.domain ?? b?.domain ?? '' }; }); });
  function setOwn(n: CNode, k: string, raw: string) {
    const v = raw.trim();
    if (k === 'name') return rename(n, v);
    // a new service whose domain is still its team's default follows its new team's; with no team yet (no single team is
    // the person's, so they pick one) the empty domain is that default
    if (k === 'owner') edit(() => { if (n.start?.k === 'scratch' && (n.domain ?? '') === (n.owner ? teamDomain(n.owner) : '')) { n.domain = teamDomain(v) || undefined; svcV.domain = n.domain ?? ''; followDomain = n.domain === undefined ? { id: n.id, team: v } : null; } n.owner = v; });
    if (k === 'domain') { followDomain = null; edit(() => { n.domain = v || undefined; }); }
  }
  // the team's domain still being read when its team was picked: it lands on the new service once read, unless the person
  // typed a domain or picked another team meanwhile (teamDomain is undefined while read, so the pick alone can miss it)
  let followDomain = $state<{ id: string; team: string } | null>(null);
  $effect(() => {
    const f = followDomain; if (!f) return;
    const d = teamDomain(f.team); if (d === undefined) return;
    untrack(() => { followDomain = null; const n = c.nodes.find((x) => x.id === f.id); if (n && sameTeam(n.owner, f.team) && !n.domain && d) edit(() => { n.domain = d; if (selN?.id === n.id) svcV.domain = d; }); });
  });
  // backups: an attachable whose interface family is backup, attached to a block that holds state; a block with none offers
  // Add a backup. Backing up and restoring live on the box's own page only (backlog item 9): the canvas shows the mark
  const isBackup = (o?: string) => offs.find((x) => x.n === o)?.fam === 'backup';
  const backupOf = (n: CNode) => { const e = c.edges.find((x) => x.kind === 'attach' && x.to === n.id && isBackup(node(c, x.from)?.offering)); return e ? node(c, e.from) : undefined; };
  // Back up this database goes on a database the service claims (a configuration): one it only depends on has no
  // configuration a backup could attach to, so it is not offered there
  const backupPair = (n: CNode) => P.find((p) => isBackup(p.attachable) && p.target === n.offering);
  const backupKind = (n: CNode) => backupPair(n)?.attachable ?? '';
  // cold test 11 C4 (moldable attachments): every attachable the catalog lets go on a block, from the kernel's attach
  // pairs, that the palette offers and that is not on it yet; a backup keeps its own Back up action
  // what a click in the Add list adds to (cold test 11 C4): the selected block, where an attachment fits, else the service
  // cold test 12 C1: a click adds a block to the service; a block that goes on another block asks which, the likeliest first
  const addHint = $derived(addHintOf(scope));
  // R14-17 (RC67): what a shared gateway covers on a route is never offered on it (canvas attachablesOn reads gwCovered)
  const attachActs = (n: CNode) => attachablesOn(c, n, P, (a) => !isBackup(a) && palette.some((it) => it.offering === a && !it.muted));
  function attachTo(a: string, n: CNode) { const it = palette.find((p) => p.offering === a); if (it) place(it, n.id); }
  // the discreet backup mark of a published box with a policy: its newest run, linking to the box's page
  let marks = $state<Record<string, { ok: boolean; text: string }>>({});
  $effect(() => { void live.tick; for (const n of c.nodes) if (n.pub && n.kind === 'offering' && backupOf(n)) untrack(() => void readMark(n)); });
  async function readMark(n: CNode) {
    const owner = node(c, ownerOf(c, n.id) ?? '')?.name; if (!owner) return;
    const b = await readBackups(owner, n.name, env).catch(() => null);
    const r = b?.runs?.[0];
    if (r) marks[n.id] = { ok: backupKept(r), text: backupKept(r) ? `backup ${ago(r.at ?? '')} ✓` : 'last backup failed ✕' };
  }
  const ago = (t: string) => { const m = Math.max(0, Math.round((Date.now() - +new Date(t)) / 6e4)); return m < 60 ? `${m} min ago` : m < 2880 ? `${Math.round(m / 60)} h ago` : `${Math.round(m / 1440)} d ago`; };
  // Back up this database: the backup offering placed on it with its schedule and a storage location filled in
  function addBackup(n: CNode) {
    const it = palette.find((p) => p.offering === backupKind(n)); if (!it) return;
    const idx = c.nodes.length; place(it, n.id);
    const b = c.nodes[idx]; if (!b) return;
    say(`${backupLine(b, n.name)}. Change it in its panel.`);
    sel = b.id;
  }
  // the storage locations a backup may use: the installation's allowed list when the fleet read one (cold test 2 M6),
  // else the platform's default first, then the one its catalog shows as an example
  const storageLocations = (o: Off) => {
    const ts = o.tune.filter((t) => /storageLocation$/i.test(t.k)), al = ts.flatMap((t) => (t.p?.allowed ?? []).flatMap((a) => a.values));
    return [...new Set(al.length ? al : ['default', ...ts.flatMap((t) => [t.def, t.p?.example].filter((x): x is string => typeof x === 'string' && !!x))])];
  };
  // the schema the side panel's form draws: a route's gateway picks from the shared gateways, a storage location from
  // the backup's locations
  // C4: the host a certificate on a block names, suggested from that block and the installation's allowed domains
  // R15-fields: the target's own host, else the host the server suggests (certHostAsk, read once per ask into certHosts)
  // host: the offering takes a host; on: it is attached to a block (only then is a host suggested)
  const hostAsk = (n: CNode) => { const o = offs.find((x) => x.n === n.offering), t = o?.tune.find((x) => x.k === 'host'), iss = issuersOf(o); if (!t && !iss.length) return null; const on = c.edges.find((e) => e.kind === 'attach' && e.from === n.id); const tn = on && on.to !== 'env' ? node(c, on.to) : undefined; return { ...certHostAsk(tn, scope, [...new Set((t?.p?.allowedList === 'domains' ? t.p.allowed ?? [] : []).flatMap((a) => a.values))], String(n.values?.issuer ?? ''), iss, tn?.kind === 'offering' && offs.find((x) => x.n === tn.offering)?.fam !== 'route'), host: !!t, on: !!tn }; };
  let certAns = $state<Record<string, CertAnswer>>({});
  const certAsked = new Map<string, Promise<CertAnswer>>();
  const askCert = (a: NonNullable<ReturnType<typeof hostAsk>>) => { let p = certAsked.get(a.key); if (!p) { p = certHost(a.q); certAsked.set(a.key, p); void p.then((x) => { certAns[a.key] = x; }); } return p; };
  $effect(() => { for (const n of c.nodes) { const a = hostAsk(n); if (a) untrack(() => void askCert(a)); } });
  const hostOf = (n: CNode) => { const a = hostAsk(n); return a?.host && a.on ? a.own || certAns[a.key]?.host || '' : ''; };
  // the configurations of an offering this service has (or a new one no service claims yet): what a field naming one picks from
  const depNames = (dep: string) => c.nodes.filter((n) => n.kind === 'offering' && n.offering === dep && (!ownerOf(c, n.id) || ownerOf(c, n.id) === me?.id)).map((n) => n.name);
  // cold test 15 C6: whether a field that names another block offers Add one, the one rule every form of a block reads,
  // published or new (a published database's Backup bucket offered only Not set before)
  const depAddable = (dep: string) => can && !!selN && !selN.values?.gateway && palette.some((p) => p.offering === dep && !p.muted);
  // a field naming a configuration the service lacks: add one, and the field names it (cold test 3, C8)
  function addDep(n: CNode, k: string, dep: string) {
    const item = palette.find((p) => p.offering === dep), at = c.nodes.length;
    if (!item) return;
    place(item, '', true);
    const d = c.nodes[at];
    if (d) { edit(() => { n.values = { ...(n.values ?? {}), [k]: d.name }; }); say(`Placed ${d.name}, attached to ${n.name} as its ${labelOf(k).toLowerCase()}. Its settings are open in its panel.`); }
  }
  const formOf = (o: Off, n?: CNode) => { let sc = inputSchemaOf(o.tune); for (const [k, v] of Object.entries(n ? recOf(n) : {})) { const ks = k.split('.'); let m: JsonSchema | undefined = sc; for (const x of ks.slice(0, -1)) m = m?.properties?.[x]; const f = m?.properties?.[ks.at(-1)!]; if (f) m!.properties![ks.at(-1)!] = { ...f, 'x-pacto-recommended': v }; } const hs = n ? hostOf(n) : ''; if (hs && sc.properties?.host) sc.properties.host = { ...sc.properties.host, examples: [hs] }; if (o.fam === 'route') sc = withGateways(sc, gws) as JsonSchema; sc = coveredSchema(sc, gwCovered(n)); sc = withDependencies(sc, o.tune, depNames) as JsonSchema; const bp = n && backupPair(n); if (bp) sc = noBackupField(sc, bp.input); if (n) sc = withAttached(sc, o.tune, (dep) => node(c, c.edges.find((x) => x.kind === 'attach' && x.to === n.id && node(c, x.from)?.offering === dep)?.from ?? '')?.name ?? '') as JsonSchema; const loc = o.tune.find((t) => /storageLocation$/i.test(t.k)); if (loc) { const ks = loc.k.split('.'); let m = sc; for (const k of ks.slice(0, -1)) m = m.properties![k]; m.properties![ks.at(-1)!] = { ...m.properties![ks.at(-1)!], enum: storageLocations(o), default: storageLocations(o)[0] }; } return sc; };
  // the form checks its values as they are typed (POST /api/block/check), so the review never says OK over an error
  // M17 (cold test 3): an offering whose catalog entry has no parameters says so instead of an empty Values box
  const NO_SETTINGS = 'This block has no settings: the platform creates it as its catalog entry describes.';
  const checkOf = (o: Off) => { const ref = configsOf(o)[0]?.ref; return ref ? (v: Record<string, unknown>) => checkValues(ref, v) : null; };
</script>

<svelte:window onkeydown={selKey} />

<!-- cold test 13 M5: what each attach action adds on the block, from its offering's catalog summary (one rule for every attachable) -->
{#snippet attachWhy(n: CNode)}{@const why = attachActs(n).map((a) => [a, palette.find((p) => p.offering === a)?.sum ?? ''] as const).filter(([, w]) => w)}{#if why.length}<ul class="more cb-attachwhy">{#each why as [a, w] (a)}<li data-cb-attachwhy={a}>{a} on {n.name}: {w}</li>{/each}</ul>{/if}{/snippet}
<!-- What the app receives over one claim: the one list (ConnectionEnv) a connection's panel and an attached block's panel draw -->
{#snippet appGets(e: CEdge)}{@const t = node(c, e.to)}{@const f = node(c, e.from)}{#if t}<ConnectionEnv {c} edge={e} offering={t.offering ?? ''} dnsHosts={blockPre.flatMap((p) => (p.code === 'HostNeedsDnsRecord' && p.host ? [p.host] : []))} env={shownEnv} envs={shownEnvs} domain={f?.name === scope ? model?.domain ?? '' : ''} disabled={!can} onchange={(m) => edit(() => { const x = c.edges.find((y) => y.id === e.id); if (!x) return; x.env = m; const tt = x.pub ? node(c, x.to) : undefined; if (tt) tt.changed = true; })} />{/if}{/snippet}
{#snippet depAdd(k: string, f: JsonSchema, slot: FormSlot | undefined)}{@const dep = needOf(slot)}{#if dep && !f.enum?.length && depAddable(dep)}<p class="more" data-cb-nodep={dep}>{scope} has no {dep} yet. <button type="button" class="linkb" data-cb-adddep={dep} onclick={() => addDep(selN!, k, dep)}>Add one</button></p>{/if}{/snippet}
<!-- Build > A service, level 1 (the three doors): its page of its own names its level; the service page's Edit has its own trail -->
<Crumb parts={embedded ? [...(qp.get('from') && !qp.get('from')!.startsWith('service:') ? [[builderOrigin(qp.get('from'), '', qp.get('back') ?? '')[0], builderOrigin(qp.get('from'), '', qp.get('back') ?? '')[1]] as [string, string]] : []), [scope, svcHref(scope)], [intentSaid]] : qp.get('from') ? [[origin[0], origin[1]], [intentSaid]] : [[intentSaid]]} level={1} />
<div class="cb-root" bind:this={appEl} style="--cb-top: {top}px">
<header class="cb-head">
  <h1 class="cb-h1" title={h1}>{h1}</h1><LearnMore r={LEVELS.service} /><span class="cb-helpw"><button type="button" class="cb-help" aria-label="What is this?" aria-describedby="cb-help-t" aria-expanded={helpOn} data-cb-help onclick={() => (helpOn = !helpOn)} onblur={() => afterPress(() => (helpOn = false))}>?</button><span class="card cb-tip" class:on={helpOn} role="tooltip" id="cb-help-t">{scope ? `${scope} in the middle, what calls it behind, what it uses in front, what it calls to its right.` : 'Pick a service to change, or start a new one.'} Add what it needs from the list on the left and connect blocks by dragging one onto another. Nothing changes until you publish: Review and publish lists every change first, and Try in a temporary environment runs it where you can open it first. The wheel scrolls the page; press Ctrl or ⌘ with it, or use + and −, to zoom the drawing.</span></span>
  {#if envs.length && (me || scope)}<label class="cb-envp"><span class="more" title="Showing what runs in">Showing what runs in</span><select data-cb-envsel aria-label="Showing what runs in" aria-invalid={envCheck.invalid('env')} value={pv && mode === 'preview' ? `pv:${pv.environment}` : env} onchange={(e) => { const v = e.currentTarget.value; if (v.startsWith('pv:')) { mode = 'preview'; return; } mode = 'draft'; if (v !== env) location.hash = hereQ({ env: v }); }}>{#each pickEnvs as r (r)}<option value={r}>{r}</option>{/each}{#if pv}<!-- cold test 13 C19: the temporary environment is one entry of the picker, so the header never says test while the canvas shows it --><option value="pv:{pv.environment}" data-cb-envsel-pv>{pv.environment} (temporary)</option>{/if}</select></label>{#if envCheck.of('env')}<span class="ferr" role="alert" data-cb-env-err>{envCheck.of('env')}</span>{/if}<!-- cold test 17 M6: one sentence at a time, so the header never runs past its row -->{@const ew = pv && mode === 'preview' ? `The drawing shows the temporary environment ${pv.environment}.` : reachWords || envWhy}<span class="more" data-cb-envwhy title={ew}>{ew}</span>{/if}
  <span class="cb-hsp"></span>
  <!-- one exit, whichever door opened it (cold test 5 M14): the service's page, or Build for a service not published yet -->
  {#if scope}<a class="btn sm" href={embedded || names.includes(scope) ? svcHref(scope) : origin[1]} data-cb-done="1" title="Leave editing; what you changed stays as a draft in this browser">Done</a>{/if}
  <CodeBtn {code} />
</header>
<!-- R9-13 (RC25): a service another team owns opens with what its edits become, from the one decision the flow reads: a
     proposal to that team, which they review; nothing changes until they publish it -->
{#if scope && can && flow.proposeTo && !flow.published.length}<p class="callout info" role="note" data-cb-proposes={flow.proposeTo}>{scope} belongs to team {flow.proposeTo}: what you change here goes to them as a proposal they review. Nothing changes until they publish it.</p>{/if}
{#if viewOnlyFor(drawMay)}<p class="callout" role="note" data-cb-viewonly>{VIEW_ONLY_WHY}</p>{/if}

{#if !mapRead}<Waiting say="Reading the platform…" />
{:else if !map}<Empty title="Pacto could not read the environments" why="A service is built for an environment of the platform map, which is unknown, not empty." act={{ label: 'Try again', onclick: () => location.reload() }} />
{:else if !envs.length}<Empty title="No environment yet" why="A service runs in an environment, and the platform map has none." act={{ label: 'Add the first one on Path to production', href: '#/build/path?focus=new:env' }} />
{:else}
<!-- minor 7 (cold test 11): until the catalog and the service are read the controls take no click and look it, with a
     spinner, so no click lands on a control that cannot act yet -->
{#if !read}<Waiting say="Reading {scope || 'the catalog'}: the controls work once it is read." data-cb-reading="" />{/if}
<!-- cold test 16 C15: with nothing picked, the start choices take the main area, never a column beside an empty drawing -->
<div class="cb-app" class:np={!palOpen || !(me || scope)} class:ns={!sideOpen} class:cb-picking={!me && !scope && !through && sideOpen} class:cb-wait={!read} aria-busy={read ? undefined : 'true'}>
  <!-- the palette holds its column while the service is read, so the drawing never moves when it lands -->
  {#snippet sharedGw(x: { n: string; why: string })}<li><button type="button" class="cb-pi" data-cb-palsvc={x.n} data-cb-gw="1" data-cb-adds={x.why ? undefined : 'route'} data-cb-gwwhy={x.why || undefined} disabled={!can} aria-disabled={x.why ? 'true' : undefined} aria-describedby={can ? undefined : 'cb-cant'} onclick={() => !x.why && routeThrough(x.n)}><IsoMini kind="service" w={28} /><span class="cb-pl">{x.n}<small class="cb-ps" data-cb-gwline>{#each tokensOf(sharedGwLine(x.n, gwFacts[x.n] ?? { owner: owners[x.n] ?? '' }, scope)) as t, i (i)}{t}<wbr />{/each}</small></span>{#if x.why}<span class="more">{x.why}</span>{/if}</button></li>{/snippet}
  {#if palOpen && (me || scope)}<section class="cb-pal card" aria-label="What you can add">
    <h2 class="h4 cb-palh">Add to {scope || 'the service'}</h2>
    <!-- W04: the reason the palette takes no click stands beside it, never in a hover title -->
    {#if !can}<p class="more" id="cb-cant" data-cb-cant>{drawMay.why}</p>{/if}
    {#if multi.length >= 2}<div class="cb-combine" role="group" aria-label="Combine" data-cb-combine-box><p class="more">Combine makes the blocks you selected one block teams can request: what you set stays as its defaults, what you left open is what they fill.</p>
      <button type="button" class="btn primary sm" data-cb-combine="1" onclick={combine}>Combine into one offering</button> <button type="button" class="linkb more" data-cb-combine-clear="1" onclick={() => { multi = []; say('The selection to combine is cleared.'); }}>Clear</button></div>
    {:else if me}<p class="more" data-cb-combine-hint>Shift-click blocks to combine them.</p>{/if}
    <input type="search" class="cb-pq" placeholder={ADD_SEARCH.hint} aria-label={ADD_SEARCH.name} value={pq} bind:this={pqEl} data-cb-pq oninput={(e) => { pq = e.currentTarget.value; requestAnimationFrame(() => { if (plEl) plEl.scrollTop = 0; }); }} />
    {#if pairs === null}<p class="more" data-cb-nopairs="1">What attaches to what is unknown: the kernel still plans and refuses each attachment.</p>{/if}
    {#if me}    <div class="cb-plist" bind:this={plEl}>{#each palGroups as pg (pg.scope)}{@const g = pg.scope}{@const items = pg.rows}{#if pg.rows.length}<details class="cb-grp" style:order={pq.trim() ? Math.min(...items.map((x) => nameRank(x.label, pq))) : null} open={!!pq || openGs.includes(g)} ontoggle={(e) => { if (pq) return; const o = e.currentTarget.open, k = g; if (o !== openGs.includes(k)) openGs = o ? [...openGs, k] : openGs.filter((x) => x !== k); if (o) shown(e.currentTarget); }}><summary class="h4">{g}</summary><ul class="cb-items">{#if g === gwGroup}{#each gwSvcs as x (x.n)}{@render sharedGw(x)}{/each}{/if}{#each items as it (it.key)}{@const o = offs.find((x) => x.n === it.offering)}<li class="cb-pc"><button type="button" class="cb-pi" draggable={can && !it.muted} data-cb-pal={it.key} aria-disabled={it.muted || !can ? 'true' : undefined} data-cb-adds={addKindOf(it, (x) => attachable(x, P))} title={it.muted ? `${it.label} is ${it.muted}` : `${attachTip(it.offering, P) || addSays(addKindOf(it, (x) => attachable(x, P)), scope, it.label)}${dupOf(it) ? ' ' + dupOf(it) : ''}`}
      ondragstart={(e) => { e.dataTransfer?.setData('text/x-pacto-palette', it.key); dragOff = it.offering ?? (it.gp ? 'svc' : ''); }} ondragend={() => (dragOff = '')} onclick={() => can && place(it)}><IsoMini kind={it.model} w={32} /><span class="cb-pl"><b class="cb-pn">{it.label}</b>{#if !it.muted && o}<!-- R18-32: every entry says when to pick it --><span class="more cb-tag" data-cb-fact data-cb-attachtag={attachable(it.offering, P) ? '' : undefined} title={attachTip(it.offering, P) || undefined}>{factOf(o, P)}</span>{/if}{#if it.sum}<small class="cb-ps" data-cb-sum>{it.sum}</small>{/if}{#if !it.muted && dupOf(it)}<small class="cb-ps cb-dup" data-cb-dup={it.label}>{dupOf(it)}</small>{/if}</span>{#if it.muted}<span class="more">{it.muted}</span>{/if}</button></li>{/each}</ul></details>{/if}{/each}{#if gwSvcs.length && !gwGroup}<details class="cb-grp" style:order={pq.trim() ? -2 : null} data-cb-gwgrp open={!!pq || openGs.includes('Gateways')} ontoggle={(e) => { if (pq) return; const o = e.currentTarget.open, k = 'Gateways'; if (o !== openGs.includes(k)) openGs = o ? [...openGs, k] : openGs.filter((x) => x !== k); if (o) shown(e.currentTarget); }}><summary class="h4">Shared gateways</summary><ul class="cb-items">{#each gwSvcs as x (x.n)}{@render sharedGw(x)}{/each}</ul></details>{/if}{#if plainSvcs.length}<details class="cb-grp" style:order={svcGroupOrder(plainSvcs.map((x) => x.n), pq)} open={!!pq || openGs.includes('Services')} ontoggle={(e) => { if (pq) return; const o = e.currentTarget.open, k = 'Services'; if (o !== openGs.includes(k)) openGs = o ? [...openGs, k] : openGs.filter((x) => x !== k); if (o) shown(e.currentTarget); }}><summary class="h4">Services to call</summary><p class="more cb-svcmore" data-cb-svcmore>{#if pq.trim()}The services that match “{pq.trim()}” are listed{#if more}; type more of a name to find another{/if}.{:else if more}Some of the services Pacto knows: type a name to find the rest.{:else}The services Pacto knows: {scope ? `${scope}, ` : ''}the shared gateways and the services already drawn are not listed again.{/if}</p>{#if !gwFiled}<Waiting say="Reading which services are shared gateways…" data-cb-svcwait="" />{:else}<ul class="cb-items">{#each plainSvcs.slice(0, svcShown) as x (x.n)}<li><button type="button" class="cb-pi" data-cb-palsvc={x.n} data-cb-adds="call" disabled={!can} aria-describedby={can ? undefined : 'cb-cant'} onclick={() => placeService(x.n)}><IsoMini kind="service" w={28} /><span class="cb-pl">{x.n}<small class="cb-ps" data-cb-svchint>a service {scope} would call{owners[x.n] ? `, owned by ${owners[x.n]}` : ''}</small></span></button></li>{/each}</ul>{#if plainSvcs.length > svcShown}<button type="button" class="btn sm" data-cb-svcpage onclick={() => (svcShown += SVC_PAGE)}>Show more</button>{/if}{/if}</details>{/if}{#if pq.trim() && !svcs.length && !palette.some((p) => (showMuted || !p.muted) && paletteMatch(p, pq))}<NoMatch q={pq.trim()} where="block or service" act={{ label: 'Clear the search', onclick: () => { pq = ''; pqEl?.focus(); } }} data-cb-nomatch="" />{/if}</div>
{/if}    {#if mutedN}<label class="chk more cb-muted"><input type="checkbox" bind:checked={showMuted} data-cb-showmuted /> Show not offered here</label>{/if}
    <p class="more cb-hint" title={scope ? addHint : undefined}>{scope ? 'A click adds it, or drag it onto a block.' : 'Pick or start a service first.'}{#if can && me}{' '}Not in the list? <Act action={{ owner: PLATFORM, verb: 'request', what: 'a new offering' }} href="#/build/new?goal=offer" data-cb-newoff="1">Offer something new</Act>.{/if}</p>
  </section>{/if}

  <section class="cb-room card" aria-label={scope ? `${scope} and what it connects to` : 'Build a service'} data-live>
    {#snippet roomTools()}<span class="cb-tools">
      {#if me}<button type="button" class="btn sm cb-tg" aria-pressed={palOpen} data-cb-paltoggle="1" title="Show or hide the list of what you can add" onclick={togglePal}>{#if palOpen}<span aria-hidden="true">✓ </span>{/if}Add list</button>{/if}
      {#if from && node(c, from)?.kind === 'offering' && lit?.has('env')}<button type="button" class="btn sm" data-cb-envdrop="1" onclick={() => join('env')}>Attach to {env}</button>{/if}
      {#if multi.length >= 2 && !palOpen}<button type="button" class="btn primary sm" data-cb-combine="1" onclick={combine}>Combine into one offering</button>{/if}
      <span class="cb-hsp"></span>
      <button type="button" class="btn sm" data-cb-tidy="1" disabled={!untidy} title="Put every block back in its place" onclick={tidy}>Tidy up</button>
      <button type="button" class="btn sm cb-tg" aria-pressed={sideOpen} data-cb-sidetoggle="1" title="Show or hide the details of what you select" onclick={() => (sideOpen = !sideOpen)}>{#if sideOpen}<span aria-hidden="true">✓ </span>{/if}Details panel</button>
</span>{/snippet}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="cb-stage" bind:clientWidth={roomW} bind:clientHeight={roomH} data-cb-stage onkeydown={roomKey} onpointerdowncapture={(e) => (shift = e.shiftKey)} onpointerdown={(e) => (press = [e.clientX, e.clientY])} onclick={ground}>
      <IsoStage {build} label={scope ? `${scope} in ${env}` : `Build a service in ${env}`} cls="cb-iso" onPick={pick} edit={isoEdit} tools={roomTools} />
    </div>
    <!-- the status line under the bar says the change is being checked; the bar itself never moves while it plans (r5 C18) -->
    <div class="bk-bar cb-bar" role="region" aria-label="Canvas changes" data-cb-bar={nChanges ? 1 : 0}>
      {#snippet bar()}{#if upTarget && !nChanges}<p class="callout info" role="note" data-cb-upgrade>{upTarget}</p>{/if}<p class="bk-n"><b class="visually-hidden">{nChanges ? 'Unsaved changes' : 'Unchanged'}</b>{#if probe.busy}<span class="visually-hidden" data-cb-planning> planning…</span>{/if}
        <Act action="local" class="btn sm" data-cb-undo="1" why={undoable ? '' : nChanges ? 'There is nothing to undo yet.' : 'Add or change something first.'} whyId={!nChanges && !actor().agent ? 'cf-why' : ''} whyShared={!nChanges && !actor().agent} title={connUndo ? 'Undo the connection you just made' : undefined} onclick={undoNow}>Undo</Act>
        {#if pv}<!-- RC17 (V29a, R18-24/28): the temporary environment's row below owns its one entry (Open app with an
        address, else Open status and logs) and the Draft / Temporary environment switch: no second Open here that does
        nothing visible --><span class="visually-hidden" data-cb-preview-status={phase?.state ?? 'requested'}>Temporary environment {pv.environment} below</span>{:else}<Act action={pvWant('create', 'a temporary environment')} class="btn sm" data-cb-preview="1" busy={pvBusy} whyId="cf-why" whyShared={!actor().agent} why={offWhy([!nChanges, 'Add or change something first.'], [!!startHeld, startHeld], [!!planHeld, planHeld], [!tryable, 'Nothing to try yet: a temporary environment runs service changes, and a service started from a golden path runs once you publish it.'])} title={routed ? 'Pacto runs the change in a temporary environment you can open and try, before you publish it' : 'Pacto runs the change in a temporary environment you can check through its status and logs, before you publish it'} onclick={() => (tried = pressTry(planRs, tried, preview))}>{pvBusy ? 'Starting it…' : TRY_WORD}</Act>{/if}</p>{/snippet}
      {#if !actor().agent}<ChangeFlow {flow} kind="canvas" name={scope || env} home={scope ? svcHref(scope) : hereQ({ env })} {sentences} {what} {bases} version={[bump, scope ? deliverNote : ''].filter(Boolean).join('\n')} ver={nextV} from={fromPv} checks={served} then={steps} notes={routeNotes} after={nChanges || flow.published.length ? after : null} {gateways} drawer edit={bar} blocked={rc.result.why || startHeld || planHeld} pending={planRs} pendingLi={pendLi} bind:tried />
      {:else}{@render bar()}{/if}
      <div class="cb-status" data-cb-status>
        <!-- Move to… and a drop on another surface: one confirm, its draft change in words; Esc or Cancel changes nothing -->
        {#if moving}{@const mn = node(c, moving.id)}<!-- svelte-ignore a11y_no_noninteractive_element_interactions --><div class="cb-picker" role="group" aria-labelledby="cb-move-h" data-cb-move={moving.to || 'pick'} bind:this={moveEl} onkeydown={(e) => { if (e.key === 'Escape') { e.stopPropagation(); cancelMove(); } }}>{#if moving.to}<b id="cb-move-h">Move {mn?.name} to {moving.to}?</b><span data-cb-movewords>{moving.words} It changes where it stands in {scope}, as a draft until you publish.</span><button type="button" class="btn sm primary" data-cb-moveok onclick={confirmMove}>Move</button>{:else}<b id="cb-move-h">Move {mn?.name} to</b>{#each moving.opts as l (l)}<button type="button" class="btn sm" data-cb-moveopt={l} onclick={() => askMove(moving!.id, l)}>{l}</button>{/each}{/if}<button type="button" class="btn sm" data-cb-movecancel onclick={cancelMove}>Cancel</button></div>{/if}
        <!-- cold test 12 C1: the one Attach to picker, by pointer or keyboard; Esc or Not now leaves the block unattached -->
        {#if asking}{@const a = node(c, asking?.from ?? '')}<div class="cb-picker" role="group" aria-labelledby="cb-pick-h" data-cb-picker data-cb-picker-standing={choices ? undefined : '1'} bind:this={pickEl}><b id="cb-pick-h">{choices?.item ? `Attach ${palette.find((p) => p.key === choices?.item)?.label ?? ''} to` : a && attachable(a.offering, P) ? `Attach ${a.name} to` : `Connect ${a?.name ?? ''} to`}</b>{#each (asking?.ids ?? []).filter((t) => t === 'env' || node(c, t)) as t, i (t)}<button type="button" class="btn sm" class:primary={i === 0} data-cb-choice={node(c, t)?.name ?? t} onclick={() => { const it = choices?.item ? palette.find((p) => p.key === choices?.item) : undefined; if (it) { choices = null; place(it, t); return; } const f = !!choices?.fold; from = asking?.from ?? ''; join(t, '', false, f); }}>{choiceName(t)}</button>{/each}<button type="button" class="btn sm" data-cb-pickcancel onclick={() => { if (!choices && asking) notNow = new Set([...notNow, asking.from]); choices = null; say(a ? `${a.name} stays unattached for now: its Attach to… waits under Your changes and on its panel.` : 'You added nothing: the service stays as it was.'); }}>Not now</button></div>{/if}
        {#if flow.published.length && flow.refused}<p class="cb-st-err" data-cb-next="1">{flow.refused.message}. {plural(left, 'change')} left: <button type="button" class="linkb" onclick={nextRound}>publish them</button></p>
        {:else if pvErr}<!-- a temporary environment that is gone (NotFound: ended, discarded or a link to one) is said as a status: nothing the person did failed --><p class="cb-st-err" role={pvErr.code === 'NotFound' ? 'status' : 'alert'} data-cb-pverr data-code={pvErr.code}>{pvErr.message}{#if pvFix}{@const n = pvFix}{' '}<button type="button" class="linkb" data-cb-pvfix onclick={() => { sel = n.id; tab = 'settings'; pvErr = null; }}>Change {n.name}</button>{/if}</p>
        {:else if tryDoor && !pv && scope && nChanges && !routed}<p class="more" data-cb-noaddr>The temporary environment will have no address: {scope} has no route in this change. You can still check it through its status and logs.</p>{/if}
        <!-- path graph (run 52754829273): the status line is drawn whatever stands above it (a temporary environment that is
             gone, a refused round), so an action's answer said through say() is always seen: Move to… on a block that
             can stand nowhere else said so into a line a gone preview's notice had replaced -->
        <p class="more" role="status" aria-live="polite" data-cb-msg>{#if probe.busy}<span>Checking the change… </span>{/if}{msg || slotsSaid || tryHint}{#if need}{' '}<button type="button" class="btn sm" data-cb-need={need} onclick={() => { pq = need; palOpen = true; reveal(() => pqEl); }}>Find {need} to add</button>{/if}{#if shownAct}{' '}<button type="button" class="btn sm" data-cb-msgact={shownAct.key} onclick={shownAct.run}>{shownAct.key === 'gp-open' ? `Choose ${slotsLeft[0]}` : shownAct.label}</button>{/if}{#if fixSel && node(c, fixSel)}{' '}<button type="button" class="btn sm" data-cb-fixsel={node(c, fixSel)?.name} onclick={() => { sel = fixSel; say(''); }}>Select {node(c, fixSel)?.name}</button>{/if}</p>
      </div>
    </div>
    {#if published.follow.length && flow.published.length}<p class="more cb-follow" data-cb-follow>{#each published.follow as f, i (f.offering)}{#if i}<span aria-hidden="true">{' · '}</span>{/if}<a href={f.href} data-cb-follow-off={f.offering}>Follow {f.offering} until it is ready</a>{/each}</p>{/if}
    <!-- the preview has its own row: its status, the time left and every control always fit -->
    {#if pv}<div class="cb-pvrow" role="region" aria-label="Preview" data-cb-pv={pvState} tabindex="-1" bind:this={pvRowEl}>
      <div class="cb-pvhead"><p class="cb-pvst"><b>Temporary environment {pv.environment}</b>: {pvStatus?.line ?? (pvState || 'requested')}{left$ ? ` · ${leftWords(left$)}` : ''}{pv.expires ? ` (ends ${clock(pv.expires)})` : ''}{pst?.owner ? ` · started by ${pst.owner}` : ''}.</p><span class="cb-pvacts"><!-- R14-22 (RC39): the switch stands with the temporary environment it shows, so the drawing's bar keeps one row --><span class="cb-mode" role="group" aria-label="What the room shows"><button type="button" class="btn sm" aria-pressed={mode === 'draft'} data-cb-mode="draft" onclick={() => (mode = 'draft')}>Draft</button><button type="button" class="btn sm" aria-pressed={mode === 'preview'} data-cb-mode="preview" onclick={() => (mode = 'preview')}>Temporary environment</button></span>{#if appUrl}<a class="btn sm" href={appUrl} target="_blank" rel="noopener" data-cb-openapp="1">Open app</a>{:else}<button type="button" class="btn sm" data-cb-openstatus="1" aria-expanded={pvOpen || !previewReady(pvStatus)} aria-controls="cb-pvstatus" onclick={openStatus}>{pvOpen ? 'Close status and logs' : 'Open status and logs'}</button>{/if}<Act action={pvWant('edit', 'the temporary environment')} class="btn sm" data-cb-extend="1" title="Keep the preview two more hours" busy={extBusy} why={pst ? '' : 'Pacto is reading the temporary environment.'} whyId="cb-pv-why" whyShared onclick={extend}>{extBusy ? 'Extending…' : 'Extend 2 h'}</Act><Act action={pvWant('remove', 'the temporary environment')} class="btn sm" data-cb-discard="1" title="Retire the preview's environment" busy={dsBusy} why={pst ? '' : 'Pacto is reading the temporary environment.'} whyId="cb-pv-why" onclick={discard}>{dsBusy ? 'Discarding…' : 'Discard'}</Act></span></div>{#if pvSaid}<p class="cb-pvsaid" role="status" data-cb-pvsaid>{pvSaid}</p>{/if}{#if !appUrl && previewReady(pvStatus)}<p class="more" data-cb-noapp>{scope} has no address yet, so there is nothing to open in a browser: try it from its logs under Open status and logs. Add an HTTP route to give it an address.</p>{/if}{#if pvChanges.length && !sameAsPv && !pvBusy}<p class="callout warn" data-cb-pvstale>{#if draftNow.length && tryable && !pvWhy}Your draft changed after it started, so it no longer runs what you see. <Act action={pvWant('create', 'a temporary environment')} class="btn sm" data-cb-pvupdate="1" onclick={tryAgain}>Update the temporary environment to my draft</Act>{:else if draftNow.length}Your draft changed after it started, and nothing in it runs in a temporary environment now{pvWhy ? `: ${pvWhy}` : ""}. Discard it with <button type="button" class="linkb" data-cb-pvgo-discard="1" onclick={() => discardEl?.focus()}>Discard above</button>.{:else if pvPublished}<span data-cb-pvdone>Published as {pvPublished}. This temporary environment is no longer needed.</span> Discard it with <button type="button" class="linkb" data-cb-pvgo-discard="1" onclick={() => discardEl?.focus()}>Discard above</button>.{:else}Your draft has none of these changes now, so it no longer runs what you see. Discard it with <button type="button" class="linkb" data-cb-pvgo-discard="1" onclick={() => discardEl?.focus()}>Discard above</button>.{/if}</p>{/if}{#if pvStatus && (!previewReady(pvStatus) || pvOpen)}<div class="cb-pvres" id="cb-pvstatus" data-cb-pvstatus role="group" aria-label="Status of each resource" bind:this={pvStatusEl}><ul class="rows">{#each pvStatus.resources as r (r.kind + r.name)}<li data-cb-pvres={r.name} data-state={r.state}><span class="g g-{resMark(r.state).g}" aria-hidden="true">{resMark(r.state).glyph}</span> {wordOf('entity.kind', r.kind)} {r.name}: {resourceWord(r.state)}{r.why && !previewReady(r) ? `, ${r.why}` : ''}</li>{:else}<li>No resource has reported yet: Pacto reads them again every few seconds.</li>{/each}</ul>{#if pvUses.length}<!-- R18-30 (RC17): each block the service uses, what the app receives from it there and whether it is ready, from the connection record "What the app receives" reads --><ul class="rows" data-cb-pvconns>{#each pvUses as u (u.id)}{@const b = boxOf(u.n)}{@const k = pvConns[u.id]}<li data-cb-pvconn={u.n.name}>{u.n.name}: {resourceWord((b?.state ?? 'unknown') as Parameters<typeof resourceWord>[0])}; the app receives {#if k}{@const tv = k.tls}{#if k.keys.length}{#each k.keys as key, i (key)}{i ? (i === k.keys.length - 1 ? ' and ' : ', ') : ''}<code>{key}</code>{/each} from the Secret <code>{k.secret}</code>{:else if !tv.length}nothing it reads from the Secret <code>{k.secret}</code>{/if}{#if tv.length}{k.keys.length ? ', and ' : ''}{#each tv as v, i (v)}{i ? (i === tv.length - 1 ? ' and ' : ', ') : ''}<code>{v}</code>{/each} from its certificate once your app adds {tv.length > 1 ? 'them' : 'it'}{/if}{:else}its connection Secret{/if}</li>{/each}</ul>{/if}{#if pvOpen}{#each pvStatus.resources.filter((x) => x.kind === 'service' && x.namespace) as x (x.name)}<LogView ns={x.namespace!} svc={x.name} since={pvSince} />{/each}{/if}</div>{/if}<details class="cb-pvmore" data-cb-pvdetails><summary>Details</summary><!-- audit r3 W07/W31 (RC39): the row keeps to its status and controls, so the drawing stays readable; the rest folds here --><p class="more" data-cb-modewhy>Draft shows what you are changing; Temporary environment shows the same blocks as they run there.</p>{#if pvRuns.length}<p class="more" data-cb-pvruns>It runs {pvRuns.length > 1 ? 'these changes' : 'this change'}: {pvRuns.join('; ')}.</p>{/if}<p class="more" data-cb-pvlogs>Its status and logs, from a terminal (an agent reads them with <code class="mono">pacto_fleet_get</code>):</p><pre class="code cv-call" data-cb-pvcli>{pvCli}</pre></details>
    </div>{/if}
  </section>

  <!-- cold test 17 B2 and C1: what a block or a connection needs outside Pacto, the findings Review and the service page list;
       right after a certificate is attached, what changes for the app (what Pacto delivers, what you add) as an open to-do -->
  {#snippet pvAddr()}<p class="more" data-cb-pvaddr>{#if appUrl}In the temporary environment {pv?.environment}, the route answers at its own address, not at {possessive(runsIn.length ? andList(runsIn) : 'another environment')}: <a href={appUrl} target="_blank" rel="noopener">open it</a>.{:else}The temporary environment {pv?.environment} has no address yet: Pacto reads it once the route is ready.{/if}</p>{/snippet}
  {#snippet todos(mine: Prereq[])}{#if mine.some((p) => p.code === 'WorkloadNeedsTls')}<p class="more" data-cb-appchanges-pacto>Pacto delivers the certificate in its Secret in every environment. You add the change below to the workload: it stays an open to-do on {possessive(scope)} page until Pacto sees it.</p>{/if}{#if mine.length}<Prereqs ps={mine} />{/if}{/snippet}
  {#snippet findings(mine: Prereq[])}{#if mine.length && !pvShow}<div data-cb-appchanges><h3 class="h4">{mine.some((p) => p.code === 'WorkloadNeedsTls') ? 'What changes for your app' : 'Needs something Pacto does not make'}</h3>{@render todos(mine)}</div>{/if}{/snippet}
  {#if sideOpen}<aside class="cb-side card" aria-label="Details" bind:this={sideEl}>
    {#if scope && !me}<p class="more" role="status">{st === 'unknown' ? `Pacto has no contract for ${scope}. Open its page to describe it, or pick another service at Build a service.` : `Reading ${scope}…`}</p>
    {:else if !me}
      {#if through}<h2 class="h4" data-cb-throughh>Route a service through {through}</h2>
      <p class="more">Pick the service whose traffic {through} receives. Nothing changes until you review and publish the route.</p>
      <label class="cb-f">The service to route{#if more}<span class="more"> (type to find one; <a href={EVERY_SERVICE} data-home-of="services.declared">every service is on Home</a>)</span>{/if} <input list="cb-svcs" placeholder="Type its name" data-cb-pick value={pickV} aria-invalid={pickCheck.invalid('pick')} aria-describedby="cb-pick-err" oninput={(e) => (pickV = e.currentTarget.value)} onchange={(e) => (pickV = pickMatch(e.currentTarget.value, names) || e.currentTarget.value)} onkeydown={(e) => { if (e.key === 'Enter') void pickService(pickV); }} /></label>{#if pickCheck.of('pick')}<p class="ferr" id="cb-pick-err" role="alert" data-cb-pick-err>{pickCheck.of('pick')}</p>{/if}
      <p><Act action={{ owner: owners[pickV.trim()], verb: 'request', what: `a route of ${pickV.trim() || 'a service'} through ${through}` }} class="btn primary sm" data-cb-pickgo="1" why={names.includes(pickV.trim()) ? '' : 'Pick a service that runs first.'} onclick={() => void pickService(pickV)}>{names.includes(pickV.trim()) ? `Route ${pickV.trim()} through ${through}` : 'Pick a service first'}</Act></p>
      {:else}{@const adding = qp.get('add') || (qp.get('find') ? withArticle(qp.get('find') ?? '') : '')}{@const startFirst = !adding}<!-- R10-08 (RC25): an add door, by offering (add=, Offerings) or by kind (find=, Build's Add a cache), asks which existing service first: one gesture --><!-- U27: a door passes its intent, so the picker says what is being added -->
      <!-- R8-21 (RC25): the New service door's first field starts a new service; changing one that runs comes after it. A
           door that adds something (?add=) asks which service first. -->
      <h2 class="h4" data-cb-pickh>{adding ? `Which service gets ${adding}?` : startFirst ? 'Start a new service' : 'Which service?'}</h2>
      <p class="more">{adding ? `Pick the service that uses ${adding}, or start a new one: Pacto adds ${adding} to its draft, and nothing changes until you review and publish.` : startFirst ? 'Pick how it starts, or change a service that already runs, below.' : 'Change one that already runs.'}</p>
      <!-- U29: an unfinished new service is offered to continue, never resumed on its own -->
      {#if gpOffer && gpHad}<p class="callout" role="status" data-cb-offerback={gpOffer}>Your new service {gpHad}, started from the golden path {gpOffer}, is still a draft in this browser. Continue it, or discard it and start again.</p>
        <!-- R11-07 (RC46): one Continue and one Discard for the one draft, never a second Discard below -->
        <p><button type="button" class="btn sm primary" data-cb-resume={gpHad} onclick={() => { scope = gpHad; void tick().then(() => { const n = c.nodes.find((x) => x.kind === 'service' && x.name === gpHad); if (n) { sel = n.id; tab = 'settings'; } }); }}>Continue {gpHad}</button> <button type="button" class="btn sm" data-cb-restart={gpOffer} onclick={restartGp}>Discard it and start again</button></p>
      {:else if gpOffer && resumable[0]}<p class="callout" role="status" data-cb-offerback={gpOffer}>{resumable[1] ? 'You have unfinished new services' : 'You have an unfinished new service'} in this browser. Continue {resumable[1] ? 'one' : 'it'}, or start a new service from the golden path {gpOffer} below: {resumable[1] ? 'they stay as drafts' : 'it stays as a draft'} either way.</p>{/if}
      {#each resumable.filter((x) => !(gpOffer && gpHad && x === gpHad)) as d (d)}<p><button type="button" class="btn sm" data-cb-resume={d} onclick={() => { scope = d; void tick().then(() => { const n = c.nodes.find((x) => x.kind === 'service' && x.name === d); if (n) { sel = n.id; tab = 'settings'; } }); }}>Continue your new service {d}</button> <button type="button" class="btn sm" data-cb-discardnew={d} onclick={() => discardNew(d)}>Discard {d}</button></p>{/each}
      {#if startFirst}{@render starts()}<h3 class="h4">Or change a service that already runs</h3>{/if}
      <label class="cb-f">A service that exists{#if more}<span class="more"> (type to find one; <a href={EVERY_SERVICE} data-home-of="services.declared">every service is on Home</a>)</span>{/if} <input list="cb-svcs" placeholder="Type its name" data-cb-pick oninput={(e) => { if (onlyName(e.currentTarget.value)) void pickService(e.currentTarget.value); }} onchange={(e) => void pickService(e.currentTarget.value)} /></label>
      {#if !startFirst}<h3 class="h4">Or start a new service</h3>{@render starts()}{/if}{/if}
      <!-- R4-03 (RC46): a service with an open draft in this browser says so where it is picked -->
      <datalist id="cb-svcs">{#each pickable as n (n)}{@const wd = waitingDraft(n, session.data?.user ?? '')}<option value={n} data-cb-hasdraft={wd ? '1' : undefined}>{[owners[n] ? `owned by ${owners[n]}` : '', wd ? `your draft: ${plural(wd.changes, 'change')}` : ''].filter(Boolean).join(' · ')}</option>{/each}</datalist>
      {#snippet starts()}<!-- the starts wait for the catalog and the teams' domains, which a new service starts with -->
      {#if !read}<Waiting say="Reading the golden paths and your team's domain…" data-cb-startwait="" />{:else}
      {#if startWhy}<p class="more" id="cb-startwhy" data-cb-startwhy>{startWhy}</p>{/if}
      {@const gps = (cat?.golden ?? []).filter((g) => g.prov === 'declared')}
      <ul class="cb-startl">{#each gps as g (g.key)}<li><!-- crawl 18: a start that reads its golden path is busy for a moment, never disabled (the one Act rule), so the focus stays on it and a click meanwhile is kept --><Act action="local" class="cb-pi" data-cb-start="golden-path" data-cb-gp={g.n} why={startWhy} whyId="cb-startwhy" whyShared busy={!!gpBusy} onclick={() => void startFrom(g)}><b>From the golden path {g.n}</b><span class="more">{g.summary || GP_IS}</span></Act></li>{:else}<li><a class="cb-pi" data-cb-start="golden-path" href="#/offerings"><b>{START_DOORS[0][1]}</b><span class="more">Your platform team has not published one yet: Offerings lists them once it does.</span></a></li>{/each}
        {#each STARTS as [k, t, m] (k)}<li><button type="button" class="cb-pi" data-cb-start={k} disabled={!!startWhy} aria-describedby={startWhy ? 'cb-startwhy' : undefined} onclick={() => newStart(k)}><b>{t}</b><span class="more">{m}</span></button></li>{/each}</ul>{/if}{/snippet}
    {:else if selEdge}{@const ea = node(c, selEdge.from)}{@const eb = selEdge.to === 'env' ? null : node(c, selEdge.to)}
      <button type="button" class="linkb more" data-cb-back="1" onclick={() => (sel = '')}>‹ Your changes</button>
      <h2 class="h4">{ea?.name} {EDGE_WORDS[selEdge.kind]} {eb?.name ?? env}</h2>
      <!-- cold test 15 M5: the body says what the heading does not: how the connection works, never the heading again -->
      <p data-cb-edgewords>{#if selEdge.kind === 'claim'}{ea?.name} uses {titled(eb?.name ?? '', eb?.offering, true)}: it reads it through the environment variables listed below.{:else if selEdge.kind === 'route'}Traffic to {possessive(ea?.name ?? '')} interface {selEdge.port} arrives through {eb?.name}, at the public address below.{:else if selEdge.kind === 'dep'}Publishing restarts {ea?.name}, so it picks up the address of {eb?.name}.{:else}{ea?.name} goes on {eb?.name ?? env}: it is created and removed with it.{/if}</p>
      {#if selEdge.id.startsWith('tmplc:')}<p class="more" data-cb-tmpl>It comes with the golden path {eb?.tmpl}: the service gets it when you publish.</p>
      {:else if selEdge.pub && (selEdge.kind === 'attach' ? ownerOf(c, selEdge.from) : selEdge.from) !== me?.id}{@const owner = node(c, selEdge.kind === 'attach' ? ownerOf(c, selEdge.from) ?? '' : selEdge.from)}<p class="more" data-cb-theirs>{runWords({ pub: true, running: !!stages[owner?.name ?? ''], undelivered: undeliveredOf(owner?.name) })}. It belongs to {owner?.name}: to change it, <Act action={{ owner: owner ? owners[owner.name] : undefined, verb: 'request', what: `a change to ${owner?.name}` }} href={builderHref({ svc: owner?.name ?? '', env })} data-cb-open-builder={owner?.name}>edit {owner?.name}</Act>.</p>
      {:else if can && selEdge.pub}{@const edgeOwner = (selEdge.kind === 'attach' ? node(c, ownerOf(c, selEdge.from) ?? '') : ea)?.name ?? ''}<p class="more">{runWords({ pub: true, running: !!stages[edgeOwner], undelivered: undeliveredOf(edgeOwner) })}. Remove the connection and {selEdge.kind === 'attach' ? `${node(c, ownerOf(c, selEdge.from) ?? '')?.name} drops ${ea?.name}` : selEdge.kind === 'dep' ? `${ea?.name} stops calling ${eb?.name}` : `${ea?.name} stops using ${eb?.name}`} when you publish.</p><button type="button" class="btn danger sm" data-cb-rmedge="1" onclick={() => dropEdge(selEdge.id)}>Remove connection</button>
      {:else if can}<button type="button" class="btn danger sm" data-cb-rmedge="1" onclick={() => dropEdge(selEdge.id)}>Remove connection</button>{/if}
      <!-- what it runs and Detach first, then what the app receives: the status is never below the fold (cold test 2 M4) -->
      <!-- cold test 17 B2: what the route waits on outside Pacto, the same findings Review and the service page list -->
      {@render findings(blockPre.filter((p) => p.block === (selEdge.kind === 'route' ? routeCfg(c, selEdge) : selEdge.kind === 'attach' ? node(c, selEdge.from)?.name : '')))}
      {#if selEdge.kind === 'route' && eb && !selEdge.pub}{#if pvShow}{@render pvAddr()}{:else}<PublicAddress lines={addrOf(selEdge, eb.name)} one={!tunable(offOfAddr(selEdge), 'host')} gw={eb.name} facts={gwFacts[eb.name]} disabled={!can} onset={(e, h) => setAddr(selEdge, eb.name, e, h)} check={addrPlan} />{/if}{/if}
      {#if selEdge.kind === 'claim' && eb}{@render appGets(selEdge)}{/if}
      <!-- cold test 17 C1: the panel that opens right after attaching (this attachment) says what changes for the app too -->
      {#if selEdge.kind === 'attach'}{@const an = [node(c, selEdge.from), node(c, selEdge.to)].find((x) => x && attachedClaims(x).length)}{#if an}{#each attachedClaims(an) as ce (ce.id)}<details class="cb-appgets" data-cb-appgets={node(c, ce.to)?.name} open={!selEdge.pub}><summary class="h4">What changes for your app</summary>{@render appGets(ce)}</details>{/each}{/if}{/if}
    {:else if selN}
      <button type="button" class="linkb more" data-cb-back="1" onclick={() => (sel = '')}>‹ Your changes</button>
      <h2 class="h4" data-cb-paneltitle>{selN.name}{#if kindSaid(selN.name, kindOf(selN))}<span class="more">{` · ${kindOf(selN)}`}</span>{/if}</h2>
      <!-- U28: every box names its level and steps down to how it is made, with the way back to this builder -->
      <StepDown n={1} what={selN.kind === 'offering' && selN.offering ? selN.offering : selN.name} href={madeHref(selN)} lead={madeHref(selN) ? leadOf(selN) : ''} />
      <!-- cold test 17 C1: a block attached to what a service uses (a certificate on its database) changes what the app receives;
           its panel draws that connection's one list (what Pacto delivers and what you add) and the open to-do the service page
           and Review list too, as soon as it is attached, until runtime shows the change -->
      {#if isBackup(selN.offering)}{@const bt = c.edges.find((x) => x.kind === 'attach' && (x.from === selN?.id || x.to === selN?.id))}<p class="cb-lead" data-cb-backupline>{backupLine(selN, bt ? node(c, bt.from === selN.id ? bt.to : bt.from)?.name ?? '' : '')}.</p>{/if}
      {#each attachedClaims(selN) as ce, i (ce.id)}<details class="cb-appgets" data-cb-appgets={node(c, ce.to)?.name} data-cb-appchanges={i === 0 && blockPre.some((p) => p.block === selN?.name) ? '' : undefined} open={!selN.pub}><summary class="h4">What changes for your app</summary>{#if i === 0}{@render todos(blockPre.filter((p) => p.block === selN?.name))}{/if}{@render appGets(ce)}</details>{/each}
      {#if !attachedClaims(selN).length}{@render findings(blockPre.filter((p) => p.block === selN?.name))}{/if}
      <div class="cb-tabs" role="tablist">{#each [['settings', 'Settings'], ...(renderOf(selN).length ? [['produces', 'Produces']] : []), ['live', 'Live']] as [k, t] (k)}<button type="button" role="tab" class="chip" aria-selected={tab === k} data-cb-tab={k} onclick={() => (tab = k as typeof tab)}>{t}</button>{/each}</div>
      {#if tab === 'settings'}
        <!-- a required value the block lacks, said as it opens and above its form, published or not (cold test 5 C17) -->
        {@const miss = selN.tmpl || unplaced.has(selN.id) || !missing.length ? undefined : { keys: missing }}{#if miss}<p class="callout warn" data-cb-missing>Fill in {andList(miss.keys.map((k) => inSentence(labelOf(k))))} before you publish: {selN.pub ? `${selN.name} has no value for ${miss.keys[1] ? 'them' : 'it'}, and a change to it is refused until it has` : `${selN.name} cannot be created without ${miss.keys[1] ? 'them' : 'it'}`}. <button type="button" class="btn sm" data-cb-fill={miss.keys[0]} onclick={() => { const f = sideEl?.querySelector<HTMLElement>(`[name="p.${miss.keys[0]}"]`); (f?.checkVisibility?.() === false ? f.parentElement?.querySelector<HTMLElement>('[role=combobox]') ?? f.nextElementSibling?.querySelector<HTMLElement>('[role=combobox]') : f)?.focus(); }}>Fill in {inSentence(labelOf(miss.keys[0]))}</button></p>{/if}
        {#if selN.pub && selN.kind === 'service' && selN.id !== me.id}
          <p data-cb-neighbour>{c.edges.some((e) => e.from === selN.id && e.to === me.id) ? `${selN.name} calls ${scope}.` : c.nodes.some((x) => x.kind === 'offering' && x.values?.gateway === selN.name) ? `${scope} is reached through ${selN.name} by ${andList(c.nodes.filter((x) => x.kind === 'offering' && x.values?.gateway === selN.name).map((x) => x.name))}.` : c.edges.some((e) => e.from === me.id && e.to === selN.id) ? `${scope} ${selN.gateway ? 'is reached through' : 'calls'} ${selN.name}.` : `Not connected to ${scope} yet: drag from ${scope} onto it, or`}{#if !c.edges.some((e) => (e.from === selN.id && e.to === me.id) || (e.from === me.id && e.to === selN.id)) && !c.nodes.some((x) => x.kind === 'offering' && x.values?.gateway === selN.name)}{' '}<button type="button" class="btn sm" data-cb-connect={selN.name} disabled={!can} onclick={() => { from = me!.id; join(selN!.id); }}>{selN.gateway ? `Route ${scope} through ${selN.name}` : `Call ${selN.name} from ${scope}`}</button>{/if}</p>
          <p class="more">To change {selN.name} itself, edit it on its own page.</p>
          <p><Act action={{ owner: owners[selN.name], verb: 'request', what: `a change to ${selN.name}` }} class="btn sm" href={builderHref({ svc: selN.name, env })} data-cb-open-builder={selN.name}>Edit {selN.name}</Act> <a class="linkb more" href={svcHref(selN.name)}>Its page</a></p>
        {:else if selN.kind === 'service' && (selN.id === me?.id || !selN.pub)}{@const fresh = isNewN(selN)}
          <!-- a service's own fields: the same details panel and the same shared form as every other block (cold test 5 C12) -->
          {#if gpOf && selN.id === me?.id}{@const brings = c.nodes.filter((x) => x.tmpl && ownerOf(c, x.id) === selN?.id).map((x) => (x.policy ? `the policy ${x.name}` : x.name))}<!-- V14: the golden path is named where the service is set up, with what it brings --><p class="more" data-cb-gp-of>Started from the golden path {gpOf}{brings.length ? `: it brings ${andList(brings)}` : ''}. Code lists the contract it generates.</p>{/if}
          {#if selN.pub}<p class="more" data-cb-runs>{runWords({ pub: true, running: !!liveOf(selN) })}. Change its fields below, add what it needs from the list on the left, connect it by dragging, and select a connection or a block to change it.</p>{/if}
          {#key selN.id + (fresh ? ':new' : '')}<SchemaForm schema={serviceSchema(fresh, fresh && selN.start?.k === 'scratch', ownerChoices(teams ?? null, svcV.owner))} vals={svcV} check={null} unchecked="Review and publish checks these with the rest of the change." name={(k) => 'svc.' + k} onset={(k, v) => setOwn(selN, k, v)} />{/key}
          <!-- R7-15: a published service's owner has one editor, Change owner (OwnerEdit), beside its owner line -->
          <!-- R13-14 (RC64): its domain and summary too: the published service's panel draws no domain field of its own, so owner,
               domain, summary and contacts are one form opened from here and from More > Change owner -->
          <!-- R12-15 (RC64): an empty owner is no owner: "Owned by team ." never shows; the one owner editor is OwnerEdit -->
          {@const pubOwner = pubOwnerOf(selN)}{#if !fresh}<p class="more" data-cb-owner>{pubOwner ? `Owned by team ${pubOwner}` : `No team owns ${selN.name} yet: take ownership of it for your team with`} <!-- R17-12 (RC101): the owner editor has one home, the service page's More > Change owner; the builder links there --><a href={svcHref(selN.name)} data-cb-owner-home>{W.changeOwner} on its page</a></p>{/if}
          {@const lost = ownerLossWords(selN.name, fresh ? '' : pubOwner, svcV.owner ?? '', (o: string) => canAct(teamRef(o), 'blockPublish'))}{#if lost}<p class="callout warn" role="note" data-cb-owner-lost>{lost}</p>{/if}
          {#if nameErr}<p class="ferr" id="cb-name-err" role="alert" data-cb-name-err>{nameErr}</p><p class="more" data-cb-name-keeps>{selN.name} keeps its name until then.</p>{/if}
          <div class="cb-startf" use:form={sbv}>
            {#if selN.start?.k === 'workload'}<label class="cb-f">Workload <input value={selN.start.workload} placeholder="namespace/kind/name" data-cb-workload aria-invalid={sbv.invalid('workload', startShown('workload'))} aria-describedby="cb-workload-err" oninput={(e) => edit(() => { leftStart('workload'); (selN.start as { workload: string }).workload = e.currentTarget.value.trim(); })} onchange={(e) => edit(() => { (selN.start as { workload: string }).workload = e.currentTarget.value.trim(); })} onblur={() => afterPress(() => leftStart('workload'))} /></label>{#if startShown('workload') && sbv.of('workload')}<p class="ferr" id="cb-workload-err" role="alert" data-cb-start-err="workload">{sbv.of('workload')}</p>{/if}{/if}
            <!-- R4-30 (RC09): a workload start picks from the workloads Pacto found, each opening the one declare flow seeded
                 with its proposed contract (adoptHref, the same door a found service's Describe it in a contract takes) -->
            <!-- the workloads Pacto found stand while none is named or the one named is refused: the refusal says to adopt one of them -->{#if selN.start?.k === 'workload' && (!selN.start.workload || sbv.of('workload'))}{#if foundWs}{#if foundWs.length}<p class="more" data-cb-foundh>Or pick one Pacto found running:</p><ul class="rows" data-cb-found>{#each foundWs as w (w.workload)}<li><Act action={ownWant('request', `a contract for ${w.label}`)} href={adoptHref(w.workload)} data-cb-foundw={w.workload}>{w.label}</Act></li>{/each}</ul>{:else}<p class="more" data-cb-found-none>Pacto found no running workload without a contract.</p>{/if}{/if}{/if}
            {#if selN.start?.k === 'repo'}<label class="cb-f">Folder <input value={selN.start.dir} placeholder="path/to/service" data-cb-dir aria-invalid={sbv.invalid('dir', startShown('dir'))} aria-describedby="cb-dir-err" oninput={(e) => edit(() => { leftStart('dir'); (selN.start as { dir: string }).dir = e.currentTarget.value.trim(); })} onchange={(e) => edit(() => { (selN.start as { dir: string }).dir = e.currentTarget.value.trim(); })} onblur={() => afterPress(() => leftStart('dir'))} /></label>{#if startShown('dir') && sbv.of('dir')}<p class="ferr" id="cb-dir-err" role="alert" data-cb-start-err="dir">{sbv.of('dir')}</p>{/if}{/if}
            {#if selN.start?.k === 'external'}<label class="cb-f">Identity <input value={selN.start.identity} placeholder="stripe" data-cb-identity aria-invalid={sbv.invalid('identity', startShown('identity'))} aria-describedby="cb-identity-err" oninput={(e) => edit(() => { leftStart('identity'); (selN.start as { identity: string }).identity = e.currentTarget.value.trim(); })} onchange={(e) => edit(() => { (selN.start as { identity: string }).identity = e.currentTarget.value.trim(); })} onblur={() => afterPress(() => leftStart('identity'))} /></label>{#if startShown('identity') && sbv.of('identity')}<p class="ferr" id="cb-identity-err" role="alert" data-cb-start-err="identity">{sbv.of('identity')}</p>{/if}{/if}
          {#if !fresh || selN.start?.k === 'scratch' || selN.start?.k === 'external'}<h4 class="h4">Interfaces</h4>
            <ul class="cb-ports">{#if selN.ports?.length}<li class="cb-ports-h more" aria-hidden="true" data-cb-ports-h><span>Name</span><span>Port</span><span>Protocol</span></li>{/if}{#each selN.ports ?? [] as p, i (i)}<li><input aria-label="Interface name" value={p.name} aria-invalid={sbCheck.invalid(`if.${i}.name`)} oninput={(e) => setPorts(selN, (selN.ports ?? []).map((x, j) => (j === i ? { ...x, name: e.currentTarget.value.trim() } : x)))} onchange={(e) => setPorts(selN, (selN.ports ?? []).map((x, j) => (j === i ? { ...x, name: e.currentTarget.value.trim() } : x)))} /><input aria-label="Port" type="number" value={p.port} aria-invalid={sbCheck.invalid(`if.${i}.port`)} oninput={(e) => setPorts(selN, (selN.ports ?? []).map((x, j) => (j === i ? { ...x, port: Number(e.currentTarget.value) } : x)))} onchange={(e) => setPorts(selN, (selN.ports ?? []).map((x, j) => (j === i ? { ...x, port: Number(e.currentTarget.value) } : x)))} /><select aria-label="Protocol" value={p.protocol} aria-invalid={sbCheck.invalid(`if.${i}.protocol`)} onchange={(e) => setPorts(selN, (selN.ports ?? []).map((x, j) => (j === i ? { ...x, protocol: e.currentTarget.value as Port['protocol'] } : x)))}><option value="http">HTTP</option><option value="grpc">gRPC</option></select><button type="button" class="btn sm" aria-label="Remove interface {p.name}" onclick={() => setPorts(selN, (selN.ports ?? []).filter((_, j) => j !== i))}>×</button>{#each ['name', 'port', 'protocol'] as f (f)}{#if sbCheck.of(`if.${i}.${f}`)}<p class="ferr" role="alert" data-cb-port-err={`${i}.${f}`}>{sbCheck.of(`if.${i}.${f}`)}</p>{/if}{/each}</li>{/each}</ul>
            <button type="button" class="btn sm" data-cb-addport="1" onclick={() => setPorts(selN, [...(selN.ports ?? []), { name: `if${(selN.ports?.length ?? 0) + 1}`, port: 9090, protocol: 'grpc' }])}>Add interface</button>{/if}
          </div>
            {#if c.edges.some((e) => e.kind === 'dep' && e.from === selN.id && !e.pub)}<p class="callout info">{selN.name} restarts on publish: each service it calls lets it in by a new pod label.</p>{/if}
        {:else if selN.tmpl}<p class="more" data-cb-tmpl>{selN.policy ? `The policy ${selN.name}` : selN.offering}, from the golden path {selN.tmpl}: {node(c, ownerOf(c, selN.id) ?? '')?.name} gets it when you publish. Change it once the service is published.</p>
        {:else if selN.pub && selOff}<p class="more" data-cb-runs>{boxRuns(selN)}.{selOff.tune.length ? ' Changing a value writes it again when you publish.' : ''}</p>
          {@const bk0 = backupOf(selN)}{#if bk0}<p class="more" data-cb-backed>Backed up by {bk0.name}.</p>{@const own = node(c, ownerOf(c, selN.id) ?? '')?.name}{#if own}<p><a class="linkb more" href={boxHref(own, selN.name)} data-cb-mark title="Its backups, back up now and restore are on its own page">{marks[selN.id]?.text ?? 'Its backups'}</a></p>{/if}
          {:else if backupKind(selN) && can && (!selN.pub || (!dependsOnly(selN) && c.edges.some((e) => e.kind === 'claim' && e.to === selN.id)))}<Act action={writeDoor(drawWant)} class="btn sm" data-cb-addbackup="1" onclick={() => addBackup(selN)}>Back up this database</Act>{/if}{#if can}{#each attachActs(selN) as a (a)}<button type="button" class="btn sm cb-attachact" data-cb-attachact={a} title="Adds {a} on {selN.name}" onclick={() => attachTo(a, selN)}>Add {a}</button>{/each}{@render attachWhy(selN)}{/if}
          {#if !selOff.tune.length}<p class="more" data-cb-nosettings>{NO_SETTINGS}</p>{:else}{#key selN.id}<SchemaForm schema={formOf(selOff, selN)} vals={selN.values ?? {}} check={checkOf(selOff)} slots={slotsOf(selOff.tune)} onset={() => edit(() => { selN.values = { ...(selN.values ?? {}) }; selN.changed = true; })} unchecked="Pacto checks these values when it plans the change." after={depAdd} eager={selN.pub} proposed={!selN.pub} quiet checked={(rs) => { if (selN) answered = { id: selN.id, rs }; }} addable={depAddable} adddep={(k, dep) => selN && addDep(selN, k, dep)} />{/key}{/if}
        {:else if selN.pub}<p class="more" data-cb-runs>{runWords({ pub: true, running: !!liveOf(selN) })}.</p>
        {:else}{#key selN.id}<BlockName name={selN.name} held={c.nodes.filter((x) => x.id !== selN.id).map((x) => x.name)} onrename={(v) => selN && renamed(selN, v)} />{/key}
          {#if selOff}
            <!-- cold test 12 C1: one sentence and one action for a block connected to nothing, the same rule publishing reads -->
            {#if attachable(selN.offering, P)}{@const on = c.edges.find((e) => e.kind === 'attach' && e.from === selN.id)}{#if on}<p class="more" data-cb-attaches>It goes on {on.to === 'env' ? env : node(c, on.to)?.name}: the platform sets it up there, not as something {scope} calls.</p>{:else}<p class="callout warn" data-cb-attaches>{unconnectedWords(selN, P, c, offs)}{#if can && looseBy.get(selN.id)?.targets.length === 0}{' '}<button type="button" class="btn sm" data-cb-findfor={attachesTo(selN.offering, P)} onclick={() => findFor(attachesTo(selN?.offering, P))}>Find {attachesTo(selN.offering, P)} to add</button>{:else if can} <button type="button" class="btn sm" data-cb-attachpick onclick={() => attachPick(selN)}>Attach to…</button>{/if}</p>{/if}
            {:else if !ownerOf(c, selN.id)}<p class="callout warn" data-cb-unused>{unconnectedWords(selN, P, c, offs)}{#if can && me}{' '}<button type="button" class="btn sm" data-cb-useit onclick={() => { from = me!.id; join(selN!.id); }}>Use it in {scope}</button>{/if}</p>{/if}
            {#if selOff.fam === 'route' && selN.values?.gateway}{@const g = selN.values.gateway}<p class="more" data-cb-viagw>{gwCovered(selN)?.why}</p>{#if pvShow}{@render pvAddr()}{:else}<PublicAddress lines={addrOf(selN, g)} one={!tunable(offOfAddr(selN), 'host')} gw={g} facts={gwFacts[g]} disabled={!can} onset={(e, h) => setAddr(selN, g, e, h)} check={addrPlan} />{/if}
            {:else if selOff.fam === 'route'}<p class="more" data-cb-owngw>This route uses its own gateway.{#if gws[0]}{' '}To send it through a shared one, pick it under Gateway: {gws.join(' or ')}.{/if}</p>{/if}
            {@const bk = backupOf(selN)}{#if bk}<p class="more" data-cb-backed>Backed up by {bk.name}, once published.</p>
            {:else if backupKind(selN) && can && (!selN.pub || (!dependsOnly(selN) && c.edges.some((e) => e.kind === 'claim' && e.to === selN.id)))}<Act action={writeDoor(drawWant)} class="btn sm" data-cb-addbackup="1" onclick={() => addBackup(selN)}>Back up this database</Act>{/if}{#if can}{#each attachActs(selN) as a (a)}<button type="button" class="btn sm cb-attachact" data-cb-attachact={a} title="Adds {a} on {selN.name}" onclick={() => attachTo(a, selN)}>Add {a}</button>{/each}{@render attachWhy(selN)}{/if}
            {@const yg = unplaced.has(selN.id) ? '' : youGet(selOff, selN.values ?? {})}{#if yg}<p class="more" data-cb-youget>{Object.keys(selN.values ?? {}).length ? 'As set below, you get' : 'By default you get'} {yg}. Change any of it below.</p>{/if}
            {@const hs = hostOf(selN)}{@const dns = blockPre.find((p) => p.code === 'HostNeedsDnsRecord' && p.block === selN.name)}{@const pick = dns?.use?.host || hs}{#if hs}{@const tn = node(c, c.edges.find((e) => e.kind === 'attach' && e.from === selN.id)?.to ?? '')?.name ?? ''}<p class="more" data-cb-hostwhy>The host is the name the app reaches {tn} by: the certificate is valid for that name only, under a domain your platform allows or, for an issuer trusted only inside the platform, a name inside the cluster.{dns ? ` ${dnsWords(dns.host || hs, tn)}` : ''}</p>{/if}{#if pick && selN.values?.host !== pick && can}<p class="more cb-usehost"><span>Suggested: <code class="mono">{pick}</code>{dns?.use ? ', which needs no DNS record' : ''}</span> <button type="button" class="btn sm" data-cb-usehost={pick} onclick={() => edit(() => { selN.values = { ...(selN.values ?? {}), host: pick }; })} title="Use the host {pick}">Use {pick}</button></p>{/if}
            {#if !selOff.tune.length}<p class="more" data-cb-nosettings>{NO_SETTINGS}</p>{:else if unplaced.has(selN.id)}<p class="more" data-cb-settingslater>Its settings follow from what it goes on: attach it first, and Pacto suggests them for that block.</p>{:else}{#key selN.id}<SchemaForm schema={formOf(selOff, selN)} vals={selN.values ?? {}} check={checkOf(selOff)} slots={slotsOf(selOff.tune)} onset={() => edit(() => { selN.values = { ...(selN.values ?? {}) }; })} unchecked="Pacto checks these values when it plans the change." after={depAdd} eager={selN.pub} proposed={!selN.pub} quiet checked={(rs) => { if (selN) answered = { id: selN.id, rs }; }} addable={depAddable} adddep={(k, dep) => selN && addDep(selN, k, dep)} />{/key}{/if}
            {@const iss = certAns[hostAsk(selN)?.key ?? '']?.issuers ?? []}{#if iss.length > 1}<ul class="more cb-issuers" data-cb-issuers aria-label="The issuers you can pick">{#each iss as i (i.name)}<li><span class="mono">{i.name}</span>: {i.hint}</li>{/each}</ul>{/if}
          {/if}
        {/if}
        <!-- the block's own refusals that hold the plan: a value not given yet (an attached dns-record's name) is said beside Review and Try under the pristine rule, a hint until either is pressed, never an alert here as the block is added (path-graph) -->
        {#each pristine(refusedOf(selN), tried).holds.filter((r) => selN?.kind !== 'service' || !sbField(selN, r.path ?? '')) as r (r.code + r.message)}{@const fld = fieldOf(r)}<p class="callout err" role="alert" data-code={r.code}>{plainRefusal({ code: r.code, path: r.path ?? '', message: r.message }, labelOf)}{#if fld}{' '}<button type="button" class="btn sm" data-cb-refusedgo={r.path} onclick={() => sideEl?.querySelector<HTMLElement>(fld)?.focus()}>Change it</button>{/if}</p>{#if r.next?.edit}<AskAccess next={r.next} />{/if}{/each}
      {:else if tab === 'produces' && renderOf(selN).length}
        <ul class="rows" aria-label="Objects it writes">{#each renderOf(selN) as o, i (i)}<li><span class="t1 mono">{o.kind} {o.name}</span></li>{/each}</ul>
        {@const ch = changeOf(selN)}{#if ch.length}<Cli s="pacto block plan {ch[0].kind}/{ch[0].name} --set '{JSON.stringify(ch[0].edit ?? ch[0].start ?? {})}'" mcp="pacto_block_plan {JSON.stringify(ch[0])}" />{/if}
      {:else}
        <p data-cb-live>{#if selN.tmpl}It comes with the golden path {selN.tmpl}: nothing runs until you publish.{:else if selN.pub}{liveOf(selN) ? `${selN.name}: ${liveOf(selN)} in ${env}` : `${selN.name} is published; nothing runs it in ${env} yet.`}{:else}A draft: nothing runs until you publish.{/if}</p>
      {/if}
      <!-- the block's own code in the shared Code view (C12), then Remove, last in the tab order (M18) -->
      <!-- audit r3 W32 (RC40): the ring on the selected block says what it is where it shows, from the one mark list -->
      {#if can && !actor().agent}<p class="more" data-cb-ringhint>{markOf('◯')?.text}.</p>{/if}
      <p class="cb-blkacts"><CodeBtn code={blockCodeOf(c, selN, changeOf(selN), teamOf(selN))} />{#if can && me && selN.id !== me.id}<button type="button" class="btn sm" data-cb-moveto onclick={() => movePick(selN!.id)}>Move to…</button>{/if}{#if can && !selN.pub && !selN.tmpl}<button type="button" class="btn danger sm" data-cb-remove="1" onclick={() => removeBlock(selN)}>Remove</button>{:else if can && selN.pub && selN.id === me?.id && model?.version}<!-- R17-12 (RC101): a published service's removal has one home, its page's More; the builder links there --><a class="btn sm" href={svcHref(scope)} data-cb-remove-home>Remove it on its page</a>{/if}</p>
    {:else}
      <!-- R18-50 (RC46): the pending next step of the published service, read from the attention store on every load (never
           a one-time banner), so it stays until the approval is made -->
      <!-- audit r3 W33 (RC25): the panel opens on the intent that opened the builder; the published version's own next step
           shows once the draft holds nothing, never above a change it has nothing to do with -->
      {#if waits && !flow.published.length && !nChanges}<p class="more" data-cb-nextstep>{waits.text} <a class="btn sm" href={waits.href} data-cb-nextact data-next-role={waits.acts ? 'act' : 'look'}>{waits.act}</a></p>{/if}
      <!-- R12-33 (RC90): with nothing selected the service's level still says how it is made: select a block to step down -->
      {#if scope}<StepDown n={1} what={scope} />{/if}
      <h2 class="h4">Your changes</h2>
      {#if items.length}<p class="more" data-cb-author>{c.at ? `Started by ${actor().name || c.by || 'you'} at ${localStamp(c.at)}, kept in this browser.` : 'Found in this browser, started before Pacto recorded who starts a draft. Discard it if it is not yours.'}</p>{/if}
      {#if items.length}<ol class="rows" data-cb-changes>{#each items as s, i (i)}<li>{#if s.node && (node(c, s.node) || c.edges.some((e) => e.id === s.node))}<button type="button" class="linkb t1 cb-item" data-cb-item={s.node} title="Select it on the drawing" onclick={() => pickItem(s.node ?? '')}>{s.text}</button>{:else}<span class="t1">{s.text}</span>{/if}{#if can && s.act === 'attach'}{@const n = node(c, s.node ?? '')}{#if n}{' '}<button type="button" class="btn sm" data-cb-attachpick={n.name} onclick={() => { sel = n.id; attachPick(n); }}>Attach to…</button>{/if}{:else if can && s.act === 'find' && s.find}{' '}<button type="button" class="btn sm" data-cb-findfor={s.find} onclick={() => findFor(s.find ?? '')}>Find {s.find} to add</button>{:else if can && s.act === 'use' && me} <button type="button" class="btn sm" data-cb-useit={s.node} onclick={() => { from = me!.id; join(s.node ?? ''); }}>Use it in {scope}</button>{/if}</li>{/each}</ol>{#if items.length}<p class="actions"><button type="button" class="btn sm" data-cb-discard-draft="1" title="Take every unpublished change out of the drawing; Undo brings them back" onclick={discardDraft}>{W.discardDraft}</button></p>{/if}{:else}<p class="more">No changes yet. Add something from the list on the left, or select a block to change it.</p>{/if}
      {#if me}{@const conns = connectionsOf(c, me.id)}{#if conns.length}<h3 class="h4">Connections</h3>
        <ul class="rows" data-cb-conns>{#each conns as x (x.id)}{@const k = c.edges.find((e) => e.id === x.id)?.kind}<li><button type="button" class="linkb" data-cb-conn={x.text} onclick={() => selectEdge(x.id)}>{x.text}</button><small class="more cb-connw">{k === 'claim' ? 'Select it to see what the app receives' : 'Select it to see it or remove it'}</small></li>{/each}</ul>{/if}{/if}
      {#if items.length && runsIn.length && map && !runsIn.some((e) => prodEnv(e, map?.tiers)) && c.edges.some((e) => !e.pub && e.kind === 'claim')}<p class="more" data-cb-noprod>{scope} runs in {runsIn.join(' and ')} only: what it gets reaches prod once {scope} runs there.</p>{/if}
      {@const perrs = stale ? [] : probe.errs.filter((r, i) => !heldAt(refusedNodes[i], r.path))}{@const prns = stale ? [] : refusedNodes.filter((n, i) => !heldAt(n, probe.errs[i]?.path))}{@const ph = stale ? null : probe.hold}{@const holds = pristine(perrs, tried).holds}<!-- every refusal that holds the plan stands in the panel, with its Select as the next step (r5 C18 / r4 M3, path-graph 34); a value not given yet (ParameterRequired) stands beside Review and Try instead (ChangeFlow pending), a hint until either is pressed, so a press always shows its answer whatever is selected -->{#if holds.length || ph?.hold === 'moved'}<ul class="rows" role="alert">{#if ph?.hold === 'moved'}{@render waitLi(ph)}{/if}{#each holds as r (r.code + r.message)}{@render refusedLi(r, prns[perrs.indexOf(r)])}{/each}</ul>{/if}{#if ph && ph.hold !== 'moved'}<ul class="rows" role="status">{@render waitLi(ph)}</ul>{/if}
      {#snippet waitLi(ph: NonNullable<typeof probe.hold>)}<li data-cb-hold={ph.hold}>{#if ph.hold === 'reading'}<span class="g g-wait spin" aria-hidden="true">⧗</span> Checking… {ph.why}{:else}{ph.why}{/if}</li>{/snippet}
    {/if}
  </aside>{/if}
</div>
{/if}
</div>
<!-- a refusal of the plan with its Select: the panel lists the ones that hold it, ChangeFlow (pendingLi) the values not given yet; the block already selected takes Change it, which brings its field into focus, never a Select that does nothing -->
{#snippet refusedLi(r: (typeof probe.errs)[number], rn: CNode | undefined)}<li><span data-code={r.code}>{plainRefusal({ code: r.code, path: r.path ?? '', message: r.message }, labelOf)}</span>{#if rn && rn.id === sel}{' '}<button type="button" class="btn sm" data-cb-refusedgo={r.path ?? ''} onclick={() => changeAt(r)}>Change it</button>{:else if rn}{' '}<button type="button" class="btn sm" data-cb-refusedsel={rn.name} onclick={() => pickItem(rn.id)}>Select {rn.name}</button>{/if}</li>{/snippet}
{#snippet pendLi(r: { code?: string; path?: string; message?: string; of?: string })}{@render refusedLi(r as Refusal, r.of ? refusedNode(r.of, r as Refusal) : undefined)}{/snippet}
