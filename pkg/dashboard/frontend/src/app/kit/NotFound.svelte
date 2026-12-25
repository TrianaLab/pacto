<script lang="ts">
  // The EntityPage shell's not-found branch (#600 M16 phase 4): one for every kind. The trail starts at the section the
  // kind lives in, the title is '<Kind> not found', one sentence says why it may be missing and a back link returns to
  // the section. It offers no button: there is nothing here to act on.
  import Crumb from './Crumb.svelte';
  import Empty from './Empty.svelte';
  import PageHeader from '../PageHeader.svelte';
  // kind: the noun as a sentence starts it ('Golden path'); name: what the address named; back: [section, its address]
  let { kind, name, back = ['Home', '#/'] }: { kind: string; name: string; back?: [string, string] } = $props();
  const noun = $derived(kind[0].toLowerCase() + kind.slice(1));
</script>

<Crumb parts={back[0] === 'Home' ? [[name]] : [back, [name]]} /><PageHeader title="{kind} not found" /><Empty title="No {noun} named" {name} why="It may have been removed, or your permissions hide it. " data-notfound={noun}><a href={back[1]}>Back to {back[0]}</a></Empty>
