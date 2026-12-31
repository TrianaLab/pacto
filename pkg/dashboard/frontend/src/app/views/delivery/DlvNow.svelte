<script lang="ts">
  import FactList from '../../kit/FactList.svelte';
  import { rowKeys, rowText, undeliveredOfRow } from '../../data/factRows.ts';
  // R12-29 (RC32): every environment fact here reads the page's one Showing state (the address's show=)
  import { homeScope as shownSc } from '../../data/shell/home.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { homeScope, EVERY_TEAM } from '../../data/shell/home.ts';
  import { may, viewOnlyFor } from '../../kit/acting.ts';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import Sw from '../../kit/Sw.svelte';
  import { markSays } from '../../kit/marks.ts';
  import Fold from '../../kit/Fold.svelte';
  import Missing from '../../kit/Missing.svelte';
  import DeliverFirst from './DeliverFirst.svelte';
  // dlvNow() (#600 M16 phase 8, #706 4.1): Delivery Now, read-only. In order: the shared path-to-production scene the
  // Showing team follows, drawn live (MetroCore, each chip a change at its Stage), Not delivered yet (every published
  // service with no Stage, each with its one deliver step, B8), Waiting (what each change waits for, and what moves it on),
  // Moving now, and Pacto's own services folded apart. To decide is Home's one list: this page links there with no number.
  // Every edit lives in Build's Path to production.
  import DlvHead from './DlvHead.svelte';
  import LmMap from './LmMap.svelte';
  import LmNode from './LmNode.svelte';
  import LmSide from './LmSide.svelte';
  import GateDialog from './GateDialog.svelte';
  import TokDialog from './TokDialog.svelte';
  import EnvPanel from './EnvPanel.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Legend from '../../kit/Legend.svelte';
  import { pv0, lmTick, ladderCode, mFocus, movesOn, PATH_HREF, type MapX } from './delivery.ts';
  import { plural, detailHref, withQ, pathOf } from '../../kit/kit.ts';
  import { showParam } from '../../kit/scope.ts';
  import { openDialog } from '../../ui.svelte.ts';
  import { takeFocus, pactoLine, stepGates, type DlvModel, type Gate, type Rung, type Tok } from '../../data/delivery.ts';
  import type { Route } from '../../router.ts';
  import { pactoStageSaid } from '../../data/ax/delivery.ts';
  let { M, route, teams = null, missing = [] }: { M: DlvModel; route: Route; teams?: string[] | null; missing?: readonly string[] } = $props();
  // (convergence round 3, items 7 and 12, RC12) Waiting and Moving now are the served delivery.waiting and delivery.moving
  // (pkg/facts, unit change): each heading draws its fact and each list draws that fact's rows, so a heading never counts
  // what its list does not show. A row is drawn as the map draws its change (by the change's key); one the map holds no
  // chip for is named by its key
  const FW = $derived(fact('delivery.waiting', homeScope()));
  // #706 B8: Not delivered yet, over the Showing teams
  const UD = $derived(fact('services.undelivered', homeScope()));
  const FM = $derived(fact('delivery.moving', homeScope()));
  const tokOf = $derived(new Map(M.toks.map((t) => [t.key, t] as const)));
  // a request the person asked for that waits for someone else (Waiting, your requests included): theirs to follow, not to decide
  const askedOf = $derived(new Map(M.asked.map((a) => [a.key, a] as const)));
  const envOf = (t: Tok) => M.rungs[t.k]?.name ?? '';
  const scoped = $derived.by(() => { void route; return showParam() !== 'all'; });
  // (convergence round 3, items 2 and 7, R11-01) the ladders: the served fact over the fleet (pkg/facts ladders, as Build
  // reads it) and over the Showing team (the ones it follows); narrowed says the team's are fewer, both drawn as served
  const FL = $derived(fact('ladders', EVERY_TEAM));
  const FT = $derived(scoped ? fact('ladders', homeScope()) : FL);
  const narrowed = $derived(scoped && FT.state === 'known' && FL.state === 'known' && FT.total < FL.total);
  // (convergence round 4, item 12) the board's chips are the served rows: delivery.waiting, delivery.moving and
  // decisions.waiting (pkg/facts), one row per change; a chip the server does not list (a Stage a failed change already
  // stands for) is not drawn, and nothing here dedupes the reads the chips are worded from. A change held for a person is
  // a chip at its Stage; the list of what to answer is Home's To decide (#706 C8), never read here
  const FH = $derived(fact('decisions.waiting', homeScope()));
  const served = $derived(rowKeys(FW, FM, FH));
  const X = $derived<MapX>({ rungs: M.rungs, ladders: M.ladders, toks: served ? M.toks.filter((t) => served.has(t.key)) : M.toks, flat: M.flat });
  const ladder = $derived(route.query.get('ladder') || '');
  const now = $derived(!route.seg[1]);
  const F = $derived(mFocus(route.query.get('focus') || ''));
  // lmTick on the real poll: a live update re-reads the model in place and each moved chip glides
  // Only a live update of the same page glides: a route change (Now to Stages, a new focus) lays the map out afresh, and a
  // 1.1 s glide across a new layout draws chips over one another.
  let play: (() => void) | null = null;
  let at = '';
  $effect.pre(() => { void M; const here = route.path + '?' + route.query; play = here === at ? lmTick() : null; at = here; });
  $effect(() => { void M; play?.(); play = null; if (want && document.activeElement !== document.body) want = null; moveFocus(); });
  // after a decision the moved chip takes focus; on phones, where the map is a list, its environment
  // a decision made on its own page (flow audit C2) lands here as the map lays out: the target is looked for over a few
  // frames, and kept while a live update that redraws the map drops the focus to the page
  let want: string | null = null;
  function moveFocus(tries = 20) {
    want = takeFocus() ?? want;
    // the frames run on after the page left (a link out of Delivery): no map, nothing to focus
    const k = want, t = k && M?.toks.find((x) => x.key === k); if (!t || !M) { want = null; return; }
    const chip = [...document.querySelectorAll<HTMLElement>('#lm-host [data-tok]')].find((e) => e.dataset.tok === t.id && e.checkVisibility?.());
    const env = M.rungs[t.k]?.id; const st = env ? [...document.querySelectorAll<HTMLElement>('#lm-host [data-mst]')].find((e) => e.dataset.mst === env && e.checkVisibility?.()) : undefined;
    const to = chip ?? st;
    // focus goes there unless the person moved it on; over the next frames a redraw that drops it to the page puts it back
    const free = document.activeElement === document.body || document.activeElement?.id === 'main' || !!document.activeElement?.closest('#lm-host');
    if (to && free && document.activeElement !== to) to.focus({ preventScroll: false });
    if (tries && free) requestAnimationFrame(() => moveFocus(tries - 1)); else want = null;
  }

  // the open panel: the dialog's body reads it, so a live update refreshes an open panel in place
  let open = $state<{ kind: 'gate'; g: Gate; r: Rung; from: string } | { kind: 'tok'; t: Tok } | { kind: 'env'; id: string; why: boolean } | null>(null);
  const ongate = (g: Gate, r: Rung, from: string) => { open = { kind: 'gate', g, r, from }; openDialog({ kind: 'custom', label: `Gate ${g.label} into ${r.name}`, body: panel }); };
  const ontok = (t: Tok) => { open = { kind: 'tok', t }; openDialog({ kind: 'custom', label: `${t.svc} ${t.ver}`, body: panel }); };
  const onenv = (id: string, why: boolean) => { open = { kind: 'env', id, why }; openDialog({ kind: 'custom', label: id === 'temporary' ? 'Temporary environments' : id, body: panel }); };
  // the temporary environments' one address (#600 M15l): ?focus=env:temporary opens their section of the environment panel
  let tmpOpened = false;
  $effect(() => { if (F?.env === 'temporary' && !tmpOpened) { tmpOpened = true; onenv('temporary', true); } else if (F?.env !== 'temporary') tmpOpened = false; });

  // lmPreview: hover or focus previews a chip, gate or environment in the line under the map
  let pv = $state('');
  function lmPreview(e: Event) {
    const el = (e.target as Element).closest?.<HTMLElement>('[data-tok], [data-gate], .lm-nb[data-envd]');
    if (!el) return;
    if (el.dataset.tok) { const env = el.closest<HTMLElement>('[data-env]')?.dataset.env; const t = M.toks.find((x) => x.id === el.dataset.tok && (!env || M.rungs[x.k]?.id === env)) ?? M.toks.find((x) => x.id === el.dataset.tok); if (t) pv = `${t.svc} ${t.ver} · ${t.why}${t.pv.slice(0, 2).map(([a, b]) => ` · ${a}: ${b}`).join('')}`; return; }
    if (el.dataset.gate) { const [rid, g, from] = el.dataset.gate.split('|'); const r = M.rungs.find((x) => x.id === rid); const reads = r ? M.ladders.filter((l) => l.path.some((x, i) => i > 0 && l.path[i - 1] === from && x === rid)).map((l) => stepGates(l.name, from, rid)) : []; const gt = reads.flatMap((s) => (s.state === 'known' ? [s] : [])).flatMap((k) => k.gates).find((x) => x.type === g); pv = `${g} · ${gt?.rule ?? (reads.some((s) => s.state === 'loading') ? 'its rule is being read' : reads.some((s) => s.state !== 'known') ? 'Pacto cannot tell its rule' : '')}`; return; }
    const id = el.dataset.envd; if (id === 'temporary') { pv = `Temporary · ${factSaid(fact('delivery.temporary', homeScope()))}`; return; }
    const r = M.rungs.find((x) => x.id === id); if (r) pv = `${r.name} · ${factSaid(fact('delivery.targets', { ...shownSc(), object: r.id }))} · ${r.source}`;
  }
  const leave = (e: Event) => { const el = (e.target as Element).closest?.('[data-tok], [data-gate], .lm-nb[data-envd]'); if (el && !el.contains((e as MouseEvent).relatedTarget as Node)) pv = ''; };
  // the map's key: the mark, then what it means (kit/Legend)
  // audit r3 W32 (RC40): the words come from the one list of marks (kit/marks.ts), each explaining its mark where it sits
  const LM_KEY = [['run', '→', markSays('moving')], ['wait', '⧗', 'changes wait at a step: the number beside it says how many'], ['checks', '', markSays('checks')], ['warn', '▲', markSays('stopped')], ['auto', '', markSays('auto')], ['got', '', markSays('runs')], ['unknown', '', markSays('unknown')]] as const;
