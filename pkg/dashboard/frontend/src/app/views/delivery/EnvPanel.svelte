<script lang="ts">
  import { atHomeOf } from '../../data/facts.registry.ts';
  import { FieldCheck, ruleCheck, type PlanCheck } from '../../kit/fieldCheck.svelte.ts';
  import type { FactRow } from '../../data/fact.svelte.ts';
  import FactList from '../../kit/FactList.svelte';
  import { decisionOfRow, rowText, stageOfRow } from '../../data/factRows.ts';
  import FactFig, { factAttrs } from '../../kit/FactFig.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { possessive } from '../../kit/words.ts';
  import Calm from '../../kit/Calm.svelte';
  import Act from '../../kit/Act.svelte';
  // the Stage's operations in words, from the one Stage operation list (V13, RC11)
  import { STAGE_OPS_SAID as STAGE_OPS } from '../../data/delivery.ts';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  // R12-29 (RC32): the page's one Showing state (the address's show=, kit/scope.ts) scopes every fact this panel reads, so
  // its headings and rows are the services the page shows (pkg/facts environment.* take the team)
  import { homeScope as shownSc } from '../../data/shell/home.ts';
  // One environment, seen and edited in one place (#600 M15i). Path to production's stations, Delivery's map,
  // its temporary-environments chip and a service's ladder rungs all open this panel; first only picks which part opens
  // first (the definition in Build, the live state elsewhere). The gates on the way in stay in sight above both. The
  // definition is its name, the ladders it is on and what it promotes from, where it runs and its placements: each edit
  // goes into the shared ladder draft that Build's unsaved changes bar plans and publishes (pacto block plan
  // ladder/platform-map). Creating one is its create mode, EnvCreate. The live part is the changes in it, its Stages (each opens its Stage, where its Operations are),
  // its targets and its Audit log. Placements and limits are draft edits too (#600 M15l): nothing here publishes on its
  // own. The temporary environments are one section: each with its owner and expiry, and the platform map's cap on them;
  // Renew, Expire and Delete each plan an edit of the owning service's contract in the dialog every delete opens (#600 M15p).
  import type { Snippet } from 'svelte';
  import StepGates from './StepGates.svelte';
  import { byGroup } from '../../data/delivery.ts';
  import TokChip from './TokChip.svelte';
  import DlvItem from './DlvItem.svelte';
  import EnvGrid from './EnvGrid.svelte';
  import GateDialog from './GateDialog.svelte';
  import EnvCreate from './EnvCreate.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import { tempEnvItems } from '../../kit/del.ts';
  import { envSummary, mFHref, PATH_HREF, type MapX } from './delivery.ts';
  import { gatesOfStep } from '../../data/delivery.ts';
  import { plural, localStamp } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { MAP_WORDS, unread } from '../../kit/vocab.ts';
  import { openDialog, toast, nav } from '../../ui.svelte.ts';
  // a preview is discarded from Delivery too, by its id alone (cold test 6, B4): the builder's own discard path
  import { discardHeld } from '../../data/previews.ts';
  import { refusalOf } from '../../data/errors.ts';
  import Refusal from '../../kit/Refusal.svelte';
  // held in the one 10 s Undo window, as the builder's Discard (data/previews.ts discardHeld, cold test 11 m9)
  const discardTmp = (env: string, team: string) => discardHeld(env, [], '', { done: () => { toast(`Temporary environment ${env} discarded: nothing runs there now.`); window.dispatchEvent(new Event('pacto:refresh')); }, fail: (e) => toast(refusalOf(e).message) }, team);
  import { readMap, readClusterNames, readClusterLabels, readEnvOfferings, selMatch, edLoad, edSave, edGraph, edRenameEnv, edRunsOn, edRetireEnv, edDeleteEnv, edPlace, edUnplace, edLimit, edMaxLifetime, limitOf, limitWords, plcName, type EdDraft, type LimKey, type PlatformMap } from '../../data/delivery.ts';
  import type { ClusterLabels, Gate, Rung, Target, Temp, Tok } from '../../data/api/delivery.ts';

  type Props = {
    id: string; X?: MapX | null; map?: PlatformMap; draft?: EdDraft | null; temp?: Temp[]; first?: 'definition' | 'live'; card?: boolean;
    ongate?: (g: Gate, r: Rung, from: string) => void; ontok?: (t: Tok) => void; onedit?: (x: EdDraft) => void; more?: Snippet<[Rung]>;
    // ro: read-only (Delivery, a service or a Stage page): no field, removal or review; the edit is Build's
    // (a preview's Discard stays: it ends the person's own try, edits nothing of the map; cold test 6, B4)
    ro?: boolean;
  };
  let { id, X = null, map, draft = null, temp = [], first = 'live', card = false, ongate, ontok, onedit, more, ro = false }: Props = $props();
  // Delivery is the home of its Stages' counts; the same panel on Build's map names them with no number (one figure, one place)
  const dlvHome = $derived((void nav.hash, atHomeOf('delivery.stages', location.hash || '#/')));

  // the platform map: the host's, else read here (a service page or Delivery has none of its own)
  let read = $state<PlatformMap>();
  $effect(() => { if (map === undefined && !read) void readMap().then((m) => (read = m)); });
  const M = $derived(map ?? read);
  // the draft: the host's when it owns one (Build), else the tab's shared draft
  let own = $state<EdDraft | null>(null);
  $effect.pre(() => { if (M && !draft && !own) own = edLoad(M); });
  const D = $derived(ro ? null : draft ?? own);
  // read-only, the published map itself (never the tab's draft)
  const G = $derived(M && D ? edGraph(M, D) : ro && M ? { rungs: M.rungs, ladders: M.ladders } : null);
  // the live part reads Delivery's map; with none, the changes in the environment are unknown, never none
  const L = $derived<MapX | null>(X ?? (G ? { rungs: G.rungs, ladders: G.ladders, gateHolds: M?.gateHolds, toks: [] } : null));
  const r = $derived(L?.rungs.find((x) => x.id === id || x.name === id) ?? G?.rungs.find((x) => x.id === id || x.name === id));
  const pub = $derived(r ? M?.rungs.find((x) => x.id === r.id) : undefined);
  const e = $derived(r ? D?.envs.find((x) => x.id === r.id) : undefined);
  const k = $derived(r && X ? X.rungs.findIndex((x) => x.id === r.id) : -1);
  const toks = $derived(k >= 0 && X ? X.toks.filter((t) => t.k === k) : []);
  // RC12: the changes listed under Changes here are the served delivery.envChanges rows ('<ns>/<name> <service> <version>
  // <environment>'), the answer its figure counts; the map's token only dresses the row it names
  const EC = $derived(r ? fact('delivery.envChanges', { ...shownSc(), object: r.id }) : null);
  // RC12: the changes here are a page of the served delivery.envChanges rows (kit/FactList), each a token the map holds or its words
  const ecOf = (rows: readonly FactRow[]) => rows.map((r) => { const d = decisionOfRow(r); return { row: d.key, said: `${d.svc} ${d.ver}`.trim(), t: toks.find((t) => t.ns === d.ns && t.name === d.name) }; });
  const nm = (u: string) => G?.rungs.find((x) => x.id === u)?.name ?? L?.rungs.find((x) => x.id === u)?.name ?? u;

  // every edit goes into the draft as the person made it; the draft edits judge nothing (R15-forms, RC05)
  function edit(fn: (x: EdDraft) => void) {
    if (!D) return;
    const x = $state.snapshot(D) as EdDraft; fn(x);
    edSave(x); if (draft && onedit) onedit(x); else own = x;
  }

  // Runs on: the joined clusters and their labels, and the environment offering a published placement pins
  let clusters = $state<string[] | null>();
  let labels = $state<ClusterLabels>();
  let offs = $state<Record<string, string> | null>({});
  // the panel says it is busy until these reads answer, so nothing it draws is replaced while a reader waits on it
  let reading = $state(3);
  const done = () => { reading -= 1; };
  void readClusterNames().then((c) => (clusters = c)).finally(done);
  void readClusterLabels().then((l) => (labels = l)).finally(done);
  void readEnvOfferings().then((o) => (offs = o)).finally(done);
  const offOf = (rid: string) => offs?.[M?.rungs.find((x) => x.id === rid)?.name ?? rid];
  const off = $derived(r && e && !e.sel ? e.off ?? offOf(r.id) : undefined);
  const on = $derived(e?.sel ? selMatch(e.sel, clusters ?? [], labels ?? null) : []);

  // Placements: one added on a joined cluster or one removed goes into the draft, planned with the ladders by the one
  // Review and publish (edPlace, edUnplace); a published one the draft removes stays listed, marked, until then
  let plcIn = $state('');
  const pubPlc = (t: string) => plcName(pub?.name ?? '', t);
  // Limits: the environment's namespace limits as the platform map holds them, each a draft edit
  const LIMS: [LimKey, string, string][] = [['cpu', 'CPU for all services together', '16'], ['mem', 'Memory for all services together', '64Gi'], ['pods', 'Pods', '200'], ['defCpu', 'Default CPU per container', '1'], ['ingress', 'Ingress class', 'internal']];
  const lim = $derived(e?.doc?.limits as Record<string, unknown> | undefined);
  const maxLife = $derived(D ? (D.maxLifetime ?? (M?.doc?.maxLifetime as string | undefined) ?? '') : '');
  // R15-forms (RC05): each field shows the server's verdict on the value the draft holds (POST /api/field-check), at the
  // field: a new name by the name rule (the draft's other names held), Runs on by the runsOn rule, each limit by the quantity
  // rule and the temporary environments' cap by the lifetime rule. A published name is no edit, so it is not judged again.
  const fc = new FieldCheck(() => {
    const jobs: PlanCheck[] = [];
    if (id === 'temporary') { if (D && maxLife) jobs.push(ruleCheck('lifetime', 'the longest a temporary environment runs', maxLife, 'maxLifetime')); }
    else if (e && D) {
      if (e.name !== pub?.name) jobs.push(ruleCheck('name', 'environment', e.name, 'name', { held: D.envs.filter((o) => o.id !== e.id).map((o) => o.name) }));
      if (e.sel || e.off) jobs.push(ruleCheck('runsOn', 'where it runs', e.sel ?? e.off ?? '', 'sel'));
      // a placement's name (<environment>-<cluster>) by the name rule, the placements the environment holds taken
      if (plcIn) jobs.push(ruleCheck('name', 'placement', plcName(e.name, plcIn), 'plc', { held: (e.place ?? []).map((q) => q.name) }));
      for (const [k, t] of LIMS) { const v = limitOf(lim, k); if (k !== 'ingress' && typeof v === 'string' && v) jobs.push(ruleCheck('quantity', t.toLowerCase(), v, `lim.${k}`)); }
    }
    return jobs.length ? () => Promise.all(jobs.map((j) => j())).then((r) => r.flat()) : null;
  });

  // the temporary environments, one list by expiry: each names its owner (the service that declares it) and its expiry
  const now = Date.now();
  const T = $derived(temp.map((t): Target => ({ name: t.name, st: t.expired ? 'held' : 'current', why: t.expires ? `${t.expired ? 'expired' : 'expires'} ${localStamp(t.expires)}` : 'no expiry read', group: t.expired ? 'expired' : t.expires && Date.parse(t.expires) - now <= 864e5 ? 'expiring soon' : 'later' })));
  const renew = (t: Temp) => promptOf({ kind: 'environment', name: `${t.service} · ${t.name}`, goal: `Renew or expire the temporary environment ${t.name} of ${t.service}`, ev: [`${t.expired ? 'expired' : 'expires'} ${t.expires || 'unknown'}`], codes: t.expired ? ['ENVIRONMENT_EXPIRED'] : [], cmd: `pacto block plan service/${t.service} --set set_environment_expires='[{"name":"${t.name}","expires":"<time>"}]'`, mcp: 'pacto_fleet_get, then pacto_block_plan', person: true, personAct: `publish the new expiry of ${t.name}`,
    steps: ['Ask whether anything still runs in it.', 'If it is still used, plan a later expiry with pacto_block_plan (edit set_environment_expires); if not, plan remove_environments so Pacto removes what runs in it.', 'Stop before publishing: a person publishes the plan.'] });

  // Change: the one environment form (EnvCreate, flow audit B10) in edit mode, its expiry planned on the owning service
  let tmpAt = $state<Temp | null>(null);
  const changeTemp = (t: Temp) => { tmpAt = t; openDialog({ kind: 'custom', label: `Change ${t.name}`, body: tmpPanel }); };
  // the gates on one step, the one step view (GateDialog with a step): opened over this panel, editing the same draft
  let stepAt = $state<{ r: Rung; from: string; lad: string } | null>(null);
  const openStep = (sr: Rung, from: string, lad: string) => { stepAt = { r: sr, from, lad }; openDialog({ kind: 'custom', label: `Gates on the way into ${sr.name}`, body: stepPanel }); };
  const inc = $derived(r && L ? L.ladders.flatMap((l) => l.path.slice(1).map((to, i) => [l, l.path[i], to] as const)).filter(([, , to]) => to === r.id) : []);
  // a fold opens as the panel first draws and then keeps what the person chose: a re-render never closes the one they opened
  const openAt = (node: HTMLDetailsElement, v: boolean) => { node.open = v; };
