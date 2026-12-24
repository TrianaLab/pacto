<script lang="ts">
  import { send } from '../../data/write.ts';
  import { removeDraft } from '../../data/facts.ts';
  import { watch as watchDrafts } from '../../data/draftStore.ts';
  // The sticky 'N unsaved changes' bar on every Build page (#600 M16 phase 9): the shared platform map draft that the
  // Path to production panels edit, opened in the Review and publish drawer (ChangeFlow). It plans the draft's gate blocks,
  // then the platform map (ladder/platform-map) and every placement its environments write, and publishes exactly what it
  // planned; the placements of a deleted environment are removed after the map publishes. Nothing pending draws nothing.
  // A person without the platform right asks for the draft instead: each change it plans is kept as a pending draft in the
  // platform team's Review (POST /api/block/drafts/ask), as the owner line asks elsewhere. An agent reads that agents propose.
  import ChangeFlow from '../../kit/ChangeFlow.svelte';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { refusalOf, type Refusal } from '../../data/errors.ts';
  import RefusalNote from '../../kit/Refusal.svelte';
  import { planBlock, type BlockChangeBody } from '../../data/builder/reads.ts';
  import { plural } from '../../kit/kit.ts';
  import { UNSAVED } from '../../kit/vocab.ts';
  import { proposedSaid } from '../../kit/propose.ts';
  import OwnerLine from '../../kit/OwnerLine.svelte';
  import { actor, PLATFORM } from '../../../lib/session.svelte.ts';
  import { edLoad, edSave, edFrom, edGraph, edAsked, edCode, mapYaml, mapChanges, readClusterNames, readClusterLabels, readEnvOfferings, selMatch, slugName, type EdDraft, type PlatformMap } from '../../data/builder/reads.ts';
  import type { ClusterLabels } from '../../data/builder/reads.ts';
  import { servicesOn, listOf } from '../../data/facts.registry.ts';
  import { mapItems, mapCount, goneOf } from '../../data/builder/mapReview.ts';
  import { figAttrs } from '../../data/figures.ts';

  // code: the platform map as typed in Advanced > Code, which replaces the form's document until the next form edit
  let { map, draft = null, onedit, code = edCode() }: { map: PlatformMap; draft?: EdDraft | null; onedit?: (x: EdDraft) => void; code?: string | null } = $props();
  // the host's draft (Path to production), else the tab's shared one (the other Build pages)
  let own = $state<EdDraft | null>(null);
  $effect.pre(() => { if (map && !draft && !own) own = edLoad(map); });
  const d = $derived(draft ?? own);
  const G = $derived(map && d ? edGraph(map, d) : null);

  let clusters = $state<string[]>([]);
  let labels = $state<ClusterLabels>(null);
  void readClusterNames().then((c) => (clusters = c ?? []));
  void readClusterLabels().then((l) => (labels = l));
  // the environment offering each environment runs on, from its published placement: a deleted one releases it
  let offs = $state<Record<string, string> | null>(null);
  void readEnvOfferings().then((o) => (offs = o));
  // an environment the draft deletes: where it runs goes once the map publishes, each placement Pacto wrote for it
  const goneEnvs = $derived(map && d ? map.rungs.filter((r) => !d.envs.some((e) => e.id === r.id)).map((r) => ({ r,
    stages: Math.max(0, ...map.ladders.flatMap((l) => l.path.flatMap((x, i) => (i && x === r.id ? (l.gates[`${l.path[i - 1]}>${x}`] ?? []).map((g) => g.stages) : [])))),
    places: [...new Set([slugName(r.name), ...r.envs.map((t) => slugName(`${r.name}-${t.name}`))])] })) : []);
  const gone = $derived(goneEnvs.flatMap((x) => x.places));
  const change = () => {
    if (!map || !G || !d) throw { code: 'NotFound', message: 'Pacto could not read the platform map.' };
    return mapChanges(map, G, d, (s) => selMatch(s, clusters, labels), code ?? mapYaml(G, d)) as BlockChangeBody[];
  };
  const flow = createBlockFlow(change, { named: true });
  let unErr = $state<Refusal | null>(null);
  let cleaned = false;
  // after the publish: the deleted environments' placements go, then the draft starts again from what is published
  // R5-04 (RC50): an ask goes through the same Review and publish: once it is sent, the draft stays the open one the next
  // ask adds to (asked), and nothing is removed or published in its name
  $effect(() => { if (!flow.published.length) { cleaned = false; return; } if (flow.proposed && !flow.refused && !cleaned) { cleaned = true; asked(proposedSaid({ team: flow.proposed }, flow.joined), true); return; } if (!flow.refused && !cleaned) { cleaned = true; const ps = [...gone, ...(d?.envs ?? []).flatMap((e) => e.unplace ?? [])]; edSave(null); void unplace(ps); } });
  async function unplace(ps: string[]) {
    try {
      for (const p of ps) {
        const c = { kind: 'placement', name: p, action: 'delete' as const };
        const pl = await planBlock(c).catch((e) => ({ refusals: [refusalOf(e)], intentDigest: '' }));
        const r = pl.refusals?.[0];
        if (r?.code === 'NotFound') continue;
        if (r) throw { code: r.code, message: `placement ${p}: ${r.message}` };
        // part of the Review and publish that just asked for the fresh sign-in (blockFlow), so it asks nothing again
        await send('blockPublish', { ...c, intentDigest: pl.intentDigest ?? '' });
      }
    } catch (e) { unErr = refusalOf(e); }
  }
  // Ask for this change (the owner line's): every change the draft plans waits in the platform team's Review; the draft
  // starts again, so what the ask said shows outside the bar
  let said = $state('');
  // audit r3 W02 (RC46): an ask keeps the draft as the open one the next ask adds to; nothing is left unsaved, nothing lost
  let askedN = $state(0);
  const asked = (s: string, ok: boolean) => { said = s; if (ok && d) { edAsked($state.snapshot(d) as EdDraft); code = null; askedN++; flow.reset(); } };
  // the edits not yet asked for, which the bar counts; the review and the ask list every change of the draft
  // R7-09 (RC46): the bar's count and the Review's sentences are the same list, the edits not asked yet, so a gate already
  // sent is never listed again nor offered to send a second time
  // R8-06 (RC46): read again on every change of the one draft store, so an ask the write path heard leaves the bar at once
  let gen = $state(0);
  $effect(() => watchDrafts(() => gen++));
  // R10-06/R10-07: the one planned change (data/builder/mapReview.ts): the bar, Review's count and sentences, the ask
  const items = $derived.by(() => { void askedN; void gen; return map && d ? mapItems(map, d, flow.plans, code != null) : []; });
  // R6-12 (RC50): the ladders the draft changes (a step, a gate, a gate's policy) and the services they hold, so the review
  // says who the change reaches, never 'No other service is affected' for a gate every Stage on its ladder checks
  // a policy the draft edits, by the gate type its block draws (the platform map's blocks)
  const polTypes = $derived(new Set(Object.keys(d?.pol ?? {}).map((b) => (map?.blocks as Record<string, string> | undefined)?.[b] ?? b)));
  // R11-07 (RC46): a ladder whose path changed reaches every service on it; a gate on a step reaches only the services with
  // a Stage in the environment the step moves into, the figure the gate's own panel says (GateDialog: "every promotion into
  // prod of 14 services"), never the whole ladder's 27
  const pathMoved = $derived(map && G ? G.ladders.filter((l) => { const o = map.ladders.find((x) => x.id === l.id); return !o || JSON.stringify(o.path) !== JSON.stringify(l.path); }) : []);
  const steps = $derived(map && G && d ? G.ladders.filter((l) => !pathMoved.includes(l)).flatMap((l) => { const o = map.ladders.find((x) => x.id === l.id); return Object.entries(l.gates).filter(([st, gs]) => JSON.stringify(o?.gates[st] ?? []) !== JSON.stringify(gs) || gs.some((g) => !!d.pol?.[g.block ?? ''] || polTypes.has(g.type))).map(([st]) => st.split('>')[1]); }) : []);
  const stepEnvs = $derived(G ? [...new Set(steps)].map((id) => G.rungs.find((r) => r.id === id)).filter((r): r is NonNullable<typeof r> => !!r) : []);
  const stepHeld = $derived([...new Set(stepEnvs.flatMap((r) => r.svcs ?? []))]);
  const held = $derived(servicesOn(pathMoved));
  const holds = $derived(pathMoved.length ? `It applies to ${plural(held, 'service')} on the ${pathMoved.map((l) => l.name).join(', ')} ${pathMoved.length === 1 ? 'ladder' : 'ladders'}: each of their Stages checks it.`
    : stepEnvs.length ? `It holds every promotion into ${stepEnvs.map((r) => r.name).join(', ')} of ${plural(listOf(stepHeld).total, 'service')}: each of their Stages checks it.` : '');
  // R6-10 (RC46): Discard is the one removal of a draft (data/facts removeDraft): 10 s Undo puts the draft back whole, and
  // a proposal of it that still waits is named
  const show = (x: EdDraft) => { if (draft && onedit) onedit(x); else own = x; };
  const discard = () => { if (!map) return; const m = map; removeDraft('platform-map', 'platform', 'the platform map', () => show(edLoad(m))); edSave(null); code = null; show(edFrom(map)); flow.reset(); };
  // R8-07 (RC73): once planned, Review says what the bytes it sends change (writtenMapSaid), never the edits it meant
  const sentences = $derived([...items, ...goneEnvs.map((x) => ({ text: `${x.stages ? `Retires ${plural(x.stages, 'Stage')} into ${x.r.name}` : `Retires the Stages into ${x.r.name}, if any`}${offs?.[x.r.name] ? `, releasing the environment offering ${offs[x.r.name]}` : ''}`, of: goneOf(x.r.name) })), ...gone.map((p) => ({ text: `Remove placement ${p} once the map publishes`, of: `placement:${p}` }))]);
  // the bar's figure is Review and publish's (ChangeFlow counts changeCount(sentences) alike): objects, fields under them
  const cnt = $derived(mapCount(sentences));
  const pending = $derived(cnt.objects);
