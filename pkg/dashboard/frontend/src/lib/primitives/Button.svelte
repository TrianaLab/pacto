<script lang="ts">
  // The one button (#600 P22b). variant: secondary (default), primary, ghost or danger;
  // size: md or sm, from the tokens in components.css. With href it is a link drawn as
  // a button, so a page never hand-rolls <a class="btn">. Other attributes pass through.
  import type { Snippet } from 'svelte';

  interface Props {
    variant?: 'secondary' | 'primary' | 'ghost' | 'danger';
    size?: 'md' | 'sm';
    href?: string;
    type?: 'button' | 'submit';
    children?: Snippet;
    class?: string;
    [attr: string]: unknown;
  }
  let { variant = 'secondary', size = 'md', href = undefined, type = 'button', children, class: extra = '', ...rest }: Props = $props();
  const cls = $derived(['btn', variant !== 'secondary' && `btn-${variant}`, size === 'sm' && 'btn-sm', extra].filter(Boolean).join(' '));
</script>

{#if href !== undefined}
  <a {href} {...rest} class={cls}>{@render children?.()}</a>
{:else}
  <button {type} {...rest} class={cls}>{@render children?.()}</button>
{/if}
