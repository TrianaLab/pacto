<script module lang="ts">
  // headStep (R12-25, RC63): the header's primary from one ordered next step, never from whichever read lands first. The
  // to-dos are ordered decide, then fix; a fix is the primary only once the decisions are read (or the installation reads
  // no delivery engine), so the button never swaps from "Fix the range" to "Approve 1.8.0" as the reads land. undefined
  // while it is still reading: the header draws no primary yet.
  type Step = { group: string };
  export function headStep<T extends Step>(items: readonly T[], o: { decideRead: boolean; fixOk?: (x: T) => boolean }): T | null | undefined {
    const dec = items.find((x) => x.group === 'decide');
    if (dec) return dec;
    if (!o.decideRead) return undefined;
    return items.find((x) => x.group === 'fix' && (o.fixOk?.(x) ?? true)) ?? null;
  }
  // nextStep (#706 4.1 rule 5): a to do list's one primary, the rail's and Home's alike: headStep, then the first review
  // once the decisions are read; null when nothing waits (Home then offers its first-run or its next step), undefined
  // while reading
  export function nextStep<T extends Step>(items: readonly T[], o: { decideRead: boolean; fixOk?: (x: T) => boolean }): T | null | undefined {
    const s = headStep(items, o);
    return s === null ? items.find((x) => x.group === 'review') ?? null : s;
  }
</script>

