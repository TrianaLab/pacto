<script lang="ts">
  import FoldBtn from '../kit/FoldBtn.svelte';
  // meQueueHTML() (#600 M16 phase 6): Home's to do list beside the 2D map, every item of the attention model
  // (data/attention.svelte.ts) for the scope Home shows, in its three groups: Decide (promotions waiting for a person), Fix
  // (problems, each saying which release it keeps waiting) and Review (agent drafts, sign-offs, repositories with no CI
  // step), with the sum shown. Each item leads with its action and offers Why? and its one primary verb; the row opens the
  // Why? drawer (a Fix) or the page that owns it. A node selected on the map filters the list to it and offers its page.
  import ApAll from '../kit/ApAll.svelte';
  import FixFlow from '../kit/FixFlow.svelte';
  import { G, withQ, pathOf, plural } from '../kit/kit.ts';
  import { svcLink } from '../kit/selection.ts';
  import { decSpec, fixAllSpec, promptOf, type Decision as KitDecision } from '../kit/prompts.ts';
  import { scopeLabel } from '../kit/scope.ts';
  import type { Problem } from '../kit/prompts.ts';
  import { live } from '../../lib/live.svelte.ts';
  import { attention, att, refreshAttention, type Attention, type AttItem } from '../data/attention.svelte.ts';
  import { changing } from '../data/blockFlow.svelte.ts';
  // onhi: hovering or focusing an item lights its service on the map; the first Fix item is lit on arrival.
  // model: the attention answer to draw (the store's by default); near: the node selected on the map narrows the list to
  // it; picked: that node's name and the way back to the whole fleet
  type Props = { probs: Problem[]; done?: { t: string; at: string }[] | null; onhi?: (pk: string | null, pan: boolean) => void; model?: Attention | null; near?: Set<string> | null; picked?: { name: string; external?: boolean; clear: () => void } | null };
  let { probs, done = null, onhi, model, near = null, picked = null }: Props = $props();
  const M = $derived(model !== undefined ? model : attention());
  // a list drawn alone (a test, a page Root does not frame) reads the store itself; every read is cached and shared
  $effect(() => { void live.tick; if (model === undefined) void refreshAttention(); });
  const keep = (x: AttItem) => !near || near.has(x.svc);
  const dec = $derived((M?.decide ?? []).filter(keep));
  const fix = $derived((M?.fix ?? []).filter(keep));
  const rev = $derived((M?.review ?? []).filter((x) => !near || near.has(x.svc)));
  // the first three of Decide and Fix show; the rest fold under Show all
  const SHOWN = 3;
  let all = $state({ decide: false, fix: false });
  const decV = $derived(all.decide ? dec : dec.slice(0, SHOWN));
  const fixV = $derived(all.fix ? fix : fix.slice(0, SHOWN));
  const probOf = (x: AttItem) => (x.finding ? probs.find((p) => p.pk === x.finding!.pk) : undefined);
  const why = (x: AttItem) => (x.finding ? withQ(pathOf(), { drill: x.finding.pk, dp: '', df: '' }) : x.href);
  let cur = $state(-1);
  const rows = $derived(decV.length + fixV.length + rev.length);
  const hiAt = (e: Event, said: boolean) => {
    const li = (e.target as HTMLElement).closest?.('.mq-i') as HTMLElement | null;
    if (!li || (!said && +li.dataset.mq! === cur)) return;
    cur = +li.dataset.mq!;
    sent = fixV[cur - decV.length]?.finding?.pk ?? null;
    onhi?.(sent, false);
    // moving through the list says where you are, "2 of 5: payments-service ..."
    if (said) live.announced = `${cur + 1} of ${rows}: ${li.querySelector('.mq-t')?.textContent ?? ''}`;
  };
  // once, on arrival: a live tick that refreshes the list never moves the map again, unless the lit item left the list
  // (the scope resolved after the first answer, or the item was fixed): then the new top Fix item is lit
  let started = false, sent: string | null = null;
  $effect(() => {
    const top = fix[0]?.finding?.pk;
    if (top && (!started || (sent && !fix.some((p) => p.finding?.pk === sent)))) { started = true; cur = dec.length ? decV.length : 0; sent = top; onhi?.(sent, false); }
  });
  const kd = (d: AttItem): KitDecision => ({ title: d.title, ev: d.why, why: d.why, act: d.acts[0]?.[0], outcome: d.acts[0]?.[1] });
  const fixProbs = $derived(fix.map(probOf).filter((p): p is Problem => !!p));
  // the service a title starts with stays bold: 'payments-service: raise readiness to 80'
  const head = (x: AttItem) => (x.svc && x.title.startsWith(x.svc + ': ') ? [x.svc, x.title.slice(x.svc.length + 2)] : ['', x.title]);
  const WAITS = 'Not keeping a release waiting';
</script>

