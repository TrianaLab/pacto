<script lang="ts">
  // Ask for access, beside a use the named service does not admit yet (UseNotAllowed, #452 composable blocks): the host
  // draws the server's refusal at its field; this keeps a draft on that service with the edit the refusal's next step
  // serves (refusal.Call: the allow entry appended). Its owner reviews and publishes it; nothing is published here.
  import type { AccessNext } from '../data/flows/reads.ts';
  let { next }: { next: AccessNext } = $props();
  let phase = $state<'' | 'asking' | 'asked'>(''), failed = $state('');
  async function ask() {
    phase = 'asking'; failed = '';
    try { await (await import('../data/flows/reads.ts')).askForAccess(next); phase = 'asked'; } catch (e) { phase = ''; failed = e instanceof Error ? e.message : String(e); }
  }
</script>

<div class="ask-access" data-ask-access={next.service}>
  {#if phase === 'asked'}<p class="more" data-ask-sent>Asked: the owner of <bdi>{next.service}</bdi> reviews it.</p>
  {:else}<button type="button" class="btn sm" data-ask-btn disabled={phase === 'asking'} onclick={ask}>{phase === 'asking' ? 'Asking…' : 'Ask for access'}</button>{/if}
  {#if failed}<p class="more" data-ask-failed>Pacto could not ask for access: {failed}</p>{/if}
</div>
