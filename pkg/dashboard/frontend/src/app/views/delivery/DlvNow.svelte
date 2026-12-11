<script lang="ts">
  import Fold from '../../kit/Fold.svelte';
  // dlvNow(): Delivery as a live map. The answer line, the environments in promotion order with the gates on
  // each step and the changes moving through, Pacto's own services folded apart, what needs you and what just happened.
  import DlvHead from './DlvHead.svelte';
  import LmSum from './LmSum.svelte';
  import LmMap from './LmMap.svelte';
  import LmNode from './LmNode.svelte';
  import LmSide from './LmSide.svelte';
  import NuRow from './NuRow.svelte';
  import DlvEntryS from './DlvEntryS.svelte';
  import GateDialog from './GateDialog.svelte';
  import TokDialog from './TokDialog.svelte';
  import EnvPanel from './EnvPanel.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { PV0, lmTick, ladderCode, mFocus, ladSrc, type MapX } from './delivery.ts';
  import { plural, detailHref } from '../../kit/kit.ts';
  import { openDialog } from '../../ui.svelte.ts';
  import { resumeDraft } from '../../data/api/drafts.ts';
  import { attention, partOf } from '../../data/attention.svelte.ts';
  import { takeFocus, pactoLine, type DlvModel, type Gate, type HEntry, type Rung, type Tok } from '../../data/api/delivery.ts';
  import type { Route } from '../../router.ts';
  let { M, recent, stages = null, route, teams = null, passed = {} }: { M: DlvModel; recent: HEntry[]; stages?: number | null; route: Route; teams?: string[] | null; passed?: Record<string, number> } = $props();
  // what this page lists for you is a part of the one attention answer (Home's): the items of it this page acts on; a
  // held change (an errored operation, a frozen Stage) is a delivery state, listed under Waiting and never counted
  const A = $derived(attention());
  const mine = $derived(partOf(M.needs.filter((n) => !n.held), A));
  const waiting = $derived(M.needs.filter((n) => n.held));
  const X = $derived<MapX>({ rungs: M.rungs, ladders: M.ladders, toks: M.toks, flat: M.flat, passed });
  const ladder = $derived(route.query.get('ladder') || '');
  const now = $derived(!route.seg[1]);
  // back from the signing login a draft's publish asked for: publish it once
  $effect(() => { if (route.query.get('draft')) void resumeDraft(route.query); });
  const F = $derived(mFocus(route.query.get('focus') || ''));
  // lmTick on the real poll: a live update re-reads the model in place and each moved chip glides
  // Only a live update of the same page glides: a route change (Now to Stages, a new focus) lays the map out afresh, and a
  // 1.1 s glide across a new layout draws chips over one another.
  let play: (() => void) | null = null;
  let at = '';
  $effect.pre(() => { void M; const here = route.path + '?' + route.query; play = here === at ? lmTick() : null; at = here; });
  $effect(() => { void M; play?.(); play = null; moveFocus(); });
  // after a decision the moved chip takes focus; on phones, where the map is a list, its environment
  function moveFocus() {
    const k = takeFocus(); const t = k && M.toks.find((x) => x.key === k); if (!t) return;
    const chip = [...document.querySelectorAll<HTMLElement>('#lm-host [data-tok]')].find((e) => e.dataset.tok === t.id && e.checkVisibility?.());
    const env = M.rungs[t.k]?.id; const st = env ? [...document.querySelectorAll<HTMLElement>('#lm-host [data-mst]')].find((e) => e.dataset.mst === env && e.checkVisibility?.()) : undefined;
    (chip ?? st)?.focus({ preventScroll: false });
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
    if (el.dataset.gate) { const [rid, g, from] = el.dataset.gate.split('|'); const r = M.rungs.find((x) => x.id === rid); const gt = r && M.ladders.flatMap((l) => l.gates[`${from}>${rid}`] ?? []).find((x) => x.type === g); pv = `${g} · ${gt?.rule ?? ''}`; return; }
    const id = el.dataset.envd; if (id === 'temporary') { pv = `Temporary · ${plural(M.temp.length, 'environment')}`; return; }
    const r = M.rungs.find((x) => x.id === id); if (r) pv = `${r.name} · ${plural(r.envs.length, 'target')} · ${r.source}`;
  }
  const leave = (e: Event) => { const el = (e.target as Element).closest?.('[data-tok], [data-gate], .lm-nb[data-envd]'); if (el && !el.contains((e as MouseEvent).relatedTarget as Node)) pv = ''; };
</script>

