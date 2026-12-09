<script lang="ts">
  // A service's delivery ladder near the top of its page (#600 M15h): each environment rung in promotion order, the gate on
  // the step into it, the version and compliance of what runs there and its clusters. Each rung opens its Stage; when Pacto
  // reads no Stage of the service, the rungs are where its targets run, each opens its target and the line above says why.
  // The same delivery read the isometric neighbourhood and the Stage page draw (scenes.ts ladderRows).
  import { G, complianceTone, complianceWord, plural } from '../../kit/kit.ts';
  import { ladderRows, type DlvSvc } from '../../iso/scenes.ts';
  import EnvPanel from '../delivery/EnvPanel.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  let { m }: { m: DlvSvc } = $props();
  const L = $derived(ladderRows(m));
  // a rung's environment opens the one environment panel, its live state first (#600 M15i)
  let env = $state('');
  const onenv = (e: string) => { env = e; openDialog({ kind: 'custom', label: `Environment ${e}`, body: panel }); };
</script>

{#snippet panel()}{#if env}<EnvPanel id={env} />{/if}{/snippet}

{#if L}<section class="sec svc-lad" aria-labelledby="s-lad"><h2 id="s-lad" class="h4">Ladder <span class="more">{L.ladder || 'no ladder read, so their order is unknown'} · {plural(L.rows.length, 'environment')}</span></h2>{#if L.from === 'targets'}<p class="more">{L.why}</p>{/if}
  <div class="flow" class:svc-lad-flat={!L.ladder} role="list" aria-label="Environments of {m.name}{L.ladder ? ' in promotion order' : ''}">{#each L.rows as r, i (r.env)}{#if i && L.ladder}<span class="arrow" aria-hidden="true"></span>{#if r.gate}<span class="chipl lad-gate" title="Gate before {r.env}: {r.gate.label}"><span class="g g-{r.gate.tone}" aria-hidden="true">{G[r.gate.tone]}</span>{r.gate.label}</span><span class="arrow" aria-hidden="true"></span>{/if}{/if}<span class="stn st-{complianceTone(r.comp)}" role="listitem" data-rung={r.env}><span class="g g-{complianceTone(r.comp)}" aria-hidden="true">{G[complianceTone(r.comp)]}</span><b>{#if r.href}<a href={r.href} title={r.stage ? `Open the Stage ${m.name} → ${r.env}` : `Open the target of ${m.name} in ${r.env}`}>{r.env}</a>{:else}{r.env}{/if}</b><span class="sub">{r.vers.length ? r.vers.map((v) => 'v' + v).join(', ') : 'version unknown'} · {complianceWord(r.comp)}{r.held ? ' · holds a change' : r.unknown ? ' · hold unknown' : ''}</span><button type="button" class="linkb sub" data-rung-env={r.env} aria-haspopup="dialog" onclick={() => onenv(r.env)}>Environment {r.env}</button><span class="sub">on {#each r.clusters as c, k (c.name)}{k ? ', ' : ''}{#if c.href}<a href={c.href}>{c.name}</a>{:else}{c.name}{/if}{/each}</span></span>{/each}</div>
</section>{/if}
