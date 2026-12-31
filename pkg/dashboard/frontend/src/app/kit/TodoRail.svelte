<script lang="ts">
  import Act from './Act.svelte';
  import FoldBtn from './FoldBtn.svelte';
  import Calm from './Calm.svelte';
  // To decide (#706 4.1, C8), the one list of decisions, drawn on Home beside the map: only what a person answers, in two
  // lanes, Decide (promotions, exceptions, emergency access, sign-offs) and Agent drafts (drafts an agent or a person wrote,
  // the installation's new environment, a preview the reader asked for). Problems are no part of it: the map's Problems
  // lens and the service page list them. A promotion a newer version replaces is no row: the newer one's row says, in one
  // collapsed line, how many it replaces, and has the only Review. Each row is one line plus one chip and opens the page
  // that owns it; a decision is made on its own page only (flow audit C2, D7). A node selected on the map narrows the list
  // to it and offers its page. Every other page links here with no number (todo.arch.test.ts).
  import { localStamp, pageParam } from './kit.ts';
  import Pager from './Pager.svelte';
  import Ago from './Ago.svelte';
  import { actorWord } from '../../lib/format.ts';
  import { live } from '../../lib/live.svelte.ts';
  import Waiting from './Waiting.svelte';
  import ChangeSum from './ChangeSum.svelte';
  import { decideRead, attention, att, badge, refreshAttention, replacesSaid, sumSaid, DECIDE_ORDER, inDecideOrder, rowItem, type Attention, type AttItem } from '../data/attention.svelte.ts';
  import { todoKeyOfRow } from '../data/factRows.ts';
  import { figAttrs, type FigId } from '../data/figures.ts';
  import FactFig from './FactFig.svelte';
  import { fact, factSaid, factsSettled, type Fact, type FactRow, type ViewScope as FactAt } from '../data/fact.svelte.ts';
  import { attFactScope, ownFactScope } from '../data/shell/home.ts';
  import { ui } from '../ui.svelte.ts';
  import { nextStep } from '../PageHeader.svelte';
  import { undoAct, objRef, teamRef } from './acting.ts';
  // model: the attention answer to draw (the store's by default); near: the node selected on the map narrows the list to it;
  // picked: that node's name, its page (built from its key, never its name) and the way back to the whole fleet; onhi:
  // hovering or focusing a row lights its service on the map; done: the rows of Done today the page read
  type Props = { done?: ({ t: string; at: string }[] & { total?: number }) | null; onhi?: (svc: string | null) => void; model?: Attention | null; near?: Set<string> | null; picked?: { name: string; href: string; clear: () => void } | null };
  let { done = null, onhi, model, near = null, picked = null }: Props = $props();
  const M = $derived(model !== undefined ? model : attention());
  // a list drawn alone (a test) reads the store itself; every read is cached and shared
  $effect(() => { void live.tick; if (model === undefined) void refreshAttention(); });
  // R12 (lane facts, RC12): every figure here is served (pkg/facts todo.decide, todo.drafts, todo.view), in Home's scope or
  // the node picked on the map; the rows drawn are the served rows, so a heading and its list are one answer
  const sc = $derived<FactAt>(near?.size === 1 ? { ...attFactScope(), service: [...near][0] } : attFactScope());
  const FD = $derived(fact('todo.decide', sc)), FR = $derived(fact('todo.drafts', sc)), FV = $derived(fact('todo.view', sc));
  const SHOWN = 3, PER = 25;
  let all = $state(false);
  const pd = $derived(pageParam('tdp')), pr = $derived(pageParam('trp'));
  const FDp = $derived(fact('todo.decide', { ...sc, ...(all ? { offset: (pd - 1) * PER, rows: PER } : { offset: 0, rows: SHOWN }) }));
  const FRp = $derived(fact('todo.drafts', { ...sc, offset: (pr - 1) * PER, rows: PER }));
  const keep = (x: AttItem) => !near || near.has(x.svc);
  // R11-01: once a lane's fact has answered, its list IS that fact's rows, in the server's order: a row the model holds draws
  // that item, a row it does not hold yet draws the row's own words (rowItem); while read, the model's items
  const byRows = (rows: readonly FactRow[] | null, items: readonly AttItem[], group: AttItem['group']): AttItem[] =>
    rows ? rows.map((r) => { const k = todoKeyOfRow(group, r); return items.find((y) => y.key === k) ?? rowItem(r, group); }) : [...items];
  const dec = $derived(inDecideOrder(byRows(FDp.state === 'known' ? FDp.rows : null, M?.decide ?? [], 'decide').filter(keep), M?.decide ?? []));
  const drafts = $derived(byRows(FRp.state === 'known' ? FRp.rows : null, M?.drafts ?? [], 'drafts').filter(keep));
  // R4-09 (RC60): a lane Pacto could not read is unknown (null); one still on its way is undefined, said as …
  const num = (F: Fact) => (F.state === 'loading' ? undefined : F.state === 'known' ? F.total : null);
  // the sum states its total only once the three come from one answer (factsSettled)
  const settled = $derived(factsSettled(['todo.decide', 'todo.drafts', 'todo.view'], sc));
  const V = $derived<Partial<Record<FigId, number | null>>>({ 'todo.decide': num(FD), 'todo.drafts': num(FR), 'todo.view': settled ? num(FV) : undefined });
  const n = $derived(V['todo.view'] === undefined ? '…' : V['todo.view'] ?? 'unknown');
  const total = $derived(typeof n === 'number' ? n : null);
  // the reader's own To decide (the badge's served figure), which a picked node's slice reads against ('1 of your 27')
  const own = $derived(badge());
  const OWN = $derived(fact('todo.view', ownFactScope()));
  const ofOwn = $derived(picked && own && [...dec, ...drafts].every((x) => own.items.some((y) => y.key === x.key)) ? { own: num(OWN) } : null);
  const decV = $derived(all ? dec : dec.slice(0, SHOWN));
  // #706 4.1 rule 5: one primary, the list's next step, never one per row
  const primaryKey = $derived(nextStep([...decV, ...drafts], { decideRead: decideRead(M) })?.key);
  const label = $derived(picked ? `${M?.label ?? ''}|${picked.name}` : M?.label ?? '');
  let cur = $state(-1);
  const hiAt = (e: Event, said: boolean) => {
    const li = (e.target as HTMLElement).closest?.('.mq-i') as HTMLElement | null;
    if (!li || (!said && +li.dataset.mq! === cur)) return;
    cur = +li.dataset.mq!;
    onhi?.([...decV, ...drafts][cur]?.svc || null);
    if (said) heard = { at: cur, t: li.querySelector('.mq-t')?.textContent ?? '' };
  };
  // moving through the list says where you are, "2 of 5: payments-service ...", once the served total is read
  let heard = $state<{ at: number; t: string } | null>(null);
  $effect(() => { if (heard) live.announced = `${heard.at + 1} of ${total ?? (n === '…' ? '…' : 'an unknown number')}: ${heard.t}`; });
  // the service a title starts with stays bold: 'payments-service: raise readiness to 80'
  const head = (x: AttItem) => (x.svc && x.title.startsWith(x.svc + ': ') ? [x.svc, x.title.slice(x.svc.length + 2)] : ['', x.title]);
  // text diet: a row is what plus one chip; its full why stays in the row's title
  const chipOf = (x: AttItem) => (/an agent raised it/.test(x.why) ? 'agent' : x.env ?? '');