{#snippet title(x: AttItem)}{@const [b, rest] = head(x)}<span class="mq-t">{#if b}<b><bdi>{b}</bdi></b>: {/if}{rest}</span>{/snippet}
<!-- still reading: busy, and no count, since an unread list is unknown rather than empty -->
<aside id="me-queue" class="mq" aria-labelledby="mq-h" aria-busy={!M && !att.input?.agent} onpointerover={(e) => hiAt(e, false)} onfocusin={(e) => hiAt(e, true)}>
  <h2 id="mq-h" class="visually-hidden">To do</h2>
  {#if picked}{@const n = dec.length + fix.length + rev.length}<div class="mq-pick" role="status" data-mq-pick={picked.name}><span class="mq-pick-t"><b><bdi>{picked.name}</bdi></b>{#if M} · {n} of the {M.total}{/if}</span><a class="btn sm primary" href={svcLink(picked)} data-open>Open {picked.name}</a><button type="button" class="icon-btn" aria-label="Show the whole fleet" data-back onclick={picked.clear}>✕</button></div>{/if}
  {#if !M && att.input?.agent}<p class="more">Agents propose; a person decides, so an agent has no list here.</p>{/if}
  <section class="mq-g" aria-labelledby="mq-decide"><h3 id="mq-decide">Decide {#if M}<span class="more">{dec.length}</span>{/if}</h3>
    {#if dec.length}<ol class="mq-l">{#each decV as d, i (d.key)}<li class="mq-i mq-accent" class:mq-on={i === cur} data-mq={i} data-att={d.key}><a class="mq-main" href={d.href}><span class="g g-ok" aria-hidden="true">◆</span>{@render title(d)}{#if d.why}<span class="mq-why">{d.why}</span>{/if}</a><div class="mq-acts"><a class="btn sm" href={d.href} data-why>Why?</a>{#if d.acts[0]}<button type="button" class="btn sm primary" data-act={d.acts[0][0]}>{d.acts[0][1]}</button>{/if}</div></li>{/each}</ol>
      {#if dec.length > SHOWN}<FoldBtn cls="mq-more" open={all.decide} more="Show {dec.length - SHOWN} more" onclick={() => (all.decide = !all.decide)} />{/if}
    {:else if M && !M.known.decide}<p class="more">Pacto reads no delivery engine here, so the decisions are unknown.</p>{:else if M}<p class="calm"><span class="g g-ok" aria-hidden="true">✓</span> Nothing to decide.</p>{/if}</section>
  <section class="mq-g" aria-labelledby="mq-fix"><h3 id="mq-fix">Fix {#if M}<span class="more">{fix.length}</span>{/if}</h3>
    {#if fix.length}<ol class="mq-l">{#each fixV as x, i (x.key)}{@const p = probOf(x)}<li class="mq-i mq-{p?.sev ?? 'err'}" class:mq-on={decV.length + i === cur} data-mq={decV.length + i} data-att={x.key}><a class="mq-main" href={why(x)}><span class="g g-{p?.sev ?? 'err'} pmark-in" aria-hidden="true">{G[p?.sev ?? 'err']}</span>{@render title(x)}{#if changing.keys.includes(`service:${x.svc}`)}<span class="chip">Changing</span>{/if}<span class="mq-why mq-keeps" class:mq-waits={x.keeps !== WAITS}>{x.keeps}</span></a><div class="mq-acts"><a class="btn sm" href={why(x)} data-why>Why?</a>{#if x.raw}<FixFlow it={x.raw} />{/if}</div></li>{/each}</ol>
      {#if fix.length > SHOWN}<p class="mq-more"><FoldBtn open={all.fix} more="Show all {fix.length}" onclick={() => (all.fix = !all.fix)} /> <ApAll spec={promptOf(fixAllSpec(scopeLabel(), fixProbs, dec.map(kd)))} label="Ask an agent" /></p>{/if}
    {:else if M && !M.known.fix}<p class="more">Pacto could not read the problems, so what to fix is unknown.</p>{:else if M}<p class="calm"><span class="g g-ok" aria-hidden="true">✓</span> Nothing to fix.</p>{/if}</section>
  <section class="mq-g" aria-labelledby="mq-review"><h3 id="mq-review">Review {#if M}<span class="more">{rev.length}</span>{/if}</h3>
    {#if rev.length}<ol class="mq-l">{#each rev as x, i (x.key)}{@const k = decV.length + fixV.length + i}<li class="mq-i mq-accent" class:mq-on={k === cur} data-mq={k} data-att={x.key} data-mqdraft={x.key.startsWith('draft:') ? x.key : undefined}><a class="mq-main" href={x.href}><span class="g g-{x.key === 'review:ci' ? 'warn' : 'ok'}" aria-hidden="true">{x.key === 'review:ci' ? G.warn : '◆'}</span>{@render title(x)}{#if x.why}<span class="mq-why">{x.why}</span>{/if}</a>{#if x.acts[0]}<div class="mq-acts"><button type="button" class="btn sm primary" data-act={x.acts[0][0]}>{x.acts[0][1]}</button></div>{/if}</li>{/each}</ol>
    {:else if M}<p class="calm"><span class="g g-ok" aria-hidden="true">✓</span> Nothing to review.</p>{/if}</section>
  {#if M}<p class="more mq-sum" id="mq-sum">Decide {M.decide.length} + Fix {M.fix.length} + Review {M.review.length} = {M.total} for {M.label}</p>{/if}
  {#if done?.length}<details class="mq-done"><summary>Done today <span class="more">{done.length}</span></summary><ul>{#each done as d, i (i)}<li><span class="g g-ok" aria-hidden="true">✓</span> <span><s>{d.t}</s> <span class="more">· <time datetime={d.at}>{d.at.slice(11, 16)}</time></span></span></li>{/each}</ul></details>{/if}
  <p class="visually-hidden mq-keys">j and k move through the list</p>
</aside>