<script lang="ts">
  // The page header for every route (ph() as renderView and pageHeader() leave it), in rows under the trail: the title
  // with the page's actions and the Code button beside it (labels never wrap); the status row with the count, the page's
  // status, what it is (sub) and the as-of time; the owner line; then the purpose line (frontend-13: one header, so no
  // page drops its as-of or its Code).
  import { setContext, type Snippet } from 'svelte';
  import OwnerLine from './kit/OwnerLine.svelte';
  import MenuButton from './kit/MenuButton.svelte';
  import { delOwner as delOwnerOf, mayDel as mayDelOf, asksOf, type DelItem } from './kit/del.ts';
  import { when } from './kit/acting.ts';
  import type { CodeSpec, PromptSpec } from './ui.svelte.ts';
  import AgentPrompt from './AgentPrompt.svelte';
  import { pageSpec, promptOf } from './kit/prompts.ts';
  import Tabs from './kit/Tabs.svelte';
  import AsOf from './kit/AsOf.svelte';
  import CodeBtn from './kit/CodeBtn.svelte';
  import LearnMore from './kit/LearnMore.svelte';
  import { docsFor } from './kit/docs.ts';
  import { changing } from './data/blockFlow.svelte.ts';
  import { nav, tabTitle } from './ui.svelte.ts';
  // the object this page is about, as a block key (#/services/<name> is service:<name>): while a publish of it is not
  // served yet, the header says Changing, as every zone that names it does
  const KIND: Record<string, string> = { services: 'service', offerings: 'offering', 'golden-paths': 'golden-path', interfaces: 'interface', adapters: 'adapter' };
  // (Build's page of an offering or golden path, #/build/offer/<name>, is about the same object)
  const subject = $derived.by(() => { const seg = nav.hash.split('?')[0].replace(/^#\/?/, '').split('/'), [pg, nm] = seg[0] === 'build' && seg[2] ? [seg[1] === 'offer' ? 'offerings' : seg[1], seg[2]] : seg; return KIND[pg] && nm ? `${KIND[pg]}:${decodeURIComponent(nm)}` : ''; });
  // links: the links that end the purpose line before Learn more (Home's two doors, pkg/positioning)
  // mid: a control the page puts in the header row before its actions
  // status: the chips beside the title (a state, a tag); sub: the facts before the as-of (owner, kind, where it runs);
  // tail: what follows the as-of (Home's sources count); lead: what stands before the title (a person's avatar);
  // heading: what follows the title inside the h1 (a contract's version); actions2: a second action group on its own
  // bdi: the title is a name that may run right to left; hClass: the title's class (inferred-h mutes an inferred one);
  // hId: the title's id; focusable: a page moves focus to its title (tabindex -1)
  type Props = {
    title: string; n?: string | number; asOf?: string; purpose?: string; links?: readonly { label: string; href: string }[]; code?: CodeSpec | null;
    actions?: Snippet; actions2?: Snippet; mid?: Snippet; status?: Snippet; sub?: Snippet; tail?: Snippet; lead?: Snippet; heading?: Snippet;
    bdi?: boolean; hClass?: string; hId?: string; focusable?: boolean;
    // stamp: false on a page that read nothing (not found), which then shows no as-of time (flow audit M3)
    stamp?: boolean;
    // the EntityPage shell (#600 M16 phase 4): verdict, the page's one-sentence answer (a snippet when it draws a figure:
    // a FactFig, one figure one place); owner, the team that owns
    // what the page shows, read through the session (OwnerLine): 'You can change it', 'view only' or, for an agent,
    // that agents propose and a person publishes. A DelMenu in the header then draws only its ask, never a second line.
    // claims: the teams that claim what the page shows when they disagree; the owner line then names them
    // todo: an open count said as its own sentence after the verdict, a control that moves to the section it counts (cold
    // test 17 C3: never dead text run into the sentence before it)
    verdict?: string | Snippet; todo?: { text: string; to: string }; owner?: string; claims?: string[]; decides?: string;
    // the shell's fixed order after the page's own actions: primary, the page's one main button; ask, the Ask an agent
    // prompt; more, the More menu, whose destructive items (a DelMenu) go last and read in red; tabs, the page's
    // sections under the header
    // dels: the page's removals, the last rows of More in red (DelMenu, loaded with the page that has them, so the
    // first load stays in its budget), owned by delOwner; who may not remove them
    // reads the owner line with its ask instead and sees no removal
    dels?: DelItem[]; delOwner?: string;
    // drafts: false where the page has no control that sends a draft (V03): the owner line then promises none
    drafts?: boolean;
    primary?: Snippet; ask?: PromptSpec | null; more?: Snippet; tabs?: { items: [string, string, null, string][]; cur: string };
  };
  let { drafts, title, n, asOf, purpose, links = [], code = null, actions, actions2, mid, status, sub, tail, lead, heading, bdi = false, hClass, hId, focusable = false, stamp = true, verdict, todo, owner, claims, decides, primary, ask, more, tabs, dels = [], delOwner: dOwner }: Props = $props();
  const dOwn = $derived(dels.length ? delOwnerOf(dels, dOwner) : '');
  // the one removal answer (del.ts mayDel): a draft's withdrawal by its author rule, any other item by remove on its owner
  // RC85: only a refusal draws the ask; while the answer loads DelMenu's removals are busy, never the owner line's ask
  const refusedDel = $derived(dels.some((i) => !(i.by === undefined && !dOwn) && when(mayDelOf(i, dOwn), { loading: false, allowed: false, refused: true })));
  // R13-22 (RC63): a removal, or the ask for one, sits under More only, so the header's lead never offers a destructive
  // action (eu-prod led with "Ask to remove from the fleet"); the owner line says that changes go to the owner as drafts
  const asks = $derived(refusedDel ? asksOf(dels) : []);
  // the removals (or, refused, their asks) More offers
  const offerDels = $derived(dels.length > 0 && (!refusedDel || asks.length > 0));
  const lineOwner = $derived(owner || (asks.length ? dOwn : ''));
  const what = $derived(subject ? `this ${subject.slice(0, subject.indexOf(':')).replace('-', ' ')}` : 'it');
  const hasMore = $derived(!!more || offerDels);
  // DelMenu loads with the page that has removals (a component, never a read: no {#await} in markup)
  let Removals = $state<typeof import('./kit/DelMenu.svelte').default | null>(null);
  $effect(() => { if (offerDels && !Removals) void import('./kit/DelMenu.svelte').then((m) => (Removals = m.default)); });
  // Ask an agent (flow audit C4): every page has exactly one, here. A page that passes no ask gets the page's own prompt
  // (the one the "a" key copies), read once the page is drawn; ask={null} is a page with nothing to ask (not found).
  let pageAsk = $state<PromptSpec | null>(null);
  $effect(() => { void nav.hash; void title; if (ask === undefined) queueMicrotask(() => (pageAsk = promptOf(pageSpec()))); });
  const askSpec = $derived(ask === undefined ? pageAsk : ask);
  // an object page (a service, an offering, anything with an owner or a verdict) titles at --text-lg, a top-level page at --text-3xl
  const obj = $derived(!!(subject || verdict || lineOwner));
  setContext('pacto:ph-owner', () => !!owner);
  // The browser demo's "Show me how" (#600 M16 phase 12b, cold test minor 8): on an area's main page, help for that page
  // in place, with the guided demo of its user story one click further for whoever asks for it (leaving the page is the
  // reader's choice, never the button's). Offered only by a host that runs the demos (boot.js: __pactoShowMe) and stood
  // aside while one runs (html[data-story]). The help lives in showMe.ts, loaded only where such a host runs, so the
  // dashboard's first load carries none of it.
  const showHost = (window as unknown as { __pactoShowMe?: (id: string) => void }).__pactoShowMe;
  let SHOW_ME = $state<Record<string, [demo: string, help: string]>>({});
  if (showHost) void import('./showMe.ts').then((x) => (SHOW_ME = x.SHOW_ME));
  const showMe = $derived.by(() => {
    const hit = SHOW_ME[nav.hash.split('?')[0].replace(/^#\/?/, '')];
    return showHost && hit ? { help: hit[1], demo: () => showHost(hit[0]) } : null;
  });
  // the tab title follows this header's h1 (tabTitle), once the title and the address settle
  let h1El = $state<HTMLElement>();
  $effect(() => { void title; void nav.hash; queueMicrotask(() => { if (h1El?.isConnected) document.title = tabTitle(h1El.innerText ?? h1El.textContent); }); });
  let helpOpen = $state(false);
  const uid = $props.id();
  const helpId = `${uid}-help`;
</script>

<div class={obj ? 'ph obj' : 'ph'}>{@render lead?.()}<!-- svelte-ignore a11y_no_noninteractive_tabindex (only ever -1) --><h1 bind:this={h1El} class={hClass} id={hId} tabindex={focusable ? -1 : undefined}>{#if bdi}<bdi>{title}</bdi>{:else}{title}{/if}{@render heading?.()}</h1>{@render mid?.()}{#if actions || code || primary || askSpec || hasMore || showMe}<span class="ph-actions">{#if showMe}<button type="button" class="btn ph-showme" data-show-me aria-expanded={helpOpen ? 'true' : 'false'} aria-controls={helpId} onclick={() => (helpOpen = !helpOpen)}>Show me how</button>{/if}{@render actions?.()}{@render primary?.()}{#if askSpec}<AgentPrompt spec={askSpec} />{/if}{#if hasMore}<MenuButton label="More" aria="More actions" cls="ph-more">{@render more?.()}{#if offerDels}{#if Removals}<Removals items={dels} owner={dOwner} flat />{/if}{/if}</MenuButton>{/if}{#if code}<CodeBtn {code} />{/if}</span>{/if}<div class="ph-status">{#if n != null && n !== ''}<span class="n">{n}</span>{/if}{@render status?.()}{#if subject && changing.keys.includes(subject)}<span class="chip ph-changing" role="status">Changing</span>{/if}<!-- R4-40: Learn more ends a line of words, never alone on a line of its own. R5-39: it ends the purpose line, which says
what the page is (never beside "demo data" or a sources tally it is not about), and a page that read nothing (not found)
has no section to link -->
<span class="asof">{@render sub?.()}{#if stamp}<AsOf {asOf} sep={!!sub} />{/if}{@render tail?.()}{#if stamp && !purpose}{' '}<LearnMore r={docsFor(nav.hash)} />{/if}</span></div>{#if actions2}<span class="ph-actions">{@render actions2()}</span>{/if}{#if verdict || lineOwner || todo}<div class="ph-line">{#if verdict}<span class="ph-verdict">{#if typeof verdict === 'function'}{@render verdict()}{:else}{verdict}{/if}</span>{/if}{#if todo}{' '}<button type="button" class="linkb ph-todo" data-ph-todo={todo.to} onclick={() => { const e = document.getElementById(todo.to); e?.scrollIntoView({ block: 'start' }); e?.focus({ preventScroll: true }); }}>{todo.text}</button>{/if}{#if lineOwner}<OwnerLine owner={lineOwner} asks={[]} {claims} {decides} {what} drafts={drafts ?? (asks.length > 0 || dels.length > 0 || undefined)} />{/if}</div>{/if}</div>{#if showMe && helpOpen}<div class="callout ph-help" id={helpId} role="region" aria-label="How this page works"><p>{showMe.help}</p><p class="actions"><button type="button" class="btn" data-show-me-demo onclick={showMe.demo}>Walk me through it step by step</button> <button type="button" class="linkb" onclick={() => (helpOpen = false)}>Close</button></p></div>{/if}{#if purpose}<p class="purpose">{purpose}{#each links as l, i (l.href)}{i ? ' · ' : ' '}<a href={l.href} data-door>{l.label}</a>{/each}{#if stamp}{' '}<LearnMore r={docsFor(nav.hash)} />{/if}</p>{/if}{#if tabs}<Tabs items={tabs.items} cur={tabs.cur} />{/if}
