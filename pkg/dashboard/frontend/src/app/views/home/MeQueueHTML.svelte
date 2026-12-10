<script lang="ts">
  import { W } from '../../kit/words.ts';
  // meQueueHTML(): beside the map when Home shows your team, every item waiting for you in one list: what
  // to fix (fleet-attention, the biggest payoff first) and what to decide (delivery decisions you may take), with one
  // prompt for all of them.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import ApAll from '../../kit/ApAll.svelte';
  import { G, withQ, pathOf, detailHref, plural } from '../../kit/kit.ts';
  import { probSpec, decSpec, fixAllSpec, promptOf, byPayoff, type Decision as KitDecision } from '../../kit/prompts.ts';
  import { scopeLabel } from '../../kit/scope.ts';
  import type { Problem } from '../../kit/prompts.ts';
  import { reposOf, listPage, type Decision } from '../../data/api/home.ts';
  import { live } from '../../../lib/live.svelte.ts';
  import { readDrafts, draftNeeds } from '../../data/api/drafts.ts';
  import type { NeedsYou } from '../../data/api/delivery.ts';
  import { CI_STEP } from '../../kit/vocab.ts';
  // onhi is meHi: the queue highlights its most important item on the map on arrival, hovering an item
  // highlights it and focusing one flies to it (pan); a decision has no service to show, so it clears the highlight
  let { probs, decisions, done = null, onhi }: { probs: Problem[]; decisions: Decision[] | null; done?: { t: string; at: string }[] | null; onhi?: (pk: string | null, pan: boolean) => void } = $props();
  const fix = $derived(probs.slice().sort(byPayoff));
  const dec = $derived((decisions ?? []).filter((d) => d.mayDecide));
  let cur = $state(-1);
  const hiAt = (e: Event, pan: boolean) => {
    const li = (e.target as HTMLElement).closest?.('.mq-i') as HTMLElement | null;
    if (!li || (!pan && +li.dataset.mq! === cur)) return;
    cur = +li.dataset.mq!;
    sent = fix[cur]?.pk ?? null;
    onhi?.(sent, pan);
    // meHi: moving through the queue says where you are, "2 of 5: payments-service ..."
    if (pan) live.announced = `${cur + 1} of ${rows}: ${li.querySelector('.mq-t')?.textContent ?? ''}`;
  };
  // the agent drafts waiting for a person (#600 M15l): the same lines Needs you lists, under Decide; an unread list adds none
  let drafts = $state<NeedsYou[]>([]);
  $effect(() => { void live.tick; let gone = false; void readDrafts().then((l) => { if (!gone) drafts = draftNeeds(l); }); return () => { gone = true; }; });
  const rows = $derived(Math.min(fix.length, 3) + dec.length + drafts.length);
  // the goal gradient over the visible queue: what was done today against it plus what is left
  const nd = $derived(done?.length ?? 0);
  // a decision's title already starts with its service; the bold name is not repeated
  const rest = (name: string, t: string) => (t.startsWith(name + ' ') ? t.slice(name.length + 1) : t);
  // once, on arrival: a live tick that refreshes the list never moves the map again, unless the highlighted item left
  // the list (the scope resolved after the first answer, or the item was fixed): then the new top item is highlighted
  let started = false, sent: string | null = null;
  $effect(() => {
    if (fix.length && (!started || (sent && !fix.some((p) => p.pk === sent)))) { started = true; cur = 0; sent = fix[0].pk; onhi?.(sent, true); }
  });
  // Review: the adoption gap, the repositories of this scope with a pacto.yaml but no CI run (the Repositories
  // fold's ▲ No CI run segment); a read that fails leaves the item out, never a zero
  // gapN is the read's true total: the read holds at most its first page of names
  let gap = $state<string[] | null>(null);
  let gapN = $state(0);
  $effect(() => { let gone = false; reposOf('', 'gap').then((r) => { if (!gone) { gap = r.rows.map((x) => x.k); gapN = r.total; } }, () => { if (!gone) { gap = null; gapN = 0; } }); return () => { gone = true; }; });
  const gapSpec = $derived(promptOf({ kind: 'repositories', name: (gap ?? []).slice(0, 5).join(', ') + (gapN > 5 ? ` and ${gapN - 5} more` : ''), goal: `Connect Pacto CI in ${plural(gapN, 'repository', 'repositories')} that have a contract but no CI run`,
    ev: (gap ?? []).slice(0, 8).map((k) => `${k}: pacto.yaml present, no CI run`), cmd: 'pacto fleet search --kind repository', mcp: 'pacto_fleet_search, pacto_check',
    steps: [`For each repository, open a pull request that does this: ${CI_STEP}.`, 'Verify with pacto_check that the contract passes before the pull request merges.'] }));
  // the mq-use: a way into the catalog for the first declared service of this scope; a failed read leaves it out
  let useSvc = $state('');
  $effect(() => { let gone = false; listPage('', 1).then((r) => { if (!gone) useSvc = r.rows.find((x) => !x.inferred)?.name ?? ''; }, () => {}); return () => { gone = true; }; });
  const kd = (d: Decision): KitDecision => ({ title: d.title, ev: d.why, why: d.why, act: d.act, outcome: d.outcome });
</script>

