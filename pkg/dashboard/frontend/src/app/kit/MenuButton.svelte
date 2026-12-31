<script lang="ts">
  // MenuButton is the one button that opens a menu (the Audit log's Export, More, the page header's More and Ask for this
  // change): a real button (aria-haspopup="menu") with the .btn look that toggles the open attribute of its wrapper; kit/ovm.ts
  // owns that attribute (aria-expanded, Escape, outside click, choosing an item, its own layer). Every other place that
  // wants a menu uses it, so a hand-rolled menu button never drifts off-centre again (a grep test forbids one outside the kit).
  import type { Snippet } from 'svelte';

  let { label, aria, btn = '', cls = '', list = '', data = {}, children }: {
    label: string; aria?: string; btn?: string; cls?: string; list?: string; data?: Record<string, string>; children: Snippet;
  } = $props();
  const id = $props.id();
</script>

<!-- the menu pattern (U46): the list is role=menu and each item a menuitem (kit/ovm.ts marks the items as it opens) -->
<div class="ovm {cls}"><button type="button" class="btn {btn}" aria-haspopup="menu" aria-expanded="false" aria-controls={id} aria-label={aria} {...data}>{label}</button><div class="ovm-l {list}" role="menu" {id} aria-label={aria ?? label}>{@render children()}</div></div>
