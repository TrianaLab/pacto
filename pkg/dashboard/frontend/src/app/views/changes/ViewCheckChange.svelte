<script lang="ts">
  // The mockup's viewCheckChange() with chgItem(), chgGo() and its combobox handlers: one global entry to check a change.
  // Autocomplete over services and their revisions, keyboard first, recent services first, an empty state that says what
  // to type, no preselection. A name that resolved to no service (or to several) opens here with that name typed.
  import Crumb from '../../kit/Crumb.svelte';
  import Cli from '../../kit/Cli.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import { withQ, plural } from '../../kit/kit.ts';
  import { suggest, suggestNow, remember, type Suggestion, type Svc } from '../../data/api/changes.ts';
  import { chgHref } from './changes.ts';

  let { miss = '', several = false, list = [], pool = [] }: { miss?: string; several?: boolean; list?: Suggestion[]; pool?: Svc[] & { total?: number } } = $props();
  // svelte-ignore state_referenced_locally
  let L = $state(list);
  let sel = $state(0);
  let input: HTMLInputElement;
  let seq = 0;

  async function onInput() {
    const my = ++seq;
    const now = suggestNow(pool, input.value);
    if (now) { L = now; sel = 0; }
    const next = await suggest(input.value).catch(() => now ?? []);
    if (my !== seq) return;
    L = next;
    sel = 0;
  }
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

<Crumb parts={[['Check a change']]} /><PageHeader title="Check a change" purpose="Pick a service and revision; see who it would break." />
<div class="card chg-pick"><label for="chg-q" class="h4">Service or service@version</label><div class="chg-cb"><!-- svelte-ignore a11y_autofocus --><input bind:this={input} id="chg-q" type="search" role="combobox" aria-expanded="true" aria-controls="chg-l" aria-autocomplete="list" aria-activedescendant={L.length ? 'chg-o' + sel : ''} autocomplete="off" spellcheck="false" placeholder="e.g. billing or billing@1.5" value={miss} autofocus oninput={onInput} onkeydown={onKey}>
  <ul id="chg-l" role="listbox" aria-label="Suggestions">{#each L as x, i (x.key + (x.ver || ''))}<!-- svelte-ignore a11y_click_events_have_key_events --><li role="option" id="chg-o{i}" class="chg-o" data-chgv={x.name} data-chgver={x.ver || ''} aria-selected={i === sel} onclick={() => go(x)}><b>{x.name}</b>{#if x.ver}{' '}<span class="mono">{x.ver}</span>{/if}{' '}<span class="more">{x.why}</span></li>{/each}</ul><p class="more chg-empty" hidden={!!L.length}>Type a service name, or name@version for one revision.</p></div>
  <p class="more">{miss ? (several ? `Several services are named ${miss}; pick one. ` : `No service named ${miss}. `) : ''}↑ ↓ to move · Enter to open · recent first{#if pool.total} · {plural(pool.total, 'declared service')}{/if}</p></div>
<Cli s="pacto impact <old> <new>" mcp="pacto_impact" />
