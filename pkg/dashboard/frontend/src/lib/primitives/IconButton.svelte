<script lang="ts">
  // A button that shows only a glyph (#600 P22b). label is required: it is the
  // accessible name and the tooltip, so an icon is never the only clue.
  import type { Snippet } from 'svelte';

  let { label, size = 'sm', children, class: extra = '', ...rest }: { label: string; size?: 'sm' | 'md'; children?: Snippet; class?: string; [attr: string]: unknown } = $props();
</script>

<button type="button" {...rest} class={['btn btn-ghost', size === 'sm' && 'btn-sm', extra].filter(Boolean).join(' ')} aria-label={label} title={label}>
  <span aria-hidden="true">{@render children?.()}</span>
</button>
