<script lang="ts">
  import Waiting from '../../kit/Waiting.svelte';
  import { drillKey } from '../../data/shell/home.ts';
  import { clip } from '../../../lib/format.ts';
  import type { FactRow } from '../../data/fact.svelte.ts';
  import { toneWord, glyphOf, toneOf } from '../../data/states.ts';
  import ProbRows from '../../kit/ProbRows.svelte';
  import type { Problem } from '../../kit/prompts.ts';
  import Calm from '../../kit/Calm.svelte';
  import FactList from '../../kit/FactList.svelte';
  import { findingOfRow, callerOfRow, keyedRow, targetOfRow, svcKeyOfRow, rowText, placementOfRow, observedOfRow } from '../../data/factRows.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import Act from '../../kit/Act.svelte';
  import { fact, factSaid, type Fact } from '../../data/facts.registry.ts';
  import { envName } from '../../data/envName.svelte.ts';
  import { figAttrs } from '../../data/figures.ts';
import { sourceTone } from '../../data/facts.ts';
  import Cli from '../../kit/Cli.svelte';
  import Versions from '../changes/Versions.svelte';
  import { previewSaid, claimSaid } from '../../data/status.ts';
  import { decLabel } from '../../kit/words.ts';
  import DataStores from './DataStores.svelte';
  import { builderHref } from '../../kit/doors.ts';
  import { openSaid, type Prereq } from '../../data/prereq.ts';
  import Prereqs from '../../kit/Prereqs.svelte';
  import LogView from '../../kit/LogView.svelte';
  import { storesOf, dataOfferings, dataSummary, dataClaims, type Store } from '../../data/shell/entity.ts';
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import SendsHere from './SendsHere.svelte';
  import { gateName } from '../../kit/vocab.ts';
  // viewService (#600 M16 phase 7): the EntityPage shell with the tabs Overview | Changes | History | Cost. Overview answers
  // "is it OK?" above the fold: the verdict sentence and its one primary action, Where it runs (each box opens its Stage),
  // its part of the one to do list (the kit's rail, beside the isometric neighbourhood and its shared drawing controls),
  // Uses (dependencies and claimed offerings in one list) and Is called by; the rest folds under More details. Changes is its own
  // address (the changes area); History is its Timeline and contract changes; Cost its OpenCost rows. Operations live on
  // each Stage page. One truth: the strip, the verdict and the drawing read the same statusOf answer.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader, { headStep } from '../../PageHeader.svelte';
  import { frame } from '../../data/frame.svelte.ts';
  import Strip4 from '../../kit/Strip4.svelte';
  import ApAll from '../../kit/ApAll.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table from '../../kit/Table.svelte';
  import Term from '../../kit/Term.svelte';
  import LadLine from '../delivery/LadLine.svelte';
  import SvcLadder from './SvcLadder.svelte';
  import { ladderRows, versionRunsIn } from '../../iso/scenes.ts';
  import Fold from '../../kit/Fold.svelte';
  import Sw from '../../kit/Sw.svelte';
  import Fsegs from './Fsegs.svelte';
  import Identifier from '../../kit/Identifier.svelte';
  import Pmk from './Pmk.svelte';
  import CostSection from './CostSection.svelte';
  import SvcChangeLog from './SvcChangeLog.svelte';
  import FixFlow from '../../kit/FixFlow.svelte';
  import Wins from './Wins.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import Metrics from '../../kit/Metrics.svelte';
  import SecSection from './SecSection.svelte';
  // home: remove-service (R17-12: a service's removal is offered here only; the builder links here)
  // home: change-owner (R17-12: a service's owner editor is offered here only; the builder and the contract page link here)
  import { svcDelItems } from '../../kit/del.ts';
  import OwnerEdit from './OwnerEdit.svelte';
  import ContactLinks from '../../kit/ContactLinks.svelte';
  import { ORDER, plural, detailHref, q, withQ, asOfText, complianceTone as TT, complianceWord, contactLink, andList, domainName, toneGlyph } from '../../kit/kit.ts';
  import { svcTabs } from '../changes/changes.ts';
  import { fixAllSpec, promptOf } from '../../kit/prompts.ts';
  import { type ServiceModel, useTone, serviceNames, certWord, openPrereqs, declared as isDeclared } from '../../data/shell/entity.ts';
  import FleetMap from '../../map/FleetMap.svelte';
  import ServiceBuilder from '../arrives/ServiceBuilder.svelte';
  import { may, door, ownWant, objRef, editDoor } from '../../kit/acting.ts';
  import { scopeQuery } from '../../data/shell/home.ts';
  import TodoRail from '../../kit/TodoRail.svelte';
  import { keyName } from '../../data/shell/home.ts';
  import { attention, todoOf, nextOf, att as attStore, attentionOf, readInput, teamLabel, type AttInput } from '../../data/attention.svelte.ts';
  import { ownerKey } from '../../kit/scope.ts';
  import { live } from '../../../lib/live.svelte.ts';
  import NextStep from '../../kit/NextStep.svelte';
  import { fixLineOf } from '../../data/fix.ts';
  import { boxesOf, routesOf, attachmentsOf, gatewayFacts, readPrereqs, type ServedRoute, type GatewayFacts, type RouteFacts } from '../../data/shell/entity.ts';
  import { routeStatus, domainWords } from '../arrives/canvas.ts';
  import { previewsOf } from '../../data/previews.ts';
  import { untrack } from 'svelte';
  import { words } from '../../data/refusal.ts';
  let { m }: { m: ServiceModel } = $props();
  const p = $derived(q());
  // this service's part of the one attention answer: '2 of the payments team's 21'
  const A = $derived(attention());
  const todo = $derived(todoOf(A, m.name));
  // the rail is the owning team's attention answer filtered to this service, the one query the team page reads (flow audit
  // C6): a viewer from another team sees the owners' findings too, never "Nothing to do" over a known problem
  let tin = $state<AttInput | null>(null);
  $effect(() => { void live.tick; const t = m.team; if (!t) { tin = null; return; } let gone = false; readInput({ scope: 'teams', teams: ownerKey(t) }, teamLabel([t]), m.key).then((i) => { if (!gone) tin = i; }, () => {}); return () => { gone = true; }; });
  const owners = $derived(tin ? attentionOf({ ...tin, acted: new Set(attStore.acted) }) : undefined);
  const enc = $derived(encodeURIComponent(m.name));
  // R16-11 (RC52): the tab is the address's path (#/services/<n>/history, /cost), the one form svcTabs writes
  const tab = $derived.by(() => { void p; const t = location.hash.split('?')[0].split('/')[3]; return t === 'history' || t === 'cost' ? t : 'overview'; });
  // Edit: the builder drawn here in place of the scene (?edit=1), for whoever may change the service
  const editing = $derived(p.get('edit') === '1' && tab === 'overview');
  // Add data opens its own flow, which reads the answer again (door: offered while it loads, RC85)
  const mayEdit = $derived(isDeclared(m) && door(may({ owner: m.team || '\u0000', verb: 'edit' })));
  // R10-08 (RC25, lane builder's door registry): the header's door reads the same answer: Change, or Propose a change
  const editD = $derived(isDeclared(m) ? editDoor(m.name, may({ owner: m.team || '\u0000', verb: 'edit' })) : null);
  // the verdict sentence and its one primary action: a promotion waiting for a person first, then the first Fix
  // R12-25 (RC63): the header's primary is the first of the ordered to-dos once the decisions are read (PageHeader headStep)
  const step = $derived(headStep(todo, { decideRead: !!A && (A.known.decide || !!A.viewOnly || frame.caps?.delivery !== true), fixOk: (x) => !!x.raw && !!fixLineOf(x.raw) }));
  const dec = $derived(todo.find((x) => x.group === 'decide'));
  const fixes = $derived(todo.filter((x) => x.group === 'fix' && x.raw && fixLineOf(x.raw)));
  const fix1 = $derived(fixes[0]);
  // then a change it rolls out now (an approved promotion on its way), with what the status says beside it
  const rolling = $derived(m.dlv?.rolling?.length ? `Rolling out to ${m.dlv.rolling.join(' and ')}.` : '');
  // a published version newer than every version that runs says so first, with what runs where beside it (cold test 2, B1)
  // (what runs where as Where it runs reads it: its Stages, else its targets)
  const runs = $derived(andList((ladderRows(m)?.rows ?? []).filter((r) => r.vers.length).map((r) => `${r.env} runs ${andList(r.vers)}`)));
  const undelivered = $derived(m.undelivered ? `${m.undelivered} is published, not delivered yet${runs ? `: ${runs}` : ''}.` : '');
  // what happens next (cold test 5 rule b): the one model the builder's publish result and Delivery read (nextOf), the
  // decision that delivers the published version, else the delivery still ahead of it
  const next = $derived(nextOf(A, m.name, m.undelivered ?? ''));
  // cold test 11 m1: a version published and not delivered is said once, in the header; its next step stands under Where it
  // runs (NextStep), and the drawing adds no third copy
  // All findings never repeats a finding the to do rail shows
  const rest = $derived.by(() => { const shown = new Set(todo.flatMap((x) => (x.finding ? [x.finding.pk] : []))); return m.problems.filter((x) => !shown.has(x.pk)); });
  // Uses: what it needs in one list, the offerings it claims and the services and external systems it calls; a claim's
  // provider is listed once, as the claim. OK, Problem or Can't tell, never fine for what Pacto cannot see.
  // dep: the dependency the row stands for (a claim's provider), the name the served service.uses rows carry
  type Use = { name: string; href: string; what: string; tone: string; word: string; claim?: boolean; dep?: string };
  // the machine strings fold under Details: each claim's pinned digest
  const pinned = $derived(m.claims.filter((c) => c.digest));
  // M11 (cold test 3): Data lists each database, cache or bucket with its backup; Uses lists everything else, once
  // cold test 13 B6: one read (storesOf, from catalog kind) sorts the blocks before either list draws: the Data section and
  // Uses never draw from a half read, so two loads of the same page show the same sections. null: still reading; 'unread':
  // Pacto could not read it (asked twice), and Uses then lists every block it claims
  let stores = $state<Store[] | 'unread' | null>(null);
  const readStores = (n: string) => storesOf(n).catch(() => storesOf(n)).then((r) => r ?? 'unread', () => 'unread' as const);
  $effect(() => { const n = m.name; stores = null; void readStores(n).then((r) => { if (n === m.name) stores = r; }); });
  const data = $derived(Array.isArray(stores) ? dataOfferings(stores) : new Set<string>());
  // U08: a data offering it claims with no configuration in the current revision is listed under Data too, never under Uses
  let dataClaimed = $state(new Set<string>());
  $effect(() => { const os = m.claims.map((c) => c.offering); void dataClaims(os).then((x) => (dataClaimed = x), () => {}); });
  const loose = $derived(Array.isArray(stores) ? m.claims.filter((c) => dataClaimed.has(c.offering) && !data.has(c.offering)) : []);
  // cold test 13 C5: its environments in ladder order, the order the header and the Data section list them in
  const order = $derived(ladderRows(m)?.rows.map((r) => r.env) ?? []);
  const dataSaid = $derived(dataSummary(Array.isArray(stores) ? stores : null, order));
  const uses = $derived.by<Use[]>(() => {
    const prov = new Set(m.claims.map((c) => c.provider));
    // a finding about the dependency (it names it as its provider) decides its mark whatever its range reads, with the
    // severity the strip's Dependencies fit reads (useTone, cold test 5 C6)
    const toneOf = (n: string, range = m.deps.find((d) => d.name === n)?.rangeStatus ?? '') => useTone(m.problems, n, range);
    // Can't tell always says why (cold test 2, B1): a version published and not delivered yet has no report, else the
    // provider reports nothing, or Pacto reads no version of the dependency to check its range against
    const claimWhy = m.undelivered ? `${m.undelivered} is not delivered yet, so nothing reports on it` : 'its provider reports nothing on it yet';
    // an attachment shows on its target (r4 C12): never a use of its own, its name beside what it attaches to
    const cl = m.claims.filter((c) => !data.has(c.offering) && !attOn.has(c.offering) && !loose.includes(c)).map((c): Use => { const rs = m.deps.find((d) => d.name === c.provider)?.rangeStatus, t = toneOf(c.provider, rs === 'out-of-range' ? rs : '') ?? [c.tone, c.word]; const w = attTo.get(c.offering); return { claim: true, dep: c.provider, name: c.offering, href: detailHref('off', c.offering), what: [claimSaid(c), c.compatibility && c.range !== 'out-of-range' ? `accepts ${c.compatibility}` : '', w?.length ? `with ${w.join(', ')}` : '', t[0] === 'unknown' ? claimWhy : ''].filter(Boolean).join(' · '), tone: t[0], word: t[1] }; });
    // a gateway a route goes through is a use too (#452 composable blocks: a route's gateway is a service reference); its
    // route row says more (where it serves and where people open it), so it is listed once, as the route
    const ds = m.deps.filter((d) => !d.offering && !prov.has(d.name) && !via.some((r) => r.gateway === d.name)).map((d): Use => { const t = toneOf(d.name) ?? ['unknown', "Can't tell"]; return { name: d.name, href: detailHref(d.ext ? 'ext' : 'svc', d.name), what: [d.ext ? 'external system' : '', d.compatibility ? `accepts ${d.compatibility}` : d.unresolved ? 'no service of that name' : '', t[0] === 'unknown' && !d.unresolved ? `Pacto reads no version of ${d.name} to check the range against` : ''].filter(Boolean).join(' · '), tone: t[0], word: t[1] }; });
    // r4 C11: a route says which of the service's environments it serves and where people open it, never a bare tick
    // cold test 10 C16: where the version that has the route runs, each environment's declared address and the interface in
    // words; a route of a version not delivered anywhere yet says so
    const runs = versionRunsIn(m, m.version);
    const rt = via.filter((r) => !ds.some((d) => d.name === r.gateway)).map((r): Use => { const what = r.iface ? `its ${r.iface} interface` : 'its traffic'; return { name: r.gateway, href: detailHref('svc', r.gateway), ...(m.undelivered && !runs.length ? { tone: 'wait', word: 'Not delivered', what: `routes ${what} through it once ${m.undelivered} is delivered${saidOf(r.route) ? `; even then: ${saidOf(r.route)}` : ''}` } : routeStatus(what, gwOf[r.gateway] ? { name: r.gateway, ...gwOf[r.gateway] } : undefined, runs, runs.map((env) => ({ env, host: addrOf(r.route, env)?.host ?? '' })), saidOf(r.route))) }; });
    return [...cl, ...ds, ...rt];
  });

  // cold test 14 M6: what it uses that is listed under Data instead, named beside the Uses count so the two add up to what
  // the drawing counts
  const dataNames = $derived(Array.isArray(stores) ? m.claims.filter((c) => data.has(c.offering) || loose.includes(c)).map((c) => c.offering) : []);
  const tf = $derived(p.get('tgf') || ''), tc = $derived(p.get('tgc') || '');
  // the targets list is the rows of the fact its facet counts (RC12): every target, those of one state, or those on one
  // cluster, paged on the server; the service detail only dresses a row it holds, and a row it does not hold says so
  const tKey = $derived(tf ? `service.targets${tf}` : tc ? 'service.targetsOn' : 'service.targets');
  const tAt = $derived(tc && !tf ? { object: `${m.name}@${tc}` } : { object: m.name });
  const tOf = $derived(new Map(m.targets.map((t) => [t.key, t] as const)));
  // the declared environments the current revision's detail dresses (lifetime, expiry, owner, status), by name
  const envOf = $derived(new Map((m.envs ?? []).map((e) => [e.name, e] as const)));
  // RC12: the By cluster options, the places and the observed environments are served facts over every target, each paged
  // (kit/FactList), never the service read's first page of them
  // where a target runs, in its words: its Stage when a Stage delivers its environment, else the environment it
  // reports, else (no source reports one) its namespace
  const placeOf = (t: ServiceModel['targets'][number]) => (t.env ? `${m.stages?.includes(t.env) ? 'Stage' : 'Environment'} ${t.env}` : `Namespace ${t.ns}`);
  // each place opens its Stage; with no Stage of it there, its (first) target
  // a served target row in the table's words: the model's dress of it, else its name and the words that open it
  const targetRowsOf = (rows: readonly FactRow[]) => rows.map(targetOfRow).map((tr): { _muted?: boolean; name: string; cluster: string; ns: string; comp: string } => { const t = tOf.get(tr.key); return t ? { name: t.name, cluster: t.cluster, ns: t.ns, comp: t.comp } : { name: tr.name, cluster: 'open it for where it runs', ns: '', comp: 'open it for its compliance' }; });
  const stageHref = (t: { env: string }) => (t.env && m.stages?.includes(t.env) ? `#/stages/${encodeURIComponent(m.name)}/${encodeURIComponent(t.env)}` : '');
  // a served placement or observed environment in the page's words: its environment's display name, its Stage's page when a
  // Stage delivers it, else its (first) target's
  const placeAt = (env: string, key: string) => { const e = envName(env); return { env: e, href: stageHref({ env: e }) || targetOfRow(key).href }; };
  // the service's cost row in each currency its OpenCost sources report; Unknown when no source reads it or no row names it
  const costRows = $derived.by(() => {
    const why = 'pods labelled pacto.trianalab.io/service=' + m.name, c = m.cost;
    const row = (c?.items ?? []).find((r) => !r.unknown && (r.key === m.key || keyName(r.key.replace(/^service:/, '')) === m.name));
    const am = row?.amounts ?? [];
    if (!am.length) return [[`Workloads of ${m.name}`, null, why]] as [string, number | null, string, string?, string?][];
    const srcOf = (cur: string) => (c?.sources ?? []).filter((x) => x.currencies?.includes(cur)).map((x) => x.id.replace(/^opencost:/, '')).join(' and ');
    return am.map((a) => [`Workloads of ${m.name}${am.length > 1 ? ' in ' + a.currency : ''}`, a.amount, why, a.currency, srcOf(a.currency)]) as [string, number | null, string, string?, string?][];
  });
  // every count of this page is served (pkg/facts service.*, over the service detail it renders): S(part) is its fact
  const so = $derived({ object: m.name });
  const S = (k: string) => fact(`service.${k}`, so);
  // a segment's number when Pacto knows it; none drawn while it is read or unknown (never a 0)
  const kn = (f: Fact) => (f.state === 'known' ? f.total : undefined);
  const sn = (k: string) => { const f = S(k); return !f ? '…' : f.state !== 'known' ? 'unknown' : String(f.total); };
  // one drill per cause: every gap opens the same story, so only the first gap's glyph carries it (two 24 px marks in a row overlap)
  const firstGap = $derived(m.completeness.find(([, s]) => s !== 'declared')?.[0]);
  // Change and Add resource open the one builder of this service (?edit=1): the page in its full-height edit mode, in
  // place of the overview, where Review and publish and Preview live (cold test 3 C1). Change and Try switch this page
  // into its edit mode, so they are buttons like More and Code beside them (r5 M4); a link leaves for another page
  const changeHref = $derived(builderHref({ svc: m.name }));
  const useHref = $derived(changeHref);
  // a shared gateway (a service that claims the gateway offering) says so and offers to route a service through it
  // and a service that routes through a gateway lists it under Uses, from the route configurations of its published
  // revision (cold test 2, B1); the gateway lists the route under Is called by (the served service.callers)
  // attTo: each target offering with the names of what attaches to it; attOn: the offerings that attach to another (r4 C12)
  let boxes = $state<NonNullable<Awaited<ReturnType<typeof boxesOf>>>>([]);
  let gw = $state(false), via = $state<RouteFacts[]>([]), attTo = $state(new Map<string, string[]>()), attOn = $state(new Set<string>());
  // each gateway's facts (where it runs, its base domains): the routes' status here, and a gateway's own base domain (r5 B4)
  let gwOf = $state<Record<string, GatewayFacts>>({});
  const readGw = (g: string) => { if (!gwOf[g]) void gatewayFacts(g).then((f) => { if (f) gwOf[g] = f; }); };
  $effect(() => { const n = m.name; gw = m.claims.some((c) => c.offering === 'gateway'); via = []; untrack(() => { if (gw) readGw(n); void boxesOf(n).then((c) => { if (n !== m.name) return; boxes = c ?? []; if (c?.some((x) => x.offering === 'gateway')) { gw = true; readGw(n); } ({ to: attTo, on: attOn } = attachmentsOf(c ?? [])); }); }); });
  // cold test 13 C12: its public addresses near the top, one per environment in ladder order, a link only where the
  // published version runs (nothing answers there before), else the version it waits for
  // cold test 14 B3 and C10: what the published version needs that Pacto does not make, from the one rule review and the
  // approve dialog read (data/prereq.ts); an address answers only where its gateway runs too
  // cold test 15 C1: the words follow the delivery state: a version that runs reads what fails now, never "before you deliver"
  // cold test 17 B2: the same loader the approve dialog and the decision page read (prereqsFor), read again on every write
  let prereqs = $state<Prereq[]>([]);
  // R15-fields: each route's served address per environment, whether it answers there and its one combined status
  let routes = $state<ServedRoute[]>([]);
  // R15-fields: which configurations are certificates is the server's (pkg/prereq CertificatesOf)
  let certNames = $state<string[]>([]);
  const saidOf = (route: string) => routes.find((x) => x.block === route)?.said ?? '';
  const addrOf = (route: string, env: string) => routes.find((x) => x.block === route)?.addresses.find((a) => a.env === env);
  // (a read that answers after the page left or moved on is dropped: on, never the page's props read after it unmounts)
  $effect(() => { const n = m.name, envs = [...order], delivered = !m.undelivered; let on = true; void live.tick; untrack(() => void readPrereqs(n, { envs, delivered }).then((x) => { if (!on) return; prereqs = x.findings; routes = x.routes; certNames = x.certificates; void routesOf(n, x.routes).then((r) => { if (on && n === m.name) { via = r ?? []; via.forEach((v) => readGw(v.gateway)); } }); }, () => {})); return () => { on = false; }; });
  // cold test 14 B3: a prerequisite still open is said in the verdict, so the page never reads OK over its warning
  // cold test 16 C1: compliant with a to-do still open reads "Compliant, 1 open to-do" in the verdict and on the runtime
  // mark, until the finding resolves (runtime evidence shows the change), never a plain OK
  // cold test 17 C3: the tile names the top finding, and the count is its own sentence, a control to the section
  const preSaid = $derived.by(() => { const o = openSaid(prereqs), top = openPrereqs(prereqs)[0]; return o && top ? `${m.status?.worst === 'ok' ? `Compliant, ${o}` : `${o[0].toUpperCase()}${o.slice(1)}`}: ${top.short}` : ''; });
  const preTodo = $derived(preSaid ? { text: `${preSaid}.`, to: 's-pre-h' } : undefined);
  // cold test 18 R18-42: an undelivered revision raises no runtime problem: nothing of it runs yet
  const status4 = $derived(m.status && preSaid && !m.undelivered && m.status.dims.runtime.s === 'ok' ? { ...m.status, dims: { ...m.status.dims, runtime: { s: 'warn' as const, r: preSaid } } } : m.status);
  // each part of the verdict is a sentence of its own, ended once, so two never run together
  const sentences = (xs: (string | undefined)[]) => xs.map((x) => (x ?? '').trim()).filter(Boolean).map((x) => (/[.!?:]$/.test(x) ? x : x + '.')).join(' ');
  const verdict = $derived(sentences(m.undelivered && next ? [undelivered] : [undelivered, ...(next ? [next.text] : rolling ? [rolling, m.status?.headline] : [m.status?.headline])]));
  // cold test 14 B3: each certificate's issued and reachable state once delivered: issued is its claim's phase, reachable is
  // issued with no prerequisite of the rule left open on it
  const certs = $derived(boxes.filter((b) => certNames.includes(b.name)).map((b) => {
    const ph = m.claims.find((c) => c.offering === b.offering)?.phase ?? '', open = openPrereqs(prereqs, b.name).length > 0;
    const [tone, word] = certWord(ph, open ? openPrereqs(prereqs, b.name).map((p) => p.short).join(', ') : '', m.undelivered ?? '');
    return { name: b.name, host: b.values.host, on: boxes.find((t) => t.uses.includes(b.name))?.name ?? m.name, tone, word };
  }));
  const addrs = $derived((ladderRows(m)?.rows ?? []).flatMap((r) => via.map((x) => ({ env: r.env, gw: x.gateway, host: addrOf(x.route, r.env)?.host ?? '', runs: r.vers.includes(m.version), gwRuns: addrOf(x.route, r.env)?.answers ?? false, said: addrOf(x.route, r.env)?.said ?? '' }))).filter((a) => a.host).map((a) => ({ ...a, live: a.runs && a.gwRuns })));
  // cold test 13 C16: its logs in each environment it runs in (ladder order), read in the page when the person picks one
  // (RC12) the environments are the served service.environmentsObserved rows, each with the namespace of a target there
  let logAt = $state<{ env: string; ns: string } | null>(null);
  // who calls it and what it uses are the served facts (pkg/facts service.callers, service.uses): the heading, the answer
  // and the list below draw the same rows (callerOfRow)
  const CF = $derived(fact('service.callers', { object: m.name }));
  // the table view's consumers: a page of the served callers (RC10), each with the state its row serves
  const callerRowsOf = (rows: readonly FactRow[]) => rows.map(callerOfRow).map(({ name, state }): { _muted?: boolean; name: string; state: string } => ({ name, state }));
  const UF = $derived(fact('service.uses', { object: m.name }));
  // RC12: the list under Uses is the served service.uses rows (each dependency once), the answer its figure counts; the
  // page's own reading of each (its claim, its range, its route) only dresses the row it names
  // RC12: each list under a figure is FactList over that figure's key (a page of its rows), dressed by the page's own reads
  const useOf = (k: FactRow): Use => { const { name } = svcKeyOfRow(k); return uses.find((u) => (u.dep ?? u.name) === name) ?? { name, href: detailHref('svc', name), what: 'open it for what it provides', tone: 'unknown', word: "Can't tell" }; };
  // a served finding row, drawn as the problem the page read for it (its fix and its owner), else in its own words
  const probOfRow = (r: FactRow): Problem => { const x = findingOfRow(r); return m.problems.find((p) => !!x.why && p.text.includes(x.why)) ?? m.problems.find((p) => p.v.name === x.name) ?? ({ v: { name: x.name, team: m.team }, pk: drillKey(x.name), text: x.why || x.name, sev: 'unknown', dim: '' } as Problem); };
  const SRC = $derived(fact('service.sources', so)), CAP = $derived(fact('service.capabilities', so)), LIM = $derived(fact('service.limitations', so));
  // cold test 14 C11: Route a service through this gateway picks the service in a dialog, then opens that service's own
  // builder (its page in edit mode, where it runs) with the route already added: never an empty builder of no service
  let routeDlg = $state<HTMLDialogElement>(), routeTo = $state(''), routeNames = $state<string[]>([]);
  const openRoute = () => { routeTo = ''; routeDlg?.showModal(); void serviceNames().then((x) => (routeNames = (x?.names ?? []).filter((n) => n !== m.name))); };
  const routeHref = (svc: string) => builderHref({ svc, through: m.name });
  // the previews this tab runs of it (cold test 1, B10): listed under Where it runs, each reopening the builder on it
  let pvs = $state<Awaited<ReturnType<typeof previewsOf>>>([]);
  $effect(() => { const n = m.name; untrack(() => void previewsOf(n, Date.now(), m.version).then((x) => { if (n === m.name) pvs = x; })); });
  // V29b, R18-46 (RC17): Change publishes; its option Try a change first runs it in a temporary environment before you
  // publish, said apart so the two never read as one action. It sits beside Change; once a preview of it runs, the button is that preview's status (C10). Cold test 15
  // C10: its label says a change comes first, since the builder tries a change, never the service as it is
  const pv0 = $derived(pvs[0]);
  const tryHref = $derived(builderHref(pv0 ? { svc: m.name, preview: pv0.environment } : { svc: m.name, try: '1' }));
  const dels = $derived(svcDelItems(m.name, m.version, CF.state === 'known' ? CF.total : null, m.claims.map((c) => ({ offering: c.offering, dep: c.provider })), undefined, m.revisions));
  const answer = $derived(`${factSaid(CF)}${m.hiddenConsumers ? ` (${m.hiddenConsumers} more hidden by your permissions)` : ''}, ${factSaid(S('dependencies'))}. ${m.status?.wd ? `${m.status.headline}. Select ✕ or ▲ for the cause.` : 'Every dimension checks out.'}`);
