<script lang="ts">
  import { mapReading } from '../../kit/words.ts';
  import { toast } from '../../ui.svelte.ts';
  import { W } from '../../kit/words.ts';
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
  import { FieldCheck } from '../../kit/fieldCheck.svelte.ts';
  import { holding } from '../../kit/validation.ts';
  import { edLoad, edSave, edFrom, edGraph, edAsked, edCode, mapYaml, mapChanges, mapRefusals, readClusterNames, readClusterLabels, readEnvOfferings, selMatch, edSaveCode, edKey, type EdDraft, type PlatformMap } from '../../data/builder/reads.ts';
  import type { ClusterLabels } from '../../data/builder/reads.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { homeScope } from '../../data/shell/home.ts';
  import { mapPlan, mapReach, goneEnvs as goneOfMap, setMapPlans } from '../../data/builder/mapReview.ts';
  import { figAttrs } from '../../data/figures.ts';

  // code: the platform map as typed in Advanced > Code, which replaces the form's document until the next form edit
  let { map, draft = null, onedit, code = edCode() }: { map: PlatformMap; draft?: EdDraft | null; onedit?: (x: EdDraft) => void; code?: string | null } = $props();
  // the host's draft (Path to production), else the tab's shared one (the other Build pages)
  let own = $state<EdDraft | null>(null);
  $effect.pre(() => { if (map && !draft && !own) own = edLoad(map); });
  const d = $derived(draft ?? own);
  const G = $derived(map && d ? edGraph(map, d) : null);

  let clusters = $state<string[]>([]);
  let labels = $state<ClusterLabels>();
  void readClusterNames().then((c) => (clusters = c ?? []));
  void readClusterLabels().then((l) => (labels = l));
  // the environment offering each environment runs on, from its published placement: a deleted one releases it
  let offs = $state<Record<string, string> | null>();
  void readEnvOfferings().then((o) => (offs = o));
  // an environment the draft deletes: where it runs goes once the map publishes, each placement Pacto wrote for it
  const gone = $derived(map && d ? goneOfMap(map, d).flatMap((x) => x.places) : []);
  const change = () => {
    if (!map || !G || !d) return []; // R15-fields: drawn only once the map is read; an unread map plans nothing
    return mapChanges(G, d, (s) => selMatch(s, clusters, labels ?? null), code ?? mapYaml(G, d)) as BlockChangeBody[];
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
  const asked = (s: string, ok: boolean) => { said = s; if (ok && d) { edAsked($state.snapshot(d) as EdDraft); edSaveCode(null); code = null; askedN++; flow.reset(); } };
  // the edits not yet asked for, which the bar counts; the review and the ask list every change of the draft
  // R7-09 (RC46): the bar's count and the Review's sentences are the same list, the edits not asked yet, so a gate already
  // sent is never listed again nor offered to send a second time
  // R8-06 (RC46): read again on every change of the one draft store, so an ask the write path heard leaves the bar at once
  let gen = $state(0);
  $effect(() => watchDrafts(() => gen++));
  // R10-06/R10-07: the one planned change (data/builder/mapReview.ts): the bar, Review's count and sentences, the ask
  // the plan Review made of the typed Code is the page's one plan (data/builder/mapReview.ts setMapPlans), so every surface
  // that counts the map's change counts what this drawer lists
  $effect(() => setMapPlans(flow.plans));
  // R6-12 (RC50), R11-07: whom the change reaches (data/builder/mapReview.ts mapReach), each figure a served fact: a ladder
  // whose path changed reaches the services that follow it (pkg/facts ladders.followers, each once: the legend's and Who
  // follows it's one figure); a gate on a step
  // reaches the services with a Stage in the environment the step moves into (services.staged, the gate panel's own
  // figure), one line per environment, never the whole ladder's nor a sum drawn here
  const reach = $derived(map && G && d ? mapReach(map, G, d) : { paths: [], steps: [] });
  const held = $derived(reach.paths.length ? fact('ladders.followers', { object: reach.paths.join(',') }) : null);
  const stepHeld = $derived(reach.steps.map((id) => ({ name: G?.rungs.find((r) => r.id === id)?.name ?? id, f: fact('services.staged', { ...homeScope(), object: id }) })));
  const holds = $derived([
    ...(held ? [`It applies to ${factSaid(held)} that follow the ${reach.paths.join(', ')} ${reach.paths.length === 1 ? 'ladder' : 'ladders'}: each of their Stages checks it.`] : []),
    ...stepHeld.map((x) => `It holds every promotion into ${x.name} of ${factSaid(x.f)}: each of their Stages there checks it.`),
  ].join(' '));
  // R6-10 (RC46): Discard is the one removal of a draft (data/facts removeDraft): 10 s Undo puts the draft back whole, and
  // a proposal of it that still waits is named
  const show = (x: EdDraft) => { if (draft && onedit) onedit(x); else own = x; };
  const discard = () => { if (!map) { toast(mapReading('Discard draft')); return; } const m = map; removeDraft(edKey(), 'the platform map', () => show(edLoad(m))); edSave(null); code = null; show(edFrom(map)); flow.reset(); };
  // R8-07 (RC73): once planned, Review says what the bytes it sends change (writtenMapSaid), never the edits it meant
  const sentences = $derived.by(() => { void askedN; void gen; return map && d ? mapPlan(map, d, offs) : []; });
  // the bar's figure is Review and publish's (ChangeFlow counts changeCount(sentences) alike): objects, fields under them
  // the draft's changes, held here: the objects it changes and the fields under them
  // whether the open draft changes anything (the person's own edits: listed under Review, never counted here)
  const pending = $derived(sentences.length > 0);
  // path graph (run 52754829273): a draft the path to production plan refuses (a step moved so environments take their versions
  // from each other) holds Review with that refusal before the press, as every form's Review is held by its first
  // refusal (kit/validation holding), instead of opening a drawer that only then says the change cannot publish. The
  // typed Code plans itself in the drawer
  const fc = new FieldCheck(() => (map && d && pending && !code ? mapRefusals(map, d) : null), () => '');
  const refused = $derived(holding(fc.refusals ?? []));
</script>

{#if said && !pending}<p class="more" role="status" data-bk-asked="1">{said}</p>{/if}
{#if map && d && (pending || flow.published.length || flow.plans.length)}
  <div class="bk-bar" role="region" aria-label={UNSAVED} data-bk-bar={new Set(sentences.map((x) => x.of ?? x)).size}>
    {#snippet edit()}<p class="bk-n"><b>Unsaved changes</b> <button type="button" class="btn sm" data-bk-discard="1" onclick={discard}>{W.discardDraft}</button></p>{/snippet}
    <!-- R5-04 (RC50): a person who may publish and a person who asks alike open the one Review and publish; an ask sends
         the planned change to team platform from it, after the same fresh sign-in. An agent reads that agents propose -->
    {#if actor().agent}{@render edit()}<p class="bk-n"><OwnerLine owner={PLATFORM} asks={[{ label: 'Publish the changes', change }]} primary onasked={asked} /></p>
    {:else}<ChangeFlow {flow} kind="ladder" name="platform-map" owner={PLATFORM} home="#/build/path" {sentences} {holds} drawer {edit} blocked={refused} />{/if}
    {#if said && pending}<p class="more" role="status">{said}</p>{/if}
    {#if unErr}<RefusalNote r={unErr} />{/if}
  </div>
{/if}
