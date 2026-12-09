<script lang="ts">
  // The mockup's hlYaml() (#600, M12d): the highlighted layer drawn under a code editor's transparent textarea, one block
  // per line so lines number and wrap at whole tokens. Segments, not an HTML string: Svelte escapes every character.
  import { yamlLine } from '../../yaml.ts';
  // foc: the line indexes of the item the map has in focus, marked as the mockup's Code view marks them
  let { text, foc }: { text: string; foc?: Set<number> } = $props();
  const lines = $derived.by(() => { const L = text.split('\n'); if (L.length > 1 && L.at(-1) === '') L.pop(); return L; });
</script>

<pre class="cv-hl" aria-hidden="true" data-vqa-overlay="1">{#each lines as l, i (i)}<span class={foc?.has(i) ? 'cl foc' : 'cl'}>{#each yamlLine(l) as s, j (j)}{#if s.c}<span class={s.c}>{s.t}</span>{:else}{s.t}{/if}{/each}{'\n'}</span>{/each}</pre>
