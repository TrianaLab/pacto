<script lang="ts">
  // The mockup's viewGlossary: every term of the dashboard in one sentence (kit GLOSS, the same words the Term tooltips
  // show), each linking to the glossary of the docs.
  import PageHeader from '../../PageHeader.svelte';
  import { GLOSS } from '../../kit/kit.ts';
  const DOCS = 'https://pacto.run/latest/glossary/';
</script>

<PageHeader title="Glossary" purpose="Every term, in one sentence." />
<dl class="gloss">{#each Object.entries(GLOSS) as [k, [t, d]] (k)}<div id="g-{k}"><dt>{t}</dt><dd>{d} <a href={DOCS} target="_blank" rel="noopener">Read more in the docs</a></dd></div>{/each}</dl>
