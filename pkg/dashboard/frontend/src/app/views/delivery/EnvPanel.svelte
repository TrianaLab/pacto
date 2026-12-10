<script lang="ts">
  // One environment, seen and edited in one place (#600 M15i). Build's stations, Build › Environments, Delivery's map,
  // its temporary-environments chip and a service's ladder rungs all open this panel; first only picks which part opens
  // first (the definition in Build, the live state elsewhere). The gates on the way in stay in sight above both. The
  // definition is its name, the ladders it is on and what it promotes from, where it runs and its placements: each edit
  // goes into the shared ladder draft that Build's Review and publish plans and publishes (pacto block plan
  // ladder/platform-map). The live part is the changes in it, its Stages, its targets, its Operations and its Audit log.
  import type { Snippet } from 'svelte';
  import GateBtn from './GateBtn.svelte';
  import TokChip from './TokChip.svelte';
  import DlvItem from './DlvItem.svelte';
  import EnvGrid from './EnvGrid.svelte';
  import OpsGroup from '../entity/OpsGroup.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import type { DelItem } from '../../kit/del.ts';
  import { envSummary, gatesOf, mFHref, type MapX } from './delivery.ts';
  import { plural } from '../../kit/kit.ts';
  import { toast } from '../../ui.svelte.ts';
  import { api } from '../../../lib/api.ts';
  import { refusalOf } from '../../data/errors.ts';
  import { readMap, readClusterNames, readClusterLabels, readEnvOfferings, selMatch, slugName, edLoad, edSave, edGraph, edDiff, edRenameEnv, edRunsOn, edRetireEnv, edDeleteEnv, type EdDraft, type EdErr, type PlatformMap } from '../../data/api/arrives.ts';
  import type { ClusterLabels, Gate, Rung, Target, Temp, Tok } from '../../data/api/delivery.ts';

  type Props = {
    id: string; X?: MapX | null; map?: PlatformMap; draft?: EdDraft | null; temp?: Temp[]; first?: 'definition' | 'live'; card?: boolean;
    ongate?: (g: Gate, r: Rung, from: string) => void; ontok?: (t: Tok) => void; onedit?: (x: EdDraft) => void; more?: Snippet<[Rung]>;
  };
  let { id, X = null, map, draft = null, temp = [], first = 'live', card = false, ongate, ontok, onedit, more }: Props = $props();

  // the platform map: the host's, else read here (a service page or Delivery has none of its own)
  let read = $state<PlatformMap>(null);
  $effect(() => { if (map === undefined && !read) void readMap().then((m) => (read = m)); });
  const M = $derived(map ?? read);
  // the draft: the host's when it owns one (Build), else the tab's shared draft
  let own = $state<EdDraft | null>(null);
  $effect.pre(() => { if (M && !draft && !own) own = edLoad(M); });
  const D = $derived(draft ?? own);
  const G = $derived(M && D ? edGraph(M, D) : null);
  // the live part reads Delivery's map; with none, the changes in the environment are unknown, never none
  const L = $derived<MapX | null>(X ?? (G ? { rungs: G.rungs, ladders: G.ladders, toks: [], flat: false } : null));
  const r = $derived(L?.rungs.find((x) => x.id === id || x.name === id) ?? G?.rungs.find((x) => x.id === id || x.name === id));
  const pub = $derived(r ? M?.rungs.find((x) => x.id === r.id) : undefined);
  const e = $derived(r ? D?.envs.find((x) => x.id === r.id) : undefined);
  const k = $derived(r && X ? X.rungs.findIndex((x) => x.id === r.id) : -1);
  const toks = $derived(k >= 0 && X ? X.toks.filter((t) => t.k === k) : []);
  const nm = (u: string) => G?.rungs.find((x) => x.id === u)?.name ?? L?.rungs.find((x) => x.id === u)?.name ?? u;
  const pending = $derived(M && D ? edDiff(M, D).length : 0);

  let err = $state<EdErr | null>(null);
  function edit(fn: (x: EdDraft) => EdErr | null | void) {
    if (!D) return;
    const x = $state.snapshot(D) as EdDraft; const bad = fn(x);
    if (bad) { err = bad; return; }
    err = null; edSave(x); if (draft && onedit) onedit(x); else own = x;
  }

  // Runs on: the joined clusters and their labels, and the environment offering a published placement pins
  let clusters = $state<string[] | null>(null);
  let labels = $state<ClusterLabels>(null);
  let offs = $state<Record<string, string> | null>({});
  // the panel says it is busy until these reads answer, so nothing it draws is replaced while a reader waits on it
  let reading = $state(3);
  const done = () => { reading -= 1; };
  void readClusterNames().then((c) => (clusters = c)).finally(done);
  void readClusterLabels().then((l) => (labels = l)).finally(done);
  void readEnvOfferings().then((o) => (offs = o)).finally(done);
  const offOf = (rid: string) => offs?.[M?.rungs.find((x) => x.id === rid)?.name ?? rid];
  const off = $derived(r && e && !e.sel ? e.off ?? offOf(r.id) : undefined);
  const on = $derived(e?.sel ? selMatch(e.sel, clusters ?? [], labels) : []);

  // Placements: add one on a joined cluster, remove one through the dialog every delete opens; both are block plans
  let dm = $state<ReturnType<typeof DelMenu>>();
  let plcIn = $state('');
  let plcMsg = $state('');
  const plcName = (env: string, c: string) => slugName(`${env}-${c.split('/')[0]}`);
  const plcDel = (env: string, t: string): DelItem => ({ key: `plc:${env}:${t}`, label: 'Remove this placement', verb: 'Remove', kind: 'placement', name: t, uses: [`services in ${env} keep running on its other targets`], usesLabel: 'Impact', change: { kind: 'placement', name: plcName(env, t), action: 'delete' } });
  async function plcAdd(env: string, c: string) {
    if (!c) return;
    try {
      const ch = { kind: 'placement', name: plcName(env, c), values: { environment: slugName(env), target: { cluster: c, namespace: slugName(env) } } };
      const p = await api.blockPlan(ch);
      const rf = p.refusals?.[0];
      if (rf || !p.intentDigest) { plcMsg = rf ? `${rf.code} ${rf.message}` : 'Not planned: Pacto answered no intent to publish.'; return; }
      const out = await api.blockPublish({ ...ch, intentDigest: p.intentDigest });
      plcMsg = ''; toast(`Placement added: ${out.draft ? 'requested, waits for a person to sign' : 'the definition stays the same'} · ${out.ref}`);
    } catch (x) { const rf = refusalOf(x); plcMsg = `${rf.code} ${rf.message}`; }
  }

  // the temporary environments, one list by expiry
  const now = Date.now();
  const T = $derived(temp.map((t): Target => ({ name: t.name, st: t.expired ? 'held' : 'current', why: t.expires ? `${t.expired ? 'expired' : 'expires'} ${t.expires.slice(0, 16).replace('T', ' ')}` : 'no expiry read', group: t.expired ? 'expired' : t.expires && Date.parse(t.expires) - now <= 864e5 ? 'expire soon' : 'later' })));
  const inc = $derived(r && L ? L.ladders.flatMap((l) => l.path.slice(1).map((to, i) => [l, l.path[i], to] as const)).filter(([, , to]) => to === r.id) : []);
