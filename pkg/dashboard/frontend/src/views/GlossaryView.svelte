<script lang="ts">
  // #/glossary: every word the dashboard uses with a special meaning, one sentence each,
  // and the five parts of a status strip. ?term= scrolls to one and marks it.
  import { tick } from 'svelte';
  import ListPage from '../components/ListPage.svelte';
  import { GLOSSARY } from '../lib/glossary.ts';

  let { term = '' }: { term?: string } = $props();

  const PARTS = ['contract-valid', 'runtime-conforms', 'dependencies-fit', 'health', 'ready-for-production'];
  const words = GLOSSARY.filter((t) => !PARTS.includes(t.id)).sort((a, b) => a.term.localeCompare(b.term));
  const parts = PARTS.map((id) => GLOSSARY.find((t) => t.id === id)!);

  $effect(() => {
    const id = term;
    if (!id) return;
    void tick().then(() => document.getElementById(`term-${id}`)?.scrollIntoView({ block: 'center' }));
  });
</script>

{#snippet list(items: typeof GLOSSARY)}
  <dl class="gl">
    {#each items as t (t.id)}
      <div class="gl-row" id="term-{t.id}" class:gl-on={t.id === term}>
        <dt><dfn>{t.term}</dfn></dt>
        <dd>{t.meaning} <a href={t.docs} target="_blank" rel="noopener">Docs</a></dd>
      </div>
    {/each}
  </dl>
{/snippet}

<ListPage view="glossary">
  <section aria-labelledby="gl-words">
    <h2 id="gl-words" class="t-section-title">Words</h2>
    {@render list(words)}
  </section>
  <section aria-labelledby="gl-parts">
    <h2 id="gl-parts" class="t-section-title">The five parts of a status</h2>
    {@render list(parts)}
  </section>
</ListPage>

<style>
  .gl { display: grid; gap: var(--sp-2); margin: 0; }
  .gl-row { display: grid; grid-template-columns: minmax(8rem, 14rem) minmax(0, 1fr); gap: var(--sp-1) var(--sp-3); padding: var(--sp-2); border-radius: var(--radius-sm); }
  .gl-on { background: var(--c-accent-bg); }
  .gl dt, .gl dd { margin: 0; overflow-wrap: anywhere; }
  .gl dfn { font-style: normal; font-weight: 600; }
  @container (max-width: 30rem) { .gl-row { grid-template-columns: minmax(0, 1fr); } }
  @media (max-width: 480px) { .gl-row { grid-template-columns: minmax(0, 1fr); } }
</style>
