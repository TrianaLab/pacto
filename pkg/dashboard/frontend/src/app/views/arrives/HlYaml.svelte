<script lang="ts">
  // The mockup's hlYaml() (#600, M12d): the highlighted layer drawn under a code editor's transparent textarea, one block
  // per line so lines number and wrap at whole tokens. Segments, not an HTML string: Svelte escapes every character.
  import { yamlLine } from '../../yaml.ts';
  let { text }: { text: string } = $props();
  const lines = $derived.by(() => { const L = text.split('\n'); if (L.length > 1 && L.at(-1) === '') L.pop(); return L; });
</script>

<pre class="cv-hl" aria-hidden="true" data-vqa-overlay="1">{#each lines as l, i (i)}<span class="cl">{#each yamlLine(l) as s, j (j)}{#if s.c}<span class={s.c}>{s.t}</span>{:else}{s.t}{/if}{/each}{'\n'}</span>{/each}</pre>