</script>

{#snippet head(t: string, sub: string)}{#if card}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">{t} <span class="more">{sub}</span></h3>{:else}<h2 tabindex="-1">{t} <span class="more">{sub}</span></h2>{/if}{/snippet}
<div class="envp" data-envp={id} aria-busy={(reading > 0 || (!M && !X)) && id !== 'temporary' ? 'true' : undefined}>
<!-- one heading for every state, so the dialog's focus stays on it while the platform map is read -->
{@render head(id === 'temporary' ? 'Temporary environments' : r ? (e?.name ?? r.name) : id, id === 'temporary' ? `${T.length}` : r ? `Environment · ${plural(r.envs.length, 'target')}` : 'Environment')}
{#if id === 'temporary'}
  <details class="md lm-why" open={first === 'definition'}><summary>Definition</summary><p class="more">Each has an owner, a lifetime and an expiry (environments[].lifetime: temporary). They sit beside the order and are removed when they expire.</p></details>
  <details class="md" open={first === 'live'}><summary>Live state</summary><h3 class="h4">By expiry</h3><EnvGrid id="temporary" envs={T} own /></details>
{:else if r}{@const name = e?.name ?? r.name}
  <h3 class="h4">Gates on the way in</h3>{#if inc.length}<ul class="rows">{#each inc as [l, from] (l.id + from)}{@const gs = (l.gates[`${from}>${r.id}`] ?? [])}<li><span class="t1">{#if ongate}{l.name}: from {nm(from)}{:else}<a href={mFHref(`env:${r.id}/gate:${l.id}:${from}>${r.id}`)}>{l.name}: from {nm(from)}</a>{/if}</span><span class="s lm-gs">{#if ongate}{#each gs as g (g.type)}<GateBtn {g} {r} {from} onopen={ongate} />{:else}no gate{/each}{:else}{gs.map((g) => g.type).join(', ') || 'no gate'}{/if}{#if l.held?.[`${from}>${r.id}`]} · holds {l.held[`${from}>${r.id}`]}{/if}</span></li>{/each}</ul>{:else if ongate && L && gatesOf(L, r).length}<p class="lm-gs">{#each gatesOf(L, r) as g (g.type)}<GateBtn {g} {r} onopen={ongate} />{/each}</p>{:else}<p class="more">None.</p>{/if}
  <details class="md lm-why envp-def" open={first === 'definition'}><summary>Definition</summary>
    {#if e}<label class="fld"><span>Name</span><input data-env-name={r.id} data-mren={r.id} aria-label="Name" aria-describedby="envp-nh-{r.id}" value={name} autocomplete="off" spellcheck="false" onchange={(ev) => edit((x) => edRenameEnv(x, r.id, ev.currentTarget.value))}><small id="envp-nh-{r.id}">Lowercase, digits and dashes</small></label>
      <label class="fld"><span>Runs on</span><input aria-label="Runs on" aria-describedby="envp-rh-{r.id}" data-led-sel={r.id} data-led-off={off ? r.id : undefined} value={e.sel ?? off ?? ''} placeholder={r.envs.length ? 'unchanged, or region=eu' : 'region=eu'} autocomplete="off" spellcheck="false" onchange={(ev) => edit((x) => edRunsOn(x, r.id, ev.currentTarget.value, offOf(r.id)))}><small id="envp-rh-{r.id}">{off ? 'each cluster the environment offering creates, pinned by digest' : e.sel ? (on.length ? `runs on ${plural(on.length, 'cluster')}: ${on.slice(0, 3).join(', ')}${on.length > 3 ? ` +${on.length - 3}` : ''}` : labels ? `no cluster matches ${e.sel}` : 'the cluster labels are unknown: Pacto could not read them') : 'a cluster label (region=eu) or an environment offering pinned by digest'}</small></label>{/if}
    {#if err}<p class="ed-bad" role="alert"><span class="g g-err" aria-hidden="true">✕</span><span class="mono">{err[0]}</span> {err[1]}</p>{/if}
    <dl class="kvg"><dt>Promotes from</dt><dd>{r.ups.length ? r.ups.map(nm).join(', ') : X?.flat ? 'no order declared' : 'nothing: first'}</dd><dt>On ladders</dt><dd>{#each (L?.ladders ?? []).filter((l) => l.path.includes(r.id)) as l, i (l.id)}{#if i}, {/if}<a class="apv" href={mFHref('ladder:' + l.id)}>{l.name}</a>{:else}<span class="more">none: add it to a ladder from the ladder's steps</span>{/each}</dd><dt>Source</dt><dd>{r.source}</dd><dt>Provenance</dt><dd>{r.prov}</dd><dt>Edited in</dt><dd>this panel; <a href="#/build/environments?step=3">Build › Environments</a> reviews and publishes the draft</dd></dl>
    {#if more}{@render more(r)}{/if}
    {#if pub}<section class="plc" aria-labelledby="plc-env-{r.id}"><h3 class="h4" id="plc-env-{r.id}">Placements <span class="more">{(pub.places ?? []).length}</span></h3><ul class="rows plc-l">{#each pub.places ?? [] as t (t)}<li><span class="t1 mono">{t}</span><span class="r"><button type="button" class="btn sm" aria-label="Remove this placement: {t}" onclick={() => dm?.open(plcDel(name, t))}>Remove this placement</button></span></li>{:else}<li class="more">Not placed anywhere yet.</li>{/each}</ul>
      <div class="mt-add plc-add"><label class="fld"><span>Add placement</span><select bind:value={plcIn}>{#each clusters ?? [] as c (c)}<option value={c}>cluster {c}, namespace {name}</option>{/each}</select><small>{clusters ? 'Joined members only.' : 'Pacto could not read the joined clusters: unknown, not none.'} Not listed? <a href="#/sources/add-cluster">Add a cluster</a></small></label><button type="button" class="btn sm" disabled={!clusters?.length} onclick={() => plcAdd(name, plcIn || clusters?.[0] || '')}>Add placement</button></div><p class="mp-ref" role="status" hidden={!plcMsg}>{plcMsg}</p></section>{/if}
    {#if e}<div class="actions envp-acts"><button type="button" class="btn" data-env-retire={r.id} onclick={() => edit((x) => edRetireEnv(x, r.id))}>Retire</button><button type="button" class="btn" data-env-del={r.id} onclick={() => edit((x) => edDeleteEnv(x, r.id))}>Delete</button>{#if pending}<a class="btn primary" href="#/build/environments?step=3" data-env-review="1">Review and publish <span class="more">{plural(pending, 'change')}</span></a>{/if}</div>
    {:else if !M}<p class="more">Pacto could not read the platform map: this environment cannot be edited here now.</p>{/if}
  </details>
  <details class="md envp-live" open={first === 'live'}><summary>Live state</summary>
    <h3 class="h4">Changes here <span class="more">{X ? toks.length : 'unknown'}</span></h3>{#if !X}<p class="more">Open Delivery to see the changes moving through it.</p>{:else if toks.length}{#if ontok}<div class="lm-tks">{#each toks as t (t.id)}<TokChip {t} onopen={ontok} />{/each}</div>{:else}<ul class="dl">{#each toks as i (i.id)}<DlvItem {i} />{/each}</ul>{/if}{:else}<p class="more">Quiet.</p>{/if}
    {#if r.svcs?.length}<h3 class="h4">Stages here <span class="more">{r.svcs.length}</span></h3><dl class="env-stages-l"><dt class="visually-hidden">Stages into {r.name}</dt><dd class="chips env-stages">{#each r.svcs.slice(0, 12) as sv (sv)}<a class="chipl" href="#/stages/{encodeURIComponent(sv)}/{encodeURIComponent(r.id)}" title="Open the Stage {sv} → {r.name}">{sv}</a>{/each}{#if r.svcs.length > 12}<a class="chipl" href="#/delivery/history?env={encodeURIComponent(r.id)}">{r.svcs.length - 12} more in the history of {r.name}</a>{/if}</dd></dl>{/if}
    <h3 class="h4">{plural(r.envs.length, 'target')} <span class="more">{envSummary(r.envs)}</span></h3><EnvGrid id={r.id} envs={r.envs} env={{ name: r.name, prov: r.prov }} />
    {#if toks[0]}<OpsGroup svc={toks[0].svc} env={r.name} />{/if}
    <AuditSection read objs={[]} ref="environment/{name}" label={name} env={name} fold />
  </details>
{:else}<p class="more">{M || X ? `Pacto reads no environment ${id} on the platform map.` : 'Pacto is reading the platform map.'}</p>{/if}
{#if !card}<div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>{/if}
</div>
<DelMenu bind:this={dm} items={[]} />
