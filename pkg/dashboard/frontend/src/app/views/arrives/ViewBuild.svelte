<script lang="ts">
  import { refusalOf } from '../../data/errors.ts';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  // The mockup's viewBuild() and cvInner() (#600, M10b): Your platform, the metro builder. Stations are environments and
  // lines are ladders, drawn from the environments read with the gates on each step; the palette holds the gate types the
  // ladders use, the recipes and the catalog's offerings; the golden paths shelf sits under the map. Code mode shows the
  // map as declarations, and Preview the impact plans it through POST /api/block/plan; Publish sends the reviewed plan to
  // POST /api/block/publish. A kind the kernel does not plan yet answers its refusal, shown as it comes.
  import { untrack } from 'svelte';
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import MetroCore from '../delivery/MetroCore.svelte';
  import { ladderScene } from '../../iso/scenes.ts';
  import AgentLine from './AgentLine.svelte';
  import CreateMenu from './CreateMenu.svelte';
  import HlYaml from './HlYaml.svelte';
  import { fcSize } from './arrives.ts';
  import SelfBanner from './SelfBanner.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import type { DelItem } from '../../kit/del.ts';
  import AuditSection from '../../kit/AuditSection.svelte';
  import { toast } from '../../ui.svelte.ts';
  import { plural, withQ, pathOf } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { mFocus, mFHref, mUp, ladRule } from '../delivery/delivery.ts';
  import { api, type BlockPlan } from '../../../lib/api.ts';
  import { mapYaml, ladderChange, cfHref, STARTER, STARTER_SRC, gateWords, edLoad, edSave, edNewLadder, edAddGate, edDropGate, edTryPath, edGraph, edDiff, slugName, readClusterNames, readBundles, type Bundle, type EdDraft, type PlatformMap } from '../../data/api/arrives.ts';
  import type { Catalog } from '../../data/api/offerings.ts';
  import type { Ladder, Rung } from '../../data/api/delivery.ts';
  import type { Route } from '../../router.ts';

  let { route, map = null, cat = null, ints = null }: { route: Route; map?: PlatformMap; cat?: Catalog | null; ints?: { name: string; usedFor: string[] }[] | null } = $props();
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
  // where each offering is available comes from its detail (catalogWithFacts), read only when the catalog's one page holds
  // every offering: past it, what an environment offers is unknown
  const whole = $derived(!!cat && cat.offTotal <= offered.length);
  const found = $derived((cat?.offerings ?? []).filter((o) => o.prov === 'inferred'));
  const golden = $derived(cat?.golden ?? []);
  // the starter catalog's offerings your catalog does not publish yet
  // (vcluster is an environment kind, offered from New environment, never dropped on a station: the mockup's palette)
  const starters = $derived(STARTER.filter((x) => x.kind === 'offering' && x.name !== 'vcluster' && !offered.some((o) => o.n === x.name)));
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
    const x = $state.snapshot(d) as EdDraft; x.ladders.find((y) => y.id === lid)!.path = p; d = x; edSave(x); ladErr = ''; flow.reset();
  };
  // gates onto a line: drag a gate from the palette onto a line, or click the line and pick one under + Add gate (the
  // keyboard path); the step's card names what is there, and a second gate of a type is refused (GateAlreadyOnStep)
  let gDrag = $state('');
  let gSel = $state('');
  const attach = (type: string | undefined, lid: string, seg: string) => {
    const l = M?.ladders.find((x) => x.id === lid); if (!type || !l) return;
    const [a, b] = seg.split('>'); const x = $state.snapshot(d) as EdDraft; const bad = edAddGate(x, gatesAt(l, a, b), lid, seg, type);
    if (bad) ladErr = `${bad[0]} ${bad[1]}`; else { d = x; edSave(x); ladErr = ''; gSel = ''; flow.reset(); }
    // the step's card opens either way: it names what is on the step now, or the refusal at its + Add gate
    if (location.hash !== mFHref(`env:${b}/gate:${lid}:${seg}`)) location.hash = mFHref(`env:${b}/gate:${lid}:${seg}`);
  };
  // Remove on the step card takes a gate off the step in the draft (#600 M13c2); Preview the impact plans the platform map
  // without it, and the gate panel on Delivery deletes the gate block once no step names it
  const detach = (type: string, lid: string, seg: string) => {
    const x = $state.snapshot(d) as EdDraft; const bad = edDropGate(x, lid, seg, type);
    if (bad) ladErr = `${bad[0]} ${bad[1]}`; else { d = x; edSave(x); ladErr = ''; flow.reset(); }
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
  // Code reflects the focused environment or ladder: its name and the line under it are marked (the mockup's cvInner)
  const focNm = $derived(!code || !M ? '' : F?.env ? nmOf(F.env) : F?.ladder ? M.ladders.find((l) => l.id === F.ladder)?.name ?? '' : '');
  const focL = $derived.by(() => { const s = new Set<number>(); if (focNm) src.split('\n').forEach((l, i) => { if (l.trim() === `- name: ${slugName(focNm)}`) { s.add(i); s.add(i + 1); } }); return s; });
  // the plan of the map draft, and the publish of exactly the declarations it planned
  const flow = createBlockFlow(() => { const c = M ? ladderChange(M, d, src) : null; return !c ? { code: 'NotFound', message: 'Pacto could not read the platform map.' } : 'code' in c ? c : [c]; });
  const plan = $derived(flow.plan);
  const busy = $derived(flow.busy);
  const published = $derived(flow.published[0]?.ref ?? '');
  const preview = () => flow.preview();
  // code mode checks as you type, the mockup's live cv-errs: the kernel plans the edited declarations a moment after the last key
  let checkT: ReturnType<typeof setTimeout> | undefined;
  const publish = () => flow.publish();
  $effect(() => { if (impact && map && !flow.plans.length && !flow.refused && !flow.busy) void preview(); });
  const errs = $derived(flow.errs);

  // the offerings available in an environment (the mockup's d.avail): the draft's list, else what the published platform
  // map lists for it, else the declared offerings the catalog reports available there by its label; null when neither
  // knows (no map lists it, and the catalog does not hold every offering or one offering's availability is unknown), so
  // nothing can be added there without dropping what Pacto could not see
  // ponytail: matches availability's environment label to the station's id or name; an aggregate per-environment read
  // when the labels and the Stage environments differ
  const catIn = (r: Rung): string[] | null => (!whole || offered.some((o) => !o.envs || o.envsPartial) ? null : offered.filter((o) => o.envs!.includes(r.id) || o.envs!.includes(r.name)).map((o) => o.n));
  const availIn = (r: Rung): string[] | null => d.avail?.[r.id] ?? map?.avail?.[slugName(r.name)] ?? catIn(r);
  // the mockup's "N offerings" on a station
  const offIn = (r: Rung) => { const a = availIn(r); return a ? plural(a.length, 'offering') : 'offerings unknown'; };
  let addMsg = $state('');
  // the mockup's mDrop(env:<id>): the offering joins that environment's offerings in the draft; Preview the impact plans it
  const addTo = (r: Rung, name: string) => {
    const have = availIn(r); if (!have || have.includes(name)) return;
    const x = $state.snapshot(d) as EdDraft; x.avail = { ...(x.avail ?? {}), [r.id]: [...have, name] }; d = x; edSave(x); flow.reset();
    addMsg = `${name} is available in ${r.name} in this draft.`;
  };
  // the mockup's ✕ refusal on a station: a refusal of the last plan whose path names that environment
  const refusedAt = (r: Rung) => (plan?.refusals ?? []).some((x) => x.path.split(/[.[\]"]+/).some((seg) => seg === r.id || seg === r.name));
  const ladIn = (r: Rung) => map?.ladders.filter((l) => l.path.includes(r.id)) ?? [];
  const gatesAt = (l: Ladder, a: string, b: string) => l.gates[`${a}>${b}`] ?? [];
  // the changes waiting at a step's gates now: what they would hold (the mockup's gateHeldN over the step)
  const heldAt = (l: Ladder, a: string, b: string) => l.held?.[`${a}>${b}`] ?? 0;
  // one gate's share of a step's waiting changes: a holding gate holds them, a clear one none, an unknown verdict is unknown
  const gateHeld = (g: { state: string }, l: Ladder, a: string, b: string): number | 'unknown' => (g.state === 'holding' ? heldAt(l, a, b) : g.state === 'unknown' ? 'unknown' : 0);
  // a gate focus is <ladder>:<from>><to>; the ladder id may itself hold a colon, so the segment is after the last one
  const gateSeg = (g: string) => { const i = g.lastIndexOf(':'); const lid = g.slice(0, i); const [a, b] = g.slice(i + 1).split('>'); return { lid, a, b, l: M?.ladders.find((x) => x.id === lid) }; };
  // the steps a gate type guards, over every ladder
  // what a gate would hold now, over every step it guards; unknown when one of its verdicts there is
  const gbHeld = (type: string): number | 'unknown' => { let n = 0; for (const l of map?.ladders ?? []) for (const [k, gs] of Object.entries(l.gates)) { const g = gs.find((x) => x.type === type); if (!g) continue; const [a, b] = k.split('>'); const h = gateHeld(g, l, a, b); if (h === 'unknown') return h; n += h; } return n; };
  const gateUses = (type: string) => (map?.ladders ?? []).flatMap((l) => l.path.slice(1).map((b, i) => ({ key: `${l.id}:${l.path[i]}>${b}`, lid: l.id, name: l.name, a: l.path[i], b })).filter((u) => gatesAt(l, u.a, u.b).some((g) => g.type === type)));
  // the mockup's mList(): every block on one list with its kind and what it gives, a found one tagged and opened in its
  // create flow; Find a block filters it and keeps the words in ?lq= (replaceState: typing re-routes nothing)
  type Blk = { n: string; gt: string; gives: string; h: string; found?: boolean };
  // the mockup's platformBlocks(): its groups and words. The environments are one block (the map they promote through),
  // a gate is named by what it asks where the mockup names it, and the integrations are what Pacto detected running.
  const GATE_N: Record<string, string> = { impact: 'Production gate', readiness: 'Readiness minimum', person: 'Who approves what' };
  const blocks = $derived<Blk[]>(map ? [
    { n: 'Environments', gt: 'Environments', gives: `your environments, in promotion order: ${map.ladders.map((l) => `${l.name}: ${l.path.map(nmOf).join(" → ")}`).join("; ") || "no ladder yet"}`, h: '#/build/environments' },
    { n: 'Temporary environments', gt: 'Environments', gives: 'per pull request environments that expire on their own', h: '#/build/environments' },
    ...(cat?.offerings ?? []).map((o) => (o.prov === 'inferred' ? { n: o.n, gt: 'Offerings', gives: o.src || 'found running; not offered yet', h: cfHref('offer', 2) + '&use=' + encodeURIComponent(o.n), found: true } : { n: o.n, gt: 'Offerings', gives: o.src || `published by ${o.pub || 'your platform team'}`, h: '#/offerings/' + encodeURIComponent(o.n) })),
    ...golden.map((g) => ({ n: g.n, gt: 'Golden paths', gives: g.prov === 'inferred' ? `found in ${g.pub || 'a catalog'}` : 'a template new services start from', h: g.prov === 'inferred' && g.acceptable ? cfHref('golden-path', 2) + '&use=' + encodeURIComponent(g.n) : '#/golden-paths/' + encodeURIComponent(g.n), found: g.prov === 'inferred' })),
    ...map.gates.map((g) => ({ n: GATE_N[g.type] ?? g.type, gt: 'Gates and policies', gives: `${g.label !== g.type ? g.label + ' · ' : ''}holds changes on ${plural(g.steps, 'promotion step')}`, h: mFHref('gb:' + g.type) })),
    // the named reasons a gate refuses, each with its fix: the refusal codes the Stages' gates answer
    { n: 'Refusal catalog', gt: 'Gates and policies', gives: 'named reasons a gate refuses, with the fix for each', h: '#/delivery/stages' },
    { n: 'Read-only scope', gt: 'Agent access', gives: 'agents read the contract map, impact and checks', h: '#/build/new?goal=agent&step=1' },
    { n: 'Authoring scope', gt: 'Agent access', gives: 'agents draft contracts and build blocks; people approve and sign', h: '#/build/new?goal=agent&step=1' },
    ...(ints ?? []).map((x) => ({ n: x.name, gt: 'Integrations', gives: x.usedFor.join(', ') || 'detected at install', h: '#/sources' })),
  ] : []);
  let lq = $state(untrack(() => route.query.get('lq') ?? ''));
  const listed = $derived(blocks.filter((b) => !lq.trim() || `${b.n} ${b.gt} ${b.gives}`.toLowerCase().includes(lq.trim().toLowerCase())));
  const spec = promptOf({ kind: 'platform', name: 'your platform', goal: 'Build the platform map with me: environments, ladders and their gates', cmd: 'pacto block plan ladder/platform-map', mcp: 'pacto_block_plan',
    steps: ['Read the environments and ladders with pacto_delivery_environments.', 'Plan the change with pacto_block_plan and fix every refusal code.', 'Preview the impact; a person publishes.'] });
  // The kernel's delete, retire and remove for what the map draws (the mockup's mDelItems): each plans the ladder
  // document of the draft with the change made, through the same dialog every page's delete opens
  let dm = $state<ReturnType<typeof DelMenu>>();
  const planOf = (fn: (x: EdDraft) => void) => { if (!map) return undefined; const x = $state.snapshot(d) as EdDraft; fn(x); const g = edGraph(map, x); const c = ladderChange(g, x, mapYaml(g, x)); return 'code' in c ? undefined : c; };
  // the same, for a change to what the read gives the graph (a gate the Stages hold): the graph is edited, not the draft
  const planG = (fn: (g: NonNullable<typeof M>) => void) => { if (!map) return undefined; const x = $state.snapshot(d) as EdDraft; const g = structuredClone($state.snapshot(edGraph(map, x))) as NonNullable<typeof M>; fn(g); const c = ladderChange(g, x, mapYaml(g, x)); return 'code' in c ? undefined : c; };
  const offLadders = (x: EdDraft, id: string) => x.ladders.forEach((l) => (l.path = l.path.filter((p) => p !== id)));
  const ladsOf = (id: string) => M?.ladders.filter((l) => l.path.includes(id)) ?? [];
  const envDel = (r: Rung, retire: boolean): DelItem => retire
    ? { key: 'retire-station:' + r.id, label: 'Retire environment', verb: 'Retire', kind: 'environment', name: r.name, uses: ['nothing new promotes into it', 'what already runs there keeps running'], usesLabel: 'Impact', change: planOf((x) => offLadders(x, r.id)) }
    : { key: 'station:' + r.id, label: 'Delete environment', verb: 'Delete', kind: 'environment', name: r.name, uses: [...ladsOf(r.id).map((l) => `ladder ${l.name}`), ...((availIn(r) ?? []).length ? [`${plural(availIn(r)!.length, 'offering')} available here`] : [])], usesLabel: 'What uses it',
      change: planOf((x) => { offLadders(x, r.id); x.envs = x.envs.filter((e) => e.id !== r.id); }) };
  // Delete on a focused station, a zoomed environment or the offering zoomed in it opens that deletion (the mockup's
  // levels 0, 1 and 2); a key typed in a field or a dialog is the field's own
  const delKey = (e: KeyboardEvent) => {
    const t = e.target as Element;
    if (e.key !== 'Delete' || code || t.closest?.('input, textarea, select, [contenteditable], [role=dialog]')) return;
    const onSt = t.closest?.<HTMLElement>('#cvb [data-mst]')?.dataset.mst;
    const r = M?.rungs.find((x) => x.id === (onSt ?? F?.env)); if (!r) return;
    const off = !onSt && F?.b?.startsWith('offering:') ? F.b.slice(9) : '';
    e.preventDefault(); dm?.open(off ? availDel(r, off) : envDel(r, false));
  };
  const availDel = (r: Rung, n: string): DelItem => ({ key: `avail:${r.id}:${n}`, label: `Remove from ${r.name}`, verb: 'Remove', kind: 'offering', name: n, uses: [], usesLabel: 'Impact',
    change: planOf((x) => { x.avail = { ...(x.avail ?? {}), [r.id]: (availIn(r) ?? []).filter((o) => o !== n) }; }) });
  // Retire ladder: the kernel's retire of that ladder; services keep promoting until they get another ladder
  // Retire ladder (the mockup's retire-ladder): the platform map without the rule that assigns services to it, so no new
  // service follows it; dialogs name a ladder as the platform map does (its slug: "test → prod" is test-prod)
  const ladRetire = (l: Ladder): DelItem => ({ key: 'retire-ladder:' + l.id, label: 'Retire ladder', verb: 'Retire', kind: 'ladder', name: slugName(l.name), uses: ['no service is assigned to it any more', 'promotions already on it finish'], usesLabel: 'Impact', change: planOf((x) => { const y = x.ladders.find((z) => z.id === l.id); if (y) delete y.rule; }) });
  const ladDel = (l: Ladder): DelItem => ({ key: 'mladder:' + l.id, label: 'Delete ladder', verb: 'Delete', kind: 'ladder', name: slugName(l.name), uses: l.services ? [`${plural(l.services, 'service')} follow it`] : [], usesLabel: 'Services that follow it', change: { kind: 'ladder', name: slugName(l.name), action: 'delete' } });
  // ponytail: the kernel's ladder delete, refused with LadderInUse while it cannot tell which services follow the ladder; the
  // map-document delete (dropping it from platform-map) returns once that in-use rule reads the assignments
  // Remove gate from this step (the mockup's gateon:<ladder>:<step>:<gate>): the dialog previews the platform map planned
  // without it
  const gateOffDel = (l: Ladder, a: string, b: string, type: string): DelItem => ({ key: `gateon:${l.id}:${a}>${b}:${type}`, label: 'Remove gate from this step', verb: 'Remove', kind: 'gate', name: `${type} on ${l.name} ${nmOf(a)} → ${nmOf(b)}`, uses: [`changes from ${nmOf(a)} to ${nmOf(b)} stop waiting for ${type}`], usesLabel: 'Impact',
    change: planG((g) => { const x = g.ladders.find((y) => y.id === l.id); if (x) x.gates = { ...x.gates, [`${a}>${b}`]: (x.gates[`${a}>${b}`] ?? []).filter((y) => y.type !== type) }; }),
    // confirmed, the gate leaves the step in the draft (edDropGate): the map is planned and published without it with the rest of the draft
    act: async () => { detach(type, l.id, `${a}>${b}`); return ladErr || `${type} leaves ${nmOf(a)} → ${nmOf(b)} in the draft`; } });
  // Delete a gate (the mockup's gateblock:<gate>): the kernel's delete of the gate block, refused with BlockInUse while a
  // ladder step of the platform map holds it
  const gateDel = (type: string): DelItem => ({ key: 'gateblock:' + type, label: 'Delete gate', verb: 'Delete', kind: 'gate', name: type, uses: gateUses(type).map((u) => `on the way into ${nmOf(u.b)} in ladder ${u.name}`), usesLabel: 'Where it is used',
    change: { kind: 'policy', name: type, action: 'delete' } });
  // Placements (the mockup's placementPanel): where an environment runs, one placement per cluster. Add plans the
  // placement through the kernel (pacto block plan placement/<env>-<cluster>) and publishes it, a person signing where
  // the kind needs one; Remove plans its delete through the shared dialog
  let clusters = $state<string[] | null>(null);
  $effect(() => { if (F?.env && clusters === null) void readClusterNames().then((c) => (clusters = c)); });
  let plcIn = $state('');
  let plcMsg = $state('');
  const plcName = (env: string, c: string) => slugName(`${env}-${c.split('/')[0]}`);
  const plcDel = (env: string, t: string): DelItem => ({ key: `plc:${env}:${t}`, label: 'Remove this placement', verb: 'Remove', kind: 'placement', name: t, uses: [`services in ${env} keep running on its other targets`], usesLabel: 'Impact', change: { kind: 'placement', name: plcName(env, t), action: 'delete' } });
  async function plcAdd(env: string, c: string) {
    if (!c) return;
    try {
      const ch = { kind: 'placement', name: plcName(env, c), values: { environment: slugName(env), target: { cluster: c, namespace: slugName(env) } } };
      const p = await api.blockPlan(ch);
      const r = p.refusals?.[0];
      if (r || !p.intentDigest) { plcMsg = r ? `${r.code} ${r.message}` : 'Not planned: Pacto answered no intent to publish.'; return; }
      const out = await api.blockPublish({ ...ch, intentDigest: p.intentDigest });
      plcMsg = ''; toast(`Placement added: ${out.draft ? 'requested, waits for a person to sign' : 'the definition stays the same'} · ${out.ref}`);
    } catch (e) { const r = refusalOf(e); plcMsg = `${r.code} ${r.message}`; }
  }
  // what each declared golden path bundles (the mockup's d.gp), read once per path; Remove plans its next version
  // without that dependency (the mockup's bundle:<path>:<offering>)
  let bundles = $state<Record<string, Bundle[] | null | undefined>>({});
  $effect(() => { for (const g of golden) if (g.prov === 'declared' && !(g.key in untrack(() => bundles))) { bundles[g.key] = undefined; void readBundles(g.key).then((b) => (bundles[g.key] = b)); } });
  const bundleDel = (gp: string, b: Bundle): DelItem => ({ key: `bundle:${gp}:${b.offering}`, label: `Remove from ${gp}`, verb: 'Remove', kind: 'offering', name: b.offering, uses: ['new services from this golden path no longer request it'], usesLabel: 'Impact',
    change: { kind: 'golden-path', name: gp, edit: { [`dependencies.${b.dep}`]: null } } });
  const shut = (e: Event) => (e.currentTarget as HTMLElement).closest('details')?.removeAttribute('open');
  // Rename: the name field of the environment's or the ladder's card; a name no document takes or one already used is
  // refused at the field, never written into the draft
  let renErr = $state('');
  const SLUG = /^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$/;
  // Rename (the mockup's data-mren-open) puts the cursor in the card's Name field; the new name enters the draft on change
  const focusName = (id: string) => { const i = document.querySelector<HTMLInputElement>(`.mt-card [data-mren="${CSS.escape(id)}"]`); i?.focus(); i?.select(); };
  const renameOpen = (focus: string) => { location.hash = mFHref(focus); setTimeout(() => document.querySelector<HTMLInputElement>('.mt-card [data-mren]')?.focus(), 400); };
  const rename = (what: 'env' | 'ladder', id: string) => {
    const v = (document.querySelector<HTMLInputElement>(`.mt-card [data-mren="${CSS.escape(id)}"]`)?.value ?? '').trim();
    const x = $state.snapshot(d) as EdDraft; const list: { id: string; name: string }[] = what === 'env' ? x.envs : x.ladders;
    if (!SLUG.test(v)) { renErr = `NameInvalid ${v || 'An empty name'} is no name: lowercase letters, digits and dashes, at most 63.`; return; }
    if (list.some((e) => e.id !== id && e.name === v)) { renErr = `NameTaken ${v} is already the name of another ${what === 'env' ? 'environment' : 'ladder'}.`; return; }
    const it = list.find((e) => e.id === id); if (!it) return;
    it.name = v; d = x; edSave(x); renErr = ''; flow.reset();
  };
  const NEW: [string, string][] = [['environment', '#/build/new?goal=environment&step=1'], ['ladder', '#/build/environments?step=2'], ['offering', '#/build/new?goal=offer&step=1'], ['golden path', '#/build/new?goal=golden-path&step=1'], ['gate', '#/build/new?goal=gate&step=1']];
</script>

<PageHeader title="Your platform" {n}>
  {#snippet actions()}<CreateMenu /><span class="seg vc-switch" role="group" aria-label="Builder view, Alt+C switches" title="Alt+C switches"><button type="button" data-vc="visual" aria-pressed={!code} onclick={() => go({ mode: '' })}>Visual</button><button type="button" data-vc="code" aria-pressed={code} onclick={() => go({ mode: 'code' })}><span aria-hidden="true">{'{ }'}</span> Code</button></span><AgentPrompt {spec} />{/snippet}
</PageHeader>
<p class="purpose">Where platform engineers create and arrange every kind: offerings, golden paths, environments, ladders and gates. Stations are environments, lines are ladders; drag an offering onto a station to make it available there.</p>
<SelfBanner />
<svelte:window onkeydown={delKey} />
<div class="cvb" class:open={!!sel} id="cvb">
  <aside class="cv-pal" aria-labelledby="cvp-h"><h2 id="cvp-h" class="h4">Blocks</h2><p class="more">Select a block to see where it is used and what it holds.</p>
    <details class="cvp-d"><summary class="cvp-g">Gates <span class="more">{map ? map.gates.length : 'unknown'}</span></summary><p class="more">Drag onto a line: it holds changes on the way into that environment.</p>
      <ul class="cvp-l">{#each map?.gates ?? [] as g (g.type)}<li><button type="button" class="cv-pi cv-gate" data-gtile={g.type} draggable="true" ondragstart={(e) => { gDrag = g.type; e.dataTransfer?.setData('text/plain', 'gate:' + g.type); if (e.dataTransfer) e.dataTransfer.effectAllowed = 'copy'; document.querySelector('#cvb .mt-map')?.classList.add('gdrag'); }} ondragend={() => { gDrag = ''; document.querySelectorAll('.gdrag').forEach((x) => x.classList.remove('gdrag')); }} aria-pressed={sel?.key === 'gate:' + g.type} title={gateWords(g)} onclick={() => pick({ key: 'gate:' + g.type, t: g.type, kind: 'gate', src: `${gateWords(g)} On ${plural(g.steps, 'promotion step')}.` })}><span class="cv-pin">◆ {g.type}</span>{#if g.label !== g.type}<span class="more">{g.label}</span>{/if}</button></li>{/each}<li><a class="btn sm" href="#/build/new?goal=gate&step=1">+ New gate</a></li></ul></details>
    <details class="cvp-d" open><summary class="cvp-g">Recipes</summary><ul class="cvp-l">{#each RECIPES as [id, t, g, needs] (id)}<li><button type="button" class="cv-pi cv-rec" data-cvadd="recipe:{id}" aria-pressed={sel?.key === 'recipe:' + id} title="{g}: {plural(needs.length, 'slot')}, filled" onclick={() => pick({ key: 'recipe:' + id, t, kind: 'composite', src: `${g}: ${needs.join(', ')}`, href: '#/build/new?goal=offer&step=1' })}><span class="cv-pin">{t}</span></button></li>{/each}</ul></details>
    {#each [['offerings', 'Offerings', offered], ['found', 'Found, not accepted', found]] as const as [k, l, items] (k)}{#if items.length}<details class="cvp-d" open={k === 'offerings'}><summary class="cvp-g">{l} <span class="more">{k === 'offerings' ? (cat?.offTotal ?? items.length) : items.length}</span></summary><ul class="cvp-l">{#each items as o (o.key)}<li><button type="button" class="cv-pi" data-cvadd="off:{o.n}" aria-pressed={sel?.key === 'off:' + o.key} title={o.src || `no provider declares ${o.n} yet`} onclick={() => pick({ key: 'off:' + o.key, t: o.n, kind: 'offering', src: o.prov === 'inferred' ? `found, not accepted${o.src ? ': ' + o.src : ''}` : `published by ${o.pub || 'your platform team'}`, href: '#/offerings/' + encodeURIComponent(o.n) })}><span class="cv-pin">{o.n}</span>{#if o.prov === 'inferred'}<span class="cv-dr tag dash">inferred</span>{/if}</button></li>{/each}</ul></details>{/if}{/each}
    {#if starters.length}<details class="cvp-d"><summary class="cvp-g">Starter catalog <span class="more">{starters.length}</span></summary><ul class="cvp-l">{#each starters as x (x.name)}<li><button type="button" class="cv-pi" data-cvadd="st:{x.name}" aria-pressed={sel?.key === 'st:' + x.name} title={STARTER_SRC[x.name] ?? `${x.name} ${x.version}, in the starter catalog Pacto ships`} onclick={() => pick({ key: 'st:' + x.name, t: x.name, kind: 'offering', src: `in the starter catalog Pacto ships, version ${x.version}; planning it copies the catalog into your registry`, href: cfHref('offer', 1) + '&use=' + encodeURIComponent(x.name) })}><span class="cv-pin">{x.name}</span></button></li>{/each}</ul></details>{/if}
    {#if !cat}<p class="more">Pacto could not read the catalog: its offerings are unknown, not none.</p>{/if}
  </aside>
  {#if code}
    <section class="cv-main cv-codem" aria-labelledby="cvc-h"><h2 id="cvc-h" class="h4">Draft declarations <span class="more">{focNm && focL.size ? `${focNm} is highlighted; edit anything, the map follows` : 'edit them here; the map follows'}</span></h2>
      <div class="cv-ed"><HlYaml text={src} foc={focL} /><textarea id="cv-src" {@attach fcSize} spellcheck="false" autocomplete="off" aria-label="Platform map declarations, YAML" aria-describedby="cv-errs" value={src} oninput={(e) => { draft = (e.currentTarget as HTMLTextAreaElement).value; fcSize(e.currentTarget as HTMLTextAreaElement); flow.reset(); clearTimeout(checkT); checkT = setTimeout(() => { if (map) void preview(); }, 600); }}></textarea></div>
      <ul id="cv-errs" class="cv-errs" aria-live="polite">{#each errs as e (e.code + e.message)}<li><span class="g g-err" aria-hidden="true">✕</span> <b class="mono">{e.code}</b> {e.message}</li>{:else}{#if plan}<li class="ok"><span class="g g-ok" aria-hidden="true">✓</span> Valid</li>{:else}<li class="more">{busy ? 'Checking…' : 'Not checked yet: edit the declarations or Preview the impact to check them.'}</li>{/if}{/each}</ul>
    </section>
  {:else}
    <section class="cv-main" aria-labelledby="cvd-h"><div class="mt-top"><h2 id="cvd-h" class="visually-hidden">Platform map</h2><nav class="mt-new" aria-label="Create a block from scratch"><span class="more">New:</span>{#each NEW as [w, h], i (w)}{#if i}<span aria-hidden="true">·</span>{/if}<a href={h}><span class="visually-hidden">New&#32;</span>{w}</a>{/each}</nav><span class="seg" role="group" aria-label="Show as"><button type="button" data-mlist="" aria-pressed={!list} onclick={() => go({ list: '' })}>Map</button><button type="button" data-mlist="1" aria-pressed={list} onclick={() => go({ list: '1' })}>List</button></span></div>
      {#if !map}<p class="more">Pacto could not read the environments: the map is unknown, not empty.</p>
      {:else if list}
        <div class="mt-listv"><label class="fld"><span>Find a block</span><input type="search" data-mlq="1" value={lq} autocomplete="off" spellcheck="false" aria-describedby="mlq-n" oninput={(e) => { lq = e.currentTarget.value; history.replaceState(null, '', withQ(pathOf(), { lq })); }}></label><p class="more" id="mlq-n" role="status">{plural(listed.length, 'block')}</p><ul class="rows">{#each listed as b, i (i)}<li><span class="t1"><a href={b.h}>{b.n}</a>{#if b.found} <span class="tag dash">found</span>{/if}</span><span class="r more">{b.gt}</span><span class="s">{b.gives}</span></li>{/each}</ul></div>
      {:else if !map.rungs.length}<p class="more">No environment declares a Stage yet: create one with New environment.</p>
      {:else}
        {#snippet station(r: Rung, ls: Ladder[])}<button type="button" class="mt-sb" data-mst={r.id}><b>{r.name}</b><span class="more">{offIn(r)} · {plural(ls.length, 'ladder')}</span>{#if refusedAt(r)}<span class="mt-rw"><span class="g g-err" aria-hidden="true">✕</span> refusal</span>{/if}</button><details class="ovm mt-ovm"><summary class="icon-btn" aria-label="More for {r.name}">⋯</summary><div class="ovm-l"><button type="button" class="ovm-i" onclick={(e) => { shut(e); renameOpen('env:' + r.id); }}>Rename</button><button type="button" class="ovm-i" onclick={(e) => { shut(e); dm?.open(envDel(r, true)); }}>Retire</button><button type="button" class="ovm-i" onclick={(e) => { shut(e); dm?.open(envDel(r, false)); }}>Delete</button></div></details>{/snippet}
        {#snippet marker(l: Ladder, k: number, a: string, b: string, pos: string, first: boolean, mseg: string)}{@const gs = gatesAt(l, a, b)}{@const txt = `${gs.map((g) => g.type).join(', ')} · would hold ${heldAt(l, a, b)}`}{@const said = `${gs.map((g) => g.label).join(', ')} · would hold ${heldAt(l, a, b)}`}{#if gs.length}<button type="button" class="mt-gate l{k % 6}" data-mgate="{l.id}:{a}>{b}" data-mseg={mseg} data-edge="{a}>{b}" style={pos} onclick={(e) => { e.stopPropagation(); location.hash = mFHref(`env:${b}/gate:${l.id}:${a}>${b}`); }} title="{l.name}: {txt}"><span aria-hidden="true">◆{gs.length > 1 ? gs.length : ''}</span><span class="visually-hidden">Gates on {l.name}, {a} to {b}: {said}</span></button>{/if}<!-- the step chip, one per step: when the ladders' gates on a step do not fit beside the stations, mtPlace folds them into it (chunking) and it opens the step's environment, which lists each ladder's gates. hidden stays a static attribute, so only mtPlace shows it -->{#if first}{@const own = M!.ladders.filter((x) => gatesAt(x, a, b).length)}{@const tg = own.reduce((n, x) => n + gatesAt(x, a, b).length, 0)}{#if tg}<button type="button" hidden class="mt-gate mt-sfold" data-sfold="{a}>{b}" data-mseg={mseg} data-edge="{a}>{b}" style={pos} onclick={(e) => { e.stopPropagation(); location.hash = mFHref(`env:${b}`); }} title="{plural(own.length, 'ladder')}: {plural(tg, 'gate')} from {a} to {b}"><span aria-hidden="true">◆{tg}</span><span class="visually-hidden">{plural(tg, 'gate')} on {plural(own.length, 'ladder')}, {a} to {b}</span></button>{/if}{/if}{/snippet}
        {#snippet card(f: NonNullable<typeof F>)}{@const r = f.env ? map!.rungs.find((x) => x.id === f.env) : null}{@const l = f.ladder ? M!.ladders.find((x) => x.id === f.ladder) : null}{@const gb = f.a.startsWith('gb:') ? map!.gates.find((x) => x.type === f.a.slice(3)) ?? map!.gates.find((x) => x.type === map!.blocks?.[f.a.slice(3)]) : null}{@const gseg = f.gate ? gateSeg(f.gate) : null}
          <section class="mt-card" aria-labelledby="mtc-h"><a class="btn sm mt-close" href={mFHref(mUp(f))} data-mup="1" aria-label="Back to the map">← Map</a>
          {#if gseg}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">Gates on the way into {gseg.b} <span class="more">{gseg.l?.name ?? gseg.lid} · {gseg.a} → {gseg.b}</span></h3>
            <ul class="rows mt-cgates">{#each gseg.l ? gatesAt(gseg.l, gseg.a, gseg.b) : [] as g (g.type)}<li><span class="t1"><a href={mFHref('gb:' + g.type)}>◆ {g.type}</a> <span class="more">{gateWords(g)}</span></span><span class="s"><span class="more">would hold {gateHeld(g, gseg.l!, gseg.a, gseg.b)}</span> <button type="button" class="btn sm" data-gdel="{gseg.lid}|{gseg.a}>{gseg.b}|{g.type}" onclick={() => dm?.open(gateOffDel(gseg.l!, gseg.a, gseg.b, g.type))}>Remove</button></span></li>{:else}<li class="more">No gate yet: changes pass straight through.</li>{/each}</ul>
            {@const here = gseg.l ? gatesAt(gseg.l, gseg.a, gseg.b) : []}{@const other = (map?.gates ?? []).filter((g) => !here.some((x) => x.type === g.type))}{@const key = `${gseg.lid}|${gseg.a}>${gseg.b}`}
            <div class="mt-add"><label class="fld"><span>Add a gate</span><select data-gsel={key} value={gSel || other[0]?.type || (map?.gates ?? [])[0]?.type || ''} onchange={(e) => (gSel = e.currentTarget.value)}>{#each map?.gates ?? [] as g (g.type)}{@const ex = here.some((x) => x.type === g.type)}<option value={g.type}>{g.type}{g.label !== g.type ? ` · ${g.label}` : ''}{ex ? ' (already on this step)' : ''}</option>{/each}</select></label><button type="button" class="btn sm" data-gadd={key} onclick={() => attach(gSel || other[0]?.type || (map?.gates ?? [])[0]?.type, gseg.lid, `${gseg.a}>${gseg.b}`)}>+ Add gate</button><a class="btn sm" href="#/build/new?goal=gate&step=1">Create a gate</a></div>{#if here.length}<p class="more mt-onstep">One gate per type on each step: {here.map((x) => x.type).join(', ')} {here.length === 1 ? 'is' : 'are'} already here.</p>{/if}<p class="mp-ref" role="status" hidden={!ladErr}>{#if ladErr}<span class="g g-err" aria-hidden="true">✕</span> <b class="mono">{ladErr.split(' ')[0]}</b> {ladErr.slice(ladErr.indexOf(' ') + 1)}{/if}</p>{#if drafted}<p class="more">A draft, not published: <a href={withQ(pathOf(), { cv: 'impact' })}>Preview the impact</a> plans it.</p>{/if}
          {:else if gb}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">◆ {gb.type} <span class="more">gate · {gb.label}</span></h3><p>{gateWords(gb)}</p>
            {@const gh = gbHeld(gb.type)}<p class="more">Would hold {gh === 'unknown' ? 'an unknown number of changes' : plural(gh, 'change')} now.</p>
            <h4 class="h4">Where it is used <span class="more">{gateUses(gb.type).length} · the environments whose way in it guards</span></h4><ul class="rows">{#each gateUses(gb.type) as u (u.key)}<li><a class="t1" href={mFHref(`env:${u.b}/gate:${u.lid}:${u.a}>${u.b}`)}>on the way into {nmOf(u.b)} in ladder {u.name}</a></li>{:else}<li class="more">Not on any ladder yet: drag it onto a line.</li>{/each}</ul><div class="actions"><button type="button" class="btn" onclick={() => dm?.open(gateDel(gb.type))}>Delete</button></div>{@render agent()}<AuditSection read objs={[gb.type]} ref="gate/{gb.type}" label={gb.type} fold />
          {:else if r}{@const av = availIn(r)}{@const dr = M!.rungs.find((x) => x.id === r.id) ?? r}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">{dr.name} <span class="more">Environment</span></h3><label class="fld"><span>Name</span><input data-mren={r.id} value={dr.name} autocomplete="off" spellcheck="false" aria-describedby="mren-e" onchange={() => rename('env', r.id)}><small>Lowercase, digits and dashes</small><p class="ferr" id="mren-e" hidden={!renErr}>{#if renErr}<b class="mono">{renErr.split(' ')[0]}</b> {renErr.slice(renErr.indexOf(' ') + 1)}{/if}</p></label>
            <h3 class="h4">Available here <span class="more">{av ? av.length : 'unknown'}</span></h3><ul class="pe-chips">{#each av ?? [] as n2 (n2)}<li class="pe-chip"><a class="apv" href="#/offerings/{encodeURIComponent(n2)}">{n2}</a><button type="button" aria-label="Remove {n2} from {dr.name}" onclick={() => dm?.open(availDel(r, n2))}>×</button></li>{:else}<li class="more">{av ? 'Nothing yet: drag an offering onto the station.' : `Which offerings ${dr.name} has is unknown: no target reports them and no platform map lists them.`}</li>{/each}</ul>
            {@const P = [...offered.map((o) => ({ n: o.n, role: 'offering' })), ...starters.map((x) => ({ n: x.name, role: 'starter catalog' }))].filter((o) => !av?.includes(o.n))}<details class="mp-addto"><summary>Add…</summary><ul class="cv-cl">{#each P as o (o.n)}<li><button type="button" class="apv" aria-disabled={av ? undefined : 'true'} onclick={() => (av ? addTo(r, o.n) : (addMsg = `Not added: which offerings ${dr.name} has is unknown.`))}>{o.n}</button><span class="more">{o.role}</span></li>{:else}<li class="more">Every accepted offering is already here.</li>{/each}</ul><p class="more" role="status">{addMsg}</p></details>
            <h3 class="h4">Ladders through it</h3><p>{#each ladsOf(r.id) as x, i (x.id)}{#if i}, {/if}<a class="apv" href={mFHref('ladder:' + x.id)}>{x.name}</a>{:else}<span class="more">None: add it to a ladder from the ladder's steps.</span>{/each}</p>
            <h3 class="h4">Gates on the way in</h3>{@const inc = (M?.ladders ?? []).flatMap((x) => x.path.slice(1).map((to, i) => [x, x.path[i], to] as const)).filter(([, , to]) => to === r.id)}{#if inc.length}<ul class="rows">{#each inc as [x, from] (x.id + from)}<li><span class="t1"><a href={mFHref(`env:${r.id}/gate:${x.id}:${from}>${r.id}`)}>{x.name}: from {nmOf(from)}</a></span><span class="s">{gatesAt(x, from, r.id).map((g) => g.type).join(', ') || 'no gate'} · holds {heldAt(x, from, r.id)}</span></li>{/each}</ul>{:else}<p class="more">None.</p>{/if}
            <section class="plc" aria-labelledby="plc-env-{r.id}"><h3 class="h4" id="plc-env-{r.id}">Placements <span class="more">{(r.places ?? []).length}</span></h3><ul class="rows plc-l">{#each r.places ?? [] as t (t)}<li><span class="t1 mono">{t}</span><span class="r"><button type="button" class="btn sm" aria-label="Remove this placement: {t}" onclick={() => dm?.open(plcDel(dr.name, t))}>Remove this placement</button></span></li>{:else}<li class="more">Not placed anywhere yet.</li>{/each}</ul>
              <div class="mt-add plc-add"><label class="fld"><span>Add placement</span><select bind:value={plcIn}>{#each clusters ?? [] as c (c)}<option value={c}>cluster {c}, namespace {dr.name}</option>{/each}</select><small>{clusters ? 'Joined members only.' : 'Pacto could not read the joined clusters: unknown, not none.'} Not listed? <a href="#/sources/add-cluster">Add a cluster</a></small></label><button type="button" class="btn sm" disabled={!clusters?.length} onclick={() => plcAdd(dr.name, plcIn || clusters?.[0] || '')}>Add placement</button></div><p class="mp-ref" role="status" hidden={!plcMsg}>{plcMsg}</p></section>
            <div class="actions"><button type="button" class="btn" onclick={() => focusName(r.id)}>Rename</button><button type="button" class="btn" onclick={() => dm?.open(envDel(r, true))}>Retire</button><button type="button" class="btn" onclick={() => dm?.open(envDel(r, false))}>Delete</button></div>{@render agent()}<AuditSection read objs={[]} ref="environment/{dr.name}" label={dr.name} env={dr.name} fold />
          {:else if l}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">{l.name} <span class="more">Ladder</span></h3><p class="more">{ladRule(l)}</p><h4 class="h4">Steps, in order</h4><ol class="mt-steps">{#each l.path as id, i (id)}<li><span class="t1">{nmOf(id)}</span>{#if i}<span class="mt-gw"><span class="more">Gates on the way in:</span> {#each gatesAt(l, l.path[i - 1], id) as g (g.type)}<a class="tag" href={mFHref('gb:' + g.type)}>◆ {g.type}</a> {:else}<span class="more">none</span>{/each} <a class="btn sm" href={mFHref(`env:${id}/gate:${l.id}:${l.path[i - 1]}>${id}`)}>+ Add gate</a></span>{/if}<span class="mt-sa"><button type="button" class="icon-btn" data-mlmv="{l.id}:{i}:-1" disabled={!i} aria-label="Move {nmOf(id)} earlier" onclick={() => ladPath(l.id, (p) => { [p[i - 1], p[i]] = [p[i], p[i - 1]]; return p; })}>↑</button><button type="button" class="icon-btn" data-mlmv="{l.id}:{i}:1" disabled={i >= l.path.length - 1} aria-label="Move {nmOf(id)} later" onclick={() => ladPath(l.id, (p) => { [p[i], p[i + 1]] = [p[i + 1], p[i]]; return p; })}>↓</button><button type="button" class="icon-btn" data-mlrm="{l.id}:{i}" aria-label="Take {nmOf(id)} off {l.name}" onclick={() => ladPath(l.id, (p) => p.filter((_, k) => k !== i))}>×</button></span></li>{:else}<li class="more">No steps yet.</li>{/each}</ol>
            {@const rest = M!.rungs.filter((r) => !l.path.includes(r.id))}<div class="mt-add"><label class="fld"><span>Add a step</span><select data-mlsel={l.id} value={addSel || rest[0]?.id || ''} onchange={(e) => (addSel = e.currentTarget.value)}>{#each M!.rungs as r (r.id)}<option value={r.id}>{r.name}{l.path.includes(r.id) ? ' (already a step)' : ''}</option>{/each}</select></label><button type="button" class="btn sm" data-mladd={l.id} onclick={() => { const id = addSel || rest[0]?.id; if (id) ladPath(l.id, (p) => [...p, id]); addSel = ''; }}>Add a step</button></div><p class="mp-ref" id="mlref" role="status" hidden={!ladErr}>{#if ladErr}<span class="g g-err" aria-hidden="true">✕</span> <b class="mono">{ladErr.split(' ')[0]}</b> {ladErr.slice(ladErr.indexOf(' ') + 1)}{/if}</p>{#if drafted}<p class="more">A draft, not published: <a href={withQ(pathOf(), { cv: 'impact' })}>Preview the impact</a> plans it.</p>{/if}
            <h4 class="h4">Who follows it</h4><p>{l.services ? plural(l.services, 'service') : 'No services yet.'}</p>
            <label class="fld"><span>Name</span><input data-mren={l.id} value={l.name} autocomplete="off" spellcheck="false" aria-describedby="mlren-e" onchange={() => rename('ladder', l.id)}><small>Lowercase, digits and dashes</small><p class="ferr" id="mlren-e" hidden={!renErr}>{#if renErr}<b class="mono">{renErr.split(' ')[0]}</b> {renErr.slice(renErr.indexOf(' ') + 1)}{/if}</p></label>
            <div class="actions"><button type="button" class="btn" onclick={() => focusName(l.id)}>Rename</button><button type="button" class="btn" onclick={() => dm?.open(ladRetire(l))}>Retire</button><button type="button" class="btn" onclick={() => dm?.open(ladDel(l))}>Delete</button></div>{@render agent()}
          {:else}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">Nothing called {f.a.replace(/^[a-z]+:/, '')}</h3><p class="more">It is not on the platform map Pacto read. <a href={mFHref('')}>Back to the map</a></p>{/if}</section>{/snippet}
        {#snippet agent()}<div class="cv-agent"><p class="agentline"><span class="k">Agent</span> the same action, same result and codes</p><pre class="code cv-call">pacto_block_plan({'{'} kind: "ladder", name: "platform-map" {'}'})</pre><AgentPrompt {spec} /></div>{/snippet}
        {#snippet legendExtra()}<li><button type="button" class="btn sm" data-mnewl="1" onclick={newLadder}><span aria-hidden="true">+</span>{' '}New ladder</button></li>{/snippet}
        {#snippet barExtra()}<button type="button" class="btn sm" data-mnewe="1" onclick={() => (location.hash = '#/build/new?goal=environment&step=1')}><span aria-hidden="true">+</span>{' '}New environment</button>{/snippet}
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions --><div onclick={lineClick} ondragover={(e) => { if (gDrag && lineAt(e)) { e.preventDefault(); if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy'; } }} ondrop={lineDrop}><MetroCore G={{ rungs: M!.rungs, lads: M!.ladders }} {F} mode="edit" root="Platform" {station} {marker} {card} {legendExtra} iso={(lid) => { const l = M?.ladders.find((x) => x.id === lid); return l && M ? { label: `Ladder ${lid}`, build: () => ladderScene(l, M.rungs, offered) } : null; }} {barExtra} listMeta={(r, ls) => `${offIn(r)} · ${ls.map((l) => l.name).join(', ') || 'no ladder'}`} /></div>
        <details class="mp-shelf"><summary><b>Golden paths</b> <span class="more">{golden.length} · bundle offerings for new services</span></summary><ul class="mp-gps">{#each golden as g (g.key)}<li class="mp-gp" class:inf={g.prov === 'inferred'}><span class="mp-gph"><a class="mp-gpn" href="#/golden-paths/{encodeURIComponent(g.n)}"><b>{g.n}</b></a>{#if g.prov === 'inferred'} <span class="tag dash">inferred</span>{/if}</span>{#if g.prov === 'declared'}{@const B = bundles[g.key]}<ul class="pe-chips">{#each B ?? [] as b (b.dep)}<li class="pe-chip"><span>{b.offering}</span><button type="button" aria-label="Remove {b.offering} from {g.n}" onclick={() => dm?.open(bundleDel(g.n, b))}>×</button></li>{/each}</ul>{#if B === null}<span class="more">what it bundles is unknown</span>{:else if B && !B.length}<span class="more">bundles nothing yet</span>{/if}{/if}</li>{:else}<li class="more">{cat ? 'No golden path is published yet.' : 'Golden paths unknown: Pacto could not read the catalog.'}</li>{/each}</ul></details>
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
      <p class="more">{sel.src}</p>{#if sel.kind === 'offering'}{@const o = offered.find((x) => 'off:' + x.key === sel?.key)}{@const av = o && M ? M.rungs.filter((r) => availIn(r)?.includes(o.n)).map((r) => r.name) : []}{@const unk = o && M ? M.rungs.filter((r) => !availIn(r)).length : 0}<p class="more">{!o ? 'Found running: teams can request it once a person accepts it.' : !M ? 'Where it is available is unknown: Pacto could not read the platform map.' : av.length ? `Available in ${av.join(', ')}.${unk ? ` Unknown in ${plural(unk, 'environment')}: the platform map does not list it.` : ''}` : unk ? 'Where it is available is unknown: the platform map does not list it.' : 'Available in no environment yet.'}</p>{/if}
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
<DelMenu items={[]} bind:this={dm} />
<AgentLine tools={['pacto_block_list', 'pacto_block_plan', 'pacto_block_publish']} note="the same builder over MCP; publishing needs the authoring scope" />
<p class="more bk-how">How it works: <a href="#/build/registry">where your platform lives, from GitOps to OCIOps</a> · <a href="#/welcome">everything Pacto found</a></p>