</script>

{#if said && !pending}<p class="more" role="status" data-bk-asked="1">{said}</p>{/if}
{#if map && d && (pending || flow.published.length || flow.plans.length)}
  <div class="bk-bar" role="region" aria-label={UNSAVED} data-bk-bar={pending}>
    {#snippet edit()}<p class="bk-n"><b {...figAttrs('builder.changes', 'platform-map')} data-fact-value={pending}>{plural(pending, 'unsaved change')}</b>{#if cnt.fields > pending}<span class="more" {...figAttrs('builder.changes', 'platform-map')} data-fact-value={cnt.fields}> ({plural(cnt.fields, 'field')})</span>{/if} <button type="button" class="btn sm" data-bk-discard="1" onclick={discard}>Discard</button></p>{/snippet}
    <!-- R5-04 (RC50): a person who may publish and a person who asks alike open the one Review and publish; an ask sends
         the planned change to team platform from it, after the same fresh sign-in. An agent reads that agents propose -->
    {#if actor().agent}{@render edit()}<p class="bk-n"><OwnerLine owner={PLATFORM} asks={[{ label: `Publish ${plural(pending, 'change')}`, change }]} primary onasked={asked} /></p>
    {:else}<ChangeFlow {flow} kind="ladder" name="platform-map" home="#/build/path" {sentences} {holds} drawer {edit} />{/if}
    {#if said && pending}<p class="more" role="status">{said}</p>{/if}
    {#if unErr}<RefusalNote r={unErr} />{/if}
  </div>
{/if}
