<script lang="ts">
  // The mockup's showHelp: the keyboard shortcuts.
  import Dialog from './Dialog.svelte';
</script>

<Dialog label="Keyboard shortcuts"><h2 tabindex="-1">Keyboard shortcuts</h2><dl class="kvg"><dt>Ctrl or ⌘ + K, /</dt><dd>Search and commands</dd><dt>?</dt><dd>This list</dd><dt>g then m</dt><dd>Home, what needs me</dd><dt>g then o</dt><dd>Home</dd><dt>[</dt><dd>Collapse or expand the sidebar</dd><dt>g then f</dt><dd>Change feed</dd><dt>j / k</dt><dd>Next or previous problem in a list</dd><dt>Enter or Space</dt><dd>Open a node, or explain a problem mark</dd><dt>Esc</dt><dd>Close a dialog, or step back in an explanation</dd><dt>Shift + click</dt><dd>Pin an item for comparison</dd><dt>a</dt><dd>Copy the agent prompt of the focused item, or of the page</dd></dl><p class="more">Prompts assume your agent is connected once, from Agents in the top bar.</p><!-- svelte-ignore a11y_autofocus --><div class="actions"><button type="button" class="btn" data-dclose="1" autofocus>Close</button></div></Dialog>
