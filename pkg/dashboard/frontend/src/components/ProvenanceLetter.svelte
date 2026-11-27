<script>
  // The provenance letter (#600 P20, audit N3): D declared, A accepted, T attested, I
  // inferred. The letter and its border read apart in greyscale; it is decoration and
  // never a tab stop, because the mark beside it carries the words.
  import { PROVENANCE_LETTER } from '../lib/contractFacts.ts';
  let { provenance = '' } = $props();
  const letter = $derived(PROVENANCE_LETTER[provenance] ?? '');
</script>

{#if letter}<span class="pl" data-letter={letter} aria-hidden="true">{letter}</span>{/if}

<style>
  .pl { flex: none; display: inline-grid; place-items: center; inline-size: 1.4em; block-size: 1.4em; font-size: var(--text-sm); font-weight: 600; border: 1px solid currentColor; border-radius: var(--radius-xs); color: var(--c-text-2); }
  .pl[data-letter="A"] { border-style: double; border-width: 3px; }
  .pl[data-letter="T"] { border-radius: 50%; }
  .pl[data-letter="I"] { border-style: dashed; color: var(--c-text-3); }
</style>
