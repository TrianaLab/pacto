<script lang="ts">
  // The one not-found page (#600 M16 phase 4; flow audit M3): for every kind, and for an address no page answers
  // (NotYet). The trail starts at the section the kind lives in, the title is '<Kind> not found', one sentence says why
  // it may be missing, Search for it and a back link to the section: the same two ways out for a named object and for an
  // address (W30). It shows no as-of time: nothing was read.
  import Crumb from './Crumb.svelte';
  import Empty from './Empty.svelte';
  import PageHeader from '../PageHeader.svelte';
  import { searchFor } from '../ui.svelte.ts';
  // R9-20 (RC15): Search for it carries what the address names (its last part, in words), never an empty palette
  const addressWords = (h: string) => decodeURIComponent(h.split('?')[0].replace(/^#\/?/, '').split('/').filter(Boolean).at(-1) ?? '');
  // kind: the noun as a sentence starts it ('Golden path'); name: what the address named (none: no page lives at the
  // address); back: [section, its address]
  let { kind, name = '', back: given = ['Home', '#/'], add }: { kind: string; name?: string; back?: [string, string]; add?: [string, string] } = $props();
  // R14-27 (RC52): the way back is the section the trail starts at (a cluster under Data sources goes back to Data sources),
  // never Home under another section's crumb
  import { navKey, pathOf, SECTION_LABEL } from '../ui.svelte.ts';
  import { hrefFor } from '../router.ts';
  const sec = navKey(pathOf());
  const back = $derived<[string, string]>(given[0] === 'Home' && sec !== 'home' && SECTION_LABEL[sec] ? [SECTION_LABEL[sec], hrefFor(`/${sec}` as `/${string}`)] : given);
  const noun = $derived(kind[0].toLowerCase() + kind.slice(1));
  // R5-01 (RC03): an object that only exists as a change on its way (a publish that waits for a person, or not read back
  // yet) is never "not found": the page says it is pending and who accepts it, from the one write path's registry
  import { draftVsLive, draftsAsked } from '../data/facts.ts';
  const k = $derived(noun.replace(/\s+/g, '-'));
  let askedSaid = $state('');
  $effect(() => { const n = name, kk = k; let on = true; askedSaid = ''; if (n) void draftsAsked(kk, n).then((a) => { if (on) askedSaid = a?.[0]?.said ?? ''; }); return () => { on = false; }; });
  const dv = $derived(name ? { waits: draftVsLive(k, name).waits || askedSaid } : null);
</script>

{#if dv?.waits}<Crumb parts={back[0] === 'Home' ? [[name]] : [back, [name]]} /><PageHeader title={name} stamp={false} ask={null} /><Empty title="{name} is not live yet" why="{dv.waits}." act={{ label: `Back to ${back[0]}`, href: back[1] }} data-pending-object={noun}><span class="tag">pending</span></Empty>
{:else}
{#if name}<Crumb parts={back[0] === 'Home' ? [[name]] : [back, [name]]} /><PageHeader title="{kind} not found" stamp={false} ask={null} /><Empty title="No {noun} named" {name} why="It may have been removed, or your permissions hide it." act={{ label: 'Search for it', onclick: () => searchFor(name) }} data-notfound={noun}><a href={back[1]}>Back to {back[0]}</a></Empty>{#if add}<p class="more" data-notfound-add>Or create it: <a href={add[1]}>{add[0]}</a></p>{/if}
{:else}<PageHeader title="{kind} not found" stamp={false} ask={null} /><Empty title="Nothing in Pacto lives at this address" why="It may have moved or never existed." act={{ label: 'Search for it', onclick: () => searchFor(addressWords(location.hash)) }} data-notfound={noun}><a href={back[1]}>Back to {back[0]}</a></Empty>{/if}{/if}
