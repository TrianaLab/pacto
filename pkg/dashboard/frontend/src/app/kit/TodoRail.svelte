<script lang="ts">
  import { atHomeOf } from '../data/facts.registry.ts';
  import { glyphOf } from '../data/states.ts';
  import Act from './Act.svelte';
  import Missing from './Missing.svelte';
  import FoldBtn from './FoldBtn.svelte';
  import Calm from './Calm.svelte';
  import WhyLink from './WhyLink.svelte';
  import AgentPrompt from '../AgentPrompt.svelte';
  import type { PromptSpec } from '../ui.svelte.ts';
  // The to do rail (#600 M16 phase 13d), the one rendering of a to do list: Home's above the 2D map beside the key figures, and an entity
  // page's (service, team, Stage, offering for its owner) beside that page's main drawing, every item of the attention model
  // (data/attention.svelte.ts) for the scope Home shows, in its three groups: Decide (promotions waiting for a person), Fix
  // (problems, each saying which release it keeps waiting) and Review (agent drafts, sign-offs, repositories with no CI
  // step), with the sum shown. Each item leads with its action and offers one small button, the first row's the
  // primary (direction A): a Fix its Why?, a decision its verb (its row already opens it, so a Why? there said the same
  // twice). The row opens the Why? drawer (a Fix) or the page that owns it. A node selected on the map filters the list
  // to it and offers its page.
  // On an entity page the rail is that entity's slice of the same answer, counted as Home counts it ('3 of the payments
  // team's 28'); with a drawing it lays the two out side by side on wide screens and the rail above on narrow ones.
  // Delivery's To decide is the Decide part alone (decide): its items in the page's order and one Ask an agent for the whole
  // list in its header. A decision is made on its own page only (flow audit C2, D7): a Decide row's button is Review, which
  // opens that page, never an Approve dialog over the rail.
  import type { Snippet } from 'svelte';
  import ApAll from './ApAll.svelte';
  import ModelRail from './ModelRail.svelte';
  import FixFlow from './FixFlow.svelte';
  import ChangeSum from './ChangeSum.svelte';
  import { withQ, pathOf, localStamp, pageParam } from './kit.ts';
  import Pager from './Pager.svelte';
  import Ago from './Ago.svelte';
  import { actorWord } from '../../lib/format.ts';
  import { fixAllSpec, promptOf, type Decision as KitDecision } from './prompts.ts';
  import { scopeLabel } from './scope.ts';
  import type { Problem } from './prompts.ts';
  import { problemsOf } from '../data/delivery.ts';
  import { live } from '../../lib/live.svelte.ts';
  import Waiting from './Waiting.svelte';
  import { decideRead, attention, att, badge, refreshAttention, replacedSaid, sumSaid, fixKey, DECIDE_ORDER, inDecideOrder, rowItem, type Attention, type AttItem } from '../data/attention.svelte.ts';
  import { todoKeyOfRow, rowText } from '../data/factRows.ts';
  import { teamSaid } from '../data/shell/identity.ts';
  import { figAttrs, type FigId } from '../data/figures.ts';
  import FactFig from './FactFig.svelte';
  import { fact, factSaid, factsSettled, type Fact, type FactRow, type ViewScope as FactAt } from '../data/fact.svelte.ts';
  import { attFactScope, ownFactScope } from '../data/shell/home.ts';
  import { changing } from '../data/blockFlow.svelte.ts';
  import { ui, nav } from '../ui.svelte.ts';
  import { nextStep } from '../PageHeader.svelte';
  import { undoAct, objRef, teamRef } from './acting.ts';
  import { findingKey } from '../data/facts.ts';
  // onhi: hovering or focusing an item lights its service on the map; the first Fix item is lit on arrival.
  // model: the attention answer to draw (the store's by default); near: the node selected on the map narrows the list to
  // it; picked: that node's name, its page (built from its key, never its name) and the way back to the whole fleet
  // of: an entity page's slice (its name, which items are its); drawing: the page's main drawing, laid out beside the rail
  // decide: the Decide part alone, its items already ordered, and the prompt for all of them
  // acts: the page's own actions (an advisory's What to do, a Stage's operations): every page that draws a model keeps them
  // here, in the rail beside the model, never below it (dry.test.ts holds every view to it)
  type Props = { probs?: Problem[] | null; done?: ({ t: string; at: string }[] & { total?: number }) | null; onhi?: (pk: string | null, pan: boolean) => void; model?: Attention | null; near?: Set<string> | null; picked?: { name: string; href: string; clear: () => void } | null; of?: { name: string; scope?: FactAt; keep: (x: AttItem) => boolean; on?: string } | null; drawing?: Snippet; decide?: { items: AttItem[]; ask: PromptSpec; missing?: readonly string[] } | null; acts?: Snippet };
  let { probs = null, done = null, onhi, model, near = null, picked = null, of = null, drawing, decide = null, acts }: Props = $props();
  const M = $derived(model !== undefined ? model : attention());
  // a list drawn alone (a test, a page Root does not frame) reads the store itself; every read is cached and shared
  $effect(() => { void live.tick; if (model === undefined) void refreshAttention(); });
  // R12 (lane facts, RC12): every figure here is the served To do (pkg/facts todo.decide, todo.fix, todo.review, todo.view:
  // one Go function each, `pacto fleet facts` and pacto_fleet_facts read the same), in the slice's scope: an entity page's
  // (of.scope), the node picked on the map (one service), else Home's. The rows drawn are the served rows: a Decide row is
  // its operation (namespace/name), a Fix row its finding's drill key, so the heading and its list are one answer.
  const sc = $derived<FactAt>(of?.scope ?? (near?.size === 1 ? { ...attFactScope(), service: [...near][0] } : attFactScope()));
  // RC02: the Fix part is the reader's served Fix list: todo.fix, or for a view-only reader, who may fix nothing,
  // problems.open, the problems their owners fix (fixKey): its figure and its rows are one fact either way
  const FIX = $derived(fixKey(M?.viewOnly));
  const FD = $derived(fact('todo.decide', sc)), FF = $derived(fact(FIX, sc)), FR = $derived(fact('todo.review', sc)), FV = $derived(fact('todo.view', sc));
  // R17-02 (rule 7, problems.open=>todo.fix): a problem in Problems is a Fix of its reader or one its owners fix, so a list
  // with no Fix of yours over open problems (a view-only reader has none) says who fixes them, never "Nothing to do" over a
  // service with Problem cards
  const PO = $derived(fact('problems.open', sc));
  const theirs = $derived(PO.state === 'known' && PO.total > 0 && (FIX !== 'todo.fix' || (FF.state === 'known' && FF.total === 0)));
  const oneOf = $derived(PO.state === 'known' && PO.total === 1);
  // R18-04 (RC02): who fixes the problems of a service is its owner (the served object.owner fact, the one owner record every
  // owner line reads), never the reader's own team: orders-service, owned by commerce, said "3 open problems wait for team
  // payments" to Alice of payments. A slice that names no service, or an owner Pacto cannot tell, says "their owners".
  const OWNER = $derived(of?.scope?.service ? fact('object.owner', { object: 'service:' + of.scope.service }) : null);
  // the fleet's decide count is Home's (todo.decide's home); the rail elsewhere (Delivery) lists the decisions with no number
  const homeHere = $derived((void nav.hash, atHomeOf('todo.decide', location.hash || '#/')));
  const fixers = $derived(OWNER?.state === 'known' && OWNER.rows[0] ? teamSaid(rowText(OWNER.rows[0])) : of?.on ?? 'their owners');
  const atJ = $derived(JSON.stringify(sc));
  // RC12 (lane factunion): each list is a page of its part's served rows (offset and rows, as kit/FactList reads them), its
  // first three until Show all opens it, then PER a page under its Pager: never the server's default page drawn whole under
  // a figure that counts every row (100 rows under 3000)
  const SHOWN = 3, PER = 25;
  let all = $state({ decide: false, fix: false });
  const pd = $derived(pageParam('tdp')), pf = $derived(pageParam('tfp')), pr = $derived(pageParam('trp'));
  const pageAt = (p: number, open: boolean) => (open ? { offset: (p - 1) * PER, rows: PER } : { offset: 0, rows: SHOWN });
  const FDp = $derived(fact('todo.decide', { ...sc, ...pageAt(pd, all.decide) })), FFp = $derived(fact(FIX, { ...sc, ...pageAt(pf, all.fix) }));
  const FRp = $derived(fact('todo.review', { ...sc, ...pageAt(pr, true) }));
  const keep = (x: AttItem) => (!near || near.has(x.svc)) && (!of || of.keep(x));
  // R11-01: once a part's fact has answered, its list IS that fact's rows, in the server's order: a row the model holds
  // draws that item, a row it does not hold yet draws the row's own words (rowItem). A part still read, or one Pacto could
  // not read, draws what the model read under its unknown figure. So Show all {n} always heads the n rows it opens.
  // A decision a newer version replaced is no row of todo.decide (it counts nothing): it is listed right after the row of the
  // newer version it names, so the reader sees what the newer one ships in its place.
  // rows: the part's served rows once known, null while read or unknown (the model's items then, under a figure that says so)
  // a row names its item by the one row reader (todoKeyOfRow), the key the attention model keeps its items by; a row of a
  // page past the model's own read draws in its own words (attention.svelte.ts rowItem, the model's one fallback)
  const byRows = (rows: readonly FactRow[] | null, items: readonly AttItem[], group: AttItem['group']): AttItem[] =>
    rows ? rows.flatMap((r) => { const k = todoKeyOfRow(group, r), x = items.find((y) => y.key === k) ?? rowItem(r, group); return [x, ...items.filter((y) => y.newer && y.svc === x.svc && y.newer === x.ver)]; }) : [...items];
  const decItems = $derived(decide ? decide.items : M?.decide ?? []);
  // the served rows in the model's DECIDE_ORDER (inDecideOrder), so a row never moves under the reader once the fact lands
  const dec = $derived(inDecideOrder(byRows(FDp.state === 'known' ? FDp.rows : null, decItems, 'decide').filter((x) => decide || keep(x)), decItems));
  // the served rows in the model's order (attentionOf): a Fix that keeps a release waiting first, since it stops a change on its
  // way to prod; the set and its count stay the served fact's, only the order is the model's (a stable sort)
  // the served order puts first the Fixes a release waits on (pkg/facts keepsFirst): a page is a slice of it, never re-sorted
  const fix = $derived(decide ? [] : byRows(FFp.state === 'known' ? FFp.rows : null, M?.fix ?? [], 'fix').filter(keep));
  const rev = $derived(decide ? [] : byRows(FRp.state === 'known' ? FRp.rows : null, M?.review ?? [], 'review').filter(keep));
  // R4-09 (RC60): a part Pacto could not read is unknown (null), never the count of what answered; one still on its way is
  // undefined, which the sum says as … and marks busy, never unknown
  const num = (F: Fact) => (F.state === 'loading' ? undefined : F.state === 'known' ? F.total : null);
  // R12-02 (RC12): each part's figure is its served fact's total and its rows are that same answer's rows, for everyone (a
  // view-only person's served To decide is empty on the server): no figure here is forced, so a heading never reads 0 above rows
  // the sum states its total only once the four come from one answer (factsSettled): a total fresh from the badge beside
  // parts read before the reader left Home is never drawn as Decide + Fix + Review = a number that is not their sum
  const settled = $derived(decide || factsSettled(['todo.decide', FIX, 'todo.review', 'todo.view'], sc));
  const V = $derived<Partial<Record<FigId, number | null>>>(decide ? { 'todo.decide': num(FD) } : { 'todo.decide': num(FD), [FIX]: num(FF), 'todo.review': num(FR), 'todo.view': settled ? num(FV) : undefined });
  const decN = $derived(V['todo.decide'] === undefined ? '…' : V['todo.decide'] ?? 'unknown');
  const n = $derived(V['todo.view'] ?? decN);
  // an entity page's slice is part of the reader's own work when every item it lists is: then it reads against the badge
  const own = $derived(badge());
  // the reader's own To do (the badge's served figure), which a slice reads against ('1 of your 27')
  const OWN = $derived(fact('todo.view', ownFactScope()));
  const ofOwn = $derived(of && own && [...dec, ...fix, ...rev].every((x) => own.items.some((y) => y.key === x.key)) ? { own: num(OWN) } : null);
  // the severity of each Fix: the problems the page read, else the ones its items carry
  const P = $derived(probs ?? problemsOf((M?.fix ?? []).flatMap((x) => (x.raw ? [x.raw] : []))));
  // the rows of Done today the page drew (a page of the day's records): the heading's total is the server's (done.total)
  const doneShown = $derived(done?.length ?? 0);
  const decV = $derived(all.decide ? dec : dec.slice(0, SHOWN));
  const fixV = $derived(all.fix ? fix : fix.slice(0, SHOWN));
  // #706 4.1 rule 5: one primary, the shown list's next step (decide, then fix, then review), never one per row
  const primaryKey = $derived(nextStep([...decV, ...fixV, ...rev], { decideRead: !!decide || decideRead(M) })?.key);
  const probOf = (x: AttItem) => (x.finding ? P.find((p) => p.pk === x.finding!.pk) : undefined);
  const why = (x: AttItem) => (x.finding ? withQ(pathOf(), { drill: x.finding.pk, dp: '', df: '', dk: x.raw ? findingKey(x.raw) : '' }) : x.href);
  let cur = $state(-1);
  // how many to-dos the list holds: the served total (todo.view, or todo.decide alone on Delivery), never a count of the rows
  const total = $derived(typeof n === 'number' ? n : null);
  const hiAt = (e: Event, said: boolean) => {
    const li = (e.target as HTMLElement).closest?.('.mq-i') as HTMLElement | null;
    if (!li || (!said && +li.dataset.mq! === cur)) return;
    cur = +li.dataset.mq!;
    sent = fixV[cur - decV.length]?.finding?.pk ?? null;
    onhi?.(sent, false);
    // moving through the list says where you are, "2 of 5: payments-service ..."
    if (said) heard = { at: cur, t: li.querySelector('.mq-t')?.textContent ?? '' };
  };
  // the line follows the served total: an item reached before the total lands says it once the total is read, never
  // "an unknown number" for a figure that is only still on its way
  let heard = $state<{ at: number; t: string } | null>(null);
  $effect(() => { if (heard) live.announced = `${heard.at + 1} of ${total ?? (n === '…' ? '…' : 'an unknown number')}: ${heard.t}`; });
  // once, on arrival: a live tick that refreshes the list never moves the map again, unless the lit item left the list
  // (the scope resolved after the first answer, or the item was fixed): then the new top Fix item is lit
  let started = false, sent: string | null = null;
  $effect(() => {
    const top = fix[0]?.finding?.pk;
    // R4-08: the lit row is the list's first, its most urgent item (Decide comes first), never the first Fix past it
    if (top && (!started || (sent && !fix.some((p) => p.finding?.pk === sent)))) { started = true; cur = 0; sent = top; onhi?.(sent, false); }
  });
  const kd = (d: AttItem): KitDecision => ({ title: d.title, ev: d.why, why: d.why, act: d.acts[0]?.[0], outcome: d.acts[0]?.[1] });
  const fixProbs = $derived(fix.map(probOf).filter((p): p is Problem => !!p));
  // the service a title starts with stays bold: 'payments-service: raise readiness to 80'
  const head = (x: AttItem) => (x.svc && x.title.startsWith(x.svc + ': ') ? [x.svc, x.title.slice(x.svc.length + 2)] : ['', x.title]);
  const WAITS = 'Not keeping a release waiting';
  // text diet (2026-12-29): a row is what, plus a state chip, plus one short meta line. Its full why stays in the row's
  // title; "Asked of <the page's own team>" and "Waiting for a person" (every row of To decide waits for one) are not said
  // again. An agent that raised a change is its chip; where a Fix keeps a release waiting is its chip, the sentence its title
  const agentRaised = (x: AttItem) => /an agent raised it/.test(x.why);
  const gateWhy = (x: AttItem) => (x.why && !x.why.startsWith('Waiting for a person') ? x.why : '');
  const keepsChip = (x: AttItem) => { const m = (x.keeps ?? '').match(/ waiting at (\S+)$/); return m ? `holds ${m[1]}` : ''; };
