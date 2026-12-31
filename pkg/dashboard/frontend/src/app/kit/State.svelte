<script lang="ts">
  import Identifier from './Identifier.svelte';
  // State (R12-12, RC60): the one renderer of every read and refusal state a page draws instead of, or above, its answer.
  // kit/Empty, NoMatch, NotFound, LoadError, Missing and Refusal are its named doors, so a call site keeps its words while
  // every state draws here: each says why and offers the fixing action, the same one for the same state on every page.
  //   loading   what it waits for (kit/Waiting, with its one time bound)
  //   slow      a read that answers late: never "the connection dropped"; Try again, and the usual fleet when grown
  //   partial   what Pacto could not read and what it leaves unknown, with Try again
  //   empty     a title, the reason and the action that fixes it (Connect a data source, Widen the window…), else Search
  //   notFound  the same, drawn by kit/NotFound with its trail and title
  //   noMatch   what was searched and where, and a search of everything for the same words (or act, the screen's own way on)
  //   refused   one plain cause and one next step; a refusal of the person's role is Ask for access (kit/WhoCan), the same
  //             button with a named contact on every page
  //   error     the real cause and Try again (Reload when Pacto was updated), never without an action
  import type { Snippet } from 'svelte';
  import { openSearch, searchFor } from '../ui.svelte.ts';
  import { retried, failureOf, type Failure } from '../data/errors.ts';
  import { refusalSaid, roleRefusal, type RefusalLike } from '../data/refusal.ts';
  import { missingSaid } from '../data/core.ts';
  import Waiting from './Waiting.svelte';
  import Chunk from './Chunk.svelte';
  // WhoCan loads with the first refusal that asks (kit/Chunk, as kit/Act does), so the shell's first load never carries the ask's reads
  const whoCan = () => import('./WhoCan.svelte');
  export type ReadState = 'loading' | 'slow' | 'partial' | 'empty' | 'notFound' | 'noMatch' | 'refused' | 'error';
  type Act = { label: string; href?: string; onclick?: () => void };
  type P = {
    state: ReadState;
    title?: string; name?: string; why?: string; act?: Act | null; children?: Snippet;
    f?: Failure; error?: unknown; retry?: () => void;
    missing?: readonly string[] | null; what?: string;
    r?: RefusalLike; tone?: 'err' | 'warn'; owner?: string;
    q?: string; where?: string; say?: string;
    [k: `data-${string}`]: string | undefined;
  };
  let { state, title = '', name = '', why = '', act = null, children, f: given, error, retry, missing, what = 'the counts that depend on it', r, tone = 'err', owner = '', q = '', where = '', say = '', ...rest }: P = $props();
  const f = $derived(state === 'error' || state === 'slow' || state === 'partial' ? (given ?? failureOf(error)) : null);
  // R6-08: Try again reads the frame again too (who is signed in, the scope), never only the page's own read
  const again0 = () => { if (f?.act === 'Reload' || !retry) { location.reload(); return; } retry(); };
  // R14-13 (RC60): one Try again per page (kit/oneRetry): the first failed, slow or partial state drawn carries it, and it
  // retries every such read on the page; the others say what happened with no second button
  import { registerRetry, carries, retryAll } from './oneRetry.svelte.ts';
  import { onDestroy, untrack } from 'svelte';
  const reg = untrack(() => (state === 'error' || state === 'slow' || state === 'partial' ? registerRetry(() => again0()) : null));
  onDestroy(() => reg?.drop());
  const one = $derived(!reg || carries(reg.id));
  const again = () => { if (f?.act === 'Reload') { location.reload(); return; } retried(); retryAll(); };
  const s = $derived(state === 'refused' && r ? refusalSaid(r) : null);
  const ask = $derived(state === 'refused' && !!r && !!owner && roleRefusal(r.code));
</script>

{#if state === 'loading'}<Waiting say={say || 'Loading…'} {retry} {...rest} />
{:else if state === 'error' || state === 'slow'}<p class="callout {f?.kind === 'slow' ? 'warn' : 'err'}" role="alert" data-load-error={f?.kind} data-state={state} {...rest}>{f?.text}{#if one}{' '}<button type="button" class="btn sm" onclick={again} data-load-error-act>{f?.act}</button>{/if}</p>
{:else if state === 'partial'}{#if missing?.length}<p class="callout err" role="alert" data-load-error="failed" data-state="partial" data-missing={missing.join('|')} {...rest}>Pacto could not read {missingSaid(missing)}, so {what} {what.endsWith('s') ? 'are' : 'is'} unknown.{#if one}{' '}<button type="button" class="btn sm" onclick={again} data-load-error-act>Try again</button>{/if}</p>{/if}
{:else if state === 'refused' && s}<p class="callout {tone}" role="alert" data-refusal data-state="refused" data-code={r?.code || undefined}><span data-served-text={s.served || undefined}>{s.cause}</span>{' '}{#if ask}<Chunk load={whoCan}>{#snippet children(W)}<W.default {owner} what={s.next.what} />{/snippet}</Chunk>{:else if s.next.href}<a href={s.next.href} data-refusal-next>{s.next.text}</a>{:else}<span data-refusal-next>{s.next.text}</span>{/if}{#if !ask}.{/if}{#if s.next.cli}{' '}<details class="lbl" data-refusal-code><summary>Code</summary>{' '}<Identifier full={s.next.cli} /></details>{/if}</p>
{:else if state === 'noMatch'}<p class="more" data-nomatch data-state="noMatch" role="status" {...rest}>No {where} matches “{q}”. {#if act?.href}<a href={act.href} data-nomatch-act>{act.label}</a>{:else if act}<button type="button" class="linkb" data-nomatch-act onclick={act.onclick}>{act.label}</button>{:else}<button type="button" class="linkb" data-nomatch-everywhere onclick={() => searchFor(q)}>Search everything for “{q}”</button>{/if}</p>
{:else}
<!-- the title, the reason and the actions are separate words (W30 W39: "delivered.Search Pacto" ran together) -->
<div class="empty" data-state={state} {...rest}>{#if name}<b>{title} <bdi>{name}</bdi></b>{:else}<b>{title}</b>{/if}{#if why}{' '}{why.trim()}{/if}{' '}{#if act}{#if act.href}<a class="btn primary" href={act.href} data-empty-act>{act.label}</a>{:else}<button type="button" class="btn primary" onclick={act.onclick} data-empty-act>{act.label}</button>{/if}{/if}{#if act && children}{' '}{/if}{@render children?.()}{#if !act && !children}<button type="button" class="btn" onclick={openSearch} data-empty-act>Search Pacto</button>{/if}</div>
{/if}
