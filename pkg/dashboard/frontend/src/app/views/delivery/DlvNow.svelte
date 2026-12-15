<script lang="ts">
  import Fold from '../../kit/Fold.svelte';
  import FoldBtn from '../../kit/FoldBtn.svelte';
  // dlvNow() (#600 M16 phase 8): Delivery Now, read-only. In order: To decide (Approve and Reject, one Ask an agent),
  // Waiting (what each change waits for, and what moves it on), Moving now, then the ladders the Showing team follows
  // drawn live (the map), and Pacto's own services folded apart. Every edit lives in Build's Path to production.
  import DlvHead from './DlvHead.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import LmMap from './LmMap.svelte';
  import LmNode from './LmNode.svelte';
  import LmSide from './LmSide.svelte';
  import GateDialog from './GateDialog.svelte';
  import TokDialog from './TokDialog.svelte';
  import EnvPanel from './EnvPanel.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { PV0, lmTick, ladderCode, mFocus, movesOn, PATH_HREF, type MapX } from './delivery.ts';
  import { plural, detailHref, withQ, pathOf } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { readMap } from '../../data/api/arrives.ts';
  import { showParam } from '../../kit/scope.ts';
  import { openDialog } from '../../ui.svelte.ts';
  import { resumeDraft } from '../../data/api/drafts.ts';
  import { attention, partOf } from '../../data/attention.svelte.ts';
  import { takeFocus, pactoLine, type DlvModel, type Gate, type Rung, type Tok } from '../../data/api/delivery.ts';
  import type { Route } from '../../router.ts';
  let { M, route, teams = null, passed = {} }: { M: DlvModel; route: Route; teams?: string[] | null; passed?: Record<string, number> } = $props();
  // To decide is the Decide part of the one attention answer (Home's): promotions only, each with Approve and Reject.
  // Until that answer is read (and for an agent, who has none), the promotions this person may decide.
  const A = $derived(attention());
  type Row = { key: string; title: string; why: string; href: string; acts: [string, string][] };
  const decide = $derived<Row[]>(A ? A.decide.map((d) => ({ key: d.key, title: `${d.svc} ${d.ver} → ${d.env}`.replace(/\s+/g, ' '), why: d.why, href: d.href, acts: d.acts })) : partOf(M.needs.filter((n) => !n.held && n.acts.some(([a]) => a.startsWith('hold:'))), A).map((n) => ({ key: n.key, title: n.title, why: '', href: n.href, acts: n.acts })));
  // a change only a person holds back, nearest to production first; one a gate keeps waiting after them
  const rank = (d: Row) => (d.why.startsWith('Waiting for a person') ? 0 : 2) + (/→ \S*prod/.test(d.title) ? 0 : 1);
  const decideV = $derived([...decide].sort((a, b) => rank(a) - rank(b)));
  let all = $state(false);
  const SHOW = 5;
  // Waiting: every change the map draws stopped (a frozen Stage, a failing check, a paused promoter, a failed change),
  // once each; Moving now: the changes on their way
  const waiting = $derived([...new Map(M.toks.filter((t) => t.st === 'held').map((t) => [t.key, t])).values()]);
  const moving = $derived(M.toks.filter((t) => t.st === 'running' || t.st === 'moving'));
  const envOf = (t: Tok) => M.rungs[t.k]?.name ?? '';
  const ask = $derived(promptOf({ kind: 'Delivery', name: 'To decide', goal: 'Explain each promotion waiting for a person and what approving it does', ev: decide.map((d) => `${d.title}: ${d.why}`), codes: [], cmd: 'pacto delivery inbox', mcp: 'pacto_delivery_inbox, pacto_delivery_explain', steps: ['Read each waiting promotion with pacto_delivery_explain.', 'Say who it breaks, if anyone, and who is asked.', 'Stop there: a person approves or rejects.'] }));
  // the ladders: how many of the published platform map's the Showing team follows
  let total = $state<number | null>(null);
  $effect(() => { void readMap().then((m) => (total = m?.ladders.length ?? null)); });
  const scoped = $derived.by(() => { void route; return showParam() !== 'all'; });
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

