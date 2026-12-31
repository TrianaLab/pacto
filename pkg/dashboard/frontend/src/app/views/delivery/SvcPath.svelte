<script lang="ts">
  import { rowText } from '../../data/factRows.ts';
  import { glyphOf } from '../../data/states.ts';
  import FactList from '../../kit/FactList.svelte';
  import FactFig from '../../kit/FactFig.svelte';
  import { fact, atHomeOf } from '../../data/facts.registry.ts';
  import { nav } from '../../ui.svelte.ts';
  import { figAttrs } from '../../data/figures.ts';
  // A service's Stages on the path-to-production scene (W5 P1, product review #706 C2): the one ladder drawing (MetroCore)
  // filtered to the service, read-only. Its stations are the served service.environments (a page of them, kit/FactList), in
  // the order of the ladder the service follows; each shows the version and compliance of what runs there and its clusters
  // and opens its Stage (or its target when Pacto reads no Stage of the service, which the line above then says). The step
  // into a station carries its gates as the server evaluated them, from the service's delivery read (scenes.ts ladderRows).
  import { complianceTone } from '../../kit/kit.ts';
  import { ladderRows, type DlvSvc, type LadRow } from '../../iso/scenes.ts';
  import { gatesWords, stepChecks } from '../../data/verdict.ts';
  import { runWord } from '../../data/shell/entity.ts';
  import MetroCore from './MetroCore.svelte';
  import { PATH_HREF } from './delivery.ts';
  // here: the environment the page is about (a Stage page), drawn current; title: the section's name (Where it runs on a
  // service page); note: a line under the title, such as a published version no environment runs yet
  let { m, here = '', title = 'Ladder', note = '' }: { m: DlvSvc; here?: string; title?: string; note?: string } = $props();
  const L = $derived(ladderRows(m));
  // how many environments: the served fact (pkg/facts service.environments), counted at its home only (one figure, one place)
  const EF = $derived(fact('service.environments', { object: m.name }));
  const atHome = $derived((void nav.hash, atHomeOf('service.environments', location.hash || '#/')));
  // R17-03: the ladders this service follows, served (pkg/facts ladders over the service), named above the drawing
  const LF = $derived(fact('ladders', { service: m.name }));
  type St = { id: string; name: string; row: LadRow | null };
  // the scene's input: every environment the delivery read places, in the ladder's order, and the service's ladder through
  // them; the drawing keeps the served page of environments (only) and an environment the read does not place stands
  // on no ladder after them
  const G = $derived.by(() => {
    const rows = L?.rows ?? [];
    return { rows, lads: L?.ladder && rows.length ? [{ id: m.dlv?.ladder?.id || L.ladder, name: L.ladder, path: rows.map((r) => r.env) }] : [] };
  });
  const stOf = (envs: string[]): St[] => [...G.rows.map((r) => ({ id: r.env, name: r.env, row: r })), ...envs.filter((e) => !G.rows.some((r) => r.env === e)).map((e) => ({ id: e, name: e, row: null }))];
  // a long list names its first three and says the rest are there, never a count made here (one figure, one place)
  const clustersSaid = (r: LadRow) => { const cs = r.clusters.map((c) => c.name); return cs.length > 3 ? `${cs.slice(0, 3).join(', ')} and others` : cs.join(', '); };
  const hrefOf = (s: St) => s.row?.href || PATH_HREF;
</script>

