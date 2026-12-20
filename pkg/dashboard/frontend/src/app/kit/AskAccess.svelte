<script lang="ts">
  // A use the named service does not admit yet (UseNotAllowed, #452 composable blocks): "<named> has not allowed <this
  // service> yet" with Ask for access, which keeps a draft on <named> adding the allow entry the refusal's next step names
  // (data/api/access.ts). Its owner reviews and publishes it; nothing is published here.
  import type { AccessNext } from '../data/api/access.ts';
  let { next, code = 'UseNotAllowed' }: { next: AccessNext; code?: string } = $props();
  const named = $derived((next.draft ?? '').replace(/^service\//, ''));
  const who = $derived((/\+=(.+)$/.exec(next.set ?? '')?.[1] ?? '').split('@')[0].split('/').pop() ?? '');
  let phase = $state<'' | 'asking' | 'asked'>(''), failed = $state('');
  async function ask() {
    phase = 'asking'; failed = '';
    try { await (await import('../data/api/access.ts')).askForAccess(next); phase = 'asked'; } catch (e) { phase = ''; failed = e instanceof Error ? e.message : String(e); }
  }
</script>

<div class="ferr ask-access" role="alert" data-err="" data-code={code} data-ask-access={named}>
  {#if phase === 'asked'}<p data-ask-sent>Asked: the owner of <bdi>{named}</bdi> reviews it, and {who} sends there once they publish it.</p>
  {:else}<p><bdi>{named}</bdi> has not allowed {who} yet.</p><button type="button" class="btn sm" data-ask-btn disabled={phase === 'asking'} onclick={ask}>{phase === 'asking' ? 'Asking…' : 'Ask for access'}</button>{/if}
  {#if failed}<p data-ask-failed>Pacto could not ask for access: {failed}</p>{/if}
</div>
