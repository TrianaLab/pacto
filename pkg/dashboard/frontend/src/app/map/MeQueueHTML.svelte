<script lang="ts">
  import { W } from '../kit/words.ts';
  // meQueueHTML(): beside the map, every item of the attention model (data/attention.svelte.ts) for the scope Home shows,
  // in its three groups with counts that visibly add up: Decide (promotions waiting for a person), Fix (problems, each
  // saying which release it keeps waiting) and Review (agent drafts, sign-offs, repositories with no CI run).
  import AgentPrompt from '../AgentPrompt.svelte';
  import ApAll from '../kit/ApAll.svelte';
  import { G, withQ, pathOf, plural } from '../kit/kit.ts';
  import { probSpec, decSpec, fixAllSpec, promptOf, type Decision as KitDecision } from '../kit/prompts.ts';
  import { scopeLabel } from '../kit/scope.ts';
  import type { Problem } from '../kit/prompts.ts';
  import { firstDeclared, type Decision } from '../data/api/home.ts';
  import { live } from '../../lib/live.svelte.ts';
  import { attention, att, refreshAttention, type Attention, type AttItem } from '../data/attention.svelte.ts';
  import { changing } from '../data/blockFlow.svelte.ts';
  // onhi is meHi: the queue highlights its most important item on the map on arrival, hovering an item
  // highlights it and focusing one flies to it (pan); a decision has no service to show, so it clears the highlight.
  // model: the attention answer to draw (the store's by default); near: a selected node narrows it to these services.
  let { probs, decisions = null, done = null, onhi, model, near = null }: { probs: Problem[]; decisions?: Decision[] | null; done?: { t: string; at: string }[] | null; onhi?: (pk: string | null, pan: boolean) => void; model?: Attention | null; near?: Set<string> | null } = $props();
  const M = $derived(model !== undefined ? model : attention());
  // a queue drawn alone (a test, a page Root does not frame) reads the store itself; every read is cached and shared
  $effect(() => { void live.tick; if (model === undefined) void refreshAttention(); });
  const keep = (x: AttItem) => !near || near.has(x.svc);
  const fix = $derived((M?.fix ?? []).filter(keep));
  const dec = $derived((M?.decide ?? []).filter(keep));
  const rev = $derived((M?.review ?? []).filter((x) => !near || !x.svc || near.has(x.svc)));
  // the prompt of a Fix item is its problem's, when the map's list holds it
  const probOf = (x: AttItem) => (x.finding ? probs.find((p) => p.pk === x.finding!.pk) : undefined);
  let cur = $state(-1);
  const hiAt = (e: Event, pan: boolean) => {
    const li = (e.target as HTMLElement).closest?.('.mq-i') as HTMLElement | null;
    if (!li || (!pan && +li.dataset.mq! === cur)) return;
    cur = +li.dataset.mq!;
    sent = fix[cur - dec.length]?.finding?.pk ?? null;
    onhi?.(sent, pan);
    // meHi: moving through the queue says where you are, "2 of 5: payments-service ..."
    if (pan) live.announced = `${cur + 1} of ${rows}: ${li.querySelector('.mq-t')?.textContent ?? ''}`;
  };
  const rows = $derived(dec.length + Math.min(fix.length, 3) + rev.length);
  // once, on arrival: a live tick that refreshes the list never moves the map again, unless the highlighted item left
  // the list (the scope resolved after the first answer, or the item was fixed): then the new top Fix item is highlighted
  let started = false, sent: string | null = null;
  $effect(() => {
    const top = fix[0]?.finding?.pk;
    if (top && (!started || (sent && !fix.some((p) => p.finding?.pk === sent)))) { started = true; cur = dec.length; sent = top; onhi?.(sent, false); }
  });
  // the mq-use: a way into the catalog for the first declared service of this scope; a failed read leaves it out
  let useSvc = $state('');
  $effect(() => { let gone = false; firstDeclared().then((n) => { if (!gone) useSvc = n; }, () => {}); return () => { gone = true; }; });
  const kd = (d: AttItem): KitDecision => ({ title: d.title, ev: d.why, why: d.why, act: d.acts[0]?.[0], outcome: d.acts[0]?.[1] });
  // the decision a prompt cites, from the map's read when it holds it
  const fullDec = (d: AttItem) => decisions?.find((x) => x.act === d.acts[0]?.[0]);
  const fixProbs = $derived(fix.map(probOf).filter((p): p is Problem => !!p));
  // a name the title starts with stays bold
  const head = (x: AttItem) => (x.svc && x.title.startsWith(x.svc + ' ') ? [x.svc, x.title.slice(x.svc.length + 1)] : ['', x.title]);
</script>