</script>

{#snippet title(x: AttItem)}{@const [b, rest] = head(x)}<span class="mq-t" title="{b ? b + ': ' : ''}{rest}">{#if b}<b><bdi>{b}</bdi></b>: {/if}{rest}</span>{/snippet}
<!-- R12-02 (RC12): an empty lane says "Nothing to …" only from its served fact known at 0 -->
{#snippet none(F: Fact, verb: string, what: string)}{#if F.state === 'known' && F.total === 0}<Calm data-todo-calm={verb}>Nothing to {verb}.</Calm>{:else if F.state === 'loading'}<Waiting say="Reading {what}…" data-todo-reading={verb} />{:else if F.state !== 'known'}<p class="more" data-todo-unknown={verb}>How many wait is unknown: Pacto could not read {what}.</p>{:else}<p class="more" data-todo-filtered={verb}><FactFig f={F} /> wait, none of them on this selection.</p>{/if}{/snippet}
<aside id="me-queue" class="mq" aria-labelledby="mq-h" aria-busy={!M && !att.input?.agent} onpointerover={(e) => hiAt(e, false)} onfocusin={(e) => hiAt(e, true)}>
  <h2 id="mq-h" class="mq-oh">To decide</h2>
  {#if picked}<div class="mq-pick" role="status" data-mq-pick={picked.name}><span class="mq-pick-t"><b><bdi>{picked.name}</bdi></b></span><a class="btn sm primary" href={picked.href} data-open>Open {picked.name}</a><button type="button" class="icon-btn" aria-label="Show the whole fleet" data-back onclick={picked.clear}>✕</button></div>{/if}
  {#if !M && att.input?.agent}<p class="more">Agents propose; a person decides, so an agent has no list here.</p>
  {:else if !M}<Waiting say="Reading what waits for you…" data-todo-reading="" />
  {:else if M.viewOnly}<Calm data-todo-none="">You have view-only access, so nothing waits for you.</Calm>
  {:else}
  <section class="mq-g" aria-labelledby="mq-decide"><h3 id="mq-decide">Decide <span class="more" data-decide-n={V['todo.decide'] ?? 'unknown'} {...figAttrs('todo.decide', label)} data-fig-value={FD.state === 'known' ? FD.total : undefined}><FactFig f={FD} bare /></span></h3>
    {#if dec.length > 1}<p class="visually-hidden mq-order" data-decide-order>{DECIDE_ORDER}.</p>{/if}
    {#if dec.length}<ol class="mq-l">{#each decV as d, i (d.key)}<li class="mq-i mq-accent" class:mq-on={i === cur} class:mq-top={i === 0} data-mq={i} data-att={d.key}><a class="mq-main" href={d.href} title={d.why || undefined}><span class="g g-ok" aria-hidden="true">◆</span>{@render title(d)}{#if chipOf(d)}<span class="chip" data-mq-chip>{chipOf(d)}</span>{/if}{#if d.move}<ChangeSum at={d.move} />{/if}{#if d.since}<span class="mq-why" data-mq-since><Ago at={d.since} />{d.by ? ` · ${actorWord(d.by)}` : ''}</span>{/if}</a>{#if d.sending}<div class="mq-acts" data-sending={d.key}><span class="mq-why" role="status">Sending… {d.sending}</span>{#if ui.act?.id.endsWith(':' + d.key)}<button type="button" class="btn sm" onclick={undoAct}>Undo</button>{/if}</div>{:else if d.acts[0]}<div class="mq-acts"><Act action={{ ref: teamRef(d.owner) ?? (d.svc ? objRef('service', d.svc) : undefined), verb: 'decide', what: d.title }} class="btn sm{d.key === primaryKey ? ' primary' : ''}" href={d.href} data-mq-review={d.key}>Review</Act></div>{/if}
      {#if d.replaces && d.ver}<p class="mq-why mq-replaced" data-replaced={d.replaces}>{replacesSaid(d.replaces, d.ver)}</p>{/if}</li>{/each}</ol>
      {#if FD.state === 'known' ? FD.total > SHOWN : dec.length > SHOWN}<FoldBtn cls="mq-more" open={all} more="Show all {factSaid(FD)}" onclick={() => (all = !all)} />{#if all && FD.state === 'known'}<Pager k="tdp" n={FD.total} per={PER} p={pd} label="decisions" />{/if}{/if}
    {:else if !M.known.decide}<p class="more">Pacto reads no delivery engine here, so the decisions are unknown.</p>{:else}{@render none(FD, 'decide', 'the decisions')}{/if}</section>
  <section class="mq-g" aria-labelledby="mq-drafts"><h3 id="mq-drafts">Agent drafts <span class="more" {...figAttrs('todo.drafts', label)} data-fig-value={FR.state === 'known' ? FR.total : undefined}><FactFig f={FR} bare /></span></h3>
    {#if drafts.length}<ol class="mq-l">{#each drafts as x, i (x.key)}{@const k = decV.length + i}<li class="mq-i mq-accent" class:mq-on={k === cur} data-mq={k} data-att={x.key} data-mqdraft={x.key.startsWith('draft:') ? x.key : undefined}><a class="mq-main" href={x.href} title={x.why || undefined}><span class="g g-ok" aria-hidden="true">◆</span>{@render title(x)}</a>{#if x.acts[0]}<div class="mq-acts"><Act action={{ act: x.acts[0][0], ref: teamRef(x.owner) ?? (x.svc ? objRef('service', x.svc) : null) }} class="btn sm{x.key === primaryKey ? ' primary' : ''}">{x.acts[0][1]}</Act></div>{/if}</li>{/each}</ol>{#if FR.state === 'known'}<Pager k="trp" n={FR.total} per={PER} p={pr} label="drafts" />{/if}
    {:else if !M.known.drafts}<p class="more">Pacto could not read the drafts, so what waits is unknown.</p>{:else}{@render none(FR, 'review', 'the drafts')}{/if}</section>
  <p class="visually-hidden mq-sum" id="mq-sum" aria-busy={Object.values(V).some((x) => x === undefined) || undefined} {...figAttrs('todo.view', label)} data-fig-value={FV.state === 'known' ? FV.total : undefined}>{sumSaid(M, V, ofOwn)}</p>
  {/if}
  {#if done?.length}<details class="mq-done"><summary>Done today</summary><ul>{#each done as d, i (i)}<li><span class="g g-ok" aria-hidden="true">✓</span> <span><s>{d.t}</s> <span class="more">· <time datetime={d.at}>{localStamp(d.at).slice(11, 16)}</time></span></span></li>{/each}</ul></details>{/if}
  <p class="visually-hidden mq-keys">j and k move through the list</p>
</aside>
