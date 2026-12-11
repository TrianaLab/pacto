<script lang="ts">
  // The Glossary (User menu > Glossary, a glossary term in search, and the old #/glossary): every visible word in one plain
  // line, the lexicon first. term opens on that entry; the filter finds a word by its old names too ('rung' finds Step).
  import Dialog from './Dialog.svelte';
  import { GLOSSARY, glossaryEntry } from './kit/kit.ts';
  const DOCS = 'https://pacto.run/latest/glossary/';
  let { term = '' }: { term?: string } = $props();
  const on = $derived(term ? glossaryEntry(term)?.k ?? '' : '');
  let q = $state('');
  const shown = $derived.by(() => {
    const n = q.trim().toLowerCase();
    return n ? GLOSSARY.filter((e) => e.t.toLowerCase().includes(n) || e.aka.some((a) => a.includes(n)) || e.d.toLowerCase().includes(n)) : GLOSSARY;
  });
  $effect(() => { if (on) document.getElementById('g-' + on)?.scrollIntoView?.({ block: 'center' }); });
</script>

<Dialog label="Glossary" slide><h2 tabindex="-1">Glossary</h2><p class="more">Every word the dashboard uses, in one line. <a href={DOCS} target="_blank" rel="noopener">The full glossary in the docs</a></p>
  <label class="visually-hidden" for="gloss-q">Find a word</label><input id="gloss-q" type="search" placeholder="Find a word, such as rung" autocomplete="off" bind:value={q}>
  <dl class="gloss">{#each shown as e (e.k)}<div id="g-{e.k}" class:on={e.k === on}><dt>{e.t}</dt><dd>{e.d}</dd></div>{:else}<p class="more">No word matches “{q}”.</p>{/each}</dl>
  <div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div></Dialog>
