<script lang="ts">
  // The mockup's offPicker(): every offering a service could use, the ones it may use first, each other one with why
  // not. Search narrows the list in place. The groups are what the catalog read knows: declared offerings the viewer may
  // consume, declared ones they may not and inferred ones that wait for review.
  // A catalog of more declared offerings than one page holds states its total and pages (?pk=); search narrows the page.
  import { plural, fmt } from '../../kit/kit.ts';
  import Pager from '../delivery/Pager.svelte';
  import { LIMIT, type Off } from '../../data/api/offerings.ts';
  let { offerings, svc, total = 0, page = 1 }: { offerings: Off[]; svc: string; total?: number; page?: number } = $props();
  const paged = $derived(total > LIMIT);
  type Choice = { o: Off; st: 'accepted' | 'declared' | 'deprecated' | 'found'; why: string; grp: string };
  const L = $derived(offerings.map((o): Choice => ({
    o, st: o.prov === 'inferred' ? 'found' : o.life === 'deprecated' ? 'deprecated' : o.requestable ? 'accepted' : 'declared',
    why: o.prov === 'inferred' ? 'found running, not accepted yet: the platform team reviews it first' : o.requestable ? '' : 'you cannot consume it: it is not accepted for you or has no closed parameters',
    grp: o.prov === 'inferred' ? 'Found, not accepted' : o.requestable ? 'Offerings you may use' : 'Declared, not available to you',
  })));
  const ok = $derived(L.filter((x) => !x.why).length);
  const G = $derived(['Offerings you may use', 'Declared, not available to you', 'Found, not accepted'].map((g) => [g, L.filter((x) => x.grp === g)] as const).filter(([, l]) => l.length));
  let v = $state('');
  const key = (x: Choice, g: string) => `${x.o.n} ${x.o.src} ${g} ${x.st}`.toLowerCase();
  const on = (x: Choice, g: string) => !v.trim() || key(x, g).includes(v.trim().toLowerCase());
  const n = $derived(G.reduce((a, [g, l]) => a + l.filter((x) => on(x, g)).length, 0));
  const id = (g: string) => 'pkg-' + g.replace(/\W+/g, '-');
</script>

{#snippet tag(st: Choice['st'])}{#if st === 'accepted'}<span class="tag">accepted</span>{:else if st === 'declared'}<span class="tag">declared</span>{:else if st === 'deprecated'}<span class="tag warn">deprecated</span>{:else}<span class="tag dash">found</span>{/if}{/snippet}
<div class="pk"><label class="fld pk-q"><span>Search offerings</span><input type="search" data-pkq="1" autocomplete="off" spellcheck="false" placeholder="A name or what it gives, for example TLS" aria-describedby="pk-n" bind:value={v}></label><p class="more" id="pk-n" role="status">{#if v.trim()}{plural(n, 'offering')} match "{v.trim()}"{:else}{plural(L.length, 'offering')}{#if paged} on this page of {fmt(total)} declared in the catalog{/if}; {svc || 'a service'} may use {ok}{/if}</p>
  {#each G as [g, l] (g)}<section class="pk-g" aria-labelledby={id(g)} hidden={!l.some((x) => on(x, g))}><h3 class="h4" id={id(g)}>{g} <span class="more">{l.length}</span></h3><ul class="pk-l">{#each l as x (x.o.prov + x.o.key)}<li data-pkk={key(x, g)} hidden={!on(x, g)}>{#snippet inner()}<span class="pk-t"><b>{x.o.n}</b>{#if x.o.v}{' '}<span class="more">{x.o.v}</span>{/if} {@render tag(x.st)}</span>{#if x.o.src}<span class="pk-s">gives {x.o.src}</span>{/if}{#if x.why}<span class="pk-why">Not available: {x.why}</span>{/if}{/snippet}{#if x.why}<div class="pk-i no" aria-disabled="true">{@render inner()}</div>{:else}<a class="pk-i" href="#/offerings/{encodeURIComponent(x.o.n)}/create?step=1&svc={encodeURIComponent(svc)}">{@render inner()}</a>{/if}</li>{/each}</ul></section>{/each}<p class="more pk-none" hidden={!!n}>{#if paged}No offering matches on this page. Clear the search or open another page to see the rest.{:else}No offering matches. Clear the search to see all of them.{/if}</p>{#if paged}<Pager k="pk" n={total} per={LIMIT} p={page} label="Offerings" unit="declared offerings" />{/if}</div>
