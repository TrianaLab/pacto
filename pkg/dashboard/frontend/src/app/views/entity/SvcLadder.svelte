<script lang="ts">
  import { rowText } from '../../data/factRows.ts';
  import { glyphOf } from '../../data/states.ts';
  import FactList from '../../kit/FactList.svelte';
  import FactFig from '../../kit/FactFig.svelte';
  import { fact, factSaid, atHomeOf } from '../../data/facts.registry.ts';
  import { nav } from '../../ui.svelte.ts';
  import { figAttrs } from '../../data/figures.ts';
  // A service's delivery ladder near the top of its page (#600 M15h): each environment rung in promotion order, the gate on
  // the step into it, the version and compliance of what runs there and its clusters. Each rung has one link, to its Stage (r5 M4); when Pacto
  // reads no Stage of the service, the rungs are where its targets run, each opens its target and the line above says why.
  // The same delivery read the isometric neighbourhood and the Stage page draw (scenes.ts ladderRows).
  import { complianceTone } from '../../kit/kit.ts';
  import { ladderRows, type DlvSvc } from '../../iso/scenes.ts';
  import { gatesWords, stepChecks } from '../../data/verdict.ts';
  import { runWord } from '../../data/shell/entity.ts';
  import MetroCore from '../delivery/MetroCore.svelte';
  // here: the environment the page is about (the Stage page), drawn current
  // title: the section's name; a service page calls it Where it runs (#600 M16 phase 7), each box opening its Stage
  // note: a line under the title, such as a published version no environment runs yet (the service page)
  let { m, here = '', title = 'Ladder', note = '' }: { m: DlvSvc; here?: string; title?: string; note?: string } = $props();
  const L = $derived(ladderRows(m));
  // how many environments: the served fact (pkg/facts service.environments: its Stages', else where its targets run)
  const EF = $derived(fact('service.environments', { object: m.name }));
  // one figure, one place: the count is the service page's (its home); a Stage's page names the section and draws the boxes
  const atHome = $derived((void nav.hash, atHomeOf('service.environments', location.hash || '#/')));
  // R17-03 (rule 7, ladders.service<ladders): the ladders this service follows, served (pkg/facts ladders over the service):
  // the one set its page, its Stage page and Delivery draw, never the one ladder the drawing below happens to lay out
  const LF = $derived(fact('ladders', { service: m.name }));
  // the checks on the step into an environment, in words beside their mark, named by the environment they guard (cold test
  // 12 C4: the 6 checks between test and prod are prod's, never read as test's) (cold test minor 6; cold test 9 B1: from each
  // gate's record, gatesSaid, so a failing or accepted gate is named and never counted as a pass): how many pass, with the
  // platform's and the services' split and each gate's result in its title (cold test 2, M14; cold test 4 C3: the gates
  // the decision page and the Stage list, changeGates); the ladder's name stays off the heading
</script>

