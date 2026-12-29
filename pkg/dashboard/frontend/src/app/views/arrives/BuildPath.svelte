<script lang="ts">
  import { rowText } from '../../data/factRows.ts';
  import { homeScope } from '../../data/shell/home.ts';
  import FactList from '../../kit/FactList.svelte';
  import FactFig from '../../kit/FactFig.svelte';
  import Empty from '../../kit/Empty.svelte';
  import Missing from '../../kit/Missing.svelte';
  import Act from '../../kit/Act.svelte';
  import { EMPTY, availNone } from '../../data/flows/words.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { ladderCode } from '../delivery/delivery.ts';
  // #/build/path, Path to production (#600 M16 phase 9): the platform map as the metro drawing (MetroCore): stations are
  // environments in shared columns and each ladder is one line through them. On every step a '+' inserts an environment
  // there and the diamond opens the checks on that step; a station opens its environment and a ladder its steps. Those
  // panels (EnvPanel and its create mode, LadderPanel, GateDialog) are the only editors: every edit goes into the shared
  // platform map draft, and the sticky unsaved changes bar opens its Review and publish. A person without the platform right
  // drafts the same way and the bar asks for the change instead (MapReview); removals stay with who may make them.
  import { untrack } from 'svelte';
  import { actor, PLATFORM } from '../../../lib/session.svelte.ts';
  import { may, when } from '../../data/flows/perm.ts';
  import PageHeader from '../../PageHeader.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import MetroCore from '../delivery/MetroCore.svelte';
  import LgMap from '../delivery/LgMap.svelte';
  import EnvPanel from '../delivery/EnvPanel.svelte';
  import EnvCreate from '../delivery/EnvCreate.svelte';
  import LadderPanel from '../delivery/LadderPanel.svelte';
  import GateDialog from '../delivery/GateDialog.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import MapReview from './MapReview.svelte';
  import { ladderScene } from '../../iso/scenes.ts';
  import { byGroup } from '../../data/delivery.ts';
  import { plural, withQ, pathOf } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { LEXICON, doorOf, BUILD_GOALS } from '../../kit/vocab.ts';
  import { mFocus, mFHref, mUp } from '../delivery/delivery.ts';
  import { edLoad, edSave, edGraph, edNewLadder, edAskedDraft, edDiff, availIn as availOf, edAvail, type EdDraft, type PlatformMap, type Catalog, ladderHrefOf, type Ladder, type MapLadder, type Rung, type DeliveryInbox } from '../../data/flows/reads.ts';
  import type { Route } from '../../router.ts';

  let { route, map = null, cat = null, ladder = null }: { route: Route; map?: PlatformMap; cat?: Catalog | null; ladder?: DeliveryInbox['ladder'] | null } = $props();
  // the installation ladder's open proposal: its decision page confirms it
  const proposed = $derived(ladder && !ladder.unread && ladder.proposal?.length ? { names: ladder.proposal.map((r) => r.name).join(', '), href: ladderHrefOf(ladder) } : null);
  const F = $derived(mFocus(route.query.get('focus') || ''));
  let d = $state<EdDraft>({ envs: [], ladders: [] });
  $effect.pre(() => { if (map) d = edLoad(map); });
  // the open draft holds an ask still in review: the changes it draws are proposed, not published (R18-05)
  const askedOpen = $derived(!!d && !!map && !!edAskedDraft() && edDiff(map, d).length > 0);
  const M = $derived(map ? edGraph(map, d) : null);
  const onedit = (x: EdDraft) => { d = x; };
  const offered = $derived((cat?.offerings ?? []).filter((o) => o.prov === 'declared'));
  const nmOf = (id: string) => M?.rungs.find((r) => r.id === id)?.name ?? id;

  // + New ladder (here, the Create menu and the palette, which arrive as ?new=ladder): the ladder joins the draft once and
  // its panel opens, the address replaced so Back or a reload adds no second one; ?new=environment opens the create mode
  function newLadder() { const x = $state.snapshot(d) as EdDraft; const id = edNewLadder(x); edSave(x); d = x; location.replace(mFHref('ladder:' + id)); }
  let added = false;
  $effect(() => { const n = route.query.get('new'); if (!map || !n || added) return; added = true; if (n === 'ladder') untrack(newLadder); else location.replace(withQ(pathOf(), { new: '', focus: 'new:env' })); });

  // A ladder's id is its path, so a publish that inserts a step gives the open ladder a new id: the panel keeps the
  // ladder the reader edited, by its name, and never shows another ladder that now has the old path.
  let openLid = '', openName = '';
  $effect(() => {
    const id = F?.ladder ?? '';
    if (!id || !M) { openLid = openName = ''; return; }
    const l = M.ladders.find((x) => x.id === id);
    if (id === openLid && openName && l?.name !== openName) {
      const same = M.ladders.find((x) => x.name === openName);
      if (same) { openLid = same.id; location.replace(mFHref('ladder:' + same.id)); return; }
    }
    openLid = id; openName = l?.name ?? '';
  });

  // the offerings available in an environment, inside its panel (Add… puts one there in the draft)
  const availIn = (r: Rung) => availOf(d, map, cat ?? null, r);
  let addMsg = $state('');
  const setAvail = (r: Rung, n: string, on: boolean) => { const x = $state.snapshot(d) as EdDraft; if (!edAvail(x, r.id, availIn(r), n, on)) return; d = x; edSave(x); addMsg = `${n} is ${on ? '' : 'no longer '}available in ${r.name} in this draft.`; };
  const gatesAt = (l: MapLadder, a: string, b: string) => l.gates[`${a}>${b}`] ?? [];
  // an insert focus is ins:<ladder>:<position>; the ladder id may hold a colon, so the position is after the last one
  const insOf = (a: string) => { const s = a.slice(4); const i = s.lastIndexOf(':'); return { lid: s.slice(0, i), at: Number(s.slice(i + 1)) }; };
  const gateSeg = (g: string) => { const i = g.lastIndexOf(':'); const lid = g.slice(0, i); const [a, b] = g.slice(i + 1).split('>'); return { lid, a, b, r: M?.rungs.find((x) => x.id === b) }; };
  const spec = promptOf({ kind: 'platform', name: 'your platform', goal: 'Change the path to production with me: environments, ladders and their gates', cmd: 'pacto block plan ladder/platform-map', mcp: 'pacto_block_plan',
    steps: ['Read the environments and ladders with pacto_delivery_environments.', 'Plan the change with pacto_block_plan and fix every refusal code.', 'Preview the impact; a person publishes.'] });
  const X = $derived(M ? { rungs: M.rungs, ladders: M.ladders, gateHolds: M.gateHolds, toks: [], flat: false } : null);
  // the layered graph (LgMap) opens the same panels as the metro drawing: an environment, or a step's checks on the
  // first ladder that takes that step
  let lgOpen = $state(false);
  const lgEnv = (id: string) => { location.hash = mFHref('env:' + id); };
  // a gate opens its step; a gate of the step already open opens that gate in it
  const lgGate = (g: { type: string }, r: Rung, from: string) => {
    const l = M?.ladders.find((x) => x.path.some((y, i) => i && x.path[i - 1] === from && y === r.id)); if (!l) return;
    const h = mFHref(`env:${r.id}/gate:${l.id}:${from}>${r.id}`);
    // the step is open already: open the gate's own card line, else take the reader to the step's card (a gate that card
    // does not list, such as a budget, is read there)
    if (location.hash !== h) location.hash = h; else { const o = document.querySelector<HTMLElement>(`.mt-card [data-gopen="${CSS.escape(l.id)}|${CSS.escape(g.type)}"]`); if (o) o.click(); else document.querySelector<HTMLElement>('.mt-card button, .mt-card a[href]')?.focus(); }
  };
  // the offerings an environment has, every one (a draft's own list, else the served environment.offerings), for what Add… offers
  const availableIn = (r: Rung) => d?.avail?.[r.id] ?? ((f) => (f.state === 'known' ? f.rows.map(rowText) : null))(fact('environment.offerings', { object: r.name }));
