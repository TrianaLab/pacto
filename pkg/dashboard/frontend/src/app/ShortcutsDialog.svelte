<script lang="ts">
  // showHelp: the keyboard shortcuts.
  import Dialog from './Dialog.svelte';
  import { modKey } from './kit/words.ts';
</script>

<Dialog label="Keyboard shortcuts"><h2 tabindex="-1">Keyboard shortcuts</h2><dl class="kvg"><dt>{modKey()} K, /</dt><dd>Search and commands</dd><dt>?</dt><dd>This list</dd><dt>g then m</dt><dd>Home, what you have to do</dd><dt>[</dt><dd>Collapse or expand the sidebar</dd><dt>j / k</dt><dd>Next or previous problem in a list</dd><dt>Enter or Space</dt><dd>Open a node, or explain a problem mark</dd><dt>Esc</dt><dd>Close a dialog, or step back in an explanation</dd><dt>a</dt><dd>Copy the agent prompt of the focused item, or of the page</dd></dl><p class="more">Prompts assume your agent is connected once, from Connect an agent in your menu.</p><!-- svelte-ignore a11y_autofocus --><div class="actions"><button type="button" class="btn" data-dclose="1" autofocus>Close</button></div></Dialog>
