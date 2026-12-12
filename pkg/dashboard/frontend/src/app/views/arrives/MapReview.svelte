<script lang="ts">
  // The sticky 'N unsaved changes' bar on every Build page (#600 M16 phase 9): the shared platform map draft that the
  // Path to production panels edit, opened in the Review and publish drawer (ChangeFlow). It plans the draft's gate blocks,
  // then the platform map (ladder/platform-map) and every placement its environments write, and publishes exactly what it
  // planned; the placements of a deleted environment are removed after the map publishes. Nothing pending draws nothing.
  // A person without the platform right asks for the draft instead: each change it plans is kept as a pending draft in the
  // platform team's Review (POST /api/block/drafts/ask), as the owner line asks elsewhere. An agent reads that agents propose.
  import ChangeFlow from '../../kit/ChangeFlow.svelte';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { refusalOf, type Refusal } from '../../data/errors.ts';
  import { api } from '../../../lib/api.ts';
  import { plural } from '../../kit/kit.ts';
  import { actor, canChange, PLATFORM } from '../../../lib/session.svelte.ts';
  import { AGENTS_PROPOSE } from '../../kit/agentGuard.ts';
  import { edLoad, edSave, edFrom, edGraph, edDiff, edErrors, edPlacements, edCode, mapYaml, ladderChange, readClusterNames, readClusterLabels, readEnvOfferings, selMatch, slugName, type EdDraft, type PlatformMap } from '../../data/api/arrives.ts';
  import type { ClusterLabels } from '../../data/api/delivery.ts';

  // code: the platform map as typed in Advanced > Code, which replaces the form's document until the next form edit
  let { map, draft = null, onedit, code = edCode() }: { map: PlatformMap; draft?: EdDraft | null; onedit?: (x: EdDraft) => void; code?: string | null } = $props();
  // the host's draft (Path to production), else the tab's shared one (the other Build pages)
  let own = $state<EdDraft | null>(null);
  $effect.pre(() => { if (map && !draft && !own) own = edLoad(map); });
  const d = $derived(draft ?? own);
  const G = $derived(map && d ? edGraph(map, d) : null);
  const diff = $derived(map && d ? edDiff(map, d) : []);
  const errs = $derived(map && d ? edErrors(d, map) : []);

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
    if (!G || !d) throw { code: 'NotFound', message: 'Pacto could not read the platform map.' };
    if (errs.length) throw { code: errs[0][0], message: errs[0][1] };
    const c = ladderChange(G, d, code ?? mapYaml(G, d)); if ('code' in c) throw c;
    const pol = Object.entries(d.pol ?? {}).map(([name, values]) => ({ kind: 'policy', name, values }));
    return [...pol, c, ...edPlacements(d, (s) => selMatch(s, clusters, labels))];
  };
  const flow = createBlockFlow(change, { named: true });
  let unErr = $state<Refusal | null>(null);
  let cleaned = false;
  // after the publish: the deleted environments' placements go, then the draft starts again from what is published
  $effect(() => { if (flow.published.length && !flow.refused && !cleaned) { cleaned = true; const ps = [...gone, ...(d?.envs ?? []).flatMap((e) => e.unplace ?? [])]; edSave(null); void unplace(ps); } });
  async function unplace(ps: string[]) {
    try {
      for (const p of ps) {
        const c = { kind: 'placement', name: p, action: 'delete' as const };
        const pl = await api.blockPlan(c).catch((e) => ({ refusals: [refusalOf(e)], intentDigest: '' }));
        const r = pl.refusals?.[0];
        if (r?.code === 'NotFound') continue;
        if (r) throw { code: r.code, message: `placement ${p}: ${r.message}` };
        await api.blockPublish({ ...c, intentDigest: pl.intentDigest ?? '' });
      }
    } catch (e) { unErr = refusalOf(e); }
  }
  // Ask for this change: every change the draft plans waits in the platform team's Review; the draft starts again
  let said = $state('');
  let asking = $state(false);
  async function ask() {
    asking = true;
    try {
      for (const c of change()) await api.blockDraftAsk(c);
      said = "Asked. It waits in the platform team's Review."; discard(); window.dispatchEvent(new Event('pacto:refresh'));
    } catch (e) { said = `Not asked: ${refusalOf(e).message}`; } finally { asking = false; }
  }
  const discard = () => { if (!map) return; edSave(null); code = null; const x = edFrom(map); if (draft && onedit) onedit(x); else own = x; flow.reset(); };
  const sentences = $derived([...(code != null ? ['Publish the platform map as typed in Code'] : []), ...diff, ...goneEnvs.map((x) => `${x.stages ? `Retires ${plural(x.stages, 'Stage')} into ${x.r.name}` : `Retires the Stages into ${x.r.name}, if any`}${offs?.[x.r.name] ? `, releasing the environment offering ${offs[x.r.name]}` : ''}`), ...gone.map((p) => `Remove placement ${p} once the map publishes`)].map((text) => ({ text })));
</script>

{#if said && !sentences.length}<p class="more" role="status" data-bk-asked="1">{said}</p>{/if}
{#if map && d && (sentences.length || flow.published.length || flow.plans.length)}
  <div class="bk-bar" role="region" aria-label="Unsaved changes" data-bk-bar={sentences.length}>
    {#snippet edit()}<p class="bk-n"><b>{plural(sentences.length, 'unsaved change')}</b> <button type="button" class="btn sm" data-bk-discard="1" onclick={discard}>Discard</button></p>{/snippet}
    {#if canChange(PLATFORM)}<ChangeFlow {flow} kind="ladder" name="platform-map" home="#/build/path" {sentences} drawer {edit} />
    {:else}{@render edit()}<p class="bk-n">{#if actor().agent}<span class="more">{AGENTS_PROPOSE}</span>{:else}<span class="more">Owned by team platform.</span> <button type="button" class="btn primary sm" data-ask="1" disabled={asking} title="The platform team reviews it" onclick={ask}>Ask for this change</button>{/if}</p>{/if}
    {#if said && sentences.length}<p class="more" role="status">{said}</p>{/if}
    {#if unErr}<p class="callout err" role="alert"><b class="mono">{unErr.code}</b> {unErr.message}</p>{/if}
  </div>
{/if}
