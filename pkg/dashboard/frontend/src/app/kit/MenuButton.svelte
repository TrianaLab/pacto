<script lang="ts">
  // MenuButton is the one button that opens a menu (the Audit log's Export, More, the page header's More and Ask for this
  // change): a details/summary with the .btn look, aria-expanded kept in step, and the overflow-menu behaviour of
  // kit/ovm.ts (Escape, outside click, choosing an item, its own layer). Every other place that wants a menu uses it, so
  // a hand-rolled summary.btn never drifts off-centre again (a grep test forbids one outside the kit).
  import type { Snippet } from 'svelte';

  let { label, aria, btn = '', cls = '', list = '', data = {}, children }: {
    label: string; aria?: string; btn?: string; cls?: string; list?: string; data?: Record<string, string>; children: Snippet;
  } = $props();
  let open = $state(false);
</script>

<details class="ovm {cls}" ontoggle={(e) => (open = e.currentTarget.open)}><summary class="btn {btn}" aria-label={aria} aria-expanded={open} {...data}>{label}</summary><div class="ovm-l {list}">{@render children()}</div></details>
