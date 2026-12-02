<script lang="ts">
  // The mockup's viewBuild() and cvInner() (#600, M10b): Your platform, the metro builder. Stations are environments and
  // lines are ladders, drawn from the environments read with the gates on each step; the palette holds the gate types the
  // ladders use, the recipes and the catalog's offerings; the golden paths shelf sits under the map. Code mode shows the
  // map as declarations, and Preview the impact plans it through POST /api/block/plan; Publish sends the reviewed plan to
  // POST /api/block/publish. A kind the kernel does not plan yet answers its refusal, shown as it comes.
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import MetroCore from '../delivery/MetroCore.svelte';
  import AgentLine from './AgentLine.svelte';
  import SelfBanner from './SelfBanner.svelte';
  import { plural, withQ, pathOf } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { mFocus, mFHref } from '../delivery/delivery.ts';
  import { api, type BlockPlan } from '../../../lib/api.ts';
  import { mapYaml, refusalOf, cfHref, STARTER, type PlatformMap } from '../../data/api/arrives.ts';
  import type { Catalog } from '../../data/api/offerings.ts';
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
  const offered = $derived((cat?.offerings ?? []).filter((o) => o.prov === 'declared'));
  const found = $derived((cat?.offerings ?? []).filter((o) => o.prov === 'inferred'));
  const golden = $derived(cat?.golden ?? []);
  // the starter catalog's offerings your catalog does not publish yet
  const starters = $derived(STARTER.filter((x) => x.kind === 'offering' && !offered.some((o) => o.n === x.name)));
  const built = $derived(map ? map.rungs.length + map.ladders.length + map.gates.length + offered.length + golden.filter((g) => g.prov === 'declared').length : null);
  const foundN = $derived(cat ? found.length + golden.filter((g) => g.prov === 'inferred').length : null);
  const n = $derived(built == null ? 'blocks unknown' : `${built} built · ${foundN ?? 'unknown'} found`);

  // a palette tile selected: the inspector shows it (on a narrow screen it slides over the map)
  type Sel = { key: string; t: string; kind: string; src: string; href?: string };
  let sel = $state<Sel | null>(null);
  const pick = (s: Sel) => (sel = sel?.key === s.key ? null : s);

  const yaml = $derived(map ? mapYaml(map) : '');
  let draft = $state<string | null>(null);
  const src = $derived(draft ?? yaml);
  // the plan of the map draft, and its publish
  let plan = $state<BlockPlan | null>(null);
  let refused = $state<{ code: string; message: string } | null>(null);
  let busy = $state(false);
  let published = $state('');
  async function preview() {
    busy = true; refused = null; plan = null; published = '';
    try {
      plan = await api.blockPlan({ kind: 'ladder', name: 'platform-map', start: { scratch: {} }, values: { declarations: src } });
    } catch (e) {
      refused = refusalOf(e);
    } finally { busy = false; }
  }
  async function publish() {
    if (!plan?.intentDigest) return;
    busy = true;
    try {
      const r = await api.blockPublish({ kind: 'ladder', name: 'platform-map', intentDigest: plan.intentDigest, start: { scratch: {} }, values: { declarations: src } });
      published = r.ref;
    } catch (e) {
      refused = refusalOf(e);
    } finally { busy = false; }
  }
  $effect(() => { if (impact && map && !plan && !refused && !busy) void preview(); });
  const errs = $derived([...(refused ? [refused] : []), ...(plan?.refusals ?? []).map((r) => ({ code: r.code, message: r.message }))]);

  const ladIn = (r: Rung) => map?.ladders.filter((l) => l.path.includes(r.id)) ?? [];
  const gatesAt = (l: Ladder, a: string, b: string) => l.gates[`${a}>${b}`] ?? [];
  const spec = promptOf({ kind: 'platform', name: 'your platform', goal: 'Build the platform map with me: environments, ladders and their gates', cmd: 'pacto block plan ladder/platform-map', mcp: 'pacto_block_plan',
    steps: ['Read the environments and ladders with pacto_delivery_environments.', 'Plan the change with pacto_block_plan and fix every refusal code.', 'Preview the impact; a person publishes.'] });
  const NEW: [string, string][] = [['environment', '#/build/new?goal=environment&step=1'], ['ladder', '#/build/environments?step=2'], ['offering', '#/build/new?goal=offer&step=1'], ['golden path', '#/build/new?goal=golden-path&step=1'], ['gate', '#/build/new?goal=gate&step=1']];
