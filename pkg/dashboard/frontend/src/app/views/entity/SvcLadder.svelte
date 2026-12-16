<script lang="ts">
  // A service's delivery ladder near the top of its page (#600 M15h): each environment rung in promotion order, the gate on
  // the step into it, the version and compliance of what runs there and its clusters. Each rung opens its Stage; when Pacto
  // reads no Stage of the service, the rungs are where its targets run, each opens its target and the line above says why.
  // The same delivery read the isometric neighbourhood and the Stage page draw (scenes.ts ladderRows).
  import { G, complianceTone, complianceWord, plural } from '../../kit/kit.ts';
  import { ladderRows, type DlvSvc } from '../../iso/scenes.ts';
  import EnvPanel from '../delivery/EnvPanel.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  // here: the environment the page is about (the Stage page), drawn current
  // title: the section's name; a service page calls it Where it runs (#600 M16 phase 7), each box opening its Stage
  // note: a line under the title, such as a published version no environment runs yet (the service page)
  let { m, here = '', title = 'Ladder', note = '' }: { m: DlvSvc; here?: string; title?: string; note?: string } = $props();
  const L = $derived(ladderRows(m));
  // the checks on the step into an environment, in words beside their mark (cold test minor 6): how many pass, with the
  // platform's and the services' split and each gate's result in its title (cold test 2, M14; cold test 4 C3: the gates
  // the decision page and the Stage list, changeGates); the ladder's name stays off the heading
  const GATE_WORD: Record<string, string> = { ok: ' pass', warn: ' hold the change', wait: ', one waits for a person', unknown: ' not read yet' };
  const GL: Record<string, string> = { ...G, wait: '⧗' };
  // a rung's environment opens the one environment panel, its live state first (#600 M15i)
  let env = $state('');
  const onenv = (e: string) => { env = e; openDialog({ kind: 'custom', label: `Environment ${e}`, body: panel }); };
</script>

{#snippet panel()}{#if env}<EnvPanel id={env} ro />{/if}{/snippet}

{#if L}<section class="sec svc-lad" aria-labelledby="s-lad"><h2 id="s-lad" class="h4">{title} <span class="more">{plural(L.rows.length, 'environment')}{L.ladder ? ', in the order a new version moves through them' : '; Pacto reads no order for them'}</span></h2>{#if note}<p class="callout info" data-svc-undelivered>{note}</p>{/if}{#if L.from === 'targets'}<p class="more">{L.why}</p>{/if}
  <div class="flow" class:svc-lad-flat={!L.ladder} role="list" aria-label="Environments of {m.name}{L.ladder ? ' in promotion order' : ''}">{#each L.rows as r, i (r.env)}{#if i && L.ladder}<span class="arrow" aria-hidden="true"></span>{#if r.gate}<span class="chipl lad-gate" data-checks={r.gate.count.text} data-gates={r.gate.checks.map((c) => c.gate).join(' ')} title="Checks before {r.env}: {r.gate.count.said}. {r.gate.checks.map((c) => c.text).join('; ')}"><span class="g g-{r.gate.tone}" aria-hidden="true">{GL[r.gate.tone]}</span> {plural(r.gate.checks.length, 'check')}{GATE_WORD[r.gate.tone] ?? ''}</span><span class="arrow" aria-hidden="true"></span>{/if}{/if}<span class="stn st-{complianceTone(r.comp)}" class:stn-here={r.env === here} role="listitem" data-rung={r.env} aria-current={r.env === here ? 'location' : undefined}><span class="g g-{complianceTone(r.comp)}" aria-hidden="true">{G[complianceTone(r.comp)]}</span><b>{#if r.href}<a href={r.href} title={r.stage ? `Open the Stage ${m.name} → ${r.env}` : `Open the target of ${m.name} in ${r.env}`}>{r.env}</a>{:else}{r.env}{/if}</b><span class="sub">{r.vers.length ? r.vers.map((v) => 'v' + v).join(', ') : 'version unknown'} · {complianceWord(r.comp)}{r.held ? ' · a change waits' : r.unknown ? ' · whether a change waits is unknown' : ''}</span><button type="button" class="linkb sub" data-rung-env={r.env} aria-haspopup="dialog" onclick={() => onenv(r.env)}>Environment {r.env}</button><span class="sub">on {#each r.clusters as c, k (c.name)}{k ? ', ' : ''}{#if c.href}<a href={c.href}>{c.name}</a>{:else}{c.name}{/if}{/each}</span></span>{/each}</div>
</section>{:else if note}<section class="sec svc-lad" aria-labelledby="s-lad"><h2 id="s-lad" class="h4">{title}</h2><p class="callout info" data-svc-undelivered>{note}</p></section>{/if}