<aside id="me-queue" class="mq" aria-labelledby="mq-h" onpointerover={(e) => hiAt(e, false)} onfocusin={(e) => hiAt(e, true)}><div class="mq-head"><h2 id="mq-h">{W.needsYou} {#if M}<span class="more" id="mq-n">{M.total}</span>{/if}</h2>
    {#if M}<p class="more mq-sum" id="mq-sum">Decide {M.decide.length} + Fix {M.fix.length} + Review {M.review.length} = {M.total} for {M.label}</p>{:else if att.input?.agent}<p class="more">Agents propose; a person decides, so an agent has no list here.</p>{/if}
    <ApAll spec={promptOf(fixAllSpec(scopeLabel(), fixProbs, dec.map(kd)))} /></div>
   <section class="mq-g" aria-labelledby="mq-decide"><h3 id="mq-decide">Decide <span class="more">{dec.length}</span></h3>{#if dec.length}<ol class="mq-l">{#each dec as d, i (d.key)}{@const [b, rest] = head(d)}{@const fd = fullDec(d)}<li class="mq-i mq-accent" class:mq-on={i === cur} data-mq={i} data-att={d.key}><a class="mq-main" href={d.href} title={d.why}><span class="g g-ok" aria-hidden="true">◆</span><span class="mq-t" title={d.title}>{#if b}<b><bdi>{b}</bdi></b> {/if}{rest}</span>{#if d.why}<span class="mq-why">{d.why}</span>{/if}</a><div class="mq-acts">{#each d.acts as [act, label], j (act)}<button type="button" class="btn sm{j ? '' : ' primary'}" data-act={act}>{label}</button>{/each}{#if fd?.stage}<a class="btn sm" href={fd.stage} title="Open the Stage this decision is about">Stage</a>{/if}<AgentPrompt spec={promptOf(decSpec(kd(d)))} /></div></li>{/each}</ol>{:else if M && !M.known.decide}<p class="more">Pacto reads no delivery engine here, so the decisions are unknown.</p>{:else if M}<p class="calm"><span class="g g-ok" aria-hidden="true">✓</span> Nothing to decide.</p>{/if}</section>
   <section class="mq-g" aria-labelledby="mq-fix"><h3 id="mq-fix">Fix <span class="more">{fix.length}</span></h3>{#if fix.length}<ol class="mq-l">{#each fix.slice(0, 3) as x, i (x.key)}{@const p = probOf(x)}{@const [b, rest] = head(x)}<li class="mq-i mq-{p?.sev ?? 'err'}{i ? '' : ' mq-top'}" class:mq-on={dec.length + i === cur} data-mq={dec.length + i} data-att={x.key}>{#if !i}<span class="mq-flag">Most important</span>{/if}<a class="mq-main" href={x.href} title={p?.payoff?.text}><span class="g g-{p?.sev ?? 'err'} pmark-in" aria-hidden="true">{G[p?.sev ?? 'err']}</span><span class="mq-t" title={x.title}>{#if b}<b><bdi>{b}</bdi></b> {/if}{rest}</span>{#if changing.keys.includes(`service:${x.svc}`)}<span class="chip">Changing</span>{/if}<span class="mq-why mq-keeps">{x.keeps}</span>{#if x.finding?.owner}<span class="mq-why">owned by {x.finding.owner}</span>{/if}</a>{#if p}<code class="mq-cmd" title="Next command: {probSpec(p).cmd}">{probSpec(p).cmd}</code>{/if}<div class="mq-acts">{#if x.finding}<a class="btn sm" href={withQ(pathOf(), { drill: x.finding.pk, dp: '' })}>Explain cause</a>{/if}{#if p}<AgentPrompt spec={promptOf(probSpec(p))} />{/if}</div></li>{/each}</ol>{#if fix.length > 3}<p class="more mq-more"><a href={withQ(pathOf(), { lens: 'problems' })}>{plural(fix.length - 3, 'more to fix', 'more to fix')}</a></p>{/if}{:else if M && !M.known.fix}<p class="more">Pacto could not read the problems, so what to fix is unknown.</p>{:else if M}<p class="calm"><span class="g g-ok" aria-hidden="true">✓</span> Nothing to fix.</p>{/if}</section>
   <section class="mq-g" aria-labelledby="mq-review"><h3 id="mq-review">Review <span class="more">{rev.length}</span></h3>{#if rev.length}<ol class="mq-l">{#each rev as x, i (x.key)}<li class="mq-i mq-accent" class:mq-on={dec.length + Math.min(fix.length, 3) + i === cur} data-mq={dec.length + Math.min(fix.length, 3) + i} data-att={x.key} data-mqdraft={x.key.startsWith('draft:') ? x.key : undefined}><a class="mq-main" href={x.href} title={x.why}><span class="g g-{x.key === 'review:ci' ? 'warn' : 'ok'}" aria-hidden="true">{x.key === 'review:ci' ? G.warn : '◆'}</span><span class="mq-t" title={x.title}>{x.title}</span>{#if x.why}<span class="mq-why">{x.why}</span>{/if}</a><div class="mq-acts">{#each x.acts as [act, label], j (act)}<button type="button" class="btn sm{j ? '' : ' primary'}" data-act={act}>{label}</button>{/each}</div></li>{/each}</ol>{:else if M}<p class="calm"><span class="g g-ok" aria-hidden="true">✓</span> Nothing to review.</p>{/if}</section>
   {#if done?.length}<details class="mq-done"><summary>Done today <span class="more">{done.length}</span></summary><ul>{#each done as d, i (i)}<li><span class="g g-ok" aria-hidden="true">✓</span> <span><s>{d.t}</s> <span class="more">· <time datetime={d.at}>{d.at.slice(11, 16)}</time></span></span></li>{/each}</ul></details>{/if}
   <p class="visually-hidden mq-keys">j and k move through the list; a copies the agent prompt of the focused item</p>{#if useSvc}<p class="more mq-use"><a href={withQ('#/offerings', { svc: useSvc })}>{W.requestOffering} for one of your services</a></p>{/if}</aside>