</script>

{#snippet refused(f: string)}{#each fc.at(f) as x, i (i)}<div class="ed-bad" data-ferr={f}><Refusal r={x} /></div>{/each}{/snippet}
{#snippet head(t: string, sub: string, fig: Record<string, string | number> = {})}{#if card}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">{t} <span class="more" {...fig}>{sub}</span></h3>{:else}<h2 tabindex="-1">{t} <span class="more" {...fig}>{sub}</span></h2>{/if}{/snippet}
<div class="envp" data-envp={id} aria-busy={(reading > 0 || (!M && !X)) && id !== 'temporary' ? 'true' : undefined}>
<!-- one heading for every state, so the dialog's focus stays on it while the platform map is read -->
{@render head(id === 'temporary' ? 'Temporary environments' : r ? (e?.name ?? r.name) : id, id === 'temporary' ? factSaid(fact('delivery.temporary', shownSc())) : r ? (!dlvHome ? 'Environment' : `Environment · ${factSaid(fact('delivery.stages', { ...shownSc(), env: r.name }))}`) : 'Environment')}
{#if id === 'temporary'}
  <details class="md lm-why" use:openAt={first === 'definition'}><summary>Definition</summary><p class="more">A service declares each one in its contract (environments[].lifetime: temporary, with an owner and an expiry). They sit beside the order and Pacto removes each when it expires.</p>
    {#if D}<label class="fld"><span>Longest a temporary environment runs</span><input data-tmp-max="1" value={maxLife} placeholder="no cap, or 14d" autocomplete="off" spellcheck="false" aria-describedby="envp-tmh" aria-invalid={fc.invalid('maxLifetime')} onchange={(ev) => edit((x) => edMaxLifetime(x, ev.currentTarget.value))}><small id="envp-tmh">The {possessive(MAP_WORDS.doc)} maxLifetime: Pacto removes one this long after its first Stage, even when its expiry is later.</small></label>{@render refused('maxLifetime')}{/if}</details>
  <details class="md" use:openAt={first === 'live'}><summary>Live state</summary><h3 class="h4">By expiry</h3><EnvGrid id="temporary" envs={T} own />
    <ul class="rows tmp-l">{#each temp as t (t.name + t.service)}<li data-tmp={t.name} data-tmp-owner={t.owner || undefined}><span class="t1">{t.name}</span><span class="r"><a href="#/services/{encodeURIComponent(t.service)}/contract?env={encodeURIComponent(t.name)}">{t.service}</a></span><span class="s">{t.expires ? `${t.expired ? 'expired' : 'expires'} ${localStamp(t.expires)}` : 'expiry unknown'}{t.owner ? `, for ${t.owner}` : ''}</span><span class="actions tmp-acts">{#if t.canvas}<a class="btn sm" data-tmp-canvas={t.name} href={t.canvas}>Open in canvas</a>{/if}{#if t.name.startsWith('preview-')}<Act action={{ owner: t.team, verb: 'remove', what: `the temporary environment ${t.name}` }} class="btn sm" data-tmp-discard={t.name} onclick={() => discardTmp(t.name, t.team)}>Discard</Act>{/if}{#if !ro}<button type="button" class="btn sm" data-tmp-change={t.name} onclick={() => changeTemp(t)}>Change</button>{#each [tempEnvItems(t.service, t.name)] as [, ex, dl] (t.name)}{#if !t.expired}<DelMenu sm items={[ex]} owner={t.team} />{/if}<DelMenu sm items={[dl]} owner={t.team} />{/each}{/if}<AgentPrompt spec={renew(t)} /></span></li>{:else}<li><Calm>Every temporary environment has ended: none runs now.</Calm></li>{/each}</ul></details>
{:else if r}{@const name = e?.name ?? r.name}
  <!-- its Stages in sight, each its service in this environment (cold test 3, C13): the service to change it, the Stage for the operations its one list holds (V13, RC11) -->
  {@const SV = fact('services.staged', { ...shownSc(), object: r.id })}<h3 class="h4">Services here <span class="more" {...(dlvHome ? factAttrs(SV) : {})}>{SV.state === 'loading' ? '…' : SV.state !== 'known' ? 'unknown' : SV.total ? (!dlvHome ? `open one to change it, or its Stage to ${STAGE_OPS}` : `${factSaid(SV)}: open one to change it, or its Stage to ${STAGE_OPS}`) : 'none yet'}</span></h3><FactList k="services.staged" at={{ ...shownSc(), object: r.id }} page="ssp" label="the services with a Stage in {r.name}" cls="rows env-stages">{#snippet row(x)}{@const sv = rowText(x)}<li data-env-stage={sv}><a class="t1" href="#/services/{encodeURIComponent(sv)}">{sv}</a><span class="r"><a class="more" href="#/stages/{encodeURIComponent(sv)}/{encodeURIComponent(r.id)}" title="Open the Stage {sv} → {r.name}">Stage</a></span></li>{/snippet}</FactList>
  <h3 class="h4">Gates on the way in</h3>{#if inc.length}<ul class="rows">{#each inc as [l, from] (l.id + from)}{@const gs = gatesOfStep(l, from, r.id)}<li><span class="t1">{#if card && !ongate}<a href={mFHref(`env:${r.id}/gate:${l.id}:${from}>${r.id}`)} data-gstep="{l.id}|{from}">{l.name}: from {nm(from)}</a>{:else}<button type="button" class="linkb" data-gstep="{l.id}|{from}" aria-haspopup="dialog" onclick={() => openStep(r, from, l.id)}>{l.name}: from {nm(from)}</button>{/if}</span><span class="s lm-gs">{#if gs.state === 'loading'}…{:else if gs.state !== 'known'}gates unknown{:else if !gs.gates.length}no gate{:else if ongate}<StepGates {gs} {r} {from} ladder={l.name} onopen={ongate} />{:else}{((p) => [...p.platform, ...p.services])(byGroup(gs.gates)).map((g) => g.label).join(', ')}{/if}{#if l.held?.[`${from}>${r.id}`]}{' '}<span class="chip" title="{l.held[`${from}>${r.id}`]} waiting here">changes waiting</span>{/if}</span></li>{/each}</ul>{:else}<p class="more">Every change passes straight into this environment: it has no gate on the way in.</p>{/if}
  <details class="md lm-why envp-def" use:openAt={first === 'definition'}><summary>Definition</summary>
    {#if e}<label class="fld"><span>Name</span><input data-env-name={r.id} data-mren={r.id} aria-label="Name" aria-describedby="envp-nh-{r.id}" value={name} autocomplete="off" spellcheck="false" aria-invalid={fc.invalid('name')} onchange={(ev) => { const v = ev.currentTarget.value; edit((x) => edRenameEnv(x, r.id, v)); }}><small id="envp-nh-{r.id}">Lowercase, digits and dashes</small></label>{@render refused('name')}
      <label class="fld"><span>Runs on</span><input aria-label="Runs on" aria-describedby="envp-rh-{r.id}" data-led-sel={r.id} data-led-off={off ? r.id : undefined} value={e.sel ?? off ?? ''} placeholder={r.envs.length ? 'unchanged, or region=eu' : 'region=eu'} autocomplete="off" spellcheck="false" aria-invalid={fc.invalid('sel')} onchange={(ev) => edit((x) => edRunsOn(x, r.id, ev.currentTarget.value, offOf(r.id)))}><small id="envp-rh-{r.id}">{off ? 'each cluster the environment offering creates, pinned by digest' : e.sel ? (on.length ? `runs on ${on.slice(0, 3).join(', ')}${on.length > 3 ? ' and more' : ''}` : labels ? `no cluster matches ${e.sel}` : 'the cluster labels are unknown: Pacto could not read them') : 'a cluster label (region=eu) or an environment offering pinned by digest'}</small></label>{@render refused('sel')}{/if}
    {#if e && !off}<details class="md envp-lim"><summary>Limits <span class="more">{limitWords(lim)}</span></summary><div class="form">{#each LIMS as [k, t, ph] (k)}<label class="fld"><span>{t}</span><input data-env-lim="{r.id}|{k}" value={String(limitOf(lim, k) ?? '')} placeholder={ph} autocomplete="off" spellcheck="false" aria-invalid={fc.invalid(`lim.${k}`)} onchange={(ev) => edit((x) => edLimit(x, r.id, k, ev.currentTarget.value))}></label>{@render refused(`lim.${k}`)}{/each}<label class="chk"><input type="checkbox" data-env-lim="{r.id}|deny" checked={!!limitOf(lim, 'deny')} onchange={(ev) => edit((x) => edLimit(x, r.id, 'deny', ev.currentTarget.checked))}> Stop traffic from other namespaces</label></div></details>{/if}
    <dl class="kvg"><dt>Lifetime</dt><dd>Persistent: on the platform map, owned by team platform, never expires</dd><dt>Promotes from</dt><dd>{r.ups.length ? r.ups.map(nm).join(', ') : X && !X.ladders.length ? 'no order declared' : 'nothing: first'}</dd><dt>On ladders</dt><dd>{#each (L?.ladders ?? []).filter((l) => l.path.includes(r.id)) as l, i (l.id)}{#if i}, {/if}<a class="apv" href={mFHref('ladder:' + l.id)} title={l.name}>{l.name}</a>{:else}<span class="more">none: add it to a ladder from the ladder's steps</span>{/each}</dd><dt>Source</dt><dd>{r.source}</dd><dt>Read from</dt><dd>{r.prov}</dd><dt>Edited in</dt><dd>{#if ro}<a href={PATH_HREF}>Edit in Path to production</a>{:else}this panel; the unsaved changes bar reviews and publishes the {MAP_WORDS.doc}{/if}</dd></dl>
    {#if more}{@render more(r)}{/if}
    {#if e}{@const places = pub?.places ?? []}{@const free = (clusters ?? []).filter((c) => !places.some((t) => t.split('/')[0] === c && !e.unplace?.includes(pubPlc(t))) && !e.place?.some((p) => p.cluster === c))}<section class="plc" aria-labelledby="plc-env-{r.id}"><h3 class="h4" id="plc-env-{r.id}">Clusters it runs on</h3><ul class="rows plc-l">{#each places as t (t)}{@const gone = !!e.unplace?.includes(pubPlc(t))}<li data-plc={t}><span class="t1 mono">{t}</span>{#if gone}<span class="s more">removed in this draft</span>{/if}<span class="r">{#if gone}<button type="button" class="btn sm" data-plc-keep={t} onclick={() => edit((x) => edPlace(x, r.id, t.split('/')[0], { name: pubPlc(t) }))}>Keep it</button>{:else}<Act action={{ owner: PLATFORM, verb: 'remove', what: `the cluster ${t} from ${name}` }} class="btn sm" data-plc-rm={t} aria-label="Remove the cluster {t}" onclick={() => edit((x) => edUnplace(x, r.id, pubPlc(t)))}>Remove</Act>{/if}</span></li>{/each}{#each e.place ?? [] as p (p.name)}<li data-plc={p.name}><span class="t1 mono">{p.cluster}/{p.ns ?? name}</span><span class="s more">added in this draft</span><span class="r"><Act action={{ owner: PLATFORM, verb: 'remove', what: `the cluster ${p.cluster} from ${name}` }} class="btn sm" data-plc-rm={p.name} aria-label="Remove the cluster {p.cluster}" onclick={() => edit((x) => edUnplace(x, r.id, p.name))}>Remove</Act></span></li>{/each}{#if !places.length && !e.place?.length}<li class="more">Not placed anywhere yet.</li>{/if}</ul>
      <div class="mt-add plc-add"><label class="fld"><span>Add a cluster</span><select bind:value={plcIn} aria-invalid={fc.invalid('plc')}>{#each free as c (c)}<option value={c}>cluster {c}, namespace {name}</option>{/each}</select><small>{clusters ? 'Lists the clusters joined to Pacto.' : unread('the joined clusters')} Not listed? <a href="#/build/path/clusters/add">Join a cluster</a></small></label>{@render refused('plc')}<Act action="local" class="btn sm" data-plc-add={r.id} why={free.length ? '' : clusters?.length ? `${name} runs on every joined cluster already: join another cluster to add one.` : 'Every cluster is placed: join another cluster to add one.'} onclick={() => edit((x) => edPlace(x, r.id, free.includes(plcIn) ? plcIn : free[0] ?? ''))}>Add the cluster</Act></div></section>{/if}
    {#if e}<div class="actions envp-acts"><Act action={{ owner: PLATFORM, verb: 'edit', what: name }} class="btn" data-env-retire={r.id} title="Nothing new promotes into it; what runs there keeps running" whyId="envp-why-{r.id}" onclick={() => edit((x) => edRetireEnv(x, r.id))}>{MAP_WORDS.retire}</Act><Act action={{ owner: PLATFORM, verb: 'remove', what: name }} class="btn" data-env-del={r.id} whyId="envp-why-{r.id}" whyShared onclick={() => edit((x) => edDeleteEnv(x, r.id))}>Delete</Act></div>
    {:else if !M && !ro}<p class="more">Pacto could not read the platform map: this environment cannot be edited here now.</p>{/if}
  </details>
  <details class="md envp-live" use:openAt={first === 'live'}><summary>Live state</summary>
    <!-- R17-01 (rule 7, environment.attention opens its rows): the map's "N to look at" opens here, every one of its Stages listed -->
    <h3 class="h4">To look at <span class="more"><FactFig f={fact('environment.attention', { object: r.name })} /></span></h3><FactList k="environment.attention" at={{ object: r.name }} page="eap" label="the Stages to look at in {r.name}" cls="rows env-attn">{#snippet row(x)}{@const sv = stageOfRow(x).svc}<li data-env-attn={sv}><a class="t1" href="#/stages/{encodeURIComponent(sv)}/{encodeURIComponent(r.id)}">{rowText(x)}</a></li>{/snippet}{#snippet none()}<p class="more">Nothing to look at in {r.name}: every Stage here runs a version verified there.</p>{/snippet}</FactList>
    <h3 class="h4">Changes here <span class="more" {...figAttrs('delivery.envChanges', id)}>{#if EC}<FactFig f={EC} bare />{/if}</span></h3>{#if !X}<p class="more">Open Delivery to see the changes moving through it.</p>{:else}<FactList k="delivery.envChanges" at={{ ...shownSc(), object: r.id }} page="ecp" label="the changes moving through {r.name}">{#snippet list(rows)}{#if ontok}<div class="lm-tks">{#each ecOf(rows) as e (e.row)}{#if e.t}<TokChip t={e.t} onopen={ontok} />{:else}<span class="tag">{e.said}</span>{/if}{/each}</div>{:else}<ul class="dl">{#each ecOf(rows) as e (e.row)}{#if e.t}<DlvItem i={e.t} />{:else}<li>{e.said}</li>{/if}{/each}</ul>{/if}{/snippet}{#snippet none()}<p class="more">Quiet.</p>{/snippet}</FactList>{/if}
    <h3 class="h4">Where it runs <span class="more">{envSummary(r.envs)}</span></h3><EnvGrid id={r.id} envs={r.envs} env={{ name: r.name, prov: r.prov }} />
    <AuditSection read objs={[]} ref="environment/{name}" label={name} env={name} fold />
  </details>
{:else}<p class="more">{M || X ? `Pacto reads no environment ${id} on the platform map.` : 'Pacto is reading the platform map.'}</p>{/if}
{#if !card}<div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>{/if}
</div>
{#snippet tmpPanel()}{#if tmpAt}<EnvCreate edit={{ service: tmpAt.service, name: tmpAt.name, expires: tmpAt.expires, owner: tmpAt.owner }} /><div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>{/if}{/snippet}
{#snippet stepPanel()}{#if stepAt && L}<GateDialog X={L} r={stepAt.r} from={stepAt.from} lad={stepAt.lad} draft={draft} {onedit} {ro} />{/if}{/snippet}