</script>

{#snippet panel()}{#if open?.kind === 'gate'}<GateDialog {X} g={open.g} r={open.r} from={open.from} ro />{:else if open?.kind === 'tok'}<TokDialog {X} t={open.t} needs={M.needs} />{:else if open?.kind === 'env'}<EnvPanel {X} id={open.id} first={open.why ? 'definition' : 'live'} temp={M.temp} {ongate} ro />{/if}{/snippet}

<DlvHead cur="inbox" purpose="Where each version is, and what waits." asOf={M.asOf} code={ladderCode(M)} teams={now ? teams : null} />
{#if M.completeness && M.completeness !== 'complete'}<p class="callout warn" role="note">This answer is {M.completeness}{M.hidden ? `: ${plural(M.hidden, 'cluster')} you cannot read` : ''}{M.unreadable.length ? `; some could not be read (${M.unreadable.slice(0, 3).join(', ')}${M.unreadable.length > 3 ? ' and more' : ''})` : ''}. A change missing here is unknown, not absent.</p>{/if}
<p class="more" data-todo-home><a href="#/" data-home-of="todo.view">To decide is on Home</a></p>
<Missing missing={missing} what="the ladders and the counts that depend on them" /><section class="card lm-card" data-drawing aria-labelledby="lm-h"><div class="lm-top"><h2 id="lm-h" class="h4">{M.flat ? 'Environments, no promotion order' : 'Ladders'}{#if !M.flat && narrowed}{' '}<span class="more">the ones your team follows</span>{/if}<!-- one figure, one place (2026-12-29): the ladders are counted in Build > Path to production, their home --></h2>{#if narrowed}<a class="lm-src" data-scopeto="fleet" href={withQ(pathOf(), { show: 'all' })}>show the whole fleet</a>{/if}</div><p class="more lm-def" title="A ladder is the order a change moves through environments."><a href={PATH_HREF}>{viewOnlyFor(may({ owner: PLATFORM, verb: 'edit', what: 'the ladders' })) ? 'See the ladders in Build' : 'Edit ladders in Build'}</a></p><Legend cls="lm-key" aria="Key" items={LM_KEY} key={(x) => x[0]}>{#snippet sample(x)}{#if x[0] === 'checks'}<b class="mt-wait" title="the number of checks on that step">n</b>{:else if x[0] === 'auto'}<svg class="gi" viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 6l8 6-8 6zM12 6l8 6-8 6z"/></svg>{:else if x[0] === 'got' || x[0] === 'unknown'}<i class="lmd lmd-{x[0]}"></i>{:else}<span class="g g-{x[0]}">{x[1]}</span>{/if}{/snippet}{#snippet label(x)}{x[2]}{/snippet}</Legend><div id="lm-host" role="presentation" onpointerover={lmPreview} onfocusin={lmPreview} onpointerout={leave} onfocusout={leave}>{#if M.flat}<div class="lm flat"><div class="lm-flow" data-n={M.rungs.length}>{#each M.rungs as r, k (r.id)}<LmNode {r} {k} {X} {ongate} {ontok} {onenv} />{/each}</div><LmSide temp={M.temp} proposed={M.proposed} dim={false} {onenv} /></div>{:else}<LmMap {X} {F} {ongate} {ontok} /><LmSide temp={M.temp} proposed={M.proposed} dim={!!ladder} {onenv} />{/if}<p class="lm-pv" id="lm-pv" aria-live="polite">{#if pv}{pv}{:else}{pv0()}{/if}</p></div></section>
<!-- #706 B8: every published service no Stage delivers yet, one line plus one chip, with its one deliver step; one whose
     first environment no ladder names says who places it -->
{#if UD.state !== 'known' || UD.total}<section class="sec" aria-labelledby="nd-h" id="dl-undelivered"><h2 id="nd-h">Not delivered yet <span class="more" {...figAttrs('services.undelivered')}><FactFig f={UD} /></span></h2><FactList k="services.undelivered" at={homeScope()} page="dup" per={6} label="the services not delivered yet" cls="nu">{#snippet row(r)}{@const { svc, ver, env, digest } = undeliveredOfRow(r)}<li class="nu-i" data-undelivered={svc}><a class="nu-t" href={detailHref('svc', svc)}><bdi>{svc}</bdi></a><span class="chip">{ver}</span>{#if env}<span class="nu-a"><DeliverFirst {svc} {ver} {env} {digest} /></span>{:else}<span class="nu-a"><a href={PATH_HREF} data-place={svc} aria-label="Place {svc} on the Path to production">Place it</a></span>{/if}</li>{/snippet}</FactList></section>{/if}
<div class="dl-c2">{#if FW.state === 'known' && FW.total}<section class="sec nu-w" aria-labelledby="nw-h" id="dl-waiting"><h2 id="nw-h">Waiting, your requests included <span class="more" {...figAttrs('delivery.waiting')}><FactFig f={FW} /></span></h2><FactList k="delivery.waiting" at={homeScope()} page="dwp" label="the changes waiting" cls="nu">{#snippet row(r)}{@const k = rowText(r)}{@const a = askedOf.get(k)}{@const t = tokOf.get(k)}{#if a}<li class="nu-i warn" data-asked={a.key}><a class="nu-t" href={a.href}>{a.title}<span class="nu-why">{a.why}</span></a></li>{:else if t}{@const w = movesOn(t)}<li class="nu-i warn" data-wait={t.key}><a class="nu-t" href={t.href} title={w.text} data-moves={w.text}>{t.svc}{t.ver ? ` ${t.ver}` : ''} at {envOf(t)}</a>{#if w.act}{@const go = w.act[1]}<!-- R14-14 (RC96): Unfreeze and Why waiting? open an action (a confirm step, a drawer): a button, never a link --><span class="nu-a"><button type="button" class="btn sm" data-moves-act={w.act[0]} onclick={() => (location.hash = go)}>{w.act[0]}</button></span>{/if}</li>{:else}<li class="nu-i warn" data-wait={k}><span class="nu-t">{k}</span></li>{/if}{/snippet}</FactList></section>{:else if FW.state !== 'known' && FW.state !== 'loading'}<section class="sec nu-w" aria-labelledby="nw-h" id="dl-waiting"><h2 id="nw-h">Waiting <span class="more" {...figAttrs('delivery.waiting')}><FactFig f={FW} /></span></h2><p class="more">Pacto cannot tell which changes wait.</p></section>{/if}
{#if FM.state === 'known' && FM.total}<section class="sec" aria-labelledby="nm-h" id="dl-moving"><h2 id="nm-h">Moving now <span class="more" {...figAttrs('delivery.moving')}><FactFig f={FM} /></span></h2><FactList k="delivery.moving" at={homeScope()} page="dmp" label="the changes on their way" cls="nu">{#snippet row(r)}{@const k = rowText(r)}{@const t = tokOf.get(k)}{#if t}<li class="nu-i"><a class="nu-t" href={t.href}>{t.svc}{t.ver ? ` ${t.ver}` : ''} → {envOf(t)}<span class="nu-why">{t.why}</span></a></li>{:else}<li class="nu-i"><span class="nu-t">{k}</span></li>{/if}{/snippet}</FactList></section>{:else if FM.state !== 'known' && FM.state !== 'loading'}<section class="sec" aria-labelledby="nm-h" id="dl-moving"><h2 id="nm-h">Moving now <span class="more" {...figAttrs('delivery.moving')}><FactFig f={FM} /></span></h2><p class="more">Pacto cannot tell which changes are on their way.</p></section>{/if}</div>
{#if M.pacto && now}<div class="folds pself"><Fold title={M.pacto.namespace}>{#snippet summary()}{pactoLine(M.pacto!)}{/snippet}<ul class="rows">{#each M.pacto.stages as s (s.service + s.environment)}<li><a class="t1" href={detailHref('stage', `${s.service}/${s.environment}`)}>{s.service}</a><span class="r"><Sw {...pactoStageSaid(s)} /></span><span class="s">{s.environment}</span></li>{/each}</ul></Fold></div>{/if}
<Cli s="pacto delivery status" mcp="pacto_delivery_status, pacto_delivery_inbox, pacto_delivery_operation_plan" />
