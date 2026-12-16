<script lang="ts">
  // The public address of a block that produces one (r5 B4): one editable line for each environment the service runs in,
  // built from the gateway's base domain there; a gateway with no base domain in an environment says so and whom to ask.
  import { teamWords } from '../../data/changeFlow.ts';
  import type { GwFacts } from './canvas.ts';

  let { lines, gw, facts, disabled = false, onset }: { lines: { env: string; host: string }[]; gw: string; facts?: GwFacts; disabled?: boolean; onset: (env: string, host: string) => void } = $props();
  const ask = $derived(facts?.owner ? teamWords(facts.owner) : 'the team that runs it');
</script>

<section class="pa" data-cb-pubaddr>
  <h4 class="h4">Public address</h4>
  {#if !lines.length}<p class="more">Pacto reads where the service runs first: each environment gets its own address.</p>{/if}
  {#each lines as l (l.env)}
    {#if facts?.domains && !facts.domains[l.env] && !l.host}<p class="callout warn" data-cb-nodomain={l.env}>{gw} has no base domain in {l.env}: ask {ask} to set one.</p>
    {:else}<label class="cb-f" data-cb-addr={l.env}>In {l.env} <input value={l.host} placeholder={facts?.domains?.[l.env] ? `name.${facts.domains[l.env]}` : 'reading the base domain'} {disabled} onchange={(e) => onset(l.env, e.currentTarget.value.trim())} /></label>
      {#if l.host}<p class="more pa-url">People open <a href="https://{l.host}/" rel="noreferrer" target="_blank">https://{l.host}/</a>{facts?.domains?.[l.env] ? `, under ${gw}'s base domain ${facts.domains[l.env]}` : ''}.</p>{/if}{/if}
  {/each}
</section>

<style>
  .pa { margin: var(--sp-2) 0; }
  .pa-url { overflow-wrap: anywhere; }
</style>
