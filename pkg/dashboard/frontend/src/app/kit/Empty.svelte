<script lang="ts">
  // One rule for every empty or no-match state (cold test 5 C1): a title that says what is missing, one plain sentence
  // that says why, and the action that fixes it when the person may take it ("No database yet", "Add data"). Children
  // add a second way out, such as a link back. name: a name the title ends on, isolated for right-to-left text. Every page draws its empty state with this, never its own markup.
  // An empty state is never a dead end (path coverage, dead-end root cause 4): with no action and no second way out of
  // its own, it offers search, which reaches every object Pacto holds.
  import type { Snippet } from 'svelte';
  import { openSearch } from '../ui.svelte.ts';
  type Act = { label: string; href?: string; onclick?: () => void };
  // R4-26 (RC24): why is required, so no empty, error or not-found state is drawn without its reason; R8-25 (RC60): act is
  // required too, so every call site names the action that fixes it (null only where none exists, which offers search)
  let { title, name = '', why, act, children, ...rest }: { title: string; name?: string; why: string; act: Act | null; children?: Snippet; [k: `data-${string}`]: string | undefined } = $props();
</script>

<!-- the title, the reason and the actions are separate words (W30 W39: "delivered.Search Pacto" ran together) -->
<div class="empty" {...rest}>{#if name}<b>{title} <bdi>{name}</bdi></b>{:else}<b>{title}</b>{/if}{#if why}{' '}{why.trim()}{/if}{' '}{#if act}{#if act.href}<a class="btn primary" href={act.href} data-empty-act>{act.label}</a>{:else}<button type="button" class="btn primary" onclick={act.onclick} data-empty-act>{act.label}</button>{/if}{/if}{#if act && children}{' '}{/if}{@render children?.()}{#if !act && !children}<button type="button" class="btn" onclick={openSearch} data-empty-act>Search Pacto</button>{/if}</div>
