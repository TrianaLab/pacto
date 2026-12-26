<script lang="ts">
  // The Glossary (the top bar's Help, a glossary term in search, and the old #/glossary): every visible word in one plain
  // line, the lexicon first. term opens on that entry; the filter finds a word by its old names too ('rung' finds Step).
  // Flow audit C12: the filter is the first control after the title, and the address carries ?glossary= while it is open, so a link to it can be
  // shared; closing takes it out again.
  import { docsAt } from './kit/docs.ts';
  import Dialog from './Dialog.svelte';
  import { GLOSSARY, glossaryEntry } from './kit/kit.ts';
  import { openDialog } from './ui.svelte.ts';
  import NoMatch from './kit/NoMatch.svelte';
  const DOCS = $derived(docsAt('glossary.md'));
  let { term = '' }: { term?: string } = $props();
  const on = $derived(term ? glossaryEntry(term)?.k ?? '' : '');
  let q = $state('');
  const shown = $derived.by(() => {
    const n = q.trim().toLowerCase();
    return n ? GLOSSARY.filter((e) => e.t.toLowerCase().includes(n) || e.aka.some((a) => a.includes(n)) || e.d.toLowerCase().includes(n)) : GLOSSARY;
  });
  $effect(() => { if (on) document.getElementById('g-' + on)?.scrollIntoView?.({ block: 'center' }); });
  // the address while it is open: replaceState, so opening and closing it adds no history entry and reads no page again
  const setAddr = (v: string | null) => {
    const [p, qs = ''] = location.hash.split('?'), sp = new URLSearchParams(qs);
    if (v == null) { if (!sp.has('glossary')) return; sp.delete('glossary'); } else sp.set('glossary', v);
    history.replaceState(history.state, '', location.pathname + location.search + (p || '#/') + (sp.size ? '?' + sp : ''));
  };
  $effect(() => {
    setAddr(term || '1');
    return () => setAddr(null);
  });
</script>

<Dialog label="Glossary" slide><h2 tabindex="-1">Glossary</h2><p class="more">Every word the dashboard uses, in one line. <a href={DOCS} target="_blank" rel="noopener">The full glossary in the docs</a></p>
  <label class="visually-hidden" for="gloss-q">Find a word</label><input id="gloss-q" type="search" placeholder="Find a word, such as ladder" autocomplete="off" bind:value={q}>
  <dl class="gloss">{#each shown as e (e.k)}<div id="g-{e.k}" class:on={e.k === on}><dt>{e.t}</dt><dd>{e.d}</dd></div>{:else}<NoMatch {q} where="word" />{/each}</dl>
  <div class="actions"><button type="button" class="btn" onclick={() => openDialog({ kind: 'help' })}>Keyboard shortcuts</button><button type="button" class="btn" data-dclose="1">Close</button></div></Dialog>
