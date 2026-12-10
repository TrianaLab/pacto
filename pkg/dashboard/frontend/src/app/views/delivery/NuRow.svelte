<script lang="ts">
  // The mockup's nuRow(): one Needs-you line, the item and its actions; only the first row's first action is filled. A held
  // line offers who breaks and the cause, never a decision.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { promptOf, decSpec } from '../../kit/prompts.ts';
  import type { NeedsYou } from '../../data/api/delivery.ts';
  let { n, top }: { n: NeedsYou; top: boolean } = $props();
  const spec = $derived(promptOf(decSpec({ title: n.title, ev: n.ev, why: 'You can decide this.', act: n.acts[0]?.[0], outcome: n.acts[0]?.[1], cmd: 'pacto delivery status', mcp: 'pacto_delivery_inbox' })));
</script>

<li class="nu-i{top ? ' nu-top' : ''}{n.held ? ' err' : ''}" data-card="approve:{n.key}"><span class="g g-{n.held ? 'err' : 'wait'}" aria-hidden="true">{n.held ? '✕' : '⧗'}</span><a class="nu-t" data-tour="decision-link" href={n.href} title={n.ev}>{n.title}</a><span class="nu-a">{#each n.acts as [a, l], k (a)}<button type="button" class="btn sm{top && k === 0 ? ' primary' : ''}" data-act={a}>{l}</button>{/each}{#if n.stage}<a class="btn sm" href={n.stage} title="Open the Stage this decision is about">Stage</a>{/if}{#if n.held}{#if n.svc}<a class="btn sm{top ? ' primary' : ''}" href="#/changes?svc={encodeURIComponent(n.svc)}">Who breaks</a>{/if}{/if}<AgentPrompt {spec} /></span></li>