<aside id="me-queue" class="mq" data-tour="waiting" aria-labelledby="mq-h" onpointerover={(e) => hiAt(e, false)} onfocusin={(e) => hiAt(e, true)}><div class="mq-head"><h2 id="mq-h">{W.needsYou} <span class="more">{fix.length + dec.length + drafts.length + (gapN ? 1 : 0)}</span></h2>
    <div class="mq-prog" role="img" aria-label="{nd} of {nd + rows} done today"><span class="mq-bar"><i style="inline-size:{Math.round((nd / (nd + rows || 1)) * 100)}%"></i></span><span class="more"><b>{nd} of {nd + rows}</b> done today</span></div>
    <ApAll spec={promptOf(fixAllSpec(scopeLabel(), fix, dec.map(kd)))} /></div>
   <section class="mq-g" aria-labelledby="mq-fix"><h3 id="mq-fix">Fix <span class="more">{fix.length}</span></h3>{#if fix.length}<ol class="mq-l">{#each fix.slice(0, 3) as p, i (p.pk)}<li class="mq-i mq-{p.sev}{i ? '' : ' mq-top'}" class:mq-on={i === cur} data-mq={i}>{#if !i}<span class="mq-flag">Most important</span>{/if}<a class="mq-main" href={detailHref('svc', p.v.name)} title={p.payoff?.text}><span class="g g-{p.sev} pmark-in" aria-hidden="true">{G[p.sev]}</span><span class="mq-t" title={p.text}><b><bdi>{p.v.name}</bdi></b> {p.text.slice(p.v.name.length + 1)}</span>{#if p.v.team}<span class="mq-why">owned by {p.v.team}</span>{/if}</a><code class="mq-cmd" title="Next command: {probSpec(p).cmd}">{probSpec(p).cmd}</code><div class="mq-acts"><a class="btn sm" href={withQ(pathOf(), { drill: p.pk, dp: '' })}>Explain cause</a><AgentPrompt spec={promptOf(probSpec(p))} /></div></li>{/each}</ol>{#if fix.length > 3}<p class="more mq-more"><a href={withQ(pathOf(), { lens: 'problems' })}>{plural(fix.length - 3, 'more to fix', 'more to fix')}</a></p>{/if}{:else}<p class="calm"><span class="g g-ok" aria-hidden="true">✓</span> Nothing to fix.</p>{/if}</section>
   <section class="mq-g" aria-labelledby="mq-decide"><h3 id="mq-decide">Decisions <span class="more">{dec.length + drafts.length}</span></h3>{#if dec.length || drafts.length}<ol class="mq-l">{#each dec as d, i (d.name)}<li class="mq-i mq-accent" class:mq-on={fix.length + i === cur} data-mq={fix.length + i}><a class="mq-main" href="#/delivery/decisions/{encodeURIComponent(d.name)}" title={d.why}><span class="g g-ok" aria-hidden="true">◆</span><span class="mq-t" title={d.title}><b><bdi>{d.service || d.name}</bdi></b> {rest(d.service || d.name, d.title)}</span>{#if d.why}<span class="mq-why">{d.why}</span>{/if}</a><code class="mq-cmd" title="Next command: pacto delivery status">pacto delivery status</code><div class="mq-acts"><button type="button" class="btn sm primary" data-act={d.act}>{d.outcome.split(':')[0]}</button>{#if d.stage}<a class="btn sm" href={d.stage} title="Open the Stage this decision is about">Stage</a>{/if}<AgentPrompt spec={promptOf(decSpec(kd(d)))} /></div></li>{/each}{#each drafts as n, i (n.key)}<li class="mq-i mq-accent" class:mq-on={fix.length + dec.length + i === cur} data-mq={fix.length + dec.length + i} data-mqdraft={n.key}><a class="mq-main" href={n.href} title={n.ev}><span class="g g-ok" aria-hidden="true">◆</span><span class="mq-t" title={n.title}>{n.title}</span><span class="mq-why">{n.ev}</span></a><div class="mq-acts">{#each n.acts as [act, label], j (act)}<button type="button" class="btn sm{j ? '' : ' primary'}" data-act={act}>{label}</button>{/each}</div></li>{/each}</ol>{:else if decisions}<p class="calm"><span class="g g-ok" aria-hidden="true">✓</span> Nothing to decide.</p>{:else}<p class="more">Pacto reads no delivery engine here, so the decisions are unknown.</p>{/if}</section>
   {#if gapN}<section class="mq-g" aria-labelledby="mq-review"><h3 id="mq-review">Review <span class="more">1</span></h3><ol class="mq-l"><li class="mq-i mq-warn" class:mq-on={fix.length + dec.length + drafts.length === cur} data-mq={fix.length + dec.length + drafts.length}><a class="mq-main" href={withQ(pathOf(), { rf: 'gap' })} title="Connect them so every push is checked before it ships"><span class="g g-warn" aria-hidden="true">{G.warn}</span><span class="mq-t" title="{plural(gapN, 'repository', 'repositories')} {gapN === 1 ? 'has' : 'have'} a contract but no CI run"><b><bdi>{plural(gapN, 'repository', 'repositories')}</bdi></b> {gapN === 1 ? 'has' : 'have'} a contract but no CI run</span><span class="mq-why">To check each push, {CI_STEP}</span></a><code class="mq-cmd" title="Next command: pacto fleet search --kind repository">pacto fleet search --kind repository</code><div class="mq-acts"><AgentPrompt spec={gapSpec} /></div></li></ol></section>{/if}
   {#if done?.length}<details class="mq-done"><summary>Done today <span class="more">{done.length}</span></summary><ul>{#each done as d, i (i)}<li><span class="g g-ok" aria-hidden="true">✓</span> <span><s>{d.t}</s> <span class="more">· <time datetime={d.at}>{d.at.slice(11, 16)}</time></span></span></li>{/each}</ul></details>{/if}
   <p class="visually-hidden mq-keys">j and k move through the list; a copies the agent prompt of the focused item</p>{#if useSvc}<p class="more mq-use"><a href={withQ('#/offerings', { svc: useSvc })}>{W.requestOffering} for one of your services</a></p>{/if}</aside>