{#snippet panel()}{#if open?.kind === 'gate'}<GateDialog {X} g={open.g} r={open.r} from={open.from} />{:else if open?.kind === 'tok'}<TokDialog {X} t={open.t} needs={M.needs} />{:else if open?.kind === 'env'}<EnvPanel {X} id={open.id} first={open.why ? 'definition' : 'live'} temp={M.temp} {ongate} />{/if}{/snippet}

<!-- Now (no tab): the Showing filter in the header row and the Pacto itself fold; the Stages and autonomy tabs are the map alone, as the -->
<DlvHead cur="inbox" purpose="Where every change is, live." asOf={M.asOf} code={ladderCode(M)} teams={now ? teams : null} />
<p class="lm-sum" id="dl-ans"><LmSum {M} /></p>
{#if M.completeness && M.completeness !== 'complete'}<p class="callout warn" role="note">This answer is {M.completeness}{M.hidden ? `: ${plural(M.hidden, 'cluster')} you cannot read` : ''}{M.unreadable.length ? `; ${M.unreadable.length} could not be read` : ''}. A change missing here is unknown, not absent.</p>{/if}
<section class="card lm-card" aria-labelledby="lm-h"><div class="lm-top"><h2 id="lm-h" class="h4">{M.flat ? 'Environments, no promotion order' : `Environments in promotion order · ${plural(M.ladders.length, 'ladder')}`}</h2><a class="lm-src" href="#/build/environments" title={M.seed ? 'Nobody published a platform map yet: the ladders are the seed the installation settings give. Publish it in Build, Environments.' : M.ladders[0]?.source}>{M.seed ? 'Ladders · a seed, not published yet' : M.ladders[0] ? `Ladders · ${ladSrc(M.ladders[0].source)}` : 'Ladders · none declared'}</a></div><p class="lm-key" aria-label="Key"><span><span class="g g-run" aria-hidden="true">→</span>moving</span><span><span class="g g-wait" aria-hidden="true">⧗</span>waits</span><span><span class="g g-warn" aria-hidden="true">▲</span>held</span><span><svg class="gi" viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M3 6l8 6-8 6zM12 6l8 6-8 6z"/></svg>on its own</span><span><i class="lmd lmd-got"></i>has it</span><span><i class="lmd lmd-unknown"></i>unknown</span></p><div id="lm-host" role="presentation" onpointerover={lmPreview} onfocusin={lmPreview} onpointerout={leave} onfocusout={leave}>{#if M.flat}<div class="lm flat"><div class="lm-flow" data-n={M.rungs.length}>{#each M.rungs as r, k (r.id)}<LmNode {r} {k} {X} {ongate} {ontok} {onenv} />{/each}</div><LmSide temp={M.temp} proposed={M.proposed} dim={false} {onenv} /></div>{:else}<LmMap {X} {F} {ongate} {ontok} /><LmSide temp={M.temp} proposed={M.proposed} dim={!!ladder} {onenv} />{/if}<p class="lm-pv" id="lm-pv" aria-live="polite">{#if pv}{pv}{:else}{PV0}{/if}</p></div></section>
{#if M.pacto && now}<div class="folds pself"><Fold title={M.pacto.namespace}>{#snippet summary()}{pactoLine(M.pacto!)}{/snippet}<ul class="rows">{#each M.pacto.stages as s (s.service + s.environment)}<li><a class="t1" href={detailHref('stage', `${s.service}/${s.environment}`)}>{s.service}</a><span class="r"><span class="stw"><span class="g g-{s.verified ? 'ok' : 'unknown'}" aria-hidden="true">{s.verified ? '✓' : '?'}</span>{s.version || 'version unknown'} {s.verified ? 'verified' : 'not verified yet'}</span></span><span class="s">{s.environment}</span></li>{/each}</ul></Fold></div>{/if}
{#if mine.length}<section class="sec nu-s" aria-labelledby="nu-h"><h2 id="nu-h">Needs you <span class="more" id="nu-n">{mine.length}</span>{#if A}<span class="more"> of {A.label}'s {A.total} to do</span>{/if}</h2><ul class="nu">{#each mine as n, k (n.key)}<NuRow {n} top={k === 0} />{/each}</ul></section>{/if}
{#if waiting.length}<section class="sec nu-w" aria-labelledby="nw-h"><h2 id="nw-h">Waiting <span class="more">{waiting.length}</span></h2><ul class="nu">{#each waiting as n (n.key)}<NuRow {n} top={false} />{/each}</ul></section>{/if}
<section class="sec" aria-labelledby="jh-h"><h2 id="jh-h">Just now</h2><ol class="hl3" id="dl-hist">{#each recent.slice(0, 3) as h, i (i)}<DlvEntryS {h} />{/each}</ol>{#if !recent.length}<p class="more">No change recorded yet.</p>{/if}<p><a href="#/delivery/history">All history</a>{#if stages != null} <span class="more">{plural(stages, 'change')}</span>{/if}</p></section>
<Cli s="pacto delivery status" mcp="pacto_delivery_status, pacto_delivery_inbox, pacto_delivery_operation_plan" />
