<script lang="ts">
  import { figAttrs } from '../../data/figures.ts';
  import { EVERY_TEAM } from '../../data/shell/home.ts';
  import { fact } from '../../data/fact.svelte.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { suggest, suggestNow, remember, type Suggestion, type Svc } from '../../data/ax/reads.ts';
  // viewCheckChange() with chgItem(), chgGo() and its combobox handlers: one global entry to check a change.
  // Autocomplete over services and their revisions, keyboard first, recent services first, an empty state that says what
  // to type, no preselection. A name that resolved to no service (or to several) opens here with that name typed.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import { withQ } from '../../kit/kit.ts';
  import { chgHref } from './changes.ts';
  import { latest } from '../../kit/resource.svelte.ts';

  let { miss = '', several = false, list = [], pool = [] }: { miss?: string; several?: boolean; list?: Suggestion[]; pool?: Svc[] & { total?: number } } = $props();
  let sel = $state(0);
  let input: HTMLInputElement;
  // what is typed (null before the first key): the pool answers at once, the server's answer replaces it when it lands
  // and an answer to older text is dropped
  let q = $state<string | null>(null);
  const sug = latest(() => (q === null ? null : suggest(q).catch(() => suggestNow(pool, q ?? '') ?? [])));
  // the fleet's declared services, as the server counts them (pkg/facts services.declared)
  const SD = $derived(fact('services.declared', EVERY_TEAM));
  const L = $derived(q === null ? list : (sug.loading && suggestNow(pool, q)) || sug.value || list);
  $effect(() => { void L; sel = 0; });
  const onInput = () => { q = input.value; };
  function go(x: Suggestion | undefined) {
    if (!x) return;
    remember(x);
    location.hash = withQ(chgHref(x.name), x.ver && x.from ? { compare: `${x.from}..${x.ver}` } : {});
  }
  function onKey(e: KeyboardEvent) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      if (!L.length) return;
      sel = (sel + (e.key === 'ArrowDown' ? 1 : -1) + L.length) % L.length;
      document.getElementById('chg-o' + sel)?.scrollIntoView({ block: 'nearest' });
    } else if (e.key === 'Enter') { e.preventDefault(); go(L[sel] ?? L[0]); } else if (e.key === 'Escape') { input.value = ''; void onInput(); }
  }
</script>

<Crumb parts={[['Check impact']]} /><PageHeader title="Check impact" purpose="Pick a service and revision; see who it would break." />
<div class="card chg-pick"><label for="chg-q" class="h4">Service or service@version</label><div class="chg-cb"><!-- svelte-ignore a11y_autofocus --><input bind:this={input} id="chg-q" type="search" role="combobox" aria-expanded="true" aria-controls="chg-l" aria-autocomplete="list" aria-activedescendant={L.length ? 'chg-o' + sel : ''} autocomplete="off" spellcheck="false" placeholder="e.g. billing or billing@1.5" value={miss} autofocus oninput={onInput} onkeydown={onKey}>
  <ul id="chg-l" role="listbox" aria-label="Suggestions">{#each L as x, i (x.key + (x.ver || ''))}<!-- svelte-ignore a11y_click_events_have_key_events --><li role="option" id="chg-o{i}" class="chg-o" data-chgv={x.name} data-chgver={x.ver || ''} aria-selected={i === sel} onclick={() => go(x)}><b>{x.name}</b>{#if x.ver}{' '}<span class="mono">{x.ver}</span>{/if}{' '}<span class="more">{x.why}</span></li>{/each}</ul><p class="more chg-empty" hidden={!!L.length}>Type a service name, or name@version for one revision.</p></div>
  <p {...figAttrs('services.declared')} class="more">{miss ? (several ? `Several services are named ${miss}; pick one. ` : `No service named ${miss}. `) : ''}↑ ↓ to move · Enter to open · recent first{#if SD?.state === 'known' && SD.total} · <FactFig f={SD} bare /> declared {SD.total === 1 ? 'service' : 'services'}{/if}</p></div>