<!-- a station: the service's Stage there, its version, state and clusters -->
{#snippet station(x: { id: string }, _ls: unknown)}{@const env = x.id}{@const r = L?.rows.find((x) => x.env === env)}{#if r}<span class="stn st-{complianceTone(r.comp)}" class:stn-here={r.env === here} data-rung={r.env} aria-current={r.env === here ? 'location' : undefined}><span class="g g-{complianceTone(r.comp)}" aria-hidden="true">{glyphOf(complianceTone(r.comp))}</span><b>{#if r.href}<a href={r.href} title={r.stage ? `Open the Stage ${m.name} → ${r.env}` : `Open the target of ${m.name} in ${r.env}`}>{r.env}</a>{:else}{r.env}{/if}</b><span class="sub">{r.vers.length ? r.vers.map((v) => 'v' + v).join(', ') : 'version unknown'} · {runWord(r)}{r.hold ? ` · ${r.hold}` : ''}</span><span class="sub">on {#each r.clusters as c, k (c.name)}{k ? ', ' : ''}{c.name}{/each}</span></span>{/if}{/snippet}
<!-- the gates on the step into an environment, on its lane -->
{#snippet marker(_l: unknown, _k: number, a: string, b: string, pos: string, _first: boolean, mseg: string)}{@const r = L?.rows.find((x) => x.env === b)}{#if r?.gate}<div class="lm-port mt-mk" data-mseg={mseg} data-edge="{a}>{b}" style={pos}><span class="more lad-into" data-gate-into={r.env}>before {r.env}</span><span class="chipl lad-gate" data-checks={r.gate.count.text} data-gates={r.gate.checks.map((c) => c.gate).join(' ')} title="Gates before {r.env}{r.wait ? ` for ${r.wait}` : ''}: {gatesWords(stepChecks(m.name, r.env), true)}; {r.gate.count.said}. {r.gate.checks.map((c) => c.text).join('; ')}"><span class="g g-{r.gate.tone}" aria-hidden="true">{glyphOf(r.gate.tone)}</span> gates{#if r.wait}<span class="more" data-gate-for={r.wait}> for {r.wait}</span>{/if}</span></div>{/if}{/snippet}
{#snippet nocard()}{/snippet}

{#if L}<section class="sec svc-lad" aria-labelledby="s-lad"><!-- text diet (2026-12-29): the heading names the section; its order is the boxes' own and said in its tooltip --><h2 id="s-lad" class="h4" title={L.ladder ? 'In the order a new version moves through them' : 'Pacto reads no order for them'}>{title}{#if atHome}{' '}<span class="more"><span {...figAttrs('service.environments', m.name)}><FactFig f={EF} /></span></span>{/if}</h2>{#if note}<p class="callout info" data-svc-undelivered>{note} <a href="#/build/path">See the path to production</a></p>{/if}{#if L.from === 'targets'}<p class="more">{L.why}</p>{/if}
  <section class="more svc-lads" aria-label="The ladders {m.name} follows">{#if LF.state === 'known' && !LF.total}Follows no ladder{:else}Follows <FactList k="ladders" at={{ service: m.name }} page="slp" label="the ladders {m.name} follows" tag="div">{#snippet list(rs)}<span data-state-of="ladders:{m.name}" data-state-word={rs.map(rowText).sort().join(', ')}>{rs.map(rowText).join(', ')}</span>{/snippet}</FactList>{/if}</section>
  <!-- RC12: the environments drawn are a page of the served service.environments rows (kit/FactList), in the ladder's order; one
       the ladder does not place is named after them -->
  <!-- RC12: the environments drawn are a page of the served service.environments rows (kit/FactList), in the ladder's order,
       on the shared path-to-production scene filtered to this service (#706 4.1, C2: one drawing, MetroCore): each station is
       its Stage, each lane the ladder it follows; one the ladder does not place is named after them -->
  <FactList k="service.environments" at={{ object: m.name }} page="sep" label="the environments of {m.name}" tag="div" cls="svc-lad-l">{#snippet list(rs)}{@const rows = rs.map(rowText)}{@const shown = L.rows.filter((x) => rows.includes(x.env))}<div class="svc-lad-scene" aria-label="Where {m.name} runs{L.ladder ? ', in promotion order' : ''}" role="group"><MetroCore G={{ rungs: shown.map((x) => ({ id: x.env, name: x.env })), lads: L.ladder ? [{ id: m.dlv?.ladder?.id || L.ladder, name: L.ladder, path: shown.map((x) => x.env) }] : [] }} F={null} mode="live" service={m.name} top={12} gapY={30} estH={() => 72} {station} {marker} card={nocard} listMeta={() => ''} legendMeta={() => 'the ladder it follows'} /></div>{#each rows.filter((e) => !L.rows.some((x) => x.env === e)) as e (e)}<span class="chipl" data-env-unplaced={e}>{e}</span>{/each}{/snippet}</FactList>
</section>{:else if note}<section class="sec svc-lad" aria-labelledby="s-lad"><h2 id="s-lad" class="h4">{title}</h2><p class="callout info" data-svc-undelivered>{note} <a href="#/build/path">See the path to production</a></p></section>{/if}