</script>

<!-- the same scene in its Edit mode (#452 item 15, cold test 3 C1): the whole page, what it uses, what calls it and what it calls -->
{#if editing}<ServiceBuilder svc={m.name} embedded />
{:else}
<Crumb parts={tab === 'overview' ? [[m.name]] : [[m.name, `#/services/${enc}`], [tab === 'history' ? 'History' : 'Cost']]} />
<PageHeader title={m.name} bdi asOf={m.meta.asOf} code={m.code} {verdict} todo={preTodo} owner={m.team || undefined} {dels} delOwner={m.team || undefined} tabs={svcTabs(m.name, tab)}>{#snippet sub()}{#if gw}<span class="chip" data-svc-gw="1" title="Other services route their traffic through {m.name}">shared gateway</span> · {#if gwOf[m.name]?.domains && domainWords(gwOf[m.name].domains!)}<span data-svc-basedomain>{domainWords(gwOf[m.name].domains!)}</span> · {/if}{/if}{#if m.contacts.length}<ContactLinks links={m.contacts.map(contactLink)} /> · {/if}{#if m.domain}domain <a href={detailHref('dom', m.domain)}>{m.domain}</a>{:else}{domainName()}{/if}{#if dataSaid} · <button type="button" class="linkb" data-svc-datasum={dataSaid.tone} title="Open its Data section" onclick={() => document.getElementById('s-data-h')?.scrollIntoView({ block: 'start' })}><span class="g g-{dataSaid.tone}" aria-hidden="true">{toneGlyph(dataSaid.tone)}</span> data: {dataSaid.text}</button>{/if}{/snippet}{#snippet actions()}{#if m.template}<Act action={ownWant('request', `a new service from ${m.name}`)} class="btn primary" href={builderHref({ gp: m.name }, `service:${m.name}`)} data-svc-usetmpl="1" title="Start a new service from {m.name} in Build a service">Use this template</Act>{/if}{#if gw}<Act action={ownWant('request', `a route through ${m.name}`)} class="btn" data-svc-through="1" title="Pick a service, then its builder opens with the route through {m.name} added" onclick={openRoute}>Route a service through this gateway</Act><dialog class="svc-route" bind:this={routeDlg} aria-labelledby="svc-route-h" data-svc-route><h2 id="svc-route-h" class="h4">Route a service through {m.name}</h2><p class="more">Pick the service whose traffic {m.name} receives. Its builder opens with the route added; nothing changes until you review and publish it.</p><form method="dialog" onsubmit={(e) => { e.preventDefault(); document.querySelector<HTMLElement>('[data-svc-routego]')?.click(); }}><label class="cb-f">The service to route <input list="svc-route-names" placeholder="Type its name" data-svc-route-pick bind:value={routeTo} /></label><datalist id="svc-route-names">{#each routeNames as n (n)}<option value={n}></option>{/each}</datalist><p class="actions"><Act action={ownWant('request', `a route through ${m.name}`)} class="btn primary" data-svc-routego href={routeNames.includes(routeTo.trim()) ? routeHref(routeTo.trim()) : ''} why={routeNames.includes(routeTo.trim()) ? '' : 'Pick a service first.'} onclick={() => routeDlg?.close()}>{routeNames.includes(routeTo.trim()) ? `Route ${routeTo.trim()} through ${m.name}` : 'Pick a service first'}</Act> <button type="button" class="btn" onclick={() => routeDlg?.close()}>Cancel</button></p></form></dialog>{/if}{#if editD}<Act action={{ owner: m.team || '\u0000', verb: 'request', what: `a change to ${m.name}` }} class={`btn${dec || fix1?.raw ? '' : ' primary'}`} onclick={() => (location.hash = editD!.href)} data-href={editD.href} data-svc-edit="1" data-svc-change="1" title={editD.label === 'Change' ? 'Add a database, a backup or a route, connect it to other services, try it in a preview and publish it' : `Draw your change: it goes to team ${m.team} as a draft they review`}>{editD.label}</Act><Act action={{ owner: m.team || '\u0000', verb: 'request', what: `a temporary environment of ${m.name}` }} class="btn" onclick={() => (location.hash = tryHref)} data-href={tryHref} data-svc-try="1" data-svc-preview={pv0?.environment} title={pv0 ? 'Open the builder on the temporary environment that runs your change' : 'Open the builder: make a change and run it in a temporary environment before you publish it'}>{pv0 ? `Temporary environment ${previewSaid(pv0)}` : 'Try a change first'}</Act>{/if}{/snippet}{#snippet primary()}{#if dec?.acts[0]}<Act action={{ act: dec.acts[0][0], ref: objRef('service', m.name) }} class="btn primary" data-href={dec.href} data-svc-decide>{decLabel(dec)}</Act>{:else if dec}<a class="btn" href={dec.href} data-href={dec.href} data-svc-decide>Open the decision</a>{:else if step === undefined}{:else if fixes.length > 1}<a class="btn primary" href="#svc-todo" data-svc-fixes={fixes.length}>See what to fix</a>{:else if fix1?.raw}<FixFlow it={fix1.raw} />{/if}{/snippet}{#snippet more()}{#if mayEdit}<OwnerEdit name={m.name} team={m.team} contacts={m.contacts} truncated={m.contactsTruncated} summary={m.summary} domain={m.domain ?? ''} menu />{/if}{#if m.version}<a class="ovm-i" href="#/services/{enc}/contract">View file</a>{/if}{/snippet}</PageHeader>
{#if tab === 'overview'}
<Strip4 name={m.name} status={status4} headline={false} />
<PendingDrafts kind="service" name={m.name} />
<SvcLadder {m} title="Where it runs" todos={Object.fromEntries(versionRunsIn(m, m.version).flatMap((e) => { const o = openSaid(prereqs.filter((p) => !p.envs?.length || p.envs.includes(e))); return o ? [[e, o]] : []; }))} />
<!-- cold test 12 C12, 13 B6: the Data section always sits here, near the top beside where it runs, whatever it holds and
     however the reads land, so it never moves between loads -->
<!-- cold test 14 C10: a shared gateway holding no data shows no data empty state -->
{#if !(gw && Array.isArray(stores) && !stores.length)}<DataStores svc={m.name} team={m.team ?? ''} add={mayEdit} given={stores} {order} claimed={loose} />{/if}
{#if addrs.length}<section class="sec" aria-labelledby="s-addr-h" data-svc-addr><h2 class="h4" id="s-addr-h">Public address</h2><ul class="rows">{#each addrs as a (a.env + a.host)}<li data-svc-addr-env={a.env}><span class="t1">In {a.env}</span><span class="s">{#if a.live}<a href="https://{a.host}/" rel="noopener noreferrer" target="_blank" data-svc-addr-link>https://{a.host}/</a>{:else}<span class="mono">https://{a.host}/</span> {!a.gwRuns ? a.said || 'Pacto has not read whether it answers yet' : `answers once ${m.name} ${m.version} reaches ${a.env}`}{/if}</span></li>{/each}</ul></section>{/if}
{#if certs.length}<section class="sec" aria-labelledby="s-cert-h" data-svc-certs><h2 class="h4" id="s-cert-h">Certificates</h2><ul class="rows">{#each certs as x (x.name)}<li data-svc-cert={x.name}><span class="t1">{x.name}</span><span class="r"><Sw status={x.tone} word={x.word} /></span><span class="s">for <code class="mono">{x.host}</code> on {x.on}</span></li>{/each}</ul></section>{/if}
{#if prereqs.length}<section class="sec" aria-labelledby="s-pre-h" data-svc-prereqs={prereqs.length}><h2 class="h4" id="s-pre-h" tabindex="-1">Needs something Pacto does not make</h2><Prereqs ps={prereqs} /></section>{/if}
{#if m.undelivered && next}<NextStep n={next} here="#/services/{enc}" />{/if}
<div id="svc-todo"></div><TodoRail model={owners} probs={m.problems} of={{ name: m.name, scope: { service: m.name }, keep: (x) => x.svc === m.name }}>{#snippet drawing()}<div id="svc-map"><Fig cls="fig-fleet" question="What is around {m.name}, and does every version fit?" {answer}><FleetMap svc={m} scope={scopeQuery()} /></Fig></div>{/snippet}</TodoRail>
<SendsHere svc={m.name} sends={m.sendsHere} />
<!-- V07 (RC06): the one versions list, under the to-do rail and its drawing so 'Is it OK?' and Data stay above the fold (#600 M16 phase 7, cold test 12 C12) -->
<Versions of={m.name} more={`#/services/${enc}/contract`} />
<div class="grid g2 svc-uses">
  <section class="sec" id="svc-infra" aria-labelledby="s-uses-h"><h2 class="h4" id="s-uses-h">Uses <span class="more"><span {...figAttrs('service.uses', m.name)}><FactFig f={UF} bare /></span>{dataNames.length ? `, plus ${andList(dataNames)} under Data` : ''}</span>{#if mayEdit}{' '}<Act action={{ owner: m.team || '\u0000', verb: 'request', what: `a dependency of ${m.name}` }} class="linkb" href={useHref} data-svc-addres="1" title="Add a service it calls, a certificate or a route to {m.name} in its builder">Add a dependency</Act>{/if}</h2>{#if stores === null}<Waiting say="Reading what {m.name} uses…" data-svc-uses-reading="" />{:else}<FactList k="service.uses" at={{ object: m.name }} page="sup" label="what {m.name} uses">{#snippet row(k)}{@const u = useOf(k)}<li data-claim={u.claim ? '' : undefined}><a class="t1" href={u.href}>{u.name}</a><span class="r"><Sw status={u.tone} word={u.word} /></span>{#if u.what}<span class="s">{u.what}</span>{/if}</li>{/snippet}{#snippet none()}<p class="more">{m.name} uses no other service or offering.</p>{/snippet}</FactList>{/if}{#if pinned.length}<h3 class="h4 more">Pinned digests</h3><Fold title="Details" summary="the digest each claim is pinned to"><dl class="kvg">{#each pinned as c (c.offering + c.provider)}<dt>{c.offering}</dt><dd><Identifier full={c.digest!} /></dd>{/each}</dl></Fold>{/if}</section>
  <section class="sec" aria-labelledby="s-by-h"><h2 class="h4" id="s-by-h">Is called by <span class="more"><span {...figAttrs('service.callers', m.name)}><FactFig f={CF} bare /></span>{m.hiddenConsumers ? ` and ${m.hiddenConsumers} hidden by your permissions` : ''}</span></h2><FactList k="service.callers" at={{ object: m.name }} per={8} page="scp" label="the services that call {m.name}">{#snippet list(rows)}<p class="svc-by">{#each rows.map(callerOfRow) as c, i (c.name)}{i ? ' · ' : ''}<a href={detailHref('svc', c.name)} data-svc-caller={c.name}>{c.name}</a>{#if c.how}{' '}<span class="more">({c.how})</span>{/if}{/each}</p><p class="more"><a href="#svc-map" data-svc-seemap>See them in the drawing</a></p>{/snippet}{#snippet none()}<p class="more">No service calls {m.name}.</p>{/snippet}</FactList></section>
</div>
{#if ((O) => O.state === 'known' && O.total > 0)(S('environmentsObserved'))}<section class="sec" aria-labelledby="s-logs-h" data-svc-logs><h2 class="h4" id="s-logs-h">Logs</h2><p class="more">Read the newest lines {m.name} writes in</p><FactList k="service.environmentsObserved" at={so} per={12} page="lgp" label="the environments {m.name} runs in" tag="div" cls="chips">{#snippet row(r)}{@const o = observedOfRow(r)}{@const e = envName(o.env)}<button type="button" class="linkb" aria-pressed={logAt?.env === e} data-svc-logs-env={e} onclick={() => (logAt = logAt?.env === e ? null : { env: e, ns: o.ns })}>{e}</button>{/snippet}</FactList>{#if logAt}<LogView ns={logAt.ns} svc={m.name} />{/if}</section>{/if}
<Fold id="s-more" title="More details" summary="findings, targets, environments, security, runtime, completeness, evidence and limits">
  {#if m.summary}<p class="lede">{m.summary}</p>{/if}
  <Wins W={m.wins} id="svc" max={3} of={m.name} />
  <section class="sec needs" aria-labelledby="s-needs"><h2 id="s-needs" class="h4">All findings <span class="more"><span {...figAttrs('findings.open', m.name)}><FactFig f={fact('findings.open', { service: m.name })} bare /></span></span></h2>{#if rest.length}<div class="ap-allrow"><ApAll spec={promptOf(fixAllSpec('service ' + m.name, rest))} /></div>{/if}<FactList k="findings.open" at={{ service: m.name }} per={7} page="sfp" label="Findings of {m.name}">{#snippet list(rows)}<ProbRows list={rows.map(probOfRow)} opts={{ link: false, label: 'Findings of ' + m.name, max: 7 }} />{/snippet}{#snippet none()}<Calm>Every dimension checks out: no finding.</Calm>{/snippet}</FactList></section>
  <div class="hchips">{#if m.origin}<a class="chipl" href="#/golden-paths/{encodeURIComponent(m.origin.path)}" title={m.origin.digest ? `Pinned to ${m.origin.digest}` : undefined}>created from {m.origin.path} {m.origin.revision}</a>{/if}{#if m.offering}<a class="chipl" href={detailHref('off', m.offering)}>provides offering {m.offering}</a>{/if}{#if m.obsUrl}<a class="chipl" href={m.obsUrl} rel="noopener" title="Runtime details live in your observability tool; Pacto checks conformance to the contract">Runtime details in {new URL(m.obsUrl).host}</a>{/if}</div>
  {#if m.origin?.behind}<div class="callout info gp-behind"><p>Behind its golden path {m.origin.path} ({m.origin.revision} → {m.origin.behind.newest}). Upgrading is your choice: nothing fails while it waits.</p><Cli s={m.origin.behind.upgrade} /></div>{/if}
  <div class="folds">
    <Fold id="s-where" title="Targets" summary="where it runs and whether each target matches its contract">
      {#each m.ladders ?? [] as lad (lad.id)}<LadLine {lad} />{/each}
      {#if m.stages?.length}<p>{#each m.stages as e, i (e)}{i ? ' · ' : ''}<a href="#/stages/{encodeURIComponent(m.name)}/{encodeURIComponent(e)}">{i ? e : `${e} Stage history: what ran when`}</a>{/each}</p>{/if}
      {#if m.budgets && m.budgets.read !== 'not-read'}<p class="rowlab">{gateName('waves')} <span class="more">the error budget, as Pacto observed it{m.budgets.read !== 'read' ? `; ${m.budgets.read}: ${m.budgets.reason || 'some Stages could not be read'}, so a missing Stage is unknown` : ''}</span></p>{#if m.budgets.items?.length}<ul class="rows svc-budget">{#each m.budgets.items as b (b.stage)}<li><a class="t1" href="#/stages/{encodeURIComponent(m.name)}/{encodeURIComponent(b.environment)}">{b.environment}</a><span class="r" title={b.query ? `${b.source || b.sourceType || 'a source'}: ${b.query}` : undefined}>{#if b.completeness === 'complete' && b.remaining != null}<Sw status={b.remaining < 0 ? 'err' : b.remaining < 20 ? 'warn' : 'ok'} word={b.remaining < 0 ? `overspent by ${-b.remaining}%` : `${b.remaining}% left`} />{:else}<Sw status="unknown" word="Unknown" />{/if}</span><span class="s">{b.completeness === 'complete' ? `${b.source || b.sourceType || 'a source'}${b.asOf ? `, as of ${asOfText(b.asOf)}` : ''}` : b.why || 'no source answered'}</span></li>{/each}</ul>{:else if m.budgets.read === 'read'}<p class="more">No Stage of {m.name} reads an error budget.</p>{/if}{/if}
      <p class="rowlab">By Stage and cluster</p><FactList k="service.placements" at={so} per={12} page="tpp" label="where the targets of {m.name} run" tag="div" cls="agg">{#snippet row(r)}{@const g = placementOfRow(r)}{@const at = placeAt(g.env, g.key)}<a class="aggb" href={at.href}>{g.env ? `${m.stages?.includes(at.env) ? 'Stage' : 'Environment'} ${at.env}` : `Namespace ${g.ns}`} on cluster {g.cluster} <b>{g.n ?? 'unknown'}</b> {#each (['NonCompliant', 'Warning', 'Unknown'] as const).filter((c) => g.c[c] !== 0) as c (c)}<span class="g g-{TT(c)}">{glyphOf(TT(c))}</span>{g.c[c] ?? 'unknown'} {/each}</a>{/snippet}</FactList>
      <div class="tfacets"><p class="rowlab">By state</p><Fsegs key="tgf" clear={['tgc']} opts={[['NonCompliant', '✕ not compliant', kn(S('targetsNonCompliant'))], ['Warning', '▲ warnings', kn(S('targetsWarning'))], ['Unknown', '? unknown', kn(S('targetsUnknown'))]]} />
      <p class="rowlab">By cluster</p><FactList k="service.clusters" at={so} per={8} page="tcp" label="the clusters the targets of {m.name} run on" tag="div" cls="">{#snippet list(rows)}<Fsegs key="tgc" clear={['tgf']} opts={rows.map(rowText).map((c): [string, string, number | undefined] => [c, c, kn(fact('service.targetsOn', { object: `${m.name}@${c}` }))])} />{/snippet}</FactList></div>
      <FactList k={tKey} at={tAt} per={12} page="tgp" label="targets" cls="plist">{#snippet row(k)}{@const tr = targetOfRow(k)}{@const t = tOf.get(tr.key)}{#if !t}<li data-target-undressed={tr.key}><span class="k"><a href={tr.href} title={tr.key}>{tr.name}</a></span><span class="sub">open it for where it runs and whether it matches its contract</span></li>{:else}<li><span class="k"><a href={tr.href} title={t.key}>{t.name}</a></span><span>{#if stageHref(t)}<a href={stageHref(t)}>{placeOf(t)}</a>{:else}{placeOf(t)}{/if} on {t.cluster}</span><span><Sw status={TT(t.comp)} word={complianceWord(t.comp)} /></span><span>{#if t.match === 'exact'}{t.version || 'a version you cannot see'} · exact <Term k="digest" text="digest" /> match{:else if t.match}{t.version || 'a version you cannot see'} · matched by tag, not by digest{:else}no revision linked{/if}</span><span class="sub">{t.findings ? `${plural(t.findings, 'finding')}: ${t.first}` : 'no finding'}</span></li>{/if}{/snippet}{#snippet none()}<Calm>No target of {m.name} matches this filter.</Calm>{/snippet}</FactList>
    </Fold>
    {#if m.envs || ((T0) => T0.state === 'known' && T0.total > 0)(S('environmentsObserved'))}<Fold id="s-envs" title="Environments" summary="where it runs and the environments its contract declares">
      <p class="rowlab">Observed <span class="more">where its targets run</span></p><FactList k="service.environmentsObserved" at={so} per={12} page="obsp" label="the environments the targets of {m.name} report" tag="div" cls="chips">{#snippet row(r)}{@const o = observedOfRow(r)}{@const at = placeAt(o.env, o.key)}<a class="chipl" href={at.href} title="{at.env}: {stageHref(at) ? 'open its Stage' : 'no Stage delivers it; open its target'}"><Sw status={TT(o.comp)} word={at.env} /></a>{/snippet}{#snippet none()}<p class="more">No target of {m.name} reports an environment.</p>{/snippet}</FactList>
      {#if m.envs}<p class="rowlab">Declared <span class="more">in the contract</span></p><div class="agg"><span class="aggb">persistent <b><FactFig f={S('environmentsPersistent')} bare /></b></span><span class="aggb">temporary <b><FactFig f={S('environmentsTemporary')} bare /></b></span><span class="aggb"><span class="g g-warn">▲</span> expired <b><FactFig f={S('environmentsExpired')} bare /></b></span></div><FactList k="service.environmentsDeclared" at={so} per={8} page="senvp" label="the environments {m.name} declares" tag="div" cls="chips">{#snippet row(r)}{@const n = rowText(r)}{@const e = envOf.get(n)}<a class="chipl" href={withQ(`#/services/${encodeURIComponent(m.name)}/contract`, { env: n, envf: '', envp: '' })} title={e ? `${n} · ${e.lifetime}${e.expires ? ' · expires ' + e.expires : ''} · owner ${e.owner.team || 'none'}` : `${n}: open the contract for its lifetime and owner`}><Sw status={e ? (e.expired ? 'warn' : e.status) : 'unknown'} word={clip(n, 26)} /></a>{/snippet}{#snippet none()}<p class="more">The current contract declares no environment.</p>{/snippet}</FactList>{:else}<p class="more"><Sw status="unknown" word="unknown" /> Pacto could not read the current revision, so the environments it declares are unknown.</p>{/if}
    </Fold>{/if}
    <SecSection name={m.name} sbom={m.sbom} sec={m.security} />
    <Fold id="s-rt" title="Observed runtime" summary="{m.workload || 'no workload'} declared · {m.observed ? m.observed.tkind || 'workload' : 'nothing'} observed"><dl class="kvg"><dt>workload</dt><dd>{m.workload || 'not declared'} <span class="more">declared</span>{#if m.observed}{' · '}{m.observed.tkind || 'unknown kind'} <span class="more">observed</span>{/if}</dd>{#if m.observed}{#each m.observed.runtime as r (r.key)}<dt>{r.key}{#if r.key === 'image'}{' '}<Pmk prov="observed" />{/if}</dt><dd>{#if r.key === 'image'}<Identifier full={r.value} shown={r.value.length > 48 ? r.value.slice(0, 48) + '…' : r.value} />{:else}{r.value}{/if}</dd>{/each}<dt>observed</dt><dd>{asOfText(m.observed.evidenceAt)}{m.observed.source ? ` by ${m.observed.source}` : ''} on <a href="#/targets/{m.observed.key.split('/').map(encodeURIComponent).join('/')}">{m.observed.name}</a></dd>{:else}<dt>observed</dt><dd><Sw status="unknown" word="unknown" /> no target of {m.name} reports what it runs</dd>{/if}</dl></Fold>
    <Fold id="s-comp" title="Contract completeness" summary="which sections its contract declares">
      <p><a href="#/services/{encodeURIComponent(m.name)}/contract">Open the contract</a></p><div class="ringwrap"><ul class="rlist">{#each m.completeness as [k, s] (k)}<li><span class="g g-{toneOf('completeness.section', s)}" data-drill={k === firstGap ? `gap:${m.name}` : undefined}>{glyphOf(toneOf('completeness.section', s))}</span>{k} <span class="more">{s}</span></li>{/each}</ul></div>
    </Fold>
    <Fold id="s-ev" title="Evidence" summary="{factSaid(SRC)} · {factSaid(CAP)}">
      <h3 class="h4">Sources <span class="more"><FactFig f={SRC} bare /></span></h3><FactList k="service.sources" at={so} page="ssrp" label="the sources that report {m.name}" tag="div" cls="chips">{#snippet row(r)}{@const k = rowText(r)}{@const s = m.sources.find((x) => x.key === k) ?? { key: k, label: k, status: 'unknown' }}<a class="chipl" href={detailHref('src', s.key)} data-ent="src:{s.key}"><span class="g g-{sourceTone(s.status)}">{glyphOf(sourceTone(s.status))}</span>{s.label}</a>{/snippet}</FactList><h3 class="h4">Capabilities <span class="more"><FactFig f={CAP} bare /></span></h3><FactList k="service.capabilities" at={so} page="scap" label="the capabilities of {m.name}" tag="div" cls="chips">{#snippet row(c)}<span class="chipl">{c}</span>{/snippet}</FactList>
    </Fold>
    <Fold id="s-lim" title="What Pacto cannot see" summary={factSaid(LIM)}>
      <FactList k="service.limitations" at={so} page="slp" label="what Pacto cannot see of {m.name}">{#snippet row(r)}{@const c = keyedRow(r)}{@const l = m.limitations.find((y) => y.code === c.key && y.message === c.rest)}<li data-code={c.key}><span class="t1">{words(c.key)}</span><span class="more">{l ? l.source : 'source not listed here'}</span><span class="s">{c.rest}</span></li>{/snippet}{#snippet none()}<ul class="rows"><li class="more">No source names a limitation for {m.name}: what Pacto reads of it, it reads in full.</li></ul>{/snippet}</FactList>
    </Fold>
  </div>
  <Tv><FactList k="service.targets" at={so} per={50} page="tgtp" label="the targets of {m.name}" tag="div">{#snippet list(rows)}<Table cols={[{ l: 'Target', w: '40%', v: (t) => t.name }, { l: 'Cluster', w: '20%', v: (t) => t.cluster }, { l: 'Namespace', w: '20%', v: (t) => t.ns }, { l: 'Compliance', w: '20%', v: (t) => t.comp }]} rows={targetRowsOf(rows)} label="Targets" />{/snippet}</FactList><FactList k="service.callers" at={{ object: m.name }} per={50} page="cpage" label="the services that call {m.name}" tag="div">{#snippet list(rows)}<Table cols={[{ l: 'Consumer', w: '50%', v: (c) => c.name }, { l: 'State', w: '50%', v: (c) => toneWord(c.state) }]} rows={callerRowsOf(rows)} label="Consumers" />{/snippet}</FactList></Tv>
</Fold>
{:else if tab === 'history'}
<Metrics service={m.name} label={m.name} />
<AuditSection {...m.aud} ref="service/{m.name}" />
<SvcChangeLog svc={m} kind={p.get('chg') || ''} />
{:else}
<CostSection scope={m.name} asOf={m.cost?.meta?.asOf || m.meta.asOf} rows={costRows} unknownWhy={(m.cost?.sources ?? []).length ? '' : 'Every figure stays Unknown until Pacto reads an OpenCost source; Pacto never estimates one.'} />
{/if}
{/if}

<style>
  .svc-route input { inline-size: 100%; }
</style>