</script>

{#snippet title(x: AttItem)}{@const [b, rest] = head(x)}<span class="mq-t" title="{b ? b + ': ' : ''}{rest}" {...(x.repos == null ? {} : { ...figAttrs('todo.repositories'), 'data-fig-value': x.repos })}>{#if b}<b><bdi>{b}</bdi></b>: {/if}{rest}</span>{/snippet}
<!-- R12-02 (RC12): an empty part says "Nothing to …" only from its served fact known at 0; while the fact loads it says it
     reads, an unknown fact says so, and rows a selection or lens filtered out say how many wait elsewhere -->
{#snippet none(F: Fact, verb: string, what: string)}{#if F.state === 'known' && F.total === 0 && verb === 'fix' && theirs}<p class="more" data-todo-calm={verb} data-none="todo.fix" data-fact-at={atJ} data-none-reason="">None of them yours: <FactFig f={PO} /> {oneOf ? 'waits' : 'wait'} for {of ? fixers : 'their owners'} to fix.</p>{:else if F.state === 'known' && F.total === 0}<Calm data-todo-calm={verb} {...(verb === 'fix' ? { 'data-none': 'todo.fix', 'data-fact-at': atJ } : {})}>Nothing to {verb}.</Calm>{:else if F.state === 'loading'}<Waiting say="Reading {what}…" data-todo-reading={verb} />{:else if F.state !== 'known'}<p class="more" data-todo-unknown={verb}>How many wait is unknown: Pacto could not read {what}.</p>{:else}<p class="more" data-todo-filtered={verb}><FactFig f={F} /> wait, none of them on this selection.</p>{/if}{/snippet}
{#snippet rail()}
<!-- still reading: busy, and no count, since an unread list is unknown rather than empty -->
<aside id={of || decide ? 'todo-rail' : 'me-queue'} class="mq" class:mq-of={!!of || !!decide} aria-labelledby="mq-h" data-todo-rail={of?.name ?? (decide ? 'decide' : '')} aria-busy={!M && !decide && !att.input?.agent} onpointerover={(e) => hiAt(e, false)} onfocusin={(e) => hiAt(e, true)}>
  {#if decide}<Missing missing={decide.missing} what="the decisions and their count" /><!-- the decide list elsewhere (Delivery) counts nothing: how many wait is Home's To decide figure -->
<h2 id="mq-h" class="mq-oh" data-ask>To decide {#if dec[0]}<AgentPrompt spec={decide.ask} />{/if}</h2>
  {:else}<h2 id="mq-h" class="mq-oh" data-ask>To do</h2>{/if}
  {#if acts}<div class="mq-page" data-rail-acts>{@render acts()}</div>{/if}
  {#if picked}<div class="mq-pick" role="status" data-mq-pick={picked.name}><span class="mq-pick-t"><b><bdi>{picked.name}</bdi></b>{#if M} · {n} of the {num(FV) === undefined ? '…' : num(FV) ?? 'unknown total'}{/if}</span><a class="btn sm primary" href={picked.href} data-open>Open {picked.name}</a><button type="button" class="icon-btn" aria-label="Show the whole fleet" data-back onclick={picked.clear}>✕</button></div>{/if}
  {#if !M && !decide && att.input?.agent}<p class="more">Agents propose; a person decides, so an agent has no list here.</p>{/if}
  {#if of && !M && !att.input?.agent}<p class="more" data-todo-counting>Counting what needs doing here.</p>{:else if of && M && !n}{#if theirs}<Calm data-todo-none="" data-none="todo.fix" data-fact-at={atJ} data-none-reason="">Nothing for you to do here: <FactFig f={PO} /> {oneOf ? 'waits' : 'wait'} for {fixers}, who {oneOf ? 'fixes it' : 'fix them'}.</Calm>{:else}<Calm data-todo-none="" data-none="todo.fix" data-fact-at={atJ}>Nothing to do here for you.</Calm>{/if}{:else if !M && !decide && !att.input?.agent}<!-- R6-07, R6-08 (RC23, RC60): an unread list says what it waits for and claims no heading, count or none -->
  <Waiting say="Reading what needs doing…" data-todo-reading="" />
  {:else if !of || M}
  <section class="mq-g" aria-labelledby="mq-decide"><h3 id="mq-decide" class={decide ? 'visually-hidden' : undefined}>To decide {#if M && !decide && (of ? !!dec[0] : homeHere)}<span class="more" data-decide-n={decN} {...figAttrs('todo.decide', picked ? `${M?.label ?? ''}|${picked.name}` : of?.name ?? M?.label ?? '')} data-fig-value={FD.state === 'known' ? FD.total : undefined}><FactFig f={FD} bare />{of?.on ? '' : ' waiting for you'}</span>{/if}</h3>
    {#if dec.length > 1}<p class="visually-hidden mq-order" data-decide-order>{DECIDE_ORDER}.</p>{/if}{#if dec.length}<ol class="mq-l">{#each decV as d, i (d.key)}<li class="mq-i mq-accent" class:mq-on={i === cur} class:mq-top={i === 0} data-mq={i} data-att={d.key}><a class="mq-main" href={d.href} title={d.why || undefined}><span class="g g-ok" aria-hidden="true">◆</span>{@render title(d)}{#if i === 0 && (total ?? 0) > 1}<span class="visually-hidden" data-mq-top>Most urgent</span>{/if}{#if agentRaised(d)}<span class="chip" data-mq-agent>agent</span>{/if}{#if gateWhy(d)}<span class="mq-why">{gateWhy(d)}</span>{/if}{#if d.move}<ChangeSum at={d.move} />{/if}{#if d.newer}<span class="mq-why" data-newer>{replacedSaid(d.newer)}</span>{/if}{#if d.since}<span class="mq-why" data-mq-since><Ago at={d.since} />{d.by ? ` · ${actorWord(d.by)}` : ''}</span>{/if}</a>{#if d.sending}<div class="mq-acts" data-sending={d.key}><span class="mq-why" role="status">Sending… {d.sending}</span>{#if ui.act?.id.endsWith(':' + d.key)}<button type="button" class="btn sm" onclick={undoAct}>Undo</button>{/if}</div>{:else if d.acts[0] && !d.newer}<div class="mq-acts"><Act action={{ ref: teamRef(d.owner) ?? (d.svc ? objRef('service', d.svc) : undefined), verb: 'decide', what: d.title }} class="btn sm{d.key === primaryKey ? ' primary' : ''}" href={d.href} data-mq-review={d.key}>Review</Act></div>{/if}</li>{/each}</ol>
      {#if FD.state === 'known' ? FD.total > SHOWN : dec.length > SHOWN}<FoldBtn cls="mq-more" open={all.decide} more="Show all {factSaid(FD)}" onclick={() => (all.decide = !all.decide)} />{#if all.decide && FD.state === 'known'}<Pager k="tdp" n={FD.total} per={PER} p={pd} label="decisions" />{/if}{/if}
    {:else if M && !M.known.decide}<p class="more">Pacto reads no delivery engine here, so the decisions are unknown.</p>{:else if M || decide}{@render none(FD, 'decide', 'the decisions')}{/if}</section>
  {#if !decide}
  <section class="mq-g" aria-labelledby="mq-fix"><!-- R17-04 (RC02): a view-only reader fixes nothing, so their Fix heading says whose list it is, never "Fix" asked of them --><h3 id="mq-fix">{M?.viewOnly ? 'For their owners to fix' : 'Fix'} {#if M && (!of || fix.length)}<span class="more" {...figAttrs(FIX, picked ? `${M.label}|${picked.name}` : of?.name ?? M.label)} data-fig-value={FF.state === 'known' ? FF.total : undefined}><FactFig f={FF} bare /></span>{/if}</h3>
    {#if fix.length}<ol class="mq-l">{#each fixV as x, i (x.key)}{@const p = probOf(x)}<li class="mq-i mq-{p?.sev ?? 'err'}" class:mq-top={!decV.length && i === 0} class:mq-on={decV.length + i === cur} data-mq={decV.length + i} data-att={x.key}><a class="mq-main" href={why(x)}><span class="g g-{p?.sev ?? 'err'} pmark-in" aria-hidden="true">{glyphOf(p?.sev ?? 'err')}</span>{@render title(x)}{#if !decV.length && i === 0 && (total ?? 0) > 1}<span class="visually-hidden" data-mq-top>Most urgent</span>{/if}{#if changing.keys.includes(`service:${x.svc}`)}<span class="chip">Changing</span>{/if}{#if x.keeps && x.keeps !== WAITS}<span class="chip mq-keeps mq-waits" title={x.keeps}>{keepsChip(x) || x.keeps}</span>{/if}</a><div class="mq-acts"><WhyLink href={why(x)} />{#if x.raw}<FixFlow it={x.raw} primary={x.key === primaryKey} />{/if}</div></li>{/each}</ol>
      {#if FF.state === 'known' ? FF.total > SHOWN : fix.length > SHOWN}<p class="mq-more"><FoldBtn open={all.fix} more="Show all {factSaid(FF)}" onclick={() => (all.fix = !all.fix)} /> <ApAll spec={promptOf(fixAllSpec(scopeLabel(), fixProbs, dec.map(kd), { fix: FF, decide: FD }))} label="Ask an agent" /></p>{#if all.fix && FF.state === 'known'}<Pager k="tfp" n={FF.total} per={PER} p={pf} label="problems" />{/if}{/if}
    {:else if M && !M.known.fix}<p class="more">Pacto could not read the problems, so what to fix is unknown.</p>{:else if M}{@render none(FF, 'fix', 'the problems')}{/if}</section>
  <section class="mq-g" aria-labelledby="mq-review"><h3 id="mq-review">Review {#if M && (!of || rev.length)}<span class="more" {...figAttrs('todo.review', picked ? `${M.label}|${picked.name}` : of?.name ?? M.label)} data-fig-value={FR.state === 'known' ? FR.total : undefined}><FactFig f={FR} bare /></span>{/if}</h3>
    {#if rev.length}<ol class="mq-l">{#each rev as x, i (x.key)}{@const k = decV.length + fixV.length + i}<li class="mq-i mq-accent" class:mq-on={k === cur} data-mq={k} data-att={x.key} data-mqdraft={x.key.startsWith('draft:') ? x.key : undefined}><a class="mq-main" href={x.href} title={x.why || undefined}><span class="g g-{x.key.startsWith('review:') ? 'warn' : 'ok'}" aria-hidden="true">{x.key.startsWith('review:') ? glyphOf('warn') : '◆'}</span>{@render title(x)}</a>{#if x.acts[0]}<div class="mq-acts"><Act action={{ act: x.acts[0][0], ref: teamRef(x.owner) ?? (x.svc ? objRef('service', x.svc) : null) }} class="btn sm{x.key === primaryKey ? ' primary' : ''}">{x.acts[0][1]}</Act></div>{/if}</li>{/each}</ol>{#if FR.state === 'known'}<Pager k="trp" n={FR.total} per={PER} p={pr} label="reviews" />{/if}
    {:else if M && !M.known.review}<p class="more">Pacto could not read what waits for review, so what to review is unknown.</p>{:else if M}{@render none(FR, 'review', 'the reviews')}{/if}</section>
  {/if}{/if}
  {#if decide}{:else if M && (!of || n)}<p class="visually-hidden mq-sum" id="mq-sum" aria-busy={Object.values(V).some((x) => x === undefined) || undefined} {...figAttrs('todo.view', picked ? `${M.label}|${picked.name}` : of?.name ?? M.label)} data-fig-value={M.viewOnly || FV.state !== 'known' ? undefined : FV.total}>{sumSaid(M, V, ofOwn)}</p>{/if}
  {#if done?.length}<details class="mq-done"><summary>Done today</summary><ul>{#each done as d, i (i)}<li><span class="g g-ok" aria-hidden="true">✓</span> <span><s>{d.t}</s> <span class="more">· <time datetime={d.at}>{localStamp(d.at).slice(11, 16)}</time></span></span></li>{/each}</ul></details>{/if}
  <p class="visually-hidden mq-keys">j and k move through the list</p>
</aside>
{/snippet}
{#if drawing}<ModelRail side={rail} {drawing} wide={!!decide} />{:else}{@render rail()}{/if}
