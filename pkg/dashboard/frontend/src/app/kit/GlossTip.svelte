<script lang="ts">
  // The mockup's glossary tooltip: one #gloss-tip for the page. Hovering or focusing a Term shows its sentence under it;
  // leaving for anything but the tip, focusing elsewhere or Escape hides it.
  import { GLOSS } from './kit.ts';
  let g = $state<[string, string] | null>(null);
  let pos = $state('');
  function show(el: HTMLElement) {
    const x = GLOSS[el.dataset.term ?? '']; if (!x) return;
    g = x; const r = el.getBoundingClientRect();
    pos = `left: ${Math.min(innerWidth - 300, Math.max(8, r.left))}px; top: ${r.bottom + 6}px;`;
    el.setAttribute('aria-describedby', 'gloss-tip');
  }
  const term = (e: Event) => (e.target as Element).closest?.<HTMLElement>('.term');
  function over(e: MouseEvent) { const el = term(e); if (el) show(el); else if (!(e.target as Element).closest?.('#gloss-tip')) g = null; }
  function focusin(e: FocusEvent) { const el = term(e); if (el) show(el); else g = null; }
  function keydown(e: KeyboardEvent) { if (e.key === 'Escape') g = null; }
</script>

<svelte:document onmouseover={over} onfocusin={focusin} onkeydown={keydown} />
<div id="gloss-tip" role="tooltip" hidden={!g} style={pos || undefined}>{#if g}<b>{g[0]}</b> {g[1]} <a href="#/glossary">Glossary</a>{/if}</div>
