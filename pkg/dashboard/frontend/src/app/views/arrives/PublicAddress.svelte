<script lang="ts">
  import { possessive } from '../../kit/words.ts';
  // The public address of a block that produces one (r5 B4): one editable line for each environment the service runs in,
  // built from the gateway's base domain there; a gateway with no base domain in an environment says so and whom to ask.
  // one: the offering sets the host once in the contract (canvas.ts tunable), so one line serves every environment.
  // The builder shows it for a draft only, so the address is no link yet (cold test 12 m6: nothing answers there before delivery).
  import { teamWords } from '../../data/changeFlow.ts';
  import type { GwFacts } from './canvas.ts';
  import { andList } from '../../kit/kit.ts';
  import { FieldCheck, type PlanCheck } from '../../kit/fieldCheck.svelte.ts';

  // check: the server's plan of the change these addresses are part of (R15-hosts), run as they are typed; the address is
  // judged there (a host another service or environment holds on the cluster, one outside the allowed domains), never here
  let { lines: all, gw, facts, disabled = false, one = false, onset, check }: { lines: { env: string; host: string }[]; gw: string; facts?: GwFacts; disabled?: boolean; one?: boolean; onset: (env: string, host: string) => void; check?: () => PlanCheck | null } = $props();
  const fc = new FieldCheck(() => check?.() ?? null, (p) => (/(^|\.)values\.host$/.test(p) ? 'host' : ''));
  const lines = $derived(one && all.length > 1 ? [{ env: andList(all.map((l) => l.env)), host: all[0].host, base: all[0].env }] : all.map((l) => ({ ...l, base: l.env })));
  const ask = $derived(facts?.owner ? teamWords(facts.owner) : 'the team that runs it');
</script>

<section class="pa" data-cb-pubaddr>
  <h4 class="h4">Public address</h4>
  {#if !lines.length}<p class="more">Pacto reads where the service runs first: each environment gets its own address.</p>{/if}
  {#each lines as l (l.env)}
    {#if facts?.domains && !facts.domains[l.base] && !l.host}<p class="callout warn" data-cb-nodomain={l.env}>{gw} has no base domain in {l.env}: ask {ask} to set one.</p>
    {:else}<label class="cb-f" data-cb-addr={l.base}>In {l.env} <input value={l.host} placeholder={facts?.domains?.[l.base] ? `name.${facts.domains[l.base]}` : 'reading the base domain'} {disabled} aria-invalid={fc.invalid('host')} onchange={(e) => onset(l.base, e.currentTarget.value.trim())} /></label>
      {#if l.host}<p class="more pa-url">Once it is delivered, people open <code class="mono" data-cb-addr-url>https://{l.host}/</code>{facts?.domains?.[l.base] ? `, under ${possessive(gw)} base domain ${facts.domains[l.base]}` : ''}{one && all.length > 1 ? ': the contract sets one address for every environment' : ''}.</p>
        <!-- #706 W3: the address's gateway and the certificate it serves (a route through a shared gateway uses its certificate; the plan judges a missing one) -->
        <p class="more" data-cb-addr-gw={l.base}>Through {gw}{facts?.certs?.length ? `, which serves it with ${andList([...facts.certs])}` : ''}.</p>{/if}{/if}
  {/each}
  {#if fc.of('host')}<p class="ferr" role="alert" data-cb-addr-err>{fc.of('host')}</p>{/if}
</section>

<style>
  .pa { margin: var(--sp-2) 0; }
  .pa-url { overflow-wrap: anywhere; }
</style>
