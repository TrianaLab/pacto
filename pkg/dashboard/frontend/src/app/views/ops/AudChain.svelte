<script lang="ts">
  import { hrefFor } from '../../router.ts';
  import Empty from '../../kit/Empty.svelte';
  import { chainProblems, listSaid } from '../../data/facts.registry.ts';
import { chainProblem } from '../../data/facts.ts';
  import { AUD_KEYS } from '../../data/ax/reads.ts';
  // audChain(): one ChainOne per object, newest first, Only problems and j and k to jump between breaks.
  import PagedList from '../../kit/PagedList.svelte';
  import Term from '../../kit/Term.svelte';
  import { plural, withQ } from '../../kit/kit.ts';
  import { figAttrs } from '../../data/figures.ts';
  import { rowsFig } from '../../data/shell/facts.ts';
  import ChainOne from '../../kit/ChainOne.svelte';
  import { chainObjs, type AuditEvent, type ChainObj } from './ops.ts';
  import type { Route } from '../../router.ts';
  // chains: the server's count of the chains of every event the filter passes, not this window's (fact audit.chains)
  let { events, more, route, chains = null }: { events: AuditEvent[]; more: boolean; route: Route; chains?: number | null } = $props();
  const onlyP = $derived(route.query.get('problems') === '1');
  const isP = (e: AuditEvent) => chainProblem(e);
  const objs = $derived(chainObjs(events).filter((o) => !onlyP || [...o.subj, ...o.refs].some(isP)));
  const filtered = $derived(AUD_KEYS.some(([k]) => !!route.query.get(k)) || !!route.query.get('q'));
  const nP = $derived(chainProblems(events, isP));
  function jump(key: string) {
    const B = [...document.querySelectorAll<HTMLElement>('#app .ch-prob')];
    if (!B.length) return;
    const i = B.findIndex((x) => x === document.activeElement || x.contains(document.activeElement));
    const n = B[(i + (key === 'j' ? 1 : B.length - 1)) % B.length] || B[0];
    n.focus();
    n.scrollIntoView({ block: 'center' });
  }
  const onkey = (e: KeyboardEvent) => { if ((e.key === 'j' || e.key === 'k') && !(e.target as Element).closest?.('input, textarea, select')) { e.preventDefault(); jump(e.key); } };
</script>

<svelte:document onkeydown={onkey} />
{#snippet one(o: ChainObj)}<ChainOne {o} window={more} {filtered} />{/snippet}
<section class="sec ch" aria-labelledby="ch-h"><h2 class="h4" id="ch-h">{#if onlyP || chains == null}{listSaid(objs, 'chain')}{:else}<span {...figAttrs('audit.chains')} data-fig-value={chains}>{plural(chains, 'chain')}</span>{#if rowsFig(objs) < chains}<span class="more"> · the newest {rowsFig(objs)} drawn</span>{/if}{/if}</h2><p class="more">Each block is addressed by its <Term k="digest" text="digest" /> and points to the <Term k="digest" text="digest" /> it refers to; referrers hang below their subject, and a break says why.{#if more}{' '}The log holds more events than this view reads; the oldest are not drawn.{/if}</p><p class="more ch-keys"><a class="btn sm" role="button" aria-pressed={onlyP} href={withQ(hrefFor('/audit'), { problems: onlyP ? '' : '1', cp: '', focus: '' })}>Only problems</a> <button type="button" class="btn sm" data-chjump="j" disabled={!nP} aria-describedby="ch-np" onclick={() => jump('j')}>Next problem (j)</button> <button type="button" class="btn sm" data-chjump="k" disabled={!nP} aria-describedby="ch-np" onclick={() => jump('k')}>Previous (k)</button> <span id="ch-np">{nP ? `${plural(nP, 'problem')}: dangling referrers, invalid or untrusted signatures, unsigned artifacts` : `No problem: every ${events.length ? 'block in this view is verified' : 'chain is empty'}, with no dangling referrer, invalid or untrusted signature or unsigned artifact`}</span></p>{#if objs.length}<PagedList items={objs} row={one} key="cp" per={8} label="chains" tag="div" cls="ch-l" />{:else}<Empty title="No event matches these filters" why="The filters leave no signed record to draw a chain from." act={{ label: 'Clear filters', href: hrefFor('/audit', { view: 'chain' }) }} />{/if}</section>
