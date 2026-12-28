<script lang="ts">
  import { glyphOf } from '../data/states.ts';
  import { objRef } from './acting.ts';
  import Act from './Act.svelte';
  // probRows: problems with their reason in words, the biggest payoff first, each with its drill, its
  // action and its Agent prompt. An unknown problem says which source is not answering; it never reads as fine.
  import Calm from './Calm.svelte';
  import WhyLink from './WhyLink.svelte';
  import { detailHref, isTeamLabel } from './kit.ts';
  import { byPayoff, type Problem } from './prompts.ts';
  type Opts = { label?: string; max?: number; link?: boolean; moreHref?: string; empty?: string };
  let { list, opts = {} }: { list: Problem[]; opts?: Opts } = $props();
  const max = $derived(opts.max || 7);
  const rows = $derived(list.slice().sort(byPayoff).slice(0, max));
</script>

{#if list.length}<ul class="probs" aria-label={opts.label || 'Problems'}>{#each rows as p, i (p.pk + p.text + i)}{@const po = p.payoff}{@const origin = p.sev === 'unknown' ? '' : po?.origin}<li class="prob-row p-{p.sev}{p.sev === 'unknown' ? ' muted' : ''}" tabindex="-1"><span class="g g-{p.sev}" data-drill={p.pk} data-reason={p.text}>{glyphOf(p.sev)}</span><span class="pt">{#if p.sev === 'unknown'}Pacto doesn't know yet: {p.src || 'a source'} is not answering for {#if opts.link !== false}<a href={p.href ?? detailHref('svc', p.v.name)}>{p.v.name}</a>{:else}{p.v.name}{/if}. Connect its live channel to see it.{:else if opts.link !== false}<a href={p.href ?? detailHref('svc', p.v.name)}>{p.v.name}</a> {p.text.slice(p.v.name.length + 1)}{:else}{p.text}{/if}{#if po?.text}<span class="payoff pay-i" title="{po.text}{origin ? ' · ' + origin : ''}"><span aria-hidden="true">ⓘ why</span><span class="visually-hidden">{po.text}{origin ? ' · ' + origin : ''}</span></span>{/if}</span><span class="pa"><WhyLink pk={p.pk} />{#if p.dim === 'deps' && p.pk.startsWith('range') && p.accept !== false}<Act action={{ act: `accept:${p.pk}`, ref: objRef('service', p.v.name) }} class="btn sm">Accept range</Act>{/if}{#if p.dim === 'runtime'}<a class="btn sm" href={p.v.team && !isTeamLabel(p.v.team) ? detailHref('svc', p.v.name) : detailHref('team', p.v.team || '')}>Message owner</a>{/if}</span></li>{/each}</ul>{#if list.length > max}<p class="more">{#if opts.moreHref}<a href={opts.moreHref}>More in the full list</a>{:else}More than these, by payoff{/if}</p>{/if}{:else}<Calm>{opts.empty || 'Nothing needs attention.'}</Calm>{/if}