{#snippet station(s: St)}{@const r = s.row}{#if r}{@const tone = complianceTone(r.comp)}<span class="g g-{tone}" aria-hidden="true">{glyphOf(tone)}</span><span class="sp-b"><b>{#if r.href}<a href={r.href} title={r.stage ? `Open the Stage ${m.name} → ${r.env}` : `Open the target of ${m.name} in ${r.env}`}>{r.env}</a>{:else}{r.env}{/if}</b><span class="sub">{r.vers.length ? r.vers.map((v) => 'v' + v).join(', ') : 'version unknown'} · {runWord(r)}{r.hold ? ` · ${r.hold}` : ''}</span>{#if r.clusters.length}<span class="sub">on {clustersSaid(r)}</span>{/if}</span>{:else}<b data-env-unplaced={s.id}>{s.id}</b>{/if}{/snippet}
{#snippet marker(_l: { id: string }, k: number, _a: string, b: string, pos: string, _first: boolean, mseg: string)}{@const r = G.rows.find((x) => x.env === b)}{#if r?.gate}<span class="mt-mk sp-mk l{k % 6}" data-mseg={mseg} data-edge="{_a}>{b}" style={pos}><span class="more lad-into visually-hidden" data-gate-into={r.env}>before {r.env}</span><span class="chipl lad-gate" data-checks={r.gate.count.text} data-gates={r.gate.checks.map((c) => c.gate).join(' ')} title="Gates before {r.env}{r.wait ? ` for ${r.wait}` : ''}: {gatesWords(stepChecks(m.name, r.env), true)}; {r.gate.count.said}. {r.gate.checks.map((c) => c.text).join('; ')}"><span class="g g-{r.gate.tone}" aria-hidden="true">{glyphOf(r.gate.tone)}</span> gates{#if r.wait}<span class="more" data-gate-for={r.wait}> for {r.wait}</span>{/if}</span></span>{/if}{/snippet}

{#if L}<section class="sec svc-lad" aria-labelledby="s-lad"><!-- text diet (2026-12-29): the heading names the section; its order is the scene's own and said in its tooltip --><h2 id="s-lad" class="h4" title={L.ladder ? 'In the order a new version moves through them' : 'Pacto reads no order for them'}>{title}{#if atHome}{' '}<span class="more"><span {...figAttrs('service.environments', m.name)}><FactFig f={EF} /></span></span>{/if}</h2>{#if note}<p class="callout info" data-svc-undelivered>{note} <a href={PATH_HREF}>See the path to production</a></p>{/if}{#if L.from === 'targets'}<p class="more">{L.why}</p>{/if}
  <section class="more svc-lads" aria-label="The ladders {m.name} follows">{#if LF.state === 'known' && !LF.total}Follows no ladder{:else}Follows <FactList k="ladders" at={{ service: m.name }} page="slp" label="the ladders {m.name} follows" tag="div">{#snippet list(rs)}<span data-state-of="ladders:{m.name}" data-state-word={rs.map(rowText).sort().join(', ')}>{rs.map(rowText).join(', ')}</span>{/snippet}</FactList>{/if}</section>
  <!-- RC12: the stations drawn are a page of the served service.environments rows (kit/FactList), on the one scene -->
  <FactList k="service.environments" at={{ object: m.name }} page="sep" label="the environments of {m.name}" tag="div" cls="svc-lad-l">{#snippet list(rs)}{@const envs = rs.map(rowText)}<MetroCore G={{ rungs: stOf(envs), lads: G.lads }} F={null} mode="service" only={envs} colW={170} top={12} gapY={40}
    stationCls={(s) => ` sp-st st-${complianceTone(s.row?.comp ?? 'Unknown')}${s.id === here ? ' stn-here' : ''}`} stationAttrs={(s) => ({ 'data-rung': s.id, role: 'group', 'aria-label': s.id, ...(s.id === here ? { 'aria-current': 'location' } : {}) })}
    {station} {marker} listHref={hrefOf} listMeta={(s) => (s.row ? `${s.row.vers.length ? s.row.vers.map((v) => 'v' + v).join(', ') : 'version unknown'} · ${runWord(s.row)}` : 'not placed on a ladder')} />{/snippet}</FactList>
</section>{:else if note}<section class="sec svc-lad" aria-labelledby="s-lad"><h2 id="s-lad" class="h4">{title}</h2><p class="callout info" data-svc-undelivered>{note} <a href={PATH_HREF}>See the path to production</a></p></section>{/if}