{#snippet panel()}{#if open?.kind === 'gate'}<GateDialog {X} g={open.g} r={open.r} from={open.from} ro />{:else if open?.kind === 'tok'}<TokDialog {X} t={open.t} needs={M.needs} />{:else if open?.kind === 'env'}<EnvPanel {X} id={open.id} first={open.why ? 'definition' : 'live'} temp={M.temp} {ongate} ro />{/if}{/snippet}

<DlvHead cur="inbox" purpose="What is moving to production, and what needs you." asOf={M.asOf} code={ladderCode(M)} teams={now ? teams : null} />
{#if M.completeness && M.completeness !== 'complete'}<p class="callout warn" role="note">This answer is {M.completeness}{M.hidden ? `: ${plural(M.hidden, 'cluster')} you cannot read` : ''}{M.unreadable.length ? `; ${M.unreadable.length} could not be read` : ''}. A change missing here is unknown, not absent.</p>{/if}
<section class="sec nu-s" aria-labelledby="nu-h" id="dl-decide" data-ap-one><h2 id="nu-h">To decide <span class="more" id="nu-n">{decide.length}</span>{#if A}{' '}<span class="more">(the Decide part of {A.label}'s {A.total})</span>{/if}{#if decide.length}<AgentPrompt spec={ask} />{/if}</h2>
  {#if decide.length}<ul class="nu">{#each all ? decideV : decideV.slice(0, SHOW) as d, k (d.key)}<li class="nu-i" class:nu-top={k === 0} data-card="approve:{d.key}"><a class="nu-t" href={d.href}>{d.title}{#if d.why}<span class="nu-why">{d.why}</span>{/if}</a><span class="nu-a">{#each [...d.acts].reverse() as [a, l] (a)}<button type="button" class="btn sm{k === 0 && l === 'Approve' ? ' primary' : ''}" data-act={a}>{l}</button>{/each}</span></li>{/each}</ul>{#if decide.length > SHOW}<p><FoldBtn open={all} more="Show {decide.length - SHOW} more" onclick={() => (all = !all)} /></p>{/if}
  {:else}<p class="more">Nothing waits for your decision.</p>{/if}</section>
<div class="dl-c2">{#if waiting.length}<section class="sec nu-w" aria-labelledby="nw-h" id="dl-waiting"><h2 id="nw-h">Waiting <span class="more">{waiting.length}</span></h2><ul class="nu">{#each waiting as t (t.key)}{@const w = movesOn(t)}<li class="nu-i warn" data-wait={t.key}><a class="nu-t" href={t.href}>{t.svc}{t.ver ? ` ${t.ver}` : ''} at {envOf(t)}<span class="nu-why" data-moves>{w.text}</span></a>{#if w.act}<span class="nu-a"><a class="btn sm" href={w.act[1]}>{w.act[0]}</a></span>{/if}</li>{/each}</ul></section>{/if}
{#if moving.length}<section class="sec" aria-labelledby="nm-h" id="dl-moving"><h2 id="nm-h">Moving now <span class="more">{moving.length}</span></h2><ul class="nu">{#each moving as t (t.key + t.id)}<li class="nu-i"><a class="nu-t" href={t.href}>{t.svc}{t.ver ? ` ${t.ver}` : ''} → {envOf(t)}<span class="nu-why">{t.why}</span></a></li>{/each}</ul></section>{/if}</div>
<section class="card lm-card" aria-labelledby="lm-h"><div class="lm-top"><h2 id="lm-h" class="h4">{M.flat ? 'Environments, no promotion order' : 'Ladders'}{#if !M.flat}{' '}<span class="more">{total != null && scoped && M.ladders.length < total ? `${M.ladders.length} of ${total}, the ones your team follows` : plural(M.ladders.length, 'ladder')}</span>{/if}</h2>{#if total != null && scoped && M.ladders.length < total}<a class="lm-src" href={withQ(pathOf(), { show: 'all' })}>Show all</a>{/if}</div><p class="more lm-def">A ladder is the order a change moves through environments. <a href={PATH_HREF}>Edit ladders in Build</a></p><p class="lm-key" aria-label="Key"><span><span class="g g-run" aria-hidden="true">→</span>moving</span><span data-key="wait"><span class="g g-wait" aria-hidden="true">⧗ 3</span>3 changes wait at a step</span><span data-key="checks"><b class="mt-wait">6 +1</b>checks on a step: 6 the platform sets, 1 a service adds</span><span><span class="g g-warn" aria-hidden="true">▲</span>stopped</span><span><svg class="gi" viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M3 6l8 6-8 6zM12 6l8 6-8 6z"/></svg>on its own</span><span><i class="lmd lmd-got"></i>has it</span><span><i class="lmd lmd-unknown"></i>unknown</span></p><div id="lm-host" role="presentation" onpointerover={lmPreview} onfocusin={lmPreview} onpointerout={leave} onfocusout={leave}>{#if M.flat}<div class="lm flat"><div class="lm-flow" data-n={M.rungs.length}>{#each M.rungs as r, k (r.id)}<LmNode {r} {k} {X} {ongate} {ontok} {onenv} />{/each}</div><LmSide temp={M.temp} proposed={M.proposed} dim={false} {onenv} /></div>{:else}<LmMap {X} {F} {ongate} {ontok} /><LmSide temp={M.temp} proposed={M.proposed} dim={!!ladder} {onenv} />{/if}<p class="lm-pv" id="lm-pv" aria-live="polite">{#if pv}{pv}{:else}{PV0}{/if}</p></div></section>
{#if M.pacto && now}<div class="folds pself"><Fold title={M.pacto.namespace}>{#snippet summary()}{pactoLine(M.pacto!)}{/snippet}<ul class="rows">{#each M.pacto.stages as s (s.service + s.environment)}<li><a class="t1" href={detailHref('stage', `${s.service}/${s.environment}`)}>{s.service}</a><span class="r"><span class="stw"><span class="g g-{s.verified ? 'ok' : 'unknown'}" aria-hidden="true">{s.verified ? '✓' : '?'}</span>{s.version || 'version unknown'} {s.verified ? 'verified' : 'not verified yet'}</span></span><span class="s">{s.environment}</span></li>{/each}</ul></Fold></div>{/if}
<Cli s="pacto delivery status" mcp="pacto_delivery_status, pacto_delivery_inbox, pacto_delivery_operation_plan" />
