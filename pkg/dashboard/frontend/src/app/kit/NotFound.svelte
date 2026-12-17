<script lang="ts">
  // The one not-found page (#600 M16 phase 4; flow audit M3): for every kind, and for an address no page answers
  // (NotYet). The trail starts at the section the kind lives in, the title is '<Kind> not found', one sentence says why
  // it may be missing and a back link returns to the section. It shows no as-of time: nothing was read. It offers no
  // button but search: there is nothing here to act on.
  import Crumb from './Crumb.svelte';
  import Empty from './Empty.svelte';
  import PageHeader from '../PageHeader.svelte';
  import { openSearch } from '../ui.svelte.ts';
  // kind: the noun as a sentence starts it ('Golden path'); name: what the address named (none: no page lives at the
  // address); back: [section, its address]
  let { kind, name = '', back = ['Home', '#/'] }: { kind: string; name?: string; back?: [string, string] } = $props();
  const noun = $derived(kind[0].toLowerCase() + kind.slice(1));
</script>

{#if name}<Crumb parts={back[0] === 'Home' ? [[name]] : [back, [name]]} /><PageHeader title="{kind} not found" stamp={false} ask={null} /><Empty title="No {noun} named" {name} why="It may have been removed, or your permissions hide it. " data-notfound={noun}><a href={back[1]}>Back to {back[0]}</a></Empty>
{:else}<PageHeader title="{kind} not found" stamp={false} ask={null} /><Empty title="Nothing in Pacto lives at this address" why="It may have moved or never existed." act={{ label: 'Search for it', onclick: openSearch }} data-notfound={noun}><a href={back[1]}>Go to {back[0]}</a></Empty>{/if}
