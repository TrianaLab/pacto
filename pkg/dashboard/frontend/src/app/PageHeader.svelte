<script lang="ts">
  // The page header for every route (ph() as renderView and pageHeader() leave it): the title, an optional count,
  // the page's status, what it is (sub) with the as-of time, the page's actions with the Code button when the page has
  // declarations, then the purpose line (frontend-13: one header, so no page drops its as-of or its Code).
  import { setContext, type Snippet } from 'svelte';
  import OwnerLine from './kit/OwnerLine.svelte';
  import MenuButton from './kit/MenuButton.svelte';
  import { delOwner as delOwnerOf, asksOf, type DelItem } from './kit/del.ts';
  import { canChange } from '../lib/session.svelte.ts';
  import type { CodeSpec, PromptSpec } from './ui.svelte.ts';
  import AgentPrompt from './AgentPrompt.svelte';
  import Tabs from './kit/Tabs.svelte';
  import AsOf from './kit/AsOf.svelte';
  import CodeBtn from './kit/CodeBtn.svelte';
  import { changing } from './data/blockFlow.svelte.ts';
  import { nav } from './ui.svelte.ts';
  // the object this page is about, as a block key (#/services/<name> is service:<name>): while a publish of it is not
  // served yet, the header says Changing, as every zone that names it does
  const KIND: Record<string, string> = { services: 'service', offerings: 'offering', 'golden-paths': 'golden-path', interfaces: 'interface', adapters: 'adapter' };
  // (Build's page of an offering or golden path, #/build/offer/<name>, is about the same object)
  const subject = $derived.by(() => { const seg = nav.hash.split('?')[0].replace(/^#\/?/, '').split('/'), [pg, nm] = seg[0] === 'build' && seg[2] ? [seg[1] === 'offer' ? 'offerings' : seg[1], seg[2]] : seg; return KIND[pg] && nm ? `${KIND[pg]}:${decodeURIComponent(nm)}` : ''; });
  // mid: a control the page puts in the header row before its actions
  // status: the chips beside the title (a state, a tag); sub: the facts before the as-of (owner, kind, where it runs);
  // tail: what follows the as-of (Home's sources count); lead: what stands before the title (a person's avatar);
  // heading: what follows the title inside the h1 (a contract's version); actions2: a second action group on its own
  // bdi: the title is a name that may run right to left; hClass: the title's class (inferred-h mutes an inferred one);
  // hId: the title's id; focusable: a page moves focus to its title (tabindex -1)
  type Props = {
    title: string; n?: string | number; asOf?: string; purpose?: string; code?: CodeSpec | null;
    actions?: Snippet; actions2?: Snippet; mid?: Snippet; status?: Snippet; sub?: Snippet; tail?: Snippet; lead?: Snippet; heading?: Snippet;
    bdi?: boolean; hClass?: string; hId?: string; focusable?: boolean;
    // the EntityPage shell (#600 M16 phase 4): verdict, the page's one-sentence answer; owner, the team that owns
    // what the page shows, read through the session (OwnerLine): 'You can change it', 'view only' or, for an agent,
    // that agents propose and a person publishes. A DelMenu in the header then draws only its ask, never a second line.
    // claims: the teams that claim what the page shows when they disagree; the owner line then names them
    verdict?: string; owner?: string; claims?: string[];
    // the shell's fixed order after the page's own actions: primary, the page's one main button; ask, the Ask an agent
    // prompt; more, the More menu, whose destructive items (a DelMenu) go last and read in red; tabs, the page's
    // sections under the header
    // dels: the page's removals, the last rows of More in red (DelMenu, loaded with the page that has them, so the
    // first load stays in its budget), owned by delOwner; who may not remove them
    // reads the owner line with its ask instead and sees no removal
    dels?: DelItem[]; delOwner?: string;
    primary?: Snippet; ask?: PromptSpec | null; more?: Snippet; tabs?: { items: [string, string, string | number | null | undefined, string][]; cur: string };
  };
  let { title, n, asOf, purpose, code = null, actions, actions2, mid, status, sub, tail, lead, heading, bdi = false, hClass, hId, focusable = false, verdict, owner, claims, primary, ask, more, tabs, dels = [], delOwner: dOwner }: Props = $props();
  const dOwn = $derived(dels.length ? delOwnerOf(dels, dOwner) : '');
  const mayDel = $derived(!dOwn || canChange(dOwn));
  const asks = $derived(mayDel ? [] : asksOf(dels));
  const lineOwner = $derived(owner || (asks.length ? dOwn : ''));
  const what = $derived(subject ? `this ${subject.slice(0, subject.indexOf(':')).replace('-', ' ')}` : 'it');
  const hasMore = $derived(!!more || (dels.length > 0 && mayDel));
  setContext('pacto:ph-owner', () => !!owner);
  // The browser demo's "Show me how" (#600 M16 phase 12b, cold test minor 8): on an area's main page, help for that page
  // in place, with the guided demo of its user story one click further for whoever asks for it (leaving the page is the
  // reader's choice, never the button's). Offered only by a host that runs the demos (boot.js: __pactoShowMe) and stood
  // aside while one runs (html[data-story]).
  const SHOW_ME: Record<string, [demo: string, help: string]> = {
    '': ['fix', 'Home lists what your teams have to do. Decide waits for your answer, Fix is something broken and Review is worth a look. Open Why? on an item to see its cause, or Fix to change it.'],
    delivery: ['delivery', 'Delivery shows each change on its way to production. A change waits at a gate until its checks pass or a person approves it. Open a change to see why it waits and what to do next.'],
    offerings: ['request', 'Offerings are the databases, caches, queues and more that your platform team runs. Pick one and choose Request to add it to a service, or start a new service from a golden path.'],
    'build/offer': ['offer', 'An offering is something your platform team runs for other teams. Build one from an interface, pick the adapter each environment uses, then publish it so teams can request it.'],
    'build/path': ['environment', 'The ladder is the order a change moves through your environments, from test to production. Add an environment, place it on the ladder, then publish the change.'],
    'build/service': ['preview', 'Change a service here: add what it uses, try the change in a temporary environment, then publish it.'],
  };
  const showMe = $derived.by(() => {
    const host = (window as unknown as { __pactoShowMe?: (id: string) => void }).__pactoShowMe;
    const hit = SHOW_ME[nav.hash.split('?')[0].replace(/^#\/?/, '')];
    return host && hit ? { help: hit[1], demo: () => host(hit[0]) } : null;
  });
  let helpOpen = $state(false);
  const uid = $props.id();
  const helpId = `${uid}-help`;
</script>

<div class="ph">{@render lead?.()}<!-- svelte-ignore a11y_no_noninteractive_tabindex (only ever -1) --><h1 class={hClass} id={hId} tabindex={focusable ? -1 : undefined}>{#if bdi}<bdi>{title}</bdi>{:else}{title}{/if}{@render heading?.()}</h1>{#if n != null && n !== ''}<span class="n">{n}</span>{/if}{@render status?.()}{#if subject && changing.keys.includes(subject)}<span class="chip ph-changing" role="status">Changing</span>{/if}<span class="asof">{@render sub?.()}<AsOf {asOf} />{@render tail?.()}</span>{@render mid?.()}{#if actions || code || primary || ask || hasMore || showMe}<span class="ph-actions">{#if showMe}<button type="button" class="btn ph-showme" data-show-me aria-expanded={helpOpen ? 'true' : 'false'} aria-controls={helpId} onclick={() => (helpOpen = !helpOpen)}>Show me how</button>{/if}{@render actions?.()}{@render primary?.()}{#if ask}<AgentPrompt spec={ask} />{/if}{#if hasMore}<MenuButton label="More" aria="More actions" cls="ph-more">{@render more?.()}{#if mayDel && dels.length}{#await import('./kit/DelMenu.svelte') then M}<M.default items={dels} owner={dOwner} flat />{/await}{/if}</MenuButton>{/if}{#if code}<CodeBtn {code} />{/if}</span>{/if}{#if actions2}<span class="ph-actions">{@render actions2()}</span>{/if}{#if verdict || lineOwner}<div class="ph-line">{#if verdict}<span class="ph-verdict">{verdict}</span>{/if}{#if lineOwner}<OwnerLine owner={lineOwner} {asks} {claims} {what} />{/if}</div>{/if}</div>{#if showMe && helpOpen}<div class="callout ph-help" id={helpId} role="region" aria-label="How this page works"><p>{showMe.help}</p><p class="actions"><button type="button" class="btn" data-show-me-demo onclick={showMe.demo}>Walk me through it step by step</button> <button type="button" class="linkb" onclick={() => (helpOpen = false)}>Close</button></p></div>{/if}{#if purpose}<p class="purpose">{purpose}</p>{/if}{#if tabs}<Tabs items={tabs.items} cur={tabs.cur} />{/if}
