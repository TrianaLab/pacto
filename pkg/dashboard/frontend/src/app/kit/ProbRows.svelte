<script lang="ts">
  // The mockup's probRows: problems with their reason in words, the biggest payoff first, each with its drill, its
  // action and its Agent prompt. An unknown problem says which source is not answering; it never reads as fine.
  import AgentPrompt from '../AgentPrompt.svelte';
  import { G, detailHref, withQ, pathOf } from './kit.ts';
  import { probSpec, promptOf, byPayoff, type Problem } from './prompts.ts';
  type Opts = { label?: string; max?: number; link?: boolean; moreHref?: string; empty?: string };
  let { list, opts = {} }: { list: Problem[]; opts?: Opts } = $props();
  const max = $derived(opts.max || 7);
  const rows = $derived(list.slice().sort(byPayoff).slice(0, max));
</script>

{#if list.length}<ul class="probs" aria-label={opts.label || 'Problems'}>{#each rows as p, i (p.pk + p.text + i)}{@const po = p.payoff}{@const origin = p.sev === 'unknown' ? '' : po?.origin}<li class="prob-row p-{p.sev}{p.sev === 'unknown' ? ' muted' : ''}" tabindex="-1"><span class="g g-{p.sev}" data-drill={p.pk} data-reason={p.text}>{G[p.sev]}</span><span class="pt">{#if p.sev === 'unknown'}Pacto doesn't know yet: {p.src || 'a source'} is not answering for {#if opts.link !== false}<a href={detailHref('svc', p.v.name)}>{p.v.name}</a>{:else}{p.v.name}{/if}. Connect its live channel to see it.{:else if opts.link !== false}<a href={detailHref('svc', p.v.name)}>{p.v.name}</a> {p.text.slice(p.v.name.length + 1)}{:else}{p.text}{/if}{#if po?.text}<span class="payoff pay-i" title="{po.text}{origin ? ' · ' + origin : ''}"><span aria-hidden="true">ⓘ why</span><span class="visually-hidden">{po.text}{origin ? ', ' + origin : ''}</span></span>{/if}</span><span class="pa"><a class="btn sm" href={withQ(pathOf(), { drill: p.pk, dp: '' })}>Explain cause</a>{#if p.dim === 'deps' && p.pk.startsWith('range')}<button type="button" class="btn sm" data-act="accept:{p.pk}">Accept range</button>{/if}{#if p.dim === 'runtime'}<a class="btn sm" href={p.contact || detailHref('team', p.v.team || '')} rel={p.contact && !p.contact.startsWith('mailto:') ? 'noopener' : undefined}>Message owner</a>{/if}<AgentPrompt spec={promptOf(probSpec(p))} /></span></li>{/each}</ul>{#if list.length > max}<p class="more">{list.length - max} more {#if opts.moreHref}<a href={opts.moreHref}>in the full list</a>{/if}</p>{/if}{:else}<p class="calm"><span class="g g-ok" aria-hidden="true">✓</span> {opts.empty || 'Nothing needs attention.'}</p>{/if}