</script>

{#snippet chip(r: Rung, n2: string)}<li class="pe-chip"><a class="apv" href="#/offerings/{encodeURIComponent(n2)}">{n2}</a><Act action={{ owner: PLATFORM, verb: 'remove', what: `${n2} from ${r.name}` }} aria-label="Remove {n2} from {r.name}" data-avail-rm="{r.id}|{n2}" onclick={() => setAvail(r, n2, false)}>×</Act></li>{/snippet}
<!-- RC12: the offerings available here are FactList over the heading's environment.offerings (a draft's own list says so) -->
{#snippet avail(r: Rung)}{@const own = d?.avail?.[r.id]}{@const AF = fact('environment.offerings', { object: r.name })}{@const av = availableIn(r)}{#if own}<h3 class="h4">Available here <span class="more">in this draft</span></h3><ul class="pe-chips">{#each own as n2 (n2)}{@render chip(r, n2)}{:else}<li class="more">{availNone(r.name, when(may({ owner: PLATFORM, verb: 'publish' }), { loading: false, allowed: true, refused: false }))}</li>{/each}</ul>{:else}<h3 class="h4">Available here <span class="more"><FactFig f={AF} bare /></span></h3><FactList k="environment.offerings" at={{ object: r.name }} page="eop" label="the offerings available in {r.name}" cls="pe-chips">{#snippet row(n2)}{@render chip(r, rowText(n2))}{/snippet}{#snippet none()}<ul class="pe-chips"><li class="more">{availNone(r.name, when(may({ owner: PLATFORM, verb: 'publish' }), { loading: false, allowed: true, refused: false }))}</li></ul>{/snippet}</FactList>{/if}
  {@const P = offered.filter((o) => !av?.includes(o.n))}{#if !actor().agent}<h3 class="h4 more">Add an offering to {r.name}</h3><details class="mp-addto"><summary>Add…</summary><p class="more" role="status">{addMsg}</p><ul class="cv-cl">{#each P as o (o.n)}<li><button type="button" class="apv" aria-disabled={av ? undefined : 'true'} onclick={() => (av ? setAvail(r, o.n, true) : (addMsg = `Not added: which offerings ${r.name} has is unknown.`))}>{o.n}</button></li>{:else}<li class="more">Every offering is already here.</li>{/each}</ul></details>{/if}{/snippet}

<Crumb parts={[['Build', '#/build'], [doorOf('platform').t]]} level="platform" />
<!-- V41 (RC31): the generated declarations, with the open draft, behind Code in the header -->
<PageHeader title="Path to production" code={map ? ladderCode(map) : null} ask={spec}>
  {#snippet actions()}{#if !actor().agent}<a class="btn" data-mnewe="1" href={mFHref('new:env')}><span aria-hidden="true">+</span>{' '}New environment</a><button type="button" class="btn" data-mnewl="1" onclick={newLadder}><span aria-hidden="true">+</span>{' '}New ladder</button>{/if}{/snippet}
</PageHeader>
<!-- R18-05 (RC46): a map drawn with a proposal still in review says so: what it draws beyond the published path is proposed -->{#if askedOpen}<p class="callout info" data-bk-proposal="1">What the map draws beyond the published path is your proposal, waiting in team platform's Review: nothing of it is published yet.</p>{/if}{#if proposed}<p class="callout info" data-bk-proposed="1">The installation ladder {proposed.names} is proposed. <a href={proposed.href}>Open its decision</a></p>{/if}
{#if !actor().agent && when(may({ owner: PLATFORM, verb: 'publish' }), { loading: false, allowed: false, refused: true })}<p class="callout warn" data-view-only>View only: team platform publishes the path to production. An edit here stays a draft you can ask them to publish.</p>{/if}
<p class="purpose" data-bk-def="1">Environments are where services run. A {LEXICON.ladder[0]} is the order a change moves through them. Gates must pass on each step. A Stage is one service in one environment.</p>
<p class="more bk-plane" data-bk-plane="1">Also on the platform: <Act action={{ owner: PLATFORM, verb: 'request', what: 'a data source' }} href={BUILD_GOALS.source[1]} data-bk-plane-go="source">Connect a data source</Act> · <Act action={{ owner: PLATFORM, verb: 'request', what: 'a cluster' }} href={BUILD_GOALS.cluster[1]} data-bk-plane-go="cluster">Add a cluster</Act> · <Act action={{ owner: PLATFORM, verb: 'request', what: 'agent permissions' }} href={BUILD_GOALS.agent[1]} data-bk-plane-go="agent">Agent permissions</Act></p>

{#if !map || !M}<Missing missing={['the environments']} what="the map" />
{:else if !M.rungs.length}<Empty title={EMPTY.envs.title} why={EMPTY.envs.why} act={{ label: 'New environment', href: mFHref('new:env') }} />
{:else}
  <!-- R17-01: who follows each ladder is the served ladders.services, the Review's and the drawing's one answer -->
  {#snippet legendFig(l: Ladder)}<FactFig f={fact('ladders.services', { object: l.name })} many={'services'} />{/snippet}
  {#snippet station(r: Rung, ls: Ladder[])}{@const pr = map?.rungs.find((x) => x.id === r.id)}{@const nw = !!map && (!pr || [...pr.ladders].sort().join() !== [...r.ladders].sort().join())}<!-- R18-05 (RC46): an environment the draft adds, or puts on another ladder, is drawn as proposed (sent) or as this draft's, never as published --><button type="button" class="mt-sb" class:proposed={nw} data-mst={r.id} data-mst-new={nw ? (askedOpen ? 'proposed' : 'draft') : undefined}><b>{r.name}</b>{#if nw}<span class="more">{askedOpen ? 'proposed, in review' : 'in your draft, not sent'}</span>{/if}<span class="more">{ls.map((l) => l.name).join(', ') || 'on no ladder'} · <FactFig f={fact('delivery.stages', { ...homeScope(), env: r.id })} /></span></button>{/snippet}
  {#snippet marker(l: MapLadder, k: number, a: string, b: string, pos: string, first: boolean, mseg: string)}{@const gs = gatesAt(l, a, b)}{@const sp = byGroup(gs)}{@const said = [sp.platform.length ? `platform gates: ${sp.platform.map((g) => g.label || g.type).join(', ')}` : '', sp.services.length ? `added by services: ${sp.services.map((g) => g.label || g.type).join(', ')}` : '', sp.proposed.length ? `proposed and not published yet: ${sp.proposed.map((g) => g.label || g.type).join(', ')}` : ''].filter(Boolean).join('; ') || 'no gate'}{@const i = l.path.indexOf(b)}{@const pl = map?.ladders.find((x) => x.id === l.id)}{@const nseg = !!map && (!pl || pl.path.indexOf(a) < 0 || pl.path.indexOf(b) !== pl.path.indexOf(a) + 1)}<span class="mt-gate mt-pair l{k % 6}" class:proposed={nseg} data-mseg-new={nseg ? (askedOpen ? 'proposed' : 'draft') : undefined} data-mseg={mseg} data-edge="{a}>{b}" style={pos}>{#if !actor().agent}<a class="ld-plus" href={mFHref(`ins:${l.id}:${i}`)} data-mins="{l.id}|{i}" title="Add an environment between {nmOf(a)} and {nmOf(b)} on {l.name}"><span aria-hidden="true">+</span><span class="visually-hidden">Add an environment between {nmOf(a)} and {nmOf(b)} on {l.name}</span></a>{/if}<a class="mt-dia" href={mFHref(`env:${b}/gate:${l.id}:${a}>${b}`)} data-mgate="{l.id}:{a}>{b}" title="{l.name}: {said} from {nmOf(a)} to {nmOf(b)}"><!-- the draft's gates are this browser's, named and never counted (R11 item 13): ◆ the platform's, ◇ those services added --><span aria-hidden="true" data-mplat={sp.platform.map((g) => g.type).join(' ')} data-msvc={sp.services.map((g) => g.type).join(' ')}>{sp.platform.length || !sp.services.length ? '◆' : ''}{sp.services.length ? '◇' : ''}</span><span class="visually-hidden">{l.name}: {said} from {nmOf(a)} to {nmOf(b)}</span></a></span>{/snippet}
  {#snippet card(f: NonNullable<typeof F>)}{@const r = f.env ? M!.rungs.find((x) => x.id === f.env) : null}{@const l = f.ladder ? M!.ladders.find((x) => x.id === f.ladder) : null}{@const gseg = f.gate ? gateSeg(f.gate) : null}{@const gb = f.a.startsWith('gb:') ? map!.gates.find((x) => x.type === f.a.slice(3)) : null}
    <section class="mt-card" aria-labelledby="mtc-h"><a class="btn sm mt-close" href={mFHref(mUp(f))} data-mup="1" aria-label="Back to the map">← Map</a>
    {#if f.a.startsWith('ins:')}{@const ins = insOf(f.a)}<EnvCreate {map} draft={d} {onedit} lid={ins.lid} at={ins.at} />
    {:else if f.a === 'new:env'}<EnvCreate {map} draft={d} {onedit} />
    {:else if f.a === 'new:gate'}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">Add a gate: pick the step it guards</h3><p class="more">A gate is a check a version passes before it enters the next environment. Open a step, then Add a gate there.</p>{#if M!.ladders.some((x) => x.path.length > 1)}<ul class="rows" data-new-gate>{#each M!.ladders as l (l.id)}{#each l.path.slice(1) as b, i (`${i}:${b}`)}<li><a class="t1" href={mFHref(`env:${b}/gate:${l.id}:${l.path[i]}>${b}`)} data-new-gate-step="{l.id}|{l.path[i]}>{b}">{nmOf(l.path[i])} → {nmOf(b)}</a><span class="s">{l.name} · {plural(gatesAt(l, l.path[i], b).length, 'gate')}</span></li>{/each}{/each}</ul>{:else}<Empty title={EMPTY.steps.title} why={EMPTY.steps.why} act={{ label: 'New environment', href: mFHref('new:env') }} />{/if}
    {:else if gseg}{#if gseg.r}<GateDialog place="card" X={X!} r={gseg.r} from={gseg.a} lad={gseg.lid} draft={d} {onedit} />{:else}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">No step into {gseg.b} on the platform map</h3><p class="more">Pacto reads no ladder that moves a version into {gseg.b}. <a href={mFHref('')}>Back to the map</a></p>{/if}
    {:else if gb}<GateDialog place="card" draft={d} {onedit} X={X!} g={{ type: gb.type, label: gb.label, rule: gb.rule, state: '', stages: 0 }} /><AuditSection read objs={[gb.type]} ref="gate/{gb.type}" label={gb.type} fold />
    {:else if f.env === 'temporary'}<EnvPanel id="temporary" card {map} draft={d} {onedit} first="definition" />
    {:else if r}<EnvPanel id={r.id} card {map} draft={d} {onedit} first="definition" more={avail} />
    {:else if l}<LadderPanel id={l.id} place="card" {map} draft={d} {onedit} first="definition" />
    {:else}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">No environment or ladder called {f.a.replace(/^[a-z]+:/, '')}</h3><p class="more">It is not on the platform map Pacto read. <a href={mFHref('')}>Back to the map</a></p>{/if}</section>{/snippet}
  <h2 class="visually-hidden">Environments and ladders</h2>
  <p class="more bk-leg">'+' inserts an environment there. ◆ N counts the gates the platform map declares on that step, ◇ N the gates services add on their own Stages there. Open a ladder to reorder its steps.</p>
  <MetroCore G={{ rungs: M.rungs, lads: M.ladders }} {F} mode="edit" root="Path to production" {station} {marker} {card} {legendFig} iso={(lid) => { const l = M?.ladders.find((x) => x.id === lid); return l && M ? { label: `Ladder ${lid}`, build: () => ladderScene(l, M.rungs, offered, map?.ladders.find((x) => x.id === lid) ?? null) } : null; }} listMeta={(r, ls) => ls.map((l) => l.name).join(', ') || 'no ladder'} />
  {#if M.ladders.length}<details class="card lm-card" data-bk-lg="1" ontoggle={(e) => (lgOpen = e.currentTarget.open)}><summary class="h4">Every ladder as one graph <span class="more">every published ladder and environment, drawn together</span></summary>{#if lgOpen}<div class="lm"><LgMap X={X!} lad={null} ladder="" ongate={lgGate} ontok={() => {}} onenv={lgEnv} /></div>{/if}</details>{/if}
{/if}
<MapReview {map} draft={d} {onedit} />
