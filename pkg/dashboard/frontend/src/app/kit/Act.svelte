<script lang="ts">
  // One rule for an action that cannot run (cold test 4 B6 and C18, cold test 5 e): it is disabled, and its reason stands
  // beside it, named by aria-describedby, so no click is ever silent and nothing looks enabled that does nothing. why: the
  // reason, '' when it runs (offWhy picks the first that holds). whyId: the id its reason has; whyShared: another Act with
  // that whyId shows the same reason, so this one points at it instead of repeating it. busy: disabled while it works, with no reason. href: a link, inert while blocked.
  import type { Snippet } from 'svelte';
  import type { HTMLAnchorAttributes, HTMLButtonAttributes } from 'svelte/elements';
  type Props = Omit<HTMLButtonAttributes, 'disabled' | 'onclick' | 'children'> & { why?: string; whyId?: string; whyShared?: boolean; busy?: boolean; href?: string; onclick?: (e: MouseEvent) => void; children: Snippet };
  let { why = '', whyId = '', whyShared = false, busy = false, href = '', onclick, children, ...rest }: Props = $props();
  const own = $props.id();
  const id = $derived(whyId || own);
  const by = $derived(why ? id : undefined);
</script>

{#if href}<a {...rest as HTMLAnchorAttributes} {href} aria-disabled={why || busy ? 'true' : undefined} aria-busy={busy ? 'true' : undefined} aria-describedby={by} onclick={(e) => { if (why || busy) e.preventDefault(); else onclick?.(e); }}>{@render children()}</a>
{:else}<button type="button" {...rest} disabled={!!why || busy} aria-busy={busy ? 'true' : undefined} aria-describedby={by} {onclick}>{@render children()}</button>{/if}{#if why && !whyShared}<span class="more" {id} data-act-why>{why}</span>{/if}