</script>

<PageHeader title="Your platform" {n}>
  {#snippet actions()}<span class="seg vc-switch" role="group" aria-label="Builder view, Alt+C switches" title="Alt+C switches"><button type="button" data-vc="visual" aria-pressed={!code} onclick={() => go({ mode: '' })}>Visual</button><button type="button" data-vc="code" aria-pressed={code} onclick={() => go({ mode: 'code' })}><span aria-hidden="true">{'{ }'}</span> Code</button></span><AgentPrompt {spec} />{/snippet}
</PageHeader>
<p class="purpose">Where platform engineers create and arrange every kind: offerings, golden paths, environments, ladders and gates. Stations are environments, lines are ladders; drag an offering onto a station to make it available there.</p>
<SelfBanner />
<div class="cvb" class:open={!!sel} id="cvb">
  <aside class="cv-pal" aria-labelledby="cvp-h"><h2 id="cvp-h" class="h4">Blocks</h2><p class="more">Select a block to see where it is used and what it holds.</p>
    <details class="cvp-d" open><summary class="cvp-g">Gates <span class="more">{map ? map.gates.length : 'unknown'}</span></summary><p class="more">Drag onto a line: it holds changes on the way into that environment.</p>
      <ul class="cvp-l">{#each map?.gates ?? [] as g (g.type)}<li><button type="button" class="cv-pi cv-gate" data-gtile={g.type} aria-pressed={sel?.key === 'gate:' + g.type} title={g.label} onclick={() => pick({ key: 'gate:' + g.type, t: g.type, kind: 'gate', src: `${g.label} · on ${plural(g.steps, 'promotion step')}` })}><span class="cv-pin">◆ {g.type}</span><span class="more">{g.label}</span></button></li>{/each}<li><a class="btn sm" href="#/build/new?goal=gate&step=1">+ New gate</a></li></ul></details>
    <details class="cvp-d" open><summary class="cvp-g">Recipes</summary><ul class="cvp-l">{#each RECIPES as [id, t, g, needs] (id)}<li><button type="button" class="cv-pi cv-rec" data-cvadd="recipe:{id}" aria-pressed={sel?.key === 'recipe:' + id} title="{g}: {needs.length} slots" onclick={() => pick({ key: 'recipe:' + id, t, kind: 'composite', src: `${g}: ${needs.join(', ')}`, href: '#/build/new?goal=offer&step=1' })}><span class="cv-pin">{t}</span></button></li>{/each}</ul></details>
    {#each [['offerings', 'Offerings', offered], ['found', 'Found, not accepted', found]] as const as [k, l, items] (k)}{#if items.length}<details class="cvp-d" open={k === 'offerings'}><summary class="cvp-g">{l} <span class="more">{items.length}</span></summary><ul class="cvp-l">{#each items as o (o.key)}<li><button type="button" class="cv-pi" data-cvadd="off:{o.n}" aria-pressed={sel?.key === 'off:' + o.key} title={o.src || o.n} onclick={() => pick({ key: 'off:' + o.key, t: o.n, kind: 'offering', src: o.prov === 'inferred' ? `found, not accepted${o.src ? ': ' + o.src : ''}` : `published by ${o.pub || 'your platform team'}`, href: '#/offerings/' + encodeURIComponent(o.key) })}><span class="cv-pin">{o.n}</span>{#if o.prov === 'inferred'}<span class="cv-dr tag dash">inferred</span>{/if}</button></li>{/each}</ul></details>{/if}{/each}
    {#if starters.length}<details class="cvp-d"><summary class="cvp-g">Starter catalog <span class="more">{starters.length}</span></summary><ul class="cvp-l">{#each starters as x (x.name)}<li><button type="button" class="cv-pi" data-cvadd="st:{x.name}" aria-pressed={sel?.key === 'st:' + x.name} title="{x.name} {x.version}, in the starter catalog Pacto ships" onclick={() => pick({ key: 'st:' + x.name, t: x.name, kind: 'offering', src: `in the starter catalog Pacto ships, version ${x.version}; planning it copies the catalog into your registry`, href: cfHref('offer', 1) + '&use=' + encodeURIComponent(x.name) })}><span class="cv-pin">{x.name}</span></button></li>{/each}</ul></details>{/if}
    {#if !cat}<p class="more">Pacto could not read the catalog: its offerings are unknown, not none.</p>{/if}
  </aside>
  {#if code}
    <section class="cv-main cv-codem" aria-labelledby="cvc-h"><h2 id="cvc-h" class="h4">Draft declarations <span class="more">edit them here; the map follows</span></h2>
      <div class="cv-ed"><textarea id="cv-src" spellcheck="false" autocomplete="off" aria-label="Platform map declarations, YAML" aria-describedby="cv-errs" value={src} oninput={(e) => { draft = (e.currentTarget as HTMLTextAreaElement).value; plan = null; refused = null; }}></textarea></div>
      <ul id="cv-errs" class="cv-errs" aria-live="polite">{#each errs as e (e.code + e.message)}<li><span class="g g-err" aria-hidden="true">✕</span> <b class="mono">{e.code}</b> {e.message}</li>{:else}{#if plan}<li class="ok"><span class="g g-ok" aria-hidden="true">✓</span> Valid</li>{:else}<li class="more">Not checked yet: Preview the impact plans it.</li>{/if}{/each}</ul>
      <p><button type="button" class="btn sm" disabled={busy || !map} onclick={preview}>Check the draft</button></p>
    </section>
  {:else}
    <section class="cv-main" aria-labelledby="cvd-h"><div class="mt-top"><h2 id="cvd-h" class="visually-hidden">Platform map</h2><nav class="mt-new" aria-label="Create a block from scratch"><span class="more">New:</span>{#each NEW as [w, h], i (w)}{#if i}<span aria-hidden="true">·</span>{/if}<a href={h}><span class="visually-hidden">New </span>{w}</a>{/each}</nav><span class="seg" role="group" aria-label="Show as"><button type="button" data-mlist="" aria-pressed={!list} onclick={() => go({ list: '' })}>Map</button><button type="button" data-mlist="1" aria-pressed={list} onclick={() => go({ list: '1' })}>List</button></span></div>
      {#if !map}<p class="more">Pacto could not read the environments: the map is unknown, not empty.</p>
      {:else if list}
        <ul class="rows">{#each map.rungs as r (r.id)}<li><a class="t1" href={mFHref('env:' + r.id)}>{r.name}</a><span class="s">environment · {plural(ladIn(r).length, 'ladder')}</span></li>{/each}{#each map.ladders as l (l.id)}<li><a class="t1" href={mFHref('ladder:' + l.id)}>{l.name}</a><span class="s">ladder · {l.path.join(' → ')}</span></li>{/each}{#each map.gates as g (g.type)}<li><span class="t1">{g.type}</span><span class="s">gate · {g.label}</span></li>{/each}{#each offered as o (o.key)}<li><a class="t1" href="#/offerings/{encodeURIComponent(o.key)}">{o.n}</a><span class="s">offering</span></li>{/each}</ul>
      {:else if !map.rungs.length}<p class="more">No environment declares a Stage yet: create one with New environment.</p>
      {:else}
        {#snippet station(r: Rung, ls: Ladder[])}<button type="button" class="mt-sb" data-mst={r.id}><b>{r.name}</b><span class="more">{plural(r.envs.length, 'target')} · {plural(ls.length, 'ladder')}</span></button>{/snippet}
        {#snippet marker(l: Ladder, k: number, a: string, b: string, pos: string, first: boolean, mseg: string)}{@const gs = gatesAt(l, a, b)}{#if gs.length}<button type="button" class="mt-gate l{k % 6}" data-mgate="{l.id}:{a}>{b}" data-mseg={mseg} style={pos} title="{l.name}: {gs.map((g) => g.type).join(', ')}"><span aria-hidden="true">◆{gs.length > 1 ? gs.length : ''}</span><span class="visually-hidden">Gates on {l.name}, {a} to {b}: {gs.map((g) => g.label).join(', ')}</span></button>{/if}{/snippet}
        {#snippet card(f: NonNullable<typeof F>)}{@const r = f.env ? map!.rungs.find((x) => x.id === f.env) : null}{@const l = f.ladder ? map!.ladders.find((x) => x.id === f.ladder) : null}
          <h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">{r?.name ?? l?.name ?? f.raw}</h3>
          {#if r}<dl class="kv"><dt>ladders</dt><dd>{ladIn(r).map((x) => x.name).join(', ') || 'none'}</dd><dt>targets</dt><dd>{r.envs.length}</dd><dt>offerings available</dt><dd>unknown: availability per environment arrives with environments as blocks</dd></dl><p><a class="btn sm" href="#/delivery?focus=env:{encodeURIComponent(r.id)}">Open in Delivery</a></p>
          {:else if l}<dl class="kv"><dt>stations</dt><dd>{l.path.join(' → ')}</dd><dt>gates</dt><dd>{Object.values(l.gates).flat().map((g) => g.type).join(', ') || 'none'}</dd><dt>services</dt><dd>{l.services}</dd></dl><p><a class="btn sm" href="#/build/environments">Edit in Environments</a></p>{/if}{/snippet}
        <MetroCore G={{ rungs: map.rungs, lads: map.ladders }} {F} mode="edit" root="Platform" {station} {marker} {card} listMeta={(r, ls) => `${plural(r.envs.length, 'target')} · ${ls.map((l) => l.name).join(', ') || 'no ladder'}`} />
        <details class="mp-shelf" open><summary><b>Golden paths</b> <span class="more">{golden.length} · bundle offerings for new services</span></summary><ul class="mp-gps">{#each golden as g (g.key)}<li class="mp-gp" class:inf={g.prov === 'inferred'}><span class="mp-gph"><a class="mp-gpn" href="#/golden-paths/{encodeURIComponent(g.key)}"><b>{g.n}</b></a>{#if g.prov === 'inferred'} <span class="tag dash">inferred</span>{/if}</span></li>{:else}<li class="more">{cat ? 'No golden path is published yet.' : 'Golden paths unknown: Pacto could not read the catalog.'}</li>{/each}</ul></details>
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
      <p class="more">{sel.src}</p>{#if sel.kind === 'offering' || sel.kind === 'composite'}<p class="more">Where it is available per environment is unknown: availability arrives with environments as blocks.</p>{/if}
      {#if sel.href}<div class="actions"><a class="btn" href={sel.href}>{sel.kind === 'composite' ? 'Create an offering' : sel.key.startsWith('st:') ? `Start from ${sel.t}` : `Open ${sel.t}`}</a></div>{/if}
    {:else}<div class="cv-ins-h"><h2 id="cvs-h" class="h4" tabindex="-1">Map summary</h2></div>
      <dl class="kv"><dt>environments</dt><dd>{map ? map.rungs.length : 'unknown'}</dd><dt>ladders</dt><dd>{map ? map.ladders.length : 'unknown'}</dd><dt>gates</dt><dd>{map ? map.gates.length : 'unknown'}</dd><dt>offerings</dt><dd>{cat ? offered.length : 'unknown'}</dd><dt>refusals</dt><dd>{errs.length ? errs.map((e) => e.code).join(', ') : plan ? 'none' : 'not checked'}</dd></dl>
      <p class="more">Select a tile to see what it holds.</p>
    {/if}
  </aside>
</div>
<AgentLine tools={['pacto_block_list', 'pacto_block_plan', 'pacto_block_publish']} note="the same builder over MCP; publishing needs the authoring scope" />
<p class="more bk-how">How it works: <a href="#/build/registry">where your platform lives, from GitOps to OCIOps</a> · <a href="#/welcome">everything Pacto found</a></p>
