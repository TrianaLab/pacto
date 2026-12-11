<script lang="ts">
  // The page header's Code button: it opens the Code view with the server's YAML.
  import { openDialog, type CodeSpec } from '../ui.svelte.ts';
  let { code }: { code: CodeSpec } = $props();
</script>

<button type="button" class="btn code-btn" data-code="1" aria-haspopup="dialog" onclick={() => openDialog({ kind: 'code', code })}><span aria-hidden="true">{'{ }'}</span> Code</button>
