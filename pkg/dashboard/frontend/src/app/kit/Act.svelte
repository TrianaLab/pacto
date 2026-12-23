<script lang="ts">
  // One rule for an action that cannot run (cold test 4 B6 and C18, cold test 5 e): it is disabled, and its reason stands
  // beside it, named by aria-describedby, so no click is ever silent and nothing looks enabled that does nothing. why: the
  // reason, '' when it runs (offWhy picks the first that holds). whyId: the id its reason has; whyShared: another Act with
  // that whyId shows the same reason, so this one points at it instead of repeating it. busy: disabled while it works, with no reason. href: a link, inert while blocked.
  import type { Snippet } from 'svelte';
  // action (required, round 3 M2 RC02): what the control does to which owner's object, or 'local' for a step on the page
  // alone. may() answers it: a denied action is disabled up front with who can act and a working ask (WhoCan) beside it.
  import type { HTMLAnchorAttributes, HTMLButtonAttributes } from 'svelte/elements';
  import { may, type Want } from './acting.ts';
  import WhoCan from './WhoCan.svelte';
  type Props = Omit<HTMLButtonAttributes, 'disabled' | 'onclick' | 'children'> & { action: Want; why?: string; whyId?: string; whyShared?: boolean; busy?: boolean; href?: string; onclick?: (e: MouseEvent) => void; children: Snippet };
  let { action, why: own0 = '', whyId = '', whyShared = false, busy = false, href = '', onclick, children, ...rest }: Props = $props();
  const m = $derived(may(action));
  // the permission comes first: a person who may not act reads who can, never a form reason they cannot use
  const denied = $derived(!m.allowed && typeof action === 'object');
  const why = $derived(denied ? m.why : own0);
  const own = $props.id();
  const id = $derived(whyId || own);
  const by = $derived(why ? id : undefined);
</script>

{#if href}<a {...rest as HTMLAnchorAttributes} {href} aria-disabled={why || busy ? 'true' : undefined} aria-busy={busy ? 'true' : undefined} aria-describedby={by} onclick={(e) => { if (why || busy) e.preventDefault(); else onclick?.(e); }}>{@render children()}</a>
{:else}<button type="button" {...rest} disabled={!!why || busy} aria-busy={busy ? 'true' : undefined} aria-describedby={by} {onclick}>{@render children()}</button>{/if}{#if denied && typeof action === 'object'}<span class="more" {id} data-act-why data-act-denied={m.ask}>{m.why} <WhoCan owner={action.owner} what={action.what ? `${action.verb} ${action.what}` : ''} bare /></span>{:else if why && !whyShared}<span class="more" {id} data-act-why>{why}</span>{/if}
