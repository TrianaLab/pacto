<script lang="ts">
  // One rule for every empty or no-match state (cold test 5 C1): a title that says what is missing, one plain sentence
  // that says why, and the action that fixes it when the person may take it ("No database yet", "Add data"). Children
  // add a second way out, such as a link back. name: a name the title ends on, isolated for right-to-left text. Every page draws its empty state with this, never its own markup.
  import type { Snippet } from 'svelte';
  type Act = { label: string; href?: string; onclick?: () => void };
  let { title, name = '', why = '', act, children, ...rest }: { title: string; name?: string; why?: string; act?: Act | null; children?: Snippet; [k: `data-${string}`]: string | undefined } = $props();
</script>

<div class="empty" {...rest}>{#if name}<b>{title} <bdi>{name}</bdi></b>{:else}<b>{title}</b>{/if}{why}{#if act}{#if act.href}<a class="btn primary" href={act.href} data-empty-act>{act.label}</a>{:else}<button type="button" class="btn primary" onclick={act.onclick} data-empty-act>{act.label}</button>{/if}{/if}{@render children?.()}</div>
