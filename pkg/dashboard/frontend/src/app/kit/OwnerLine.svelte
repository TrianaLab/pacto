<script lang="ts">
  // The owner line (#600 M16 phase 4): who owns what the page shows and whether who acts may change it, read from the
  // session once (lib/session.svelte.ts canChange). An agent reads that agents propose and a person publishes. A person
  // without the right reads 'view only' and asks for the change: each ask is planned and kept as a pending draft
  // (POST /api/block/drafts/ask), which waits in the Review group of a person who may publish it.
  import { api, type BlockChangeBody } from '../../lib/api.ts';
  import { actor, canChange } from '../../lib/session.svelte.ts';
  import { refusalOf } from '../data/errors.ts';
  import { AGENTS_PROPOSE } from './agentGuard.ts';

  export type Ask = { label: string; change: BlockChangeBody };
  // line: false draws only the ask, for a page whose header already shows the owner line (PageHeader owner)
  let { owner, asks = [], line = true }: { owner: string; asks?: Ask[]; line?: boolean } = $props();
  const team = $derived(owner.replace(/^team-/, ''));
  let said = $state('');
  let busy = $state(false);
  async function ask(a: Ask, e?: Event) {
    (e?.currentTarget as Element | undefined)?.closest('details')?.removeAttribute('open');
    busy = true;
    try {
      await api.blockDraftAsk(a.change);
      said = `Asked. It waits in the ${team} team's Review.`;
      window.dispatchEvent(new Event('pacto:refresh'));
    } catch (err) {
      const r = refusalOf(err);
      said = `Not asked: ${r.message}`;
    } finally { busy = false; }
  }
</script>

{#if actor().agent}{#if line}<span class="owner-line more" data-owner={team}>{AGENTS_PROPOSE}</span>{/if}
{:else if canChange(owner)}{#if line}<span class="owner-line more" data-owner={team}>Owned by team {team}. You can change it.</span>{/if}
{:else}{#if line}<span class="owner-line more" data-owner={team}>Owned by team {team}, view only.</span>{/if}{#if asks.length === 1}<button type="button" class="btn sm" data-ask="1" disabled={busy} title="{asks[0].label}: the {team} team reviews it" onclick={() => ask(asks[0])}>Ask for this change</button>{:else if asks.length}<details class="ovm"><summary class="btn sm" data-ask="1">Ask for this change</summary><div class="ovm-l">{#each asks as a (a.label)}<button type="button" class="ovm-i ovm-ask" disabled={busy} onclick={(e) => ask(a, e)}>Ask to {a.label[0].toLowerCase() + a.label.slice(1)}</button>{/each}</div></details>{/if}{#if said}<span class="more" role="status">{said}</span>{/if}{/if}
