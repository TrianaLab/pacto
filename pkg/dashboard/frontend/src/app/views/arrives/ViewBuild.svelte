<script lang="ts">
  // The mockup's viewBuild() and cvInner() (#600, M10b): Your platform, the metro builder. Stations are environments and
  // lines are ladders, drawn from the environments read with the gates on each step; the palette holds the gate types the
  // ladders use, the recipes and the catalog's offerings; the golden paths shelf sits under the map. Code mode shows the
  // map as declarations, and Preview the impact plans it through POST /api/block/plan; Publish sends the reviewed plan to
  // POST /api/block/publish. A kind the kernel does not plan yet answers its refusal, shown as it comes.
  import { untrack } from 'svelte';
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import MetroCore from '../delivery/MetroCore.svelte';
  import AgentLine from './AgentLine.svelte';
  import CreateMenu from './CreateMenu.svelte';
  import HlYaml from './HlYaml.svelte';
  import { fcSize } from './arrives.ts';
  import SelfBanner from './SelfBanner.svelte';
  import { plural, withQ, pathOf } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { mFocus, mFHref, mUp } from '../delivery/delivery.ts';
  import { api, type BlockPlan } from '../../../lib/api.ts';
  import { mapYaml, ladderChange, refusalOf, cfHref, STARTER, edLoad, edSave, edNewLadder, edAddGate, edTryPath, edGraph, edDiff, type EdDraft, type PlatformMap } from '../../data/api/arrives.ts';
  import { factsOf, withFacts, type Catalog, type Facts } from '../../data/api/offerings.ts';
  import type { Ladder, Rung } from '../../data/api/delivery.ts';
  import type { Route } from '../../router.ts';

  let { route, map = null, cat = null }: { route: Route; map?: PlatformMap; cat?: Catalog | null } = $props();
  const code = $derived(route.query.get('mode') === 'code');
  const list = $derived(route.query.get('list') === '1');
  const impact = $derived(route.query.get('cv') === 'impact');
  const F = $derived(mFocus(route.query.get('focus') || ''));
  const go = (q: Record<string, string>) => (location.hash = withQ(pathOf(), q));

  // the mockup's recipes: product copy, each a composite of offerings a team requests in one go
  const RECIPES: [id: string, t: string, g: string, needs: string[]][] = [
    ['public-web', 'Public web service', 'a route with TLS and a DNS record', ['route', 'TLS', 'hostname']],
    ['service-db', 'Database for a service', 'a database and an optional cache', ['database', 'cache']],
  ];
  const declared = $derived((cat?.offerings ?? []).filter((o) => o.prov === 'declared'));
  // where each offering is available comes from its detail, read after the map draws; only when the catalog read holds
  // every offering: past one page, what an environment offers is unknown and nothing is read for it
  const whole = $derived(!!cat && cat.offTotal <= declared.length);
  let facts = $state<Map<string, Facts | null> | null>(null);
  $effect(() => { const ks = whole ? declared.map((o) => o.key) : []; facts = null; if (ks.length) void factsOf(ks).then((m) => { if (untrack(() => whole)) facts = m; }); });
  const offered = $derived(declared.map((o) => withFacts(o, facts?.get(o.key))));
  const found = $derived((cat?.offerings ?? []).filter((o) => o.prov === 'inferred'));
  const golden = $derived(cat?.golden ?? []);
  // the starter catalog's offerings your catalog does not publish yet
  const starters = $derived(STARTER.filter((x) => x.kind === 'offering' && !offered.some((o) => o.n === x.name)));
  const built = $derived(map ? map.rungs.length + map.ladders.length + map.gates.length + (cat?.offTotal ?? 0) + (cat?.gpTotal ?? 0) : null);
  const foundN = $derived(cat ? found.length + golden.filter((g) => g.prov === 'inferred').length : null);
  const n = $derived(built == null ? 'blocks unknown' : `${built} built · ${foundN ?? 'unknown'} found`);

  // a palette tile selected: the inspector shows it (on a narrow screen it slides over the map)
  type Sel = { key: string; t: string; kind: string; src: string; href?: string };
  let sel = $state<Sel | null>(null);
  const pick = (s: Sel) => { addMsg = ''; sel = sel?.key === s.key ? null : s; };

  // the ladder draft Build > Environments edits (the mockup's edState): the map and a ladder's card draw it, so a step
  // moved, added or taken off here shows at once and stays a draft until Preview the impact plans it and a person publishes
  let d = $state<EdDraft>({ envs: [], ladders: [] });
  $effect.pre(() => { if (map) d = edLoad(map); });
  // + New ladder: a new ladder in the shared ladder draft, edited on Build > Environments (pacto block plan ladder/platform-map)
  const newLadder = () => { if (!map) return; const x = edLoad(map); edNewLadder(x); edSave(x); location.hash = '#/build/environments?step=2'; };
  const M = $derived(map ? edGraph(map, d) : null);
  const drafted = $derived(map ? edDiff(map, d).length : 0);
  let ladErr = $state('');
  const ladPath = (lid: string, fn: (p: string[]) => string[]) => {
    const l = d.ladders.find((x) => x.id === lid); if (!l) return;
    const p = fn([...l.path]); const bad = edTryPath(d, lid, p);
    if (bad) { ladErr = `${bad[0]} ${bad[1]}`; return; }
    if (p.length < 2) { ladErr = 'ParameterOutOfRange A ladder needs at least two environments.'; return; }
    const x = $state.snapshot(d) as EdDraft; x.ladders.find((y) => y.id === lid)!.path = p; d = x; edSave(x); ladErr = ''; plan = null; refused = null;
  };
  // gates onto a line: drag a gate from the palette onto a line, or click the line and pick one under + Add gate (the
  // keyboard path); the step's card names what is there, and a second gate of a type is refused (GateAlreadyOnStep)
  let gDrag = $state('');
  let gSel = $state('');
  const attach = (type: string | undefined, lid: string, seg: string) => {
    const l = M?.ladders.find((x) => x.id === lid); if (!type || !l) return;
    const [a, b] = seg.split('>'); const x = $state.snapshot(d) as EdDraft; const bad = edAddGate(x, gatesAt(l, a, b), lid, seg, type);
    if (bad) ladErr = `${bad[0]} ${bad[1]}`; else { d = x; edSave(x); ladErr = ''; gSel = ''; plan = null; refused = null; }
    // the step's card opens either way: it names what is on the step now, or the refusal at its + Add gate
    if (location.hash !== mFHref(`env:${b}/gate:${lid}:${seg}`)) location.hash = mFHref(`env:${b}/gate:${lid}:${seg}`);
  };
  // a line is its wide hit path or the drawn segment over it (which takes the pointer where the two overlap)
  const lineAt = (e: Event) => { const t = e.target as Element; const h = t.closest?.<SVGElement>('[data-gdrop]'); if (h) return h.dataset.gdrop!.split('|'); const p = t.closest?.<SVGElement>('.mt-p[data-seg]'); const lid = p?.closest<SVGElement>('.mt-l[data-mhl]')?.dataset.mhl; return p && lid ? [lid, p.dataset.seg!] : undefined; };
  const lineClick = (e: MouseEvent) => { const at = lineAt(e); if (at) location.hash = mFHref(`env:${at[1].split('>')[1]}/gate:${at[0]}:${at[1]}`); };
  const lineDrop = (e: DragEvent) => { const at = lineAt(e); if (!at || !gDrag) return; e.preventDefault(); const t = gDrag; gDrag = ''; attach(t, at[0], at[1]); };
  const nmOf = (id: string) => M?.rungs.find((r) => r.id === id)?.name ?? id;
  let addSel = $state('');
  const yaml = $derived(M ? mapYaml(M, d) : '');
  let draft = $state<string | null>(null);
  const src = $derived(draft ?? yaml);
  // the plan of the map draft, and its publish
  let plan = $state<BlockPlan | null>(null);
  let refused = $state<{ code: string; message: string } | null>(null);
  let busy = $state(false);
  let published = $state('');
  async function preview() {
    busy = true; refused = null; plan = null; published = '';
    const c = M ? ladderChange(M, d, src) : null;
    if (!c || 'code' in c) { refused = c && 'code' in c ? c : null; busy = false; return; }
    try {
      plan = await api.blockPlan(c);
    } catch (e) {
      refused = refusalOf(e);
    } finally { busy = false; }
  }
  // code mode checks as you type, the mockup's live cv-errs: the kernel plans the edited declarations a moment after the last key
  let checkT: ReturnType<typeof setTimeout> | undefined;
  async function publish() {
    if (!plan?.intentDigest) return;
    busy = true;
    try {
      const c = ladderChange(M!, d, src);
      if ('code' in c) throw new Error(c.message);
      const r = await api.blockPublish({ ...c, intentDigest: plan.intentDigest });
      published = r.ref;
    } catch (e) {
      refused = refusalOf(e);
    } finally { busy = false; }
  }
  $effect(() => { if (impact && map && !plan && !refused && !busy) void preview(); });
  const errs = $derived([...(refused ? [refused] : []), ...(plan?.refusals ?? []).map((r) => ({ code: r.code, message: r.message }))]);

  // the mockup's "N offerings" on a station: the declared offerings available in that environment, by its label; unknown
  // when Pacto did not read the catalog or one offering's availability is unknown somewhere (then a missing one is unknown)
  // ponytail: matches availability's environment label to the station's id or name; an aggregate per-environment read
  // when the labels and the Stage environments differ
  const offIn = (r: Rung) => (!whole || offered.some((o) => !o.envs || o.envsPartial) ? 'offerings unknown' : plural(offered.filter((o) => o.envs!.includes(r.id) || o.envs!.includes(r.name)).length, 'offering'));
  // the offerings available in an environment as the catalog reads them and the draft adds; null when one offering's
  // availability is unknown, so nothing can be added there without dropping what Pacto could not see
  const availIn = (r: Rung): string[] | null => d.avail?.[r.id] ?? (offIn(r) === 'offerings unknown' ? null : offered.filter((o) => o.envs!.includes(r.id) || o.envs!.includes(r.name)).map((o) => o.n));
  let addMsg = $state('');
  // the mockup's mDrop(env:<id>): the offering joins that environment's offerings in the draft; Preview the impact plans it
  const addTo = (r: Rung, name: string) => {
    const have = availIn(r); if (!have || have.includes(name)) return;
    const x = $state.snapshot(d) as EdDraft; x.avail = { ...(x.avail ?? {}), [r.id]: [...have, name] }; d = x; edSave(x); plan = null; refused = null;
    addMsg = `${name} is available in ${r.name} in this draft.`;
  };
  // the mockup's ✕ refusal on a station: a refusal of the last plan whose path names that environment
  const refusedAt = (r: Rung) => (plan?.refusals ?? []).some((x) => x.path.split(/[.[\]"]+/).some((seg) => seg === r.id || seg === r.name));
  const ladIn = (r: Rung) => map?.ladders.filter((l) => l.path.includes(r.id)) ?? [];
  const gatesAt = (l: Ladder, a: string, b: string) => l.gates[`${a}>${b}`] ?? [];
  // a gate focus is <ladder>:<from>><to>; the ladder id may itself hold a colon, so the segment is after the last one
  const gateSeg = (g: string) => { const i = g.lastIndexOf(':'); const lid = g.slice(0, i); const [a, b] = g.slice(i + 1).split('>'); return { lid, a, b, l: M?.ladders.find((x) => x.id === lid) }; };
  // the steps a gate type guards, over every ladder
  const gateUses = (type: string) => (map?.ladders ?? []).flatMap((l) => l.path.slice(1).map((b, i) => ({ key: `${l.id}:${l.path[i]}>${b}`, lid: l.id, name: l.name, a: l.path[i], b })).filter((u) => gatesAt(l, u.a, u.b).some((g) => g.type === type)));
  // the mockup's mList(): every block on one list with its kind and what it gives, a found one tagged and opened in its
  // create flow; Find a block filters it and keeps the words in ?lq= (replaceState: typing re-routes nothing)
  type Blk = { n: string; gt: string; gives: string; h: string; found?: boolean };
  const blocks = $derived<Blk[]>(map ? [
    ...map.rungs.map((r) => ({ n: r.name, gt: 'Environments', gives: `an environment · ${offIn(r)} · ${plural(ladIn(r).length, 'ladder')}`, h: mFHref('env:' + r.id) })),
    ...map.ladders.map((l) => ({ n: l.name, gt: 'Environments', gives: `a ladder: ${l.path.join(' → ')}`, h: mFHref('ladder:' + l.id) })),
    ...(cat?.offerings ?? []).map((o) => (o.prov === 'inferred' ? { n: o.n, gt: 'Offerings', gives: o.src || 'found running; not offered yet', h: cfHref('offer', 2) + '&use=' + encodeURIComponent(o.n), found: true } : { n: o.n, gt: 'Offerings', gives: o.src || `published by ${o.pub || 'your platform team'}`, h: '#/offerings/' + encodeURIComponent(o.n) })),
    ...golden.map((g) => ({ n: g.n, gt: 'Golden paths', gives: g.prov === 'inferred' ? `found in ${g.pub || 'a catalog'}` : 'a template new services start from', h: g.prov === 'inferred' && g.acceptable ? cfHref('golden-path', 2) + '&use=' + encodeURIComponent(g.n) : '#/golden-paths/' + encodeURIComponent(g.n), found: g.prov === 'inferred' })),
    ...map.gates.map((g) => ({ n: g.type, gt: 'Gates and policies', gives: `${g.label !== g.type ? g.label + ' · ' : ''}holds changes on ${plural(g.steps, 'promotion step')}`, h: mFHref('gb:' + g.type) })),
  ] : []);
  let lq = $state(untrack(() => route.query.get('lq') ?? ''));
  const listed = $derived(blocks.filter((b) => !lq.trim() || `${b.n} ${b.gt} ${b.gives}`.toLowerCase().includes(lq.trim().toLowerCase())));
  const spec = promptOf({ kind: 'platform', name: 'your platform', goal: 'Build the platform map with me: environments, ladders and their gates', cmd: 'pacto block plan ladder/platform-map', mcp: 'pacto_block_plan',
    steps: ['Read the environments and ladders with pacto_delivery_environments.', 'Plan the change with pacto_block_plan and fix every refusal code.', 'Preview the impact; a person publishes.'] });
  const NEW: [string, string][] = [['environment', '#/build/new?goal=environment&step=1'], ['ladder', '#/build/environments?step=2'], ['offering', '#/build/new?goal=offer&step=1'], ['golden path', '#/build/new?goal=golden-path&step=1'], ['gate', '#/build/new?goal=gate&step=1']];
</script>

<PageHeader title="Your platform" {n}>
  {#snippet actions()}<CreateMenu /><span class="seg vc-switch" role="group" aria-label="Builder view, Alt+C switches" title="Alt+C switches"><button type="button" data-vc="visual" aria-pressed={!code} onclick={() => go({ mode: '' })}>Visual</button><button type="button" data-vc="code" aria-pressed={code} onclick={() => go({ mode: 'code' })}><span aria-hidden="true">{'{ }'}</span> Code</button></span><AgentPrompt {spec} />{/snippet}
</PageHeader>
<p class="purpose">Where platform engineers create and arrange every kind: offerings, golden paths, environments, ladders and gates. Stations are environments, lines are ladders; drag an offering onto a station to make it available there.</p>
<SelfBanner />
<div class="cvb" class:open={!!sel} id="cvb">
  <aside class="cv-pal" aria-labelledby="cvp-h"><h2 id="cvp-h" class="h4">Blocks</h2><p class="more">Select a block to see where it is used and what it holds.</p>
    <details class="cvp-d" open><summary class="cvp-g">Gates <span class="more">{map ? map.gates.length : 'unknown'}</span></summary><p class="more">Drag onto a line: it holds changes on the way into that environment.</p>
      <ul class="cvp-l">{#each map?.gates ?? [] as g (g.type)}<li><button type="button" class="cv-pi cv-gate" data-gtile={g.type} draggable="true" ondragstart={(e) => { gDrag = g.type; e.dataTransfer?.setData('text/plain', 'gate:' + g.type); if (e.dataTransfer) e.dataTransfer.effectAllowed = 'copy'; document.querySelector('#cvb .mt-map')?.classList.add('gdrag'); }} ondragend={() => { gDrag = ''; document.querySelectorAll('.gdrag').forEach((x) => x.classList.remove('gdrag')); }} aria-pressed={sel?.key === 'gate:' + g.type} title={g.label} onclick={() => pick({ key: 'gate:' + g.type, t: g.type, kind: 'gate', src: `${g.label} · on ${plural(g.steps, 'promotion step')}` })}><span class="cv-pin">◆ {g.type}</span>{#if g.label !== g.type}<span class="more">{g.label}</span>{/if}</button></li>{/each}<li><a class="btn sm" href="#/build/new?goal=gate&step=1">+ New gate</a></li></ul></details>
    <details class="cvp-d" open><summary class="cvp-g">Recipes</summary><ul class="cvp-l">{#each RECIPES as [id, t, g, needs] (id)}<li><button type="button" class="cv-pi cv-rec" data-cvadd="recipe:{id}" aria-pressed={sel?.key === 'recipe:' + id} title="{g}: {plural(needs.length, 'slot')}, filled" onclick={() => pick({ key: 'recipe:' + id, t, kind: 'composite', src: `${g}: ${needs.join(', ')}`, href: '#/build/new?goal=offer&step=1' })}><span class="cv-pin">{t}</span></button></li>{/each}</ul></details>
    {#each [['offerings', 'Offerings', offered], ['found', 'Found, not accepted', found]] as const as [k, l, items] (k)}{#if items.length}<details class="cvp-d" open={k === 'offerings'}><summary class="cvp-g">{l} <span class="more">{k === 'offerings' ? (cat?.offTotal ?? items.length) : items.length}</span></summary><ul class="cvp-l">{#each items as o (o.key)}<li><button type="button" class="cv-pi" data-cvadd="off:{o.n}" aria-pressed={sel?.key === 'off:' + o.key} title={o.src || o.n} onclick={() => pick({ key: 'off:' + o.key, t: o.n, kind: 'offering', src: o.prov === 'inferred' ? `found, not accepted${o.src ? ': ' + o.src : ''}` : `published by ${o.pub || 'your platform team'}`, href: '#/offerings/' + encodeURIComponent(o.n) })}><span class="cv-pin">{o.n}</span>{#if o.prov === 'inferred'}<span class="cv-dr tag dash">inferred</span>{/if}</button></li>{/each}</ul></details>{/if}{/each}
    {#if starters.length}<details class="cvp-d"><summary class="cvp-g">Starter catalog <span class="more">{starters.length}</span></summary><ul class="cvp-l">{#each starters as x (x.name)}<li><button type="button" class="cv-pi" data-cvadd="st:{x.name}" aria-pressed={sel?.key === 'st:' + x.name} title="{x.name} {x.version}, in the starter catalog Pacto ships" onclick={() => pick({ key: 'st:' + x.name, t: x.name, kind: 'offering', src: `in the starter catalog Pacto ships, version ${x.version}; planning it copies the catalog into your registry`, href: cfHref('offer', 1) + '&use=' + encodeURIComponent(x.name) })}><span class="cv-pin">{x.name}</span></button></li>{/each}</ul></details>{/if}
    {#if !cat}<p class="more">Pacto could not read the catalog: its offerings are unknown, not none.</p>{/if}
  </aside>
  {#if code}
    <section class="cv-main cv-codem" aria-labelledby="cvc-h"><h2 id="cvc-h" class="h4">Draft declarations <span class="more">edit them here; the map follows</span></h2>
      <div class="cv-ed"><HlYaml text={src} /><textarea id="cv-src" {@attach fcSize} spellcheck="false" autocomplete="off" aria-label="Platform map declarations, YAML" aria-describedby="cv-errs" value={src} oninput={(e) => { draft = (e.currentTarget as HTMLTextAreaElement).value; fcSize(e.currentTarget as HTMLTextAreaElement); plan = null; refused = null; clearTimeout(checkT); checkT = setTimeout(() => { if (map) void preview(); }, 600); }}></textarea></div>
      <ul id="cv-errs" class="cv-errs" aria-live="polite">{#each errs as e (e.code + e.message)}<li><span class="g g-err" aria-hidden="true">✕</span> <b class="mono">{e.code}</b> {e.message}</li>{:else}{#if plan}<li class="ok"><span class="g g-ok" aria-hidden="true">✓</span> Valid</li>{:else}<li class="more">{busy ? 'Checking…' : 'Not checked yet: edit the declarations or Preview the impact to check them.'}</li>{/if}{/each}</ul>
    </section>
  {:else}
    <section class="cv-main" aria-labelledby="cvd-h"><div class="mt-top"><h2 id="cvd-h" class="visually-hidden">Platform map</h2><nav class="mt-new" aria-label="Create a block from scratch"><span class="more">New:</span>{#each NEW as [w, h], i (w)}{#if i}<span aria-hidden="true">·</span>{/if}<a href={h}><span class="visually-hidden">New&#32;</span>{w}</a>{/each}</nav><span class="seg" role="group" aria-label="Show as"><button type="button" data-mlist="" aria-pressed={!list} onclick={() => go({ list: '' })}>Map</button><button type="button" data-mlist="1" aria-pressed={list} onclick={() => go({ list: '1' })}>List</button></span></div>
      {#if !map}<p class="more">Pacto could not read the environments: the map is unknown, not empty.</p>
      {:else if list}
        <div class="mt-listv"><label class="fld"><span>Find a block</span><input type="search" data-mlq="1" value={lq} autocomplete="off" spellcheck="false" aria-describedby="mlq-n" oninput={(e) => { lq = e.currentTarget.value; history.replaceState(null, '', withQ(pathOf(), { lq })); }}></label><p class="more" id="mlq-n" role="status">{plural(listed.length, 'block')}</p><ul class="rows">{#each listed as b, i (i)}<li><span class="t1"><a href={b.h}>{b.n}</a>{#if b.found} <span class="tag dash">found</span>{/if}</span><span class="r more">{b.gt}</span><span class="s">{b.gives}</span></li>{/each}</ul></div>
      {:else if !map.rungs.length}<p class="more">No environment declares a Stage yet: create one with New environment.</p>
      {:else}
        {#snippet station(r: Rung, ls: Ladder[])}<button type="button" class="mt-sb" data-mst={r.id}><b>{r.name}</b><span class="more">{offIn(r)} · {plural(ls.length, 'ladder')}</span>{#if refusedAt(r)}<span class="mt-rw"><span class="g g-err" aria-hidden="true">✕</span> refusal</span>{/if}</button>{/snippet}
        {#snippet marker(l: Ladder, k: number, a: string, b: string, pos: string, first: boolean, mseg: string)}{@const gs = gatesAt(l, a, b)}{#if gs.length}<button type="button" class="mt-gate l{k % 6}" data-mgate="{l.id}:{a}>{b}" data-mseg={mseg} data-edge="{a}>{b}" style={pos} onclick={(e) => { e.stopPropagation(); location.hash = mFHref(`env:${b}/gate:${l.id}:${a}>${b}`); }} title="{l.name}: {gs.map((g) => g.type).join(', ')}"><span aria-hidden="true">◆{gs.length > 1 ? gs.length : ''}</span><span class="visually-hidden">Gates on {l.name}, {a} to {b}: {gs.map((g) => g.label).join(', ')}</span></button>{/if}<!-- the step chip, one per step: when the ladders' gates on a step do not fit beside the stations, mtPlace folds them into it (chunking) and it opens the step's environment, which lists each ladder's gates. hidden stays a static attribute, so only mtPlace shows it -->{#if first}{@const own = M!.ladders.filter((x) => gatesAt(x, a, b).length)}{@const tg = own.reduce((n, x) => n + gatesAt(x, a, b).length, 0)}{#if tg}<button type="button" hidden class="mt-gate mt-sfold" data-sfold="{a}>{b}" data-mseg={mseg} data-edge="{a}>{b}" style={pos} onclick={(e) => { e.stopPropagation(); location.hash = mFHref(`env:${b}`); }} title="{plural(own.length, 'ladder')}: {plural(tg, 'gate')} from {a} to {b}"><span aria-hidden="true">◆{tg}</span><span class="visually-hidden">{plural(tg, 'gate')} on {plural(own.length, 'ladder')}, {a} to {b}</span></button>{/if}{/if}{/snippet}
        {#snippet card(f: NonNullable<typeof F>)}{@const r = f.env ? map!.rungs.find((x) => x.id === f.env) : null}{@const l = f.ladder ? M!.ladders.find((x) => x.id === f.ladder) : null}{@const gb = f.a.startsWith('gb:') ? map!.gates.find((x) => x.type === f.a.slice(3)) : null}{@const gseg = f.gate ? gateSeg(f.gate) : null}
          <section class="mt-card" aria-labelledby="mtc-h"><a class="btn sm mt-close" href={mFHref(mUp(f))} data-mup="1" aria-label="Back to the map">← Map</a>
          {#if gseg}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">Gates on the way into {gseg.b} <span class="more">{gseg.l?.name ?? gseg.lid} · {gseg.a} → {gseg.b}</span></h3>
            <ul class="rows mt-gl">{#each gseg.l ? gatesAt(gseg.l, gseg.a, gseg.b) : [] as g (g.type)}<li><span class="t1"><a href={mFHref('gb:' + g.type)}>◆ {g.type}</a> <span class="more">{g.rule || g.label}</span></span><span class="s more">{g.state}</span></li>{:else}<li class="more">No gate yet: changes pass straight through.</li>{/each}</ul>
            {@const here = gseg.l ? gatesAt(gseg.l, gseg.a, gseg.b) : []}{@const other = (map?.gates ?? []).filter((g) => !here.some((x) => x.type === g.type))}{@const key = `${gseg.lid}|${gseg.a}>${gseg.b}`}
            <div class="mt-add"><label class="fld"><span>Add a gate</span><select data-gsel={key} value={gSel || other[0]?.type || (map?.gates ?? [])[0]?.type || ''} onchange={(e) => (gSel = e.currentTarget.value)}>{#each map?.gates ?? [] as g (g.type)}{@const ex = here.some((x) => x.type === g.type)}<option value={g.type}>{g.type}{g.label !== g.type ? ` · ${g.label}` : ''}{ex ? ' (already on this step)' : ''}</option>{/each}</select></label><button type="button" class="btn sm" data-gadd={key} onclick={() => attach(gSel || other[0]?.type || (map?.gates ?? [])[0]?.type, gseg.lid, `${gseg.a}>${gseg.b}`)}>+ Add gate</button><a class="btn sm" href="#/build/new?goal=gate&step=1">Create a gate</a></div>{#if here.length}<p class="more mt-onstep">One gate per type on each step: {here.map((x) => x.type).join(', ')} {here.length === 1 ? 'is' : 'are'} already here.</p>{/if}<p class="mp-ref" role="status" hidden={!ladErr}>{#if ladErr}<span class="g g-err" aria-hidden="true">✕</span> <b class="mono">{ladErr.split(' ')[0]}</b> {ladErr.slice(ladErr.indexOf(' ') + 1)}{/if}</p>{#if drafted}<p class="more">A draft, not published: <a href={withQ(pathOf(), { cv: 'impact' })}>Preview the impact</a> plans it.</p>{/if}
          {:else if gb}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">◆ {gb.type} <span class="more">gate · {gb.label}</span></h3>
            <h4 class="h4">Where it is used <span class="more">{gateUses(gb.type).length} · the environments whose way in it guards</span></h4><ul class="rows">{#each gateUses(gb.type) as u (u.key)}<li><a class="t1" href={mFHref(`env:${u.b}/gate:${u.lid}:${u.a}>${u.b}`)}>{u.name}: {u.a} → {u.b}</a></li>{:else}<li class="more">Not on any ladder yet.</li>{/each}</ul>
          {:else if r}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">{r.name}</h3><dl class="kv"><dt>ladders</dt><dd>{ladIn(r).map((x) => x.name).join(', ') || 'none'}</dd><dt>targets</dt><dd>{r.envs.length}</dd></dl>
            <h4 class="h4">Gates on the way in</h4>{@const inc = (map?.ladders ?? []).flatMap((x) => x.path.slice(1).map((to, i) => [x, x.path[i], to] as const)).filter(([, , to]) => to === r.id)}{#if inc.length}<ul class="rows">{#each inc as [x, from] (x.id + from)}<li><span class="t1"><a href={mFHref(`env:${r.id}/gate:${x.id}:${from}>${r.id}`)}>{x.name}: from {from}</a></span><span class="s">{gatesAt(x, from, r.id).map((g) => g.type).join(', ') || 'no gate'}</span></li>{/each}</ul>{:else}<p class="more">None.</p>{/if}
            <p><a class="btn sm" href="#/delivery?focus=env:{encodeURIComponent(r.id)}">Open in Delivery</a></p>
          {:else if l}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">{l.name} <span class="more">Ladder</span></h3><h4 class="h4">Steps, in order</h4><ol class="mt-steps">{#each l.path as id, i (id)}<li><span class="t1">{nmOf(id)}</span>{#if i}<span class="mt-gw"><span class="more">Gates on the way in:</span> {#each gatesAt(l, l.path[i - 1], id) as g (g.type)}<a class="tag" href={mFHref('gb:' + g.type)}>◆ {g.type}</a> {:else}<span class="more">none</span>{/each} <a class="btn sm" href={mFHref(`env:${id}/gate:${l.id}:${l.path[i - 1]}>${id}`)}>+ Add gate</a></span>{/if}<span class="mt-sa"><button type="button" class="icon-btn" data-mlmv="{l.id}:{i}:-1" disabled={!i} aria-label="Move {nmOf(id)} earlier" onclick={() => ladPath(l.id, (p) => { [p[i - 1], p[i]] = [p[i], p[i - 1]]; return p; })}>↑</button><button type="button" class="icon-btn" data-mlmv="{l.id}:{i}:1" disabled={i >= l.path.length - 1} aria-label="Move {nmOf(id)} later" onclick={() => ladPath(l.id, (p) => { [p[i], p[i + 1]] = [p[i + 1], p[i]]; return p; })}>↓</button><button type="button" class="icon-btn" data-mlrm="{l.id}:{i}" aria-label="Take {nmOf(id)} off {l.name}" onclick={() => ladPath(l.id, (p) => p.filter((_, k) => k !== i))}>×</button></span></li>{:else}<li class="more">No steps yet.</li>{/each}</ol>
            {@const rest = M!.rungs.filter((r) => !l.path.includes(r.id))}<div class="mt-add"><label class="fld"><span>Add a step</span><select data-mlsel={l.id} value={addSel || rest[0]?.id || ''} onchange={(e) => (addSel = e.currentTarget.value)}>{#each M!.rungs as r (r.id)}<option value={r.id}>{r.name}{l.path.includes(r.id) ? ' (already a step)' : ''}</option>{/each}</select></label><button type="button" class="btn sm" data-mladd={l.id} onclick={() => { const id = addSel || rest[0]?.id; if (id) ladPath(l.id, (p) => [...p, id]); addSel = ''; }}>Add a step</button></div><p class="mp-ref" id="mlref" role="status" hidden={!ladErr}>{#if ladErr}<span class="g g-err" aria-hidden="true">✕</span> <b class="mono">{ladErr.split(' ')[0]}</b> {ladErr.slice(ladErr.indexOf(' ') + 1)}{/if}</p>{#if drafted}<p class="more">A draft, not published: <a href={withQ(pathOf(), { cv: 'impact' })}>Preview the impact</a> plans it.</p>{/if}
            <h4 class="h4">Who follows it</h4><p>{l.services ? plural(l.services, 'service') : 'No services yet.'}</p><p><a class="btn sm" href="#/build/environments">Edit in Environments</a></p>
          {:else}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">Nothing called {f.a.replace(/^[a-z]+:/, '')}</h3><p class="more">It is not on the platform map Pacto read. <a href={mFHref('')}>Back to the map</a></p>{/if}</section>{/snippet}
        {#snippet legendExtra()}<li><button type="button" class="btn sm" data-mnewl="1" onclick={newLadder}><span aria-hidden="true">+</span>{' '}New ladder</button></li>{/snippet}
        {#snippet barExtra()}<a class="btn sm" href="#/build/new?goal=environment&step=1"><span aria-hidden="true">+</span>{' '}New environment</a>{/snippet}
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions --><div onclick={lineClick} ondragover={(e) => { if (gDrag && lineAt(e)) { e.preventDefault(); if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy'; } }} ondrop={lineDrop}><MetroCore G={{ rungs: M!.rungs, lads: M!.ladders }} {F} mode="edit" root="Platform" {station} {marker} {card} {legendExtra} {barExtra} listMeta={(r, ls) => `${offIn(r)} · ${ls.map((l) => l.name).join(', ') || 'no ladder'}`} /></div>
        <details class="mp-shelf" open><summary><b>Golden paths</b> <span class="more">{golden.length} · bundle offerings for new services</span></summary><ul class="mp-gps">{#each golden as g (g.key)}<li class="mp-gp" class:inf={g.prov === 'inferred'}><span class="mp-gph"><a class="mp-gpn" href="#/golden-paths/{encodeURIComponent(g.n)}"><b>{g.n}</b></a>{#if g.prov === 'inferred'} <span class="tag dash">inferred</span>{/if}</span></li>{:else}<li class="more">{cat ? 'No golden path is published yet.' : 'Golden paths unknown: Pacto could not read the catalog.'}</li>{/each}</ul></details>
      {/if}
      <div id="cv-live" class="visually-hidden" aria-live="polite">{published ? `Published ${published}` : ''}</div>
      <ol class="cv-life" aria-label="Lifecycle"><li aria-current={published ? undefined : 'step'}>Draft</li><li><a href={withQ(pathOf(), { cv: 'impact' })}>Preview the impact</a></li><li aria-current={published ? 'step' : undefined}>{#if published}Published ✓{:else if plan?.intentDigest && !errs.length}<a href={withQ(pathOf(), { cv: 'impact' })}>Publish</a>{:else}<span aria-disabled="true" title={errs.map((e) => e.code).join(', ') || 'Preview the impact first'}>Publish</span>{/if}</li></ol>
      {#if impact}<section class="card cv-imp" aria-labelledby="cvi-h"><h3 id="cvi-h" class="h4">Preview the impact</h3>
        {#if busy}<p class="more">Planning the map…</p>
        {:else if published}<p class="res ok"><span class="g g-ok" aria-hidden="true">✓</span> Published {published}. No Git commit.</p>
        {:else if errs.length}<div class="callout err" role="alert"><b>Fix {plural(errs.length, 'refusal')} before publishing</b><ul class="rows">{#each errs as e (e.code + e.message)}<li><span class="t1 mono">{e.code}</span><span class="s">{e.message}</span></li>{/each}</ul></div>
        {:else if plan}<dl class="kv"><dt>declarations</dt><dd><pre class="code cv-snip">{plan.declarations}</pre></dd>{#if plan.needsPerson?.length}<dt>a person clears</dt><dd>{plan.needsPerson.join(', ')}</dd>{/if}</dl><button type="button" class="btn primary" data-cvpublish="1" disabled={busy} onclick={publish}>Publish the map</button>{/if}
      </section>{/if}
    </section>
  {/if}
  <aside class="cv-side" id="cv-ins" aria-labelledby="cvs-h">
    {#if sel}<div class="cv-ins-h"><h2 id="cvs-h" class="h4" tabindex="-1">{sel.t} <span class="more">{sel.kind}</span></h2><button type="button" class="icon-btn" aria-label="Close the inspector" title="Close the inspector" onclick={() => (sel = null)}>⇥</button></div>
      <p class="more">{sel.src}</p>{#if sel.kind === 'offering'}{@const o = offered.find((x) => 'off:' + x.key === sel?.key)}<p class="more">{o?.envs ? (o.envs.length ? `Available in ${o.envs.join(', ')}.${o.envsPartial ? ' Elsewhere unknown: no target reports it.' : ''}` : o.envsPartial ? 'Where it is available is unknown: no target reports it.' : 'Available in no environment yet.') : o ? 'Where it is available is unknown: Pacto could not read it.' : 'Found running: teams can request it once a person accepts it.'}</p>{/if}
      {#if sel.kind === 'offering'}{@const o = offered.find((x) => 'off:' + x.key === sel?.key)}{@const T = o && M ? M.rungs.filter((r) => !availIn(r)?.includes(o.n)) : []}
        <details class="mp-addto" open><summary>Add to…</summary><ul class="cv-cl">{#each T as r (r.id)}{@const unk = !availIn(r)}<li><button type="button" class="apv" data-maddto="env:{r.id}" aria-disabled={unk ? 'true' : undefined} title={unk ? `Which offerings ${r.name} has is unknown: adding one would drop the ones Pacto could not see` : undefined} onclick={() => (unk ? (addMsg = `Not added: which offerings ${r.name} has is unknown.`) : addTo(r, o!.n))}>available in {r.name}</button>{#if unk}<span class="more"> unknown</span>{/if}</li>{:else}<li class="more">Nowhere else fits it.</li>{/each}</ul></details>
        <p class="more" role="status">{addMsg}{#if addMsg && drafted} <a href={withQ(pathOf(), { cv: 'impact' })}>Preview the impact</a> plans it.{/if}</p>{/if}
      {#if sel.href}<div class="actions"><a class="btn" href={sel.href}>{sel.kind === 'composite' ? 'Create an offering' : sel.key.startsWith('st:') ? `Start from ${sel.t}` : `Open ${sel.t}`}</a></div>{/if}
    {:else}<div class="cv-ins-h"><h2 id="cvs-h" class="h4" tabindex="-1">Map summary</h2></div>
      <dl class="kv"><dt>environments</dt><dd>{map ? map.rungs.length : 'unknown'}</dd><dt>ladders</dt><dd>{map ? map.ladders.length : 'unknown'}</dd><dt>gates</dt><dd>{map ? map.gates.length : 'unknown'}</dd><dt>offerings</dt><dd>{cat ? cat.offTotal : 'unknown'}</dd><dt>refusals</dt><dd>{errs.length ? errs.map((e) => e.code).join(', ') : plan ? 'none' : 'not checked'}</dd></dl>
      <p class="more">Select a tile to see what it holds.</p>
    {/if}
  </aside>
</div>
<AgentLine tools={['pacto_block_list', 'pacto_block_plan', 'pacto_block_publish']} note="the same builder over MCP; publishing needs the authoring scope" />
<p class="more bk-how">How it works: <a href="#/build/registry">where your platform lives, from GitOps to OCIOps</a> · <a href="#/welcome">everything Pacto found</a></p>
