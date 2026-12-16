<script lang="ts">
  // Why? (#600 M16 phase 13d): the one way to open why something is so, the drawer of a finding (pk) or the page that
  // explains it (href), from the rail, a list of problems, a cause or a change on the ladders.
  import { withQ, pathOf } from './kit.ts';
  let { pk = '', href = '', sm = true, title }: { pk?: string; href?: string; sm?: boolean; title?: string } = $props();
</script>

<a class="btn" class:sm href={href || withQ(pathOf(), { drill: pk, dp: '', df: '' })} {title} data-why>Why?</a>
